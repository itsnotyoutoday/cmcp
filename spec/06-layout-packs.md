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
| `theme` | `{id, version?}`: the theme pack this layout pack was designed for; a hint with the standing of `suggest_theme` (19.9). |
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
| `layout` | `dir` (`row`, `col`, `grid`, `stack`), `gap`, `pad`, `weight` (flex share), `size` (fixed extent along the parent's direction), `cols`, `rows`, `col`, `row`, `colspan`, `rowspan`, `align`; and the optional **per-class hints** `cell` and `gpu`, objects with the same keys plus `hidden` and `order`, used instead of the base values by that renderer class (6.13). |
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
| `button` | a button | `text`*, `tone`, `enabled`, `hold_ms` (press and hold this long before `click` fires: the transporter's energize), `key` (a mnemonic letter for keyboard use, 6.12) | `click` | – |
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
- The server MAY suggest a theme: `Console.theme` / the screen's `suggest_theme` (this console's), `Console.ship.theme` (the ship's), and a layout pack's `theme` hint (19.9). Each empire's ship is meant to **look and feel different by default**, so a client follows these suggestions unless the player opts out. The player setting **`theme_mode`** is **`ship`** (the **default**) or **`fixed`**, and the player's own theme is the **`theme`** setting (the console theme; default `tng`, `plain` in gtf). The theme a client uses:
  1. **`ship` mode** (default): the first suggestion the client can use, in the order `Console.theme`, `Console.ship.theme`, the screen's `suggest_theme`, the layout pack's `theme` hint, where "can use" means the client **has the theme built in or can fetch it** as an announced theme pack (19.1); a suggestion it cannot use is skipped. If none is usable: the player's own `theme`; else `tng`; else `plain`.
  2. **`fixed` mode**: the player's own `theme`; if that is not available, `tng`, else `plain`. Suggestions are ignored.
  A player who prefers one look everywhere sets `fixed`. Vectors `themes.json: selection`.
- A theme may also be **deployed over the protocol** as a theme pack (`kind: "theme"`, chapter 19): data only, hashed, cached and consented like any pack, with the fallback chain pack → built-in of the same id → `plain`.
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
- **Locals**: `$ctx` (the **active context** as a read-only document `{key, kind, id, name, title}`: the ship room's `name` is the room's name, 3.3.3), `$ui` (the screen's UI state, written by `set` actions; initially empty), `$row` (the row of a list-like widget in its event), `$value` (the widget's output), `$index`, and `$contact` (**only** in a sprite's `contact_tint` / `contact_bind`, 7.2.3: the document of the contact being drawn; `@` references are `null` there).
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
| `{"cmd":"dmg.assign","args":{"team":"=$value.team","system":"=$value.system"}}` | send `Cobra.Cmd` (4.1); `args` strings that start with `=` are expressions, other values are literals; an optional `"text":"none"` is sent as `Cobra.Cmd.text` (4.3.1) |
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
| Interaction | mouse, touch, keyboard | **keyboard first** (a focus mode, 6.12); mouse an optional enhancement where the terminal reports it |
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
| `sensors` | science | viewscreen, radar and the **scan panel**: the five scan buttons are **mode tabs** (below) and the panel shows the document of the selected mode | `scan.*` (with `text: none`) |
| `tactical` | tactical | scope, weapon mounts, shield facings, lock/fire/torpedo | `target.lock`, `weapon.fire`, `weapon.torpedo` |
| `helm` | navigation | viewscreen, `joystick` with fallback `helm-controls` (fully operable with `helm-controls` alone), speed/bearing readout | `helm.stick`, `helm.heading`, `helm.speed`, `helm.warp`, `helm.stop`, `nav.plot_to`, `nav.engage`, `helm.dock`, `helm.undock` |

**The sensors screen's scan view.** The buttons **SRS, LRS, PASSIVE, INTERNAL, DOCKSCAN** are **mode tabs**, not text commands: each one writes `$ui.scan_mode` (`srs|lrs|passive|internal|dock`; unset means `srs`) **and** sends its scan command with `text: none` (4.3.1), so the answer arrives as a data document and **nothing is printed into the game output**. The panel beside the viewscreen shows the document of the selected mode: a contact table for `srs` (`@Space.Contacts:contacts`), a long-range table for `lrs` (`@Space.Longrange:contacts`), and for `passive`, `internal` and `dock` the scan report fields of the selected contact (`get(@Space.Scan.Report:<kind>, $ui.cid)`). Selecting a row sets `$ui.cid`; the three contact scans are disabled until a contact is selected. The reference packs (`fspace-std/sensors`, `fspace-crew/science`) implement exactly this and `conformance/results.json: tabs` is replayed against them. A screen that needs `Space.Longrange` makes the client subscribe to it while the screen is shown (6.14).

**The ship room screen** (`shiproom`, 3.3.3): the generic screen of every ship room without a special screen: a status strip (ship, class, alert, hull, shields), the room name (`$ctx.name`) and the textport. It exists to carry the theme frame, the alert pill, hue and pulse (6.17.1), the hit shake (6.18) and the notice row (6.16) when the player is aboard but at no console and in no special room.

**The helm screen** shows, besides the viewscreen, sector map and helm controls, a **radar** and a **contact list** (what is out there). **The operations screen** includes a **compact power overview** beside the vessel, hatch, docking and tractor panels (operations is also an engineering console): the pools (main, aux, battery) with watts, the power groups as bars with watts, and where the power goes (components, repair, battery charge).

The joystick is **optional** and belongs only to consoles that fly or aim the ship (helm; optionally tactical aiming). A pack's helm screen declares the chain `joystick → helm-controls`, maps **every** `helm-controls` event as well as the joystick's (the validator enforces this), and is therefore fully operable with `helm-controls` alone, which is what gtf uses.

*Terminal convenience (outside the protocol).* A terminal client such as gtf MAY bind keys of its own (arrow keys nudging the heading, `+`/`-` changing speed) as a convenience; they just send the ordinary commands (`helm.heading`, `helm.speed`) and are not a widget requirement, not tested, and not part of any pack. A damage-control screen is about assigning teams and has none.

## 6.12 The cell renderer's interaction model (normative for `cell`)

1. **Keyboard first.** Every screen MUST be operable with the keyboard alone. The **input line always works and is never taken over**: typing, Enter, history and completion behave exactly as without CMCP.
2. **Focus mode: areas.** The client has a **focus mode** for the graphical areas, entered by a **rebindable key**: by default **Tab when the input line is empty** (with text in the line Tab keeps its completion meaning) or **F2** (always, whatever the line holds); **Shift+Tab on an empty line** enters on the last panel. Focus mode has **areas in this order: the SCREEN MENU first, then the screen's PANELS**; the **input line is outside** it and always works. Tab on an empty line lands on the **menu**. Keys (vectors `focus.json`):
   - **Tab / Shift+Tab** (and F2 as Tab) move between the areas and **wrap** (menu → panels → menu; Shift+Tab goes back); panels are in layout order unless `layout.cell.order` says otherwise.
   - **MENU area** (6.14): **Up/Down** move a **visible highlight** through the **listed** screens (only the screens available to the console are listed, 6.14), wrapping at the ends; **Home/End/PgUp/PgDn** jump; **Enter** opens the highlighted screen and **moves focus to that screen's first panel** (a screen with no panel keeps focus on the menu); Left/Right do nothing.
   - **PANEL area**: **Up/Down** move within lists, tables and tab rows and **stop at the ends** (the panel is never left by running off an end); **Left/Right** move between tabs or buttons or **adjust sliders** (`+`/`-` also adjust); **Home/End/PgUp/PgDn** jump in lists; **Enter** activates (the selected row's `select`, the current tab or button's `click`); a `hold_ms` button is activated by pressing **Enter three times within two seconds** (the terminal's equivalent of holding); every button and toggle has a **mnemonic letter** (shown in the label, for example `[A]CK`; the pack's `key` prop, else assigned automatically, 6.12.1) that presses it.
   - the **close key** (default **F6**, rebindable, also the client command `/cmcp close`) closes the screen the player is on (`Cobra.Context.Close`, 3.3.4); in `gpu` the window's X;
   - **Esc** steps out to the input line from any area, and so does any **unbound printable key**, which is then typed there (so typing is never blocked).
   - **Secondary aliases**, from anywhere in focus mode: **`[` / `]`** (rebindable) step to the previous/next screen **of the menu** (wrapping) and the digits **`1`-`9`** open the *n*-th listed screen (a digit past the end of the menu does nothing). They are conveniences for people who know them; they are **not** the documented way and the header never lists them. Outside focus mode they are ordinary typing.
   - The **header** always names the area and the keys valid there (6.12.2).
3. **No Shift+Arrow and no Alt+Arrow.** Terminals, tmux and macOS Terminal often swallow them; they are **never bound by default** and a pack must not rely on them.
4. **Every action equals a typeable command and echoes it.** Activating a control sends exactly the verb a pointer click would send and **echoes the typed form** to the output pane (4.5), so keyboard players learn the commands.
5. **Mouse is an optional enhancement.** Terminals report clicks through xterm SGR mouse reporting (mode 1006) and support varies (tmux, SSH, Terminal.app). The client advertises `Hello.input.mouse: true` **only** when it has enabled reporting **and verified that events arrive**; the MTTS mouse-tracking bit (16) is the telnet-level signal. The server never assumes a pointer; a screen is complete without one.
6. `Hello.input` (2.3) is for **presentation hints only**: whether to offer pointer-only widgets (a `sector-map` click to plot, a drag), whether a stick may stream at its full rate, whether to show touch-sized controls.
7. A terminal gtf MAY bind further keys of its own (arrows nudging the heading, `+`/`-` changing speed) as a convenience; they only send ordinary commands and are not part of any pack.

### 6.12.2 The focus header (exact templates)

The cell client shows a **header/status line** (in the frame's top margin or the screen's title row) that names the focused area and lists the keys valid in it. The templates are normative (`{label}` is the highlighted screen's menu label, `{title}` the panel's title):

| Area | Header |
|---|---|
| input line | `INPUT - Tab or F2: screen menu   Shift+Tab: last panel` |
| menu | `MENU {label} - Up/Down choose   Enter open   Home/End ends   Tab next area   Esc input line` |
| panel: list, table | `PANEL {title} - Up/Down row   Enter select   Tab next area   Shift+Tab back   Esc input line` |
| panel: tabs | `PANEL {title} - Left/Right tab   Enter open   Tab next area   Shift+Tab back   Esc input line` |
| panel: buttons | `PANEL {title} - Left/Right button   Enter press   letter presses   Tab next area   Esc input line` |
| panel: slider | `PANEL {title} - Left/Right adjust   Tab next area   Shift+Tab back   Esc input line` |

Three spaces separate key groups.

**The gpu class** has the equivalent: the screen menu is **click-** and **keyboard-focusable** (Up/Down move a visible highlight through all the screens, Enter opens the highlighted one, Esc returns to the page), in addition to **Alt+digit**, **Alt+`[`** and **Alt+`]`**; the menu is reached by Alt+M or by clicking it, and the same dimming and hint rules apply.

### 6.12.1 Automatic mnemonics

For the focusable controls of one screen, in focus order: controls with an explicit `key` get it first (a later duplicate loses); every other control takes the **first letter of its text (a-z, 0-9, case-insensitive) not yet used** on the screen and not reserved by the client; if its text has no free letter it takes the first free character of `a-z0-9`; if all are used it has none (reachable by Tab and Enter). Vectors: `conformance/mnemonics.json`; the focus model itself (Tab on an empty line, wrapping, Esc, unbound keys, rebinding, Shift/Alt arrows never bound): `conformance/focus.json`.

## 6.13 Per-class layout hints and reflow

*(The side layout with the text on the left and one widget column on the right is the default for wide windows; the stacked layout is the narrow fallback: 6.13.1.)*

The **same screen definition** serves both renderer classes; each class **reflows** it for its surface. Where the automatic arrangement is poor, a node's `layout` may carry optional hints for one class:

```json
"layout": {"dir": "row", "weight": 2, "cell": {"dir": "col", "order": 1}, "gpu": {"order": 0}}
```
`layout.cell` and `layout.gpu` use the keys of `layout` plus `hidden` (omit this node in that class: a decorative panel in an 80×24 terminal) and `order` (position among siblings in that class; the cell renderer's default focus order). A renderer applies, in order: (1) its class's hints, (2) the base `layout` values, (3) **automatic reflow**. Automatic reflow: a row whose children's minimum widths do not fit the container is stacked into a column; a panel that still does not fit is given a scrollable region; the **`textport` is never reflowed below its floors** (6.13.1) and the real input line is never covered. A hint for the other class, or an unknown key, is ignored. Minimum sizes are the client's business (a bar needs a few cells, a table its columns).

### 6.13.1 The text comes first: textport size, LOG toggle, screen-off (normative, all classes and themes)

CMCP games are **primarily text games**: the game output must never become unimportant. *Rationale (owner requirement): the graphics are an aid to the text, never a replacement for it; an earlier floor of 8 rows or a quarter of the height let a themed screen crowd the story out. Owner clarification: the old Lua themes' compact output (about 20% of the height) was acceptable only because their LOG button animated the output area between compact and expanded, so the animated, prominent toggle is part of the rule, and the player (not the theme) chooses how big the text rests.* A screen arranges its widgets **around** the textport, never the reverse. The area below is the space available to the client's content, **excluding the real input line**.

1. **Size and the player's `textport_default` setting.** A player setting **`textport_default`** = `compact` | `balanced` | `large` (default **`balanced`**) picks the textport's resting size, in every renderer class and theme (owner decision, after comparing the themes side by side). **`balanced`** (the default): about **35% of the available height in stacked layouts** (panels above or below the text) or **50% of the width in side layouts**, and in `cell` at least **8 rows**. **`large`**: about **50%** (stacked) or **65%** (side). **`compact`**: the theme's own small size (the old Lua themes' about **20%** of the height, `port.compact`; **40%** of the width in side layouts), in `cell` at least **6 rows**; it is meant for use **with the prominent, animated LOG toggle** below. **Expanded** (the LOG toggle) is about **80%**; **screen-off** gives everything. The figures are **minimums**: rounding is up to whole cells or pixels, and a client may use more, never less. The final rectangle of every state obeys them.
1a. **Layout: text on the left, widgets on the right (`textport_layout`).** The preferred layout is **the game text on the LEFT and ONE column of widgets on the RIGHT** (viewscreen on top, radar below it, sensor information under that; each empire differs in the column's **order and emphasis**, the frame and the radar style, never in where the text sits). A player setting **`textport_layout`** = `auto` | `left` | `right` | `stacked` (default **`auto`**) chooses it: `auto` is the side layout with the text on the **left** when the window is wide, and the **stacked** layout (panels above, text below) when it is narrow; the thresholds are **cell: at least 120 columns; gpu: at least 1100 px of window width**. `left` and `right` force the side layout (`right` mirrors it: widgets on the left, text on the right; a theme's own `port.side` only says which side its authored rectangles use and is never honoured by `auto`); `stacked` forces the stacked layout (`resolve_layout`, `conformance/textport.json: layouts`). Both layouts exist in every theme (19.7).
1b. **Width cap (`port.max_cols`).** Game output is formatted for about 78 columns, so in the **side** layout the compact/balanced/large textport is **at most `max_cols` columns wide** (default **80**, allowed **60-120**; a theme field, `port.max_cols`, and a layout-pack screen field, `max_cols`), and the remaining width goes to the widget column. The width is then `min(preset fraction × width, cap)`. In `cell` the cap is `max_cols` cells; in `gpu` it is converted with the **monospace font metrics**: `max_cols × 0.6 × type.mono × scene scale` device pixels (`type.mono` default 16 scene px), rounded up. **Expanded is not capped** (it is the reading mode). The `textport_default` setting still controls the preset sizes (and the height in stacked layouts); the cap only bounds the side-layout width. Geometry vectors: gpu 1100×720, 1600×900, 1920×1080, 2560×1440 and cell 80×24, 120×40, 200×50, 227×62 (`textport.json`: `cap`, `scale`).
2. **LOG toggle** (the original `/lcars` LOG button), in every client and theme: **resting size ⇄ expanded**. Expanded gives the textport at least **80%** of the height (stacked) or width (side); the other panels shrink to a **one-line summary strip** and fade out, and are restored when toggled back. Toggling returns to the player's resting size (`compact`, `balanced` or `large`).
   - **Prominent.** The toggle is a **visible control in the theme's frame** (the LOG pill/button of `/lcars`, labelled like `LOG - EXPAND` / `LOG - SHRINK`; every label contains `LOG`), at least 80 × 28 scene px (gpu), placed so that it is **never covered by the expanded textport**, and present in every theme (the `log` field is required in a theme pack).
   - **Keyboard-reachable.** A key (default **F3**, rebindable) in both classes; in `cell` also the focus-mode shortcut (the mnemonic of the LOG control). The state is **remembered per session and across consoles, context pushes and theme changes**.
   - **Animated (normative).** The textport rectangle **tweens** between states, it does not jump. **gpu**: continuous, eased (`inOutCubic`), **250–400 ms** (reference 320 ms). **cell**: stepwise, **4 whole-cell frames over 150–250 ms** (reference 200 ms, linear), or **instant when the terminal is slow**. While it runs, the other panels **fade and shrink to the summary strip** and restore on the way back (`panels_opacity`). **Reduced motion** makes it instant; **calm mode** may slow it (reference ×1.5, never above ×2). **Input and scrolling keep working during the tween**: the input line is never moved or covered and the textport accepts output throughout. The **final rectangle equals the target state's rectangle exactly** and obeys the floors; every intermediate rectangle lies inside the area. (`conformance/textport.json: tween`.)
3. **Screen-off toggle.** One key or button hides the **whole CMCP screen** and returns the full available area to the text view (default key **F4**, rebindable; a small restore affordance stays in `gpu`). The data plane keeps streaming and applying while the screen is off; the same toggle brings the screen back in its previous state. LOG while the screen is off first brings the screen back. A per-player setting **`start collapsed`** makes sessions begin with the screen off.
4. **Never covered, never frozen.** The screen never covers, clips or scrolls away the textport or the input line, and the textport keeps accepting output and the input line keeps accepting typing during every animation, transition and theme change.
5. **Closing is not hiding.** Screen off (F4 / the button) hides the CMCP screen **locally** and sends nothing; **closing the screen the player is on** (the X, the close key, `/cmcp close`) sends **`Cobra.Context.Close`** (3.3.3) and the game decides (a console is unmanned). The two never mix: screen off keeps every context, close asks the game to end one.
5a. **Themes only decorate.** A theme pack declares its textport frame **only as decoration around the rectangle the renderer computes**: the frame is drawn outside that rectangle and can neither shrink it nor claim its area.
6. **Conformance.** `conformance/textport.json` gives the geometry at 80×24, 120×40 (cell; one row goes to the input line), 1100×720 and 1600×900 (gpu) for the **compact, balanced, large**, expanded and off states in both layouts, with rectangles that must be rejected, the tween (durations, easing, cell steps, panel fade) and the toggle state machine (LOG, `textport_default`, screen-off, `start collapsed`, persistence across console switches).

**Acceptance (E15).** The geometry test runs in both classes; in the `cell` class every screen is also run **keyboard-only** (focus mode reaches every control; every action echoes its typed form); `Hello.input.mouse` is true only when verified.

## 6.14 The screen menu: switching the displayed screen (normative, both classes)

The console-switch / nav column of every theme is an **interactive screen menu**. It changes **which screen is displayed**, never **which console is manned**.

**(a) The menu lists ONLY the available screens.** The menu for the manned console lists, in this order: its **own screen** (`own`), the **alternates** of the 18.2.1 mapping (`alternate`), then every other built-in screen the console **may subscribe to** (`viewable`), then, while their context is active, the context-only screens (`std.transporter`, `std.cargo`, `std.away`: `context`). A screen is **available** when every package it reads is in the set the console may subscribe to (the screen's needs are the `@Package:` references of its pack screen, `screen_needs`); the console's own screen is always available. **A screen the console cannot use is not shown at all**: there are no dimmed entries and no hint path in the menu. `command` may therefore view nearly everything; `operations` and `engineering` can read power, damage and shields; `navigation` sees little more than the helm. **The menu never lists a pack id or any non-screen entry**: its entries are screen ids (`std.*`, or a pack screen that is one of the console's screens) with their short labels, nothing else (an observed bug listed a pack's id, `FSPACE-ROMUL`, as an item). `conformance/screens.json: menus` gives the menus for all nine consoles (`available_screens`).

**(b) Selecting changes only the LOCAL view.** Selecting an item adds the **explicit subscriptions** the screen needs beyond what the console's own screen already receives (`Cobra.Subscribe`, reference counted: acquired first, then the previous screen's are released, so there is no gap in the data) and releases them when the player switches away. The server's data plane, the manned console and the context are unchanged, and **commands still follow the manned console's permissions**: a button on a viewed screen whose verb the manned console may not use is shown disabled with the usual hint (`not_available`, `man <console>`, `command_state`). A screen that is not in the menu cannot be selected (`denied:not_listed`).

**(c) Keyboard.** `cell`: the menu is the **first area of focus mode** (Tab on an empty line lands on it; Up/Down move a visible highlight through all the screens, Enter opens the highlighted screen and moves focus to its first panel; Home/End/PgUp/PgDn jump; Esc steps out): 6.12. `[` `]` and `1`-`9` are secondary aliases only. `gpu`: click, a keyboard-focusable menu (Up/Down/Enter), Alt+digit, Alt+`[`, Alt+`]`. A digit *n* picks the *n*-th **listed** entry; `[` and `]` step over the listed screens only. `menu_rows` (`screens.json`) gives the rows: **only the available screens**, with `current` and `highlight` marks.

**(d) Reset.** When the manned console or context changes (`man`, `unman`, board, a room), the local view **resets to the console's own screen** and releases its explicit subscriptions, **unless the player pinned the view** and it is still in the new console's menu, in which case it stays and acquires what it now needs. Vectors: `screens.json: switching`.

**(e) Discoverability: the directory.** Screens a console cannot use are **never in the menu**, but the player can ask for the whole list: the client command **`/cmcp screens`** and the server's `consoles` text command print the **directory** into the game output **on request**: one line per screen, `  LABEL     - available` or `  LABEL     - man <console> to use` (`screen_directory`, `directory_lines`; vectors `screens.json: directory`). The directory is text in the output, never a menu.

**(f) Theme nav items.** A theme pack's `nav.items` (gpu) and `cell.nav.items` list **styling per screen**: `{label, role, screen, console?}`. The client builds the visible list **from the available-screens set**, taking label and colour from the matching item (a default style for a screen the theme lists no item for); an item with `console` is shown only while that console is manned. Order is the menu's order, not the theme's.

## 6.15 The alert control (normative, every theme, both classes)

Every theme's frame has an **alert control**: an interactive pill showing the current alert (`Space.Ship.Status.alert`: green, yellow or red) in the **status strip** (`cell`: the status pill of kind `alert`; `gpu`: the theme's `alert_control` field with its place, at least 80 × 28 and clear of every textport rectangle). Activating it opens the chooser **GREEN / YELLOW / RED** (the current level marked) and picking one sends `alert.set {level}` and **echoes the typed form** `alert red` (4.5).

- **Availability.** It is enabled when the manned console is in the catalogue's `consoles` for `alert.set` (**command, tactical, navigation, operations** in the reference catalogue), the ship is **not on AI** and the view is not read-only; otherwise it is shown **dim** with the hint **`man tactical`** (the first console that may), or `ai off` on an AI ship (`alert_control`, `conformance/alert.json`). The state always shows the current alert, whoever may change it.
- **Keyboard.** `cell`: a rebindable key (default **F5**; also a focus-mode shortcut) opens the chooser **on the next level** (green → yellow → red → green); Enter confirms, Esc cancels; `gpu`: **Alt+A**. Nothing is sent until the player confirms.
- **Recolour.** The alert state recolours the frame (19.3: the `red` palette set, `alert_edge`).

## 6.16 The notice line (normative, every client and theme)

A **notice line** shows sticky, transient status messages at the **TOP of the CMCP screen**, independent of the theme. In `cell` it is the **top row** of the screen (one row above the theme's margin: the content area loses it, `cell_content_area`); in `gpu` it is a **toast bar over the top of the scene** (`[0, 0, scene width, 26]`, above the frame and below nothing that matters: it never covers the textport or the input line, whose rectangles start lower). It is shown for pack, theme and sound transfers and other events: *Downloading Romulan theme pack...* (with a percent, or a size when the total is unknown), then *Downloaded Romulan theme pack*, *Could not download X: hash mismatch, using built-in*, *Accepted interface pack X 1.0.0 from host* (8.8), *Using theme klingon 1.0.1 (downloaded)*, alert changes, command errors with their hints.

**Record.** `{id, kind: download|accepted|using|warning|error|info, text, state: active|done|failed, ttl_ms?, progress?: {pct | done[, total]}}`.

**Rules** (a pure state machine; `conformance/notices.json`, `NoticeLine`):
1. **One visible line.** A notice with an `id` already known is **replaced in place**: a *done* (or *failed*) notice replaces its own *downloading* notice, a progress update changes the visible text at once, and the linger restarts.
2. **Linger.** The linger starts when the notice becomes visible (or is updated while visible): **done 5500 ms**, **failed 8000 ms**, **info 4000 ms**, **error 8000 ms**; an explicit `ttl_ms` wins. A notice in state **`active` is sticky** (a transfer in progress never expires).
3. **Newest replaces the visible one immediately**, provided the visible notice has been up at least **1200 ms** and nothing is waiting; otherwise the new notice **queues** (FIFO, **at most 4**; when full the oldest waiting one is dropped) and **each notice is visible for at least about 1.2 s**. A sticky notice displaced by a newer one waits and **returns when no non-sticky notice is visible or waiting**.
4. **Motion.** The line fades in and out over **150 ms**; **reduced motion: no fade**.
5. **Log.** Notices are not written to the output log, **except errors and failures** (kind `error` or state `failed`), which are also logged there once.
6. **Text.** `Downloading X... 37%` when the total is known, `Downloading X... (12.0 KiB)` when only the size is.

## 6.17 The alert recolour (normative)

The theme field `alert_recolour` (`full` | `edge` | `off`) and the player setting `alert_recolour` (`theme` | `full` | `edge` | `off`, default `theme`) decide how much of the frame recolours on an alert: `edge` changes only the frame edge, the alert pill and the title accent; yellow alert is always edge-style (19.3, `conformance/recolour.json`). **Red alert pulses by default** in every theme and both classes (the pill, the edge and the roles `r`/`x`); the theme field `alert_pulse` tunes or disables it, the player setting `alert_pulse` (`theme` | `on` | `off`, default `theme`) overrides it, reduced motion is steady and calm mode is slower (19.3, `conformance/alert-pulse.json`).

### 6.17.1 Ship-wide alert ambience (normative)

The alert is shown **on any screen aboard**, not only on console screens (it applies to the generic ship room `std.shiproom` of 3.3.3, which exists to carry it): while the ship is in **yellow or red alert** (`Space.Ship.Status.alert`, already always on: **no new package**) the room, dock and away context screens and the textport frame show it too, consistently with `alert_recolour` and `alert_pulse`. Every context screen carries the theme's frame, so the **alert pill is visible on all of them** (read-only where the context's console may not set the alert, 6.15).
- **Look** (`ambient_look`, `conformance/alert-ambient.json`): the **frame edge** (the alert edge, the textport frame, the cell port border) in the alert colour and the roles **`r` and `x`** (the pill and the title accent) as in `edge` mode, **whatever `alert_recolour` is**; with scope `frame+hue` also a **tint of the frame background** (never the textport) toward the edge colour, `lerp(bg, colour, strength × level)`, yellow at half strength, `level` the `alert_pulse` level so the tint breathes with the pulse. Where `alert_recolour` is `full` the palette of a red alert is already recoloured, so no extra hue is added there.
- **Controls.** Theme field **`alert_ambient`** `{enabled (default true), strength (0.05-0.6, default 0.3), scope: frame | frame+hue | off (default frame)}`; player setting **`alert_ambient`** = `theme` (**default**) | `on` (force it, scope `frame` if the theme said off) | `off`.
- **Server hint.** None is needed. A `Cobra.Context` may carry **`ambient: false`** (default true) so that one context does not show the ambience (an away scene on a planet where the ship's alert is not relevant); the client then omits it on that context's screen only.
- **Sound.** The red-alert sound is ship-wide too: see 9.3.1.

## 6.18 The hit shake (normative)

On a `Cobra.Event` of type **`hit`** whose `data.cid` is `self` (the player's own ship), with `data {shield, facing, strength | damage}` (3.2), the **display shakes** (on every screen aboard, the generic ship room `std.shiproom` included): the **frame and the widgets** move, **never the textport or the input line** (they stay readable and uncovered). Hit strength is `data.strength` (0..1), else `damage` over 10 % of the hull maximum (1000 if unknown), else 0.5; a hit is a **shield** hit when `data.shield` is true, else a **hull** hit (`hit_strength`, `hit_layer`). **Minimum strength (floor).** Live shield hits often arrive with `strength` 0, which would make the amplitude 0 and shake nothing, so every hit on `self` shakes with **`strength_used = max(strength, 0.4)`** (`SHAKE_MIN_STRENGTH = 0.4`, `shake_strength`), for a shield hit with strength 0 or missing and for a hull hit alike; all formulas below take `strength_used`. At the floor: gpu amplitude 4.8 px (shield) or 8.64 px (hull) × theme scale, duration 262 ms (shield) or 290 ms (hull), cell 3 steps (4 for a hull hit), so a hit never gives fewer than 2 steps. A stronger hit is not lowered. **The server SHOULD send a meaningful `strength` for shield hits** (the fraction of the shield's capacity the hit removed, or the damage over the facing's maximum) so that big and small hits differ; the floor only guarantees a visible minimum. Theme field **`hit_shake`** `{enabled (default true), scale (0.25-2, default 1)}`; player setting **`hit_shake`** = `theme` (**default**) | `on` (shake even if the theme turned it off) | `off`. Vectors `conformance/hit-shake.json`.

- **gpu** (a decaying shake): `amp = 12 px × strength × (1.8 hull | 1 shield) × scale`, **×0.5 in calm mode**, capped at **36 px**; duration `T = 150 + 350 × strength × (1 hull | 0.8 shield)` ms, within **150..500 ms**; with `t` ms since the hit, `env = (1 − t/T)²` and `φ = 2π × 18 Hz × t`: **`offset = amp × env × (b·cos φ + 0.35·perp(b)·sin 1.7φ)`**, `perp(b) = (−b_y, b_x)`, rounded to 0.1 px (x right, y down, scene px). The **direction bias `b`** is the shove of the facing: port `(+1, 0)`, starboard `(−1, 0)`, fore and dorsal `(0, +1)`, aft and ventral `(0, −1)`. **Reduced motion: no shake** (offset 0).
- **cell**: the frame and widgets jitter by **one cell** along the hit's axis for `steps = 2 + round(2 × strength)` (+1 for a hull hit), kept within **2..4** (calm mode: 2), each step **100 ms**, alternating `+b, −b, +b, −b`, then rest (`cell_shake`); reduced motion: none.
- **Rate limit.** A new shake starts **at most every 300 ms**, unless the hit is **0.25 stronger** than the last started one (then after 100 ms), and **never more than 3 starts in any 1000 ms**: rapid-fire hits do not give a continuous shake (`shake_schedule`).
