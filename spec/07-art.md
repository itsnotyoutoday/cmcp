# 7. Art

Schema `sprite.json`. Reference sprite `examples/packs/fspace-std/sprites/marauder.json`. Vectors `conformance/raster.json`.

Art travels as **data inside packs** (plane a), drawn by the client in the active theme. There are four tiers; a sprite MAY provide several and a client uses the best one it can draw.

## 7.1 The four tiers

| Tier | Form | Typical use | Drawn by |
|---|---|---|---|
| 1. **Plain text art** | `ansi`: array of strings, SGR colour allowed | universal fallback; the same art can be printed into the text stream for stock clients | every client (gtf natively; SquatClient in a text widget) |
| 2. **Raster sprite** | `raster`: palette + run-length pixels, at most 256×256 | icons, small fixed pictures | all (gtf as half-blocks, SquatClient as a texture) |
| 3. **Vector sprite** | `layers`: SVG-subset path data with fill/stroke/glow, `zones` and `anchors` | ships, stations, schematics | all (gtf rasterises, SquatClient draws shapes) |
| 4. **Parametric** | `model` + `params`: a class from the client's built-in model library | ships and planets drawn in the active theme's style | clients that have the model |

A client prefers, in order: `model` (if it has that model), `layers`, `raster`, `ansi`. A pack for a text-only audience may carry only `ansi`.
The universal fallback (tier 1) lets the game send a ship picture as ordinary coloured text even to a client without CMCP; that
text is then **not** part of CMCP (it is just game output).

## 7.2 Sprite object

```json
{"format":1,"id":"marauder","kind":"ship","viewBox":[200,80],
 "layers":[{"id":"hull","d":"M 20 40 L 60 22 L 150 28 L 178 40 L 150 52 L 60 58 Z","fill":"@color.panel","stroke":{"color":"@color.accent2","width":1.5}}, ...],
 "zones":{"port_nacelle":{"layers":["nacelle_p"],"integrity":"@Space.Damage.Stat:systems.Port_Nacelle.cur / @Space.Damage.Stat:systems.Port_Nacelle.max","label":"Port nacelle"}},
 "anchors":{"engine_p":{"pos":[66,10],"glow":"@Space.Power:groups.6.pct / 100","color":"@color.accent2"}},
 "ansi":["..."]}
```

| Field | Meaning |
|---|---|
| `kind` | `ship`, `station`, `planet`, `icon`, `backdrop` |
| `viewBox` | `[width, height]` in sprite units; the sprite is scaled uniformly to fit its widget box, centred (resolution independent) |
| `layers` | drawn in order (optional `z` overrides); `d` is path data (7.3); `fill` colour or `null`; `stroke {color,width}`; `glow {color,radius}`; `opacity` 0..1 |
| `zones` | named groups of layers that **bind to data**: `integrity` is an expression giving 0..1 |
| `anchors` | named points (engine glow, bridge window) with an optional `glow` expression 0..1 and `color` |
| `model`, `params` | tier 4: a built-in model name (`marauder`, `shuttle`, `station`, `planet-m`, `asteroid`, ...) and its parameters (colour tokens, ring count, ...) |
| `raster`, `ansi` | tiers 2 and 1 |

### Zone and anchor binding

- A zone's layers are tinted by integrity: `>= 0.75` → token `color.ok`, `>= 0.40` → `color.warn`, otherwise `color.alert` (a theme MAY blend between them). The zone is the click target of the `schematic` widget: its `click` event gives the zone **name** as `$value` (so `dmg.assign` can use `=$value` when zone names equal system names; a pack with differently named zones maps them in the node's action).
- An anchor with `glow` is drawn as a soft light whose intensity is the expression value; with the reference sprite the engine glow follows the warp power group (`@Space.Power:groups.6.pct`).
- Expressions use the language of 6.8 and refer to the same data the data plane delivers. If a package is not subscribed (the console does not carry it), the expression is `null` and the zone is drawn neutral (not tinted).

## 7.3 Path data

Only `M L H V C S Q T Z` (absolute and relative), numbers, commas and spaces; at most 4096 characters per path, 64 layers per sprite. **No arcs (`A`)**, no transforms, no `use`/`style`, no references, no scripts: it is not SVG, only SVG path syntax. A client MUST reject a path with any other character (the schema's `pattern` enforces it) and MUST render with its own flattening (7.5), never by passing the string to an SVG engine.

## 7.4 Raster sprites

```json
{"raster":{"w":4,"h":4,"palette":["#ff0000","#00ff00","#0000ff","#ffffff","#00000000","#808080"],"rle":"<base64>"}}
```
`palette` has 1..64 entries `#rrggbb` or `#rrggbbaa` (alpha `00` is transparent; other alpha values 01..ff are treated as opaque by cell renderers and blended by graphical ones). `rle` is base64 of byte pairs `(count, index)`, `count` 1..255, row-major from the top-left, summing to exactly `w*h`; anything else is a decoding error and the sprite is dropped (vectors `bad-rle-*`).
Limits: w,h ≤ 256; a sprite object ≤ 64 KiB; `ansi` ≤ 64 rows of ≤ 200 cells.

## 7.5 gtf: rasterising to half-block cells

A cell holds two vertically stacked pixels using `▀` (U+2580) with the foreground as the top pixel and the background as the bottom pixel. The mapping of `raster.json`:

| top | bottom | cell |
|---|---|---|
| opaque `A` | opaque `B`, `B ≠ A` | `▀`, fg `A`, bg `B` |
| opaque `A` | opaque `A` | space, bg `A` |
| opaque `A` | transparent | `▀`, fg `A`, default bg |
| transparent | opaque `B` | `▄`, fg `B`, default bg |
| transparent | transparent | space, default colours |

Cell `(c, r)` covers pixels `(c, 2r)` and `(c, 2r+1)`; an odd height gets a transparent last row. Truecolor terminals use the colours as is; 256-colour terminals quantise to the nearest of the 6×6×6 cube and 24 greys; 16-colour terminals to the nearest of the 8 basic colours with bold for brightness; monochrome falls back to tier 1 (`ansi` with colours stripped) or to the `bar-list` fallback of the `schematic` widget.

**Vector sprites** are rasterised by the client: (1) scale the `viewBox` uniformly into a pixel grid of `cols × (2·rows)` pixels (each cell is 1 × 2 pixels), (2) flatten curves to line segments with a tolerance of ¼ pixel, (3) fill polygons with the even-odd scanline rule and one-pixel anti-aliasing only where the terminal can show colour blends (otherwise nearest), (4) draw strokes with Bresenham lines of the given width rounded to whole pixels (minimum 1), (5) draw `glow` as a 2-pixel dimmed halo, (6) tint zones as in 7.2, (7) then apply 7.5's cell mapping. The same sprite and data produce the same picture up to anti-aliasing and glow.

## 7.6 Planets, backdrops, viewscreen content

- `kind: "planet"` sprites are usually parametric (`model: "planet-m"`, `params: {lit: 0.7, ring: false}`): the **client** draws them in the theme's style at the size and position given by the `viewscreen` widget from `Space.Contacts` (bearing/distance) — the server never sends textures.
- `kind: "backdrop"` is a layered sprite or a raster drawn behind the viewscreen content (a nebula, a star field seed in `params.seed`).
- Ship sprites for **contacts** on a viewscreen are chosen by the contact's `type` (or class) via the pack's `art` map (`{"marauder": {"ref":"marauder"}}`): the ship's own sprite and the contacts' sprites come from the same pack, and an unknown class falls back to a generic marker.

## 7.7 Size and safety limits

| Item | Limit |
|---|---|
| layout pack file | 1 MiB; inline delivery ≤ 128 KiB (chapter 8) |
| sprite object | 64 KiB |
| paths | 4096 chars each, 64 layers, 32 zones, 16 anchors |
| raster | 256×256, 64 colours |
| ansi art | 64 rows × 200 cells |
| expressions | 512 chars, depth 16 |

A pack, sprite, or recipe over a limit is rejected as a whole; no part of it is used.
