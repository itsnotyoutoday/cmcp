# 5. Package catalogue for a space game

Schemas: `schemas/states.json` (the state documents) and `schemas/space.*.json` (the envelopes). Examples: `examples/messages/Space.*--full.json` and `--delta.json`.
All data packages use the envelope of chapter 3.2.1. Names are `Space.<Topic>[.<Sub>]`; one namespace root keeps the names two segments or more (chapter 1.4).

## 5.1 Where the data comes from

The package shapes below come from the running CobraMUSH dev game ("SS Booty King", a Marauder-class vessel) and its source tree
(`~/mush/CobraMUSH`: the space engine `space*.c`, `space_components.c`, and the design notes in `docs/`). Read-only commands were run
from the Operations, Tactical and Science consoles. Marking used in this chapter:

- **live-verified**: the printed output was observed and the mapping is exact. The original text is quoted.
- **designed**: defined in chapter 18 (the role-based crew game). Where the engine has the matching component (`Phaser`, `Shield`, `Torpedo Rack`, `Tractor Beam`, `Transporter`, ...) its settings and commands guided the shape; the player-facing text of those consoles was not observed live, so the document shapes are the specification, not a transcript.

The server should compute these documents from the engine's own state (the space engine, or the `fspaced` daemon when it exists), **not** by parsing printed text. Printed text is quoted only to fix names, units and meaning.

## 5.2 Conventions

- Units are SI: watts, metres, seconds; percentages are 0..100; fractions 0..1. Distances printed as `394044km`, `0.87AU`, `797.8m` become `distance_m` (1 AU = 149 597 870 700 m) plus the printed form in `distance_text`.
- A **bearing** is `{az, mark}` in degrees: azimuth 0..360 and elevation 'mark' -90..90. The game prints `333+22` for az 333, mark +22, and `271-27` for az 271, mark -27.
- Ids: contacts by integer **CID** (map key is the CID as a string), power groups by their number `"1"`..`"7"` (the game numbers them: Arrays(1), Cloak(2), Fuel(3), Operations(4), Shields(5), Warp(6), Weapons(7)), damage teams by number, systems and components by the exact name the game prints with underscores (`Port_Nacelle`, `Long_Range_Sensor`).
- A package MAY be absent on a ship that lacks the component (`fuel stat` on the dev ship answers "COMPUTER: Unrecognized Program."): it is then simply not listed in `Welcome.packages` for that ship.

## 5.3 Packages and the consoles that may subscribe

| Package | Operations | Science | Tactical | Navigation | Default rate | Status |
|---|:-:|:-:|:-:|:-:|---|---|
| `Space.Ship.Status` | always | always | always | always | 1 s | live-verified |
| `Space.Damage.Stat` | ✔ | | | | 1 s | live-verified |
| `Space.Damage.Teams` | ✔ | | | | on change | live-verified |
| `Space.Power` | ✔ | | | | 1 s | live-verified |
| `Space.Power.Group` | ✔ | | | | 1 s | live-verified |
| `Space.Ops.Stat` | ✔ | | | | on change | live-verified |
| `Space.Tractor` | ✔ | | | | on change | live-verified |
| `Space.Contacts` | ✔ | ✔ | ✔ | ✔ | 1 s | live-verified (`srs`) |
| `Space.Nav` | | ✔ | ✔ | ✔ | 500 ms | partly live-verified; designed (18) |
| `Space.Weapons` | | | ✔ | | 500 ms | designed (18) |
| `Space.Shields` | | | ✔ | | 1 s | designed (18); engineering and command read it too |
| `Space.Fuel` | ✔ | | | ✔ | 5 s | designed (18); not on the dev ship |
| `Space.Comms` | | ✔ | | | on change | designed (18) |
| `Space.Longrange` | ✔ | ✔ | | | on request | designed (4.3.1): the `lrs` result |
| `Space.Scan.Report` | ✔ | ✔ | | | event | live-verified (`passive`) |

This table is the **four-console game of the live CobraMUSH dev ship**. The role-based crew game adds five consoles (`command`, `engineering`, `communications`, `medical`, `security`) and the packages `Ship.*`, `Crew.*`, `Comms.*`, `Mission.*`, `Space.Map`, `Space.Analysis`, `Space.Transporter`; their subscription matrix is in 18.6 and `schemas/index.json`. A console may subscribe only to its column; `Cobra.Subscribe` for anything else is rejected with `not_subscribable`. A game may widen the table; `Welcome.consoles` and `Cobra.Console.subscribe` are authoritative.
(In the session the project owner supplied, `dmg team stat` typed before manning the Operations console answered "That function is not available from this console.", and the same text appeared when functions were tried from the Tactical console on the dev game; the table mirrors that rule. Which exact commands produced which refusals in my own probe could not be attributed because replies lagged; see chapter 15, Q4.)

## 5.4 Documents

### `Space.Damage.Stat` (live-verified)
```
 Port_Nacelle                  [=================---] <86.4/100.0>
 Starboard_Nacelle             [=================---] <86.4/100.0>
 Hull Status:                  [==================--] <806.16/875.00>
```
```json
{"hull":{"cur":806.16,"max":875.0},"systems":{"Port_Nacelle":{"cur":86.4,"max":100.0},"Starboard_Nacelle":{"cur":86.4,"max":100.0}}}
```
`systems` holds every damageable component (names as printed). Integrity fraction is `cur/max`.

### `Space.Damage.Teams` (live-verified)
```
 T#    Crew          Assignment
 1      10           Hull          ... teams 1..5, crew 10 each
```
```json
{"teams":{"1":{"crew":10,"assign":"Hull"}, "...":{}},"assignable":["Hull","Port_Nacelle","Starboard_Nacelle"]}
```
`assignable` is optional; when present it is the list of names `dmg assign` accepts (the UI offers exactly these).

### `Space.Power` (live-verified)
```
 Arrays(1)  [=-----] 5% (350MW)     Power Pools: Main 5.4GW, Aux 1GW, Battery 4MW, Total 6.4GW
 Warp(6)    [=====-] 55% (3.5GW)    Components: 3.855GW 60%   Repair: 0W   Battery Charge: 150W
```
```json
{"pools":{"main_w":5.4e9,"aux_w":1e9,"battery_w":4e6,"total_w":6.4e9},"components":{"w":3.855e9,"pct":60},
 "repair":{"w":0,"pct":0},"battery_charge":{"w":150,"pct":0},
 "groups":{"1":{"name":"Arrays","pct":5,"w":350000000},"6":{"name":"Warp","pct":55,"w":3.5e9}},
 "generators":{"Warp_Core":{"kind":"main","setting_pct":100,"output_w":5.4e9,"max_w":5.4e9,"status":"running"}}}
```
`generators` comes from `eng gen stat` (Warp Core 100% 5.4 GW of 5.4 GW running; Impulse Engine 100% 1 GW of 1 GW running; Battery 100% standing by) and is optional.

### `Space.Power.Group` (live-verified)
```
 PGID: Arrays(1)   5% (350MW)
   Long_Range_Sensor: PowerGroup Share 30%  Matrix Priority Normal  PG Consumption 13%  Requested Power 45000.0  Component Powered 100%  Unit Power 45000.0
```
```json
{"groups":{"1":{"name":"Arrays","pct":5,"w":350000000,"components":{"Long_Range_Sensor":
  {"share_pct":30,"consumption_pct":13,"powered_pct":100,"priority":"Normal","requested_w":45000.0,"unit_w":45000.0}}}}}
```
Subscribe `args {"groups":[1]}` limits the groups sent. The game prints requested/unit power without a unit; they are treated as watts (open question Q2).

### `Space.Ops.Stat` (live-verified)
```
 Transponder Status: On   Transponder Code:FCGR7043     Vessel Name: SS Booty King   Vessel Class: Marauder
 Vessel Mass: 0.02gt      Vessel Visibility: 6404071.41  Hatch Status: Open   CanLand:Yes  CanLaunch: Yes   Docking Doors: Not Present
```
```json
{"transponder":{"on":true,"code":"FCGR7043"},"vessel":{"name":"SS Booty King","class":"Marauder","mass":{"value":0.02,"unit":"gt"},"visibility_m":6404092.62},
 "hatch":"closed","can_land":true,"can_launch":true,"docking_doors":"not_present"}
```
`docking_doors`: `not_present`, `open` or `closed`.

### `Space.Tractor` (live-verified)
```
Power: [====================]  Integrity: [====================]  Destination: No destination set.  Lock: No lock.
```
```json
{"power_pct":100,"integrity_pct":100,"destination":null,"lock":null,"engaged":false}
```
When set: `destination {"room":"#123","name":"Cargo Bay"}`, `lock {"cid":17,"name":"UFP40EA1"}`.

### `Space.Contacts` (live-verified, from `srs`)
```
 | CID | Contact Name       Speed      Bearing    Rel    Distance Facing
 |  3  | Vulcan                        333+22   271-27   394044km  lP:la
 | 11  | AST5716                       258-89     0+60    797.8m   AF:AS
```
```json
{"contacts":{"3":{"cid":3,"name":"Vulcan","bearing":{"az":333,"mark":22},"rel":{"az":271,"mark":-27},"distance_m":394044000.0,"distance_text":"394044km","facing":"lP:la"}}}
```
The document may also carry `mode: "srs"` and `range_m` (the sensor range of the scan that produced it: the `scan.srs` `result_doc`, 4.3.1). `bearing` is the absolute bearing, `rel` the bearing relative to the ship's heading. `facing` is the raw string the game prints (`lP:la`); its meaning (shield/aspect flags) is not documented (Q3), so clients show it verbatim. Optional: `speed_mps`, `type`, `class`, `iff` (`friend|hostile|neutral|unknown`, set by `contact.tag`, 18), `heading {az,mark,roll}` and `size_m` (for the viewscreen's view selection, 7.7). To delete a contact send `{"contacts":{"15":null}}`.

### `Space.Longrange` (designed; the `lrs` result, 4.3.1)
```json
{"mode":"lrs","range_m":2.0e9,"taken_at":1763158203000,"contacts":{"2":{"lrid":2,"bearing":{"az":204.5,"mark":-8.0},"distance_m":9.4e8,"distance_text":"940 Mm","signature":"starbase","type":"station","iff":"friend"}}}
```
A keyed map of what a long-range scan can tell (`lrid`, `bearing`, `distance_m`, optional `distance_text`, `name`, `signature`, `type`, `iff`, `empire`), replaced as a whole by every `lrs` (a `full` snapshot; no deltas are needed). It is a separate package from `Space.Contacts` because long-range returns are not the live contacts (no cid, no tracking): a client never mixes them into the radar. Console access: operations, science, command.

### `Space.Ship.Status` (live-verified fields, composed)
`name`, `class`, `alert` (`green|yellow|red`, from the room's "Alert Status: Green Alert"), `hull {cur,max}`, optional `shields_pct`, `core_pct`, `power_pct`, `lock`.

### `Space.Nav` (partly live-verified)
`speed_mps`, `bearing {az,mark}` (printed as "Bearing: 258.52 mark -30.00"), `heading {az,mark,roll}` ("Heading: 0.0/0.0 roll orientation of 1.7"), `warp {factor,max}` (component settings `Warp Factor`, `Maximum Warp`), `position {quadrant, sector[3], system[3]}` ("Quadrant: Beta+  Sector: 1300:0:2  System: 1187:482:1500").

### `Space.Weapons` (designed, 18)
Mounts keyed by component name (`type`, `state: ready|charging|firing|offline|cooldown`, `charge_pct`, `arc`, `range_m`, `target_cid`), torpedo `tubes` keyed by number (`state: empty|loading|loaded|firing|offline`, `loaded`), `stock` (torpedo type → count), `target {cid}|null`. Source: engine settings `Charge`, `Max Charge`, `Range`, `Firing Arc`, commands `Fire`, `Aim`, `Target`, `Load`, `Launch`, `Tubes`, `Torpedoes`.

### `Space.Shields` (designed, 18)
`up`, `facings` keyed by facing name with `pct` and optional `strength` (0..1), `frequency`. The standard names are `fore`, `aft`, `port`, `starboard`, `dorsal`, `ventral`, but **the server lists the facings the ship has** (a 2-D simulation may have four); a client draws what is present and MUST NOT assume six.

### `Space.Fuel`, `Space.Comms` (designed, 18)
`tanks` keyed by fuel type with `cur`, `max`, `unit`; `channels` keyed by number with `name`, `freq`, `active`, plus `transmitting`.

### `Space.Scan.Report` (event; report format observed live)
(A passive scan report in exactly this layout appeared in the live session; the command that produced it was not recorded, and the typed form `passive <contact>` is confirmed by the game's own Operations help, which also lists `internal` and `dockscan`.) `ship`, `epoch`, `cid`, `kind` (`passive|internal|dock|land|life|tactical|transporter`), `transponder_id`, `position`, `fields` (object of the report's labelled values: heading, speed, angular size/velocity, visibility, power output, radius, type, class, other), and `text` (the report's lines as printed). The structured `fields` are optional; `text` lets any client show the report. **Client-side document.** Being an event package it has no state of its own, so a client keeps the **latest report per `(kind, cid)`** and exposes it to bindings as the document `{<kind>: {<cid>: report}}` (`@Space.Scan.Report:passive` is the map of passive reports by cid; `get(@Space.Scan.Report:passive, $ui.cid)` the selected contact's). It is the `result_doc` of the passive, internal, dock and transporter scans (4.3.1).

`Space.Ship.Status` (and every `Space.*`, `Ship.*`, `Crew.*` document) exists **only while the player is aboard a ship**: on the no-ship sentinel (3.1.1) the client drops them all, and it never uses a retained one to decide whether the player is aboard.

### Control packages the client sends

Besides the data packages above, the client sends these control packages (schemas in `schemas/index.json`, direction `c2s`): `Cobra.Hello`, `Cobra.Cmd` (4), `Cobra.Subscribe`/`Cobra.Unsubscribe`/`Cobra.Resync` (3.2), `Cobra.Pack.Get/Cancel` (8) and **`Cobra.Context.Close {id, key, ctx, kind?, reason}`** (3.3.4: the player closed the screen they are on; the game decides, a console is unmanned).

## 5.5 Console to screen mapping

| Console (game) | Screens | Reference screen |
|---|---|---|
| Operations Console | operations, power/engineering, damage control | `std.operations`, `std.power`, `std.damage` |
| Science Console | sensors | `std.sensors` |
| Tactical Console | tactical | `std.tactical` |
| Navigation Console | helm | `std.helm` |

The dev game also has a Comm Panel, Main Viewscreen and Bridge Router; they are not consoles a player mans and have no CMCP screen in v1.

### The crew-game packages (designed, chapter 18)

`Space.Map` (the sector's `size_m` is whatever the server says; do not assume 2×10⁹ m), `Space.Analysis`, `Space.Transporter`, `Mission.Offers`, `Ship.Orders`, `Ship.Target`, `Ship.Viewscreen`, `Ship.Log`, `Ship.Cargo`, `Crew.Roster`, `Crew.Medical`, `Crew.Security`, `Crew.Away`, `Comms.Hails`, `Comms.Treaties`, `Mission.Objectives`: documents in `schemas/states.json`, one example each in `examples/messages/`, meaning in 18.4 to 18.8. They follow every rule of this chapter (units, keyed maps, ids).
