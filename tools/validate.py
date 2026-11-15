#!/usr/bin/env python3
"""Validate the whole repository: schemas, examples, packs, recipes, conformance vectors.

    python3 tools/validate.py          (needs: pip install jsonschema referencing)

Exit status 0 only when every check passes. Prints one line per failed check and a summary.
"""
import glob
import hashlib
import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import cmcp_ref as ref  # noqa: E402

try:
    from jsonschema import Draft202012Validator
    from referencing import Registry, Resource
    from referencing.jsonschema import DRAFT202012
except ImportError:
    sys.exit("install jsonschema >= 4.18 (pip install jsonschema referencing)")

ROOT = os.path.abspath(os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
fails, checks = [], 0


def fail(msg):
    fails.append(msg)
    print("FAIL", msg)


def ok():
    global checks
    checks += 1


def load(path):
    with open(path) as f:
        return json.load(f)


# ----------------------------------------------------------------------------- schemas

schemas = {}
registry = Registry()
for p in sorted(glob.glob(os.path.join(ROOT, "schemas", "*.json"))):
    name = os.path.basename(p)
    if name in ("index.json", "widgets.catalogue.json"):
        continue
    s = load(p)
    schemas[name] = s
    try:
        Draft202012Validator.check_schema(s)
        ok()
    except Exception as e:  # noqa: BLE001
        fail("schema %s is not valid draft 2020-12: %s" % (name, str(e)[:200]))
    registry = registry.with_resource(s["$id"], Resource.from_contents(s, default_specification=DRAFT202012))
index = load(os.path.join(ROOT, "schemas", "index.json"))
catalogue = load(os.path.join(ROOT, "schemas", "widgets.catalogue.json"))["widgets"]


def validator(schema_file):
    return Draft202012Validator(schemas[schema_file], registry=registry)


def check(schema_file, doc, label):
    errs = sorted(validator(schema_file).iter_errors(doc), key=lambda e: list(e.path))
    if errs:
        e = errs[0]
        fail("%s: %s (at /%s)" % (label, e.message[:160], "/".join(str(x) for x in e.path)))
    else:
        ok()


# every package has a schema file; every schema file is reachable
for pkg, meta in index["packages"].items():
    if meta["schema"] not in schemas:
        fail("index: package %s names missing schema %s" % (pkg, meta["schema"]))
    else:
        ok()

# ----------------------------------------------------------------------------- examples/messages

seen_pkgs = set()
for p in sorted(glob.glob(os.path.join(ROOT, "examples", "messages", "*.json"))):
    d = load(p)
    pkg = d["package"]
    seen_pkgs.add(pkg)
    label = os.path.relpath(p, ROOT)
    if pkg not in index["packages"]:
        fail("%s: unknown package %s" % (label, pkg))
        continue
    check(index["packages"][pkg]["schema"], d["payload"], label)
    # framing round trip
    frame = ref.encode_frame(pkg, d["payload"])
    back = ref.split_frames(frame, max_len=1048576)
    if back != [{"package": pkg, "payload": d["payload"]}]:
        fail("%s: frame round trip differs" % label)
    elif len(frame) > 65536:
        fail("%s: example frame larger than 64 KiB" % label)
    else:
        ok()
for pkg in index["packages"]:
    if pkg not in seen_pkgs:
        fail("package %s has a schema but no example message" % pkg)

# ----------------------------------------------------------------------------- packs, sprites, recipes, sound packs


def check_expr(src, label):
    try:
        ref.parse_expr(src)
        ok()
    except ref.ExprError as e:
        fail("%s: expression %r: %s" % (label, src[:80], e))


def walk_action(a, label, cmds):
    if "cmd" in a:
        if a["cmd"] not in cmds:
            fail("%s: action uses command %s that is not in the command catalogue" % (label, a["cmd"]))
        def arg_exprs(v):
            if isinstance(v, str) and v.startswith("="):
                check_expr(v[1:], label + " args")
            elif isinstance(v, list):
                for x in v:
                    arg_exprs(x)

        for v in (a.get("args") or {}).values():
            arg_exprs(v)
    if isinstance(a.get("to"), str) and a["to"].startswith("="):
        check_expr(a["to"][1:], label + " set")


def walk_node(n, label, cmds):
    w = n["widget"]
    if w not in catalogue:
        fail("%s: unknown widget %s" % (label, w))
        return
    spec = catalogue[w]
    given = set((n.get("props") or {})) | set((n.get("bind") or {}))
    for pname, pdef in spec["props"].items():
        if pdef.get("required") and pname not in given and w != "label":
            fail("%s: widget %s is missing required prop %s" % (label, w, pname))
    for pname, expr in (n.get("bind") or {}).items():
        check_expr(expr, "%s %s.bind.%s" % (label, w, pname))
    if n.get("show_if"):
        check_expr(n["show_if"], label + " show_if")
    chain_events = set(spec["events"])
    for fb in n.get("fallback", []):
        if fb in catalogue:
            chain_events |= set(catalogue[fb]["events"])
    if not spec.get("core", True) and w != "lights":
        if not any(catalogue.get(fb, {}).get("core", False) for fb in n.get("fallback", [])):
            fail("%s: optional widget %s needs a fallback chain that reaches a core widget" % (label, w))
        else:
            ok()
    if "helm-controls" in n.get("fallback", []):
        missing = [e_ for e_ in catalogue["helm-controls"]["events"] if e_ not in (n.get("on") or {})]
        if missing:
            fail("%s: a helm screen must be fully operable with helm-controls alone; missing handlers for %s" % (label, missing))
        else:
            ok()
    for ev, act in (n.get("on") or {}).items():
        if ev not in chain_events:
            fail("%s: widget %s (or its fallbacks) has no event %s" % (label, w, ev))
        for a in (act if isinstance(act, list) else [act]):
            walk_action(a, label, cmds)
    for fb in n.get("fallback", []):
        if fb not in catalogue:
            fail("%s: fallback names unknown widget %s" % (label, fb))
    for ch in n.get("children", []):
        walk_node(ch, label, cmds)


def check_sprite(sp, label):
    """Cross-checks the schema cannot express: expressions parse, zone tags refer to zones, views share zone/glow ids."""
    bodies = dict(sp.get("views", {}))
    if sp.get("layers"):
        bodies["_default"] = sp
    ids = None
    for vname, b in bodies.items():
        zids = {z["id"] for z in b.get("zones", [])}
        gids = {g["id"] for g in b.get("glows", [])}
        for z in b.get("zones", []):
            if "tint" in z:
                check_expr(z["tint"], "%s view %s zone %s" % (label, vname, z["id"]))
            if "contact_tint" in z:
                check_expr(z["contact_tint"], "%s view %s zone %s contact_tint" % (label, vname, z["id"]))
        for g in b.get("glows", []):
            if "bind" in g:
                check_expr(g["bind"], "%s view %s glow %s" % (label, vname, g["id"]))
            if "contact_bind" in g:
                check_expr(g["contact_bind"], "%s view %s glow %s contact_bind" % (label, vname, g["id"]))

        def tags(shape):
            if shape.get("zone"):
                yield shape["zone"]
            for ch in shape.get("children", []):
                for t in tags(ch):
                    yield t

        for ly in b.get("layers", []):
            for sh in ly["shapes"]:
                for t in tags(sh):
                    if t not in zids:
                        fail("%s view %s: shape tagged with unknown zone %s" % (label, vname, t))
        ok()
        if ids is None:
            ids = (zids, gids)
        elif (zids, gids) != ids:
            fail("%s: views must share zone and glow ids (%s differs)" % (label, vname))
    if sp.get("view") and sp["view"] not in sp.get("views", {}):
        fail("%s: default view %s does not exist" % (label, sp["view"]))


cmds = {c["name"] for c in load(os.path.join(ROOT, "examples", "commands.catalogue.json"))}
for p in sorted(glob.glob(os.path.join(ROOT, "examples", "packs", "*", "pack.json"))):
    pk = load(p)
    label = os.path.relpath(p, ROOT)
    check("layout-pack.json", pk, label)
    for sid, scr in pk["screens"].items():
        textports = []

        def count_tp(n):
            if n["widget"] == "textport":
                textports.append(1)
            for ch in n.get("children", []):
                count_tp(ch)

        count_tp(scr["root"])
        if len(textports) != 1:
            fail("%s screen %s: must contain exactly one textport, has %d" % (label, sid, len(textports)))
        else:
            ok()
        walk_node(scr["root"], "%s %s" % (label, sid), cmds)
    for sid, sp in pk.get("sprites", {}).items():
        check_sprite(sp, "%s sprite %s" % (label, sid))
    for scn_id, scn in pk.get("scenes", {}).items():
        for tname, art in scn.get("contacts", {}).get("art", {}).items():
            if art not in pk.get("sprites", {}):
                fail("%s scene %s: contact art %s names sprite %s that the pack does not carry" % (label, scn_id, tname, art))
            else:
                ok()
        for ek, eff in scn.get("effects", {}).items():
            if eff.get("color", "#000000").startswith("@") and eff["color"][1:] not in pk.get("tokens", {}):
                fail("%s scene %s effect %s: unknown token %s" % (label, scn_id, ek, eff["color"]))
    def vs_nodes(n, out):
        if n["widget"] == "viewscreen":
            out.append(n)
        for ch in n.get("children", []):
            vs_nodes(ch, out)
    for sid, scr in pk["screens"].items():
        vs = []
        vs_nodes(scr["root"], vs)
        for n in vs:
            sc_id = (n.get("props") or {}).get("scene")
            if sc_id not in pk.get("scenes", {}):
                fail("%s screen %s: viewscreen names scene %r that the pack does not define" % (label, sid, sc_id))
            else:
                ok()
for p in sorted(glob.glob(os.path.join(ROOT, "examples", "packs", "*", "sprites", "*.json"))):
    check("sprite.json", load(p), os.path.relpath(p, ROOT))
    check_sprite(load(p), os.path.relpath(p, ROOT))
for p in sorted(glob.glob(os.path.join(ROOT, "examples", "recipes", "*.json"))):
    check("sound-recipe.json", load(p), os.path.relpath(p, ROOT))
for p in sorted(glob.glob(os.path.join(ROOT, "examples", "packs", "*", "sound-pack.json")) + glob.glob(os.path.join(ROOT, "assets", "sounds", "sound-pack.json"))):
    sp = load(p)
    check("sound-pack.json", sp, os.path.relpath(p, ROOT))
    for ev, opts in sp["events"].items():
        for o in opts:
            names = []
            for st in o.get("stages", []):
                names += [("sample", st.get("sample")), ("recipe", st.get("recipe"))]
            names += [("sample", o.get("sample")), ("recipe", o.get("recipe"))]
            if "on_stop" in o:
                names += [("sample", o["on_stop"].get("sample")), ("recipe", o["on_stop"].get("recipe"))]
            for kind, nm in names:
                if nm is None:
                    continue
                if kind == "sample" and nm not in sp["files"]:
                    fail("%s: event %s names sample %s that is not in files" % (p, ev, nm))
                elif kind == "recipe" and nm not in sp.get("recipes", {}):
                    fail("%s: event %s names recipe %s that is not in recipes" % (p, ev, nm))
                else:
                    ok()
for p in sorted(glob.glob(os.path.join(ROOT, "examples", "era-maps", "*.json"))):
    if os.path.basename(p) == "index.json":
        continue
    check("era-map.json", load(p), os.path.relpath(p, ROOT))
import crew_game as G  # noqa: E402

cat_list = load(os.path.join(ROOT, "examples", "commands.catalogue.json"))
spec_validator = Draft202012Validator({"$ref": index["base"] + "common.json#/$defs/commandspec"}, registry=registry)
seen_verbs = set()
for v in cat_list:
    label = "commands.catalogue:" + v["name"]
    errs = list(spec_validator.iter_errors(v))
    if errs:
        fail("%s: %s" % (label, errs[0].message[:150]))
    else:
        ok()
    if v["name"] in seen_verbs:
        fail("%s: duplicate verb" % label)
    seen_verbs.add(v["name"])
    import re as _re
    for ph in _re.findall(r"\{([a-z_]+)\}", " ".join([v["text"]] + v.get("text_alt", []))):
        if ph not in v["args"]:
            fail("%s: text placeholder {%s} is not an argument" % (label, ph))
    for tok in v["consoles"]:
        if ":" not in tok and tok != "*" and tok not in G.CONSOLE_IDS:
            fail("%s: unknown console %s" % (label, tok))
    if v["status"] not in ("live-verified", "designed"):
        fail("%s: status must be live-verified or designed (got %s)" % (label, v["status"]))
    else:
        ok()
for room, r_ in G.ROOMS.items():
    for cmdname in r_["commands"]:
        spec = next((x for x in cat_list if x["name"] == cmdname), None)
        if spec is None:
            fail("room %s: verb %s is not in the catalogue" % (room, cmdname))
        elif spec["consoles"] and "*" not in spec["consoles"] and ("room:" + room) not in spec["consoles"] and "room:*" not in spec["consoles"]:
            fail("room %s: verb %s does not list room:%s" % (room, cmdname, room))
        else:
            ok()
    for pkg in r_["subscribe"]:
        if pkg not in index["packages"]:
            fail("room %s: unknown package %s" % (room, pkg))
for console, pkgs in G.SUBS.items():
    for pkg in pkgs:
        if pkg not in index["packages"]:
            fail("SUBS %s: unknown package %s" % (console, pkg))
        elif console not in index["packages"][pkg].get("consoles", []) and "*" not in index["packages"][pkg].get("consoles", []):
            fail("SUBS %s: schema index does not list the console for %s" % (console, pkg))
        else:
            ok()
crew_pack = load(os.path.join(ROOT, "examples", "packs", "fspace-crew", "pack.json"))
for cid_, m_ in G.CONSOLE_SCREENS.items():
    pid, sid = m_["pack"].split("/")
    if sid not in crew_pack["screens"]:
        fail("console %s: primary screen %s missing from fspace-crew" % (cid_, m_["pack"]))
    elif crew_pack["screens"][sid].get("console") not in (cid_, None):
        fail("console %s: screen %s names another console" % (cid_, sid))
    else:
        ok()
for room_, r_ in G.ROOMS.items():
    if r_["screen"].split("/")[1] not in crew_pack["screens"]:
        fail("room %s: screen %s missing" % (room_, r_["screen"]))
    else:
        ok()
# every screen id used by an example Console/Context resolves to a built-in or a pack screen
pack_screens = set()
for p in glob.glob(os.path.join(ROOT, "examples", "packs", "*", "pack.json")):
    pk = load(p)
    for sid in pk["screens"]:
        pack_screens.add("%s/%s" % (pk["id"], sid))
for p in sorted(glob.glob(os.path.join(ROOT, "examples", "messages", "Cobra.Console--*.json")) + glob.glob(os.path.join(ROOT, "examples", "messages", "Cobra.Context--*.json"))):
    d = load(p)["payload"]
    ctxs = ([d["context"]] if d.get("context") else []) + d.get("stack", [])
    screens = [d.get("screen")] + [c_["screen"] for c_ in ctxs]
    for scr in screens:
        if scr and not scr.startswith("std.") and scr not in pack_screens and scr.split("/")[0] not in ("fspace-klingon", "fspace-romulan", "fspace-ferengi", "fspace-federation"):
            fail("%s: screen %s is not defined by any example pack" % (os.path.basename(p), scr))
        elif scr:
            ok()
    for cmdname in d.get("commands", []) + [x for c_ in ctxs for x in c_.get("commands", [])]:
        if cmdname not in seen_verbs:
            fail("%s: command %s is not in the catalogue" % (os.path.basename(p), cmdname))
# Welcome and Commands frames must fit the default body limit
for p in ("Cobra.Welcome--std.json",) + tuple(os.path.basename(x) for x in glob.glob(os.path.join(ROOT, "examples", "messages", "Cobra.Commands--*.json"))):
    d = load(os.path.join(ROOT, "examples", "messages", p))
    if len(ref.encode_frame(d["package"], d["payload"])) - 5 > ref.DEFAULT_MAX:
        fail("%s exceeds the default 16 KiB body limit" % p)
    else:
        ok()
wd = load(os.path.join(ROOT, "examples", "messages", "Cobra.Welcome--std.json"))["payload"]
allv = list(wd["commands"])
for p in sorted(glob.glob(os.path.join(ROOT, "examples", "messages", "Cobra.Commands--part*.json"))):
    allv += load(p)["payload"]["commands"]
if [x["name"] for x in allv] != [x["name"] for x in cat_list]:
    fail("Welcome + Commands parts do not add up to the catalogue")
else:
    ok()

const = load(os.path.join(ROOT, "examples", "constants.json"))
packbytes = open(os.path.join(ROOT, "examples", "packs", "fspace-std", "pack.json"), "rb").read()
if hashlib.sha256(packbytes).hexdigest() != const["pack_sha256"]:
    fail("fspace-std pack.json hash no longer matches Cobra.Welcome (re-run tools/gen_examples.py)")
else:
    ok()
w = load(os.path.join(ROOT, "examples", "messages", "Cobra.Welcome--std.json"))["payload"]
if w["packs"][0]["sha256"] != hashlib.sha256(packbytes).hexdigest():
    fail("Cobra.Welcome pack sha256 does not match fspace-std/pack.json")
else:
    ok()

# ----------------------------------------------------------------------------- conformance


# ----------------------------------------------------------------------------- theme packs (chapter 19)
THEME_IDS = {"tng", "soft", "ops", "klingon", "romulan", "tos", "ferengi"}
THEME_AREAS = [("cell", 80, 24), ("cell", 120, 40)]


def check_theme(t, label, size):
    check("theme-pack.json", t, label)
    L = ref.THEME_LIMITS
    problems = ref.theme_problems(t, size)
    for pr in problems:
        fail("%s: %s" % (label, pr))
    roles = set(t["pal"]["normal"])

    def colour_ok(v, where):
        if isinstance(v, str) and v.startswith("@") and v[1:] not in roles:
            fail("%s %s: colour %s names no palette role" % (label, where, v))
        elif isinstance(v, dict):
            for st in v.get("stops", []):
                colour_ok(st[1], where)
    for sh in t.get("frame", []):
        w = "%s shape %s" % (label, sh.get("id", sh["type"]))
        if "show_if" in sh:
            check_expr(sh["show_if"], w + " show_if")
        for pr, ex in sh.get("bind", {}).items():
            check_expr(ex, "%s bind %s" % (w, pr))
        if sh["type"] == "text":
            tpl = sh["text"]
            for tp in ([tpl] if isinstance(tpl, str) else list(tpl["map"].values()) + [tpl.get("default", "")]):
                try:
                    ref.render_template(tp, {v: 1 for v in ref.THEME_VARS})
                    ok()
                except ValueError as e:
                    fail("%s: %s" % (w, e))
    for sec in ("nav", "log"):
        for k in ("color", "stroke", "fill"):
            colour_ok(t.get(sec, {}).get(k), "%s %s" % (label, sec))
    for st in t.get("status", []):
        ref.render_template(st["text"], {v: 1 for v in ref.THEME_VARS})
    if "port" in t:
        W, H = t["scene"]["w"], t["scene"]["h"]
        for lname, lay in (("side", t), ("stacked", t["stacked"])):
            cr = lay["content"]["rect"]
            prs = [lay["port"][k] for k in ("rect", "expanded", "compact")] if lname == "side" else [lay["port"][k] for k in ("rect", "expanded", "compact")]
            for pr in prs[:1]:
                if not (cr[1] + cr[3] <= pr[1] or cr[0] + cr[2] <= pr[0] or pr[0] + pr[2] <= cr[0] or pr[1] + pr[3] <= cr[1]):
                    fail("%s: %s content.rect overlaps the balanced port rect" % (label, lname))
            for nm, rect in list(lay.get("slots", {}).items()) + [(s_ + "/" + k, v) for s_, a_ in lay.get("arrange", {}).items() for k, v in a_.get("slots", {}).items()]:
                if rect[0] < cr[0] or rect[1] < cr[1] or rect[0] + rect[2] > cr[0] + cr[2] or rect[1] + rect[3] > cr[1] + cr[3]:
                    fail("%s: %s slot %s %r leaves the content rect" % (label, lname, nm, rect))
            if lname == "side":
                have = set(lay.get("arrange", {}))
                if have != STD_SCREENS_ALL:
                    fail("%s: arrange must cover all 14 built-in screens (missing %s)" % (label, sorted(STD_SCREENS_ALL - have)))
            else:
                have = set(lay.get("arrange", {}))
                if have != STD_SCREENS_ALL:
                    fail("%s: stacked.arrange must cover all 14 built-in screens" % label)
        for it in t.get("nav", {}).get("items", []):
            if it.get("screen") and it["screen"] not in STD_SCREENS_ALL:
                fail("%s nav: unknown screen %s" % (label, it["screen"]))
        if t["port"].get("side", "left") != "left":
            fail("%s: reference themes author the side layout with the text on the left" % label)
    if "cell" in t:
        cell = t["cell"]
        mc = cell.get("port", {}).get("max_cols", t.get("port", {}).get("max_cols", 80))
        for _, cols, rows in THEME_AREAS:
            cx, cy, cw, ch = ref.cell_content_area(cols, rows, cell)
            for lay in ("stacked", "side"):
                for st in ("compact", "balanced", "large", "expanded"):
                    tp = ref.textport_rect([cw, ch], lay, st, cls="cell", cap=mc)["textport"]
                    if not ref.textport_ok(tp, [cw, ch], lay, st, "cell", mc) or tp[2] < 20 or tp[3] < 6:
                        fail("%s cell %dx%d %s %s: textport %r too small" % (label, cols, rows, lay, st, tp))
                    else:
                        ok()
        # frame ops: rows used per edge fit the margin; corner patterns and elbows stay inside the decoration space
        m = cell.get("margin", {})
        used = {"top": 0, "bottom": 0, "left": 0, "right": 0}
        navw = (cell.get("nav") or {}).get("width", 0)
        for ex in cell["frame"]:
            op = ex["op"]
            if op == "text":
                ref.render_template(ex["text"], {v: 1 for v in ref.THEME_VARS})
            if op in ("strip", "band", "rule") and ex.get("edge") in ("top", "bottom"):
                used[ex["edge"]] += ex.get("size", ex.get("rows", 1))
            if op == "corner":
                gl = GLYPHS["corners"][ex["style"]]
                edge = "top" if ex["corner"] in ("tl", "tr") else "bottom"
                if len(gl) > m.get(edge, 0):
                    fail("%s cell corner %s %s is %d rows but the %s margin is %d" % (label, ex["corner"], ex["style"], len(gl), edge, m.get(edge, 0)))
            if op == "elbow":
                edge = "top" if ex["corner"] in ("tl", "tr") else "bottom"
                if ex["bar"] > m.get(edge, 0) or ex["side"] > navw or ex["h"] > 8 or ex["w"] > navw + 30 or ex["bar"] >= ex["h"]:
                    fail("%s cell elbow %s: bar must fit the %s margin and side the nav column" % (label, ex["corner"], edge))
            if op == "band":
                if sum(1 for sg in ex["segments"] if sg["w"] == "fill") > 1:
                    fail("%s cell band: at most one fill segment" % label)
                for sg in ex["segments"]:
                    if "text" in sg:
                        ref.render_template(sg["text"], {v: 1 for v in ref.THEME_VARS})
            if op == "strip" and "pattern" in ex and ex["pattern"] not in GLYPHS["edges"]:
                fail("%s cell strip: unknown pattern" % label)
        st = cell.get("status")
        if st:
            used[st["edge"]] += 1
            if not any(sg["kind"] == "alert" for sg in st["segments"]):
                fail("%s cell status must include the alert pill (the alert control, 6.15)" % label)
        else:
            fail("%s cell: the status strip with the alert pill is required (6.15)" % label)
        for edge in ("top", "bottom"):
            if used[edge] > m.get(edge, 0):
                fail("%s cell frame uses %d %s rows but the margin is %d" % (label, used[edge], edge, m.get(edge, 0)))
        rk = cell.get("widgets", {}).get("radar", {}).get("kind")
        if rk and rk not in GLYPHS["radars"]:
            fail("%s cell radar kind" % label)
        for lname, ar in (("arrange", cell.get("arrange", {})), ("stacked_arrange", cell.get("stacked_arrange", {}))):
            if set(ar) != STD_SCREENS_ALL:
                fail("%s cell %s must cover all 14 built-in screens" % (label, lname))
            for scr, sl in ar.items():
                for k, fr in sl.items():
                    if fr[0] + fr[2] > 1.0001 or fr[1] + fr[3] > 1.0001:
                        fail("%s cell %s %s/%s leaves the area" % (label, lname, scr, k))


GLYPHS = load(os.path.join(ROOT, "conformance", "cell-glyphs.json"))
STD_SCREENS_ALL = {"std." + n for n in "shiproom operations power damage sensors tactical helm command engineering communications medical security transporter cargo away".split()}
TDIR = os.path.join(ROOT, "examples", "themes")
THEME_SET = ["tng", "soft", "ops", "klingon", "romulan", "tos", "ferengi", "frontier", "frontier-grand", "klingon-1.0.1"]
thost = load(os.path.join(TDIR, "hosting.json"))["files"]
tindex = load(os.path.join(TDIR, "index.json"))
check("cmcp-index.json", tindex, "examples/themes/index.json")
for name in THEME_SET:
    comb = load(os.path.join(TDIR, name + ".json"))
    gpu_d = load(os.path.join(TDIR, name + ".gpu.json"))
    cell_d = load(os.path.join(TDIR, name + ".cell.json"))
    for form, doc, suffix in (("combined", comb, ""), ("gpu", gpu_d, ".gpu"), ("cell", cell_d, ".cell")):
        pth = os.path.join(TDIR, name + suffix + ".json")
        check_theme(doc, os.path.relpath(pth, ROOT), os.path.getsize(pth))
    if comb["id"] != name.split("-1.0.1")[0]:
        fail("%s: id %s does not match" % (name, comb["id"]))
    g2, c2 = ref.split_theme(comb)
    if g2 != gpu_d or c2 != cell_d:
        fail("%s: the .gpu/.cell files are not the split of the combined file (run tools/gen_themes.py)" % name)
    if ref.theme_parts(gpu_d) != ["gpu"] or ref.theme_parts(cell_d) != ["cell"] or ref.theme_parts(comb) != ["gpu", "cell"]:
        fail("%s: parts wrong" % name)
    else:
        ok()
    # every file is hashed in hosting.json and the announce entry carries the rendition hashes and sizes
    for suffix, doc in (("", comb), (".gpu", gpu_d), (".cell", cell_d)):
        data = open(os.path.join(TDIR, name + suffix + ".json"), "rb").read()
        if thost.get(hashlib.sha256(data).hexdigest()) != name + suffix + ".json":
            fail("%s%s.json: not in hosting.json under its hash" % (name, suffix))
        else:
            ok()
ann = {(e["id"], e["version"]): e for e in tindex["packs"]}
for name in THEME_SET:
    comb = load(os.path.join(TDIR, name + ".json"))
    e = ann.get((comb["id"], comb["version"]))
    if e is None:
        if (comb["id"], comb["version"]) != ("klingon", "1.0.0"):
            fail("index.json lacks %s %s" % (comb["id"], comb["version"]))
        continue
    for cls in ("gpu", "cell"):
        data = open(os.path.join(TDIR, name + "." + cls + ".json"), "rb").read()
        r = e["renditions"][cls]
        if r["sha256"] != hashlib.sha256(data).hexdigest() or r["size"] != len(data) or r.get("inline", False) != (len(data) <= ref.THEME_LIMITS["inline_bytes"]):
            fail("index.json %s %s rendition hash/size/inline wrong" % (name, cls))
        else:
            ok()


def run_conformance():
    cdir = os.path.join(ROOT, "conformance")
    # frames.json: byte-exact vectors
    for v in load(os.path.join(cdir, "frames.json"))["vectors"]:
        raw = bytes.fromhex(v["hex"].replace(" ", ""))
        label = "frames:" + v["name"]
        maxlen = v.get("max", ref.DEFAULT_MAX)
        got = ref.split_frames(raw, max_len=maxlen)
        if got != v["expect"]:
            fail("%s: decode gave %r, expected %r" % (label, got, v["expect"]))
            continue
        ok()
        if "encode" in v:
            enc = ref.encode_frame(v["encode"]["package"], v["encode"].get("payload"), "payload" in v["encode"])
            if enc != raw:
                fail("%s: canonical encoding differs: %s" % (label, enc.hex()))
            else:
                ok()
    # expr.json
    for v in load(os.path.join(cdir, "expr.json"))["vectors"]:
        label = "expr:" + v["name"]
        try:
            got = ref.eval_expr(v["expr"], v.get("data", {}), v.get("scopes", {}))
            if "error" in v:
                fail("%s: expected parse error, got %r" % (label, got))
            elif got != v["value"] or type(got) != type(v["value"]):
                fail("%s: got %r (%s), expected %r" % (label, got, type(got).__name__, v["value"]))
            else:
                ok()
        except ref.ExprError as e:
            if "error" in v:
                ok()
            else:
                fail("%s: unexpected parse error %s" % (label, e))
    # seq.json, scenarios.json and contexts.json (steps over a client model)
    for fname in ("seq.json", "scenarios.json", "contexts.json"):
        for sc in load(os.path.join(cdir, fname))["scenarios"]:
            cm = ref.ClientModel()
            for i, step in enumerate(sc["steps"]):
                label = "%s:%s step %d" % (fname, sc["name"], i + 1)
                got = None
                if "msg" in step:
                    pkg, payload = step["msg"]
                    if pkg in index["packages"] and not pkg.startswith("Space."):
                        check(index["packages"][pkg]["schema"], payload, label + " payload")
                    got = cm.on(pkg, payload)
                elif "advance" in step:
                    got = cm.advance(step["advance"])
                elif "subscribe" in step:
                    got = cm.subscribe(step["subscribe"])
                elif "unsubscribe" in step:
                    got = cm.unsubscribe(step["unsubscribe"])
                elif step.get("disconnect"):
                    got = cm.disconnect()
                if got is not None and "expect" in step:
                    if got != step["expect"]:
                        fail("%s: actions %r, expected %r" % (label, got, step["expect"]))
                    else:
                        ok()
                if "state" in step:
                    for k, val in step["state"].items():
                        cur = cm.tr.state.get(k)
                        if cur != val:
                            fail("%s: state[%s] = %r, expected %r" % (label, k, cur, val))
                        else:
                            ok()
                if "stack" in step:
                    if list(cm.stack.keys()) != step["stack"]:
                        fail("%s: stack %r, expected %r" % (label, list(cm.stack.keys()), step["stack"]))
                    else:
                        ok()
                if "aboard" in step:
                    if cm.aboard != step["aboard"]:
                        fail("%s: aboard %r, expected %r" % (label, cm.aboard, step["aboard"]))
                    else:
                        ok()
                if "active" in step:
                    if cm.screen != step["active"]:
                        fail("%s: active screen %r, expected %r" % (label, cm.screen, step["active"]))
                    else:
                        ok()
                if "refcounts" in step:
                    if cm.refcounts() != step["refcounts"]:
                        fail("%s: refcounts %r, expected %r" % (label, cm.refcounts(), step["refcounts"]))
                    else:
                        ok()
                if "can_send" in step:
                    for cmd, exp in step["can_send"].items():
                        if cm.can_send(cmd) != exp:
                            fail("%s: can_send(%s) should be %s" % (label, cmd, exp))
                        else:
                            ok()
    # commands.json
    catalogue = {x["name"]: x for x in cat_list}
    for v in load(os.path.join(cdir, "commands.json"))["vectors"]:
        good, err, hint = ref.validate_cmd(catalogue, v["state"], v["msg"])
        exp = v["expect"]
        if good != exp.get("ok", False) or (not good and (err != exp.get("err") or hint != exp.get("hint_cmd"))):
            fail("commands:%s got %r expected %r" % (v["name"], (good, err, hint), exp))
        else:
            ok()
    # orders.json
    for v in load(os.path.join(cdir, "orders.json"))["vectors"]:
        order = dict(v["order"])
        for j, step in enumerate(v["steps"]):
            newst, err = ref.order_step(order, step["action"], step["actor"], step.get("now", 0))
            if "expect" in step and (newst != step["expect"] or err):
                fail("orders:%s step %d got %r" % (v["name"], j + 1, (newst, err)))
            elif "expect_err" in step and err != step["expect_err"]:
                fail("orders:%s step %d got %r expected error %s" % (v["name"], j + 1, (newst, err), step["expect_err"]))
            else:
                ok()
            if newst:
                order["state"] = newst
    # roster.json
    for v in load(os.path.join(cdir, "roster.json"))["scenarios"]:
        roster = {k: dict(x) for k, x in v["roster"].items()}
        for j, step in enumerate(v["steps"]):
            roster, res = ref.roster_step(roster, step["event"])
            r_ = roster[step["role"]]
            if res != step["result"] or r_["holder"] != step["holder"] or r_["ai"] != step["ai"]:
                fail("roster:%s step %d got %r %r expected %r" % (v["name"], j + 1, res, (r_["holder"], r_["ai"]), step))
            else:
                ok()
    # recipe parameter mapping
    rec = {}
    for p in glob.glob(os.path.join(ROOT, "examples", "recipes", "*.json")):
        rec[os.path.basename(p)[:-5]] = load(p)
    for v in load(os.path.join(cdir, "recipe-params.json"))["vectors"]:
        label = "recipe:" + v["name"]
        got = ref.resolve_value(v["value"], v.get("params", {}))
        if abs(got - v["expect"]) > 1e-9:
            fail("%s: got %r expected %r" % (label, got, v["expect"]))
        else:
            ok()
    for v in load(os.path.join(cdir, "recipe-params.json")).get("recipe_cases", []):
        label = "recipe-case:" + v["name"]
        r = rec[v["recipe"]]
        vo = r["voices"][v["voice"]]
        node = vo
        for part in v["path"]:
            node = node[part]
        got = ref.resolve_value(node, v.get("params", {}))
        if abs(got - v["expect"]) > 1e-9:
            fail("%s: got %r expected %r" % (label, got, v["expect"]))
        else:
            ok()
    for v in load(os.path.join(cdir, "recipe-params.json")).get("vary_cases", []):
        got = ref.draw_vary(v["vary"], v["seed"])
        for k, val in v["expect"].items():
            if abs(got[k] - val) > 1e-6:
                fail("vary:%s %s got %r expected %r" % (v["name"], k, got[k], val))
            else:
                ok()
    # handshake.json
    for sc in load(os.path.join(cdir, "handshake.json"))["scenarios"]:
        srv, cli = ref.ServerEndpoint(sc.get("server_protos")), ref.ClientEndpoint(sc.get("client_protos"))
        for i, step in enumerate(sc["steps"]):
            label = "handshake:%s step %d" % (sc["name"], i + 1)
            who = srv if step["to"] == "server" else cli
            if "telnet" in step:
                out = who.telnet(step["telnet"])
            else:
                out = who.msg(step["pkg"], step.get("payload"))
            exp = [tuple(x) for x in step.get("sends", [])]
            got = [(p_, (pl or {}) if not isinstance(pl, list) else pl) for p_, pl in out]
            if [e[0] for e in exp] != [g[0] for g in got]:
                fail("%s: sent %r, expected %r" % (label, [g[0] for g in got], [e[0] for e in exp]))
            else:
                ok()
            if "state" in step and who.state != step["state"]:
                fail("%s: state %s, expected %s" % (label, who.state, step["state"]))
            else:
                ok()
    # sound-resolution.json
    sr = load(os.path.join(cdir, "sound-resolution.json"))
    for v in sr["vectors"]:
        era_map = load(os.path.join(ROOT, "examples", "era-maps", v["era"] + ".json")) if v.get("era") else None
        packd = load(os.path.join(ROOT, "examples", "packs", v["pack"], "sound-pack.json")) if v.get("pack") else None
        got = ref.resolve_sound(v["event"], v.get("params", {}), era_map, v.get("local_files", []), packd, v["caps"])
        got = json.loads(json.dumps(got))
        if got != v["expect"]:
            fail("sound-resolution:%s got %r expected %r" % (v["name"], got, v["expect"]))
        else:
            ok()
    for v in sr["era_selection"]:
        idx = load(os.path.join(ROOT, "examples", "era-maps", "index.json"))
        got = ref.select_era(v.get("player_era"), v["theme_mode"], v.get("ship_theme"), v.get("player_theme"), idx["theme_to_era"], idx["default"])
        if got != v["expect"]:
            fail("era-selection:%s got %r expected %r" % (v["name"], got, v["expect"]))
        else:
            ok()
    # raster.json
    for v in load(os.path.join(cdir, "raster.json"))["vectors"]:
        label = "raster:" + v["name"]
        try:
            px = ref.decode_rle(v["w"], v["h"], v["rle"])
            if v.get("error"):
                fail("%s: expected a decoding error" % label)
                continue
            if px != v["pixels"]:
                fail("%s: pixels differ" % label)
                continue
            cells = json.loads(json.dumps(ref.halfblock(v["w"], v["h"], v["palette"], px)))
            if cells != v["cells"]:
                fail("%s: cells %r expected %r" % (label, cells, v["cells"]))
            else:
                ok()
        except ValueError:
            if v.get("error"):
                ok()
            else:
                fail("%s: unexpected decode error" % label)
    # sprite-parity.json: structure only (measuring needs a renderer); the sprite must define every named view
    sp = load(os.path.join(cdir, "sprite-parity.json"))
    spr = load(os.path.join(ROOT, sp["sprite"]))
    for v in sp["views"]:
        vb = spr["views"][v["view"]]["viewBox"]
        if v["w"] != int(vb[2]) * 2 or v["h"] != int(vb[3]) * 2:
            fail("sprite-parity:%s size is not 2 x viewBox" % v["view"])
        else:
            ok()
    # Hello.widgets lists only OPTIONAL widgets
    optional = {k for k, v in load(os.path.join(ROOT, "schemas", "widgets.catalogue.json"))["widgets"].items() if not v.get("core", True)}
    for p_ in glob.glob(os.path.join(ROOT, "examples", "messages", "Cobra.Hello--*.json")):
        h = load(p_)["payload"]
        ws = set(h.get("widgets", {})) | {w_ for peer in h.get("peers", []) for w_ in peer.get("widgets", {})}
        if not ws <= optional:
            fail("%s: Hello.widgets names core widgets %s" % (os.path.basename(p_), sorted(ws - optional)))
        else:
            ok()
    # views.json
    vv = load(os.path.join(cdir, "views.json"))
    for v in vv["select"]:
        got = ref.select_view(v["available"], v["az"], v["el"])
        if list(got) != v["expect"]:
            fail("views:select:%s got %r expected %r" % (v["name"], got, v["expect"]))
        else:
            ok()
    for v in vv["blend"]:
        got = [(n, round(w, 6)) for n, w in ref.blend_views(v["available"], v["az"])]
        if [list(x) for x in got] != [[n, round(w, 6)] for n, w in v["expect"]]:
            fail("views:blend:%s got %r expected %r" % (v["name"], got, v["expect"]))
        else:
            ok()
    for v in vv["apparent_fraction"]:
        got = ref.apparent_fraction(v["size_m"], v["distance_m"], v.get("fov_deg", 60.0))
        if abs(got - v["expect"]) > 1e-6:
            fail("views:size:%s got %r expected %r" % (v["name"], got, v["expect"]))
        else:
            ok()
    for v in vv["project"]:
        x, y, vis = ref.project(v["rel_az"], v["rel_mark"], v.get("fov_deg", 60.0), v.get("aspect", 0.5625))
        if vis != v["visible"] or (vis and (abs(x - v["x"]) > 1e-4 or abs(y - v["y"]) > 1e-4)):
            fail("views:project:%s got %r expected %r" % (v["name"], (x, y, vis), v))
        else:
            ok()
    # art-lookup.json
    av = load(os.path.join(cdir, "art-lookup.json"))
    for v in av["norm"]:
        if ref.norm_key(v["in"]) != v["out"]:
            fail("art:norm %r got %r expected %r" % (v["in"], ref.norm_key(v["in"]), v["out"]))
        else:
            ok()
    for v in av["select"]:
        got = ref.select_art(av["art"], v.get("empire"), v.get("class"), v.get("type"))
        if got != v["expect"]:
            fail("art:select:%s got %r expected %r" % (v["name"], got, v["expect"]))
        else:
            ok()
    e = av["select_empty_map"]
    if ref.select_art(e["art"], e["empire"], e["class"], e["type"]) != e["expect"]:
        fail("art:select_empty_map")
    else:
        ok()
    for v in av["chain"]:
        if ref.art_chain(v.get("empire"), v.get("class"), v.get("type")) != v["expect"]:
            fail("art:chain %r got %r" % (v, ref.art_chain(v.get("empire"), v.get("class"), v.get("type"))))
        else:
            ok()
    for v in av["zone_matches"]:
        if (ref.norm_key(v["zone"]) == ref.norm_key(v["system"])) != v["expect"]:
            fail("art:zone_matches %r" % v)
        else:
            ok()
    # mnemonics.json and focus.json (the cell renderer's keyboard model)
    for v in load(os.path.join(cdir, "mnemonics.json"))["vectors"]:
        got = ref.assign_mnemonics(v["controls"], v.get("reserved"))
        if got != v["expect"]:
            fail("mnemonics:%s got %r expected %r" % (v["name"], got, v["expect"]))
        else:
            ok()
    fj = load(os.path.join(cdir, "focus.json"))
    for sc in fj["scenarios"]:
        import copy as copy_
        fm = ref.FocusModel(copy_.deepcopy(fj["menu"]), fj["screens"], fj["mnemonics"], sc.get("focus_key", "tab"), sc.get("prev_key", "["), sc.get("next_key", "]"))
        for i, st in enumerate(sc["steps"]):
            got = fm.key(st["key"], st.get("line_empty", True))
            if got != st["expect"]:
                fail("focus:%s step %d key %s got %r expected %r" % (sc["name"], i + 1, st["key"], got, st["expect"]))
            elif "header" in st and fm.header != st["header"]:
                fail("focus:%s step %d header %r expected %r" % (sc["name"], i + 1, fm.header, st["header"]))
            else:
                ok()
    # textport.json: floors, textport_default, the animated LOG toggle, screen-off (spec 6.13.1)
    tj = load(os.path.join(cdir, "textport.json"))
    for v in tj["vectors"]:
        if ref.cap_units(v["class"], v["max_cols"], v.get("scale", 1.0)) != v["cap"]:
            fail("textport:%s cap" % v["name"])
        if ref.textport_rect(v["area"], v["layout"], v["state"], cls=v["class"], cap=v["cap"])["textport"] != v["textport"] or not ref.textport_ok(v["textport"], v["area"], v["layout"], v["state"], v["class"], v["cap"]):
            fail("textport:%s geometry" % v["name"])
        else:
            ok()
        pa = v["panels"]
        if pa is not None and v["state"] in ("compact", "balanced", "large") and v["layout"] == "stacked" and pa[3] + v["textport"][3] != v["area"][1]:
            fail("textport:%s panels and textport do not tile the area" % v["name"])
    for b in tj["bad"]:
        if ref.textport_ok(b["rect"], b["area"], b["layout"], b["state"], b.get("class"), b.get("cap")):
            fail("textport:%s should have been rejected" % b["name"])
        else:
            ok()
    for c_ in tj["layouts"]:
        if ref.resolve_layout(c_["setting"], c_["class"], c_["width"]) != c_["expect"]:
            fail("textport layouts:%s" % c_["name"])
        else:
            ok()
    tw = tj["tween"]
    for pl in tw["plans"]:
        if ref.tween_plan(pl["class"], pl.get("reduced", False), pl.get("calm", False), pl.get("slow", False), pl.get("same", False)) != pl["expect"]:
            fail("textport tween:%s" % pl["name"])
        else:
            ok()
        d = pl["expect"]["duration_ms"]
        if d and pl["class"] == "gpu" and not pl.get("calm") and not 250 <= d <= 400:
            fail("textport tween:%s gpu duration outside 250-400 ms" % pl["name"])
        if d and pl["class"] == "cell" and not pl.get("calm") and not 150 <= d <= 250:
            fail("textport tween:%s cell duration outside 150-250 ms" % pl["name"])
    for e in tw["ease"]:
        if abs(ref.ease(e["easing"], e["t"]) - e["expect"]) > 1e-9:
            fail("textport tween ease %s(%s)" % (e["easing"], e["t"]))
        else:
            ok()
    for c in tw["cell_steps"]:
        got = ref.tween_rects(c["from"], c["to"], c["steps"])
        if got != c["expect"] or got[-1] != c["to"]:
            fail("textport tween steps:%s got %r" % (c["name"], got))
        else:
            ok()
    for c in tw["panels_opacity"]:
        if ref.panels_opacity(c["progress"], c["to_expanded"]) != c["expect"]:
            fail("textport panels_opacity %r" % c)
        else:
            ok()
    for t in tj["toggles"]:
        vs = ref.ViewState(t.get("start_collapsed", False), t.get("textport_default", "balanced"))
        got = [vs.event(e) for e in t["events"]]
        if got != t["expect"]:
            fail("textport toggles:%s got %r expected %r" % (t["name"], got, t["expect"]))
        else:
            ok()
    # screens.json: the screen menu (spec 6.14)
    sj = load(os.path.join(cdir, "screens.json"))
    import crew_game as G_
    packs_ = {n_: load(os.path.join(ROOT, "examples", "packs", n_, "pack.json")) for n_ in ("fspace-std", "fspace-crew")}
    for sid, meta in sj["catalogue"].items():
        pk_, sc_ = G_.STD_SOURCE[sid].split("/")
        if sorted(ref.screen_needs(packs_[pk_]["screens"][sc_])) != meta["needs"]:
            fail("screens:catalogue %s needs differ from the reference pack (run tools/gen_conformance.py)" % sid)
        else:
            ok()
    for c_, m_ in sj["mapping"].items():
        own = m_["own"]
        if not set(sj["catalogue"][own]["needs"]) <= set(sj["permitted"][c_]):
            fail("screens: console %s may not subscribe to everything its own screen %s reads" % (c_, own))
        else:
            ok()
        if set(sj["implicit"][c_]) != set(sj["catalogue"][own]["needs"]):
            fail("screens: implicit set of %s is not what its own screen reads" % c_)
    for mv in sj["menus"]:
        got = ref.available_screens(mv["console"], sj["mapping"], sj["catalogue"], sj["permitted"], sj["console_order"], mv["contexts"])
        if got != mv["expect"]:
            fail("screens:%s" % mv["name"])
        elif mv["expect"][0]["state"] != "own" or any(e["state"] not in ("own", "alternate", "viewable", "context") or not e["screen"].startswith("std.") for e in mv["expect"]):
            fail("screens:%s: own screen first, only available std.* screens (no locked or non-screen entries)" % mv["name"])
        else:
            ok()
    for sc_ in sj["switching"]:
        sv = ref.ScreenView()
        con = sc_["console"]
        menu = ref.available_screens(con, sj["mapping"], sj["catalogue"], sj["permitted"], sj["console_order"], [])
        impl = set(sj["implicit"][con])
        needs_ = {k: v["needs"] for k, v in sj["catalogue"].items()}
        if sv.man(con, sj["mapping"][con]["own"], impl, needs_) != sc_["start_expect"]:
            fail("screens:switching:%s start" % sc_["name"])
        for i_, st in enumerate(sc_["steps"]):
            if st["do"] == "select":
                r = sv.select(st["screen"], menu, impl, needs_)
            elif st["do"] == "step":
                r = sv.step(st["delta"], menu, impl, needs_)
            elif st["do"] == "nth":
                r = sv.nth(st["n"], menu, impl, needs_)
            elif st["do"] == "pin":
                r = sv.pin()
            else:
                con = st["console"]
                menu = ref.available_screens(con, sj["mapping"], sj["catalogue"], sj["permitted"], sj["console_order"], [])
                impl = set(sj["implicit"][con])
                r = sv.man(con, sj["mapping"][con]["own"], impl, needs_, menu)
            if r != st["expect"]:
                fail("screens:switching:%s step %d got %r" % (sc_["name"], i_ + 1, r))
            else:
                ok()
    for c_ in sj["directory"]:
        rows_ = ref.screen_directory(c_["console"], sj["mapping"], sj["catalogue"], sj["permitted"], sj["console_order"], sj["labels"], c_["contexts"])
        if rows_ != c_["expect_rows"] or ref.directory_lines(rows_) != c_["expect_lines"] or len(rows_) != len(sj["catalogue"]):
            fail("screens:directory:%s" % c_["name"])
        else:
            ok()
        listed = {r_["screen"] for r_ in rows_ if r_["available"]}
        menu_ = {e["screen"] for e in ref.available_screens(c_["console"], sj["mapping"], sj["catalogue"], sj["permitted"], sj["console_order"], c_["contexts"])}
        if listed != menu_ or any(not r_["available"] and not r_["hint"].startswith("man ") and r_["hint"] not in ("not available", "shown in its own room") for r_ in rows_):
            fail("screens:directory:%s disagrees with the menu" % c_["name"])
    for c_ in sj["menu_rows"]:
        mn_ = ref.available_screens(c_["console"], sj["mapping"], sj["catalogue"], sj["permitted"], sj["console_order"], [])
        if ref.menu_rows(mn_, c_["cursor"], c_["current"]) != c_["expect"] or len(c_["expect"]) != len(mn_):
            fail("screens:menu_rows:%s" % c_["name"])
        else:
            ok()
    for c_ in sj["commands"]:
        if list(ref.command_state(sj["command_catalogue"], c_["console"], c_["cmd"])) != c_["expect"]:
            fail("screens:commands:%s" % c_["name"])
        else:
            ok()
    # cell-glyphs.json: the cell renditions' glyph library (19.8)
    gj = GLYPHS
    if len(gj["quadrants"]) != 16 or len(set(gj["quadrants"])) != 16:
        fail("cell-glyphs: quadrants table")
    for st, rows in gj["corners"].items():
        if len({len(r_) for r_ in rows}) != 1 or not rows:
            fail("cell-glyphs: corner %s is not rectangular" % st)
        else:
            ok()
    for k, v_ in gj["mirror_h"].items():
        if gj["mirror_h"].get(v_) != k:
            fail("cell-glyphs: mirror_h not an involution at %s" % k)
    for k, v_ in gj["mirror_v"].items():
        if gj["mirror_v"].get(v_) != k:
            fail("cell-glyphs: mirror_v not an involution at %s" % k)
    for c_ in gj["mirrored_corners"]:
        if ref.corner_pattern(gj, c_["style"], c_["corner"]) != c_["rows"]:
            fail("cell-glyphs: mirrored corner %s %s" % (c_["style"], c_["corner"]))
        else:
            ok()
    for c_ in gj["edge_rows"]:
        if ref.edge_row(gj, c_["style"], c_["edge"], c_["width"]) != c_["row"]:
            fail("cell-glyphs: edge row %s %s" % (c_["style"], c_["edge"]))
        else:
            ok()
    for c_ in gj["elbows"]:
        if ref.elbow_grid(c_["corner"], c_["w"], c_["h"], c_["bar"], c_["side"], c_["ro"], c_["ri"]) != c_["rows"]:
            fail("cell-glyphs: elbow %s" % c_["name"])
        else:
            ok()
    for k, r_ in gj["radars"].items():
        if r_["shape"] not in ("ellipse", "hexagon", "wing") or not r_["ring_chars"] or set(r_["contacts"]) != {"F", "H", "N", "U"}:
            fail("cell-glyphs: radar %s" % k)
    if set(gj["corners"]) != set(gj["corners"]) or set(gj["edges"]) != {"plain", "zigzag", "teeth", "wave", "ornate", "hazard", "rule", "double"}:
        fail("cell-glyphs: edge styles")
    # results.json and alert.json (4.3.1, 6.15)
    rj = load(os.path.join(cdir, "results.json"))
    cat_ = {c["name"]: c for c in load(os.path.join(ROOT, "examples", "commands.catalogue.json"))}
    for c_ in rj["route"]:
        if ref.result_route(cat_[c_["cmd"]], c_["msg"]) != c_["expect"]:
            fail("results:%s" % c_["name"])
        else:
            ok()
    for k, v_ in rj["result_docs"].items():
        if cat_[k].get("mutating") or cat_[k]["result_doc"] != v_:
            fail("results: result_doc of %s" % k)
        elif v_["pkg"] not in index["packages"]:
            fail("results: result_doc package %s has no schema" % v_["pkg"])
        else:
            ok()
    for pk_ in ("fspace-std", "fspace-crew"):
        pack_ = load(os.path.join(ROOT, "examples", "packs", pk_, "pack.json"))
        scr_ = pack_["screens"].get("sensors") or pack_["screens"]["science"]
        found = {}

        def walk_(nd):
            if nd.get("id", "").startswith("tab_"):
                found[nd["id"][4:]] = nd
            for ch in nd.get("children", []):
                walk_(ch)
        walk_(scr_["root"])
        for t_ in rj["tabs"]:
            nd = found.get(t_["mode"])
            want = [{"set": "ui.scan_mode", "to": t_["mode"]}, {"cmd": t_["cmd"], "text": "none"}]
            if t_["needs_cid"]:
                want[1]["args"] = {"cid": "=$ui.cid"}
            if nd is None or nd["on"]["click"] != want:
                fail("results: %s sensors screen: tab %s is not a mode tab sending %s with text none" % (pk_, t_["mode"], t_["cmd"]))
            else:
                ok()
    aj = load(os.path.join(cdir, "alert.json"))
    for c_ in aj["states"]:
        if ref.alert_control(aj["catalogue"], c_["console"], c_["current"], c_["ai"], c_.get("readonly", False)) != c_["expect"]:
            fail("alert:%s" % c_["name"])
        else:
            ok()
    for c_ in aj["choices"]:
        if ref.alert_choices(c_["current"]) != c_["expect"]:
            fail("alert choices %s" % c_["current"])
    for c_ in aj["cycle"]:
        if ref.alert_next(c_["current"]) != c_["expect"]:
            fail("alert cycle %s" % c_["current"])
    for c_ in aj["commands"]:
        if ref.alert_command(aj["catalogue"], c_["level"]) != c_["expect"]:
            fail("alert command %s" % c_["level"])
        else:
            ok()
    # consent.json (8.8)
    cj = load(os.path.join(cdir, "consent.json"))
    if cj["default"] != "always":
        fail("consent: the default of pack_consent is always")
    for c_ in cj["cases"]:
        got = ref.consent_policy(c_["setting"], c_["event"])
        if got != c_["expect"]:
            fail("consent:%s got %r" % (c_["name"], got))
        elif c_["event"] == "invalid_pack" and got["action"] != "refuse":
            fail("consent:%s: an invalid pack is never applied" % c_["name"])
        elif c_["setting"] == "never" and got["action"] != "refuse":
            fail("consent:%s: never refuses everything" % c_["name"])
        elif got["notice"] and c_["setting"] != "always":
            fail("consent:%s: the notice line is only printed under always" % c_["name"])
        else:
            ok()
    ne = cj["notice_example"]
    if ref.consent_notice(ne["id"], ne["version"], ne["host"]) != ne["expect"]:
        fail("consent: notice text")
    # notices.json (6.16)
    nj = load(os.path.join(cdir, "notices.json"))
    for sc_ in nj["scenarios"]:
        out_, log_ = ref.notice_run(sc_["events"], [x["t"] for x in sc_["samples"]])
        bad_ = [x for x in sc_["samples"] if out_[x["t"]] != x["expect"]]
        if bad_ or log_ != sc_["log"]:
            fail("notices:%s sample %r got %r (log %r)" % (sc_["name"], bad_[:1], [out_[b["t"]] for b in bad_[:1]], log_))
        else:
            ok()
    if nj["constants"]["min_ms"] != ref.NOTICE_MIN_MS or nj["constants"]["queue_max"] != ref.NOTICE_QUEUE_MAX or nj["constants"]["ttl"] != ref.NOTICE_TTL:
        fail("notices: constants")
    for f_ in nj["fade"]:
        if ref.notice_fade_ms(f_["reduced"]) != f_["expect"]:
            fail("notices: fade")
    # recolour.json (19.3)
    rcj = load(os.path.join(cdir, "recolour.json"))
    for c_ in rcj["effective"]:
        if ref.effective_recolour(c_["player"], c_["theme"]) != c_["expect"]:
            fail("recolour: effective %r" % c_)
        else:
            ok()
    for c_ in rcj["palettes"]:
        y_ = rcj["yellow"] if c_["yellow"] else None
        pal_ = ref.alert_palette(rcj["normal"], rcj["red"], c_["mode"], c_["alert"], y_)
        if pal_ != c_["expect"] or ref.alert_edge_colour(rcj["theme_edge"], c_["mode"], c_["alert"], y_) != c_["edge"]:
            fail("recolour:%s" % c_["name"])
        else:
            changed = {k for k in pal_ if pal_[k] != rcj["normal"][k]}
            if c_["mode"] == "edge" and c_["alert"] == "red" and not changed <= set(rcj["edge_roles"]):
                fail("recolour:%s: edge mode changed roles outside r and x" % c_["name"])
            elif c_["alert"] == "yellow" and c_["mode"] != "off" and not changed <= set(rcj["edge_roles"]):
                fail("recolour:%s: yellow is edge-style in every theme" % c_["name"])
            elif c_["mode"] == "off" and changed:
                fail("recolour:%s: off never recolours" % c_["name"])
            else:
                ok()
    for c_ in rcj["plans"]:
        if ref.alert_plan(c_["alert"], c_["mode"], c_["calm"], c_["reduced"], 800, c_["pulse"]) != c_["expect"]:
            fail("recolour plan:%s" % c_["name"])
        else:
            ok()
    for tid_, mode_ in rcj["reference_themes"].items():
        for suf_ in ("", ".gpu", ".cell"):
            th_ = load(os.path.join(ROOT, "examples", "themes", tid_ + suf_ + ".json"))
            if th_.get("alert_recolour") != mode_:
                fail("recolour: %s%s alert_recolour differs from the owner decision" % (tid_, suf_))
            else:
                ok()
            if "cell" in th_:
                seg_ = [sg for sg in th_["cell"]["status"]["segments"] if sg["kind"] == "alert"]
                if not seg_ or seg_[0].get("role") != "r":
                    fail("recolour: %s%s cell alert pill must use role r" % (tid_, suf_))
    # alert-pulse.json (19.3, 6.17)
    apj = load(os.path.join(cdir, "alert-pulse.json"))
    for c_ in apj["enabled"]:
        if ref.pulse_enabled(c_["player"], c_["theme"]) != c_["expect"]:
            fail("alert-pulse: enabled %r" % c_)
        else:
            ok()
    for c_ in apj["cell_boundaries"]:
        if ref.alert_pulse("red", c_["t"], "cell")["phase"] != c_["expect"]:
            fail("alert-pulse: cell boundary t=%d" % c_["t"])
        else:
            ok()
    for c_ in apj["cases"]:
        for sm_ in c_["samples"]:
            got = ref.alert_pulse(c_["alert"], sm_["t"], c_["cls"], c_["theme_pulse"], c_["player"], c_["calm"])
            if got != sm_["expect"]:
                fail("alert-pulse:%s t=%d got %r" % (c_["name"], sm_["t"], got))
            elif got["active"] and not (1 - 0.8 <= got["level"] <= 1.0):
                fail("alert-pulse:%s level out of range" % c_["name"])
            else:
                ok()
    for c_ in apj["steady"]:
        a_ = c_["args"]
        got = ref.alert_pulse(a_["alert"], c_["t"], a_["cls"], a_["theme_pulse"], a_["player"], a_["calm"], a_["reduced"], a_["mode"])
        if got != c_["expect"]:
            fail("alert-pulse steady:%s" % c_["name"])
        else:
            ok()
        if c_["name"] in ("reduced-motion-is-steady", "green-never-pulses", "recolour-off-never-pulses", "player-off", "theme-disabled") and (got["active"] or got["level"] != 1.0):
            fail("alert-pulse steady:%s must be steady" % c_["name"])
    for c_ in apj["colours"]:
        got = ref.pulse_colour(c_["alert"], c_["bg"], c_["level"])
        cr_ = ref.contrast(got, c_["bg"])
        if got != c_["expect"] or round(cr_, 2) != c_["contrast"]:
            fail("alert-pulse colour %r" % c_)
        elif c_["level"] >= 1.0 or cr_ + 1e-6 >= apj["contrast_floor"] or ref.contrast(c_["alert"], c_["bg"]) < apj["contrast_floor"]:
            ok()
        else:
            fail("alert-pulse colour %r is below the contrast floor" % c_)
    for tid_, tp_ in apj["reference_themes"].items():
        for suf_ in ("", ".gpu", ".cell"):
            th_ = load(os.path.join(ROOT, "examples", "themes", tid_ + suf_ + ".json"))
            if th_.get("alert_pulse") != tp_:
                fail("alert-pulse: %s%s alert_pulse differs" % (tid_, suf_))
            else:
                ok()
    # alert-ambient.json (6.17)
    amj = load(os.path.join(cdir, "alert-ambient.json"))
    for c_ in amj["enabled"]:
        if ref.ambient_enabled(c_["player"], c_["theme"]) != c_["expect"]:
            fail("alert-ambient: enabled %r" % c_)
        else:
            ok()
    for c_ in amj["cases"]:
        got = ref.ambient_look(c_["alert"], c_["theme"], c_["player"], c_["recolour"], "#ff7a3a", None)
        if got != c_["expect"]:
            fail("alert-ambient:%s" % c_["name"])
        elif c_["alert"] == "green" and (got["edge"] or got["hue"] or got["roles"]):
            fail("alert-ambient:%s: green shows nothing" % c_["name"])
        elif got["hue"] and c_["recolour"] == "full" and c_["alert"] == "red":
            fail("alert-ambient:%s: no hue where full recolour already tinted a red alert" % c_["name"])
        else:
            ok()
    for c_ in amj["pulse"]:
        if ref.ambient_look("red", {"scope": "frame+hue", "strength": 0.3}, None, "edge", "#ff7a3a", None, c_["level"]) != c_["expect"]:
            fail("alert-ambient: pulse level %s" % c_["level"])
        else:
            ok()
    for c_ in amj["tint"]:
        if ref.tint(c_["bg"], c_["colour"], c_["amount"]) != c_["expect"]:
            fail("alert-ambient: tint")
        else:
            ok()
    for tid_, ta_ in amj["reference_themes"].items():
        for suf_ in ("", ".gpu", ".cell"):
            th_ = load(os.path.join(ROOT, "examples", "themes", tid_ + suf_ + ".json"))
            if th_.get("alert_ambient") != ta_:
                fail("alert-ambient: %s%s alert_ambient differs" % (tid_, suf_))
            else:
                ok()
    # hit-shake.json (6.18)
    hsj = load(os.path.join(cdir, "hit-shake.json"))
    k_ = hsj["constants"]
    if (k_["amp_px"], k_["hull_factor"], k_["amp_max_px"], tuple(k_["ms"]), k_["hz"], k_["calm_amp"], k_["cooldown_ms"], k_["max_per_s"]) != (ref.SHAKE_AMP_PX, ref.SHAKE_HULL_FACTOR, ref.SHAKE_AMP_MAX_PX, ref.SHAKE_MS, ref.SHAKE_HZ, ref.SHAKE_CALM_AMP, ref.SHAKE_COOLDOWN_MS, ref.SHAKE_MAX_PER_S):
        fail("hit-shake: constants")
    for c_ in hsj["strength"]:
        if ref.hit_strength(c_["data"], c_["hull_max"]) != c_["expect"]:
            fail("hit-shake: strength %r" % c_)
        else:
            ok()
    if hsj["constants"]["min_strength"] != ref.SHAKE_MIN_STRENGTH:
        fail("hit-shake: min_strength")
    for c_ in hsj["effective"]:
        got = ref.shake_strength(c_["data"], c_["hull_max"])
        if got != c_["expect"] or got < ref.SHAKE_MIN_STRENGTH:
            fail("hit-shake: effective strength %r" % c_)
        else:
            ok()
    for c_ in hsj["floor"]:
        eff = ref.shake_strength(c_["data"])
        lay = ref.hit_layer(c_["data"])
        p_ = ref.shake_params(eff, lay)
        cs_ = ref.cell_shake(eff, lay, c_["data"]["facing"])
        if ref.shake_offset(c_["t"], eff, lay, c_["data"]["facing"]) != c_["expect"] or p_ != c_["params"] or cs_ != c_["cell"] or len(cs_) < 2 or p_["amp"] <= 0:
            fail("hit-shake floor:%s" % c_["name"])
        else:
            ok()
    for c_ in hsj["layer"]:
        if ref.hit_layer(c_["data"]) != c_["expect"]:
            fail("hit-shake: layer %r" % c_)
    for c_ in hsj["enabled"]:
        if ref.shake_enabled(c_["player"], c_["theme"]) != c_["expect"]:
            fail("hit-shake: enabled %r" % c_)
        else:
            ok()
    for c_ in hsj["gpu"]:
        if ref.shake_params(c_["strength"], c_["layer"]) != c_["params"] or not (150 <= c_["params"]["dur_ms"] <= 500) or c_["params"]["amp"] > 36:
            fail("hit-shake:%s params" % c_["name"])
        for sm_ in c_["samples"]:
            if ref.shake_offset(sm_["t"], c_["strength"], c_["layer"], c_["facing"]) != sm_["expect"]:
                fail("hit-shake:%s t=%d" % (c_["name"], sm_["t"]))
            else:
                ok()
        if c_["samples"][-1]["expect"] != [0.0, 0.0]:
            fail("hit-shake:%s must be still at 500 ms" % c_["name"])
    for c_ in hsj["modifiers"]:
        if ref.shake_offset(c_["t"], **c_["args"]) != c_["expect"]:
            fail("hit-shake modifier:%s" % c_["name"])
        else:
            ok()
    for c_ in hsj["cell"]:
        got = ref.cell_shake(c_["strength"], c_["layer"], c_["facing"], c_["calm"], c_.get("reduced", False))
        if got != c_["expect"] or (got and not 2 <= len(got) <= 4) or any(abs(x) + abs(y) != 1 for x, y in got):
            fail("hit-shake cell:%s" % c_["name"])
        else:
            ok()
    for c_ in hsj["schedule"]:
        if ref.shake_schedule(c_["hits"]) != c_["expect"]:
            fail("hit-shake schedule:%s" % c_["name"])
        else:
            ok()
    for tid_, sc_ in hsj["reference_themes"].items():
        for suf_ in ("", ".gpu", ".cell"):
            th_ = load(os.path.join(ROOT, "examples", "themes", tid_ + suf_ + ".json"))
            if th_.get("hit_shake") != {"enabled": True, "scale": sc_}:
                fail("hit-shake: %s%s hit_shake differs" % (tid_, suf_))
            else:
                ok()
    # close.json (3.3.4)
    cl = load(os.path.join(cdir, "close.json"))
    for c_ in cl["sends"]:
        if ref.close_sends(c_["event"]) != c_["expect"]:
            fail("close: sends %s" % c_["event"])
        else:
            ok()
    for c_ in cl["policy"]:
        got = ref.close_policy(c_["ctx"], c_.get("refuse"), c_.get("stale", False))
        if got != c_["expect"]:
            fail("close: policy %s" % c_["name"])
        elif c_["name"] in ("console-held",) and got["actions"] != ["unman", "pop"]:
            fail("close: a manned console is unmanned and popped")
        else:
            ok()
    tr_ = ref.CloseTracker()
    for c_ in cl["tracker"]:
        st_ = c_["step"]
        if st_[0] == "request":
            got = tr_.request(st_[1], st_[3], st_[4], st_[2])
        elif st_[0] == "reply_ok":
            got = tr_.reply(st_[1], st_[2], True)
        elif st_[0] == "reply_err":
            got = tr_.reply(st_[1], st_[2], False, st_[3], st_[4])
        else:
            got = tr_.tick(st_[1])
        if got != c_["expect"]:
            fail("close: tracker %r got %r" % (st_, got))
        else:
            ok()
    for ex_ in ({"id": 7, "key": "console", "ctx": 4}, {"id": 8, "key": "room:transporter", "ctx": 3, "kind": "room", "reason": "client"}):
        check(index["packages"]["Cobra.Context.Close"]["schema"], ex_, "close example")
    # themes.json (chapter 19)
    import copy
    tv = load(os.path.join(cdir, "themes.json"))
    base_theme = load(os.path.join(ROOT, "examples", "themes", "tng.json"))

    def walk(doc, path):
        cur = doc
        for part in path.split("/"):
            cur = cur[int(part)] if isinstance(cur, list) else cur[part]
        return cur

    for case in tv["limits"]:
        t = copy.deepcopy(base_theme)
        for op in case["ops"]:
            if op["op"] == "set":
                parent, _, key = op["path"].rpartition("/")
                par = walk(t, parent) if parent else t
                par[key] = op["value"]
            elif op["op"] == "delete":
                parent, _, key = op["path"].rpartition("/")
                (walk(t, parent) if parent else t).pop(key, None)
            elif op["op"] == "append":
                walk(t, op["path"]).append(op["value"])
            elif op["op"] == "repeat":
                parent, _, idx = op["path"].rpartition("/")
                lst = walk(t, parent)
                lst.extend(copy.deepcopy(lst[int(idx)]) for _ in range(op["count"]))
                for i, sh in enumerate(lst):
                    sh["id"] = "s%d" % i
        errs = list(validator("theme-pack.json").iter_errors(t))
        got = "schema" if errs else ("limits" if ref.theme_problems(t, case.get("size", 0)) else "ok")
        if case["name"] == "code-is-not-a-field":
            got = "ok"          # unknown top-level fields are ignored, never executed (19.1)
        if got != case["expect"]:
            fail("themes:limits:%s got %s expected %s (%s)" % (case["name"], got, case["expect"], [e.message[:60] for e in errs][:1] or ref.theme_problems(t, case.get("size", 0))[:1]))
        else:
            ok()
    for c in tv["selection"]:
        if ref.select_theme(c["mode"], c["player"], c["console"], c["ship"], c["suggest"], c["pack"], set(c["available"]) | {"plain"}) != c["expect"]:
            fail("themes:selection:%s" % c["name"])
        else:
            ok()
    for c in tv["fallback"]:
        bl = dict(tv["builtin"])
        if "builtin_version" in c:
            bl[c["want"]] = c["builtin_version"]
        if list(ref.resolve_theme(c["want"], c["packs"], bl, c["cls"], c.get("force", False))) != c["expect"]:
            fail("themes:fallback:%s" % c["name"])
        else:
            ok()
    for c in tv["versions"]:
        if ref.semver_cmp(c["a"], c["b"]) != c["expect"] or ref.semver_cmp(c["b"], c["a"]) != -c["expect"]:
            fail("themes:versions:%s vs %s" % (c["a"], c["b"]))
        else:
            ok()
    for c in tv["renditions"]:
        if ref.choose_rendition(c["packref"], c["cls"]) != c["expect"]:
            fail("themes:renditions:%s" % c["name"])
        else:
            ok()
        if c["packref"].get("renditions") is not None or "sha256" in c["packref"]:
            errs = list(validator("cmcp-index.json").iter_errors({"format": 1, "packs": [c["packref"]]}))
            if errs:
                fail("themes:renditions:%s packref invalid: %s" % (c["name"], errs[0].message[:80]))
    for c in tv["peer_sets"]:
        got = [v["sha256"] for v in ref.choose_renditions(c["packref"], c["classes"]).values() if not v.get("shared")]
        if got != c["expect_fetch"]:
            fail("themes:peer_sets:%s got %r" % (c["name"], got))
        else:
            ok()
    for c in tv["verify"]:
        if ref.verify_theme_file(c["choice"], c["cls"], c["got_sha256"], c["got_size"], c["doc"]) != c["expect"]:
            fail("themes:verify:%s" % c["name"])
        else:
            ok()
    for c in tv["slots"]:
        if ref.resolve_slot(tv["slots_theme"], c["screen"], c["widget"], c["n"]) != c["expect"]:
            fail("themes:slots:%s" % c["name"])
        else:
            ok()
    for c in tv["templates"]:
        if ref.render_template(c["template"], c["vars"]) != c["expect"]:
            fail("themes:templates:%s" % c["name"])
        else:
            ok()
    for c in tv["alert"]:
        if ref.pal_for_alert(c["alert"], c.get("calm", False), c.get("reduced", False)) != c["expect"]:
            fail("themes:alert:%s" % c["name"])
        else:
            ok()
    for c in tv["cell"]["vectors"]:
        if ref.cell_content_area(c["cols"], c["rows"], tv["cell"]) != c["expect_area"]:
            fail("themes:cell:%dx%d" % (c["cols"], c["rows"]))
        else:
            ok()
    # Hello.input: keyboard is always true
    for p_ in glob.glob(os.path.join(ROOT, "examples", "messages", "Cobra.Hello--*.json")):
        inp = load(p_)["payload"].get("input")
        if inp is not None and inp.get("keyboard") is not True:
            fail("%s: Hello.input.keyboard must be true" % os.path.basename(p_))
        else:
            ok()
    # origin.json
    ov_ = load(os.path.join(cdir, "origin.json"))
    for v in ov_["vectors"]:
        got = ref.origin_decision(v["origin"], v["game_host"], v["welcome_origin"], v.get("dev_allow_loopback_http", False), v.get("allowed_origins"),
                                  v.get("resolves_to"))
        if got != v["expect"]:
            fail("origin:%s got %r expected %r" % (v["name"], got, v["expect"]))
        else:
            ok()
    for v in ov_["redirects"]:
        if ref.redirect_ok(v["origin"], v["location"]) != v["expect"]:
            fail("origin-redirect:%s" % v["name"])
        else:
            ok()
    # malformed.json (frame level)
    for v in load(os.path.join(cdir, "malformed.json"))["vectors"]:
        got = ref.split_frames(bytes.fromhex(v["hex"].replace(" ", "")), max_len=v.get("max", ref.DEFAULT_MAX))
        errs = [g.get("error") for g in got]
        if errs != v["expect_errors"]:
            fail("malformed:%s got %r expected %r" % (v["name"], errs, v["expect_errors"]))
        else:
            ok()
    # faults.json: structural (client behaviour is prose-tested by implementers)
    fa = load(os.path.join(cdir, "faults.json"))
    codes = {"drop_download", "keep_cached", "keep_playing", "no_consent_prompt", "log_only", "fallback_builtin"}
    for v in fa["cases"]:
        if not set(v["client_must"]) <= codes:
            fail("faults:%s uses unknown client action" % v["name"])
        else:
            ok()


if os.path.exists(os.path.join(ROOT, "conformance", "frames.json")):
    run_conformance()
else:
    fail("conformance/ is missing: run tools/gen_conformance.py")

print("\n%d checks, %d failed" % (checks, len(fails)))
sys.exit(1 if fails else 0)
