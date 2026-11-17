# svg2sprite: draw a ship in a vector editor, get a CMCP sprite

`svg2sprite` turns an SVG drawing into the sprite JSON of CMCP (spec chapter 7: `schemas/sprite.json`) that both
CMCP clients draw: gtf (terminal cells, through `internal/raster`) and SquatClient (Canvas2D into a WebGL texture).
You draw in Inkscape, Illustrator or Figma, mark the *damage zones*, *glow anchors* and *views* with a few names,
and the tool checks the result by drawing it with the real rasteriser.

    cd cmcp/go && go build -o svg2sprite ./cmd/svg2sprite
    ./svg2sprite -check -o ship.json -png preview/ ship.svg

Everything below is about *what to draw*. The flags are at the end.

---

## 1. The ten-line version

1. A ship is a drawing with a **viewBox** (the rectangle that becomes the sprite). Keep the art inside it.
2. **Layers** are your top-level groups; they are drawn bottom to top. Name them.
3. Draw with paths, rectangles, circles, ellipses, lines, polygons, groups, linear/radial gradients, clip paths,
   clones. **Text, blur, dashes, patterns, masks and images are not supported** (you get a warning, never a silent loss).
4. A **damage zone** is a region that is tinted red as the system is damaged: give its shapes `data-zone="port_nacelle"`.
5. A **glow anchor** is a light (engine glow, window light): a *circle* whose label is `glow:engine_p`.
6. **Several views** (side, top, front...) go on one canvas, each in its own top-level group marked `data-view`.
7. Use the **same zone names and glow names in every view**.
8. Put the real size of the ship on the root: `data-size-m="240"` (metres across the viewBox).
9. Run `svg2sprite -check -png out/ ship.svg` and **look at the PNGs** (`-damaged` shows every zone tinted).
10. Fix every warning, or accept it knowingly (`-strict` makes warnings fatal).

---

## 2. Setting up the document (Inkscape)

- **File > Document Properties** (Shift+Ctrl+D): set the page to the size you want and make sure the **viewBox**
  (Scale / "Viewbox" tab) is set; `x y width height` in user units. The tool refuses an SVG without a viewBox.
  Tip: use a viewBox whose units are about one unit per metre/2 (a 200 x 80 box for a ship 240 m long); stroke widths are in
  these units, so a 1-unit line is about 1/200 of the ship's length.
- **Layers**: Layer > Add Layer (1.2+: *Layers and Objects*, Shift+Ctrl+L). Each Inkscape layer is an SVG top-level
  `<g inkscape:groupmode="layer">`; its **ID becomes the layer id** in the sprite (the Label is used if there is no ID).
  Layers are drawn in list order, lowest first. Keep a handful (hull, pods, windows, lights...), at most 64.
  Hidden layers (the eye icon) are skipped; use them for reference images and construction lines.
- Save as **Inkscape SVG** or **Plain SVG**. Both work. The tool ignores Inkscape's own metadata
  (`sodipodi:namedview`, `metadata`, `inkscape:*`).
- Convert everything text to paths first: select it, **Path > Object to Path** (Shift+Ctrl+C). Strokes that are dashed or
  blurred must be drawn another way (see section 7).

### What converts

| SVG | Notes |
|---|---|
| `path` | every command: M L H V C S Q T A Z, absolute and relative, arcs included; rewritten as absolute, numbers rounded to 3 decimals |
| `rect` (with `rx`/`ry`), `circle`, `ellipse`, `line`, `polyline`, `polygon` | |
| `g` | a plain group is flattened; a group with a transform, an opacity below 1 or a clip becomes a sprite *group* |
| `transform` | `translate rotate scale matrix skewX skewY`; written back as the simplest equivalent (`rotate`, `scale`, or a `matrix` for skews) |
| `fill`, `stroke`, `stroke-width`, `stroke-linecap`, `stroke-linejoin`, `stroke-miterlimit` | also inside `style="..."`; `rgb()`, `#rgb`, `#rrggbb`, all CSS colour names (written as hex) |
| `fill-opacity`, `stroke-opacity`, `opacity` | the first two become colour alpha, `opacity` the shape (or group) opacity |
| `fill-rule`, `clip-rule` | `nonzero` / `evenodd` |
| `linearGradient`, `radialGradient`, `stop` | `href` chains (Inkscape's), `gradientUnits` (a bounding-box gradient is converted to user space), `gradientTransform` (folded into the coordinates), `spreadMethod`, `stop-opacity` |
| `clipPath` | one shape or a group, `userSpaceOnUse` (Inkscape's default) |
| `use` | clones (Alt+D in Inkscape) to a shape or group in the *same file*, expanded inline; the clone's own transform, fill and zone marker apply |

### What is dropped, always with a warning

dashes (`stroke-dasharray`), `filter`/blur, `text`/`tspan`/flowed text, `pattern`, `mask`, `image`, `marker`, `symbol`,
`<style>` sheets and `class` attributes, `switch`, animation, scripts, external references, `mix-blend-mode`,
radial-gradient focal points. Anything else the converter does not know is an **error** that names the element and the line.

---

## 3. Zones, glows, views: the markers

You never need a plug-in. Every marker has up to three equivalent spellings; use whichever your editor makes easy:

1. a **`data-` attribute** (Inkscape: **Edit > XML Editor**, Shift+Ctrl+X, select the object, press `+`, type the name and value),
2. the object's **ID** `kind:name` (Object Properties, Shift+Ctrl+O), if your editor allows a colon in an ID,
3. the object's **Label** `kind:name` (Object Properties > Label; `inkscape:label`). **Labels may repeat**, ids may not,
   so this is the one to use for glows and zones that appear in several views.

### Zones: `data-zone` (or `zone:NAME`)

    <path d="..." data-zone="port_nacelle"
          data-tint="1 - @Space.Damage.Stat:systems.Port_Nacelle.cur / @Space.Damage.Stat:systems.Port_Nacelle.max"
          data-zone-color="@color.alert" data-label="Port nacelle"/>

- Names are `a-z`, digits and `_`, start with a letter, at most 32 characters.
- Put the marker on a **shape or on a group**; a group tags every shape inside it. Several shapes may carry the same name; together they are the zone.
- A zone is **tinted toward its colour at render time** by 0..1 (1 = fully damaged), only where the sprite is drawn.
  `data-tint` (optional, spec 7.2.3) is the expression that gives the amount; `data-zone-color` (a colour or a `@token`)
  is the tint colour, default red; `data-label` is the accessible name and tooltip. Put them on any one of the zone's shapes.
- An **invisible hit area** is a shape with `fill="none"` and no stroke carrying a marker: it tints whatever is drawn under it.
- Zone shapes should lie on drawn art. `-check` fails a zone that tints no pixels.

### Glows: a circle with `glow:NAME` (or `data-glow`)

    <circle inkscape:label="glow:engine_p" cx="12" cy="8" r="9" data-fill="@color.accent2"
            data-bind="@Space.Power:groups.6.pct / 100" data-intensity="0.8"/>

- The circle is **not drawn**; it becomes `{id, x, y, r, color}`: centre, radius and fill colour, with any transform applied.
- `data-bind` (optional) is the expression that switches the light (0..1); `data-intensity` (optional, 0..1) its default strength.
- Put glows on their own "lights" layer so they are easy to move. At most one per name per view.

### Views: a top-level group with `data-view` (or the label `view:NAME`)

    <g id="view-top" inkscape:label="view:top" data-view="top" data-viewbox="220 0 200 100" transform="translate(220 0)"> ... </g>

- Names: `front`, `side`, `top`, `rear`, `bottom`, `front-quarter`, `rear-quarter` (spec 7.7). The bow points **right** in `side` and `top`.
- Lay all the views out on **one canvas** (side by side) and give every view group a **`data-viewbox="x y w h"`**: the rectangle of
  the *canvas* that this view shows. (Without it the whole root viewBox is used.)
- If the view group contains sub-groups, the sub-groups are the view's layers (Inkscape: sub-layers). If it contains
  none, the group itself is one layer. A transform on the view group (you moved it) is folded in.
- **Every view must define the same zone names and the same glow names**. The tool refuses a file where they differ and names the difference.
- A file with views ignores top-level content outside any view group, with a warning.

### Token colours: `data-fill`, `data-stroke`, `data-zone-color`, `data-color` (gradient stop)

`data-fill="@color.panel"` paints with the **theme's colour** instead of a fixed one. The client resolves tokens (spec 6.7/7.2.3).
Use them for panels, trim and lights that should follow the theme (`@color.accent2`), literal colours for the hull itself.
A token cannot be made translucent (fill-opacity on it is ignored, with a warning).

### Root attributes

| Attribute on `<svg>` | Meaning |
|---|---|
| `data-size-m="240"` | real width of the viewBox in **metres** (apparent size on the viewscreen); the tool warns if a ship lacks it |
| `data-id="halcyon"` | sprite id (also `-id`; falls back to the root `id`, then the file name, then `sprite`) |
| `data-kind="ship"` | `ship`, `station`, `planet`, `icon`, `backdrop` (also `-kind`) |
| `data-default-view="side"` | the default view (also `-default-view`; else the first view) |
| `preserveAspectRatio` | copied as the sprite's `preserveAspect` (default `xMidYMid meet`) |

---

## 4. An Inkscape walkthrough: a three-view ship

1. **New document.** Shift+Ctrl+D: Custom size 560 x 100 mm, scale 1 user unit per mm, so the viewBox is `0 0 560 100`.
   (You can also edit `viewBox`, `width`, `height` in the XML editor.)
2. **Make three layers** named `view:side`, `view:top`, `view:front` (Layer > Add Layer; the *name* is the label).
   In the XML editor give each layer group a `data-view` (`side`, `top`, `front`) and a `data-viewbox` of its region of the canvas:
   `0 0 200 58`, `220 0 200 100`, `450 0 100 70`. (If you moved a layer, its `transform` is fine, but `data-viewbox` is in *canvas* coordinates.)
3. **Make sub-layers** inside each view (Layer > Add Layer > "As sublayer of current"): `saucer`, `pods`, `lights`, ... Draw bottom to top.
4. **Draw the hull.** Bezier tool (B) or the shape tools; **Path > Object to Path** for anything that is not already a path. Give the large panels a gradient
   (Fill and Stroke, Shift+Ctrl+F, linear or radial gradient; Inkscape's gradients convert as they are).
5. **Mark the zones.** Select the saucer path, Shift+Ctrl+X, add `data-zone` = `hull`. Repeat for the pods (`port_nacelle`, `starboard_nacelle`),
   the stern block, the bridge dome. To tag several shapes at once, **group them (Ctrl+G) and put the marker on the group**.
   Add `data-tint` expressions from the pack's damage data (spec 5.x `Space.Damage.Stat`) when you know them; they can also be added later.
6. **Mark the lights.** On the `lights` sub-layer draw a circle where the engine glows. Object Properties (Shift+Ctrl+O): Label = `glow:engine_p`.
   Colour it (or `data-fill="@color.accent2"`). Repeat in the other views with the **same labels**.
7. **Ship size.** XML editor, root `svg` node: add `data-size-m` = `240`, `data-id` = `halcyon`.
8. **Save** (Ctrl+S, Inkscape SVG) and run

       svg2sprite -check -o halcyon.json -png preview/ halcyon.svg

   Open `preview/halcyon-side.png` and `-side-damaged.png`: the second shows every zone tinted, so a zone that is missing, too small or hiding behind another is obvious.

Two complete finished examples, with every marker in use, are `examples/art/svg/halcyon-cruiser.svg` (three views, five zones, three glows) and
`examples/art/svg/reaver-warbird.svg` (one view, mirrored wings made with clones, a clip path, zone markers on clones).
Their converted sprites are in `examples/packs/fspace-art/sprites/`.

---

## 5. Reading the `-check` report

    check: view side: 400x160 px, coverage 0.3779, bbox [4 3 380 108], tint_red_shift 150.1, glow_brighten 6.57, zones 5, glows 3
    check:   zone hull               tints 9211 px (37.8% of the drawing)
    check:   glow engine_p           lights 952 px
    check: ok

Each view is rendered by `internal/raster` (the rasteriser both clients are measured against) at two pixels per viewBox unit and the numbers
of `tools/sprite_metrics` / `conformance/sprite-parity.json` are printed. These make an **error** (exit 4):
the rasteriser rejects the sprite, nothing is drawn, a `@token` is not in the theme (`-tokens theme.json` adds yours), a zone tints no pixel,
a glow adds no light inside the viewBox. These make a **warning**: the drawing covers under 3 % of the viewBox (crop it) or touches its edge (it may be cut off).

`-png DIR` writes `<name>-<view>.png` and `<name>-<view>-damaged.png` over a dark panel (`-bg`, `-scale`).

## 6. Warnings and what to do

| Warning | Fix |
|---|---|
| `stroke-dasharray is not supported` | draw the dashes as separate short lines or use **Path > Stroke to Path** and cut the outline |
| `filter/blur is not supported` | draw the glow as a radial gradient or use a `glow:` anchor |
| `text is not supported` | **Path > Object to Path** |
| `class ignored` / `<style> dropped` | the editor exported CSS classes; in Inkscape use *Preferences > Input/Output > SVG output > Style* "inline" or save as Plain SVG after re-applying fills |
| `radial gradient ... stretched or skewed` | the sprite format has circular radial gradients only; use a *linear* gradient, or a radial gradient on a roughly round shape |
| `... outside every view` / `has no data-view` | the file defines views, but this content is in none of them |
| `... token colour ... fill-opacity ignored` | tokens cannot be translucent; use a literal colour with alpha |
| `no size_m` | add `data-size-m` on the root |
| `duplicate id` | two objects share an ID (Inkscape normally prevents it); marker names that repeat across views must be **labels** |

## 7. Drawing tips

- Draw with *fills* and *outlines of a fixed width* (1 to 1.5 units); thin hairlines vanish at the small sizes gtf draws.
  The rasteriser draws at terminal-cell resolution (a ship may be 20 x 8 pixels): keep silhouettes bold, details few.
- One-colour symmetric parts: draw one, **clone** it (Alt+D), flip the clone (H), and put the zone marker on the clone.
- Opacity on an object with both fill and stroke is applied to the whole object (the tool wraps it in a group), as in SVG.
- Gradients: Inkscape writes user-space gradients, which convert exactly. Hand-written bounding-box gradients convert exactly too
  (the tool folds the box in), except a *radial* one on a clearly non-round shape, which the circular-only sprite format can only approximate (warning).
- Everything stays vector: do not embed bitmaps (they are dropped).

## 8. Limits (spec 7.2.2)

At most 64 layers, 4096 shapes, 50 000 path segments (an arc counts as up to four), 256 KiB of path data, 32 gradient stops, 256 zones+glows, group/clip nesting
**11 groups around a shape** (the rasteriser's depth 12 counts the shape itself), coordinates within 1 000 000. A converted sprite should stay under 256 KiB to fit in a pack (a warning at that size, an error at 1 MiB).
Input side: the SVG itself at most 8 MiB, 200 000 elements, 96 levels of XML nesting, 600 000 element visits (this stops `<use>` bombs). Entities are
never expanded recursively and external entities are never read. Over a limit: the conversion fails whole (exit 3).

## 9. Command reference

    svg2sprite [flags] drawing.svg          (use - for standard input)

| Flag | |
|---|---|
| `-o FILE` | write the sprite there (default: standard output; warnings and the report go to standard error) |
| `-check` | render with the rasteriser and report; exit 4 on a problem |
| `-png DIR`, `-scale N`, `-bg COLOUR` | write PNG previews (default 4 px per unit) |
| `-tokens FILE` | JSON `{"color.panel": "#0e1218", ...}` of theme colours for `-check`/`-png` (default: the reference theme of `conformance/sprite-parity.json`) |
| `-view NAME` | convert only that view, as a single-view sprite |
| `-views a,b,c` | keep only these views, in this order |
| `-default-view NAME`, `-list-views` | choose the default view; list the views and exit |
| `-id`, `-kind`, `-size-m` | override the sprite id, kind, size_m |
| `-strict` | warnings are fatal (exit 5) |
| `-q`, `-v`, `-compact` | no warnings; also print notes (hidden objects, empty layers); one-line JSON |
| `-max-input N`, `-max-elements N` | lower the input limits |

| Exit | Meaning |
|---|---|
| 0 | converted (and `-check` passed) |
| 1 | usage error or an unreadable file |
| 2 | the SVG is not valid, uses something unsupported, or has a bad marker or inconsistent views |
| 3 | a limit is exceeded |
| 4 | `-check` found a problem (the JSON is still written) |
| 5 | `-strict` and there were warnings |

Output is **deterministic**: keys in a fixed order, numbers rounded to 3 decimals (transform factors keep 6), paths normalised, so a sprite
under version control gives clean diffs.

## 10. For developers

The converter is the package `svgconv` (no dependency on the rasteriser); `cmd/svg2sprite` adds the CLI, `-check` and `-png`.

    go test ./svgconv ./cmd/svg2sprite              # golden files, hostile inputs, mutations, exit codes
    go test ./svgconv -update                       # rewrite testdata/*.golden.* after an intended change (review the diff)
    go test ./svgconv -run XXX -fuzz FuzzConvert    # fuzz: no panic, no hang, and anything accepted must render
    python3 ../../../tools/validate.py                 # schema + cross-checks on examples/packs/fspace-art/sprites/*.json

`TestReferenceShips` fails when `examples/packs/fspace-art/sprites/*.json` is not what the converter produces from `examples/art/svg/*.svg`; regenerate with

    svg2sprite -o examples/packs/fspace-art/sprites/halcyon.json examples/art/svg/halcyon-cruiser.svg
    svg2sprite -o examples/packs/fspace-art/sprites/reaver.json   examples/art/svg/reaver-warbird.svg

Contract tested everywhere: whatever the converter accepts, `raster.ParseJSON` accepts and `Render` draws; whatever it cannot convert, it refuses with an `*svgconv.Error` (kinds: syntax, unsupported, limit, marker) that carries the line.
