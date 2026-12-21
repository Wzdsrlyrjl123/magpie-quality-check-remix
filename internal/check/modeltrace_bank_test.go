package check

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func fixtureTraceBank(builtAt string, models ...string) []byte {
	entries := make([]map[string]any, 0, len(models))
	for _, id := range models {
		counts := make([]float64, 355)
		counts[0] = 1
		entries = append(entries, map[string]any{
			"id": id, "display_name": id, "family": "gpt", "family_name": "GPT", "counts": counts,
		})
	}
	data, _ := json.Marshal(map[string]any{
		"schema":   "robust-number-fingerprint-bank",
		"built_at": builtAt,
		"models":   entries,
	})
	return data
}

func TestModelTraceBankEmbeddedIsDubiasReferenceBank(t *testing.T) {
	s := fixture(t)
	info, err := s.ModelTraceBankInfo()
	if err != nil {
		t.Fatal(err)
	}
	if info.Source != "builtin" || info.ModelCount != 84 || info.FamilyCount != 16 {
		t.Fatalf("unexpected embedded bank: %+v", info)
	}
	if !strings.HasPrefix(info.BuiltAt, "2026-12-18T17:45:14.810Z") {
		t.Fatalf("unexpected built_at: %q", info.BuiltAt)
	}
	data, err := s.ModelTraceBankBytes()
	if err != nil || len(data) != 21335023 {
		t.Fatalf("embedded bank bytes: len=%d err=%v", len(data), err)
	}
}

func TestModelTraceBankUpdateFallsThroughAndResetRestores(t *testing.T) {
	s := fixture(t)
	good := fixtureTraceBank("2026-12-20T00:00:00Z", "a/one", "b/two")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bad.json":
			io.WriteString(w, `{"schema":"something-else"}`)
		case "/good.json":
			w.Write(good)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	old := ModelTraceBankSources
	ModelTraceBankSources = []string{server.URL + "/missing.json", server.URL + "/bad.json", server.URL + "/good.json"}
	defer func() { ModelTraceBankSources = old }()

	info, err := s.UpdateModelTraceBank(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if info.Source != "updated" || info.ModelCount != 2 || info.FamilyCount != 1 || info.BuiltAt != "2026-12-20T00:00:00Z" {
		t.Fatalf("unexpected update info: %+v", info)
	}
	if got, _ := s.ModelTraceBankBytes(); string(got) != string(good) {
		t.Fatal("served bank is not the downloaded update")
	}
	if info, _ = s.ModelTraceBankInfo(); info.Source != "updated" {
		t.Fatal("updated bank not reported as current")
	}
	if err := s.ResetModelTraceBank(); err != nil {
		t.Fatal(err)
	}
	if info, _ = s.ModelTraceBankInfo(); info.Source != "builtin" || info.ModelCount != 84 {
		t.Fatalf("reset did not restore embedded bank: %+v", info)
	}
}

func TestModelTraceBankUpdateRejectsInvalidBank(t *testing.T) {
	s := fixture(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"schema":"robust-number-fingerprint-bank","built_at":"x","models":[{"id":"a","counts":[1]}]}`)
	}))
	defer server.Close()
	old := ModelTraceBankSources
	ModelTraceBankSources = []string{server.URL}
	defer func() { ModelTraceBankSources = old }()

	if _, err := s.UpdateModelTraceBank(context.Background()); err == nil {
		t.Fatal("invalid bank accepted")
	}
	if info, _ := s.ModelTraceBankInfo(); info.Source != "builtin" {
		t.Fatal("invalid bank replaced the embedded snapshot")
	}
}

func TestModelTraceBankHTTPInfoAndReset(t *testing.T) {
	s := fixture(t)
	h := s.Handler("secret")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/modeltrace/bank", nil))
	if w.Code != 401 {
		t.Fatal("bank info is not authenticated")
	}
	r := httptest.NewRequest("GET", "/api/modeltrace/bank", nil)
	r.Header.Set("Authorization", "Bearer secret")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"model_count":84`) {
		t.Fatalf("bank info response: %d %s", w.Code, w.Body.String())
	}
}
