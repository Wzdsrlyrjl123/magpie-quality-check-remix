package check

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// The bundled ModelTrace candidate bank is a snapshot of the Dubias reference
// library published at https://lm.ikale.io. The console can pull a newer copy
// from the same project's public repository; it is stored in the data
// directory and served in place of the embedded snapshot.
const (
	modelTraceBankSchema = "robust-number-fingerprint-bank"
	modelTraceBankFile   = "modeltrace_bank.json"
	modelTraceBankMeta   = "modeltrace_bank_meta.json"
	modelTraceBankLimit  = 64 << 20
)

// ModelTraceBankSources lists the public copies of the Dubias reference bank,
// tried in order. lm.ikale.io/data/ only serves bundle.json and detector
// chunks, so the full unified_bank.json comes from the Ikaleio/dubias repo.
var ModelTraceBankSources = []string{
	"https://raw.githubusercontent.com/Ikaleio/dubias/main/data/unified_bank.json",
	"https://cdn.jsdelivr.net/gh/Ikaleio/dubias@main/data/unified_bank.json",
}

// ModelTraceBankInfo describes the reference bank the console will load.
type ModelTraceBankInfo struct {
	BuiltAt     string `json:"built_at"`
	ModelCount  int    `json:"model_count"`
	FamilyCount int    `json:"family_count"`
	Source      string `json:"source"`
	UpdatedAt   string `json:"updated_at,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
}

type modelTraceBankSummary struct {
	Schema  string `json:"schema"`
	BuiltAt string `json:"built_at"`
	Models  []struct {
		ID         string    `json:"id"`
		Family     string    `json:"family"`
		FamilyName string    `json:"family_name"`
		Counts     []float64 `json:"counts"`
	} `json:"models"`
}

// summarizeModelTraceBank validates a robust-number-fingerprint-bank and
// reports the metadata the console shows. It accepts only the fields scoring
// needs so a truncated or unrelated JSON file cannot replace the bank.
func summarizeModelTraceBank(data []byte) (ModelTraceBankInfo, error) {
	var bank modelTraceBankSummary
	if err := json.Unmarshal(data, &bank); err != nil {
		return ModelTraceBankInfo{}, errors.New("指纹库不是有效的 JSON")
	}
	if bank.Schema != modelTraceBankSchema {
		return ModelTraceBankInfo{}, fmt.Errorf("不是 ModelTrace 指纹库（schema=%q）", bank.Schema)
	}
	if strings.TrimSpace(bank.BuiltAt) == "" {
		return ModelTraceBankInfo{}, errors.New("指纹库缺少 built_at")
	}
	if len(bank.Models) == 0 {
		return ModelTraceBankInfo{}, errors.New("指纹库没有候选模型")
	}
	families := map[string]bool{}
	for i, model := range bank.Models {
		if model.ID == "" || len(model.Counts) != 355 {
			return ModelTraceBankInfo{}, fmt.Errorf("指纹库第 %d 个候选不完整", i+1)
		}
		family := model.Family
		if family == "" {
			family = model.FamilyName
		}
		families[family] = true
	}
	sum := sha256.Sum256(data)
	return ModelTraceBankInfo{
		BuiltAt:     bank.BuiltAt,
		ModelCount:  len(bank.Models),
		FamilyCount: len(families),
		SHA256:      hex.EncodeToString(sum[:]),
		Source:      "builtin",
	}, nil
}

var embeddedModelTraceBank struct {
	once sync.Once
	info ModelTraceBankInfo
	err  error
}

func embeddedModelTraceBankInfo() (ModelTraceBankInfo, error) {
	embeddedModelTraceBank.once.Do(func() {
		data, err := web.ReadFile("web/modeltrace/unified_bank.json")
		if err != nil {
			embeddedModelTraceBank.err = err
			return
		}
		embeddedModelTraceBank.info, embeddedModelTraceBank.err = summarizeModelTraceBank(data)
	})
	return embeddedModelTraceBank.info, embeddedModelTraceBank.err
}

func (s *Service) modelTraceBankOverridePath() string {
	return filepath.Join(s.dir, modelTraceBankFile)
}

func (s *Service) modelTraceBankMetaPath() string {
	return filepath.Join(s.dir, modelTraceBankMeta)
}

// ModelTraceBankInfo returns the metadata of the bank currently served: the
// downloaded override when it is valid, otherwise the embedded snapshot.
func (s *Service) ModelTraceBankInfo() (ModelTraceBankInfo, error) {
	if data, err := os.ReadFile(s.modelTraceBankMetaPath()); err == nil {
		var info ModelTraceBankInfo
		if json.Unmarshal(data, &info) == nil && info.Source == "updated" && info.ModelCount > 0 {
			return info, nil
		}
	}
	return embeddedModelTraceBankInfo()
}

// ModelTraceBankBytes returns the bank served at /modeltrace/unified_bank.json.
func (s *Service) ModelTraceBankBytes() ([]byte, error) {
	if data, err := os.ReadFile(s.modelTraceBankOverridePath()); err == nil {
		if _, err := summarizeModelTraceBank(data); err == nil {
			return data, nil
		}
	}
	return web.ReadFile("web/modeltrace/unified_bank.json")
}

func fetchModelTraceBank(ctx context.Context, client *http.Client, source string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, modelTraceBankLimit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > modelTraceBankLimit {
		return nil, errors.New("指纹库文件过大")
	}
	return data, nil
}

// UpdateModelTraceBank downloads the latest Dubias reference bank and stores
// it in the data directory. The download does not use a model request and
// never touches the daily budget.
func (s *Service) UpdateModelTraceBank(ctx context.Context) (ModelTraceBankInfo, error) {
	s.bankMu.Lock()
	defer s.bankMu.Unlock()
	client := &http.Client{Timeout: 4 * time.Minute}
	failures := make([]string, 0, len(ModelTraceBankSources))
	for _, source := range ModelTraceBankSources {
		data, err := fetchModelTraceBank(ctx, client, source)
		if err == nil {
			var info ModelTraceBankInfo
			if info, err = summarizeModelTraceBank(data); err == nil {
				if err = AtomicWrite(s.modelTraceBankOverridePath(), data); err == nil {
					info.Source = "updated"
					info.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
					meta, _ := json.Marshal(info)
					if err = AtomicWrite(s.modelTraceBankMetaPath(), meta); err == nil {
						return info, nil
					}
				}
			}
		}
		failures = append(failures, source+"（"+err.Error()+"）")
	}
	return ModelTraceBankInfo{}, errors.New("指纹库更新失败：" + strings.Join(failures, "；"))
}

// ResetModelTraceBank drops the downloaded override and goes back to the
// snapshot embedded in the binary.
func (s *Service) ResetModelTraceBank() error {
	s.bankMu.Lock()
	defer s.bankMu.Unlock()
	err := os.Remove(s.modelTraceBankOverridePath())
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	_ = os.Remove(s.modelTraceBankMetaPath())
	return err
}
