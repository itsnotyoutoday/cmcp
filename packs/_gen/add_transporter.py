#!/usr/bin/env python3
"""Adds the transporter screen and pad sprite (federation style) to another pack file, e.g. fspace-std:

    python3 packs/_gen/add_transporter.py examples/packs/fspace-std/pack.json

NOT run by default: tools/validate.py rejects unknown commands, so the transporter.* verbs must first be in
examples/commands.catalogue.json (spec chapters being written), and tools/gen_examples.py must then refresh the pack hash
in examples/constants.json and Cobra.Welcome. The contract used is PROVISIONAL (see screens.py)."""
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
json.dump(pk, open(p, "w"), indent=2)
print("added transporter to", p)
