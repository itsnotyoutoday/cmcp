# CMCP: the Cobra MUD Client Protocol

CMCP lets a text game (a MUD, MUSH, MUX or any telnet game) drive real interfaces (consoles, gauges, radar, panels, sound) inside **GMCP**, while the game stays a text game. A client that does not speak CMCP never receives a CMCP message and just plays text.

**Edition 0.2 (alpha).** The stand-alone description of the protocol is **[`spec/CMCP-0.2.md`](spec/CMCP-0.2.md)**. Start there.

This repository holds the protocol and what is needed to implement it. It holds no game. Games, their packs, art, sounds and themes live in the games that ship them (the reference game is `cmcp-evennia`).

## Contents

| Path | What |
|---|---|
| `spec/CMCP-0.2.md` | the master specification: GMCP, negotiation, definitions, scopes, contexts, layouts, data, commands, content delivery, presentation, security, evolution, and the optional file-sharing extension |
| `spec/20-protocol-v2.md`, `spec/21-file-sharing.md` | the detailed design of the 0.2 model and of file sharing |
| `spec/01`-`11`, `19` | reference chapters from the earlier generation (layout pack grammar, art, audio, themes, delivery). Still in force where `CMCP-0.2.md` points at them |
| `schemas/`, `schemas/v2/` | JSON Schema for every message, document and pack format |
| `conformance/`, `conformance/v2/` | test vectors every implementation must pass |
| `examples/` | worked examples of the formats: messages, transcripts, a sample layout pack, sprites, recipes, themes |
| `sdks/` | language SDKs: `sdks/go` (shared by gtf and SquatClient), `sdks/python` and `sdks/c` (planned) |
| `tools/` | schema and vector generators, validators, and the reference models of the tricky rules |

## Tools

```
pip install jsonschema referencing
python3 tools/validate.py        # schemas, examples, packs, expressions, every conformance file
python3 tools/validate_v2.py     # the 0.2 schemas and vectors against the reference model
cd sdks/go && go test ./...      # the Go SDK, including the conformance runner
```

`tools/cmcp_ref.py` and `tools/cmcp_ref2.py` are small references of the tricky rules (framing, merge patch, sequence tracking, scopes, contexts). They are not implementations: where one disagrees with the specification, the specification wins.

## Implementations

- **Servers:** the Evennia reference game (`cmcp-evennia`); CobraMUSH will implement 0.2.
- **Clients:** gtf (terminal) and SquatClient (graphical), both on `sdks/go`.
