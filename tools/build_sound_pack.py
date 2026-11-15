#!/usr/bin/env python3
"""Turn assets/sounds/manifest.json (written by the sound-generation tooling) into a CMCP sound pack
(assets/sounds/sound-pack.json, schemas/sound-pack.json): per-file sha256, size, format, source, author, licence.

    python3 tools/build_sound_pack.py

Event ids are the sound ids of the manifest (spec/09 section 9.2). Each event lists the Ogg sample first and the WAV second.
Where examples/recipes/ has a recipe of the same id it is added as the last fallback.
"""
import hashlib
import json
import os

ROOT = os.path.abspath(os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
SND = os.path.join(ROOT, "assets", "sounds")
m = json.load(open(os.path.join(SND, "manifest.json")))
recipes = {}
for fn in sorted(os.listdir(os.path.join(ROOT, "examples", "recipes"))):
    r = json.load(open(os.path.join(ROOT, "examples", "recipes", fn)))
    recipes[r["id"]] = r
files, events = {}, {}
for s in m["sounds"]:
    opts = []
    for fn in s.get("files", [s["file"]]):
        path = os.path.join(SND, fn)
        if not os.path.exists(path):
            continue
        data = open(path, "rb").read()
        fmt = fn.rsplit(".", 1)[1]
        files[fn] = {"sha256": hashlib.sha256(data).hexdigest(), "size": len(data), "format": fmt, "duration_ms": s["duration_ms"],
                     "channels": m.get("channels", 1), "rate": m.get("sample_rate", 44100),
                     "source": "generated", "author": "cmcp sound tools (assets/tools/gen_sounds.py)", "license": m.get("license", "CC0-1.0")}
        if s.get("loop"):
            files[fn]["loop"] = True
        opts.append(fn)
    opts.sort(key=lambda f: (not f.endswith(".ogg"), f))  # Ogg first
    ev = [{"sample": o} for o in opts]
    if s["id"] in recipes:
        ev.append({"recipe": s["id"]})
    events[s["id"]] = ev
pack = {"format": 1, "id": m.get("pack", "cmcp-core-sounds"), "version": m["version"], "title": "CMCP core sounds (generated, CC0)",
        "license": m.get("license", "CC0-1.0"), "files": files,
        "recipes": {k: v for k, v in recipes.items() if k in events}, "events": events}
with open(os.path.join(SND, "sound-pack.json"), "w") as f:
    json.dump(pack, f, indent=2)
    f.write("\n")
print("wrote assets/sounds/sound-pack.json:", len(files), "files,", len(events), "events")
