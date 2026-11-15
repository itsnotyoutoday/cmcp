# sprite_metrics

Measures a CMCP vector sprite with gtf's rasteriser (`gtf/internal/raster`, commit e8ff9ce) to produce the numbers in
`conformance/sprite-parity.json`.

The rasteriser is an `internal` package of gtf and is not copied into this repository. To rerun the measurement:

    mkdir /tmp/rastercheck && cd /tmp/rastercheck
    mkdir raster && cp <gtf>/internal/raster/*.go raster/ && rm raster/*_test.go
    cp <this repo>/tools/sprite_metrics/main.go . && printf 'module rastercheck\ngo 1.21\n' > go.mod
    echo '{"color.panel":"#0e1218", ...}' > tokens.json        # the pack's tokens
    GOWORK=off go run . <sprite.json> tokens.json

`@token` colours are substituted before parsing, which is exactly the client step the specification requires (spec/07).
Output per view: `coverage` (share of pixels with alpha >= 128 at 2 px per viewBox unit), `bbox` (of those pixels),
`tint_red_shift` (mean increase of R-G over covered pixels when every zone is tinted 1.0), `glow_brighten`
(mean increase of R+G+B per pixel with every glow at 1.0).
