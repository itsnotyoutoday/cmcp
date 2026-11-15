#!/bin/sh
# Rebuild the sample content root for cmcp-host from files already in this repository, nothing else:
#   layout pack     examples/packs/fspace-std/pack.json         -> layout/fspace-std.json
#   empire packs    packs/fspace-*/pack.json                    -> layout/fspace-<empire>.json (over 128 KiB: HTTPS only)
#   ship sprite     examples/packs/fspace-std/sprites/*.json    -> layout/sprites/
#   themes          examples/themes/*.json (not index.json)    -> themes/ (10 themes, gpu/cell renditions, hosting.json)
#   sound pack      assets/sounds/sound-pack.json               -> sounds/sound-pack.json  (made by tools/build_sound_pack.py)
#   sound files     assets/sounds/*.ogg, *.wav                  -> sounds/
# Run from anywhere:  sh cmcp/hostroot-sample/build.sh      then:  cmcp-host --root cmcp/hostroot-sample/root
set -eu
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/.." && pwd)
out="$here/root"
rm -rf "$out"
mkdir -p "$out/layout/sprites" "$out/sounds" "$out/themes"
cp "$repo/examples/packs/fspace-std/pack.json" "$out/layout/fspace-std.json"
for d in "$repo"/packs/fspace-*/; do n=$(basename "$d"); cp "$d/pack.json" "$out/layout/$n.json"; done
cp "$repo"/examples/packs/fspace-std/sprites/*.json "$out/layout/sprites/"
cp "$repo/assets/sounds/sound-pack.json" "$out/sounds/sound-pack.json"
cp "$repo"/assets/sounds/*.ogg "$repo"/assets/sounds/*.wav "$out/sounds/"
# theme packs: combined files, gpu/cell renditions, and the sha256 -> file map (examples/themes/index.json is the reference the tests compare with)
cp "$repo"/examples/themes/*.json "$out/themes/"
rm "$out/themes/index.json"
cp "$repo/assets/sounds/LICENSE" "$out/sounds/LICENSE"
echo "wrote $out"
