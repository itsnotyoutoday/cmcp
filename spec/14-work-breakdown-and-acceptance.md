# 14. Work breakdown and acceptance

Everyone builds against this repository: the specification, `schemas/`, `examples/`, `conformance/`, and `python3 tools/validate.py` (which must stay green).
Policy reminders: protocol logic lives in the **shared Go core** (L); clients add rendering only; nothing is pushed, tagged or released by an implementer without the owner's say-so; commit messages carry no attribution lines.

## 14.1 Workstreams

| ID | Workstream | Owner repo/dir | Delivers | Depends on |
|---|---|---|---|---|
| **L** | Shared Go core `cmcp/*` (12.3) and the conformance runner | `cmcp/go/` | frame, msg (generated from schemas), session, data, pack (expr, sprite, raster, half-block), audio (resolve, recipe), fetch; runner for every `conformance/*.json`; all green | spec only |
| **E** | Evennia PoC game (13): sim, 100 AIs, consoles, text commands in real formats, CMCP server side, boarding, AI mode, sounds events, static hosting layout | `~/mush/evennia/testgame` | the game; Python tests that replay `conformance/` | spec; L not required |
| **G** | gtf client: CMCP enable (`Cobra 1`), peers via squatter, cell renderer for widgets, sprite rasteriser, settings (`theme_mode` ship|fixed, `theme`, `textport_default`, start collapsed, bell, era, local sound folder path), `std.*` cell screens, scripting access | `~/mush/squat/gtf` | gtf passes the acceptance scenarios (E1-E12) with the cell renderer | L |
| **S** | SquatClient: CMCP session in the engine (`onGmcp` plug-in), WebGL widgets via themes, built-in `std.*` screens re-expressed on the protocol, pack interpreter, per-session surfaces (already), audio engine (samples + recipes + era maps + local folder + categories), Settings (theme/era/folder/volumes), squatter relay peers | `~/mush/squat/squatClient`, `squatClientDaemon` | passes E1-E12 for all four packs | L |
| **P** | The five layout packs: `fspace-std`, `fspace-federation`, `fspace-klingon`, `fspace-romulan`, `fspace-ferengi` (JSON screens + tokens + sprites per empire, sound pack references) | `cmcp/packs/` (new) | packs that validate (`tools/validate.py`), render in both clients, and carry per-ship sprites with damage zones | spec 6, 7; renderers from S, G for review |
| **A** | Audio: sound pack per empire (CC0 or generated; manifest with provenance), era maps for tos/tng/ds9/voy/klingon/romulan/ferengi (names only), recipes, a better `red_alert` if the generated one does not convey alarm | `cmcp/assets/` | `sound-pack.json` per empire, era maps, tools; no third-party audio | spec 9 |
| **V** | `svg2sprite` (7.10): SVG → sprite JSON converter with `--check` using the rasteriser; the SVG subset, markers and warnings as specified; plus any rasteriser adjustments listed in 7.2.4 | `cmcp/tools/` (Go or Python) | the tool, golden SVG→JSON tests, the reference ship sprites authored in a vector editor and converted | spec 7; gtf's `internal/raster` |
| **T** | `cmcp-host` (8.6): static + FastCGI modes, local TLS, fault injection, JSON logs | `cmcp/tools/` or a Go module | the tool; its fault modes drive `conformance/faults.json` | spec 8 |
| **W** | SWP extension `cmcp` for squatter peers (2.7) | squatter docs in gtf and squatClientDaemon | the message definitions, id rewriting, snapshot replay, role rules | spec 2.7 |
| **C** | CobraMUSH hooks (12.2) | `~/mush/CobraMUSH` (owner) | `WILL GMCP`, SB reader, state machine, console hooks, data from the space engine | the PoC proving the protocol |

Conformance scope: **the server** (the Evennia PoC, later CobraMUSH), **gtf** and **SquatClient** only. Stock telnet/GMCP clients are covered by one server-side test (E2: nothing CMCP is ever sent to them); no other client is tested.

Order that unblocks the most: **L** (frames, session, data) and **E** in parallel → G and S → P and A and T → W → C.

## 14.2 Interfaces between the workstreams

- E ⇄ clients: the wire (chapters 1-4, 16) and the packs/sounds it serves over `assets` (8). E exposes the four ships with ids `ss-booty-king`, `kdf-bortas`, `rse-valdore`, `fma-daimon`.
- L ⇄ G, S: Go API of `cmcp/session` (events in: frames, user actions; events out: UI model updates, frames to send); the UI model is a plain struct of the active screen, the merged data documents, the console state, sound requests.
- P ⇄ L: packs are validated by the schema and by `cmcp/pack` (expression parse, limits) at load.
- A ⇄ L: `sound-pack.json` and era maps consumed by `cmcp/audio`.

## 14.3 End-to-end scenarios

Each scenario is run for each client (S, G, and G/S through a squatter with two peers) against E, and **for each of the four empires** (ship, pack, theme, era) where marked ★. A scenario passes only if its expectations hold *and* the text pane and the real input bar worked throughout.

| # | Scenario | Steps | Must hold |
|---|---|---|---|
| E1 | **Handshake** | connect; negotiate; `Core.Supports.Set ["Cobra 1"]` → `Cobra.Server` → `Cobra.Hello` → `Cobra.Welcome` | states per 1.6; `Welcome` lists packages, commands, packs; version choice; vectors of `handshake.json` replayed |
| E2 | **Stock client unaffected** | a stock GMCP script client declares `["Char 1","Room 1"]`, plays | zero `Cobra.*`/`Space.*`/`Sound.*` frames sent to it (transcript 02) |
| E3 ★ | **Man console → screen switch → data stream** | `man opera` | `Cobra.Console` (manned) precedes data; screen appears (pack screen if cached else built-in); implicit packages stream with `seq` from 1; `unman` ends the stream and clears the screen |
| E4 ★ | **Click → reply → data change** | in damage control click team 3 then `Port_Nacelle` | client echoes `dmg assign 3=Port_Nacelle`; `Cobra.Cmd` sent with the right epoch; `Cobra.Reply ok`; game text shows the normal output; `Space.Damage.Teams` delta updates the screen; same result as typing the command |
| E5 | **Errors** | send `dmg.assign` from the tactical console; send an invalid arg; exceed the rate; unknown verb | `not_available` (with the game's text and `hint_cmd`), `bad_args`, `rate_limited`, `unknown_cmd` per 4.3 order; UI shows the hint |
| E6 | **Pack download, cache, update** | fresh client: `Welcome.packs` with an uncached pack; inline path (≤ 64 KiB) and HTTPS path (via `cmcp-host`); restart client; publish version 1.0.1 | built-in screen first; consent prompt once; verified, validated, switched; second launch uses the cache without fetching; a patch update from the same key applies silently; a major bump prompts; a corrupted copy on disk is re-fetched; **theme packs: the client fetches only the rendition for its `render.kind` (`frontier` inline, `frontier-grand` gpu over HTTPS with its cell rendition inline), a combined packref is extracted, a hash/size mismatch falls back, `klingon` 1.0.1 overrides the built-in 1.0.0 and 1.0.0 does not, `dev_force_theme_download` forces the pack (vectors `themes.json`)** |
| E7 | **Hosting faults** | every case of `faults.json` through `cmcp-host` fault modes | per case: bad data dropped, previous pack/built-ins stay, session unaffected, no prompt for unverified content, log line present |
| E8 | **Sound event → audio** | alert on/off, phaser, torpedo hit with damage, shield hit with facing | `Sound.Play` resolves by 9.8 (local → pack sample → recipe → bell → silence); loop keyed alert escalates through stages; `Sound.Stop` plays the stand-down; volume/mute/category settings work; gtf: no sound, bell only if enabled |
| E9 | **Resync after a dropped seq** | proxy drops one delta of `Space.Power` | client detects the gap, sends one `Resync`, drops deltas until the full arrives, state equals the server's; no more than one resync per second |
| E10 | **Squatter with two peers** | a GUI peer and a TTY peer attach to a squatter; one attaches late; one clicks a command; one detaches | combined `Hello` updated on attach/detach; late peer gets cached `Welcome`/`Console`/full snapshots; ids rewritten; reply routed to the right peer; viewer role cannot send commands |
| E11 ★ | **Ship hop** | the four-ship hop of 16.8 | per hop: reset, new pack/sound/theme handling (built-in first), stale messages dropped, theme and era follow `theme_mode` `ship` (default) / `fixed`, vectors of `scenarios.json` replayed |
| E12 ★ | **AI takeover with a screen open** | `ship.ai on` on the ship being watched; click FIRE during the race; `ship.ai off` | screen stays, data flows, no commands offered, the raced command gets `ship_on_ai`, control returns |
| E13 | **Console taken by someone else** | a second player takes the console | read-only screen with the other's name, `console_taken`, stream reduced; recovers on re-man |
| E14 | **Local sounds** | local folder with a partly filled `tng/` set; era `tng`, then `klingon`; empty folder | resolution per `sound-resolution.json`; nothing uploaded; no network access caused by the local folder |
| E15 | **Themes and layout** | each theme in S and `plain` in G on all screens | same data, same commands; text pane never covered; keyboard-only operation; the geometry test (no decorative layer over a control or text); every core widget present in both classes; optional widgets (`joystick`, `scope`, `lights`) advertised in `Hello.widgets` only by the clients that implement them; in the `cell` class every screen is operable **keyboard-only** (focus mode, mnemonics, `focus.json` and `mnemonics.json` replayed) and each action echoes its typed form; `Hello.input.mouse` is true only when mouse events were verified; `layout.cell`/`layout.gpu` hints applied; reflow never takes the textport below the 6.13.1 floors (`textport.json` replayed at 80×24, 120×40, 1100×720, 1600×900); **every reference theme (`tng soft ops klingon romulan tos ferengi`) and the test themes `frontier` and `frontier-grand` run in their client's class from their rendition file (a cell client never fetches the gpu rendition), a theme without the client's part is not selectable and falls back; the LOG toggle and the screen-off toggle are checked on every theme** (the toggle is prominent and keyboard-reachable; the textport tweens (gpu 250–400 ms eased, cell stepwise 150–250 ms, instant under reduced motion or a slow terminal) and lands on the exact target rectangle; the three `textport_default` settings meet their floors; expanded textport ≥ 80%, panels collapse to a strip and restore, state remembered across console switches, data keeps applying while off, `start collapsed`) |
| E27 | **Helm without a joystick** | in gtf (no joystick) run the helm screen: type a bearing, step +/-5, set speed and warp, plot a course to a contact, engage, stop, dock and undock; in SquatClient do the same with the joystick and with `helm-controls` forced | every action reachable through `helm-controls` alone and sent as `helm.heading`, `helm.speed`, `helm.warp`, `nav.plot_to`, `nav.engage`, `helm.stop`, `helm.dock`, `helm.undock`; the screen never needs the joystick |
| E18 | **Context stack** | enter the Transporter Room → the `transporter` screen and its packages; man Operations on top → Operations screen, room data still live; unman → back to the room screen; walk out → plain text view; walk through three rooms quickly; disconnect and reconnect; board another ship | `contexts.json` replayed; reference counts correct (no data dropped while another context needs it); stale pops ignored; rapid changes coalesced by the server (one `set` or no flicker); everything cleared on disconnect and ship hop |
| E19 | **Transporter** | select a destination, lock, assign pads, move both sliders, hold ENERGIZE, watch progress, abort one cycle, recall a team; try with shields up, out of range, low power, cooling down | blocked reasons shown verbatim; `Space.Transporter` deltas drive the pad diagram, bars and sliders; hold-to-confirm needed; success/failure reflected in `Crew.Away`/`Crew.Medical`; `transporter_energize` / `lock_*` sounds |
| E20 | **Orders, requests, designation** | the captain issues an urgent order; the recipient sees it highlighted and acknowledges, completes it; tactical requests power; engineering accepts and reroutes; science designates a target | every console's board and the viewscreen reticle follow; `orders.json` transitions and errors; `order_new`/`request_new`/`target_designated` sounds |
| E21 | **Science to tactical** | science analyses a contact; tactical sees the weaknesses and exploits one | `Space.Analysis` progress and findings; the exploit bonus applied by the server |
| E22 | **Comms** | an incoming hail; answer; negotiate to a treaty; the captain pushes the hail to the viewscreen; announce | portrait, dialogue, options, `Comms.Treaties`, viewscreen `hail` mode, announcement in every log |
| E23 | **Medical and efficiency** | casualties from combat; triage and assign teams | roster efficiency drops and recovers; `casualty` sound; medical screen state |
| E24 | **Boarding** | an enemy boarding; the `event:boarding` context; deploy teams, seal decks, lockdown | the security screen pushed for those who can act, popped on expiry; intruders/atmosphere update |
| E25 | **Roles and handoff** | a player leaves a role (AI takes it); another takes it; the captain relieves, assigns, sets AI modes | `roster.json` results; `console.ai` shown; pending orders handed over |
| E26 | **Rooms and away** | sickbay, engineering, cargo, brig room screens; join an away team | the matching screens and verbs; `away.*` permissions |
| E17 | **Sprites and the viewscreen** | render `marauder` in all three views in S and G; run `sprite-parity.json`; `views.json`; a scripted fly-by (a contact turning from head-on to tail-on) on the viewscreen; zone tints follow `Space.Damage.Stat`; glows follow power; `fire`/`hit`/`destroyed` events draw their effects | parity bounds met; view switches at the specified angles; apparent size and projection follow `views.json`; effects drawn and skipped under reduced motion |
| E16 | **Hostile server** | a test server sends oversize/malformed frames, a bad expression pack, a 50-voice recipe, huge sprites, a cross-origin pack URL | per chapter 10: rejected whole, session continues, nothing fetched from the other origin |

## 14.4 Definition of done

- `python3 tools/validate.py` green; the language runners of L green on every vector file.
- E1-E16 pass (★ for all four empire packs) in S and G; E10 with two peers.
- Every message the PoC sends validates against its schema (a validating test shim in E).
- No third-party audio or art in any repository or release; every sound file has provenance in its manifest.
- Open questions that the work resolves are answered in chapter 15 and, where they change the protocol, in the chapter they affect.

## 14.5 The four empire packs (deliverables of the later wave)

`cmcp/packs/fspace-federation`, `fspace-klingon`, `fspace-romulan`, `fspace-ferengi`: each is JSON screens (`operations`, `power`, `damage`, `sensors`, `tactical`, `helm` — same ids as `fspace-std` so a screen id maps across empires), **theme tokens** (palette and font names matching the client themes `tng`, `klingon`, `romulan`, `ferengi`), **sprites** (the empire's ship classes with damage zones and engine anchors bound to `Space.Damage.Stat` and `Space.Power`), `sound_pack` references, and per-screen `suggest_theme`. They are original art. The packs MAY also provide screens for `command`, `communications`, `medical` and `security`; where they do not, the built-in `std.*` screens are used for those four stations. The Federation-like pack may be `fspace-std` with a different `id` and tokens. Acceptance: validate green, render in both clients, and E11/E12 with the four ships.

## 14.6 What the implementers need from the crew-game design (chapter 18)

| Who | Needs | Where |
|---|---|---|
| **E** (Evennia server) | the nine console ids and context rules; the verb catalogue with permission tokens and the processing order; every data document, rate and subscription matrix; the order and roster state machines; the transporter model and its blocking reasons; hail dialogue shape; casualty/efficiency rules; AI crew modes; sound events and scene effects; `Cobra.Commands` chunking | 3.3, 4, 18.2 to 18.8, 18.10, `schemas/`, `conformance/{commands,contexts,orders,roster}.json` |
| **P** (packs) | the screen list and layouts (the reference pack `fspace-crew` validates and is the starting point); art keys and class labels (7.8); `contact_tint`/`contact_bind`; the `scenes` including `target`/`tactical`; the new widgets; sound maps for the new events; `planets.art` | 7.2.3, 7.8, 18.9, 18.10, `examples/packs/fspace-crew` |
| **G, S** | the context stack and reference counts; new widgets and `hold_ms`; `Cobra.Commands`; `console.ai`; order board interactions; per-room screens; the built-in `std.*` list | 3.3, 2.3.1, 6.4, 18.2.1, `conformance/contexts.json` |
| **L** (Go core) | `Cobra.Context`, `Cobra.Commands`, the stack/refcount model, `validate_cmd` order, `order_step`, `roster_step` | `tools/cmcp_ref.py` is the executable reference |
| **W** (squatter peers) | the `cmcp` SWP extension of 2.7.1 | 2.7.1 |
