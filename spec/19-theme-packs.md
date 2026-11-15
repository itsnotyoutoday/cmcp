# 19. Theme packs: a look, as data

A **theme pack** carries a complete look (colours, fonts, frame art, widget skins, arrangement of the built-in screens, motion, effects, and a character-cell rendition) as **plain JSON**, with **no code**. A server can therefore deploy a theme to any client over the protocol: the seven themes SquatClient ships (`tng`, `soft`, `ops`, `klingon`, `romulan`, `tos`, `ferengi`) exist as reference packs in `examples/themes/`, and gtf draws the same packs through their `cell` rendition.

Schema: `schemas/theme-pack.json`. Vectors: `conformance/themes.json` (and `textport.json`, 6.13.1). Generator for the reference packs: `tools/gen_themes.py`.

## 19.1 Packaging, delivery and trust

- **One theme, one announcement, several files.** A theme is announced **once** in `Cobra.Welcome.packs`: a single packref of `kind: "theme"` with the theme's `id` and `version`. Its look exists in up to three JSON files, all with the **same id, name and version**:
  - the **combined** file (`<id>.json`: the gpu part and the `cell` part together; the generation source);
  - the **gpu rendition** (`<id>.gpu.json`: the combined file without the `cell` part, `"rendition":"gpu"`), for SquatClient;
  - the **cell rendition** (`<id>.cell.json`: only `pal`, `font`, `motion`, `effects` and the `cell` part, no gpu frame shapes or skins, `"rendition":"cell"`), for gtf.
  Each file is **itself a valid, self-contained theme pack** of its class, hashed on its own (SHA-256 of its exact bytes), cached on its own (**cache key: game host + sha256 + id**) and subject to the limits of 19.10 per form. The packref carries `renditions: {gpu: {sha256, size, inline|url}, cell: {sha256, size, inline|url}}` (each rendition has the packref's delivery fields: `inline`, `url`, `sig`).
- **The client fetches only its own class** (`Hello.render.kind`: `gpu` or `cell`) and ignores the other rendition; it never downloads bytes it will not draw. A client acting for a peer set of both classes (a squatter bridge) fetches both (`choose_renditions`). When `renditions` is present the combined fields are ignored; a class **without a rendition is not offered** (the theme is not selectable by that client: 19.10). A packref **without `renditions`** (the combined file, `sha256`/`size` at the top level) remains valid: the client fetches the combined file and **extracts its part**; if that part is absent the theme is not selectable. Hash or size mismatch, a rendition whose `rendition` field names the wrong class, or a missing part: the file is discarded and the theme is unavailable for this class (`verify_theme_file`, vectors `themes.json: verify`).
- A theme pack is delivered like any pack (chapter 8), JSON, addressed by SHA-256 of its exact bytes, fetched lazily and only when selected (19.9), cached like a layout pack.
- **Consent** is the same as for any pack: the `pack_consent` setting (8.8; default `always`, so a theme from the game's own origin is accepted automatically after verification). A theme never needs an extra permission because it can do nothing a pack cannot: draw, animate and arrange.
- A theme pack is **data only**. Unknown top-level fields are ignored, never executed; there is no expression that does I/O, no font data (fonts are named, 19.3), no image data (frames are vector shapes). `format` is `1`; a client refuses a higher `format`.
- **Future extension (reserved, NOT in this edition):** anything the data format cannot express would be carried by the **jailed remote Lua tier** (chapter 10 and 11): a sandboxed script bound to the same scene and widget API, delivered and consented separately. It is not specified here and v1 clients do not implement it. A theme pack never embeds code, now or later; a future scripted theme would be a different pack kind.

## 19.2 Top level

```json
{"format":1,"kind":"theme","id":"tng","version":"1.0.0","title":"TNG bridge","needs":{"proto":1},
 "name":"tng","scene":{"w":1600,"h":900,"fit":"contain"},
 "font":{"family":"Antonio","weight":"500","tscale":1,"ctscale":1},"type":{"title":30,"body":20},"density":1,
 "sharp":false,"bloom":0.1,"pal":{"normal":{…},"red":{…}},"alert_edge":{…},
 "frame":[…],"nav":{…},"log":{…},"alert_control":{…},"status":[…],
 "port":{"side":"left","max_cols":80,"compact":[…],"rect":[240,100,768,724],"expanded":[…],"frame":{…}},
 "content":{"rect":[1018,100,562,724]},"slots":{…},"widgets":{…},"arrange":{…},
 "stacked":{"port":{…},"content":{…},"slots":{…},"arrange":{…}},
 "motion":{…},"effects":{…},"cell":{…}}
```

The field names are those of SquatClient's skin model (`name`, `font`, `sharp`, `bloom`, `pal`, `frame`, `nav`, `log`, `port`, `status`, `content`, `widgets`, `arrange`), so that model is a **subset** of this format; the additions are `kind`, `type`, `density`, `slots`, `stacked`, `motion`, `effects`, `alert_edge`, `alert_control`, `alert_pulse`, `alert_ambient`, `hit_shake`, `cell`. Required: `format`, `kind`, `id`, `version`, `needs`, `pal`, and **at least one part**: the **gpu part** (`port`, which brings `log`, `alert_control` and `stacked`) and/or the **cell part** (`cell`). A reference or test theme carries both parts in its combined file; a theme with only one part is valid but is selectable only by clients of that render class.

**Scene space.** The gpu class draws in a **1600 × 900** scene with `fit: contain` (letterboxed, never cropped). All `rect`-valued fields are `[x, y, w, h]` in scene units.

## 19.3 Palette, tokens, fonts, typography

- `pal.normal` and `pal.red` (optional `pal.yellow`) each define the eight **roles** `p s t q x r k bg`: primary, secondary, tertiary (dim), quaternary, highlight, warning, key (text accent), background. Every set defines the same roles.
- A colour anywhere is `#rgb[a]` / `#rrggbb[aa]`, `none`, or **`@role`** (resolved against the **current** set, so shapes recolour for free when the set changes). A gradient is `{type: linear|radial, angle, stops:[[0..1, colour]…]}`.
- **Token mapping** (6.7): `color.accent = p`, `color.accent2 = k`, `color.text = s`, `color.dim = t`, `color.bg = bg`, `color.ok = x`, `color.warn = r`, `color.alert` = `r` of the red set. A layout pack's `@color.*` colours therefore follow the theme.
- **Alert recolour.** When `Space.Ship.Status.alert` changes, the client eases to the matching look over `motion.alert_ms` (default 800 ms; **calm mode** 2.5× slower; **reduced motion** instant). **How much changes is configurable and subtle by default** (an auto red alert must not turn a green ship's whole screen red): the theme field **`alert_recolour`** is `full` | `edge` | `off` and the player setting **`alert_recolour`** is `theme` (the **default**: use the theme's field) | `full` | `edge` | `off`, in both render classes (`effective_recolour`). Roles that change (`alert_palette`, vectors `conformance/recolour.json`):
  - **`full`** (red alert): the **whole palette** switches to the `red` set.
  - **`edge`** (red alert): the palette stays **normal except the roles `r` and `x`**, which take the red set's values: the **alert pill/segment** (always drawn in role `r`: the gpu `alert_control`, the cell status pill) and the **title accent** (`x`); and the **frame edge** goes to the alert colour: the gpu `alert_edge`, the textport frame, the cell port border. Panels, bars and text accents keep their colours.
  - **`off`**: nothing recolours and there is no alert edge (the alert control still shows the level).
  - **Yellow alert is edge-style in every theme** (also under `full`), using the theme's `yellow` set for `r` and `x` if it has one, else the red set; the yellow edge colour is the yellow set's `r` or `#ffcc33`. Green alert is the normal palette.
  Reference themes: **tng, soft, ops, tos = `full`** (as in the Lua themes), **romulan, ferengi = `edge`** (they stay green on a red-alert ship), klingon and frontier = `full`. `alert_edge` draws the border flash colour.
- **Alert pulse (red alert PULSES by default, every theme, both classes).** The alert pill, the alert edge/frame and the roles `r` and `x` (the parts that carry the alert colours, **identically in `full` and `edge` mode**; the rest of the palette stays steady) dim and brighten. Theme field **`alert_pulse`** `{enabled (default true), period_ms (default 1000, 400-4000), depth (default 0.35, 0.1-0.8), yellow (gentle | off, default gentle)}`; player setting **`alert_pulse`** = `theme` (**default**) | `on` (pulse even if the theme turned it off, with its tuning or the defaults) | `off` (steady). With `t` = ms since the **current alert level started** (it restarts at every level change), `P = period_ms`, `D = depth` (`alert_pulse`, `conformance/alert-pulse.json`):
  - **yellow** is gentler: `P × 2`, `D × 0.5` (or no pulse when `yellow` is `off`); **calm mode**: `P × 2`; **reduced motion: steady** (level 1, the full alert colour); green, recolour `off` or a disabled pulse: steady.
  - **gpu** (smooth): `level = 1 − D·(1 − cos(2π·(t mod P)/P))/2`: 1 at `t = 0`, `1 − D` at `P/2`.
  - **cell** (a timed toggle with a **1 s cadence**): `P = max(P, 1000 ms)` (×2 in calm mode, ×2 more for yellow); **phase `on`** while `(t mod P) < P/2` (500 ms at `P = 1 s`) with `level 1`, then **phase `dim`** with `level 1 − D`: 500 ms on, 500 ms dim, exactly.
  - **colour**: the pulsing colour is a blend from the background (`level 0`) to the alert colour (`level 1`), **raised until its contrast against the background is at least 3:1**, so the dim phase never hides text drawn in that colour (`pulse_colour`).
  Reference tuning: tng 1000/0.35, soft 1400/0.25, ops 1000/0.4, tos 800/0.45, klingon 800/0.5, romulan 1400/0.3, ferengi 1200/0.3, frontier 1000/0.4 (cells never faster than 1 s).
- `font.family` is a **name**; the client uses it if it has (or bundles) the font, else its default sans. `font.files` are hints for clients that bundle the font; a pack never ships font data. `font.tscale` scales text on the gpu class, `ctscale` condensed text. `type` is the scale in scene px (`title heading body small tiny`); `density` (0.75–1.25) multiplies padding.
- `sharp` asks for hard edges (no rounding of the client's own shapes); `bloom` (0–1) is the base glow strength.

## 19.4 Frames: shapes and anchoring

`frame` is an ordered list of shapes drawn **behind** widgets, in the sprite format's style (chapter 7) plus a few primitives:

| `type` | required | notes |
|---|---|---|
| `rect` | `x y w h` | `r` (radius, or `[tl,tr,br,bl]`) |
| `elbow` | `corner x y w h ro ri bar side` | the LCARS elbow: outer/inner radius, bar thickness, side width; `corner` ∈ `tl tr bl br` |
| `polygon`, `polyline` | `points` (flat `[x,y,…]`) | ≤ 512 points |
| `path` | `d` (SVG path data, 7.3 grammar) | ≤ 8 KiB |
| `circle` | `x y r` | |
| `arc` | `x y r0 r1 a0 a1` | ring segment, degrees |
| `line` | `x1 y1 x2 y2` | |
| `text` | `x y text size` | `align`, `weight`; `text` is a template (19.5) |

Common: `id` (unique), `fill`, `stroke` (+ `width`), `opacity`, `glow`, `z` (−10..50), `skewX`, `skewY`, `rotation`, `bind`, `show_if`, `motion`. **`bind`** maps `x y w h a1 rotation opacity` to an expression (6.8) over the **closed theme locals** `$t.sd $t.mode $t.hull $t.core $t.lock $t.alert $t.ship $t.class $t.title` and `$t.power.<system>` (`warp impulse shields weapons sensors life`, 0–100), plus `time()`; it reads nothing else, so a theme can show a meter without learning any package layout. Generated art (a zig-zag edge, a band of script-like glyphs, a lamp row, rivets) is **expanded to plain shapes by whoever builds the pack**; there is no generator shape.

**Anchoring.** A frame fits any size by two rules: (1) the scene is a fixed 1600 × 900 space letterboxed with `contain`, so shape coordinates never change; (2) everything that must follow the live window (the text view, the content area) is **not** a frame shape: those rectangles come from `port` and `content` (19.7), which the renderer fits. A frame never claims space: it is decoration around them. For the `cell` class, anchoring is **edge-based** (19.8): ops name an edge and a thickness in cells, never absolute coordinates.

## 19.5 Text templates

`text` values and `status[].text` are templates: `{name}` or `{name|filter}`, `name` ∈ `sd mode hull core lock alert ship class title` (the closed set; an unknown name makes the pack invalid), filters `%d`, `%.Nf` (half-up), `upper`, `lower`. A missing value renders `-`. A text may instead be a **by-map** `{"by":"mode"|"alert"|"lock","map":{value: template},"default": template}`, for a heading that changes with the console or the alert. `mode` is the short id of the built-in screen: `sensors power tactical damage operations` (others by the id after `std.`). Rendering vectors: `themes.json: templates`.

## 19.6 Motion and effects (closed sets)

- `motion` on a shape: `{kind, dur, delay?, amount?, steps?}` with `kind` ∈ **`sweep pulse blink scan shimmer flicker`**. The client implements each kind itself (a sweep translates or rotates, pulse breathes opacity, blink steps between on/off, scan moves a line, shimmer drifts a gradient, flicker jumps opacity in `steps`); the pack supplies timing only. Unknown kinds are rejected by the schema. **Calm mode** multiplies all durations by `1 / motion.calm` (default 0.4), **reduced motion** stops all motion at the rest state. Motion never moves the textport and never delays input.
- `effects`: named, **client-owned**, each a strength 0–1: `bloom crt cloak_shimmer vignette grain`. A client that does not implement an effect **ignores it**; a pack never carries shader code.

## 19.7 Console chrome, textport, layouts, slots, widget skins

- **`nav`**: the console-switch column, `{items:[{label, role, screen, console?}], x y w h dx dy r size align skewX color stroke marker fill}`; item *i* sits at `x + i·dx, y + i·dy`. It is an **interactive screen menu** (6.14): the items style the screens the client lists from the **available-screens set** (a default style for a screen with no item here; an item with `console` is shown only while that console is manned); selecting one changes the **local view** only. It is keyboard-reachable (6.12) and never changes the manned console. `screen` is a `std.*` id; up to 16 items.
- **`log`** (**required**): the LOG toggle's look and place (6.13.1): `x y w h` (at least 80 × 28, inside the scene, **outside every textport rectangle** so it stays reachable and visible when the textport is expanded), both `label`s (`shrink`, `expand`, each containing `LOG`).
- **`alert_control`** (**required**): the alert control's look and place (6.15): `x y w h r size role align color style label`, a pill (`style: "pill"`) with a template label such as `ALERT {alert|upper}`; at least 80 × 28, inside the scene, outside every textport rectangle and not overlapping `log`. It is interactive (6.15); the alert recolour (19.3) and `alert_edge` apply as before.
- **`port`** (the **side layout**, the default for wide windows, 6.13.1): **`side`** (`left` by default: the text on the left and the widgets in one column on the right; a theme MAY author `right`, but `auto` never uses it and the player's `right` setting mirrors the left layout), **`max_cols`** (the textport's width cap in columns, 60-120, default 80), **`compact`** (the theme's own small rectangle, used only for the player's `compact` setting; the reference themes take 40 % of the width), **`rect`** (the preferred `balanced` rectangle), **`expanded`**, and **`frame`** `{role, r, width, glow, inset}`. The rectangles are in scene px and MUST meet the 6.13.1 floors **and not be wider than the cap** (`max_cols × 0.6 × type.mono`, `type.mono` default 16, so 768 px at the default): compact ≥ 40 % of the width (or the cap, if lower) and not wider than `rect`; `rect` ≥ the lesser of 50 % and the cap, and ≤ the cap; expanded ≥ 80 % (not capped). The `large` size is computed by the renderer (≥ 65 % or the cap) from the same edge. `frame` is decoration drawn **outside** the rectangle (`inset` px beyond it): the only thing a theme says about the textport's decoration.
- **`stacked`** (the **narrow layout**, used when `textport_layout` resolves to stacked): `{port: {compact, rect, expanded}, content: {rect}, slots, arrange}` with the stacked floors (compact ≥ 20 %, balanced ≥ 35 %, expanded ≥ 80 % of the height; compact not larger than `rect`). Everything else (frame shapes, nav, log, alert control, skins) is shared by both layouts, so a frame shape must not cross either layout's textport rectangles.
- **`content.rect`** (side layout) is the **widget column**; it must not overlap the balanced `port.rect`. **`slots`** and **`arrange`** place widgets inside it; `stacked.content/slots/arrange` do the same for the narrow layout. **`status`**: extra text items (templates). **`widgets`** holds the skins per core widget: `bar {h r track fill glow}`, `button {h r color font skewX}`, `panel {kind plain|box|chamfer|double, title, role}`, `table {row_h stripe rule head}`, `radar {kind dish|hex|wing, rings, sweep, color}`, `viewscreen {frame none|rect|round|ornate, r, width, role, glow}`. A widget without a skin uses the client's default.
- **`type.mono`** (scene px, default 16) is the monospace size that converts `max_cols` to pixels.

### Arrangement of the built-in `std.*` screens

Widgets are classified into the **slots** `picture` (viewscreen, portrait), `plot` (radar, scope, sector-map, schematic, pad-diagram), `data` (bar, bar-list, list, table, gauge, graph, label, contact-picker), `controls` (button, toggle, slider, joystick, helm-controls, team-assigner, group-picker, lights) and `log` (log). The textport is never slotted. The *n*-th widget of a kind on a screen resolves, in order:

1. `arrange["<screen>"].slots["<widget>#<n>"]` (a per-screen rect for that exact widget);
2. `slots["<slot>#<n>"]` (the theme's generic rect for that slot, *n*-th);
3. `slots["<slot>"]` when *n* = 0;
4. otherwise **flow**: the client's own layout places it in the remaining `content` area.

`arrange[...].order` optionally lists the flow order. A theme MUST arrange **all fifteen** built-in screens (`std.shiproom` included) in both layouts (the validator checks it): in the **side** layout the widgets of a screen stack in **one column** (viewscreen on top, radar below it, the sensor information under that), the empires differing in the column's **order and emphasis**; in the stacked layout they spread over columns. All rects must lie inside the layout's `content.rect` (validator). Vectors: `themes.json: slots`.

## 19.8 The `cell` rendition (gtf)

The same theme, drawn in a terminal with 24-bit colour and Unicode block, box and quadrant characters. Colours are **roles** (`p`…`bg`) of the current palette set, so the alert recolour applies unchanged. A theme **without a `cell` part is not selectable by a cell client**, and a gpu client ignores the part; the cell rendition file contains `pal`, `font`, `motion`, `effects` and `cell` and nothing else (19.1).

**Layout.** The cell client resolves the layout like every client (6.13.1: `auto` is the side layout with the text on the left from **120 columns**, stacked below). `cell.port` = `{side, max_cols, border, role}`: `side` (default `left`), `max_cols` (the width cap in columns, default 80), `border` (`none single double round heavy block`, drawn **outside** the computed rectangle). `cell.arrange` places the widgets of **all fourteen** built-in screens in the **widget column** of the side layout, `cell.stacked_arrange` in the narrow layout, both as **fractions of the panel area** (what the textport leaves), keyed `<widget>#<n>`; the empires differ in order and emphasis (`gen_cells.VARIANTS`).

**Decoration space.** `margin` `{top bottom left right}` (cells; top/bottom ≤ 4, left/right ≤ 16) is reserved for the frame; the renderer subtracts the **notice row** (6.16, the top row), the margins, the nav column (shown from `nav.min_cols`, default 100) and the input line from the terminal to get the **content area** (`cell_content_area`), then computes the textport inside it by 6.13.1 (validated at 80×24 and 120×40 in both layouts, all four sizes). Frame ops are drawn in this order: **row-taking ops** (`strip`, `band`, `rule`, and the `status` strip) take rows on their `edge` in declaration order **from the screen edge inward** (their total must fit the margin; `status` takes the next row inward after them); then **overlay ops** (`rivets`, `text`); then **corners and elbows**.

**Ops (all edge-anchored, `from`/`to` are fractions of the edge):**
- `strip {edge, size, pattern | chars, role | gradient}`: a row of an **edge pattern** (`plain zigzag teeth wave ornate hazard rule double`: a one-row tile repeated and cut to the width, a different tile for the top and bottom edge) or of explicit `chars`; `gradient` colours it with `[[0..1, role]…]` stops.
- `band {edge, rows 1-3, segments:[{w: cells | "fill", role, text?, align?, gradient?}]}`: a band of coloured segments with optional template text (at most one `fill` segment): the LCARS bar of the top and bottom edge.
- `elbow {corner, w, h, bar, side, ro, ri, role}`: a **large smooth elbow** in **sub-cell resolution**: each cell is 2×2 sub-pixels drawn with the quadrant glyphs `▘▝▀▖▌▞▛▗▚▐▜▄▙▟█`, `ro` (outer) and `ri` (inner) are radii in **rows** (a radius spans r rows and 2r columns, so the arc is round on screen), `bar` rows is the horizontal arm (≤ the margin of that edge) and `side` columns the vertical arm (≤ the nav column width, so elbows exist only where the nav column is shown). The geometry is normative: `elbow_grid` and `conformance/cell-glyphs.json: elbows`.
- `corner {corner, style, role}`: a **multi-cell corner pattern**, `style` ∈ `square round chamfer double heavy jagged sweep ornate` (patterns up to 6×3 cells, height ≤ the margin of that edge); the top-left pattern is normative and the other corners are its mirrors through the glyph mirror maps (`corner_pattern`).
- `rule {edge, chars, role}`, `rivets {edge, every, chars, role}`, `text {edge, align, text, role}` (a template).

**Status strip.** `cell.status` = `{edge, from?, segments:[{kind: hull|shields|core|lock|alert|text, label, role, style: pill|plain, w}]}`: the ship's status as **pills** (rounded ends `◖ ◗`, a fill that shows the value as partial coverage with the eighth blocks `▏▎▍▌▋▊▉`, an ASCII fallback `( # - )`). The pill of kind **`alert` is the alert control** (6.15) and is required in every cell rendition.

**Nav and widgets.** `cell.nav` = `{items, width 8-20, style plain|bracket|box|slant|pill, marker, min_cols}` with `items` styling **the real screen menu** (6.14: one item per built-in screen, real names such as OPS, POWER, DAMAGE, SENSORS, TACTICAL, HELM, COMMAND, ENG, COMMS, MEDICAL, SECURITY, never generic labels); `cell.widgets` = `{bar {full, empty, parts, gradient}, button {style plain|bracket|pill, left, right, role}, panel {kind}, table {rule}, radar {kind dish|hex|rings|wing, role}}`; the **radar styles** name a character set and shape in the glyph library (`ellipse`, `hexagon`, `wing`; ring, axis, sweep and contact glyphs). `cell.log` labels the LOG toggle.

**Glyph library.** The patterns, tiles, radar sets, pill glyphs and elbow vectors are **client-owned vocabulary** specified in `conformance/cell-glyphs.json` (generated from `tools/cell_glyphs.py`); a pack only names a style, so every cell client draws the same corner or elbow for the same name.

The reference renditions differ **in shape**, not only in palette: `tng` rounded elbows and banded bars; `klingon` jagged zig-zag teeth, angular blade corners and a hexagonal plot; `romulan` long sweeping curves, waves and a wing plot; `ferengi` an ornate double frame, filigree corners and diamond meters; `tos` riveted heavy corners and lamp strips; `soft` thin rules; `ops` chamfered corners and a status wall; `frontier` hazard stripes.

## 19.9 Selection and how layout packs reference a theme

- The theme a client uses is chosen by **6.6**: with the player setting **`theme_mode`** = **`ship`** (the default) the first usable suggestion (`Console.theme`, `Console.ship.theme`, the screen's `suggest_theme`, the layout pack's `theme` hint), else the player's own `theme`, else `tng`, else `plain`; with `fixed` the player's own `theme`. A theme id names either a built-in theme or an announced theme pack (`Welcome.packs`, `kind: "theme"`, same `id`); a suggested pack counts as usable when the client can fetch it, and it is fetched (under the usual consent) only when it is the theme that wins the selection. In `fixed` mode a client MUST NOT change theme or fetch a theme pack because of a suggestion.
- A **layout pack** MAY carry `theme: {id, version?}`: the theme it was designed for. It has the **same standing as `suggest_theme`** (a suggestion, last in the `ship`-mode order, ignored in `fixed` mode), and gives the server a way to say "this theme pack goes with this layout pack". It never forces anything.
- A pack that replaces a built-in id (`tng`) is allowed: when selected and valid it is used instead of the built-in; when not, the built-in stands.

## 19.10 Fallback and limits

- **Fallback chain** (`resolve_theme`): the pack when it is announced, fetched, hash-verified, schema-valid, within the limits, consented, **and carries the part for the client's render class**; otherwise the client's **built-in theme of the same id**; otherwise **`plain`**. Selection never fails and a bad theme never breaks a session or hides the textport. Reasons a pack is skipped: `unavailable` (fetch failed), `invalid` (hash, size, schema, limits, wrong rendition), `refused` (consent), or no part for this class. Vectors `themes.json: fallback`.
- **Override of a built-in theme, and versions.** A downloaded theme pack with **the same id as a built-in theme** overrides the built-in (after verification and consent) **only if its version is higher**; the same or a lower version keeps the built-in. Versions compare by **semver 2.0 precedence**: `major.minor.patch` numerically (`1.10.0` > `1.9.0`); a pre-release is lower than its release (`1.0.1-rc.1` < `1.0.1`); pre-release identifiers compare left to right, numeric below alphanumeric, numerics numerically (`alpha.2` < `alpha.10`), a longer identifier list is higher (`semver_cmp`, vectors `themes.json: versions`). A client MAY cache several versions; it uses the highest verified one. A pack whose id is not built in is used when selected (19.9).
- **Developer flag `dev_force_theme_download`** (**off by default, never enabled in release builds**, named so it is unmistakable in settings and logs): makes the client prefer any announced, valid theme pack of the selected id over its embedded copy **regardless of version**, to exercise the download path. It does not weaken verification, consent, limits or the part check: an invalid or unconsented pack is still skipped.
- **Limits** (`THEME_LIMITS`), per file form: **gpu rendition ≤ 256 KiB**, **cell rendition ≤ 64 KiB**, **combined ≤ 320 KiB**; a file of at most **64 KiB** may be sent `inline` (chapter 8), a larger one is fetched over HTTPS (8.4); ≤ 256 frame shapes; ≤ 512 points per polygon/polyline; `d` ≤ 8 KiB; text templates ≤ 256 chars; expressions ≤ 512 chars (6.8 limits apply, and `bind` runs under the screen's evaluation budget); ≤ 64 cell ops; ≤ 16 nav items; gradients ≤ 32 stops; ≤ 64 arranged screens; cell frame rows within the margin (corners and elbows fit it), at most one `fill` segment per band; port rectangles (`compact`, `rect`, `expanded`) meet the 6.13.1 floors; the `log` toggle exists, is prominent and clear of the expanded textport; every `@role` names a role every palette defines. Violations are `limits` (post-schema) or `schema` rejections (vectors `themes.json: limits`).
- **Safety**: a theme cannot cover or take focus from the textport or input line (chapter 10, rule 7), cannot hide the LOG or screen-off controls (the client always provides the keys, 6.13.1), and its motion obeys calm mode and reduced motion.

## 19.11 Conformance and acceptance

`conformance/themes.json` (parse and limits by form, selection, fallback and override, version comparison, rendition choice, peer sets, verification, slot resolution, templates, alert recolour, cell content area) and `conformance/textport.json` (6.13.1). `tools/validate.py` additionally validates every `examples/themes/*.json` against the schema, the limits, the palette roles, every `bind` expression, every template, slot containment in `content`, the textport floors in the gpu `port` rectangles, and the cell margins at 80×24 and 120×40. **E15** (chapter 14) runs every theme, including the seven reference packs, on all screens in both classes: same data, same commands, the textport floors, the LOG toggle and screen-off toggle, and the fallback when a pack is withheld.

## 19.12 The shipped reference and test themes

`examples/themes/` holds, for each of ten themes, the three forms `<name>.json`, `<name>.gpu.json`, `<name>.cell.json` (generated by `tools/gen_themes.py`; the combined file is the source, the others are its split and the validator checks they match), `index.json` (the announcements, a `cmcp-index` document with one packref per theme and its `renditions`) and `hosting.json` (sha256 → file name, for a host that serves `/cmcp/v1/blob/<sha256>`):

- the seven built-in reference themes `tng soft ops klingon romulan tos ferengi` (version 1.0.0);
- **`frontier`** (about 20 KiB, so every file travels **inline**): a custom test theme **no client embeds**, a rough independent-trader look for the marauder *SS Booty King*: dark steel, rust-orange, hazard stripes, riveted plates and utilitarian amber cells, both parts;
- **`frontier-grand`** (about 170 KiB gpu file: over the 64 KiB inline limit, so it forces the **HTTPS path**, while its cell rendition is about 2.5 KiB and stays inline): the same look with a weathering layer (scratches, panel seams, rust blooms, 256 shapes, long paths) and arrangements for all fifteen built-in screens. It stays inside the 256 KiB / 256-shape limits; there is no need to exceed them to pass 128 KiB;
- **`klingon` 1.0.1** (`klingon-1.0.1*.json`): the klingon reference with a visible, harmless difference (a "1.0.1 OVERRIDE TEST" label in the frame, `v1.0.1` in the cell frame) to prove override-by-version (announced instead of 1.0.0 in `index.json`).
