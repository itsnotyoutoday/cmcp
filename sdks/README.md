# CMCP SDKs

Libraries that implement the CMCP 0.2 protocol (`spec/CMCP-0.2.md`) for a particular language. Each SDK is held to the same conformance vectors in `conformance/` and the schemas in `schemas/`.

| SDK | Purpose | State |
|---|---|---|
| `sdks/go` | the shared client and server library used by gtf and SquatClient | exists today as `go/` (module `github.com/itsnotyoutoday/cmcp/go`); moving here needs a new module path, see below |
| `sdks/python` | server-side library for Python games (Evennia and others) | not started; `tools/cmcp_ref.py` and `tools/cmcp_ref2.py` are the reference models it will grow from |
| `sdks/c` | server-side library for C servers (CobraMUSH) | not started |

An SDK carries no game content. Packs, art, sounds and themes belong to the game that ships them.

## Moving the Go SDK

A Go module's path must match its directory, so `go/` becoming `sdks/go/` changes the import path to `github.com/itsnotyoutoday/cmcp/sdks/go`, needs a new tag (`sdks/go/v0.x.y`), and means gtf, SquatClient and its daemon update their imports and `go.mod` together. Do it in one coordinated step.
