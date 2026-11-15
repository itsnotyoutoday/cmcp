#!/usr/bin/env python3
"""Validate the empire layout packs in packs/*/pack.json (schema, widgets, expressions, commands, sprites, scenes, tokens).

    python3 tools/check_packs.py          (needs jsonschema + referencing, like tools/validate.py)

Checks beyond the schema: every expression parses; every cmd is in examples/commands.catalogue.json ; exactly one textport per screen; the screen ids equal fspace-std's plus 'transporter';
required widget props; sprite cross-checks (zone tags, views share zone/glow ids, limits of spec 7.2.2); every @token
resolves in the pack's tokens; scene art names sprites the pack carries; schematic sprites exist; sound pack and era
exist. Exit status 0 only when everything passes.
"""
import glob, json, os, re, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import cmcp_ref as ref
from jsonschema import Draft202012Validator
from referencing import Registry, Resource
from referencing.jsonschema import DRAFT202012

ROOT = os.path.abspath(os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
fails, checks = [], 0
def fail(m): fails.append(m); print("FAIL", m)
def ok():
    global checks; checks += 1
load = lambda p: json.load(open(p))

reg = Registry()
schemas = {}
for p in glob.glob(os.path.join(ROOT, "schemas", "*.json")):
    if os.path.basename(p) in ("index.json", "widgets.catalogue.json"): continue
    s = load(p); schemas[os.path.basename(p)] = s
    reg = reg.with_resource(s["$id"], Resource.from_contents(s, default_specification=DRAFT202012))
catalogue = load(os.path.join(ROOT, "schemas", "widgets.catalogue.json"))["widgets"]
cmds = {c["name"] for c in load(os.path.join(ROOT, "examples", "commands.catalogue.json"))}
std = load(os.path.join(ROOT, "examples", "packs", "fspace-std", "pack.json"))
eras = load(os.path.join(ROOT, "examples", "era-maps", "index.json"))["theme_to_era"]
crew = load(os.path.join(ROOT, "examples", "packs", "fspace-crew", "pack.json"))
CONSOLES = {"command", "navigation", "tactical", "operations", "engineering", "science", "communications", "medical", "security"}
LIM = dict(sprite_bytes=256 * 1024, pack_bytes=1024 * 1024, layers=64, shapes=4096, zones_glows=256)

def expr(src, label):
    try: ref.parse_expr(src); ok()
    except ref.ExprError as e: fail("%s: expression %r: %s" % (label, src[:70], e))

def act(a, label):
    if "cmd" in a:
        if a["cmd"] not in cmds: fail("%s: unknown command %s" % (label, a["cmd"]))
        else: ok()
        for v in (a.get("args") or {}).values():
            if isinstance(v, str) and v.startswith("="): expr(v[1:], label)
    if isinstance(a.get("to"), str) and a["to"].startswith("="): expr(a["to"][1:], label)

def node(n, label, tp, vs):
    w = n["widget"]
    if w not in catalogue: fail("%s: unknown widget %s" % (label, w)); return
    spec = catalogue[w]
    if w == "textport": tp.append(1)
    if w == "viewscreen": vs.append((n.get("props") or {}).get("scene"))
    given = set(n.get("props") or {}) | set(n.get("bind") or {})
    for pn, pd in spec["props"].items():
        if pd.get("required") and pn not in given and w != "label": fail("%s: %s lacks required prop %s" % (label, w, pn))
    for pn, e in (n.get("bind") or {}).items(): expr(e, "%s %s.bind.%s" % (label, w, pn))
    if n.get("show_if"): expr(n["show_if"], label + " show_if")
    chain = set(spec["events"])
    for fb in n.get("fallback", []):
        if fb in catalogue: chain |= set(catalogue[fb]["events"])
    if not spec.get("core", True) and w != "lights" and not any(catalogue.get(fb, {}).get("core", False) for fb in n.get("fallback", [])):
        fail("%s: optional widget %s needs a fallback chain that reaches a core widget" % (label, w))
    if "helm-controls" in n.get("fallback", []):
        miss = [e for e in catalogue["helm-controls"]["events"] if e not in (n.get("on") or {})]
        if miss: fail("%s: helm must be operable with helm-controls alone; missing handlers for %s" % (label, miss))
    for ev, a in (n.get("on") or {}).items():
        if ev not in chain: fail("%s: %s (or its fallbacks) has no event %s" % (label, w, ev))
        for x in (a if isinstance(a, list) else [a]): act(x, label)
    for ch in n.get("children", []): node(ch, label, tp, vs)

def tokens_in(obj):
    s = json.dumps(obj)
    return set(re.findall(r'"@([a-z][a-z0-9_.]*)"', s))

def sprite(sp, label, toks):
    s = json.dumps(sp, separators=(",", ":"))
    if len(s) > LIM["sprite_bytes"]: fail("%s: sprite %d bytes > 256 KiB" % (label, len(s)))
    for t in tokens_in(sp):
        if t not in toks: fail("%s: unresolved token @%s" % (label, t))
    bodies = dict(sp.get("views", {}))
    if sp.get("layers"): bodies["_"] = sp
    ids = None
    for vn, b in bodies.items():
        if len(b.get("layers", [])) > LIM["layers"]: fail("%s/%s: > 64 layers" % (label, vn))
        zids = {z["id"] for z in b.get("zones", [])}; gids = {g["id"] for g in b.get("glows", [])}
        if len(zids) + len(gids) > LIM["zones_glows"]: fail("%s/%s: > 256 zones+glows" % (label, vn))
        for z in b.get("zones", []):
            if "tint" in z: expr(z["tint"], "%s/%s zone %s" % (label, vn, z["id"]))
            if "contact_tint" in z: expr(z["contact_tint"], "%s/%s zone %s contact_tint" % (label, vn, z["id"]))
        for g in b.get("glows", []):
            if "bind" in g: expr(g["bind"], "%s/%s glow %s" % (label, vn, g["id"]))
            if "contact_bind" in g: expr(g["contact_bind"], "%s/%s glow %s contact_bind" % (label, vn, g["id"]))
        count = [0]
        def walk(sh):
            count[0] += 1
            if sh.get("zone") and sh["zone"] not in zids: fail("%s/%s: shape tagged with unknown zone %s" % (label, vn, sh["zone"]))
            for ch in sh.get("children", []): walk(ch)
        for ly in b.get("layers", []):
            for sh in ly["shapes"]: walk(sh)
        if count[0] > LIM["shapes"]: fail("%s/%s: %d shapes > 4096" % (label, vn, count[0]))
        vb = b.get("viewBox")
        if vb and (vb[2] <= 0 or vb[3] <= 0): fail("%s/%s: bad viewBox" % (label, vn))
        if ids is None: ids = (zids, gids)
        elif (zids, gids) != ids: fail("%s: views differ in zone/glow ids (%s)" % (label, vn))
        ok()
    if sp.get("view") and sp["view"] not in sp.get("views", {}): fail("%s: default view missing" % label)

pkg_consoles = {k: v.get("consoles", []) for k, v in load(os.path.join(ROOT, "schemas", "index.json"))["packages"].items()}

def reads(scr, pk):
    """packages a screen reads (its @refs plus those of the sprites its schematics draw)"""
    txt = json.dumps(scr["root"])
    for m in re.findall(r'"sprite": "([a-z0-9_.-]+)"', txt): txt += json.dumps(pk["sprites"].get(m, {}))
    for m in re.findall(r"'([a-z0-9_.-]+)'", txt):
        if m in pk["sprites"]: txt += json.dumps(pk["sprites"][m])
    return set(re.findall(r"@([A-Z][A-Za-z]*(?:\.[A-Z][A-Za-z]*)*):", txt))

for p in sorted(glob.glob(os.path.join(ROOT, "packs", "*", "pack.json"))):
    raw = open(p, "rb").read()
    pk = json.loads(raw); label = os.path.relpath(p, ROOT)
    errs = sorted(Draft202012Validator(schemas["layout-pack.json"], registry=reg).iter_errors(pk), key=lambda e: list(e.path))
    if errs: fail("%s: schema: %s (at /%s)" % (label, errs[0].message[:150], "/".join(map(str, errs[0].path))))
    else: ok()
    for sv in [pk.get("sprites", {}).get(k) for k in pk.get("sprites", {})]:
        e = sorted(Draft202012Validator(schemas["sprite.json"], registry=reg).iter_errors(sv), key=lambda e: list(e.path))
        if e: fail("%s sprite %s: schema: %s (at /%s)" % (label, sv.get("id"), e[0].message[:150], "/".join(map(str, e[0].path))))
        else: ok()
    if len(raw) > LIM["pack_bytes"]: fail("%s: %d bytes > 1 MiB" % (label, len(raw)))
    want = set(std["screens"]) | set(crew["screens"])
    if set(pk["screens"]) != want: fail("%s: screen ids %s != %s" % (label, sorted(pk["screens"]), sorted(want)))
    toks = pk.get("tokens", {})
    for sid, scr in pk["screens"].items():
        tp, vs = [], []
        node(scr["root"], "%s %s" % (label, sid), tp, vs)
        if len(tp) != 1: fail("%s %s: needs exactly one textport, has %d" % (label, sid, len(tp)))
        for sc in vs:
            if sc not in pk.get("scenes", {}): fail("%s %s: scene %r missing" % (label, sid, sc))
        if scr.get("console") not in CONSOLES: fail("%s %s: console %r is not one of the nine console ids (spec 18.2.1)" % (label, sid, scr.get("console")))
        for pkgname in sorted(reads(scr, pk)):
            cons = pkg_consoles.get(pkgname)
            if cons is None: fail("%s %s: reads unknown package %s" % (label, sid, pkgname))
            elif "*" not in cons and scr.get("console") not in cons:
                fail("%s %s: console %s may not subscribe to %s (the screen menu would dim it)" % (label, sid, scr.get("console"), pkgname))
            else: ok()
        if scr.get("suggest_theme") not in eras: fail("%s %s: suggest_theme %r has no era" % (label, sid, scr.get("suggest_theme")))
        def schem(n):
            if n["widget"] == "schematic":
                names = [(n.get("props") or {}).get("sprite")]
                b = (n.get("bind") or {}).get("sprite")
                if b: names += re.findall(r"'([a-z][a-z0-9_.-]*)'", b)
                for nm in names:
                    if nm not in pk["sprites"]: fail("%s %s: schematic names sprite %r the pack lacks" % (label, sid, nm))
            for c in n.get("children", []): schem(c)
        schem(scr["root"])
    for sc in ("main", "target", "tactical", "ship"):
        if sc not in pk.get("scenes", {}): fail("%s: scene %s missing (the crew screens use it)" % (label, sc))
    for scn, sc in pk.get("scenes", {}).items():
        for k, a in (sc.get("planets", {}).get("art", {})).items():
            if a not in pk["sprites"]: fail("%s scene %s: planets.art %s -> missing sprite %s" % (label, scn, k, a))
    for t in tokens_in(pk.get("scenes", {})):
        if t not in toks: fail("%s: scene token @%s unresolved" % (label, t))
    for sid, sp in pk.get("sprites", {}).items(): sprite(sp, "%s sprite %s" % (label, sid), toks)
    for scn, sc in pk.get("scenes", {}).items():
        for t, a in sc.get("contacts", {}).get("art", {}).items():
            if a not in pk["sprites"]: fail("%s scene %s: art %s -> missing sprite %s" % (label, scn, t, a))
            else: ok()
    sp_id = pk["sound_pack"]["id"]
    if not os.path.exists(os.path.join(ROOT, "examples", "packs", sp_id, "sound-pack.json")): fail("%s: sound pack %s not found in examples/packs" % (label, sp_id))
    else: ok()
    for sid, sp in pk["sprites"].items():
        if sp.get("kind") in ("ship", "station"):
            for vn, b in sp["views"].items():
                for z in b["zones"]:
                    if "contact_tint" not in z: fail("%s sprite %s/%s: zone %s lacks contact_tint (7.2.3)" % (label, sid, vn, z["id"]))
                    if "$contact" in z.get("tint", ""): fail("%s sprite %s: tint reads $contact" % (label, sid))
                for g in b["glows"]:
                    if "$contact" in g.get("bind", ""): fail("%s sprite %s: bind reads $contact" % (label, sid))
    # the schematic's click verb needs the zone ids to be system keys in lower case
    for sid, sp in pk["sprites"].items():
        if sp.get("kind") in ("ship", "station"):
            for z in next(iter(sp["views"].values()))["zones"]:
                if not re.match(r"^[a-z][a-z0-9_]{0,31}$", z["id"]): fail("%s sprite %s: bad zone id %s" % (label, sid, z["id"]))

print("%d checks, %d failures" % (checks, len(fails)))
sys.exit(1 if fails else 0)
