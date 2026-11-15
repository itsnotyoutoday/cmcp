#!/usr/bin/env python3
"""Adds the transporter screen and pad sprite (federation style) to another pack file, e.g. fspace-std:

    python3 packs/_gen/add_transporter.py examples/packs/fspace-std/pack.json

Binds to schemas/states.json#transporter and the transporter.* verbs of examples/commands.catalogue.json. Not run on
fspace-std by P (examples/ is the spec writer's; changing it changes the pack hash in examples/constants.json and Cobra.Welcome,
so run tools/gen_examples.py afterwards)."""
import json, sys, os
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import build, screens
p = sys.argv[1]
pk = json.load(open(p))
e = build.EMPIRES["federation"]
c = dict(t=e["t"], theme="tng", classes=e["labels"], flagship_sprite="marauder", flip=False, ops_extra=[])
pk["screens"]["transporter"] = screens.transporter(c, pk["id"])
pk.setdefault("sprites", {})["transporter-pad"] = build.pad_sprite("round")
for t in ("color.bg",):
    pk["tokens"].setdefault(t, e["tokens"][t])
for t in ("color.accent2", "color.accent", "color.dim", "color.panel"):
    pk["tokens"].setdefault(t, e["tokens"][t])
json.dump(pk, open(p, "w"), indent=2)
print("added transporter to", p)
