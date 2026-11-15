"""Cell renditions of the reference themes (spec 19.8) and the generated per-screen arrangements for all fourteen built-in screens.
Used by tools/gen_themes.py. Everything is data: ops from the cell vocabulary (strip/band/elbow/corner/rule/rivets/text), status pills,
nav items from the real screen menu, widget characters, radar and button styles, arrangement fractions."""
import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import crew_game as G  # noqa: E402

ROOT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..")
_PACKS = {n: json.load(open(os.path.join(ROOT, "examples", "packs", n, "pack.json"))) for n in ("fspace-std", "fspace-crew")}
SKIP = {"label", "button", "toggle", "textport", "lights"}
CLASS = {"viewscreen": "picture", "portrait": "picture", "radar": "plot", "scope": "plot", "sector-map": "plot", "schematic": "plot", "pad-diagram": "plot",
         "bar": "data", "bar-list": "data", "list": "data", "table": "data", "gauge": "data", "graph": "data", "contact-picker": "data",
         "group-picker": "controls", "team-assigner": "controls", "slider": "controls", "joystick": "controls", "helm-controls": "controls", "log": "log"}

# the real screen menu: one nav item per non-context built-in screen, with the short names players see
NAV_NAMES = [("std.operations", "OPS"), ("std.power", "POWER"), ("std.damage", "DAMAGE"), ("std.sensors", "SENSORS"), ("std.tactical", "TACTICAL"), ("std.helm", "HELM"),
             ("std.command", "COMMAND"), ("std.engineering", "ENG"), ("std.communications", "COMMS"), ("std.medical", "MEDICAL"), ("std.security", "SECURITY")]


def nav_items(roles):
    return [{"label": l, "role": roles[i % len(roles)], "screen": s} for i, (s, l) in enumerate(NAV_NAMES)]


def screen_widgets(sid):
    """The widgets of a built-in screen that need an arrangement slot, as 'kind#n' keys in document order."""
    pk, sc = G.STD_SOURCE[sid].split("/")
    out, count = [], {}

    def walk(n):
        k = n.get("widget")
        if k not in SKIP and k in CLASS:
            key = "%s#%d" % (k, count.get(k, 0))
            count[k] = count.get(k, 0) + 1
            out.append((key, CLASS[k]))
        for ch in n.get("children", []):
            walk(ch)
    walk(_PACKS[pk]["screens"][sc]["root"])
    return out


# column plans: which classes go in which column, and the column widths; `weights` give the vertical share per class
VARIANTS = {
    "std": {"cols": [["picture", "plot"], ["data"], ["controls", "log"]], "w": [0.45, 0.30, 0.25]},
    "plotfirst": {"cols": [["plot"], ["picture"], ["data", "controls", "log"]], "w": [0.38, 0.30, 0.32]},
    "wings": {"cols": [["data", "controls", "log"], ["plot"], ["picture"]], "w": [0.28, 0.32, 0.40]},
    "center": {"cols": [["data"], ["picture", "plot"], ["controls", "log"]], "w": [0.26, 0.48, 0.26]},
    "stack": {"cols": [["picture", "plot", "data", "controls", "log"]], "w": [1.0]},
    # the wide layout: text on the left, ONE widget column on the right (viewscreen on top, radar below, sensor info under that);
    # the empires differ in the column's order and emphasis (the weights), not in where the text sits
    "col_std": {"cols": [["picture", "plot", "data", "controls", "log"]], "w": [1.0], "vw": {"picture": 2.4, "plot": 2.0, "data": 1.6, "controls": 1.0, "log": 0.8}},
    "col_plot": {"cols": [["plot", "picture", "data", "controls", "log"]], "w": [1.0], "vw": {"plot": 2.8, "picture": 1.8, "data": 1.4, "controls": 1.0, "log": 0.8}},
    "col_wing": {"cols": [["picture", "plot", "data", "controls", "log"]], "w": [1.0], "vw": {"picture": 3.0, "plot": 1.8, "data": 1.2, "controls": 1.0, "log": 0.8}},
    "col_center": {"cols": [["plot", "picture", "controls", "data", "log"]], "w": [1.0], "vw": {"plot": 2.2, "picture": 2.2, "controls": 1.2, "data": 1.8, "log": 0.8}},
}
VW = {"picture": 2.0, "plot": 2.0, "data": 1.5, "controls": 1.2, "log": 1.0}


def arrange_fracs(variant, sid):
    """Fractions [x, y, w, h] of the area for every slotted widget of screen `sid`. Empty columns collapse; widgets of a column
    stack by class weight (and by document order inside a class)."""
    plan = VARIANTS[variant]
    vwt = plan.get("vw", VW)
    items = screen_widgets(sid)
    cols = []
    for classes, w in zip(plan["cols"], plan["w"]):
        members = [(k, c) for c in classes for (k, cc) in items if cc == c]
        if members:
            cols.append((members, w))
    total = sum(w for _, w in cols)
    out, x = {}, 0.0
    for ci, (members, w) in enumerate(cols):
        cw = w / total
        tw = sum(vwt[c] for _, c in members)
        y = 0.0
        for mi, (k, c) in enumerate(members):
            h = vwt[c] / tw
            last_c, last_m = ci == len(cols) - 1, mi == len(members) - 1
            fx, fy = round(x, 4), round(y, 4)
            fw = round((1.0 - x) if last_c else cw, 4)
            fh = round((1.0 - y) if last_m else h, 4)
            out[k] = [fx, fy, fw, fh]
            y += h
        x += cw
    return out


def cell_arrange(variant):
    return {sid: arrange_fracs(variant, sid) for sid in G.STD_SOURCE}


def generic_slots(variant, content):
    """The theme's generic slots (picture#0, plot#0, data#0, controls#0, log#0) for a layout: the first widget of each class on the
    `std.sensors` screen, so the generic fallback (19.7) looks like the themed arrangement."""
    cx, cy, cw, ch = content
    fr = arrange_fracs(variant, "std.sensors")
    out = {}
    for k, (fx, fy, fw, fh) in fr.items():
        cls = CLASS.get(k.split("#")[0])
        key = "%s#%s" % (cls, k.split("#")[1])
        if cls and key not in out:
            out[key] = [round(cx + fx * cw + 4), round(cy + fy * ch + 4), round(fw * cw - 8), round(fh * ch - 8)]
    return out


def gpu_arrange(variant, content):
    """The same arrangement in scene pixels inside `content` [x, y, w, h], with a 8 px gutter taken off each slot."""
    cx, cy, cw, ch = content
    out = {}
    for sid, fr in cell_arrange(variant).items():
        slots = {}
        for k, (fx, fy, fw, fh) in fr.items():
            x, y, w, h = cx + fx * cw, cy + fy * ch, fw * cw, fh * ch
            slots[k] = [round(x + 4), round(y + 4), round(w - 8), round(h - 8)]
        out[sid] = {"slots": slots}
    return out


def pills(kinds=("hull", "shields", "core", "lock", "alert"), roles=("p", "s", "q", "x", "r"), frm=0.0, widths=(14, 14, 14, 12, 10)):
    labels = {"hull": "HULL", "shields": "SHLD", "core": "CORE", "lock": "LOCK", "alert": "ALERT"}
    return {"edge": "bottom", "from": frm, "segments": [{"kind": k, "label": labels[k], "role": r, "style": "pill", "w": w} for k, r, w in zip(kinds, roles, widths)]}


# ------------------------------------------------------------------------------------------------ the cell renditions
def _cell(margin, frame, status, nav, log, port, widgets, side="left"):
    return {"margin": margin, "frame": frame, "status": status, "nav": nav, "log": log,
            "port": dict(port, side=side), "widgets": widgets}


def _nav(roles, style, marker, width=14):
    return {"items": nav_items(roles), "width": width, "style": style, "marker": marker, "min_cols": 100}


M2 = {"top": 2, "bottom": 2, "left": 0, "right": 0}
M3 = {"top": 3, "bottom": 3, "left": 0, "right": 0}


def cell_tng():
    f = [{"op": "band", "edge": "top", "rows": 1, "from": 0.38, "segments": [{"w": 18, "role": "s", "text": "{ship}", "align": "center"}, {"w": "fill", "role": "t"},
                                                                                {"w": 8, "role": "q"}, {"w": 14, "role": "x", "text": "SD {sd|%.1f}", "align": "center"}]},
         {"op": "strip", "edge": "top", "size": 1, "pattern": "plain", "from": 0.38, "gradient": [[0, "p"], [0.4, "s"], [0.7, "t"], [1, "x"]]},
         {"op": "band", "edge": "bottom", "rows": 1, "from": 0.38, "segments": [{"w": 14, "role": "t"}, {"w": "fill", "role": "q"}, {"w": 10, "role": "s", "text": "{mode|upper}", "align": "center"}, {"w": 6, "role": "x"}]},
         {"op": "elbow", "corner": "tl", "w": 30, "h": 6, "bar": 2, "side": 14, "ro": 3, "ri": 1, "role": "p"},
         {"op": "elbow", "corner": "bl", "w": 30, "h": 6, "bar": 2, "side": 14, "ro": 3, "ri": 1, "role": "p"}]
    return _cell(M2, f, pills(frm=0.38), _nav(["p", "x", "t", "q", "r", "s"], "pill", ""), {"shrink": "LOG - SHRINK", "expand": "LOG - EXPAND", "role": "s"},
                 {"border": "round", "role": "p"},
                 {"bar": {"full": "█", "empty": "░", "parts": "▏▎▍▌▋▊▉", "gradient": [[0, "p"], [1, "x"]]}, "button": {"style": "pill", "role": "p"},
                  "panel": {"kind": "round", "role": "t"}, "table": {"rule": "─", "role": "t"}, "radar": {"kind": "dish", "role": "x"}})


def cell_soft():
    f = [{"op": "rule", "edge": "top", "chars": "─", "role": "p"}, {"op": "rule", "edge": "top", "chars": "─", "role": "t"},
         {"op": "text", "edge": "top", "align": "left", "text": "{ship}   {class}", "role": "s"}, {"op": "text", "edge": "top", "align": "right", "text": "SD {sd|%.1f}  {mode|upper}", "role": "t"},
         {"op": "rule", "edge": "bottom", "chars": "─", "role": "k"},
         {"op": "corner", "corner": "tl", "style": "square", "role": "p"}, {"op": "corner", "corner": "bl", "style": "square", "role": "k"}]
    return _cell(M2, f, pills(roles=("p", "k", "s", "x", "r")), _nav(["s", "k", "x", "t", "p"], "plain", "▎"), {"shrink": "LOG - SHRINK", "expand": "LOG - EXPAND", "role": "p"},
                 {"border": "single", "role": "q"},
                 {"bar": {"full": "━", "empty": "─", "gradient": [[0, "p"], [1, "p"]]}, "button": {"style": "bracket", "role": "s"},
                  "panel": {"kind": "double", "role": "p"}, "table": {"rule": "─", "role": "t"}, "radar": {"kind": "rings", "role": "k"}})


def cell_ops():
    f = [{"op": "strip", "edge": "top", "size": 1, "pattern": "plain", "gradient": [[0, "p"], [1, "x"]]},
         {"op": "band", "edge": "top", "rows": 1, "segments": [{"w": 12, "role": "x", "text": "OPS WALL", "align": "center"}, {"w": "fill", "role": "t"}, {"w": 14, "role": "x", "text": "SD {sd|%.1f}", "align": "center"}]},
         {"op": "rule", "edge": "bottom", "chars": "━", "role": "x"}, {"op": "rivets", "edge": "bottom", "every": 10, "chars": "▪", "role": "s"},
         {"op": "corner", "corner": "tl", "style": "chamfer", "role": "p"}, {"op": "corner", "corner": "tr", "style": "chamfer", "role": "p"}]
    return _cell(M3, f, pills(roles=("k", "s", "p", "x", "r")), _nav(["x", "s", "p", "k", "r"], "bracket", "▌", 12), {"shrink": "LOG -", "expand": "LOG +", "role": "x"},
                 {"border": "single", "role": "x"},
                 {"bar": {"full": "▮", "empty": "▯", "gradient": [[0, "k"], [1, "p"]]}, "button": {"style": "bracket", "role": "x"},
                  "panel": {"kind": "single", "role": "t"}, "table": {"rule": "┄", "role": "t"}, "radar": {"kind": "rings", "role": "k"}})


def cell_klingon():
    f = [{"op": "band", "edge": "top", "rows": 1, "from": 0.12, "to": 0.88, "segments": [{"w": "fill", "role": "t", "text": "{ship} // {mode|upper}", "align": "center"}]},
         {"op": "strip", "edge": "top", "size": 1, "pattern": "zigzag", "from": 0.12, "to": 0.88, "role": "p"},
         {"op": "strip", "edge": "bottom", "size": 1, "pattern": "zigzag", "from": 0.12, "to": 0.88, "role": "p"},
         {"op": "text", "edge": "top", "align": "center", "text": "", "role": "x"},
         {"op": "corner", "corner": "tl", "style": "jagged", "role": "x"}, {"op": "corner", "corner": "tr", "style": "jagged", "role": "p"},
         {"op": "corner", "corner": "bl", "style": "jagged", "role": "p"}, {"op": "corner", "corner": "br", "style": "jagged", "role": "x"}]
    return _cell(M3, f, pills(roles=("p", "s", "x", "x", "r"), widths=(14, 14, 14, 12, 14)), _nav(["x", "r", "p", "s", "k"], "slant", "◢", 14),
                 {"shrink": "LOG <", "expand": "LOG >", "role": "x"}, {"border": "heavy", "role": "x"},
                 {"bar": {"full": "▰", "empty": "▱", "gradient": [[0, "p"], [1, "x"]]}, "button": {"style": "bracket", "left": "◥", "right": "◤", "role": "x"},
                  "panel": {"kind": "heavy", "role": "p"}, "table": {"rule": "━", "role": "t"}, "radar": {"kind": "hex", "role": "x"}})


def cell_romulan():
    f = [{"op": "strip", "edge": "top", "size": 1, "pattern": "wave", "from": 0.14, "role": "p"},
         {"op": "text", "edge": "top", "align": "right", "text": "{ship} // {mode|upper}", "role": "x"},
         {"op": "strip", "edge": "bottom", "size": 1, "pattern": "wave", "to": 0.86, "role": "t"},
         {"op": "corner", "corner": "tl", "style": "sweep", "role": "p"}, {"op": "corner", "corner": "br", "style": "sweep", "role": "p"},
         {"op": "corner", "corner": "tr", "style": "round", "role": "t"}, {"op": "corner", "corner": "bl", "style": "round", "role": "t"}]
    return _cell(M3, f, pills(roles=("p", "t", "x", "k", "r")), _nav(["p", "x", "t", "q", "r", "k"], "slant", "▌", 14), {"shrink": "LOG <", "expand": "LOG >", "role": "x"},
                 {"border": "single", "role": "p"},
                 {"bar": {"full": "▓", "empty": "░", "gradient": [[0, "t"], [1, "p"]]}, "button": {"style": "bracket", "left": "‹", "right": "›", "role": "x"},
                  "panel": {"kind": "single", "role": "p"}, "table": {"rule": "─", "role": "t"}, "radar": {"kind": "wing", "role": "x"}})


def cell_tos():
    f = [{"op": "strip", "edge": "top", "size": 1, "chars": "●○", "role": "p"}, {"op": "rivets", "edge": "top", "every": 6, "chars": "·", "role": "s"},
         {"op": "text", "edge": "top", "align": "center", "text": "BRIDGE - {mode|upper}", "role": "x"},
         {"op": "strip", "edge": "bottom", "size": 1, "chars": "○●", "role": "s"},
         {"op": "corner", "corner": "tl", "style": "heavy", "role": "t"}, {"op": "corner", "corner": "tr", "style": "heavy", "role": "t"},
         {"op": "corner", "corner": "bl", "style": "heavy", "role": "t"}, {"op": "corner", "corner": "br", "style": "heavy", "role": "t"}]
    return _cell(M2, f, pills(roles=("p", "s", "q", "x", "r")), _nav(["p", "s", "q", "r", "t"], "box", "■", 14), {"shrink": "LOG: SMALL", "expand": "LOG: LARGE", "role": "x"},
                 {"border": "double", "role": "x"},
                 {"bar": {"full": "■", "empty": "□", "gradient": [[0, "q"], [1, "s"]]}, "button": {"style": "pill", "role": "p"},
                  "panel": {"kind": "double", "role": "t"}, "table": {"rule": "═", "role": "t"}, "radar": {"kind": "dish", "role": "p"}})


def cell_ferengi():
    f = [{"op": "strip", "edge": "top", "size": 1, "pattern": "ornate", "role": "t"}, {"op": "strip", "edge": "bottom", "size": 1, "pattern": "ornate", "role": "t"},
         {"op": "text", "edge": "top", "align": "center", "text": "ENDEAVOUR OPS - {mode|upper}", "role": "x"},
         {"op": "rule", "edge": "top", "chars": "═", "role": "p"}, {"op": "rule", "edge": "bottom", "chars": "═", "role": "p"},
         {"op": "corner", "corner": "tl", "style": "ornate", "role": "x"}, {"op": "corner", "corner": "tr", "style": "ornate", "role": "x"},
         {"op": "corner", "corner": "bl", "style": "ornate", "role": "x"}, {"op": "corner", "corner": "br", "style": "ornate", "role": "x"}]
    return _cell(M3, f, pills(roles=("p", "x", "t", "k", "r")), _nav(["p", "s", "r", "x", "k"], "box", "◆", 14), {"shrink": "LOG -", "expand": "LOG +", "role": "x"},
                 {"border": "double", "role": "p"},
                 {"bar": {"full": "◆", "empty": "◇", "gradient": [[0, "t"], [1, "p"]]}, "button": {"style": "pill", "role": "x"},
                  "panel": {"kind": "round", "role": "t"}, "table": {"rule": "─", "role": "t"}, "radar": {"kind": "rings", "role": "x"}})


def cell_frontier():
    f = [{"op": "strip", "edge": "top", "size": 1, "pattern": "hazard", "role": "p"}, {"op": "rivets", "edge": "top", "every": 8, "chars": "o", "role": "s"},
         {"op": "text", "edge": "top", "align": "left", "text": " {ship} / {class}", "role": "x"},
         {"op": "strip", "edge": "bottom", "size": 1, "pattern": "hazard", "role": "p"},
         {"op": "corner", "corner": "tl", "style": "heavy", "role": "x"}, {"op": "corner", "corner": "br", "style": "heavy", "role": "x"}]
    return _cell(M2, f, pills(roles=("x", "p", "s", "x", "r")), _nav(["x", "p", "s", "q", "k"], "box", "▐", 14), {"shrink": "LOG - SHRINK", "expand": "LOG - EXPAND", "role": "x"},
                 {"border": "heavy", "role": "x"},
                 {"bar": {"full": "▰", "empty": "▱", "gradient": [[0, "p"], [1, "x"]]}, "button": {"style": "bracket", "role": "x"},
                  "panel": {"kind": "heavy", "role": "s"}, "table": {"rule": "─", "role": "q"}, "radar": {"kind": "hex", "role": "x"}})


CELLS = {"tng": cell_tng, "soft": cell_soft, "ops": cell_ops, "klingon": cell_klingon, "romulan": cell_romulan, "tos": cell_tos, "ferengi": cell_ferengi, "frontier": cell_frontier}
# per-empire arrangement: stacked (narrow) variant and the wide column variant
VARIANT_OF = {"tng": ("std", "col_std"), "soft": ("std", "col_std"), "ops": ("center", "col_center"), "klingon": ("plotfirst", "col_plot"),
              "romulan": ("wings", "col_wing"), "tos": ("std", "col_std"), "ferengi": ("center", "col_center"), "frontier": ("plotfirst", "col_plot")}
