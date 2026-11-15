# 13. Brief: the Evennia proof-of-concept game

Goal: a small but real space game in `~/mush/evennia/testgame` that exercises **all of CMCP** against SquatClient, gtf and a squatter, before any C is written for CobraMUSH. All names, ships and art are original (Star-Trek-*like*, no show assets, no copyrighted names). It need not match CobraMUSH's internals; it must reproduce the **player-visible text** of the real consoles (the formats quoted in chapter 5) and the **CMCP behaviour** of this specification.

## 13.1 The world

- **A sector** (a cube, 2×10⁹ m on a side) with a star, two planets, a station and an asteroid field; positions are float metres; the sim runs at **10 Hz**; data pushes are coalesced to the subscription rates (default 1 Hz).
- **~100 ships**, all object instances with a simple AI (13.4): four **playable flagships** (one per empire, 13.3) plus about 96 others: patrols, traders, raiders, scouts, shuttles. Factions: **Federation-like ("UFP")**, **Klingon-like ("KDF")**, **Romulan-like ("RSE")**, **Ferengi-like ("FMA")**, and **neutrals**. A hostility matrix decides who shoots whom (UFP–KDF hostile, UFP–RSE wary, FMA neutral-to-all-but-pirates, neutrals flee).
- Ids: ships have stable string ids (`ss-booty-king`, `kdf-bortas`, `rse-valdore`, `fma-daimon`, `npc-0001`…); contact ids (CID) are small integers assigned per observer (as the real game does), stable while a contact stays in sensor range.

## 13.2 The ship model (per ship)

Position, velocity, orientation (bearing az/mark, roll), speed (impulse up to 0.25 c scaled for gameplay; warp factors), hull `cur/max` (the Marauder starts at 875), components with `cur/max` integrity: nacelles (port, starboard), sensors (long range, short range, subspace array), weapon mounts (phasers with charge, arc, range), torpedo tubes and stock, **shields by facing** (`fore aft port starboard dorsal ventral`, each with strength), **seven power groups** exactly as the real game (`Arrays(1) Cloak(2) Fuel(3) Operations(4) Shields(5) Warp(6) Weapons(7)`) with components assigned to groups, pools (main from the warp core 5.4 GW, aux from impulse 1 GW, battery 4 MW, total 6.4 GW), **five damage control teams of 10 crew** (assignment: `Hull` or a damaged system; repair rate = crew × k per second to the assigned system), tractor beam (lock a contact, set destination, engage, reset), docking doors (optional), hatch, transponder (`FCGR7043` style), alert level (green/yellow/red).

Rules, simple and deterministic enough to test:
- Phaser: needs charge ≥ 20 %, damage = power × (1 − range/maxrange); hits the shield facing facing the shooter first; shield absorbs until its strength is 0, remainder hits hull and, with probability, a component.
- Torpedo: travels at fixed speed, tracks a locked target, damage large, shield facing absorbs part.
- Power: group percentage × pool limit decides component power; under-powered components work at the powered fraction (`powered_pct`); shields draw from group 5.
- Damage control: each tick a team repairs its assigned system by `crew*0.01` units; the `Space.Damage.Teams` document changes immediately on `dmg assign`.
- Tractor: lock requires range < 5 km; engage moves the target toward the destination room position.

## 13.3 The four playable ships and their empires

Each empire has its own **theme suggestion**, **layout pack** and **sound pack** (deliverables of the implementation wave, chapter 14):

| Empire | Ship id | Name | Theme | Layout pack | Era map / sound pack |
|---|---|---|---|---|---|
| federation-like | `ss-booty-king` | SS Booty King (Marauder-class, as in the real game) | `tng` (suggest) | `fspace-federation` | era `tng`, `fspace-sounds` |
| klingon-like | `kdf-bortas` | IKV Bortas | `klingon` | `fspace-klingon` | era `klingon`, `fspace-klingon-sounds` (staged klaxon) |
| romulan-like | `rse-valdore` | RSS Valdore | `romulan` | `fspace-romulan` | era `romulan` |
| ferengi-like | `fma-daimon` | FMV Daimon | `ferengi` | `fspace-ferengi` | era `ferengi` |

A fifth pack `fspace-std` (the reference screens, `examples/packs/fspace-std`) is what built-in `std.*` screens mirror and what any ship without its own pack uses. Ships differ in layout pack and in stats (a Klingon raider hits harder and has two phaser mounts forward; the Ferengi trader carries cargo and a tractor beam; the Romulan scout has a cloak group).
Players can **board** another playable ship and any ship can be put on **AI** (chapter 16).

## 13.4 AI

A small behaviour set per ship (state machine, evaluated at 2 Hz): `patrol` (waypoints), `trade` (travel between station and planet, dock), `hunt` (close on the nearest hostile in sensor range, keep optimal range, fire when in arc), `flee` (when hull < 30 % or outgunned), `idle` (station keeping). A player-ship on AI runs the `hunt`/`patrol` combination for its empire (`ship.ai on`). AI fires the same weapons and uses the same shields and power model as a player (no cheating), so player-visible data is consistent.

## 13.5 Consoles, commands and packages

Players **man** a console with `man <name>` (`operations`, `tactical`, `science`, `navigation`) and leave with `unman`; messages are the real game's: "You take charge of the Operations Console controls." / "Nveid unmans the Operations Console." A console already manned by another player is taken over only by `man` with the existing game's takeover message ("You sit down at the controls of ... and move X to the side"), producing `taken` for the displaced player. Commands from the wrong console answer "That function is not available from this console." Every command in 4.8 exists as typed text with the real output formats of chapter 5 (`dmg stat`, `dmg team stat`, `dmg assign`, `power`, `pg <group>`, `eng gen stat`, `op stat`, `tractor ...`, `srs`, `lrs`, `passive`, `hatch`, `dd`, plus `fire`, `lock`, `launch`, helm commands), so a plain text player is never second-class.

| Console | Packages (implicit subscription) | Verbs |
|---|---|---|
| operations | `Space.Ops.Stat`, `Space.Power`, `Space.Power.Group`, `Space.Damage.Stat`, `Space.Damage.Teams`, `Space.Tractor`, `Space.Contacts`, `Space.Ship.Status` | `power.set`, `eng.main`, `eng.aux`, `dmg.assign`, `hatch.toggle`, `dock.doors`, `tractor.*`, `scan.*` |
| science | `Space.Contacts`, `Space.Nav`, `Space.Ship.Status`, `Space.Comms` | `scan.*` |
| tactical | `Space.Weapons`, `Space.Shields`, `Space.Contacts`, `Space.Nav`, `Space.Ship.Status` | `target.lock`, `weapon.fire`, `weapon.torpedo` |
| navigation | `Space.Nav`, `Space.Contacts`, `Space.Ship.Status`, `Space.Fuel` | `helm.stick` |
| (any) | | `ship.board`, `ship.ai` |

## 13.6 CMCP implementation inside the game

Files (suggested): `server/conf/inputfuncs.py` (the input functions of 12.1), `world/cmcp/` (`session.py` state machine, `packages.py` (document builders from sim objects), `console.py`, `commands.py` (dispatch to the same functions as typed commands), `assets.py` (pack and sound lists), `sim.py`/`ai.py`), `typeclasses/ships.py`, `commands/consoles.py`, `web/static/cmcp/v1/...` (8.9).
Behaviour to implement: handshake (1.6, 2.x), `Cobra.Console` on man/unman/board/AI/taken, subscriptions with coalesced deltas and per-package `seq`, `Resync`, `Cobra.Cmd`/`Reply` with the order of 4.3, `Cobra.Event` (alert, hit, fire, destroyed), `Sound.Play/Stop` (13.7), packs (`Welcome.packs`, inline serving of small packs via `Cobra.Pack.*`, static files for the rest), the `ship`/`epoch` rules of chapter 16.
**No ship.** Whenever a player stops being aboard a ship (`@tel`, a transporter to a non-ship place, evacuation, destruction, `unboard`) pop every context (reason `left`, `room:shiproom` last, old ship id and epoch) and then send `Cobra.Console` with the sentinel ship `{id:"none", name:"No ship", epoch: old+1, ai:false}`, `console: null`, empty `subscribe`/`commands`, reason `unmanned` (3.1.1); after `Welcome` send it too when the player is not aboard (epoch 1).
**Hits send real strengths.** The game sends `Cobra.Event hit` with a meaningful `strength` (0..1: for a shield hit the fraction of the facing's shield removed, for a hull hit the damage over a tenth of the hull maximum) and the true `facing` and `shield` flag, not 0: clients shake with `max(strength, 0.4)` (6.18), so a real strength is what makes big hits feel bigger than small ones.
**Close.** Handle `Cobra.Context.Close` (3.3.4, 12.1): a console is unmanned and popped; a special room, the generic `room:shiproom`, a dock or an away screen is popped with reason `closed` and not re-pushed until the player re-enters (or the next dock/event); a refusal is `Reply not_permitted` with a hint; one `Reply` per request.
**Ship rooms.** For every ship room that has no special screen the server sends the generic context `room:shiproom` (3.3.3: `kind: room`, `id: shiproom`, `screen: std.shiproom`, **`priority: 35`**, `name` = the room's name, no subscriptions): pushed on boarding, re-pushed with the new name each time the player enters an ordinary room, popped on leaving the ship; special rooms, consoles and docks cover it.
Server-side tests (Python) reuse `conformance/*.json`.

## 13.7 Sounds

Sound events the sim emits: `red_alert` (staged; stop on alert off with `alert_off`), `yellow_alert`, `alert_off`, `phaser_fire` (power, pan), `phaser_hit`, `torpedo_launch`, `torpedo_travel`, `torpedo_hit` (damage), `shield_hit` (strength, facing, pan), `shield_up`, `shield_down`, `hull_hit` (damage), `explosion`, `ship_destroyed`, `warp_engage`, `warp_disengage`, `impulse_loop` / `warp_core_hum` (power), `tractor_engage`, `tractor_release`, `beam_shimmer`, `hatch_open`, `hatch_close`, `docking_door`, `power_up`, `power_down`, `comm_beep`, `hail`, `lock_acquired`, `lock_lost`, `proximity_warning`.
**Real audio already exists:** `assets/sounds/` holds 33 generated CC0 effects (WAV and Ogg) with a manifest, produced procedurally by `assets/tools/gen_sounds.py` (no downloads, no third-party material); `tools/build_sound_pack.py` converts it to a compliant `assets/sounds/sound-pack.json` (per-file SHA-256, size, source `generated`, author, licence). The PoC serves that pack (inline manifest, static blobs), and each empire pack maps events to variants (the staged Klingon klaxon example in `examples/packs/fspace-klingon-sounds`). If a generated sound does not convey its event (for example a red alert that does not sound alarming), the fix is a replacement sample with recorded provenance in the manifest (9.4.1) or a better recipe — never a change to the protocol.

## 13.8 Scale and performance targets

100 ships simulated at 10 Hz in one Python process; one connected client subscribed to the Operations set receives ≤ 20 KB/s (1 Hz deltas; contacts limited to the sensor range, at most 50 contacts); ≤ 5 % of one core for the sim plus CMCP at 1 client; 10 clients without degradation of the sim tick.

## 13.9 Acceptance

The PoC passes the end-to-end scenarios of chapter 14 for **all four empires**: the same scripted session is run once per ship/pack/theme (E1..E12 each with `ss-booty-king`, `kdf-bortas`, `rse-valdore`, `fma-daimon`), and a stock GMCP client (Mudlet-like script) connects without ever receiving a CMCP message.

## 13.10 The crew game (chapter 18)

The proof of concept implements the role-based cooperative game of **chapter 18** on top of the four-console game of 13.5:
- **Nine console ids**, exactly: `command`, `navigation`, `tactical`, `operations`, `engineering`, `science`, `communications`, `medical`, `security` (18.2.1). `damage` is **not** a console id: damage control is a screen of `operations`/`engineering`.
- **Contexts** (3.3, 18.7): the rooms (transporter, sickbay, engineering, cargo, brig), away teams, docking, events (boarding, hail); the server keeps a per-player stack, assigns increasing `ctx` serials, coalesces rapid room changes (settle time 400 ms), and sends `Cobra.Context` to clients that announced `Hello.context`, `Cobra.Console` to the others.
- The **new data packages** (18.6), the **verb set** with permission tokens (18.3; replay `conformance/commands.json`), **orders and requests** (18.4.1; `orders.json`), **AI crew and role handoff** (18.5; `roster.json`), **the Transporter Room** (18.8), casualties and efficiency, analysis, hail dialogue, treaties, missions.
- `Cobra.Commands` chunking of the ~100-verb catalogue (4.8) and `Welcome.consoles` with the screen mapping of 18.2.1.
