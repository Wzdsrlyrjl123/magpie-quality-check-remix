# ModelTrace Attribution

Source: https://github.com/xqy2006/ModelTrace

Pinned commit: `6cd4a8ff0f3f4e49d6d6969dd2fbadfa1569fde2`

License: MIT, Copyright (c) 2026 xqy2006. See LICENSE in this directory.

Vendored unmodified:

- `static/fingerprint-core.js` -> `internal/check/web/modeltrace/fingerprint-core.js`
  SHA-256: `83fa5bd611e18f8339122582335123c8ea168ed242298bb31f4e363abeeb6e4a`

`internal/check/modeltrace.go` ports `fingerprint.py:generate_challenges`.
The scorer runs locally in the browser.

The bundled candidate bank is now the Dubias reference bank served at
https://lm.ikale.io (source: https://github.com/Ikaleio/dubias,
`data/unified_bank.json`, main at 1768216c06124702992b2b1748c87a50a7359bbb).
It uses the same `robust-number-fingerprint-bank` schema and the same MIT
License text (Copyright (c) 2026 xqy2006). Snapshot: built_at
`2026-12-18T17:45:14.810Z`, 84 candidates / 16 families, file SHA-256
`088010abf352b534fbfe208c9fa70e45672cd389f5b41aa8bbd7a1c3a50368bf`.
The console can pull a newer copy from the same repository.
Probabilities are closed-set rankings, not authenticated model identities.
No Codex hooks, fork monitoring, Python server, or bank enrollment is included.
