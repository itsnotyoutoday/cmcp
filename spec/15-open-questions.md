# 15. Open questions and what could not be verified

Nothing here was decided silently. Each item says what is open, what the specification assumes meanwhile, and who can close it.

## 15.1 Questions

| # | Question | Assumed meanwhile | Owner |
|---|---|---|---|
| **Q1** | **Licence of the game's space engine.** `docs/AUDIT_AND_WEB_INTERFACE.md` (finding 5) records that `space.h` says FrontierSpace is all rights reserved (Ari Johnson) and that this should be resolved *before publishing or exposing a web UI built on it*. This specification names player-visible output formats of that game (`dmg stat`, `power`, ...) in its examples. | The examples quote short console output for interoperability only; nothing from the engine's source is reproduced. | project owner |
| **Q2** | **Units of `Requested Power` and `Unit Power`** in `pg <group>` (printed as `45000.0`, `300000.0`, no unit). | watts (`requested_w`, `unit_w`) | CobraMUSH owner |
| **Q3** | **Meaning of a contact's `Facing` string** (`lP:la`, `-A:LP`, `AF:AS`) in `srs`. | shown verbatim (`facing`); no client interprets it | CobraMUSH owner |
| **Q4** | **Tactical and Navigation consoles' real commands.** Only the Operations console and `srs` were read in full. The Tactical/Science/Navigation text commands, their outputs and the exact refusals per console could not be attributed: the probe session's replies lagged and one probe command made the game seat the probing character at the Navigation Console (see 15.2). `Space.Weapons`, `Space.Shields`, `Space.Nav` (partly) and the verbs `target.lock`, `weapon.fire`, `weapon.torpedo`, `helm.stick` are therefore *component-model* or *proposed*. | as marked in chapters 4 and 5 | CobraMUSH owner (supply `help` output of the consoles, or sample prints) |
| **Q5** | **Who serves static pack and sound files for CobraMUSH?** The source has no HTTP server. Options: an external nginx/Caddy on the game host, or a future web gateway. | external static server; games with only small packs need none (8.9) | project owner |
| **Q6** | **The squatter wire extension `cmcp`** (2.7): exact message definitions, capability announcement, per-peer subscriptions, id mapping, snapshot replay. | described in prose in 2.7; to be written into the squatter docs (workstream W) | gtf/squatClientDaemon maintainers |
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

## 15.2 What could not be verified (honest list)

- **Live probing was incomplete and slightly disturbing.** I connected to the dev game on port 4201 read-only. The first pass (Operations console: `dmg stat`, `dmg team stat`, `op stat`, `power`, `pg arrays`, `eng gen stat`, `tractor stat`, `srs`, `fuel stat`) is clean and its outputs are quoted exactly. In the second pass the game's replies arrived out of step with my commands; one command made the game seat the probing character at the **Navigation Console**, "moving Jamie to the side" (Jamie was manning it, flagged `OOC` and `Asleep`). I issued `unman` afterwards, which left the Navigation Console unmanned; I could not re-seat Jamie. This is reported to the project owner in the hand-off note; no further commands were sent. I never ran any command that writes data, and nothing was changed except console seating and the connect/disconnect of the character.
- **No code was run against Evennia, CobraMUSH, gtf's client or SquatClient.** The Evennia name mapping (12.1) was established by reading `gmcp_utils.py`/`telnet_oob.py`, not by running a server; the tuple shape accepted by `msg()` is unverified. The CobraMUSH hook sketch (12.2) comes from reading `bsd.c`.
- **WKWebView** microphone handling (chapter 17) and Canvas2D→WebGL texture performance are unverified.
- The rasteriser claims come from running a **scratch copy** of `gtf/internal/raster` (commit e8ff9ce) on the reference sprite; the gtf repository itself was only read.
- `mulberry32` vectors (`recipe-params.json`) come from a Python port; a JavaScript run was not performed.
- Signature verification (Ed25519) has **no test vectors** yet (no crypto library was used here).
- Audio: the sound recipes are specified and the parameter mapping is tested, but **no audio was rendered or listened to**; whether a recipe *sounds* like a red alert is exactly what chapter 9's sample/era-map layering exists for.
- Everything marked *proposed* or *component-model* in chapters 4 and 5 is design, not observation.
