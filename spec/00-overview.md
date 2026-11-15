# 0. Overview

CMCP (CobraMUSH Client Protocol) is an out-of-band protocol that a MU* server and a graphical or terminal client speak
inside GMCP, the telnet option every modern MU* client already understands. It lets a game drive real interfaces
(consoles, gauges, radar, damage-control screens, sounds) while the game itself stays a text game: the text pane and
the typed commands never go away.

Version of this document: **CMCP 1** (draft 1, 2026-11-14). Status of every statement is stated where it matters:
*live-verified* (seen on the running CobraMUSH dev game), *component-model* (derived from the engine source),
*proposed* (a design decision of this specification). See chapter 15 for what could not be verified.

## 0.1 Goals

1. **Carry state and actions, not pictures.** The server sends data and semantic events; the client draws.
2. **Strictly separate three planes** (chapter 3): *layout and art packs* (static, versioned, cached), *console control*
   (which screen is active and what it needs), and *live data* (subscriptions, snapshots, deltas).
3. **Never break stock clients.** Any telnet or GMCP client that does not declare CMCP just plays the text game: it never receives a CMCP message (chapter 1). Only the server, gtf and SquatClient are in the conformance scope.
4. **Two clients, one game.** The graphical features are designed for exactly two clients: **gtf** (a terminal of 24-bit-colour UTF-8 cells) and **SquatClient** (WebGL), including a squatter with several attached UI clients of either kind. They are the two *renderer classes* (`cell`, `gpu`, chapter 7.1) and they interpret the same packs and data (chapters 2, 6, 7). What every such client needs is **required**, not negotiated (2.3.1); only audio and a few optional widgets are optional.
5. **The player stays in control.** The real text pane and input bar are never covered; the player picks the theme, the
   sounds and whether remote content is trusted (chapters 6, 9, 10).
6. **Same code path as typed commands.** A click is a command; the server runs it exactly as if it had been typed (chapter 4).

## 0.2 Non-goals of version 1

- Remote code. No Lua or script is downloaded and run in v1 (a jailed-Lua extension is reserved, chapter 9.10).
- Voice, streaming media, video, file transfer other than packs and sounds. (Voice is reserved as a future edition: chapter 17.)
- Replacing GMCP's standard packages (`Char.*`, `Room.*`, `Comm.*`); CMCP coexists with them.
- A web-socket transport (a GMCP-over-WebSocket client such as Evennia's can carry CMCP unchanged; no extra rules).

## 0.3 Terms

| Term | Meaning |
|---|---|
| **carrier** | GMCP (telnet option 201): frames `IAC SB 201 <package> [SP <json>] IAC SE` |
| **package** | a GMCP message name, e.g. `Cobra.Hello`, `Space.Power` |
| **plane** | one of the three kinds of CMCP traffic: pack, console, data (chapter 3) |
| **ship** | the vessel the player is aboard; every data message belongs to a ship and an *epoch* |
| **epoch** | integer that increases each time the player's ship changes; stale messages are dropped (chapter 16) |
| **console** | a station aboard the ship the player *mans* (operations, tactical, science, navigation) |
| **screen** | a UI definition (what widgets, what data, what clicks); `std.operations` is built in, `fspace-std/operations` comes from a pack |
| **theme** | how a screen looks (TNG, Klingon, ...); chosen on the client, the server may only suggest |
| **pack** | a versioned, hashed, cached bundle: layout pack (screens, tokens, sprites), sound pack, art |
| **widget** | a named UI element the client implements (`bar`, `radar`, `joystick`, `textport`, ...) |
| **squatter** | a process that holds the telnet connection and serves attached UI clients (peers) |
| **peer** | a UI client attached to a squatter |
| **era map** | a small JSON file mapping sound events to file names in the player's own local sound folder (no audio inside) |

Requirement words (MUST, MUST NOT, SHOULD, MAY) have their RFC 2119 meaning.

## 0.4 Architecture at a glance

```
   game (CobraMUSH / Evennia)                                  client (SquatClient, gtf, ...)
  ┌──────────────────────────┐                                ┌──────────────────────────────┐
  │ ship sim / fspaced       │                                │ native side (Go)             │
  │  - consoles, power, dmg  │   telnet + TLS                 │  - GMCP codec, CMCP state    │
  │ CMCP module              │ ◄────────────────────────────► │  - seq/merge, pack verifier  │
  │  - handshake             │   IAC SB 201 Cobra.* / Space.* │  - HTTPS fetcher (origin pin)│
  │  - Cobra.Console         │        Sound.*                 │ UI side (WebGL / cells)      │
  │  - data pushes           │                                │  - widgets, themes, sounds   │
  │  - command dispatch      │   HTTPS (packs, sounds)        │  - text pane + input bar     │
  │ static files (packs)     │ ◄────────────────────────────  │    (always present)          │
  └──────────────────────────┘                                └──────────────────────────────┘
```

Text still flows as always (the game's own output, prompts, `dmg stat` as text). CMCP adds a parallel structured channel.

## 0.5 Repository map and reading order

| Path | What |
|---|---|
| `spec/00..16` | this specification |
| `schemas/` | JSON Schema (draft 2020-12) for every message, pack, sprite, recipe, sound pack, era map, hosting index; `index.json` maps package names to schemas; `widgets.catalogue.json` is the machine-readable widget vocabulary |
| `examples/` | one valid example per package (`messages/`), wire transcripts, a reference layout pack with sprite, recipes, sound packs, era maps |
| `conformance/` | byte-exact frames, expression vectors, sequence and ship scenarios, handshake traces, recipe mapping, sound resolution, malformed input, hosting faults |
| `tools/` | `validate.py` (runs everything), `cmcp_ref.py` (reference helpers, not an implementation), generators |
| `assets/sounds/` | the generated CC0 sound set and its manifest (produced by the sound tooling) |

Read 01 to 04 first (they define the wire), 05 for the data, 06 and 07 for what the screens look like, 08 to 10 for
delivery, audio and safety, 12 to 14 if you are implementing. Chapter 15 lists what is undecided.

## 0.6 Conformance

An implementation conforms to a role (server, client, squatter) when it passes the vectors in `conformance/` that
apply to that role and satisfies every MUST of the chapters that mention the role. `python3 tools/validate.py` checks
that the schemas, examples and vectors in this repository are consistent with each other and with the reference
helpers; it does not test your code. Port the vectors to your language: they are plain JSON.
