# 7. Art

Schemas `sprite.json`, `layout-pack.json` (`scenes`). Reference sprite `examples/packs/fspace-std/sprites/marauder.json` (three views). Vectors `conformance/raster.json`, `conformance/sprite-parity.json`, `conformance/views.json`. Measurement harness `tools/sprite_metrics`.

## 7.1 Two renderer classes

CMCP's graphical features target exactly two clients, and therefore exactly two renderer classes:

| Class | Client | Draws with |
|---|---|---|
| **`cell`** | gtf | a terminal of **24-bit-colour UTF-8 cells** (half-blocks and other Unicode block elements) |
| **`gpu`** | SquatClient | a **WebGL** surface (2-D shapes drawn into an offscreen canvas and uploaded as a texture, plus scene effects) |

`Hello.render.kind` is `cell` or `gpu` (absent = no renderer, e.g. a squatter with no peers attached). Widgets, art tiers and fallback chains are written for these two classes only.

*Non-normative note — degrading gracefully.* gtf's rasteriser can also emit 256-colour, 16-colour, Braille or ASCII output, and a terminal over ssh may lack truecolor. A `cell` client SHOULD degrade gracefully there (nearest colours, fewer shades). That is a quality-of-implementation matter: CMCP does not negotiate it, does not test it, and no pack may depend on it.

## 7.2 One sprite format for both renderers

A ship is authored **once**. The sprite format is a deliberate **subset of SVG's drawing model, expressed as JSON** (`schemas/sprite.json`), renderable by both classes:
- **gtf** with `internal/raster` (the vector rasteriser in `~/mush/squat/gtf`, commit `e8ff9ce`), which converts a sprite to an anti-aliased RGBA buffer and then to cells;
- **SquatClient** with `Path2D` and Canvas2D into an **offscreen canvas** that is uploaded as a WebGL texture. The canvas is redrawn **only when** the target size, a zone value or a glow state changes; GPU tessellation of the shapes is a possible later optimisation, not a v1 requirement.

The JSON form deliberately follows `raster.Sprite` (its doc comment and `internal/raster/testdata/{saucer,warbird,planet}.json` are the model), so the rasteriser accepts CMCP sprites unchanged. `tools/sprite_metrics` and `conformance/sprite-parity.json` run the reference sprite through the real rasteriser to prove it.

### 7.2.1 Document

```json
{"format":1,"id":"marauder","kind":"ship","size_m":120,"view":"side",
 "views":{"side":{"viewBox":[0,0,200,80],"preserveAspect":"xMidYMid meet","layers":[...],"zones":[...],"glows":[...]},
          "front":{...},"top":{...}}}
```

A **sprite body** (`viewBox`, `preserveAspect`, `layers`, `zones`, `glows`) is either the top level of the sprite (a single-view sprite) or one entry of `views` (7.7). Alongside: `format` (1), `id`, `kind` (`ship`, `station`, `planet`, `icon`, `backdrop`), `size_m` (real width in metres of the viewBox, for apparent size on a viewscreen), `view` (default view), and the tier-4/2/1 forms `model`/`params`, `raster`, `ansi` (7.9).

| Part | Meaning (identical to `raster.Sprite`) |
|---|---|
| `viewBox` | `[x, y, w, h]`, default `[0,0,100,100]`; the sprite is scaled to the target with `preserveAspect` (SVG syntax `xMidYMid meet`, `slice`, `none`) |
| `layers[]` | drawn in order; `id`, `opacity`, `hidden`, `transform`, `clip` (a shape), `shapes[]`; ≤ 64 layers |
| shapes | `path` (`d`), `polygon`/`polyline` (`points`), `line`, `rect` (`x y w h rx ry`), `ellipse`, `circle`, `group` (`children`) |
| shape fields | `fill`, `fillRule` (`nonzero`/`evenodd`), `stroke {paint,width,cap,join,miterLimit}`, `opacity`, `hidden`, `transform`, `clip`, `zone`, `id` |
| paint | `#rgb` `#rgba` `#rrggbb` `#rrggbbaa`, a few colour names, `none`, or a gradient `{type: linear|radial, x1 y1 x2 y2 | cx cy r, stops: [[offset,color],...], spread: pad|reflect|repeat}` (coordinates in the shape's own space) |
| path data | `M L H V C S Q T A Z`, absolute and relative, **arcs included** |
| `transform` | SVG list: `translate`, `rotate(deg [cx cy])`, `scale`, `matrix`, applied right to left |
| `zones[]` | `{id, color, shapes?}`: a region (its own shapes plus every shape tagged `"zone": id`) that is **tinted toward `color` by an amount 0..1** at render time |
| `glows[]` | `{id, x, y, r, color, intensity}`: a radial additive light anchored at a point; intensity 0..1 at render time |

### 7.2.2 The required feature set (both renderers MUST implement it)

paths including arcs; polygons and polylines; lines; rects (with corner radii); ellipses and circles; groups; linear and radial gradients with `pad`/`reflect`/`repeat`; strokes with caps (`butt`, `round`, `square`), joins (`miter`, `round`, `bevel`) and miter limit; fill rules; per-shape and per-layer **opacity**; **transforms** (translate, rotate, scale, matrix); **clips**; **zones tinted 0..1**; **glow anchors**; `viewBox` with `preserveAspect`; `hidden`.
**Not required in v1** (a renderer may ignore them; the converter, 7.10, drops them with a warning): stroke **dashes**, **blur**/filters, **text**, patterns, masks, images, `skew` transforms (the converter turns them into `matrix`).

Both renderers share the same limits (taken from `raster.DefaultLimits`): document ≤ 1 MiB (a sprite inside a pack ≤ 256 KiB), path data ≤ 256 KiB and ≤ 50 000 segments, ≤ 4096 shapes, ≤ 64 layers, group/clip nesting ≤ 12, ≤ 32 gradient stops, ≤ 256 zones+glows, |coordinates| ≤ 10⁶, finite numbers only. Over a limit: reject the sprite whole.

### 7.2.3 How CMCP drives it: the extension fields

The rasteriser takes zone amounts and glow intensities as render parameters. CMCP adds two optional JSON fields that the rasteriser ignores (it ignores unknown fields) and the **client** evaluates:

- `zones[].tint`: an expression (6.8) giving the tint amount 0..1. **1 means fully damaged**, so for the reference sprite `1 - @Space.Damage.Stat:systems.Port_Nacelle.cur / @Space.Damage.Stat:systems.Port_Nacelle.max`. The zone's `color` (default red `@color.alert`) is what the damage is tinted toward.
- `glows[].bind`: an expression giving the glow intensity 0..1 (for the engine glow, `@Space.Power:groups.6.pct / 100`).
- `zones[].label`: text for accessibility and tooltips.
- **`@token` colours** (`@color.alert`, `@color.accent2`): any colour (shape fills, stroke paints, gradient stops, zone and glow colours) may be a design-token reference (6.7). The client **resolves tokens to literal colours before handing the sprite to the rasteriser or the Canvas2D code**; neither renderer needs to know about tokens. (`tools/sprite_metrics` performs exactly this substitution.) An unresolvable token makes the sprite invalid.

**Own ship versus contacts (normative).** `tint` and `bind` read the **own ship's** data (`@Space.Damage.Stat:...`). A client MUST evaluate them **only** when the sprite represents the own ship (the `schematic` widget, the player's own ship). It MUST NOT evaluate them for another ship's contact art: they would show the own ship's damage on every ship. A sprite drawn for a **contact** uses the separate fields `zones[].contact_tint` and `glows[].contact_bind`: expressions that may read only `$contact.*` (the contact's `Space.Contacts` entry; `$contact.integrity.<zone_id>` is its per-zone integrity 0..1 when known, e.g. after analysis) and in which every `@Package:` reference is `null`. A zone without `contact_tint` is drawn untinted on contacts; a glow without `contact_bind` is drawn at its own `intensity`.

If a subscribed package an expression reads is absent, the expression is `null`: the zone is drawn untinted and the glow at its own default intensity. Zone ids and glow ids are `^[a-z][a-z0-9_]{0,31}$`.
The zone is the click target of the `schematic` widget (`$value` = zone id).

### 7.2.4 Differences from the rasteriser as committed (to align)

The rasteriser already accepts every CMCP sprite unchanged (verified: `conformance/sprite-parity.json`). The following are the places where the specification asks for slightly more or different behaviour; none blocks use today:

| # | Specification | Rasteriser today | Action |
|---|---|---|---|
| 1 | colours may be `@token`, resolved by the **client** before rendering | no token notion | none required; optionally `Params.Tokens` so the library does it |
| 2 | `zones[].tint` and `glows[].bind` expressions evaluate in the client and feed `Params.Zones/Glows` | the library only takes numbers | none; the library ignores the fields. A shared helper in the Go core (12.3) evaluates them |
| 3 | zone amount means damage (1 = fully tinted) and the zone colour defaults to the theme's alert token | `Params.Zones[id]` 0..1 tint amount, default zone colour `#ff3030b4` | consistent; document that the amount is `1 − integrity` |
| 4 | multi-view sprites (`views`, 7.7) | single `Sprite` | the client picks a view body and passes it as a `Sprite` |
| 5 | `size_m`, `kind`, `format`, `id`, `model`, `params`, `raster`, `ansi` | ignored (unknown fields) | none |
| 6 | the reference cell mapping is **half-block** (`▀`), with colours as in `raster.json` | also quadrant, sextant, Braille, ASCII | higher-resolution modes are allowed as an implementation choice for `cell` clients; conformance vectors use half-blocks only |
| 7 | the raster tier (7.9) uses a palette and run-length bytes | no such input | the client decodes it into an RGBA buffer and uses the cell converter |
| 8 | `@`-free colour **names** ("a few" in the rasteriser) | undocumented list | the specification permits only `#` forms and `none` plus tokens; names are tolerated but a pack MUST NOT use them |
| 9 | limits as in 7.2.2 | `DefaultLimits` | identical today; both should change together |
| 10 | `zones[].contact_tint`, `glows[].contact_bind` (CMCP expressions for contact art) | unknown fields, ignored | none; the client evaluates them like `tint`/`bind` (7.2.3) |

## 7.3 Rendering to cells (`cell` class)

`internal/raster` renders at the cell grid's pixel resolution (default **half-block**: 1×2 pixels per cell: `▀` with the foreground as the top pixel and the background as the bottom pixel). The mapping is fixed so results are comparable (`conformance/raster.json`):

| top | bottom | cell |
|---|---|---|
| opaque `A` | opaque `B`, `B ≠ A` | `▀`, fg `A`, bg `B` |
| opaque `A` | opaque `A` | space, bg `A` |
| opaque `A` | transparent | `▀`, fg `A`, default bg |
| transparent | opaque `B` | `▄`, fg `B`, default bg |
| transparent | transparent | space, default colours |

Cell `(c, r)` covers pixels `(c, 2r)` and `(c, 2r+1)`; an odd height pads a transparent last row. Pass the panel colour as the background where soft edges are wanted (the rasteriser leaves pixels under half alpha transparent without it). Output is deterministic: a given sprite, size and parameters give the same cells on every machine.

## 7.4 Rendering on the GPU (`gpu` class)

SquatClient builds a `Path2D` per shape (the path data is SVG syntax), draws layers in order into an offscreen canvas of the target pixel size with the layer's opacity/transform/clip, applies zone tints as a second pass (draw the zone's shapes with `source-atop` in the tint colour at `amount × alpha`), draws glows as radial gradients with additive blending, then uploads the canvas as a WebGL texture and draws it as a textured quad inside the viewscreen scene (7.8). **The canvas is redrawn only when its size, a zone amount or a glow intensity changes** (quantise amounts to 1/64 to avoid constant redraws). Fonts, shaders and bloom are theme matters and never appear in a sprite.

## 7.5 Tiers and what the client prefers

| Tier | Form | Used for |
|---|---|---|
| 4. parametric | `model` + `params` from the client's model library | planets, asteroids, generic markers drawn in the theme's style |
| 3. **vector** | the sprite of 7.2 | ships, stations, schematics (the normative form) |
| 2. raster | `raster` (7.9) | small icons |
| 1. plain text | `ansi` rows | printed into the text stream for clients without CMCP, or shown by a `cell` client when everything else fails |

A client prefers `model` (when it has it and the pack asks for it), then vector, then raster, then `ansi`.

## 7.6 Zones and anchors on the schematic widget

The `schematic` widget draws a ship sprite in a chosen view (`props.sprite`, optional `props.view`) and tints zones from their `tint` expressions; clicking a zone yields its id. A pack with differently named zones maps them to systems in the node's action. Tint appearance (colour blend, pulsing) belongs to the theme; the amount is the data.

## 7.7 Multiple views and turning ships

A ship sprite MAY carry several named **views**, each a complete sprite body: `front`, `side`, `top`, `rear`, `bottom`, and optionally quarter views `front-quarter`, `rear-quarter`. **Zone ids and glow ids MUST be the same in every view** (a view may leave a zone out; the validator checks the sets are equal). `view` names the default. A single-view sprite is just a body at the top level.

**Choosing a view** (conformance: `conformance/views.json`). For a contact on a viewscreen the client computes the **aspect**: the azimuth `az` (degrees clockwise) from the contact's **bow** to the observer, and the elevation `el` of the observer above the contact's plane, from the contact's heading (`Space.Contacts.heading`: absolute `az`, `mark`, `roll`) and the bearing to it:
- `el ≥ 60°` and a `top` view exists → `top`; `el ≤ −60°` and `bottom` exists → `bottom`;
- otherwise fold `az` into `[0, 180]` (an azimuth above 180 is the port side: mirror the picture horizontally) and take the **nearest** available view among `front` (0°), `front-quarter` (45°), `side` (90°), `rear-quarter` (135°), `rear` (180°); a tie picks the smaller angle;
- `side` is drawn as the starboard side; its mirror image is the port side.

**Blending.** With `scene.contacts.views.blend` the client cross-fades the two nearest views with weights inversely proportional to their angular distances (`w₁ = d₂ / (d₁+d₂)`); exact angles use one view.

**2-D rotation and scale.** The chosen view is rotated in the screen plane by the contact's relative roll, and scaled by the apparent size (7.8). With `scene.contacts.views.perspective` a client MAY add a small horizontal foreshortening toward the contact's travel direction (a presentation choice; not tested). Real 3-D models are a **documented future extension** (`model` with a mesh format); v1 needs none: ships turn convincingly by switching views.

## 7.8 Viewscreen scene composition (as data)

A `viewscreen` widget draws a **scene** named by `props.scene` from the pack's `scenes` map (`schemas/layout-pack.json`); the scene says *how to compose*, the data plane says *what is there*:

```json
{"fov_deg":60,
 "backdrop":{"kind":"stars","seed":4711,"density":0.35,"color":"@color.dim"},
 "contacts":{"art":{"Marauder":"marauder"},"default":"marker","min_px":3,"views":{"blend":true,"perspective":false}},
 "planets":{"model":"planet-m","params":{"lit":0.7}},
 "effects":{"fire.phaser":{"effect":"beam","color":"@color.warn","duration_ms":400,"width":2},
            "hit.shield":{"effect":"shield_flash","color":"@color.accent2","duration_ms":500},
            "destroyed":{"effect":"explosion","color":"@color.accent","duration_ms":2500,"size":1.0}}}
```

- **Backdrop**: `stars` (a field drawn from `seed` and `density`), `nebula` (renderer-defined clouds from the seed), or `none`. Deterministic from the seed so two clients show the same sky.
- **Planets** are contacts of `type: "Planet"` (or `kind: planet`) drawn parametrically (`model`, `params`), at the position and angular size computed from `bearing`, `distance_m` and a radius (`size_m` or `params.radius_m`), lit from the nearest star.
- **Ships**: for each contact in view, choose its sprite through `contacts.art` with the key chain below (else the scene's `default`; `marker` draws a plain mark, never nothing, so every contact is visible) and its **view** by 7.7, **position** by projecting its relative bearing, and **scale** from range:
  - *Projection* (vectors in `views.json`): with `fov_deg` horizontal and the viewport's height/width ratio `a`, a contact at relative azimuth `az` (signed, −180..180) and mark `m` is at `x = 0.5 + tan(az) / (2·tan(fov/2))`, `y = 0.5 − tan(m) / (2·tan(fov/2)·a)` (0..1 from the top-left) and is visible only if `|az| < fov/2` and `|tan m| < tan(fov/2)·a`.
  - *Apparent size*: width as a fraction of the screen = `(size_m / distance_m) / (2·tan(fov/2))`, clamped to `[0.01, 0.8]`, but never narrower than `min_px` pixels.
  Contacts are drawn far to near; at most 64 are drawn (the nearest).

  **Art keys (normative; `conformance/art-lookup.json`).** A contact carries `class` (`Explorer Cruiser`), `type` (`Ship`, `Planet`, ...) and `empire` (a snake-case empire/faction key: `federation`, `klingon`, `romulan`, `ferengi`, ...). Keys of the `contacts.art` map cannot contain spaces: they are the **normalised** form of a label: lower case, every run of characters outside `a-z0-9` becomes one underscore, edge underscores dropped (`Explorer Cruiser` → `explorer_cruiser`). A key is `<class>` or `<empire>.<class>`, or `<empire>.default`, `<type>`, `default`. The client tries, in order: `<empire>.<class>`, `<class>`, `<empire>.default`, `<type>`, `default`, and takes the first key present; if none is, the scene's `contacts.default`. A Federation pack therefore draws a Klingon `Battlecruiser` with `klingon.battlecruiser` if it has it, else a generic `battlecruiser`, else `klingon.default`, never the Federation cruiser by accident.
  **Standard class labels** (the proof-of-concept game's ship classes; others may be added): `Explorer Cruiser`, `Battlecruiser`, `Raptor Warbird`, `Mercantile Raider`, `Marauder`, `Freighter`. **Standard sprite keys** (the ids a pack's ship sprites use): `cruiser`, `frigate`, `scout`, `freighter`, `marauder`, `station`, `warbird`. A pack maps the labels onto sprites in `contacts.art` (`"explorer_cruiser": "cruiser"`, `"raptor_warbird": "warbird"`, `"mercantile_raider": "frigate"`, ...).
  **Planets.** `planets.model` and `planets.params` stay as above; `planets.art` (new, additive) maps a normalised planet class (`m`, `k`, `gas_giant`) to a pack sprite id, with the parametric model as the fallback. Free-form extensions inside `params` (for example `params.sprites`) are tolerated but not specified; packs should use `planets.art`.
  **Zone ids.** A sprite zone id is lower-case snake case and **matches the `Space.Damage.Stat` system key case-insensitively** (`port_nacelle` ↔ `Port_Nacelle`, `hull` ↔ the `hull` entry): comparison is by the normalised form. A `schematic` click gives the zone id; the server MUST match system names case-insensitively in `dmg.assign`, `repair.priority` and `target.exploit` (4.8), so `=$value` can be passed as is.
- **Effects** are **named effects the renderer owns**: `beam`, `torpedo`, `explosion`, `shield_flash`, `flash`. The pack only chooses which effect an event triggers and its colour (a token), duration, width or size. Events come from `Cobra.Event` (3.2.5) with these conventions for `data`:

| `type` | `data` | Effect key |
|---|---|---|
| `fire` | `{kind: "phaser"|"torpedo", from: cid|"self", to: cid|"self", mount?}` | `fire.phaser` / `fire.torpedo` |
| `hit` | `{cid: cid|"self", shield: bool, facing?, strength?}` | `hit.shield` if `shield`, else `hit` |
| `destroyed` | `{cid}` | `destroyed` |

  An effect with no matching key is not drawn. Effects never block input and are skipped when the player enables reduced motion.
- **Draw order**: backdrop → planets → contacts far to near → effects → (the theme's frame).

The `viewscreen` widget is **core** (7.11): `gpu` draws it with the offscreen-canvas path of 7.4 per contact; `cell` draws the same scene with the rasteriser at cell resolution into the widget's cell area, using the half-block mapping and the contact sprites' small sizes.

## 7.9 The other tiers

**Raster** (`raster`): `{w, h, palette, rle}` with `w,h ≤ 256`, `palette` 1..64 colours (`#rrggbb` or `#rrggbbaa`; alpha `00` transparent), `rle` = base64 of byte pairs `(count 1..255, palette index)` row-major from the top-left, summing to `w*h` exactly (vectors `rle-and-halfblock-4x4`, `bad-rle-*`).
**Plain text** (`ansi`): ≤ 64 rows of ≤ 200 cells, SGR colour allowed. **Parametric** (`model`, `params`): model names the client library defines (`marauder`, `shuttle`, `station`, `planet-m`, `asteroid`, ...). A sprite that is only `model` is valid for any client that has the model.

## 7.10 Authoring: the SVG converter (`svg2sprite`, a tool deliverable)

Sprites can be drawn in any vector editor (Inkscape, Illustrator, Figma) and converted. The converter is **specified here and built later** (workstream V, chapter 14). It reads one SVG file and writes a validated sprite JSON.

**Accepted SVG subset.**
- Elements: `svg` (needs `viewBox`), `g`, `path`, `rect`, `circle`, `ellipse`, `line`, `polyline`, `polygon`, `defs` with `linearGradient`, `radialGradient` (`stop`) and `clipPath` (one shape or group), and `use` that references a shape or group **in the same file** (expanded inline).
- Attributes: `d`, geometry attributes, `fill`, `fill-rule`, `fill-opacity`, `stroke`, `stroke-width`, `stroke-linecap`, `stroke-linejoin`, `stroke-miterlimit`, `stroke-opacity`, `opacity`, `transform` (`translate rotate scale matrix skewX skewY`; skews become a `matrix`), `clip-path="url(#id)"`, `gradientUnits` (`objectBoundingBox` is converted to user space), `gradientTransform` (folded into the coordinates), `spreadMethod`; presentation attributes and the `style="..."` attribute (inline CSS declarations only). Colours: `#rgb`, `#rrggbb`, `rgb()`, named SVG colours (converted to hex).
- **Layers** are the top-level `g` elements (Inkscape layers); their `id` becomes the layer id.
- **CMCP markers** (so no editor plug-in is needed): a shape with `data-zone="port_nacelle"` or an id starting `zone:` is tagged `"zone"`; a circle with `id="glow:engine_p"` (or `data-glow`) becomes a **glow** (centre, radius, fill colour); `data-fill="@color.panel"` / `data-stroke="@color.accent2"` set token colours; `data-tint="<expr>"` on a zone element and `data-bind="<expr>"` on a glow set the expressions; `data-view="side"` on a top-level `g` assigns its content to a named view (or one file per view with `--view side`); `data-size-m="120"` on the root sets `size_m`.
- **Dropped with a warning**: dashes (`stroke-dasharray`), `filter`/blur, `text`/`tspan`, `pattern`, `mask`, `image`, `marker`, `symbol`, `<style>` sheets and classes, `switch`, animation, scripts, external references. Anything else is an error that names the element and line.
- **Output**: schema-valid, deterministic (stable key order, numbers rounded to 3 decimals), paths normalised; it checks the limits of 7.2.2 and that zone/glow ids match across views, prints the warning list, and exits non-zero on error. `--check` also renders the result with a reference rasteriser and prints the metrics of `tools/sprite_metrics`.

## 7.11 Core and optional widgets

Because both clients are ours, the widget vocabulary (6.4) is split: **core** widgets MUST be implemented by every CMCP v1 client that has a renderer (`textport`, `label`, `bar`, `bar-list`, `list`, `table`, `gauge`, `graph`, `button` (with `hold_ms`), `toggle`, `slider`, `helm-controls`, `radar`, `schematic`, `viewscreen`, `contact-picker`, `team-assigner`, `group-picker`, `sector-map`, `portrait`, `log`, `pad-diagram`); **optional** widgets (`joystick`, `scope`, `lights`) are advertised in `Hello.widgets` by the clients that implement them and have fallbacks (6.5; `joystick → helm-controls`, `scope → radar`). The machine-readable flag is `core` in `schemas/widgets.catalogue.json`.

## 7.12 Limits

| Item | Limit |
|---|---|
| layout pack file | 1 MiB; inline delivery ≤ 128 KiB (chapter 8) |
| a sprite | 256 KiB, limits of 7.2.2 |
| raster | 256×256, 64 colours |
| ansi art | 64 rows × 200 cells |
| scene | ≤ 64 contacts drawn, ≤ 16 effect keys, effects ≤ 10 s |
| expressions | 512 chars, depth 16 |

A pack, sprite or scene over a limit is rejected whole.
