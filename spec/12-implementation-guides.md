# 12. Implementation guides

These guides say where each implementation attaches to code that exists today. Anything marked *(not verified)* was inferred by reading
source and has not been run.

## 12.1 Evennia (the proof of concept)

Reference: `~/mush/evennia/venv/lib/python3.12/site-packages/evennia/server/portal/{gmcp_utils.py,telnet_oob.py,wire_formats/gmcp_standard.py}`; game dir `~/mush/evennia/testgame` (telnet port 4101, `WEBSERVER_ENABLED=False`, `server/conf/inputfuncs.py` present).

**How Evennia names GMCP packages.** Outgoing (`encode_gmcp`): an internal command name with underscores becomes dotted words, each capitalised (`cobra_damage_stat` → `Cobra.Damage.Stat`); a name **without** an underscore is placed under `Core.` (`power` → `Core.Power`). Incoming (`decode_gmcp`): the package name is lower-cased and dots become underscores; a leading `core_` is stripped (`Core.Supports.Set` → `supports_set`; `Cobra.Hello` → `cobra_hello`). This is why CMCP names are all ≥ 2 segments, each `[A-Z][a-z0-9]*` (1.4): every CMCP package round-trips through Evennia with **no custom mapping**. (`space_ship_status` ⇄ `Space.Ship.Status`, `sound_play` ⇄ `Sound.Play`, `cobra_pack_get` ⇄ `Cobra.Pack.Get`.)

**Emitting.** `session.msg(<internal name>=(args, kwargs))`; for CMCP the payload is an object, so pass it as kwargs:
```python
session.msg(cobra_server=((), {"proto": [1], "server": "Evennia", "max": 16384}))
session.msg(space_power=((), {"seq": 1, "ship": ship.key, "epoch": 1, "full": True, "d": {...}}))
```
With only kwargs the encoder writes `Package {json}`. With exactly one positional arg and no kwargs it writes `Package <json of the arg>` (use this for array payloads). **Do not use a top-level payload key named `options`**: `telnet_oob.data_out` pops it (`kwargs.pop("options", None)`). (*not verified by running*: the exact tuple shape accepted by `msg()` in the installed Evennia version.)

**Receiving.** Define input functions in `server/conf/inputfuncs.py`:
```python
def supports_set(session, *args, **kwargs):      # Core.Supports.Set ["Cobra 1"]  -> args == ("Cobra 1",)
    if any(a.split(" ")[0] == "Cobra" for a in args if isinstance(a, str)):
        cmcp.offer(session)                      # sends cobra_server once; state off -> offered
def cobra_hello(session, **kwargs): cmcp.hello(session, kwargs)
def cobra_cmd(session, **kwargs): cmcp.command(session, kwargs)
def cobra_subscribe(session, **kwargs): ...      # likewise cobra_unsubscribe, cobra_resync, cobra_pack_get, cobra_pack_cancel, cobra_bye
```
An incoming JSON **object** becomes kwargs, an **array** becomes positional args, a scalar one positional arg. Anything with no registered input function goes to Evennia's `default()`; the PoC SHOULD register a `default` that ignores unknown `Cobra.*`/`Space.*` names silently, because the stock default may print an error to the player's text.

**State.** Keep the per-connection CMCP state (chapter 1.6 state, client capabilities, subscription set, per-package `seq`, `rev`, current console, epoch) in `session.ndb` (non-persistent) and the ship/epoch in the account/ship objects. The state machine of `tools/cmcp_ref.py` (`ServerEndpoint`) is the reference.

**Ticks.** Push data from a `TickerHandler`/`Script` at the sim tick, coalescing per package by the subscription `rate_ms` (3.2.3). Build snapshots from the sim objects, never by parsing printed text.

**Framing.** Evennia's `telnet_oob` writes `IAC SB 201 <body> IAC SE` with its own `WILL GMCP` handshake (`protocol.will(GMCP)`); it does not enforce a message size limit and does not double `IAC` bytes (valid UTF-8 never contains one): the PoC enforces `Cobra.Hello.max` itself and keeps chunk sizes within it.
Evennia also has a WebSocket GMCP wire format (`gmcp.mudstandards.org`, `wire_formats/gmcp_standard.py`), so a browser client can later speak CMCP unchanged.

**Static files.** See 8.9 and chapter 13.

**Leaving a ship (3.1.1).** On every way out of a ship (`@tel`/teleport hooks, the transporter's non-ship destinations, evacuation, destruction, `unboard`) send, in this order: a `Cobra.Context` `pop` with reason `left` for every context on the player's stack (special rooms first, `room:shiproom` last, with the OLD ship's id and epoch), then `Cobra.Console` with `ship:{id:"none",name:"No ship",epoch:<old epoch>+1,ai:false}`, `console:null`, `subscribe:[]`, `commands:[]`, `reason:"unmanned"`; and after `Welcome` send the same sentinel (epoch 1) when the player is not aboard. Keep a per-connection epoch counter that the next boarding continues. A context-less client gets only the `Cobra.Console`. Stop all `Space.*`/`Ship.*` pushes for that connection.

**Handling `Cobra.Context.Close`** (3.3.4, `cmcp/session.py` / `commands.py`): look up the context by `key` and `ctx`; unknown or stale → `Reply not_found`; a manned console → run the same code path as `unman` (then send `Cobra.Console` null and pop), a special room/dock/away/event → send the `Cobra.Context` `pop` with reason `closed` and remember a **suppression** for that context (a room: until the player leaves and re-enters; the generic `room:shiproom`: until the next ordinary room; a dock: until the next dock; away: until the next event) so the normal push logic does not immediately re-send it; if the game wants the screen to stay, answer `not_permitted` with a hint. Always send exactly one `Cobra.Reply` with the request `id`.

## 12.2 CobraMUSH (C)

Source: `~/mush/CobraMUSH/src/bsd.c` (telnet and descriptors), `hdrs/mushtype.h` (`CONN_*` flags), `src/space*.c` and `src/funspace.c` (engine and softcode API). Verified by reading:
- The network layer has **telnet and Pueblo only** — no GMCP, MSDP or WebSocket (`docs/AUDIT_AND_WEB_INTERFACE.md` says so too).
- Telnet starts with a probe: `test_telnet()` sends `IAC DO LINEMODE`; a `WILL/WONT` reply runs `setup_telnet()`, which sets `CONN_TELNET` and sends `IAC DO NAWS`, `IAC DO TTYPE`. `handle_telnet()` parses commands; its `WILL` branch asks for the terminal type, `DO` answers `SGA` and refuses (`WONT`) everything else; its `SB` branch handles only `LINEMODE`, `NAWS` and `TTYPE`.
- The terminal type is stored in `d->ttype`; only an **exact, case-sensitive** match against `client_maps[]` (`{"TINYFUGUE", CONN_PROMPT}`, and a `SQUATCLIENT` entry added on the merge branch) sets flags. Only the first answer is kept.
- Output is queued with `queue_newwrite(d, bytes, n)`.

**Hooks to add** (a sketch; code is for the CobraMUSH owner):
1. Constants `TN_GMCP 201`; a new descriptor flag `CONN_GMCP` (and `CONN_CMCP`) next to `CONN_TELNET` (`mushtype.h`), plus a small per-descriptor CMCP struct (state, client caps, subscription list, per-package `seq`, `rev`, epoch, last console).
2. In `setup_telnet()` append `IAC WILL GMCP` (`ff fb c9`) to `extra_options`.
3. In `handle_telnet()`: `DO` + `TN_GMCP` → set `CONN_GMCP`, do **not** answer `WONT`; `DONT/WONT` + `TN_GMCP` → clear it and the CMCP state; `SB` + `TN_GMCP` → a new branch that reads the body.
   **Careful:** the existing skip loop (`while (*q < qend && **q != SE) (*q)++`) stops at a *bare* `0xF0`, but `0xF0` is the first byte of 4-byte UTF-8 sequences (emoji). The GMCP branch MUST scan for the two-byte `IAC SE`, collapse `IAC IAC` to one `0xFF`, cap the body at the negotiated limit while still consuming to `IAC SE`, then call `cmcp_receive(d, package, json)`. Do not reuse the TTYPE branch as is.
4. `cmcp_send(d, package, json)` builds the frame (doubling any `0xFF`, though UTF-8 JSON has none) and calls `queue_newwrite` then `process_output`.
5. On `Core.Supports.Set` containing `Cobra`: send `Cobra.Server`; on `Cobra.Hello`: validate, answer `Cobra.Welcome`; keep the state machine of 1.6.
6. **Reboot persistence.** The dump code saves per-descriptor fields (`d->ttype` etc. under `RDBF_*` flags). CMCP state is cheap to rebuild: after a reboot send `Cobra.Server` again for any descriptor with `CONN_GMCP` and let the client re-Hello.
7. **Game side.** `man`/`unman` (and the code that prints "You take charge of the Operations Console controls.") calls `cmcp_console(player, console)`; the ship's data comes from the space engine (the in-process `space_timer()` at 1 Hz today, or the `fspaced` daemon the architecture notes propose, which pushes events). Expose to softcode only what is needed (for example `cmcp_event(player, type, json)`); the command dispatcher for `Cobra.Cmd` MUST call the same function that the typed command calls (4.3 step 10), with the player as executor so flags and locks apply.
8. **Hosting.** There is no HTTP server in the source: packs and sound files are served by an external static server (8.9, Q5).
9. **Prompts.** The existing `@prompt` mechanism (`CONN_PROMPT` from the `TINYFUGUE` TTYPE match) is unrelated and stays.

## 12.3 The shared Go core (gtf and SquatClient)

**Rule (project policy): protocol parsing and CMCP logic live in one shared library; each client only adds rendering and UI.** A new Go module in this repository's `go/` tree (module path to be chosen; no dependency on either client) provides:

| Package | Responsibility |
|---|---|
| `cmcp/frame` | GMCP body encode/decode, package-name check, limits (chapter 1); the existing telnet machines already deliver bodies (below) |
| `cmcp/msg` | typed messages generated from `schemas/` |
| `cmcp/session` | client and server endpoint state machines (1.6), capability handling, console state (`ClientModel` semantics), command table, id mapping for squatters |
| `cmcp/data` | per-package store: sequence tracker, merge patch, resync scheduling, epoch handling (3.2) |
| `cmcp/pack` | pack verification, schema validation, expression parser/evaluator (6.8), token resolution and `tint`/`bind` evaluation for sprites (7.2.3), view selection, projection and apparent size (7.7, 7.8), raster decoding, cache keyed by host+hash |
| `cmcp/audio` | sound-map resolution (9.8), era selection, recipe parser and value mapping, mulberry32 |
| `cmcp/fetch` | the origin-pinned HTTPS fetcher with all limits (8.4) and fault handling |
| `cmcp/conformance` | a runner that executes every file in `conformance/` against the library |

**Where it attaches today.**
- *SquatClient's engine* (`squatClientDaemon/pkg/telnet`): the byte machine already parses `IAC SB 201` into `EvGMCP` events (package + JSON), already sends `Core.Hello` and **`Core.Supports.Set ["Cobra 1"]`** when GMCP turns on, and `engine/session.go` `onGmcp` already fires a Lua event and publishes a `gmcp` message on the squatter bus. The CMCP session plugs in at `onGmcp` (client side) and writes frames through the existing `telnet.GMCP(pkg, json)` helper.
- *gtf* (`gtf/internal/net/proto/gmcp`): the handler declares `DefaultSupports = ["Char 1","Room 1","Comm 1","Core 1","Group 1","Client.Media 1"]` and emits `telnet.Message{Proto:"gmcp"}`; CMCP needs **`"Cobra 1"` added** to that list (when CMCP is enabled in settings) and a consumer of those messages. gtf already exposes the data to scripts (`gmcp_get`, `gmcp_json`, `gmcp_send`), which stays.
- *Squatter relay* (`gtf/internal/squatter`, `squatClientDaemon/pkg/wire`): peers already receive GMCP as events and can send `gmcp.send`; the `cmcp` SWP feature of 2.7 adds the capability announcement, per-peer subscriptions and id rewriting.

**Client rendering.**
- *SquatClient*: the existing WebGL scene renderer and the Lua theme renderers (trusted local code, selected by the player's theme) implement widgets; the pack is interpreted in Go/TypeScript, bindings drive scene ops. The built-in `std.*` screens are the current LCARS consoles (`sens`, `eng/power`, `tac`, `dc/damage`, `ops/operations`) re-expressed against this protocol; their commands (`dmg assign`, `power`, `hatch`, `dd`, `tractor ...`) are exactly the verbs of 4.8. The real text pane and input bar invariants of SquatClient's graphics host are unchanged.
- *gtf*: the interaction model of **6.12** (keyboard-first focus mode, mnemonics, no Shift/Alt arrows, optional verified mouse) and the layout hints of 6.13 apply to its cell renderer. `/layout` and `/panel` plus the `{radar} {scope} {ansi} {canvas}` widgets implement the cell versions; vector sprites use `internal/raster` (commit `e8ff9ce`, the `/sprite`, `{sprite NAME}` and `/canvas sprite` commands), whose JSON form is the CMCP sprite format (7.2; differences and actions in 7.2.4).

## 12.4 Implementation order that keeps everything testable

1. `cmcp/frame` + conformance runner on `frames.json`/`malformed.json`.
2. `cmcp/session` + `cmcp/data` against `handshake.json`, `seq.json`, `scenarios.json`.
3. The Evennia PoC server emitting those messages (chapter 13): now a real client can connect.
4. `cmcp/pack` (expressions, sprites) against `expr.json`, `raster.json`; render the reference pack.
5. `cmcp/audio` against `sound-resolution.json`, `recipe-params.json`; sounds from `assets/sounds/`.
6. `cmcp/fetch` and the `cmcp-host` tool against `faults.json`.
7. CobraMUSH hooks last, against the same transcripts.

## 12.5 Player settings (the list a client implements)

| Setting | Values | Default | Where specified |
|---|---|---|---|
| `theme_mode` | `ship` \| `fixed` | **`ship`** | 6.6, 19.9: follow the ship's suggested theme, or use the player's own |
| `theme` | a theme id | `tng` (`plain` in gtf) | 6.6: the player's console theme; used in `fixed` mode and as the `ship`-mode fallback |
| `alert_recolour` | `theme` \| `full` \| `edge` \| `off` | **`theme`** | 19.3, 6.17: how much recolours on alert; `theme` uses the theme's own field |
| `alert_pulse` | `theme` \| `on` \| `off` | **`theme`** | 19.3, 6.17: the red-alert pulse (default on in every theme); `off` is steady, `on` forces it |
| `alert_ambient` | `theme` \| `on` \| `off` | **`theme`** | 6.17.1: the alert on every screen aboard (room, dock, away), not only console screens |
| `hit_shake` | `theme` \| `on` \| `off` | **`theme`** | 6.18: the display shakes on a hit (reduced motion: never) |
| `textport_layout` | `auto` \| `left` \| `right` \| `stacked` | **`auto`** | 6.13.1: auto = text on the left with one widget column on the right from 120 columns (cell) / 1100 px (gpu), stacked below; `right` mirrors; `stacked` forces |
| `textport_default` | `compact` \| `balanced` \| `large` | `balanced` | 6.13.1 |
| `max_cols` (theme/layout field, not a setting) | 60-120 | 80 | 6.13.1: width cap of the side-layout textport |
| key bindings | cell: Tab on an empty line or F2 enters focus mode on the screen menu (Shift+Tab: last panel), Up/Down/Enter in the menu, F3 LOG toggle, F4 screen off, F5 alert chooser, `[` `]` `1`-`9` secondary aliases; gpu: Alt+M menu, Alt+A alert, Alt+digit / Alt+`[` `]` | rebindable | 6.12-6.15 |
| `start_collapsed` | bool | off | 6.13.1: begin with the CMCP screen hidden |
| `era`, sound folder, `bell`, volume | | see 9.8, 10 | chapters 9 and 10 |
| `pack_consent` | `ask` \| `always` \| `never` | **`always`** | 8.8, 10: accept packs of the game's own origin automatically (still verified), ask first, or refuse all |
| `dev_force_theme_download` | bool, developer only | **off**, absent from release builds | 19.10: prefer a downloaded theme pack of the selected id over the embedded copy regardless of version |
