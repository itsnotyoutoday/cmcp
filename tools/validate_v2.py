#!/usr/bin/env python3
"""Run conformance/v2/*.json against the reference model of spec/20 (tools/cmcp_ref2.py).   python3 tools/validate_v2.py"""
import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from cmcp_ref2 import ClientModelV2, choose_surface, effective_level, negotiate  # noqa: E402

import glob  # noqa: E402

try:
    from jsonschema import Draft202012Validator
    from referencing import Registry, Resource
    from referencing.jsonschema import DRAFT202012
    HAVE_JS = True
except ImportError:                                # the model checks below still run
    HAVE_JS = False

SCH = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "schemas")
D = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "conformance", "v2")
fails = 0
checks = 0


def bad(where, what):
    global fails
    fails += 1
    print("FAIL %s: %s" % (where, what))


def load(n):
    with open(os.path.join(D, n)) as f:
        return json.load(f)


# ---- the v2 schemas themselves, and every message and definition of the vectors against them
VALIDATORS = {}
if HAVE_JS:
    schemas, registry = {}, Registry()
    for pth in sorted(glob.glob(os.path.join(SCH, "*.json")) + glob.glob(os.path.join(SCH, "v2", "*.json"))):
        rel = os.path.relpath(pth, SCH)
        if rel in ("index.json", "v2/index.json", "widgets.catalogue.json"):
            continue
        with open(pth) as f:
            sj = json.load(f)
        schemas[rel] = sj
        registry = registry.with_resource(sj["$id"], Resource.from_contents(sj, default_specification=DRAFT202012))
        if rel.startswith("v2/"):
            checks += 1
            try:
                Draft202012Validator.check_schema(sj)
            except Exception as e:  # noqa: BLE001
                bad("schema " + rel, str(e)[:160])
    with open(os.path.join(SCH, "v2", "index.json")) as f:
        V2INDEX = json.load(f)
    for pkg, ent in V2INDEX["packages"].items():
        if ent["schema"] in schemas:
            VALIDATORS[pkg] = Draft202012Validator(schemas[ent["schema"]], registry=registry)
    DEFV = Draft202012Validator(schemas["v2/definition.json"], registry=registry)


def check_msg(where, pkg, payload):
    global checks
    v = VALIDATORS.get(pkg)
    if v is None:
        return
    checks += 1
    errs = sorted(v.iter_errors(payload if payload is not None else {}), key=lambda e: list(e.path))
    if errs:
        bad(where, "%s does not validate: %s (at /%s)" % (pkg, errs[0].message[:150], "/".join(str(x) for x in errs[0].path)))


for sc in load("handshake.json")["scenarios"]:
    checks += 1
    out, det = negotiate(sc["client_supports"], sc["server_serves"], sc["answers_prefix"])
    if out != sc["expect"]:
        bad("handshake/" + sc["name"], "outcome %r != %r" % (out, sc["expect"]))
    for k, v in sc["details"].items():
        if det.get(k) != v:
            bad("handshake/" + sc["name"], "details[%s] %r != %r" % (k, det.get(k), v))

for fn in ("definitions.json", "scopes.json", "contexts.json"):
    for sc in load(fn)["scenarios"]:
        m = ClientModelV2(surfaces=sc.get("surfaces"))
        for i, st in enumerate(sc["steps"]):
            checks += 1
            where = "%s/%s step %d" % (fn, sc["name"], i)
            if HAVE_JS:
                if "msg" in st:
                    check_msg(where, st["msg"][0], st["msg"][1])
                if "defs" in st and st["defs"]["sha256"] != "0" * 64:
                    checks += 1
                    errs = sorted(DEFV.iter_errors(st["defs"]["doc"]), key=lambda e: list(e.path))
                    if errs and st["expect"] != ["reject_defs:format"]:
                        bad(where, "definition does not validate: %s (at /%s)" % (errs[0].message[:150], "/".join(str(x) for x in errs[0].path)))
            got = m.step(st)
            if "expect" in st and got != st["expect"]:
                bad(where, "actions %r != %r" % (got, st["expect"]))
            if "stack" in st and [c["key"] for c in m.stack] != st["stack"]:
                bad(where, "stack %r != %r" % ([c["key"] for c in m.stack], st["stack"]))
            if "active" in st and m.screen() != st["active"]:
                bad(where, "active %r != %r" % (m.screen(), st["active"]))
            if "owners" in st and m.snapshot_owners() != st["owners"]:
                bad(where, "owners %r != %r" % (m.snapshot_owners(), st["owners"]))
            if "refcounts" in st and m.refcounts() != st["refcounts"]:
                bad(where, "refcounts %r != %r" % (m.refcounts(), st["refcounts"]))
            if "panes" in st and m.panes() != st["panes"]:
                bad(where, "panes %r != %r" % (m.panes(), st["panes"]))
            if "text_client" in st and m.text_client != st["text_client"]:
                bad(where, "text_client %r != %r" % (m.text_client, st["text_client"]))

for sc in load("presentation.json")["scenarios"]:
    checks += 1
    got = choose_surface(sc["prefs"], sc["surfaces"], sc["remembered"])
    if got != sc["expect"]:
        bad("presentation/" + sc["name"], "%r != %r" % (got, sc["expect"]))

for sc in load("levels.json")["scenarios"]:
    checks += 1
    got = effective_level(sc["context_level"], sc["client_cap"])
    if got != sc["expect"]:
        bad("levels/" + sc["name"], "%r != %r" % (got, sc["expect"]))

print("%d checks, %d failed" % (checks, fails))
sys.exit(1 if fails else 0)
