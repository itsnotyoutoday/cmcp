# CMCP Python SDK (not started)

Goal: a server-side library for Python games: framing, the handshake and negotiation, definitions, scopes, contexts, data streams with sequence rules, the command catalogue, and pack hosting helpers. It must pass `conformance/` and `conformance/v2/`.

Starting points: `tools/cmcp_ref.py` and `tools/cmcp_ref2.py` (reference models of the tricky rules), and the Evennia game `cmcp-evennia` (`world/cmcp/`), which is the first real consumer and the likely source of the first extraction.
