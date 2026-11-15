#!/bin/sh
# Rebuild the packs and the preview sheets: sh packs/_gen/make_previews.sh   (needs Go and Pillow)
set -e
cd "$(dirname "$0")"
python3 build.py
(cd render_preview && GOWORK=off go build -o "${TMPDIR:-/tmp}/render_preview_bin" .)
mkdir -p ../previews
for e in federation klingon romulan ferengi; do
  d=$(mktemp -d)
  "${TMPDIR:-/tmp}/render_preview_bin" ../fspace-$e/pack.json "$d" 2
  python3 preview.py "$d" ../previews/fspace-$e.png "fspace-$e: every ship, 4 views, glow and damage states"
  rm -rf "$d"
done
