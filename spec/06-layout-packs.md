# 6. Layout packs

Schemas: `layout-pack.json` (format 1), `widgets.catalogue.json` (the widget vocabulary, machine readable), `sprite.json` (chapter 7).
Reference pack: `examples/packs/fspace-std/pack.json` (six screens, one sprite). Vectors: `conformance/expr.json`.

A layout pack is **data**: JSON, no code. It describes screens as trees of widgets, binds widget properties to data by name, and maps clicks to commands. The client supplies the widget implementations and the look.

## 6.1 Pack file

```json
{"format":1,"id":"fspace-std","version":"1.0.0","title":"...",
 "needs":{"proto":1,"widgets":{"textport":1,"bar":1,"team-assigner":1,"schematic":1}},
 "tokens":{"color.accent":"#ff9900","color.alert":"#ff3030"},
 "screens":{"operations":{...},"power":{...},"damage":{...}},
 "sprites":{"marauder":{...}},
 "sound_pack":{"id":"fspace-sounds","version":"1.0.0"}}
```

| Field | Meaning |
|---|---|
| `format` | always `1` in this edition. A client MUST refuse a pack with a higher `format`. |
| `id`, `version` | identity; `version` is semver. A pack file is addressed by the SHA-256 of its exact bytes (chapter 8). |
| `needs` | `proto` (CMCP version) and optionally `widgets` (**optional** widget name → minimum version; core widgets are always present, 2.3.1). A client that lacks a needed optional widget MAY still use the pack: each node can name a `fallback` chain (6.5). |
| `tokens` | default design tokens (6.7); client themes override them. |
| `screens` | map screen id → screen (6.2). |
| `sprites` | inline sprites (chapter 7). |
| `scenes` | viewscreen scene definitions (7.8): backdrop, contact art, view blending, effects |
| `sound_pack` | which sound pack this ship/empire uses; also see 9.4 for an inline `sounds` map. |

## 6.2 Screens

```json
{"title":"Operations","console":"operations","suggest_theme":"ops","root": <node>}
```
`console` says which console the screen is for (so a client can pick the right screen when the server names only a console); `suggest_theme` is a hint (6.6). `root` is a node tree. **Every screen MUST contain exactly one `textport` node** (the validator enforces it): the player's real text pane is a widget the client places and never covers.

## 6.3 Nodes

```json
{"id":"picker","widget":"contact-picker","props":{...},"bind":{"contacts":"@Space.Contacts:contacts"},
 "on":{"select":{"set":"ui.cid","to":"=$value"}},"layout":{"weight":1},"fallback":["table"],"show_if":"has(@Space.Tractor:lock)","children":[...]}
```

| Key | Meaning |
|---|---|
| `widget` | a name from the vocabulary (6.4). Layout-only containers use `label` with children and an empty text. |
| `props` | literal property values. |
| `bind` | map property → **expression** (6.8), re-evaluated when any data it reads changes. A bound property overrides a literal of the same name. |
| `on` | map event → action or list of up to 4 actions (6.9). Only events the widget declares are allowed. |
| `layout` | `dir` (`row`, `col`, `grid`, `stack`), `gap`, `pad`, `weight` (flex share), `size` (fixed extent along the parent's direction), `cols`, `rows`, `col`, `row`, `colspan`, `rowspan`, `align`. |
| `children` | child nodes laid out by `layout.dir`. |
| `fallback` | ordered widget names to try when the client lacks `widget` (6.5). |
| `show_if` | expression; the node is shown only while it evaluates to `true`. |
| `label` | accessibility name. |

**Layout units.** `size`, `gap`, `pad` are in abstract units: for graphical clients 1 unit = 1 CSS pixel at a 1200-unit-wide base layout scaled to the window; for cell clients 1 unit = one eighth of a cell width horizontally and one sixteenth of a cell height vertically (so a cell is 8×16 units). `weight` distributes the space left after fixed `size`s, proportional to weight (default 0 = fit content). A client MAY reflow (stack rows into columns) when the area is smaller than the pack's intended minimum; it MUST keep the text pane usable.

## 6.4 The widget vocabulary (version 1)

(`schemas/widgets.catalogue.json` is normative for names, props, events and the `core` flag; this table explains them. **Core** widgets are required of every client with a renderer (2.3.1, 7.11); only `joystick`, `scope` and `lights` are optional.)

| Widget | Shows | Key props | Events (`on`) | Fallback |
|---|---|---|---|---|
| `textport` | the player's real text pane | – | – | – (always drawn) |
| `label` | text | `text`, `style` | – | – |
| `bar` | one value against a maximum | `value`*, `max`, `label`, `text`, `tone` | – | `label` |
| `bar-list` | one bar per row of a map (`{cur,max}` or `{pct}`) | `rows`*, `label`, `selectable` | `click`, `select` | `list` |
| `list` | rows of a map | `rows`*, `columns`, `selectable` | `click`, `select` | – |
| `table` | columns × rows | `rows`*, `columns`*, `selectable`, `sort` | `click`, `select` | `list` |
| `gauge` | round or arc gauge | `value`*, `max`, `label` | – | `bar` |
| `graph` | rolling history of a value | `value`*, `min`, `max`, `samples`, `label` | – | `bar` |
| `lights` *(optional)* | decorative status lights | `count`, `tone`, `pattern` | – | nothing drawn |
| `button` | a button | `text`*, `tone`, `enabled`, `hold_ms` (press and hold this long before `click` fires: the transporter's energize) | `click` | – |
| `toggle` | on/off | `text`*, `value`* | `change` | `button` |
| `slider` | a number in a range | `value`*, `min`, `max`, `step`, `label` | `change` (`$value` = number) | `button` |
| `joystick` *(optional)* | 2-axis stick plus throttle, for pointer and touch clients | `label` | `change`, `release` (`$value` = `{yaw,pitch,throttle}`) | `helm-controls` |
| `helm-controls` | the complete helm made of ordinary inputs: a heading field with +/- step buttons (type a bearing, or step it by N degrees), speed and warp entry, STOP, COURSE TO CONTACT, ENGAGE (impulse/warp), DOCK, UNDOCK | `bearing`, `warp`, `speed_mps`, `contacts`, `selected`, `step_deg` | `heading` (`$value` = `{az,mark}`, absolute), `speed` (0..100), `warp` (factor), `stop`, `engage` (`impulse`/`warp`), `course` (cid), `dock` (cid), `undock` | – (core) |
| `radar` | plot of contacts around the ship | `contacts`*, `range_m`, `selected` | `select` (`$value` = cid) | `contact-picker`, `table` |
| `scope` *(optional)* | 3-D-ish sensor scope | `contacts`*, `selected` | `select` | `radar`, `contact-picker` |
| `schematic` | a sprite with damage/power zones | `sprite`*, `overlay` | `click` (`$value` = zone name) | `bar-list` |
| `viewscreen` | forward view: backdrop, planets, ships with turning views, effects (7.8) | `scene`*, `contacts`, `heading` | – | – (core) |
| `contact-picker` | pick a contact | `contacts`*, `selected` | `select` | `table` |
| `team-assigner` | pick a team, then a target system | `teams`*, `systems` | `assign` (`$value` = `{team, system}`) | `table` |
| `group-picker` | pick a power group | `groups`*, `selected` | `select` (`$value` = group id) | `list` |
| `sector-map` | the sector: bodies, waypoints, the plotted course, contacts | `map`*, `contacts`, `course`, `selected` | `select` (`$value` = body/waypoint id), `plot` (`$value` = `[x,y,z]` metres, a click on empty space) | – (core) |
| `portrait` | a face for a hail (a sprite or a parametric `face` model with a mood) | `name`, `sprite`, `model`, `params`, `mood` | – | – (core) |
| `log` | a scrolling log (`Ship.Log` entries, hail dialogue lines) | `rows`*, `kinds`, `max` | `select` | `list` |
| `pad-diagram` | the transporter pads with occupants and the energizing progress | `pads`*, `selected`, `progress` | `select` (`$value` = pad number) | `table` |

`*` required (as a literal prop or a bound one). A client advertises the optional widgets it implements in `Hello.widgets` (and **only** those: core widgets are never listed); a missing optional widget never fails a screen (`lights` is simply omitted, `scope` falls back to `radar`, `joystick` to `helm-controls`). A pack that uses an optional widget MUST declare a fallback chain that reaches a core widget (except decorative `lights`).

**Interaction contracts.** A widget that selects something does not send a command by itself. It emits an event; the node's `on` decides what happens (`set` UI state, `cmd`, `sound`). This keeps the vocabulary small and the pack in control of the verbs. A client MUST implement keyboard operation of every interactive widget (tab order, Enter/Space), and screen-reader names from `label`/`text`.

## 6.5 Fallback chains and missing widgets

Fallbacks apply only to **optional** widgets (`joystick`, `scope`, `lights`) and to widgets added by a later edition of CMCP (11.1): for a node whose `widget` the client does not implement, try each name in `fallback` in order, using the same `props` and `bind` (`contacts`, `rows`, `value`, `text` carry over); if none is available, omit the node (its children are still laid out if it is a container). Core widgets have no fallback because every client has them.

## 6.6 Screens versus themes

- The server names the **screen**: `Cobra.Console.screen` is `std.operations` or `<pack id>/<screen id>`.
- The **look** is the client's **theme** (`tng`, `soft`, `ops`, `romulan`, `klingon`, `tos`, `ferengi` in SquatClient; `plain` in gtf). The theme maps widgets to drawing code and defines token values.
- The server MAY suggest a theme: `Console.ship.theme` (the ship's) and `Console.theme` / the screen's `suggest_theme` (this console's). The precedence for the theme a client uses:
  1. the player's explicit theme choice for this game or globally;
  2. if the player's setting **"use the ship's theme"** is on: `Console.theme`, then `Console.ship.theme`, then the screen's `suggest_theme`;
  3. the client's default theme.
  The setting defaults to **off** (the player's own choice wins); a client MUST NOT change the theme because of a suggestion unless the setting is on.
- Sounds follow the same rule for the **era** (9.8): the era is chosen like the theme.

## 6.7 Tokens

Design tokens are named values the theme resolves: `color.bg`, `color.panel`, `color.text`, `color.dim`, `color.accent`, `color.accent2`, `color.ok`, `color.warn`, `color.alert`, plus `font.body`, `font.title`, `radius`, `stroke`. Anywhere a colour is expected a pack may write `#rrggbb[aa]` or `@token` (a reference). Resolution: theme value, else the pack's `tokens`, else the client default. A theme MAY ignore tokens it cannot honour; packs MUST NOT rely on exact colours.

## 6.8 The expression language

Bindings (`bind` values, `show_if`, sprite `integrity` and `glow`) and action arguments written as `"=..."` are expressions in a tiny, **total** language: no loops, no assignment, no user functions, no I/O, always terminates.

```
expr     = ternary
ternary  = or [ "?" expr ":" expr ]
or       = and { "||" and }
and      = eq  { "&&" eq }
eq       = rel { ("==" | "!=") rel }
rel      = add { ("<" | "<=" | ">" | ">=") add }
add      = mul { ("+" | "-") mul }
mul      = unary { ("*" | "/" | "%") unary }
unary    = ("!" | "-") unary | primary
primary  = number | string | "true" | "false" | "null" | ref | local | call | "(" expr ")"
ref      = "@" Package ":" path          e.g. @Space.Damage.Stat:systems.Port_Nacelle.cur
local    = "$" name { path-step }         e.g. $ui.team, $row.cur, $value.system
path     = ident { "." (ident | digits) | "[" (number | string) "]" }
call     = fname "(" [ expr { "," expr } ] ")"
```

- **Data refs** `@Package.Name:path` read the current state document of the package (the merged document, chapter 3). A missing package, key or index yields `null`. A numeric path segment (`groups.6`) is a map key `"6"` (or a list index for a list).
- **Locals**: `$ui` (the screen's UI state, written by `set` actions; initially empty), `$row` (the row of a list-like widget in its event), `$value` (the widget's output), `$index`, and `$contact` (**only** in a sprite's `contact_tint` / `contact_bind`, 7.2.3: the document of the contact being drawn; `@` references are `null` there).
- **Types**: number (IEEE double; integer literals stay integers), string, boolean, null, object/array (only as results of refs; they can be passed to `get`, `len`, `has`, `coalesce` and bound to props).
- **Null propagation**: arithmetic with a `null` operand yields `null`; division by zero yields `null`; `<`, `<=`, `>`, `>=` with a non-comparable pair yield `false`; `==`/`!=` compare type and value (`1 == 1.0` is `true`, `null == null` is `true`).
- **Booleans**: `!x` is `null` unless `x` is boolean; `&&` and `||` treat any value other than `true` as false and short-circuit (`true || 1/0` is `true`).
- `+` concatenates when either operand is a string (numbers print without a trailing `.0` when integral).
- **Functions**: `min`, `max`, `clamp(x,lo,hi)`, `round(x[,d])` (half away from zero), `floor`, `ceil`, `abs`, `pct(a,b)` (= 100·a/b, `null` if b is 0), `fmt(x,d)` (fixed `d` decimals, half-up), `si(x,"W")` (3 significant digits with the SI prefix k M G T P: `5.4 GW`, `350 MW`, `0 W`), `upper`, `lower`, `len`, `has(x)` (not null), `coalesce(a,b,…)` (first non-null), `get(obj,key)`.
- **Limits**: at most 512 characters, nesting depth 16; an expression that fails to parse makes the **whole pack** invalid at load time (rejected with the error logged), never at run time. Evaluation has no side effects and a client MAY cache results per data version.

`conformance/expr.json` (≈50 vectors, including the error cases) is the reference for parity between SquatClient and gtf.

## 6.9 Actions

An action is one of four forms (`on` events and `bind` never mix with code):

| Form | Effect |
|---|---|
| `{"cmd":"dmg.assign","args":{"team":"=$value.team","system":"=$value.system"}}` | send `Cobra.Cmd` (4.1); `args` strings that start with `=` are expressions, other values are literals |
| `{"set":"ui.cid","to":"=$value"}` | write the screen's UI state (key must start `ui.`); `to` is a literal or `=expr` |
| `{"sound":"comm_beep","params":{}}` | play a UI sound event locally (never sent to the server) |
| `{"show":"fspace-std/damage"}` | switch to another screen of the same console (client-local; the server is not told) |

An argument value may be a literal, a string starting with `=` (an expression), or an **array** whose elements are literals or `=` strings (`"legs": ["=$ui.wp"]`).

A `cmd` action whose verb is not in the active context's `commands`, or whose arguments do not satisfy the verb spec, is **not sent**: the widget is shown disabled. `mutating` verbs are echoed (4.5).

## 6.10 How each renderer class interprets a pack

There are exactly two renderer classes (7.1). Both implement the whole core widget set; the table says how.

| Aspect | `gpu` (SquatClient, WebGL) | `cell` (gtf, 24-bit UTF-8 cells) |
|---|---|---|
| Surface | a WebGL scene (theme renderers; the Lua themes stay trusted local code selected by `theme`) | a character grid with 24-bit colours; panels from the layout engine (`/layout`, `/panel`) |
| Widgets | all core widgets and the optional `joystick`, `scope`, `lights` | all core widgets (the helm is `helm-controls`: **gtf has no joystick**); `viewscreen` and `schematic` drawn by the rasteriser into cells (7.3); `scope` falls back to `radar`, `lights` omitted |
| Pictures | Canvas2D → offscreen canvas → texture (7.4) | `internal/raster` → half-blocks (7.3) |
| Interaction | mouse, touch, keyboard | keyboard first, mouse where the terminal reports it |
| Shaders, bloom, 60 fps motion, fonts | yes, theme-dependent | not applicable; packs never require them |
| Text pane | the real DOM text pane, always visible | the real scrollback region, always visible |

**Non-portable by design:** shaders, bloom, motion, font choice, exact colours. They live in themes, never in packs. A pack describes structure and data; "looks identical" is not a goal, "same console, same data, same commands" is. (Terminals that cannot do truecolor should degrade gracefully, 7.1; that is outside CMCP.)

## 6.11 The reference screens

The five consoles built in SquatClient's LCARS work (and the helm) are specified as pack screens in `examples/packs/fspace-std/pack.json`; the built-in `std.*` screens of a client MUST behave the same.

| Screen | Console | Content | Commands |
|---|---|---|---|
| `operations` | operations | vessel/transponder/hatch/doors (`Space.Ops.Stat`), tractor panel (`Space.Tractor`), contact picker (`Space.Contacts`), textport | `hatch.toggle`, `dock.doors`, `tractor.lock/engage/reset`, `scan.srs/lrs/passive` |
| `power` | operations | group picker and pools (`Space.Power`), selected group's components (`Space.Power.Group`), preset buttons and slider, `eng.main/aux` | `power.set`, `eng.main`, `eng.aux` |
| `damage` | operations | **team-assigner** (`Space.Damage.Teams`), clickable damage **schematic** (sprite zones bound to `Space.Damage.Stat`), damage statistics bars, hull graph. No joystick | `dmg.assign` |
| `sensors` | science | viewscreen, radar, contact table, scan buttons | `scan.*` |
| `tactical` | tactical | scope, weapon mounts, shield facings, lock/fire/torpedo | `target.lock`, `weapon.fire`, `weapon.torpedo` |
| `helm` | navigation | viewscreen, `joystick` with fallback `helm-controls` (fully operable with `helm-controls` alone), speed/bearing readout | `helm.stick`, `helm.heading`, `helm.speed`, `helm.warp`, `helm.stop`, `nav.plot_to`, `nav.engage`, `helm.dock`, `helm.undock` |

The joystick is **optional** and belongs only to consoles that fly or aim the ship (helm; optionally tactical aiming). A pack's helm screen declares the chain `joystick → helm-controls`, maps **every** `helm-controls` event as well as the joystick's (the validator enforces this), and is therefore fully operable with `helm-controls` alone, which is what gtf uses.

*Terminal convenience (outside the protocol).* A terminal client such as gtf MAY bind keys of its own (arrow keys nudging the heading, `+`/`-` changing speed) as a convenience; they just send the ordinary commands (`helm.heading`, `helm.speed`) and are not a widget requirement, not tested, and not part of any pack. A damage-control screen is about assigning teams and has none.
