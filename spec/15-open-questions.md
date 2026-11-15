# 15. Open questions and what could not be verified

Nothing here was decided silently. Each item says what is open, what the specification assumes meanwhile, and who can close it.

## 15.1 Questions

| # | Question | Assumed meanwhile | Owner |
|---|---|---|---|
| **Q1** | **Rights to the game's space engine.** *Resolved:* the project owner has developed CobraMUSH since 1997 and **owns all rights** to it, including the space engine. The earlier note in `docs/AUDIT_AND_WEB_INTERFACE.md` (finding 5) is therefore not a blocker for this specification or for publishing it. The licence under which CMCP and its reference code are released is the owner's later decision. | none | project owner |
| **Q2** | **Units of `Requested Power` and `Unit Power`** in `pg <group>` (printed as `45000.0`, `300000.0`, no unit). | watts (`requested_w`, `unit_w`) | CobraMUSH owner |
| **Q3** | **Meaning of a contact's `Facing` string** (`lP:la`, `-A:LP`, `AF:AS`) in `srs`. | shown verbatim (`facing`); no client interprets it | CobraMUSH owner |
| **Q4** | **Tactical, Navigation and Science consoles' real commands.** *Resolved by design:* with the owner's full creative licence, chapter 18 defines these consoles, their verbs, packages and screens (all marked `designed`); the verbs that exist in the live game keep their exact typed forms. Matching a future real implementation to these designs is a CobraMUSH-side task. | chapter 18 | CobraMUSH owner |
| **Q5** | **Production hosting of pack and sound files.** Not an open question for now: testing uses the local `cmcp-host` (workstream T; static or FastCGI mode, local TLS). Production hosting (an external web server for CobraMUSH, a gateway later) is a later decision. | `cmcp-host` | project owner |
| **Q6** | **The squatter wire extension `cmcp`.** Defined in 2.7.1 (messages `cmcp.caps`, `cmcp.attach`, `cmcp.frame`, `cmcp.error`, id mapping, per-peer reference counts, roles, late attach); implementation is workstream W, to be started after the Go core and the first client path work. | 2.7.1 | gtf/squatClientDaemon maintainers |
| **Q7** | **Signing keys for official packs** (8.8): who holds the key, how it is pinned in clients, rotation. | signatures optional; official-pack prompting skipped only for pinned keys | project owner |
| **Q8** | **`eng gen stat` representation** (`generators` in `Space.Power`) and whether main/aux/emergency sources need their own package. | optional `generators` map | CobraMUSH owner |
| **Q9** | **Evennia's static serving** (8.9): whether `collectstatic` runs on start, how `STATIC_URL` interacts with `assets.base`, TLS in front. | `cmcp-host` serves the files for the PoC | PoC implementer |
| **Q10** | **How `fspaced`** (the proposed space daemon) **would push events** to the MUSH so CMCP can send deltas without polling the engine at 1 Hz. | the engine is polled per tick from the MUSH process | CobraMUSH owner |
| **Q11** | **Command echo and logging**: should the typed-equivalent text of a CMCP click appear in the game's own command log? | it is logged exactly like the typed command (same code path); the client-side echo is local only | server implementers |
| **Q12** | **Localisation of `hint` text.** | the game's own message text is passed through | server implementers |
| **Q13** | **Per-peer themes and eras on a squatter**: each peer has its own settings; the squatter does not. | each peer resolves theme and era locally (6.6, 9.8) | squatter implementers |
| **Q14** | **Pan and spatial meaning** of `Sound.Play.pan` (relative to the ship's heading, or just stereo). | plain stereo position chosen by the server | PoC implementer |
| **Q15** | **Clock/time sync**: `t` and `tick` are informational; no clock protocol. | graphs use arrival time if `t` is absent | clients |
| **Q16** | **Pixel parity between `internal/raster` and Canvas2D** beyond the loose bounds of `sprite-parity.json`; anti-aliasing and glow falloff differ. | bounds in the vector file are deliberately loose | clients |
| **Q17** | **Rasteriser adjustments** listed in 7.2.4 (token resolution helper, quadrant/sextant policy). | none required to use CMCP sprites today | gtf maintainer |
| **Q18** | **Maximum inline pack size** (128 KiB) and chunk pacing (50 ms) are conservative guesses; no measurements on a loaded CobraMUSH. | as written | CobraMUSH owner |
| **Q19** | **Hull value drift**: the dev ship printed `Hull Status <875.00/875.00>` in one session and `<806.16/875.00>` in another; a repair/damage process is evidently running. The sample documents use 806.16 for realism. | none needed | — |
| **Q20** | **Voice** (chapter 17) is reserved only. | none | later edition |
| **Q21** | **Balance and rules of the crew game** (18.11): analysis times, medical times, boarding resolution, transporter success, AI crew efficiency are sketches. | as in 18.11 | PoC implementer, playtests |
| **Q22** | **Free-text orders and announcements** (`text`) are player input shown to others: moderation, length, language. | ≤ 160 chars, no control characters, shown as plain text | server implementers |
| **Q23** | **Context settle time and priorities** (3.3.3: 400 ms; console 100, event 80, away 60, room 50, dock 40) are defaults chosen without playtesting. | as written | PoC implementer |
| **Q24** | **Who becomes captain when the captain leaves** (18.5) is a server rule, not specified beyond "highest-ranked present". | server rule | PoC implementer |
| **Q25** | **Built-in `std.*` screens for all 15 ids** (the 14 console and room screens plus the generic `std.shiproom`) (2.3.1) is a larger obligation on both clients than the first edition's six. | required for clients with a renderer | gtf, SquatClient |
| **Q26** | **Theme-pack arrangements at the new default** (6.13.1): `balanced` is about 35% of the height (315 of 900 px), so the reference packs give the widgets a 1340 × 399 strip above it; `compact` (182 px) is the Lua themes' own `PORT_C` height, which every SquatClient theme shares (read from `lcars.lua`), so all seven packs carry the same `port.compact`. Dense `ops`/`tng` arrangements deserve a visual check at `balanced`. | visual sign-off by the SquatClient owner | SquatClient |
| **Q27** | **Theme-pack fonts are names only** (no font data in the pack); a client without the font uses its default. A pack-delivered font would need a separate, hashed, licence-annotated asset kind. | deferred | owner |
| **Q28** | `$t.*` theme locals (19.4) are a closed set mapped by the client from `Space.Ship.Status` / `Space.Ship.Power`; a theme wanting more data needs the reserved scripted tier (19.1). | accepted | clients |
| **Q29** | **`alert.set` consoles** widened from the captain to command, tactical, navigation and operations (6.15); the live game's alert command and its permission are unverified. | owner / CobraMUSH | server |
| **Q30** | **`Space.Longrange`** is a new package for the `lrs` result (the package name rule forbids `LongRange`); the live `lrs` output format has not been captured, so its fields are designed. | capture `lrs` live | CobraMUSH |
| **Q31** | **`Cobra.Cmd.text: none`** requires the server to run a verb without printing its text (4.3.1); in CobraMUSH that means a per-call output switch, in Evennia the command class must honour it. | server work | Evennia, CobraMUSH |
| **Q32** | **Side-layout widths:** `port.max_cols` converts to gpu pixels with a 0.6 em monospace advance and `type.mono` 16; a client with a different mono font may measure and round differently (the geometry vectors use the nominal metric). | clients measure | SquatClient |
| **Q33** | **Elbow and corner glyphs** (cell) assume a terminal font with the quadrant, box-drawing and geometric-shape blocks (`◢ ◣ ◤ ◥ ▚ ▞` and the quadrants); some fonts draw them at ambiguous width. A client may substitute (`pill.ascii`). | gtf checks on real terminals | gtf |

## 15.2 What could not be verified (honest list)

- **Live probing was incomplete and slightly disturbing.** I connected to the dev game on port 4201 read-only. The first pass (Operations console: `dmg stat`, `dmg team stat`, `op stat`, `power`, `pg arrays`, `eng gen stat`, `tractor stat`, `srs`, `fuel stat`) is clean and its outputs are quoted exactly. In the second pass the game's replies arrived out of step with my commands; one command made the game seat the probing character at the **Navigation Console**, "moving Jamie to the side" (Jamie was manning it, flagged `OOC` and `Asleep`). I issued `unman` afterwards, which left the Navigation Console unmanned; I could not re-seat Jamie. This is reported to the project owner in the hand-off note; no further commands were sent. I never ran any command that writes data, and nothing was changed except console seating and the connect/disconnect of the character.
- **No code was run against Evennia, CobraMUSH, gtf's client or SquatClient.** The Evennia name mapping (12.1) was established by reading `gmcp_utils.py`/`telnet_oob.py`, not by running a server; the tuple shape accepted by `msg()` is unverified. The CobraMUSH hook sketch (12.2) comes from reading `bsd.c`.
- **WKWebView** microphone handling (chapter 17) and Canvas2D→WebGL texture performance are unverified.
- The rasteriser claims come from running a **scratch copy** of `gtf/internal/raster` (commit e8ff9ce) on the reference sprite; the gtf repository itself was only read.
- `mulberry32` vectors (`recipe-params.json`) come from a Python port; a JavaScript run was not performed.
- Signature verification (Ed25519) has **no test vectors** yet (no crypto library was used here).
- Audio: the sound recipes are specified and the parameter mapping is tested, but **no audio was rendered or listened to**; whether a recipe *sounds* like a red alert is exactly what chapter 9's sample/era-map layering exists for.
- Everything marked *proposed* or *component-model* in chapters 4 and 5 is design, not observation.
