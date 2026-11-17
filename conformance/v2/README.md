# CMCP 2 conformance vectors (draft)

Spec: `spec/20-protocol-v2.md`. Reference model: `tools/cmcp_ref2.py`. Generator (the expected values are hand-written literals): `tools/gen_conformance_v2.py`.
Check: `python3 tools/gen_conformance_v2.py && python3 tools/validate_v2.py`.

These files are **outside** `conformance/*.json` on purpose. The Go conformance runner (`sdks/go/internal/conform`) globs only that directory and fails on a vector file it has no runner for;
the v1 suite therefore keeps running unchanged. When a v2 runner exists these move up or the runner learns the `v2/` directory.

| file | covers | spec |
|---|---|---|
| `handshake.json` | every client/server version pairing, the old prefix-matching server, the upgrade line, a bridging client | 20.2 |
| `definitions.json` | announce, ask, verify the hash, format too new, minor applied live, major reset, nothing streamed before the definition | 20.3 |
| `scopes.json` | owner set/changed/null, a change clears only that scope, retired owners, unknown scope, fixed owner, idempotence | 20.4.1 |
| `contexts.json` | world place with no ship, priority across scopes, console as a context, unknown type, scope mismatch, stale push/pop, set, `Cobra.Layout` | 20.4.2 to 20.5 |
| `presentation.json` | first supported surface wins, screen always appended, `window` reserved, remembered choice | 20.14 |
