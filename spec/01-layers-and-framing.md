# 1. Layers, negotiation and framing

## 1.1 The layers

| Layer | What | Changed by CMCP? |
|---|---|---|
| 0 | TCP, optionally TLS (SquatClient, gtf and tf support TLS; CobraMUSH has an `ssl_port` setting, off by default) | no |
| 1 | telnet option negotiation (`IAC WILL/WONT/DO/DONT`) | adds nothing: GMCP (201) is a standard option |
| 2 | identity and basic capabilities: the **TTYPE cycle** and MTTS | no |
| 3 | GMCP frames (`IAC SB 201 ... IAC SE`) carrying `Package.Name {json}` | carrier only |
| 4 | **CMCP** messages: `Cobra.*`, `Space.*`, `Sound.*` | this specification |

CMCP MUST NOT require any change to layers 0 to 2, and a client that never reaches layer 4 plays the game as text.

## 1.2 Layer 2: what the TTYPE cycle is for (unchanged)

The server asks for the terminal type repeatedly; each `IAC SB TTYPE SEND IAC SE` gets the next answer in the client's list.
SquatClient, squatterd and gtf answer, in this order (this is today's behaviour and stays):

| Ask | Answer | Purpose |
|---|---|---|
| 1 | `TINYFUGUE` | CobraMUSH reads only the first answer, and the exact upper-case match against its `client_maps` table turns on `@prompt` (`CONN_PROMPT`) |
| 2 | the terminal (`xterm-256color`, ...) | ANSI and colour depth |
| 3 | `MTTS <n>` | the MTTS bit field (ANSI, UTF-8, 256 colours, truecolor, ...) |
| 4 | `GTF` or `SQUATCLIENT` | the real name, for servers that read the whole cycle |

CMCP does **not** use TTYPE to learn anything about graphical ability. The name may be logged. Everything CMCP needs comes from layer 4.

## 1.3 Layer 1: how "GMCP is on" is established

GMCP is an ordinary telnet option, negotiated like NAWS or TTYPE, independent of the TTYPE cycle:

```
Server → IAC WILL GMCP      ff fb c9     "I can send GMCP. Do you want it?"
Client → IAC DO   GMCP      ff fd c9     "Yes."      → GMCP is ON for this connection
     or  IAC DONT GMCP      ff fe c9     "No."       → GMCP is OFF
```

- The server keeps a per-option state for the connection. "GMCP is on" means exactly: the server has seen `IAC DO 201` after its `IAC WILL 201`, and has not since seen `IAC DONT 201` / `IAC WONT 201`.
- If the client never answers, GMCP is off. A server SHOULD stop waiting after 10 seconds (it need not send anything).
- A client that implements GMCP MUST answer `IAC DO 201` to `IAC WILL 201`. It SHOULD send `Core.Hello` and `Core.Supports.Set` immediately after (SquatClient's engine already does: `Core.Hello {"client":"SquatClient","version":...}` and `Core.Supports.Set ["Cobra 1"]`).
- Both sides MUST accept the negotiation in any order relative to TTYPE, NAWS and CHARSET.
- Option state changes (`WONT`/`DONT`) while CMCP is READY end CMCP for the connection (state OFF) and drop all CMCP state.

Note for CobraMUSH implementers: the server does not send any `WILL` today; it first probes `IAC DO LINEMODE` (`test_telnet`) and
only on a reply enters telnet mode and sends `DO NAWS`, `DO TTYPE` (`setup_telnet`). `IAC WILL GMCP` belongs with those (chapter 12.2).

## 1.4 Layer 3: the frame

```
IAC SB 201  <body>  IAC SE            bytes: ff fa c9 ... ff f0
body  = package-name [ SP json-text ]
```

1. `package-name` is ASCII matching `^[A-Z][a-z0-9]*(\.[A-Z][a-z0-9]*)*$`, at most 64 bytes.
   Rationale: each segment is one capitalised lower-case word. This is exactly the form servers such as Evennia generate from
   internal names (`cobra_damage_stat` ⇄ `Cobra.Damage.Stat`), so no implementation needs a custom name mapping. Names with
   underscores, upper-case inside a segment (`PackGet`), or a single segment under no namespace are invalid in CMCP.
2. After the name there is either nothing, or one space `0x20` followed by JSON text. A body that ends after trailing spaces counts as "no payload".
3. `json-text` is one JSON value (RFC 8259), encoded as UTF-8. Objects are the norm for CMCP messages; arrays and scalars are legal (`Core.Supports.Set` carries an array).
4. **IAC doubling.** Every `0xFF` byte inside the body MUST be sent as `ff ff` and receivers MUST collapse `ff ff` to `ff` before parsing. Valid UTF-8 never contains `0xFF`, so a conforming sender never produces it from JSON text; a decoder that sees one after collapsing MUST reject the message as `bad_utf8` (vector `undoubled-ff`).
5. **Terminator.** The body ends at the first `IAC SE` pair (`ff f0`). A lone `0xF0` byte is data, because it is the lead byte of 4-byte UTF-8 sequences (emoji); a decoder that scans for a bare `0xF0` is wrong (vector `utf8-f0-byte`). `IAC` followed by anything other than `IAC` or `SE` inside a subnegotiation is a protocol error: drop the frame (vector `iac-inside-subneg`).
6. Senders SHOULD produce compact JSON (`separators=(",",":")`, UTF-8 not escaped to `\uXXXX`); receivers MUST accept any valid JSON. Byte-exact vectors use the compact form.

### 1.4.1 Size limits

- Each side announces the largest body it accepts: the server in `Cobra.Server.max`, the client in `Cobra.Hello.max`. Allowed range 4096 to 1 048 576; default when absent 16 384. The limit is the length in bytes of the body after IAC collapsing.
- A sender MUST NOT send a larger body. A receiver that gets one MUST discard it (reading on to `IAC SE` without buffering more than its limit) and MUST keep the connection (vector `oversize-then-recover`).
- Chunked pack delivery (chapter 8) exists because packs exceed these limits.

### 1.4.2 Compression and ordering

MCCP2 (telnet option 86), when negotiated, is transparent to CMCP. TCP keeps frames in order; CMCP additionally numbers each data stream (chapter 3), so a conforming receiver also copes with a squatter or proxy that drops or reorders.

## 1.5 The gate: no CMCP before the client asks

1. A server MUST NOT send any `Cobra.*`, `Space.*` or `Sound.*` package unless the client has declared CMCP:
   `Core.Supports.Set` or `Core.Supports.Add` contained an entry whose first word is `Cobra` (`"Cobra 1"`, or `"Cobra"` which a v1 server reads as `"Cobra 1"`).
2. After that declaration the server sends `Cobra.Server` (the offer). A client MUST NOT send `Cobra.Hello` before it has received `Cobra.Server`; it chooses the protocol version from it.
3. A server MUST ignore (no reply of any kind) any `Cobra.*` message from a connection that has not declared CMCP, and MUST NOT disclose that CMCP exists (vector `stock-client-unaffected`).
4. `Core.Supports.Remove` with an entry whose first word is `Cobra` ends CMCP (state OFF); a later `Core.Supports.Set` offers again.
5. Standard GMCP packages the client did declare (`Char`, `Room`, ...) are unaffected; a game MAY keep sending them.

## 1.6 Connection state machine

Server side (per connection):

| State | Meaning | Event → next state, action |
|---|---|---|
| `off` | GMCP off, or CMCP not declared | `DO 201`: gmcp_on. `Core.Supports.*` declaring Cobra (gmcp_on) → `offered`, send `Cobra.Server`. Anything `Cobra.*`: ignore. |
| `offered` | offer sent, waiting for Hello | `Cobra.Hello` with a version in common → `ready`, send `Cobra.Welcome`. No common version → `closed`, send `Cobra.Bye{no_common_version}`. `Cobra.Cmd`/`Subscribe`/`Resync` → reply `Cobra.Error{not_ready}`. 10 s without Hello → `off` (the client may declare again). |
| `ready` | CMCP running | `Cobra.Hello` again (capabilities changed) → send a fresh `Cobra.Welcome`, stay `ready`. `Cobra.Bye` → `closed`. `Core.Supports.Remove Cobra` or `DONT 201` → `off`. |
| `closed` | CMCP ended for this connection | everything ignored until reconnect |

Client side:

| State | Event → next state, action |
|---|---|
| `off` | `WILL 201` → send `DO 201`; send `Core.Hello`, `Core.Supports.Set ["Cobra 1"]` → `declared` |
| `declared` | `Cobra.Server` with a common version → send `Cobra.Hello` → `hello_sent`. No common version → send `Cobra.Bye{no_common_version}` → `closed` |
| `hello_sent` | `Cobra.Welcome` → `ready` |
| `ready` | capability change → send `Cobra.Hello` again; `Cobra.Bye` → `closed` |

The vectors in `conformance/handshake.json` encode these tables and are run against the reference endpoints in `tools/cmcp_ref.py`.

## 1.7 Error handling at the frame level

A frame that cannot be decoded (bad UTF-8, bad JSON, bad package name, oversize, truncated) is dropped. No reply is sent, because no request id can be trusted. The receiver SHOULD log it at debug level with the package name when one was readable. CMCP state does not change. More than 20 such frames in 10 seconds MAY be treated as `protocol_error`: send `Cobra.Bye{protocol_error}`.

A message that decodes but has the wrong shape (missing required field, wrong type, unknown enum value) is handled by the receiver of that message according to its chapter: requests get a `Cobra.Reply` or `Cobra.Error` with `bad_request`/`bad_args`; data messages are dropped and cause a `Cobra.Resync` for that package. Unknown optional fields are ignored (chapter 11).
