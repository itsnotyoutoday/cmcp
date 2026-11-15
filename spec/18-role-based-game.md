# 18. A role-based cooperative starship game on CMCP

**Status:** a design, written with full creative licence by the project owner's decision, to show what CMCP and the two clients can do and to give the Evennia proof of concept and the pack authors something concrete to build. Nothing here changes the wire rules of chapters 1 to 16; everything is additive (new packages, new verbs, new widgets, new messages). The verbs that exist in the real CobraMUSH game (`dmg`, `power`, `pg`, `op stat`, `tractor`, `srs`, `hatch`, `dd`, `eng ...`) keep their exact typed forms; every other verb is marked `designed`.

Machine-readable counterparts: `examples/commands.catalogue.json` (all 99 verbs), `schemas/` (`Ship.*`, `Crew.*`, `Comms.*`, `Mission.*`, `Space.Map`, `Space.Analysis`, `Space.Transporter`, `Cobra.Context`, `Cobra.Commands`), `examples/messages/`, the reference pack `examples/packs/fspace-crew/pack.json`, and the vectors `conformance/{commands,contexts,orders,roster}.json`. The tables in this chapter are generated from the same source as those files.

## 18.1 The idea

A starship is run by a **crew of players**, each at one station with their **own screen, data and verbs**, and the ship only works well when they **talk through the interface**: the captain's orders appear on the other screens, science finds a weakness that tactical can exploit, tactical asks engineering for power and engineering answers with one tap, communications negotiates while the captain watches the other ship's face on the main viewscreen, medical keeps the crew efficient, security repels boarders, operations beams a team down. Empty stations are filled by **AI crew** (so a ship with one player is playable, and a full crew is better), and a player can take any station from the AI at once.

The text game never goes away: every verb has a typed form (the `Typed form` column), every screen has the real text pane and input bar, and the captain's free-text orders are typed in the input bar (`order tactical/urgent=hold fire`). The graphical consoles are the same game with better instruments.

## 18.2 Roles and consoles

| Role | Console id | Station | Job | Real game? |
|---|---|---|---|---|
| captain | `command` | Command Chair | sets stance, priorities and orders; owns the main viewscreen; relieves and assigns crew | designed here |
| helm | `navigation` | Navigation Console | flies the ship, plots courses, manages waypoints, docks | yes (exists today) |
| tactical | `tactical` | Tactical Console | weapons, shields, targets; exploits what science finds | yes (exists today) |
| operations | `operations` | Operations Console | ship systems, tractor, hatches and doors, transporter, damage-control teams (the real game's console) | yes (exists today) |
| engineering | `engineering` | Engineering Console | power and repair: reroutes power, assigns damage-control teams | designed here |
| science | `science` | Science Console | sensors and analysis of contacts; feeds weaknesses to tactical | yes (exists today) |
| communications | `communications` | Communications Console | hails, negotiation, treaties, ship-wide announcements | designed here |
| medical | `medical` | Sickbay Console | casualties, treatment teams, quarantine; keeps crew efficient | designed here |
| security | `security` | Security Console | decks, boarders, marine and away teams, lockdown | designed here |


### 18.2.1 The console ids and the screen mapping (normative)

The **console ids** are exactly the nine in the table above: `command`, `navigation`, `tactical`, `operations`, `engineering`, `science`, `communications`, `medical`, `security`. A server MUST NOT invent others in `Cobra.Console.console.id`, `Welcome.consoles` or a `consoles` permission list; a game that lacks some of them simply omits them from `Welcome.consoles`. In particular **`damage` is not a console id**: damage control is a *screen* (`std.damage`, `fspace-std/damage`) shown on the `operations` or `engineering` console (the real game's `dmg` verbs belong to Operations; a game that models a separate damage-control station maps it to `engineering`).
Every console has one **primary pack screen** (the reference pack `fspace-crew`: `fspace-crew/<console id>`), one **built-in screen** (`std.*`, implemented by every client with a renderer, 2.3.1) and optional alternates; `Cobra.Console.screen` is the primary unless the server picks an alternate (for example `std.damage` when the player asks for damage control).

| Console id | Role | Primary pack screen | Built-in screen | Alternate screens |
|---|---|---|---|---|
| `command` | captain | `fspace-crew/command` | `std.command` | – |
| `navigation` | helm | `fspace-crew/navigation` | `std.helm` | – |
| `tactical` | tactical | `fspace-crew/tactical` | `std.tactical` | – |
| `operations` | operations | `fspace-crew/operations` | `std.operations` | `std.power`, `std.damage`, `fspace-std/damage`, `fspace-std/power` |
| `engineering` | engineering | `fspace-crew/engineering` | `std.power` | `std.damage`, `fspace-std/damage` |
| `science` | science | `fspace-crew/science` | `std.sensors` | – |
| `communications` | communications | `fspace-crew/communications` | `std.communications` | – |
| `medical` | medical | `fspace-crew/medical` | `std.medical` | – |
| `security` | security | `fspace-crew/security` | `std.security` | – |

**Available screens (6.14).** The mapping above is the **start** of a console's screen menu: the player may switch the *displayed* screen (never the manned console) among the console's own screen, its alternates and every other built-in screen whose packages the console may subscribe to; a screen that needs a package the console may not subscribe to is **not listed** in the menu (the directory, `/cmcp screens` and the `consoles` text command, lists every screen and which console provides it). The packages each console may subscribe to are in 18.3 (`command` also reads `Space.Power.Group`, `Space.Damage.Teams`, `Space.Scan.Report`, `Space.Comms` and `Space.Longrange`, so it can view nearly everything). `conformance/screens.json` has the computed menus of all nine consoles.

The **context screens** (3.3):

| Context | Pack screen | Built-in screen |
|---|---|---|
| `room:transporter` | `fspace-crew/transporter` | `std.transporter` |
| `room:sickbay` | `fspace-crew/medical` | `std.medical` |
| `room:engineering` | `fspace-crew/engineering` | `std.engineering` |
| `room:cargo` | `fspace-crew/cargo` | `std.cargo` |
| `room:brig` | `fspace-crew/security` | `std.security` |
| `away:<team>` | `fspace-crew/away` | `std.away` |

The **empire packs MAY provide** screens for the four stations that have no real-game console (`command`, `communications`, `medical`, `security`); a pack that does not simply leaves the **built-in `std.*` screen** to be used for them. `std.helm` is the built-in name of the navigation console's screen (kept from the first edition). The 14 built-in screens are `std.operations`, `std.power`, `std.damage`, `std.sensors`, `std.tactical`, `std.helm`, `std.command`, `std.engineering`, `std.communications`, `std.medical`, `std.security`, `std.transporter`, `std.cargo`, `std.away`; each behaves like the pack screen of the same name in `examples/packs/fspace-crew` and `fspace-std`.

- `ship.board`, `ship.ai`, `console.man` and `console.unman` are **server-side verbs** (typed `board`, `ai`, `man`, `unman`; catalogue entries with an empty `consoles` list: usable anywhere). They are handled by the game's own dispatcher, not by a console; a client may send them as `Cobra.Cmd` or the player types them.
- A player **mans** a console (`man <console>` typed, or `console.man`): one player per console, one console per player. A console held by AI crew shows `console.ai: true` and can be taken at once (`console.man`): the AI hands over (reason `handoff`).
- **Role ids** (`captain`, `helm`, ...) name the job in orders and requests; **console ids** (`command`, `navigation`, ...) name the station in permissions and screens. They map one to one.
- The four consoles of the live CobraMUSH game are `operations`, `tactical`, `science`, `navigation`. `command`, `engineering`, `communications`, `medical`, `security` are new; `engineering` shares the real power and damage verbs with `operations` (a ship with only the four real consoles keeps working: the engineering verbs then belong to Operations alone).
- **Permissions** are the `consoles` list of each verb (4.3): a console id, `*` (any manned console), `room:<id>`, `away:<id|*>` (the contexts of 3.3), or empty (anywhere). A player holds the console they man and the contexts they are in (a room, an away team). The server re-validates everything.

## 18.3 The complete command set

All verbs follow chapter 4 (id, epoch, the processing order of 4.3, error codes of 4.4). Argument types: `int`, `number`, `string`, `text` (free text, no control characters, default 160), `id` (`[A-Za-z0-9_.-]{1,64}`), `enum`, `bool`, `cid` (a contact id the server knows), `pos` (`[x, y, z]` in metres, finite, |v| ≤ 10¹³), `list` (of another type, ≤ `maxitems`); `?` marks an optional argument.

### Operations and engineering: the real game's verbs (unchanged)

| Verb | Args | Who | Typed form | Status |
|---|---|---|---|---|
| `dmg.assign` | `team` int 1..20, `system` string<=64 | operations, engineering, room engineering | `dmg assign {team}={system}` | live-verified |
| `power.set` | `target` string<=64, `value` string<=16 | operations, engineering, room engineering | `power {target}={value}` | live-verified |
| `eng.main` | `value` string<=16 | operations, engineering | `eng main {value}` | live-verified |
| `eng.aux` | `value` string<=16 | operations, engineering | `eng aux {value}` | live-verified |
| `hatch.toggle` | – | operations | `hatch` | live-verified |
| `dock.doors` | `state` open|close | operations | `dd {state}` | live-verified |
| `tractor.lock` | `cid` cid | operations | `tractor lock {cid}` | live-verified |
| `tractor.dest` | `room` string<=32 | operations | `tractor dest {room}` | live-verified |
| `tractor.engage` | – | operations | `tractor engage` | live-verified |
| `tractor.reset` | – | operations | `tractor reset` | live-verified |
| `scan.srs` | – | operations, science | `srs` | live-verified |
| `scan.lrs` | – | operations, science | `lrs` | live-verified |
| `scan.passive` | `cid` cid | operations, science | `passive {cid}` | live-verified |
| `scan.internal` | `cid` cid | operations, science | `internal {cid}` | live-verified |
| `scan.dock` | `cid` cid | operations, science | `dockscan {cid}` | live-verified |

### Tactical

| Verb | Args | Who | Typed form | Status |
|---|---|---|---|---|
| `target.lock` | `cid` cid | tactical | `lock {cid}` | designed |
| `weapon.fire` | `mount` string<=64 | tactical | `fire {mount}` | designed |
| `weapon.torpedo` | `tube` int 1..16 | tactical | `launch {tube}` | designed |
| `weapon.arm` | `mount` string<=64, `state` arm|safe | tactical | `arm {mount} {state}` | designed |
| `weapon.mode` | `mount` string<=64, `mode` single|burst|sweep | tactical | `mode {mount} {mode}` | designed |
| `torpedo.load` | `tube` int 1..16, `type` id | tactical | `load {tube} {type}` | designed |
| `torpedo.unload` | `tube` int 1..16 | tactical | `unload {tube}` | designed |
| `shield.raise` | – | tactical | `shields up` | designed |
| `shield.drop` | – | tactical | `shields down` | designed |
| `shield.set` | `facing` string<=32, `pct` number 0..100 | tactical, engineering | `shield {facing} {pct}` | designed |
| `target.exploit` | `cid` cid, `weakness` id | tactical | `exploit {cid} {weakness}` | designed |

### Navigation (helm)

| Verb | Args | Who | Typed form | Status |
|---|---|---|---|---|
| `helm.stick` (continuous) | `yaw` number -1..1, `pitch` number -1..1, `throttle` number 0..1 | navigation | `(helm stick)` | designed |
| `helm.heading` | `az` number 0..360, `mark` number -90..90 | navigation | `heading {az} {mark}` | designed |
| `helm.speed` | `pct` number 0..100 | navigation | `speed {pct}` | designed |
| `helm.warp` | `factor` number 0..10 | navigation | `warp {factor}` | designed |
| `helm.stop` | – | navigation | `stop` | designed |
| `helm.dock` | `cid` cid | navigation | `dock {cid}` | designed |
| `helm.undock` | – | navigation | `undock` | designed |
| `nav.waypoint_add` | `name` id, `pos` pos | navigation, command, science | `waypoint add {name} {pos}` | designed |
| `nav.waypoint_remove` | `id` id | navigation, command, science | `waypoint remove {id}` | designed |
| `nav.plot` | `legs` list of id (<=8) | navigation, command | `plot {legs}` | designed |
| `nav.plot_to` | `cid` cid | navigation, command | `plot to {cid}` | designed |
| `nav.engage` | `mode` impulse|warp | navigation | `engage {mode}` | designed |
| `nav.cancel` | – | navigation, command | `course cancel` | designed |

### Engineering

| Verb | Args | Who | Typed form | Status |
|---|---|---|---|---|
| `power.reroute` | `from_group` string<=64, `to_group` string<=64, `pct` number 1..100 | engineering, room engineering | `reroute {from_group} {to_group} {pct}` | designed |
| `power.preset` | `preset` balanced|combat|cruise|stealth|emergency | engineering, room engineering | `preset {preset}` | designed |
| `repair.priority` | `system` string<=64?, `level` int 1..5?, `systems` list of string<=64 (<=8)? | engineering, room engineering | `priority {system} {level}` or `priority {systems}` | designed |

### Science

| Verb | Args | Who | Typed form | Status |
|---|---|---|---|---|
| `science.analyze` | `cid` cid, `kind` hull|shields|weapons|crew|cargo|anomaly | science | `analyze {cid} {kind}` | designed |
| `science.cancel` | `cid` cid | science | `analyze cancel {cid}` | designed |
| `sensors.mode` | `mode` wide|focused|passive | science | `sensors {mode}` | designed |
| `contact.tag` | `cid` cid, `tag` friend|hostile|neutral|unknown|priority | science, tactical, command | `tag {cid} {tag}` | designed |

### Communications

| Verb | Args | Who | Typed form | Status |
|---|---|---|---|---|
| `comms.hail` | `cid` cid | communications | `hail {cid}` | designed |
| `comms.answer` | `hail` int 1.. | communications | `answer {hail}` | designed |
| `comms.say` | `hail` int 1.., `option` id | communications | `say {hail} {option}` | designed |
| `comms.end` | `hail` int 1.. | communications | `end {hail}` | designed |
| `comms.offer` | `cid` cid, `kind` ceasefire|trade|passage|aid|alliance, `terms` text<=120? | communications, command | `offer {cid} {kind} {terms}` | designed |
| `comms.tune` | `freq` number 0..1000 | communications | `tune {freq}` | designed |
| `announce.send` | `scope` ship|deck|role, `text` text<=160, `to` id? | command, communications | `announce {scope} {text}` | designed |

### Medical

| Verb | Args | Who | Typed form | Status |
|---|---|---|---|---|
| `medical.triage` | `casualty` id, `priority` low|normal|urgent | medical, room sickbay | `triage {casualty} {priority}` | designed |
| `medical.assign` | `team` id, `casualty` id | medical, room sickbay | `treat {team} {casualty}` | designed |
| `medical.discharge` | `casualty` id | medical, room sickbay | `discharge {casualty}` | designed |
| `medical.quarantine` | `deck` id, `state` on|off | medical, security, room sickbay | `quarantine {deck} {state}` | designed |

### Security and away teams

| Verb | Args | Who | Typed form | Status |
|---|---|---|---|---|
| `security.deploy` | `team` id, `deck` id, `order` guard|patrol|intercept|repel|escort | security | `deploy {team} {deck} {order}` | designed |
| `security.seal` | `deck` id, `state` seal|open | security, room brig | `seal {deck} {state}` | designed |
| `security.arm` | `team` id, `level` standby|armed|stun | security | `arm team {team} {level}` | designed |
| `security.lockdown` | `state` on|off | security, command, room brig | `lockdown {state}` | designed |
| `marine.board` | `cid` cid, `team` id | security, command | `board contact {cid} {team}` | designed |
| `away.order` | `team` id, `order` hold|explore|retreat|extract|follow|attack | security, away * | `away {team} {order}` | designed |
| `away.recall` | `team` id | security, operations, away * | `recall {team}` | designed |

### Transporter (Transporter Room or Operations)

| Verb | Args | Who | Typed form | Status |
|---|---|---|---|---|
| `transporter.select` | `cid` cid | operations, room transporter | `transporter select {cid}` | designed |
| `transporter.assign` | `pad` int 1..8, `team` id? | operations, room transporter | `transporter assign {pad} {team}` | designed |
| `transporter.lock` | `cid` cid? | operations, room transporter | `transporter lock {cid}` | designed |
| `transporter.tune` (continuous) | `param` power|pattern, `value` number 0..100 | operations, room transporter | `transporter tune {param} {value}` | designed |
| `transporter.energize` | `direction` down|up|swap, `cid` cid? | operations, room transporter | `transporter energize {direction} {cid}` | designed |
| `transporter.abort` | – | operations, room transporter | `transporter abort` | designed |
| `transporter.recall` | `team` id | operations, room transporter, security, command | `transporter recall {team}` | designed |
| `scan.transporter` | `cid` cid | operations, science, security, room transporter | `tscan {cid}` | designed |

### Cargo (Cargo Bay or Operations)

| Verb | Args | Who | Typed form | Status |
|---|---|---|---|---|
| `cargo.move` | `item` id, `qty` int 1..100000, `from_bay` id, `to_bay` id | operations, room cargo | `cargo move {item} {qty} {from_bay} {to_bay}` | designed |
| `cargo.jettison` | `item` id, `qty` int 1..100000 | operations, room cargo | `cargo jettison {item} {qty}` | designed |
| `cargo.manifest` | – | operations, room cargo | `cargo manifest` | designed |

### Command (the captain)

| Verb | Args | Who | Typed form | Status |
|---|---|---|---|---|
| `order.issue` | `to` all|captain|helm|tactical|operations|engineering|science|communications|medical|security, `text` text<=160, `priority` routine|priority|urgent|flash?, `expires_s` int 10..3600? | command | `order {to}/{priority}={text}` | designed |
| `order.cancel` | `id` int 1.. | any console | `order cancel {id}` | designed |
| `stance.set` | `stance` defensive|balanced|aggressive|evasive|stealth | command | `stance {stance}` | designed |
| `alert.set` | `level` green|yellow|red | command, tactical, navigation, operations | `alert {level}` | designed |
| `viewscreen.set` | `mode` forward|target|tactical|sector|hail|ship, `cid` cid? | command | `viewscreen {mode} {cid}` | designed |
| `target.designate` | `cid` cid, `note` text<=80? | command, tactical, science | `designate {cid}` | designed |
| `target.clear` | – | command, tactical | `designate clear` | designed |
| `mission.track` | `id` id | command | `track {id}` | designed |
| `mission.accept` | `id` id | command | `mission accept {id}` | designed |
| `mission.decline` | `id` id | command | `mission decline {id}` | designed |
| `crew.relieve` | `role` captain|helm|tactical|operations|engineering|science|communications|medical|security | command | `relieve {role}` | designed |
| `crew.assign` | `role` captain|helm|tactical|operations|engineering|science|communications|medical|security, `player` id | command | `assign {role} {player}` | designed |
| `ai.mode` | `role` captain|helm|tactical|operations|engineering|science|communications|medical|security, `mode` off|advise|auto | command | `aimode {role} {mode}` | designed |

### Cooperation (any manned console)

| Verb | Args | Who | Typed form | Status |
|---|---|---|---|---|
| `request.send` | `to` captain|helm|tactical|operations|engineering|science|communications|medical|security, `kind` viewscreen|power|target|hail|repair|course|alert|medical|security|other, `text` text<=160, `cid` cid?, `group` string<=64?, `pct` number 0..100? | any console | `request {to}/{kind}={text}` | designed |
| `request.accept` | `id` int 1.. | any console | `accept {id}` | designed |
| `request.deny` | `id` int 1.., `reason` text<=80? | any console | `deny {id} {reason}` | designed |
| `order.ack` | `id` int 1.. | any console | `ack {id}` | designed |
| `order.done` | `id` int 1.. | any console | `done {id}` | designed |
| `order.reject` | `id` int 1.., `reason` text<=80? | any console | `reject {id} {reason}` | designed |
| `crew.handoff` | `role` captain|helm|tactical|operations|engineering|science|communications|medical|security, `player` id | any console | `handoff {role} {player}` | designed |

### Taking stations and the ship (no console needed)

| Verb | Args | Who | Typed form | Status |
|---|---|---|---|---|
| `console.man` | `console` command|navigation|tactical|operations|engineering|science|communications|medical|security | anywhere | `man {console}` | designed |
| `console.unman` | – | anywhere | `unman` | designed |
| `ship.board` | `ship` string<=64 | anywhere | `board {ship}` | designed |
| `ship.ai` | `state` on|off | anywhere | `ai {state}` | designed |

**Errors.** Besides the codes of 4.4 the designed verbs use: `not_available` (wrong console or room, `hint_cmd` `man <console>`), `console_taken`, `ship_on_ai`, `stale_ship`, `bad_args` (the first bad argument named in `hint`), `conflict` (the target changed: an order already done, a team already busy, a pad occupied, a lock lost), `not_permitted` (right station, wrong person: only the issuer cancels an order, only the recipient acknowledges it, only the captain relieves), `busy`. `conformance/commands.json` fixes the behaviour for 68 cases across roles, rooms, and bad arguments.

## 18.4 Cooperative mechanics

### 18.4.1 Orders, requests and priorities (`Ship.Orders`)

The captain **issues orders** to a role or to `all` (`order.issue`); anyone may **send a request** to a role, including the captain (`request.send`: viewscreen, power, target, hail, repair, course, alert, medical, security, other). Both live in `Ship.Orders.orders`, keyed by id, and appear on **every** console's orders board (each screen has the panel of `orders_panel`); an order addressed to a role is highlighted on that role's screen and sounds `order_new` (`order_flash` for priority `flash`).

| | Order (`kind: order`) | Request (`kind: request`) |
|---|---|---|
| created by | the captain (`command` console) | any console |
| answered by | the recipient: `order.ack` (seen), `order.done`, `order.reject {reason}` | the recipient: `request.accept`, `request.deny {reason}` |
| withdrawn by | the issuer: `order.cancel` | the sender: `order.cancel` (the recipient may also deny it) |
| states | `issued → acked → done`, `rejected`, `cancelled`, `expired` | `issued → accepted`, `denied`, `cancelled`, `expired` |

Priorities `routine < priority < urgent < flash` decide sorting, colour and sound; `flash` interrupts (the client may raise the board above the screen's other panels). `expires_s` gives an order a deadline (10 s to 1 h). The state machine and its errors (`not_permitted`: wrong actor; `conflict`: invalid transition) are fixed by `conformance/orders.json`.
A **stance** (`defensive`, `balanced`, `aggressive`, `evasive`, `stealth`) is the captain's standing doctrine: it appears in every header, steers the AI crew (18.5) and sets sensible defaults (an `aggressive` ship's tactical AI fires at designated targets without asking; a `stealth` ship's AI keeps shields down and emissions low).

### 18.4.2 Shared target designation and the science-to-tactical chain (`Ship.Target`, `Space.Analysis`)

`target.designate {cid}` (command, tactical or science) writes `Ship.Target.designated`; every console shows the designated contact with a reticle (viewscreen effect `target.designated`) and `target_designated` sounds. `target.lock` stays the tactical weapons lock; the designation is the team's *shared* picture ("this one").
Science starts an analysis (`science.analyze {cid, kind}`), which fills `Space.Analysis.analyses[cid]` over time (progress 0..100 then `findings`): class, hull, shield frequency, `weak_facing`, a set of **weaknesses** (`{system, effect, bonus 0..1}`), crew, cargo, threat 0..10. Tactical subscribes to `Space.Analysis` and sees the weaknesses; `target.exploit {cid, weakness}` aims for it (the server applies the bonus to the next weapons effects: faster shield collapse on the weak facing, a chance to hit a named system). Analysis time depends on the sensor mode, range and science efficiency; `analysis_complete` sounds.

### 18.4.3 Power rerouting between engineering and tactical (`request.send`, `power.reroute`)

Tactical presses "ASK ENG: POWER" (`request.send {to:"engineering", kind:"power", group:"Weapons", pct:60}`), which lands on engineering's board. A **structured** power request carries `group` and `pct`; a **typed** one (`request engineering/power=Weapons 60`) has them inside its text, and the server parses `<group> <pct>` out of it into the same two fields (so both forms look identical on the board); engineering **accepts** (`request.accept`) and uses `power.reroute {from_group, to_group, pct}` (two `power` settings done atomically by the server) or a preset (`power.preset`). If engineering is AI-held in `auto` mode, the AI accepts and performs reasonable requests (up to the pool's limits) and posts the result in `Ship.Log`; in `advise` mode it only answers "available/not available".

### 18.4.4 The shared viewscreen (`Ship.Viewscreen`)

`Ship.Viewscreen.mode` is `forward`, `target` (zoomed on the designated contact), `tactical` (top-down plot), `sector` (the sector map), `hail` (the other party's portrait) or `ship` (the selected contact). Only the captain sets it (`viewscreen.set`); others `request.send {kind:"viewscreen"}`. The **server never changes the viewscreen by itself**: communications asks (a request), the captain sets it. Every screen that has a `viewscreen` widget follows `Ship.Viewscreen` (scene id from the mode: `forward→main`, `target`, `tactical`, `ship`).

### 18.4.5 Damage control and engineering

Damage-control teams (the real `dmg team stat`: five teams of ten crew, default assignment Hull) are assigned from **operations or engineering** (`dmg.assign`). Engineering additionally sets **repair priority**: teams on a system repair faster in proportion to its level when several are damaged. Two typed forms exist: `priority <system> <1-5>` (`repair.priority {system, level}`) and `priority <list>` (`repair.priority {systems: [...]}`, an ordered list, most important first); the structured verb takes either (all three arguments are optional and the server needs one of the two forms, else `bad_args`). `Space.Damage.Stat` and `Space.Damage.Teams` are shared by both consoles.

### 18.4.6 Communications: hailing, negotiation, treaties (`Comms.Hails`, `Comms.Treaties`)

`comms.hail {cid}` opens a hail; an incoming hail appears as state `incoming` (sound `hail_incoming`, looping until answered or `deadline_s` runs out). `comms.answer {hail}` opens it. Each hail carries a **portrait** (`sprite` from the pack or a parametric `model` with `params` and a `mood`), a **dialogue** (`lines`, keyed 1, 2, ... with `from: us|them`) and the **options** the server offers now (`options`, keyed by option id, each with `text`, `kind` neutral/threat/offer/accept/refuse and `enabled`). `comms.say {hail, option}` picks one; the server answers with new lines and options and moves `attitude` (−100 hostile .. +100 friendly). Negotiations can end in a **treaty** (`ceasefire`, `trade`, `passage`, `aid`, `alliance`), recorded in `Comms.Treaties` with terms and expiry; breaking one (firing on a treaty partner) sets it `broken`, sounds `treaty_broken` and changes faction attitude. The captain can `comms.offer` directly, or `request.send {kind:"hail"}` to ask communications to open one. `comms.tune {freq}` tunes the panel (the real comm panel has a frequency). Communications and the captain make **ship-wide announcements** with `announce.send {scope, text}` (scope `ship`, `deck` or `role` with `to`): they go into `Ship.Log` (kind `announce`) and every client plays `announce`.

### 18.4.7 Medical: casualties affect efficiency (`Crew.Medical`, `Crew.Roster`)

Combat, boarding and failures create **casualties** (`Crew.Medical.casualties`, keyed by id: name, role, deck, injury minor/serious/critical, state untreated/treating/stable/recovered/dead, `eta_s`, assigned team). Medical **triages** (`medical.triage`), **assigns teams** (`medical.assign`), **discharges** and **quarantines** decks (`medical.quarantine`, also usable by security). Casualties lower the **efficiency** of the station their role holds: `Crew.Roster.roles[role].efficiency` (0..1) and `Crew.Medical.penalty[role]` give it; efficiency scales how fast that station's work happens (repair rate, sensor analysis speed, shield recharge, weapon reload, transporter cycle). An untreated critical casualty at a station costs 25 percentage points; a dead one 40; two minor 10; efficiency never drops below 0.2 while the role is held. Roles held by AI crew have a fixed baseline efficiency (0.8 for `auto`) that casualties also reduce. The status `degraded` appears below 0.7, `down` below 0.3.

### 18.4.8 Security, boarding parties, away teams (`Crew.Security`, `Crew.Away`)

`Crew.Security` has **decks** (integrity, sealed, intruder count, atmosphere), **intruders** (boarders: deck, count, state hidden/detected/engaged, armed), **security teams** (state, deck, order, arm level), the **brig cells** and the **lockdown** flag. An enemy boarding creates intruders and pushes the `event:boarding` context (3.3), so every player sees the security screen's alert and `intruder_detected` sounds. Security deploys teams (`security.deploy {team, deck, order}`: guard, patrol, intercept, repel, escort), arms them, seals decks (`security.seal`) and orders lockdown (`security.lockdown`, also the captain). Sealed decks stop movement and slow intruders but cut ventilation (atmosphere falls to `thin` then `none`, hurting crew). **Our** boarding actions: `marine.board {cid, team}` needs the target's shields down and a tractor lock or docking; the action resolves over time and reports through `Crew.Away`/`Ship.Log`.
**Away teams** (`Crew.Away.teams`: members, state aboard/beaming/away/returning/lost, location, order, health, report) are ordered by security (`away.order {team, order}`: hold, explore, retreat, extract, follow, attack) or by their own members when a player is **on** the team (context `away:<team>`, screen `fspace-crew/away`). `away.recall` and `transporter.recall` extract them.

### 18.4.9 Sector map, course plotting, waypoints (`Space.Map`)

`Space.Map` holds the **sector** (`id`, `name`, `size_m`), **bodies** (stars, planets, stations, asteroid fields, anomalies, gates, wrecks, with positions in metres), **waypoints** (set by helm, captain or science: `nav.waypoint_add {name, pos}`; a click on empty space in the `sector-map` widget emits the position) and the plotted **course** (`legs`, current leg, `eta_s`, `dist_m`, mode, `engaged`). Helm **plots** (`nav.plot {legs}` or `nav.plot_to {cid}`), **engages** (`nav.engage {impulse|warp}`) and **cancels**; the captain may also plot. The same map is the `sector` viewscreen mode. Fuel (`Space.Fuel`) constrains warp.

### 18.4.10 Missions and the objective log (`Mission.Objectives`)

Several missions can run at once, but **`Mission.Objectives` shows the single tracked mission**: its `mission` (`id`, `title`, `briefing`) and its **objectives** (`active`, `done`, `failed`, `hidden`; optional ones; progress `{cur, max}`; a `waypoint` id that `nav.plot` can use; `deadline_t`); `running` is a small summary of every running mission (`{id: {title, done, total}}`) so the captain can pick another. The captain **tracks** one (`mission.track {id}`); the tracked objective's waypoint is shown on the map. **Offered** missions (not yet accepted) are a separate document, **`Mission.Offers`** (`offers` keyed by id: title, briefing, giver, reward, difficulty, expiry), read by `command` and `communications`; the captain accepts or declines (`mission.accept {id}`, `mission.decline {id}`), and an accepted offer becomes a running mission. Changes append to `Ship.Log` (kind `mission`) and sound `objective_new` / `objective_done` / `objective_failed`.

### 18.4.11 Alerts, stance, the log (`Space.Ship.Status.alert`, `Ship.Orders.stance`, `Ship.Log`)

The alert is set with `alert.set` (green/yellow/red) from **command, tactical, navigation and operations** (the alert control of every theme, 6.15; the other consoles may *ask* the captain) and the stance with `stance.set` (the captain). **`Ship.Log`** is the ship's running log, a keyed map of the last 100 entries (`kind`: order, request, announce, alert, mission, system, comms, medical, security; `severity`: info, warn, alert). Every screen can show a filtered `log` widget.

### 18.4.12 Crew roster and status board (`Crew.Roster`)

`Crew.Roster.roles` has one entry per role: `console`, `holder` (player name, or null), `ai` (true while AI crew holds it), `ai_mode`, `efficiency`, `status` (`ok`, `degraded`, `down`, `vacant`). `crew` lists named officers (name, role, deck, status, efficiency); `totals` counts aboard/injured/dead/away. The command screen shows it as a status board and drives `crew.relieve`, `ai.mode`, `crew.assign` from it.

## 18.5 AI crew and role handoff

Every role can be held by a **player** or by **AI crew**. The captain sets, per role, the **AI mode** (`ai.mode {role, mode}`). The **default is `auto` for every role except the captain's (`off`)**, so a ship with one player is playable out of the box:

| Mode | An unmanned role |
|---|---|
| `off` | stays **vacant**: nothing happens at that station |
| `advise` | the AI watches and posts **requests/suggestions** to the captain and to other roles ("Tactical AI: recommend shields up") but takes no action itself |
| `auto` | the AI acts on **orders addressed to its role** and on the **stance doctrine**, within its competence (efficiency baseline 0.8), and reports in `Ship.Log` |

What an `auto` AI does: helm follows the plotted course and evades on `evasive`; tactical fires on the designated target when the stance allows and keeps shields raised on yellow/red; operations works hatches, doors, the tractor on orders; engineering keeps power balanced, accepts power requests and keeps damage-control teams on the worst damage; science analyses the designated target; communications answers hails with the stance's default replies; medical triages and treats; security deploys teams against intruders and seals breached decks.

(In `examples/messages/Crew.Roster--full.json` the security role is therefore `ai: true, ai_mode: auto` until a player takes it.)

**Handoff rules** (fixed by `conformance/roster.json`):
- A player who leaves (`unman`, disconnect, idle timeout) hands the role to the AI **if its mode is not `off`**; otherwise the role is vacant. The other consoles see the change at once in `Crew.Roster` and `Cobra.Console` (`console.ai`).
- A player **takes** a vacant or AI-held console with `console.man` immediately; the AI stops and **hands over its pending orders** (the new holder sees them on the board); a console held by another **player** cannot be taken (`console_taken`).
- The captain **relieves** a human (`crew.relieve`: the AI takes over if allowed), **assigns** a player to a role (`crew.assign`), and sets AI modes. Nobody else can (`not_permitted`). A holder may **hand off** to another player (`crew.handoff`); an AI-held role cannot be handed off.
- The captain role itself: if the captain leaves, the highest-ranked present player (server rule) becomes captain; with no player aboard the ship goes to AI mode (`ship.ai`, 16.4).
- The **player can always override**: any order or setting the AI made is replaced by the player's verb; `ai.mode off` stops the AI at once.

## 18.6 Data packages (all `Ship.*`, `Crew.*`, `Comms.*`, `Mission.*`, `Space.*`)

All use the envelope of 3.2 (`seq`, `ship`, `epoch`, `full`, `d`; merge patch; keyed maps; resync) and are subscribed per console as below. **A server declares its own geometry:** `Space.Shields.facings` lists whichever facings the ship has (the standard names are `fore`, `aft`, `port`, `starboard`, `dorsal`, `ventral`, but a 2-D simulation may have four), and `Space.Map.sector.size_m` is the sector's real size; a client MUST draw the facings that are present and use `size_m`, and MUST NOT assume six facings or a sector of 2×10⁹ m (the examples use 2×10⁹; the PoC's 2-D sim uses 2×10⁸ and four facings). `shield.set` accepts any facing name the server listed, or `all`. Documents are in `schemas/states.json`; examples in `examples/messages/<Package>--full.json`.

| Package | Consoles | Default rate | Holds |
|---|---|---|---|
| `Ship.Orders` | every console | 1 s / on change | the captain's stance and the board of orders and requests |
| `Ship.Target` | every console | on change | the shared target designation |
| `Ship.Viewscreen` | every console | on change | what the main viewscreen shows |
| `Ship.Log` | every console | on change | the ship's log (last 100 entries) |
| `Ship.Cargo` | `command`, `operations` | on change | cargo bays and their items |
| `Crew.Roster` | every console | on change | who holds each role, AI or human, efficiency |
| `Crew.Medical` | `command`, `medical` | 1 s | casualties, medical teams, quarantine, efficiency penalties |
| `Crew.Security` | `command`, `security` | 500 ms in an event, else 2 s | decks, intruders, security teams, brig cells, lockdown |
| `Crew.Away` | `command`, `operations`, `security` | 1 s | away teams and where they are |
| `Comms.Hails` | `command`, `communications` | on change | hails and their dialogue, portraits and options |
| `Comms.Treaties` | `command`, `communications` | on change | treaties with factions |
| `Mission.Objectives` | `command`, `navigation`, `science` | on change | the **tracked** mission and its objectives, plus a summary of every running mission |
| `Mission.Offers` | `command`, `communications` | on change | missions offered to the ship, not yet accepted |
| `Space.Map` | `command`, `navigation`, `science` | on change (course: 1 s) | sector bodies, waypoints and the plotted course |
| `Space.Analysis` | `command`, `tactical`, `science` | on change | science analyses and the weaknesses they found |
| `Space.Transporter` | `command`, `operations`, `security` | 500 ms | pads, destinations with READY/blocked reasons, lock, buffer, power, progress |
| `Space.Weapons` | `command`, `tactical` | 500 ms | weapon mounts, torpedo tubes, stock, target (the real components' settings, designed shape) |
| `Space.Shields` | `command`, `tactical`, `engineering` | 1 s | shield facings and frequency |
| `Space.Nav` | `command`, `navigation`, `tactical`, `science` | 500 ms | speed, bearing, heading, warp, position |
| `Space.Fuel` | `command`, `navigation`, `engineering` | 5 s | fuel tanks |
| `Space.Comms` | `command`, `science`, `communications` | on change | the comms panel: tuned frequency, channels |

**Who subscribes to what** (also in `schemas/index.json`). Every manned console also gets the **shared set** `Ship.Orders`, `Ship.Target`, `Ship.Viewscreen`, `Ship.Log`, `Crew.Roster`, and `Space.Ship.Status` is always on.

| Console | Packages it may subscribe to (besides the shared set) |
|---|---|
| `command` | `Space.Transporter`, `Ship.Cargo`, `Space.Contacts`, `Space.Map`, `Space.Nav`, `Space.Weapons`, `Space.Shields`, `Space.Damage.Stat`, `Space.Power`, `Space.Ops.Stat`, `Space.Analysis`, `Comms.Hails`, `Comms.Treaties`, `Mission.Objectives`, `Mission.Offers`, `Crew.Medical`, `Crew.Security`, `Crew.Away`, `Space.Fuel`, `Space.Power.Group`, `Space.Damage.Teams`, `Space.Scan.Report`, `Space.Comms`, `Space.Longrange` |
| `navigation` | `Space.Nav`, `Space.Map`, `Space.Contacts`, `Space.Fuel`, `Mission.Objectives` |
| `tactical` | `Space.Weapons`, `Space.Shields`, `Space.Contacts`, `Space.Nav`, `Space.Analysis` |
| `operations` | `Space.Ops.Stat`, `Space.Power`, `Space.Power.Group`, `Space.Damage.Stat`, `Space.Damage.Teams`, `Space.Tractor`, `Space.Contacts`, `Crew.Away`, `Space.Transporter`, `Ship.Cargo`, `Space.Scan.Report`, `Space.Longrange` |
| `engineering` | `Space.Power`, `Space.Power.Group`, `Space.Damage.Stat`, `Space.Damage.Teams`, `Space.Shields`, `Space.Fuel` |
| `science` | `Space.Contacts`, `Space.Analysis`, `Space.Nav`, `Space.Map`, `Space.Scan.Report`, `Space.Comms`, `Space.Longrange`, `Mission.Objectives` |
| `communications` | `Comms.Hails`, `Comms.Treaties`, `Space.Contacts`, `Space.Comms`, `Mission.Offers` |
| `medical` | `Crew.Medical` |
| `security` | `Crew.Security`, `Crew.Away`, `Space.Ops.Stat`, `Space.Contacts`, `Space.Transporter` |

The `command` console is the only one that may read nearly everything (the captain sees the whole ship); every other console reads its own work plus the shared set.

## 18.7 Rooms, away teams, docking and events (contexts)

Screens are triggered not only by **manning a console** but by **contexts** (3.3). The server pushes a context when the player **enters a room that has a screen**, **joins an away team**, **docks**, or an **event** needs attention (boarding alert, an incoming hail the player is the communications officer for, a mission beat). Rooms and their default screens:

| Room (context key) | Screen | Subscribes | Verbs offered in the room |
|---|---|---|---|
| Transporter Room (`room:transporter`) | `fspace-crew/transporter` | `Space.Transporter`, `Space.Contacts`, `Crew.Away`, `Space.Power` | `transporter.select`, `transporter.assign`, `transporter.lock`, `transporter.tune`, `transporter.energize`, `transporter.abort`, `transporter.recall`, `scan.transporter` |
| Sickbay (`room:sickbay`) | `fspace-crew/medical` | `Crew.Medical`, `Crew.Roster` | `medical.triage`, `medical.assign`, `medical.discharge`, `medical.quarantine` |
| Engineering (`room:engineering`) | `fspace-crew/engineering` | `Space.Power`, `Space.Power.Group`, `Space.Damage.Stat`, `Space.Damage.Teams` | `power.set`, `dmg.assign`, `power.reroute`, `power.preset`, `repair.priority` |
| Cargo Bay (`room:cargo`) | `fspace-crew/cargo` | `Ship.Cargo`, `Space.Transporter` | `cargo.move`, `cargo.jettison`, `cargo.manifest` |
| Brig (`room:brig`) | `fspace-crew/security` | `Crew.Security` | `security.seal`, `security.lockdown` |

- **Away team** (`away:<team>`, kind `away`, priority 60): a player on an away team gets the `away` screen (their team, orders, recall). Verbs: `away.order`, `away.recall` (the `away:*` token).
- **Docking** (`dock:<contact>`, kind `dock`, priority 40): while docked or in a docking approach, the helm screen is offered with doors and tractor shown; ends on undock.
- **Events** (`event:<id>`, kind `event`, priority 80, usually with `ttl_s`): `event:boarding` shows the security screen to the people who can act on it for the duration of the alert; `event:hail` shows communications.
A player in the Transporter Room who then mans the Operations console sees the Operations screen on top (priority 100); unmanning returns to the Transporter Room screen with its data still live (vector `manned-console-on-top-then-unman-returns`).

## 18.8 The Transporter Room: a very different console

The transporter deliberately **does not look or feel like the other consoles**. Where the others are lists and buttons, this one is an **instrument**: a pad diagram in the middle, **sliders** for power and pattern integrity on either side, and a **hold-to-confirm** control for the one irreversible action. Screen id `fspace-crew/transporter`; it opens when the player enters the Transporter Room (context `room:transporter`) or from the Operations console.

**Package `Space.Transporter`** (schema `space.transporter.json`; example `Space.Transporter--full.json`):

| Field | Meaning |
|---|---|
| `state` | `ready`, `locking`, `charging`, `energizing`, `cycling`, `cooldown`, `offline`, `blocked` |
| `mode` | `down`, `up`, `swap` while a cycle runs, else null |
| `pads` | map `1..8` → `{label, state?: empty|occupied|energizing|arrived, occupants: {id: {name, role?, kind?: crew|prisoner|cargo|away}}}`: who stands on each pad |
| `destinations` | map by contact id → `{cid, name, distance_m, distance_text?, in_range, status: ready|blocked, reasons[], reason_text?, lock_quality}`; `reasons` ⊆ `shields` (their shields are up), `range`, `power`, `cooldown`, `obstruction`, `lock`, `offline`; `reason_text` is a ready-made explanation for the UI |
| `selected` | `{cid}` or null: the chosen destination |
| `lock` | `{state: none|acquiring|held|lost, quality 0..1, dest?: cid the lock is on}` |
| `buffer` | `{level 0..1, integrity 0..1}`: the pattern buffer fill and the integrity of what is in it |
| `power` | `{draw_w, available_w, allocated_pct}` |
| `tune` | `{power_pct, pattern_pct}`: the two sliders |
| `progress` | `{pct 0..100, phase: idle|dematerialise|transit|rematerialise, eta_s}` |
| `range_m`, `cooldown_s` | transporter range; time until usable again |

**Interaction.** (1) The destination list shows every contact with **distance and READY/blocked reasons**; selecting one sends `transporter.select {cid}`. (2) `transporter.lock {cid?}` acquires a **pattern lock** (with `cid` it selects that destination first): `lock.state` goes `acquiring → held` and `quality` rises over a few seconds; quality drops with distance, with the target's interference and as the ship manoeuvres. (3) `transporter.assign {pad, team}` puts a team on a pad (the pad diagram shows occupants; clicking a pad selects it). (4) **Sliders** `transporter.tune {param: power|pattern, value}` (continuous, ≤ 10/s): *power* sets the share of ship power allocated (more power = faster cycle and better lock but a higher draw); *pattern* biases between speed (low) and **pattern integrity** (high: slower, safer). (5) **Energize** is a **hold-to-confirm** button (`hold_ms: 1500`): `transporter.energize {direction: down|up|swap, cid?}` starts the cycle (an optional `cid` selects the destination in the same step): `state` goes `charging → energizing → cycling`, `progress` runs dematerialise → transit → rematerialise, the buffer empties, `buffer.integrity` is the chance the pattern arrives whole. (6) **Abort** (`transporter.abort`) stops a cycle at the cost of pattern integrity. (7) `transporter.recall {team}` is the emergency extraction (also available to security and the captain).
**Blocking reasons are computed by the server** and shown verbatim: shields up at the destination (a hostile ship's shields must be down, a friendly ship may open its own), out of range (`range_m`), insufficient power (`power.available_w` below the cycle's draw), cooling down, an obstruction (a nebula, an ion storm), no lock yet, transporter offline (damaged component). `transporter.energize` with a blocking reason answers `conflict` with the reason as `hint`.
**Success model (a suggestion for the PoC).** `p(success) = lock.quality × pattern_integrity × efficiency(operations)` where `pattern_integrity` rises with `tune.pattern_pct` and falls with distance and interference; a failed cycle injures or loses members (casualties in `Crew.Medical`, `lost` in `Crew.Away`). The cycle time is `base × (1.6 − 0.6 × power_pct/100) × (1.4 − 0.4 × pattern_pct/100)` seconds (a base of 6 s).
**Look and sound.** A dark panel with a large illuminated **pad diagram** (concentric pads, occupants as figures that shimmer during the cycle), vertical sliders left and right with luminous fill, a slow shimmering progress arc, and one big red-bordered hold-to-energize button. Sounds: `transporter_energize` (falls back to `beam_shimmer`), `transporter_abort` (falls back to `console_error`), `lock_acquired`, `lock_lost`; the viewscreen effect `transporter.beam` (renderer-owned) plays on the destination. Other clients: `gtf` draws the pads as a character diagram and the sliders as `[===   ]` bars driven by `+`/`-`; the hold-to-confirm is "press Enter three times in two seconds".

**Other rooms.** *Sickbay* (`room:sickbay` → the `medical` screen) lists casualties with triage buttons, a team table and the efficiency table. *Engineering* (`room:engineering` → the `engineering` screen) is the power console with the damage-control team assigner and request board. *Cargo Bay* (`room:cargo` → `cargo`) shows bays and items with move and jettison (`Ship.Cargo`); the brig is part of the `security` screen (`room:brig`).

## 18.9 Screens per role

The reference pack `examples/packs/fspace-crew/pack.json` defines these screens (ids are `fspace-crew/<id>`; all follow chapter 6 and are checked by `tools/validate.py`: every widget, expression and verb resolves). Each contains the real `textport`; free text goes through the real input bar.

| Screen id | Console / context | Widgets | Reads | Sends |
|---|---|---|---|---|
| `fspace-crew/command` | command | button, list, log, portrait, sector-map, table, textport, viewscreen | `Comms.Hails`, `Crew.Roster`, `Mission.Objectives`, `Mission.Offers`, `Ship.Log`, `Ship.Orders`, `Ship.Viewscreen`, `Space.Contacts`, `Space.Map`, `Space.Nav`, `Space.Ship.Status` | `ai.mode`, `alert.set`, `crew.relieve`, `mission.accept`, `mission.decline`, `mission.track`, `order.ack`, `order.done`, `order.issue`, `order.reject`, `request.accept`, `request.deny`, `stance.set`, `viewscreen.set` |
| `fspace-crew/navigation` | navigation | button, joystick, radar, sector-map, table, textport, viewscreen | `Ship.Orders`, `Space.Contacts`, `Space.Map`, `Space.Nav`, `Space.Ship.Status` | `helm.dock`, `helm.heading`, `helm.speed`, `helm.stick`, `helm.stop`, `helm.undock`, `helm.warp`, `nav.cancel`, `nav.engage`, `nav.plot`, `nav.plot_to`, `nav.waypoint_add`, `nav.waypoint_remove`, `order.ack`, `order.done`, `order.reject`, `request.accept`, `request.deny` |
| `fspace-crew/tactical` | tactical | bar-list, button, log, scope, table, textport | `Ship.Log`, `Ship.Orders`, `Space.Analysis`, `Space.Contacts`, `Space.Shields`, `Space.Ship.Status`, `Space.Weapons` | `order.ack`, `order.done`, `order.reject`, `request.accept`, `request.deny`, `request.send`, `shield.drop`, `shield.raise`, `target.designate`, `target.exploit`, `target.lock`, `weapon.fire`, `weapon.torpedo` |
| `fspace-crew/operations` | operations | bar, bar-list, button, contact-picker, table, team-assigner, textport | `Ship.Orders`, `Space.Contacts`, `Space.Damage.Teams`, `Space.Ops.Stat`, `Space.Power`, `Space.Ship.Status`, `Space.Tractor`, `Space.Transporter` | `dmg.assign`, `dock.doors`, `hatch.toggle`, `order.ack`, `order.done`, `order.reject`, `request.accept`, `request.deny`, `scan.lrs`, `scan.passive`, `scan.srs`, `scan.transporter`, `tractor.engage`, `tractor.lock`, `tractor.reset`, `transporter.abort`, `transporter.energize`, `transporter.lock` |
| `fspace-crew/engineering` | engineering | bar-list, button, group-picker, log, slider, table, team-assigner, textport | `Ship.Log`, `Ship.Orders`, `Space.Damage.Stat`, `Space.Damage.Teams`, `Space.Power`, `Space.Power.Group`, `Space.Ship.Status` | `dmg.assign`, `order.ack`, `order.done`, `order.reject`, `power.preset`, `power.reroute`, `power.set`, `request.accept`, `request.deny` |
| `fspace-crew/science` | science | button, contact-picker, list, log, radar, table, textport | `Ship.Log`, `Ship.Orders`, `Space.Analysis`, `Space.Contacts`, `Space.Longrange`, `Space.Scan.Report`, `Space.Ship.Status` | `contact.tag`, `nav.waypoint_add`, `order.ack`, `order.done`, `order.reject`, `request.accept`, `request.deny`, `request.send`, `scan.dock`, `scan.internal`, `scan.lrs`, `scan.passive`, `scan.srs`, `science.analyze`, `sensors.mode`, `target.designate` |
| `fspace-crew/communications` | communications | button, list, log, portrait, slider, table, textport | `Comms.Hails`, `Comms.Treaties`, `Ship.Log`, `Ship.Orders`, `Space.Ship.Status` | `announce.send`, `comms.answer`, `comms.end`, `comms.hail`, `comms.offer`, `comms.say`, `comms.tune`, `order.ack`, `order.done`, `order.reject`, `request.accept`, `request.deny` |
| `fspace-crew/medical` | medical | button, log, table, textport | `Crew.Medical`, `Crew.Roster`, `Ship.Log`, `Ship.Orders`, `Space.Ship.Status` | `medical.assign`, `medical.discharge`, `medical.quarantine`, `medical.triage`, `order.ack`, `order.done`, `order.reject`, `request.accept`, `request.deny` |
| `fspace-crew/security` | security | button, log, schematic, table, textport | `Crew.Security`, `Ship.Log`, `Ship.Orders`, `Space.Ship.Status` | `marine.board`, `order.ack`, `order.done`, `order.reject`, `request.accept`, `request.deny`, `security.arm`, `security.deploy`, `security.lockdown`, `security.seal` |
| `fspace-crew/transporter` | operations | bar, button, gauge, pad-diagram, slider, table, textport | `Crew.Away`, `Space.Transporter` | `transporter.abort`, `transporter.assign`, `transporter.energize`, `transporter.lock`, `transporter.recall`, `transporter.select`, `transporter.tune` |
| `fspace-crew/cargo` | operations | button, table, textport | `Ship.Cargo` | `cargo.jettison`, `cargo.manifest`, `cargo.move` |
| `fspace-crew/away` | security | button, log, table, textport | `Crew.Away`, `Ship.Log` | `away.order`, `away.recall` |

**Layouts in words.** `command`: the large `viewscreen` (or the sector map or the hail portrait, by `Ship.Viewscreen.mode`) with mode buttons beneath; to the right stance and alert buttons, preset orders and the crew status board with RELIEVE / AI AUTO / AI ADVISE / AI OFF for the selected role; objectives and the orders board; the log along the bottom. `navigation`: the viewscreen and the sector map (a click plots a waypoint), the **helm controls** (the optional `joystick` where the client has one, otherwise `helm-controls`: type a bearing or step it, speed and warp entry, STOP, COURSE TO CONTACT, ENGAGE, DOCK/UNDOCK; fully operable with `helm-controls` alone, which is what gtf uses), the waypoint table with PLOT / ENGAGE / CANCEL, a **radar** and a **contact list** (what is out there). `tactical`: the scope, weapon bars, shield facings, SHIELDS UP/DOWN, LOCK, DESIGNATE, FIRE; at the right science's analysis table and the weaknesses of the selected contact with EXPLOIT. `operations`: the real console's panels (vessel, hatch, doors, tractor, contacts, scans) plus a **compact power overview** (pools with watts, groups as bars, where the power goes), the damage-control team assigner and a compact transporter panel. `engineering`: the group picker, presets, the selected group's components, the power slider and REROUTE buttons, the damage-control assigner and system bars. `science`: radar and contact picker, the four analysis buttons, DESIGNATE and TAG, sensor modes, the **scan tabs** (SRS, LRS, PASSIVE, INTERNAL, DOCKSCAN as mode tabs, with the scan panel showing the selected mode's document, 6.11) and the analysis tables. `communications`: the hail list, the portrait of the selected hail, the dialogue log, the option list, the treaties table, the tuning slider and announcements. `medical`: casualties, medical teams, the efficiency table, quarantine. `security`: the deck schematic (zones tinted by deck integrity), the deck table, the team table with deploy orders, ARM / STUN / BOARD, the brig cells. `cargo`, `away`: as in 18.8.

**New widgets** (schemas/widgets.catalogue.json, all `core`): `helm-controls` (the joystick-free helm), `sector-map` (bodies, waypoints, course; `select` and `plot` events), `portrait` (a face from a sprite or a parametric `face` model with `params` and `mood`), `log` (a scrolling log of `Ship.Log`-shaped rows), `pad-diagram` (the transporter pads); and the `button` prop `hold_ms`. `gtf` draws them in cells (a character map for the sector, a text block with a mood glyph for the portrait); `SquatClient` draws them natively.

## 18.10 Sound events and viewscreen scenes

**The alert is ship-wide (normative, 9.3.1).** The red-alert loop (`Sound.Play` key `alert`) plays for **every player aboard in every room, away team and console**, is replaced on escalation, stopped by `Sound.Stop {key:"alert"}` and stopped locally when the player leaves the ship; the screens show the alert on every context too (6.17.1), and a hit on the ship shakes the display (6.18).

The sound events of this chapter extend 9.2. Each falls back to an existing generated sample (`assets/sounds`). The eight crew events the proof-of-concept server emits (`order_new`, `request_new`, `announce`, `objective_done`, `hail_incoming`, `casualty`, `comm_beep`, `order_flash`) and the twelve base events that earlier lacked one (`alert_off`, `yellow_alert`, `beam_shimmer`, `docking_door`, `lock_acquired`, `lock_lost`, `phaser_hit`, `power_up`, `shield_up`, `torpedo_travel`, `tractor_engage`, `transporter_energize`) **all have data-only synthesis recipes** in `examples/recipes/` and in the reference sound pack `examples/packs/fspace-sounds` (28 events, 26 recipes), so every emitted event has a sound without any audio file.

| Event | Category | Pri | Params | Meaning | Falls back to the existing sample |
|---|---|---|---|---|---|
| `order_new` | ui | 7 | – | a new order or request addressed to you | `comm_beep` |
| `order_flash` | alert | 9 | – | a FLASH priority order | `proximity_warning` |
| `order_done` | ui | 4 | – | an order you issued was completed | `console_confirm` |
| `request_new` | ui | 6 | – | a request from another role | `comm_beep` |
| `target_designated` | ui | 6 | – | the shared target changed | `lock_acquired` |
| `analysis_complete` | ui | 5 | – | a science analysis finished | `console_confirm` |
| `waypoint_set` | ui | 3 | – | a waypoint was added | `console_confirm` |
| `course_engaged` | system | 5 | – | the plotted course was engaged | `warp_engage` |
| `hail_incoming` | alert | 8 | – | an incoming hail | `comm_beep` |
| `hail_connected` | ui | 5 | – | a hail was answered | `console_confirm` |
| `hail_ended` | ui | 4 | – | a hail ended | `lock_lost` |
| `treaty_signed` | ui | 6 | – | a treaty took effect | `console_confirm` |
| `treaty_broken` | alert | 7 | – | a treaty was broken | `proximity_warning` |
| `announce` | ui | 7 | – | a ship-wide announcement chime | `comm_beep` |
| `objective_new` | ui | 5 | – | a new objective | `console_confirm` |
| `objective_done` | ui | 6 | – | an objective was completed | `console_confirm` |
| `objective_failed` | alert | 6 | – | an objective failed | `lock_lost` |
| `casualty` | alert | 7 | severity (0..1) | crew were injured | `proximity_warning` |
| `intruder_detected` | alert | 9 | – | intruders aboard | `red_alert` |
| `bulkhead_seal` | system | 5 | – | a deck was sealed | `hatch_close` |
| `transporter_energize` | system | 6 | – | a transporter cycle begins | `beam_shimmer` |
| `transporter_abort` | alert | 7 | – | a transporter cycle was aborted | `console_error` |
| `away_team_hit` | alert | 7 | – | an away team is under fire | `hull_hit` |
| `console_handoff` | ui | 4 | – | a role changed hands | `console_confirm` |
| `ai_crew_takeover` | ui | 4 | – | the AI crew took a role | `power_down` |

**Scene data** (7.8) used by the crew game: scenes `main` (forward), `target` (`fov_deg` 20, `focus: designated`: a zoomed view of the shared target), `tactical` (`projection: topdown`, `fov_deg` 120: a top-down plot), `ship` (`focus: selected`), with effects `target.designated` (a `reticle`), `transporter.beam` (a `transporter` shimmer on the destination), plus the earlier `fire.phaser`, `fire.torpedo`, `hit`, `hit.shield`, `destroyed`. The `hail` and `sector` modes use the `portrait` and `sector-map` widgets instead of a scene. `Ship.Viewscreen.mode` selects the scene id.

## 18.11 Balance sketches (for the PoC; not protocol)

Suggested numbers so the game plays: crew 24 named plus anonymous; five damage-control teams of 10 crew repairing 1% of a system per crew-minute at efficiency 1; science analysis 30 s (hull) to 90 s (crew, cargo) at range 10⁶ m and efficiency 1, doubled per decade of range; shields recharge 2% per second at full power; medical treatment 60 s (minor), 180 s (serious), 420 s (critical) per team of 3; boarding party resolution 20-60 s depending on teams and sealed decks; AI crew efficiency 0.8; hails time out after 90 s; orders default to no expiry; the Transporter Room's base cycle 6 s.

## 18.12 What each implementer needs from this chapter

- **Evennia server (workstream E):** the 9 consoles and the room/away/dock/event **contexts** (3.3, 18.7): when to push and pop them; the `Space.Transporter` model and its blocking reasons (18.8); the new data documents and rates (18.6); the verb set with the permission tokens and the processing order of 4.3 (replay `conformance/commands.json`, `orders.json`, `roster.json`); the AI crew modes (18.5); casualties and efficiency (18.4.7); analysis (18.4.2); hail dialogue state machine (18.4.6); the sound events (18.10); `Cobra.Commands` chunking of the catalogue (2.4).
- **Pack author (workstream P):** the screens of 18.9 as the starting point (all exist in `examples/packs/fspace-crew`), the four empire variants (themes and tokens), the scenes and sprites; sound maps for the new events; the `fspace-crew` screens must keep passing `tools/validate.py`.
- **gtf and SquatClient (G, S):** the context stack and reference counting (3.3, `conformance/contexts.json`), the four new widgets and `hold_ms`, `Cobra.Commands`, `console.ai`, the order board interactions, per-room screens, and the new sound events.
