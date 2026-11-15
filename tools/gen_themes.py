#!/usr/bin/env python3
"""Generate the seven reference theme packs (examples/themes/<id>.json), chapter 19.

Each pack is DATA derived from SquatClient's Lua themes (palettes, frame geometry, nav, widget looks) with the
procedural parts (zig-zag edges, glyph bands, lamp rows, rivets) expanded to plain shapes at build time, so the packs
contain no generator and no code. Ports are re-laid out to satisfy the 6.13.1 floors (stacked layout: textport at
least 45% of the 900-px scene by default, 80% expanded)."""
import hashlib
import json
import math
import os
import sys

OUT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "examples", "themes")
CH = 399                                  # content height: 100 .. 499
CONTENT = [240, 100, 1340, CH]            # the area above the textport, gpu scene px
PORT = [240, 509, 1340, 315]              # balanced (the default): 315/900 = 35%
PORT_C = [240, 642, 1340, 182]            # compact: the Lua themes' PORT_C height (182/900 = 20.2%; every Lua theme shares it): the player's "compact" setting
# `large` (50%: 450 px) is not in the pack: the renderer computes it from the same bottom edge
PORT_X = [240, 100, 1340, 724]
# the WIDE (side) layout: text on the left, one widget column on the right; the textport is capped at port.max_cols (80 columns x 0.6 x 16 px = 768 scene px)
PORT_S = [240, 100, 768, 724]
PORT_SC = [240, 100, 640, 724]
PORT_SX = [240, 100, 1280, 724]
CONTENT_S = [1018, 100, 562, 724]            # 724/900 = 80.4%
NAVSCR = ["std.sensors", "std.power", "std.tactical", "std.damage", "std.operations"]


def r1(v):
    return round(v, 1)


def nav_items(rows):
    return [{"label": l, "role": r, "screen": s} for (l, r), s in zip(rows, NAVSCR)]


def slots(variant="std"):
    return {"picture#0": [240, 100, 520, CH], "plot#0": [770, 100, 304, CH], "data#0": [1084, 100, 496, 220],
            "controls#0": [1084, 328, 496, CH - 228], "log#0": [1084, 100, 496, CH]} if variant == "std" else \
           {"picture#0": [240, 100, 440, CH], "plot#0": [690, 100, 380, CH], "data#0": [1080, 100, 500, 170],
            "controls#0": [1080, 278, 500, 126], "log#0": [1080, 100, 500, CH]}


def arrange(wide=False):
    pw, rw = (440, 380) if wide else (520, 304)
    return {
        "std.sensors": {"slots": {"viewscreen#0": [240, 100, pw, CH], "radar#0": [240 + pw + 10, 100, rw, CH],
                                  "table#0": [240 + pw + rw + 20, 100, 1340 - pw - rw - 20, CH]}},
        "std.tactical": {"slots": {"radar#0": [240, 100, 380, CH], "viewscreen#0": [630, 100, 430, CH],
                                   "table#0": [1070, 100, 510, 190], "bar-list#0": [1070, 298, 510, CH - 198]}},
        "std.damage": {"slots": {"schematic#0": [240, 100, 380, CH], "bar-list#0": [630, 100, 450, CH],
                                 "team-assigner#0": [1090, 100, 490, CH]}},
        "std.power": {"slots": {"bar-list#0": [240, 100, 500, CH], "slider#0": [750, 100, 330, 190],
                                "group-picker#0": [1090, 100, 490, CH]}},
        "std.operations": {"slots": {"table#0": [240, 100, 500, CH], "bar#0": [750, 100, 330, 60],
                                     "button#0": [750, 170, 330, 60], "viewscreen#0": [1090, 100, 490, CH]}}}


def widgets(**kw):
    base = {"bar": {"h": 18, "r": 9, "track": "@t", "fill": "@p", "glow": 0.1},
            "button": {"h": 48, "r": 24, "color": "@bg"},
            "panel": {"kind": "plain", "title": True, "role": "p"},
            "table": {"row_h": 26, "stripe": "#ffffff0a", "rule": "@t", "head": "k"},
            "radar": {"kind": "dish", "rings": 4, "sweep": True, "color": "@x"},
            "viewscreen": {"frame": "round", "r": 14, "width": 4, "role": "p", "glow": 0}}
    for k, v in kw.items():
        base[k].update(v)
    return base


def txt(id_, x, y, text, size, fill, align="left", **kw):
    d = {"type": "text", "id": id_, "x": x, "y": y, "text": text, "size": size, "fill": fill, "align": align}
    d.update(kw)
    return d


def pal(n, r):
    keys = "p s t q x r k bg".split()
    return {"normal": dict(zip(keys, n)), "red": dict(zip(keys, r))}


def base(id_, title, desc, name, font, palette, **kw):
    d = {"format": 1, "kind": "theme", "id": id_, "version": "1.0.0", "title": title, "description": desc,
         "needs": {"proto": 1}, "name": name, "scene": {"w": 1600, "h": 900, "fit": "contain"},
         "font": font, "pal": palette, "content": {"rect": CONTENT}, "slots": slots(), "arrange": arrange(),
         "motion": {"calm": 0.4, "alert_ms": 800}}
    d.update(kw)
    return d


STATUS_STD = "HULL {hull|%d}%   CORE {core|%d}%   LOCK {lock}   {alert|upper}"
TOP_ID = "{ship}   {class}"


# ------------------------------------------------------------------------------------------------ tng
def tng():
    f = [{"type": "elbow", "id": "el_top", "corner": "tl", "x": 20, "y": 20, "w": 330, "h": 176, "ro": 92, "ri": 28, "bar": 48, "side": 190, "fill": "@p"},
         {"type": "elbow", "id": "el_bot", "corner": "bl", "x": 20, "y": 724, "w": 330, "h": 156, "ro": 80, "ri": 26, "bar": 44, "side": 190, "fill": "@p"}]
    top = [(354, 300, "p"), (660, 170, "s"), (836, 430, "t"), (1272, 112, "q"), (1390, 190, "x")]
    bot = [(354, 300, "t"), (660, 170, "p"), (836, 430, "q"), (1272, 112, "s"), (1390, 190, "x")]
    for tag, y, segs in (("t", 20, top), ("b", 832, bot)):
        for i, (x, w, role) in enumerate(segs):
            d = {"type": "rect", "id": "seg%s%d" % (tag, i), "x": x, "y": y, "w": w, "h": 48, "fill": "@" + role}
            if i == len(segs) - 1:
                d["r"] = [0, 24, 24, 0]
            f.append(d)
    f += [txt("t1", 362, 56, TOP_ID, 30, "@bg"), txt("t2", 1570, 56, "SD {sd|%.1f}   {mode|upper}", 28, "@bg", "right"),
          txt("b1", 362, 868, STATUS_STD, 28, "@bg")]
    return base("tng", "TNG bridge", "Rounded elbows, banded bars, a pill-button column; amber, peach, lilac and periwinkle on black.", "tng",
                {"family": "Antonio", "weight": "500", "files": [{"family": "Antonio", "path": "fonts/Antonio-VF.ttf"}], "tscale": 1.0, "ctscale": 1.0},
                pal("#ff9900 #ffcc99 #cc99cc #9999ff #ffcc66 #cc6666 #99ccff #000000".split(), "#ff2a1f #ff8a7a #b3202a #8a1622 #ff5a44 #ff2a1f #ffb0a0 #140000".split()),
                frame=f, alert_edge={"color": "#ff2a1f", "width": 8, "r": 22},
                nav={"items": nav_items([("SENSORS", "p"), ("POWER", "x"), ("TACTICAL", "t"), ("DAMAGE", "q"), ("OPS", "r")]),
                     "x": 20, "y": 206, "w": 190, "h": 60, "dy": 68, "r": [0, 30, 30, 0], "size": 28, "align": "right", "color": "@bg",
                     "marker": {"x": 12, "y": 206, "w": 6, "h": 60, "fill": "@s"}},
                log={"x": 20, "y": 560, "w": 190, "h": 60, "r": 30, "role": "s", "size": 26, "align": "right", "color": "@bg", "label": {"shrink": "LOG -", "expand": "LOG +"}},
                port={"layout": "stacked", "compact": PORT_C, "rect": PORT, "expanded": PORT_X, "frame": {"role": "p", "r": 14, "width": 4, "glow": 0, "inset": 6}},
                widgets=widgets(), effects={"bloom": 0.1},
                cell={"margin": {"top": 1, "bottom": 1, "left": 0, "right": 0},
                      "frame": [{"op": "strip", "edge": "top", "size": 1, "chars": "▀", "gradient": [[0, "p"], [0.35, "s"], [0.6, "t"], [0.8, "q"], [1, "x"]]},
                                {"op": "corner", "corner": "tl", "style": "round", "role": "p"},
                                {"op": "strip", "edge": "bottom", "size": 1, "chars": "▄", "gradient": [[0, "p"], [0.35, "t"], [0.6, "q"], [0.8, "s"], [1, "x"]]},
                                {"op": "corner", "corner": "bl", "style": "round", "role": "p"},
                                {"op": "text", "edge": "top", "align": "right", "text": "SD {sd|%.1f}  {mode|upper}", "role": "bg"}],
                      "nav": {"items": nav_items([("SENSORS", "p"), ("POWER", "x"), ("TACTICAL", "t"), ("DAMAGE", "q"), ("OPS", "r")]), "width": 12, "style": "box", "marker": "▌", "min_cols": 100},
                      "log": {"shrink": "LOG -", "expand": "LOG +", "role": "s"}, "port": {"border": "round", "role": "p"},
                      "widgets": {"bar": {"full": "█", "empty": "░", "parts": "▏▎▍▌▋▊▉", "gradient": [[0, "p"], [1, "x"]]}, "button": {"left": "(", "right": ")", "role": "p"},
                                  "panel": {"kind": "round", "role": "t"}, "table": {"rule": "─", "role": "t"}},
                      "arrange": cell_arrange()})


def cell_arrange():
    """Cell arrangements are fractions of the area above the textport (the textport is computed by the renderer)."""
    return {"std.sensors": {"viewscreen#0": [0, 0, 0.45, 1], "radar#0": [0.45, 0, 0.25, 1], "table#0": [0.7, 0, 0.3, 1]},
            "std.tactical": {"radar#0": [0, 0, 0.35, 1], "viewscreen#0": [0.35, 0, 0.35, 1], "table#0": [0.7, 0, 0.3, 0.55], "bar-list#0": [0.7, 0.55, 0.3, 0.45]},
            "std.damage": {"schematic#0": [0, 0, 0.35, 1], "bar-list#0": [0.35, 0, 0.35, 1], "team-assigner#0": [0.7, 0, 0.3, 1]},
            "std.power": {"bar-list#0": [0, 0, 0.45, 1], "slider#0": [0.45, 0, 0.25, 1], "group-picker#0": [0.7, 0, 0.3, 1]},
            "std.operations": {"table#0": [0, 0, 0.45, 1], "button#0": [0.45, 0, 0.25, 1], "viewscreen#0": [0.7, 0, 0.3, 1]}}


# ------------------------------------------------------------------------------------------------ soft
def soft():
    f = []
    for i, (x, y, w, h, sk) in enumerate([(20, 108, 205, 712, -1.2), (236, 100, 1344, 724, 0)]):
        f.append({"type": "rect", "id": "glass%d" % (i + 1), "x": x, "y": y, "w": w, "h": h, "r": 14, "z": -5, "skewY": sk,
                  "fill": {"type": "linear", "angle": 160, "stops": [[0, "#14181c"], [1, "#0b0e11"]]}, "stroke": "#2a3138", "width": 2})
    heads = [("NAVIGATION", 36, 126), ({"by": "mode", "map": {"power": "POWER", "damage": "DAMAGE CONTROL", "ops": "OPERATIONS", "tactical": "TACTICAL"}, "default": "SENSORS"}, 252, 112)]
    for i, (t, x, y) in enumerate(heads):
        f += [txt("hd%d" % (i + 1), x, y, t, 30, "@p", weight="700"),
              {"type": "rect", "id": "hr%da" % (i + 1), "x": x, "y": y + 18, "w": 190, "h": 2, "fill": "@p", "opacity": 0.9},
              {"type": "rect", "id": "hr%db" % (i + 1), "x": x, "y": y + 24, "w": 150, "h": 1.5, "fill": "@p", "opacity": 0.6}]
    f += [{"type": "rect", "id": "topstrip", "x": 236, "y": 70, "w": 1346, "h": 3, "fill": "@p", "opacity": 0.8},
          {"type": "rect", "id": "botstrip", "x": 236, "y": 840, "w": 1346, "h": 3, "fill": "@k", "opacity": 0.7},
          txt("t1", 236, 50, "{ship}   {class}", 28, "@s"), txt("t2", 1580, 50, "SD {sd|%.1f}   {mode|upper}", 26, "@t", "right"),
          txt("b1", 236, 866, {"by": "alert", "map": {"red": "CONDITION: ALERT   HULL {hull|%d}%   CORE {core|%d}%"}, "default": "CONDITION: NORMAL   HULL {hull|%d}%   CORE {core|%d}%"}, 24, "@k")]
    return base("soft", "Soft glass", "A restrained modern tactical station: graphite glass, desaturated salmon and cream, thin strokes, almost no glow.", "soft",
                {"family": "Rajdhani", "weight": "700", "files": [{"family": "Rajdhani", "path": "fonts/Rajdhani-Medium.ttf", "weight": "500"}, {"family": "Rajdhani", "path": "fonts/Rajdhani-Bold.ttf", "weight": "700"}], "tscale": 1.0, "ctscale": 1.0},
                pal("#d98a63 #e6d6c4 #8e99a3 #5e8e96 #e0b48e #c26b5a #9cc2c6 #090b0d".split(), "#d9a441 #e6d6c4 #8e99a3 #b58a3c #e0b48e #d9a441 #d8c08a #0e0b07".split()),
                frame=f, sharp=False, bloom=0.08, density=0.95, alert_edge={"color": "#d9a441", "width": 6, "r": 14},
                nav={"items": nav_items([("SENSORS", "s"), ("POWER", "k"), ("TACTICAL", "x"), ("DAMAGE", "t"), ("OPS", "p")]),
                     "x": 30, "y": 188, "w": 180, "h": 50, "dy": 62, "r": 6, "size": 26, "align": "left",
                     "marker": {"x": 22, "y": 190, "w": 3, "h": 46, "fill": "@p"}},
                log={"x": 30, "y": 510, "w": 180, "h": 48, "r": 6, "role": "p", "size": 24, "align": "left", "label": {"shrink": "LOG  -  SHRINK", "expand": "LOG  -  EXPAND"}},
                port={"layout": "stacked", "compact": PORT_C, "rect": PORT, "expanded": PORT_X, "frame": {"role": "q", "r": 8, "width": 2, "glow": 0, "inset": 4}},
                widgets=widgets(bar={"h": 8, "r": 4, "glow": 0}, button={"h": 44, "r": 6}, panel={"kind": "double"}, viewscreen={"frame": "rect", "r": 8, "width": 2, "role": "q"}),
                effects={"bloom": 0.08},
                cell={"margin": {"top": 1, "bottom": 1, "left": 0, "right": 0},
                      "frame": [{"op": "strip", "edge": "top", "size": 1, "chars": "─", "role": "p"}, {"op": "strip", "edge": "bottom", "size": 1, "chars": "─", "role": "k"},
                                {"op": "text", "edge": "top", "align": "left", "text": "{ship}", "role": "s"}, {"op": "text", "edge": "top", "align": "right", "text": "SD {sd|%.1f}  {mode|upper}", "role": "t"}],
                      "nav": {"items": nav_items([("SENSORS", "s"), ("POWER", "k"), ("TACTICAL", "x"), ("DAMAGE", "t"), ("OPS", "p")]), "width": 12, "style": "plain", "marker": "▎", "min_cols": 100},
                      "log": {"shrink": "LOG -", "expand": "LOG +", "role": "p"}, "port": {"border": "single", "role": "q"},
                      "widgets": {"bar": {"full": "━", "empty": "─", "gradient": [[0, "p"], [1, "p"]]}, "button": {"left": "[", "right": "]", "role": "s"},
                                  "panel": {"kind": "double", "role": "p"}, "table": {"rule": "─", "role": "t"}},
                      "arrange": cell_arrange()})


# ------------------------------------------------------------------------------------------------ ops (the bridge wall)
def ops():
    f = [{"type": "rect", "id": "floor", "x": 0, "y": 850, "w": 1600, "h": 50, "z": -8, "fill": {"type": "linear", "angle": 180, "stops": [[0, "#e8a23a00"], [1, "#e8a23a66"]]}}]
    glass = [("gA", 20, 100, 210, 740, -3), ("gB", 240, 100, 1340, 724, 0)]
    for id_, x, y, w, h, sk in glass:
        f.append({"type": "rect", "id": id_, "x": x, "y": y, "w": w, "h": h, "r": 12, "skewY": sk, "z": -6, "stroke": "#313a42", "width": 2,
                  "fill": {"type": "linear", "angle": 160, "stops": [[0, "#10161b"], [1, "#04060a"]]}})
        f.append({"type": "rect", "id": id_ + "s", "x": x, "y": y, "w": w, "h": h, "r": 12, "skewY": sk, "z": 40, "opacity": 0.5,
                  "fill": {"type": "linear", "angle": 115, "stops": [[0, "#ffffff22"], [0.35, "#ffffff00"], [1, "#ffffff08"]]}})
    for i, (x, w, sk) in enumerate([(236, 1344, 0), (16, 218, 0)]):
        f.append({"type": "rect", "id": "strip%d" % (i + 1), "x": x, "y": 92, "w": w, "h": 3, "fill": "@p", "glow": 0.35})
    f += [{"type": "rect", "id": "rail2", "x": 240, "y": 836, "w": 1340, "h": 3, "fill": "@s", "opacity": 0.7},
          txt("bh2", 1570, 72, "SD {sd|%.1f}", 26, "@x", "right"),
          txt("bf1", 250, 862, "CONDITION {alert|upper}   HULL {hull|%d}%   CORE {core|%d}%", 22, "@k")]
    return base("ops", "Ops wall", "A wraparound wall of angled black-glass screens, dense small readouts, thin red strip lighting and a warm floor glow.", "ops",
                {"family": "Rajdhani", "weight": "700", "files": [{"family": "Rajdhani", "path": "fonts/Rajdhani-Medium.ttf", "weight": "500"}, {"family": "Rajdhani", "path": "fonts/Rajdhani-Bold.ttf", "weight": "700"}], "tscale": 1.0, "ctscale": 1.0},
                pal("#ff3b2f #efe6d2 #4a2a14 #2a3a44 #e8923a #ff7a2a #7fd0dc #040506".split(), "#ff1a1a #ffb8a0 #5a1010 #3a1a1a #ff6a2a #ff3a1a #ff9a8a #0a0304".split()),
                frame=f, sharp=True, bloom=0.5, density=0.9, alert_edge={"color": "#ff1a1a", "width": 6, "r": 12},
                nav={"items": nav_items([("SENS", "x"), ("POWER", "s"), ("TAC", "p"), ("DAMAGE", "k"), ("OPS", "r")]),
                     "x": 30, "y": 120, "w": 190, "h": 34, "dy": 40, "r": 3, "size": 18, "color": "#0a0d10"},
                log={"x": 30, "y": 340, "w": 190, "h": 36, "r": 3, "role": "x", "size": 18, "color": "#0a0d10", "label": {"shrink": "LOG -", "expand": "LOG +"}},
                port={"layout": "stacked", "compact": PORT_C, "rect": PORT, "expanded": PORT_X, "frame": {"role": "x", "r": 8, "width": 2, "glow": 0, "inset": 4}},
                widgets=widgets(bar={"h": 8, "r": 2, "glow": 0.2}, button={"h": 28, "r": 3}, radar={"kind": "dish", "rings": 3}, viewscreen={"frame": "rect", "r": 8, "width": 2, "role": "x"}),
                effects={"bloom": 0.5, "vignette": 0.3},
                cell={"margin": {"top": 1, "bottom": 1, "left": 0, "right": 0},
                      "frame": [{"op": "strip", "edge": "top", "size": 1, "chars": "▔", "role": "p"}, {"op": "rule", "edge": "bottom", "size": 1, "chars": "━", "role": "x"},
                                {"op": "text", "edge": "top", "align": "right", "text": "SD {sd|%.1f}", "role": "x"},
                                {"op": "text", "edge": "bottom", "align": "left", "text": "CONDITION {alert|upper}  HULL {hull|%d}%  CORE {core|%d}%", "role": "k"}],
                      "nav": {"items": nav_items([("SENS", "x"), ("POWER", "s"), ("TAC", "p"), ("DAMAGE", "k"), ("OPS", "r")]), "width": 10, "style": "bracket", "marker": "▌", "min_cols": 100},
                      "log": {"shrink": "LOG -", "expand": "LOG +", "role": "x"}, "port": {"border": "single", "role": "x"},
                      "widgets": {"bar": {"full": "▮", "empty": "▯", "gradient": [[0, "k"], [1, "p"]]}, "button": {"left": "<", "right": ">", "role": "x"},
                                  "panel": {"kind": "single", "role": "t"}, "table": {"rule": "┄", "role": "t"}},
                      "arrange": cell_arrange()})


# ------------------------------------------------------------------------------------------------ klingon
def zig(x0, x1, y, depth, teeth, d):
    step = (x1 - x0) / teeth
    pts = []
    for i in range(teeth + 1):
        pts += [r1(x0 + i * step), y + (depth * d if i % 2 else 0)]
    return pts


def klingon():
    top = [20, 14] + zig(236, 1580, 84, 26, 36, 1) + [1580, 14]
    bot = zig(236, 1580, 830, 26, 36, -1) + [1580, 886, 236, 886]
    f = [{"type": "polygon", "id": "topplate", "points": top, "fill": "@t", "stroke": "@p", "width": 2},
         {"type": "polygon", "id": "botplate", "points": bot, "fill": "@t", "stroke": "@p", "width": 2},
         {"type": "polygon", "id": "blade1", "points": [20, 14, 230, 14, 150, 104, 20, 300], "fill": "@x"},
         {"type": "polygon", "id": "blade2", "points": [20, 300, 150, 104, 190, 330, 20, 620], "fill": "@p"},
         {"type": "polygon", "id": "blade3", "points": [20, 620, 190, 330, 200, 700, 20, 886], "fill": "@s", "opacity": 0.9},
         txt("k1", 262, 46, "{ship}   //   {mode|upper}", 42, "@x"), txt("k2", 1570, 46, "{sd|%.1f}", 38, "@x", "right"),
         txt("k3", 262, 862, {"by": "alert", "map": {"red": "HULL {hull|%d}   CORE {core|%d}   LOCK {lock}   BATTLE STATIONS"}, "default": "HULL {hull|%d}   CORE {core|%d}   LOCK {lock}   READY"}, 32, "@x")]
    for i in range(1, 5):
        f.append({"type": "line", "id": "scratch%d" % i, "x1": 300 + i * 260, "y1": 120 + (i % 2) * 40, "x2": 340 + i * 260, "y2": 170 + (i % 2) * 40,
                  "stroke": "@r", "width": 2, "opacity": 0, "motion": {"kind": "flicker", "dur": r1(0.9 + i * 0.4), "delay": r1(i * 0.7), "amount": 0.8, "steps": 2}})
    return base("klingon", "Klingon", "Black, blood red and dull gold; hard jagged plates, blade motifs and an angular tactical plot instead of a dish.", "klingon",
                {"family": "Teko", "weight": "600", "files": [{"family": "Teko", "path": "fonts/Teko-VF.ttf", "weight": "300 700"}], "tscale": 1.0, "ctscale": 0.78},
                pal("#c1121f #8a8d93 #240709 #3a0a0f #c9a84c #e63946 #d4b86a #050102".split(), "#ff2a2a #b0b4ba #4a0a0c #5a0d10 #ffd24a #ff5a5a #ffe08a #120204".split()),
                frame=f, sharp=True, bloom=0.5, density=1.0, alert_edge={"color": "#ff2020", "width": 8, "r": 0},
                nav={"items": nav_items([("SCAN", "x"), ("POWER", "r"), ("WEAPONS", "p"), ("DAMAGE", "s"), ("OPS", "k")]),
                     "x": 30, "y": 340, "w": 160, "h": 58, "dy": 72, "r": 0, "size": 34, "align": "left", "skewX": 10, "color": "#080203"},
                log={"x": 30, "y": 722, "w": 160, "h": 54, "r": 0, "role": "x", "size": 28, "align": "left", "skewX": 10, "label": {"shrink": "LOG  <", "expand": "LOG  >"}},
                port={"layout": "stacked", "compact": PORT_C, "rect": PORT, "expanded": PORT_X, "frame": {"role": "x", "r": 0, "width": 3, "glow": 0.1, "inset": 5}},
                widgets=widgets(bar={"h": 14, "r": 0, "glow": 0}, button={"h": 52, "r": 0, "skewX": 10}, panel={"kind": "chamfer"},
                                radar={"kind": "hex", "rings": 4, "color": "@x"}, viewscreen={"frame": "rect", "r": 0, "width": 3, "role": "x"}),
                effects={"bloom": 0.5}, arrange_wide=True,
                cell={"margin": {"top": 1, "bottom": 1, "left": 0, "right": 0},
                      "frame": [{"op": "strip", "edge": "top", "size": 1, "chars": "▼▲", "role": "t"}, {"op": "strip", "edge": "bottom", "size": 1, "chars": "▲▼", "role": "t"},
                                {"op": "text", "edge": "top", "align": "left", "text": "{ship} // {mode|upper}", "role": "x"},
                                {"op": "text", "edge": "bottom", "align": "left", "text": "HULL {hull|%d} CORE {core|%d} LOCK {lock}", "role": "x"}],
                      "nav": {"items": nav_items([("SCAN", "x"), ("POWER", "r"), ("WEAPONS", "p"), ("DAMAGE", "s"), ("OPS", "k")]), "width": 12, "style": "slant", "marker": "◢", "min_cols": 100},
                      "log": {"shrink": "LOG <", "expand": "LOG >", "role": "x"}, "port": {"border": "heavy", "role": "x"},
                      "widgets": {"bar": {"full": "▰", "empty": "▱", "gradient": [[0, "p"], [1, "x"]]}, "button": {"left": "◥", "right": "◤", "role": "x"},
                                  "panel": {"kind": "heavy", "role": "p"}, "table": {"rule": "━", "role": "t"}},
                      "arrange": cell_arrange()})


# ------------------------------------------------------------------------------------------------ romulan
def romulan():
    f = [{"type": "path", "id": "w1", "d": "M 20 890 C 6 640, 6 360, 20 120 S 90 18, 240 14 S 900 8, 1150 12", "stroke": "@p", "width": 3, "fill": "none", "opacity": 0.9, "glow": 0.25},
         {"type": "path", "id": "w2", "d": "M 30 880 C 16 640, 16 380, 28 150 S 80 44, 200 30", "stroke": "@t", "width": 2, "fill": "none", "opacity": 0.7, "glow": 0.25},
         {"type": "path", "id": "w3", "d": "M 1585 884 C 1300 890, 900 886, 40 888", "stroke": "@p", "width": 2, "fill": "none", "opacity": 0.6, "glow": 0.25},
         {"type": "polygon", "id": "plate", "points": [1180, 14, 1570, 14, 1550, 62, 1160, 62], "fill": "@x", "glow": 0.1},
         txt("rt1", 1200, 40, "{ship}  //  {mode|upper}", 28, "#0a0a05"), txt("rt2", 260, 40, "SD {sd|%.1f}", 26, "@k"),
         txt("rb1", 250, 862, "CORE {core|%d}   HULL {hull|%d}   LOCK {lock}   ALERT {alert|upper}", 24, "@k"),
         {"type": "rect", "id": "rail", "x": 760, "y": 868, "w": 800, "h": 2, "fill": "@x", "opacity": 0.7}]
    return base("romulan", "Romulan", "Near-black green, cold green and amber; long swept asymmetric curves like folded wings and a slow cloaking shimmer.", "romulan",
                {"family": "Rajdhani", "weight": "700", "files": [{"family": "Rajdhani", "path": "fonts/Rajdhani-Medium.ttf", "weight": "500"}, {"family": "Rajdhani", "path": "fonts/Rajdhani-Bold.ttf", "weight": "700"}], "tscale": 1.0, "ctscale": 1.0},
                pal("#4fe39a #9fd9b8 #2f9f78 #1f6a52 #e8a63a #c47a2c #7fc7a5 #020805".split(), "#ff7a3a #ffb48a #c4542a #7a2a18 #ffcf5a #ff5a2a #ffa070 #0e0502".split()),
                frame=f, sharp=True, bloom=0.7, density=1.0, alert_edge={"color": "#ff7a3a", "width": 8, "r": 6},
                nav={"items": nav_items([("SENSORS", "p"), ("POWER", "x"), ("WEAPONS", "t"), ("DAMAGE", "q"), ("OPS", "r")]),
                     "x": 36, "y": 220, "w": 160, "h": 52, "dy": 66, "dx": 6, "r": 3, "size": 26, "align": "left", "skewX": -14, "color": "#021008",
                     "marker": {"x": 20, "y": 224, "w": 6, "h": 44, "fill": "@x"}},
                log={"x": 36, "y": 586, "w": 170, "h": 50, "r": 3, "role": "x", "size": 24, "align": "left", "skewX": -14, "label": {"shrink": "LOG  <  SMALL", "expand": "LOG  >  EXPAND"}},
                port={"layout": "stacked", "compact": PORT_C, "rect": PORT, "expanded": PORT_X, "frame": {"role": "p", "r": 4, "width": 2, "glow": 0.3, "inset": 4}},
                widgets=widgets(bar={"h": 10, "r": 2, "glow": 0.3}, button={"h": 48, "r": 3, "skewX": -14}, radar={"kind": "wing", "rings": 4, "color": "@x"},
                                viewscreen={"frame": "rect", "r": 4, "width": 2, "role": "p", "glow": 0.3}),
                effects={"bloom": 0.7, "cloak_shimmer": 0.6},
                cell={"margin": {"top": 1, "bottom": 1, "left": 0, "right": 0},
                      "frame": [{"op": "strip", "edge": "top", "size": 1, "chars": "╱", "gradient": [[0, "t"], [1, "p"]]}, {"op": "strip", "edge": "bottom", "size": 1, "chars": "╲", "gradient": [[0, "p"], [1, "t"]]},
                                {"op": "text", "edge": "top", "align": "right", "text": "{ship} // {mode|upper}", "role": "x"},
                                {"op": "text", "edge": "bottom", "align": "left", "text": "CORE {core|%d} HULL {hull|%d} LOCK {lock}", "role": "k"}],
                      "nav": {"items": nav_items([("SENSORS", "p"), ("POWER", "x"), ("WEAPONS", "t"), ("DAMAGE", "q"), ("OPS", "r")]), "width": 12, "style": "slant", "marker": "▌", "min_cols": 100},
                      "log": {"shrink": "LOG <", "expand": "LOG >", "role": "x"}, "port": {"border": "single", "role": "p"},
                      "widgets": {"bar": {"full": "▓", "empty": "░", "gradient": [[0, "t"], [1, "p"]]}, "button": {"left": "‹", "right": "›", "role": "x"},
                                  "panel": {"kind": "single", "role": "p"}, "table": {"rule": "─", "role": "t"}},
                      "arrange": cell_arrange()})


# ------------------------------------------------------------------------------------------------ tos
def tos():
    f = [{"type": "rect", "id": "bandtop", "x": 14, "y": 10, "w": 1572, "h": 92, "r": 18, "fill": "@t", "stroke": "#14161a", "width": 4},
         {"type": "rect", "id": "bandbot", "x": 236, "y": 826, "w": 1350, "h": 64, "r": 18, "fill": "@t", "stroke": "#14161a", "width": 4},
         {"type": "rect", "id": "bandleft", "x": 14, "y": 110, "w": 214, "h": 780, "r": 18, "fill": "@t", "stroke": "#14161a", "width": 4}]
    for i in range(23):
        f.append({"type": "circle", "id": "rv%d" % i, "x": 30 + i * 70, "y": 22, "r": 4, "fill": "#9aa0a6", "stroke": "#3a3e43", "width": 1})
    roles = ["p", "s", "q", "t", "r"]

    def lamps(x, y, cols, rows, gap, seed):
        for rr in range(rows):
            for cc in range(cols):
                k = (rr * cols + cc + seed) % len(roles)
                d = {"type": "rect", "id": "lamp%d_%d_%d" % (seed, rr, cc), "x": x + cc * gap, "y": y + rr * gap, "w": gap - 6, "h": gap - 6, "r": 5,
                     "fill": "@" + roles[k], "stroke": "#111", "width": 2}
                if (rr * 7 + cc * 3 + seed) % 3 != 0:
                    d["motion"] = {"kind": "blink", "dur": r1(0.4 + ((rr * 5 + cc * 3 + seed) % 7) * 0.23), "delay": r1(((rr + cc * 2) % 5) * 0.31), "amount": 0.82, "steps": 1}
                f.append(d)
    lamps(250, 28, 14, 2, 30, 1)
    lamps(250, 836, 8, 1, 30, 2)
    f += [txt("tt1", 700, 54, "BRIDGE  -  {mode|upper}", 34, "@x"), txt("tt2", 1570, 54, "STARDATE {sd|%.1f}", 28, "@k", "right"),
          txt("tb1", 520, 858, {"by": "alert", "map": {"red": "HULL {hull|%d}   CORE {core|%d}   LOCK {lock}   RED ALERT"}, "default": "HULL {hull|%d}   CORE {core|%d}   LOCK {lock}   ALL STATIONS NORMAL"}, 24, "@x")]
    dials = [("d1", 70, 600, "$t.core", "q"), ("d2", 168, 600, "$t.hull", "q"), ("d3", 70, 700, "$t.power.shields", "s"), ("d4", 168, 700, "$t.power.warp", "p")]
    for id_, x, y, var, role in dials:
        f += [{"type": "circle", "id": id_ + "f", "x": x, "y": y, "r": 50, "fill": "#1a1d20", "stroke": "#6c7178", "width": 4},
              {"type": "arc", "id": id_ + "a", "x": x, "y": y, "r0": 34, "r1": 42, "a0": 225, "a1": 495, "fill": "#2a2e32"},
              {"type": "arc", "id": id_ + "g", "x": x, "y": y, "r0": 34, "r1": 42, "a0": 225, "a1": 330, "fill": "@" + role,
               "bind": {"a1": "225 + 270 * clamp(%s, 0, 100) / 100" % var}},
              {"type": "line", "id": id_ + "n", "x1": x, "y1": y, "x2": x, "y2": y - 38, "stroke": "#f5f1e6", "width": 4,
               "bind": {"rotation": "-135 + 270 * clamp(%s, 0, 100) / 100" % var}},
              {"type": "circle", "id": id_ + "c", "x": x, "y": y, "r": 7, "fill": "#f5f1e6"}]
    for i in range(4):
        f += [{"type": "rect", "id": "tg%db" % i, "x": 38 + i * 48, "y": 770, "w": 22, "h": 40, "r": 6, "fill": "#15181b", "stroke": "#555a60", "width": 2},
              {"type": "rect", "id": "tg%dl" % i, "x": 44 + i * 48, "y": 774, "w": 10, "h": 22, "r": 4, "fill": "@x"}]
    return base("tos", "TOS bridge", "A 1960s bridge console: grey riveted panels, chunky primary-colour buttons, stepped lamp rows, big dials and a flat CRT viewscreen.", "tos",
                {"family": "Orbitron", "weight": "700", "files": [{"family": "Orbitron", "path": "fonts/Orbitron-VF.ttf", "weight": "400 900"}], "tscale": 0.78, "ctscale": 0.85},
                pal("#e8372c #f2c230 #34393e #2f6fd6 #f5f1e6 #2aa75b #9fd0ff #1e2125".split(), "#ff2a1f #ff8a00 #3a2a2a #b3202a #ffd9d0 #ff5a2a #ffb0a0 #2a1a1a".split()),
                frame=f, sharp=False, bloom=0.15, density=1.0, alert_edge={"color": "#ff2a1f", "width": 8, "r": 18},
                nav={"items": nav_items([("SENSORS", "p"), ("POWER", "s"), ("WEAPONS", "q"), ("DAMAGE", "r"), ("OPS", "t")]),
                     "x": 26, "y": 130, "w": 190, "h": 58, "dy": 76, "r": 14, "size": 24, "color": "#f5f1e6", "stroke": "#14161a"},
                log={"x": 26, "y": 516, "w": 190, "h": 54, "r": 14, "role": "x", "size": 22, "color": "#111", "label": {"shrink": "LOG: SMALL", "expand": "LOG: LARGE"}},
                port={"layout": "stacked", "compact": PORT_C, "rect": PORT, "expanded": PORT_X, "frame": {"role": "x", "r": 10, "width": 4, "glow": 0, "inset": 6}},
                widgets=widgets(bar={"h": 20, "r": 6, "glow": 0}, button={"h": 52, "r": 14}, panel={"kind": "box"}, viewscreen={"frame": "round", "r": 10, "width": 4, "role": "x"}),
                effects={"bloom": 0.15, "crt": 1.0, "grain": 0.3},
                cell={"margin": {"top": 1, "bottom": 1, "left": 0, "right": 0},
                      "frame": [{"op": "strip", "edge": "top", "size": 1, "chars": "●○", "role": "p"}, {"op": "rivets", "edge": "top", "every": 6, "chars": "·", "role": "s"},
                                {"op": "strip", "edge": "bottom", "size": 1, "chars": "●○", "role": "s"},
                                {"op": "text", "edge": "top", "align": "center", "text": "BRIDGE - {mode|upper}", "role": "x"},
                                {"op": "text", "edge": "bottom", "align": "left", "text": "HULL {hull|%d} CORE {core|%d} {alert|upper}", "role": "x"}],
                      "nav": {"items": nav_items([("SENSORS", "p"), ("POWER", "s"), ("WEAPONS", "q"), ("DAMAGE", "r"), ("OPS", "t")]), "width": 12, "style": "box", "marker": "■", "min_cols": 100},
                      "log": {"shrink": "LOG: SMALL", "expand": "LOG: LARGE", "role": "x"}, "port": {"border": "double", "role": "x"},
                      "widgets": {"bar": {"full": "■", "empty": "□", "gradient": [[0, "q"], [1, "s"]]}, "button": {"left": "[", "right": "]", "role": "p"},
                                  "panel": {"kind": "double", "role": "t"}, "table": {"rule": "═", "role": "t"}},
                      "arrange": cell_arrange()})


# ------------------------------------------------------------------------------------------------ ferengi
def glyph(seed, x, y, s):
    """script-like glyph: 2-3 cubic strokes from a seeded LCG, expanded to path data (the generator is NOT in the pack)."""
    n = seed

    def rnd():
        nonlocal n
        n = (n * 1103515245 + 12345) % 2147483648
        return n / 2147483648
    d = []
    for _ in range(2 + int(rnd() * 2)):
        x0, y0 = rnd() * s * 0.8, rnd() * s
        x1, y1 = rnd() * s, rnd() * s
        c1 = ((rnd() - 0.2) * s * 1.2, (rnd() - 0.2) * s * 1.2)
        c2 = ((rnd() - 0.2) * s * 1.2, (rnd() - 0.2) * s * 1.2)
        d.append("M %.1f %.1f C %.1f %.1f, %.1f %.1f, %.1f %.1f" % (x + x0, y + y0, x + c1[0], y + c1[1], x + c2[0], y + c2[1], x + x1, y + y1))
    return " ".join(d)


def ferengi():
    f = [{"type": "rect", "id": "fr1", "x": 10, "y": 8, "w": 1580, "h": 884, "r": 46, "stroke": "@p", "width": 4, "fill": "none", "glow": 0.15},
         {"type": "rect", "id": "fr2", "x": 24, "y": 22, "w": 1552, "h": 856, "r": 34, "stroke": "@t", "width": 2, "fill": "none"}]
    for i, d in enumerate(["M 44 140 C 44 70, 80 44, 150 44 C 110 70, 100 100, 114 140", "M 1556 140 C 1556 70, 1520 44, 1450 44 C 1490 70, 1500 100, 1486 140",
                           "M 44 760 C 44 830, 80 856, 150 856 C 110 830, 100 800, 114 760", "M 1556 836 C 1556 850, 1530 856, 1496 856 C 1518 848, 1526 842, 1524 836"]):
        f.append({"type": "path", "id": "fil%d" % (i + 1), "d": d, "stroke": "@x", "width": 3, "fill": "none"})
    f += [{"type": "path", "id": "orn1", "d": "M 330 38 C 600 20, 1000 20, 1270 38", "stroke": "@t", "width": 2, "fill": "none"},
          txt("f1", 800, 60, {"by": "mode", "map": {"sensors": "ENDEAVOUR OPS  -  SENSORS", "power": "ENDEAVOUR OPS  -  ENGINEERING", "tactical": "ENDEAVOUR OPS  -  TACTICAL", "ops": "ENDEAVOUR OPS  -  OPERATIONS"},
                              "default": "ENDEAVOUR OPS  -  SHIP STATUS / DAMAGE"}, 36, "@x", "center"),
          txt("f2", 1410, 100, "SD {sd|%.1f}", 20, "@k", "right")]
    for i in range(1, 31):
        f.append({"type": "path", "id": "gly%d" % i, "d": glyph(7 + i * 31, 250 + (i - 1) * 36, 86, 22), "stroke": "@x" if i % 5 == 0 else "@t", "width": 2, "fill": "none", "opacity": 0.8})
    f.append(txt("f3", 250, 862, "HULL {hull|%d}%   CORE {core|%d}%   LOCK {lock}", 22, "@k"))
    for i, name in enumerate(["warp", "impulse", "shields", "weapons", "sensors", "life"], 1):
        y = 500 + (i - 1) * 36
        f += [{"type": "path", "id": "gly_m%d" % i, "d": glyph(900 + i * 17, 46, y - 12, 24), "stroke": "@x", "width": 2, "fill": "none", "opacity": 0.9},
              {"type": "rect", "id": "mt%d" % i, "x": 82, "y": y, "w": 120, "h": 6, "r": 3, "fill": "#2a0f16"},
              {"type": "rect", "id": "mf%d" % i, "x": 82, "y": y, "w": 10, "h": 6, "r": 3, "fill": "@p", "glow": 0.2, "bind": {"w": "max(6, $t.power.%s * 1.2)" % name}}]
    return base("ferengi", "Ferengi", "Warm gold, amber and bronze on deep maroon: organic rounded forms, an ornate double frame, filigree and a band of script-like glyphs.", "ferengi",
                {"family": "Cinzel", "weight": "600", "files": [{"family": "Cinzel", "path": "fonts/Cinzel-VF.ttf", "weight": "400 900"}], "tscale": 0.84, "ctscale": 0.78},
                pal("#d4a017 #e8c872 #8c5a2b #7a2236 #f0d98c #b5651d #e6b655 #12060a".split(), "#e0561c #f0a060 #7a2a18 #6a1010 #ffd9a0 #e0561c #ffb070 #1a0605".split()),
                frame=f, sharp=False, bloom=0.35, density=1.0, alert_edge={"color": "#e0561c", "width": 8, "r": 46},
                nav={"items": nav_items([("SENSORS", "p"), ("ENGINEERING", "s"), ("TACTICAL", "r"), ("DAMAGE CONTROL", "x"), ("OPERATIONS", "k")]),
                     "x": 40, "y": 170, "w": 180, "h": 42, "dy": 48, "r": 21, "size": 17, "align": "center", "color": "#1a0508"},
                log={"x": 40, "y": 420, "w": 180, "h": 44, "r": 22, "role": "x", "size": 18, "color": "#1a0508", "label": {"shrink": "LOG -", "expand": "LOG +"}},
                port={"layout": "stacked", "compact": PORT_C, "rect": PORT, "expanded": PORT_X, "frame": {"role": "p", "r": 14, "width": 3, "glow": 0.1, "inset": 5}},
                widgets=widgets(bar={"h": 10, "r": 5, "track": "#2a0f16", "glow": 0.2}, button={"h": 42, "r": 21}, radar={"kind": "dish", "rings": 4, "color": "@x"},
                                viewscreen={"frame": "ornate", "r": 36, "width": 5, "role": "p", "glow": 0.3}),
                effects={"bloom": 0.35},
                cell={"margin": {"top": 1, "bottom": 1, "left": 0, "right": 0},
                      "frame": [{"op": "strip", "edge": "top", "size": 1, "chars": "~", "role": "t"}, {"op": "strip", "edge": "bottom", "size": 1, "chars": "~", "role": "t"},
                                {"op": "corner", "corner": "tl", "style": "double", "role": "p"}, {"op": "corner", "corner": "bl", "style": "double", "role": "p"},
                                {"op": "text", "edge": "top", "align": "center", "text": "ENDEAVOUR OPS - {mode|upper}", "role": "x"},
                                {"op": "text", "edge": "bottom", "align": "left", "text": "HULL {hull|%d}% CORE {core|%d}% LOCK {lock}", "role": "k"}],
                      "nav": {"items": nav_items([("SENSORS", "p"), ("ENGINEERING", "s"), ("TACTICAL", "r"), ("DAMAGE", "x"), ("OPS", "k")]), "width": 14, "style": "box", "marker": "◆", "min_cols": 100},
                      "log": {"shrink": "LOG -", "expand": "LOG +", "role": "x"}, "port": {"border": "double", "role": "p"},
                      "widgets": {"bar": {"full": "█", "empty": "░", "gradient": [[0, "t"], [1, "p"]]}, "button": {"left": "(", "right": ")", "role": "x"},
                                  "panel": {"kind": "round", "role": "t"}, "table": {"rule": "─", "role": "t"}},
                      "arrange": cell_arrange()})


# alert recolour per theme: the Lua themes the owner likes recolour fully; romulan and ferengi only the edge (they stay green on a red-alert ship); klingon is already red, so full but brighter and pulsing
RECOLOUR = {"tng": "full", "soft": "full", "ops": "full", "tos": "full", "klingon": "full", "romulan": "edge", "ferengi": "edge", "frontier": "full"}
# red alert pulses in every theme; each theme may tune the rate and depth (cells never go faster than one cycle per second)
PULSE = {"tng": {"enabled": True, "period_ms": 1000, "depth": 0.35, "yellow": "gentle"}, "soft": {"enabled": True, "period_ms": 1400, "depth": 0.25, "yellow": "gentle"},
         "ops": {"enabled": True, "period_ms": 1000, "depth": 0.4, "yellow": "gentle"}, "tos": {"enabled": True, "period_ms": 800, "depth": 0.45, "yellow": "gentle"},
         "klingon": {"enabled": True, "period_ms": 800, "depth": 0.5, "yellow": "gentle"}, "romulan": {"enabled": True, "period_ms": 1400, "depth": 0.3, "yellow": "gentle"},
         "ferengi": {"enabled": True, "period_ms": 1200, "depth": 0.3, "yellow": "gentle"}, "frontier": {"enabled": True, "period_ms": 1000, "depth": 0.4, "yellow": "gentle"}}
# ship-wide alert ambience (every screen aboard) and the hit shake, per theme
AMBIENT = {"tng": {"enabled": True, "strength": 0.25, "scope": "frame+hue"}, "soft": {"enabled": True, "strength": 0.2, "scope": "frame"}, "ops": {"enabled": True, "strength": 0.3, "scope": "frame+hue"},
           "tos": {"enabled": True, "strength": 0.3, "scope": "frame+hue"}, "klingon": {"enabled": True, "strength": 0.3, "scope": "frame+hue"}, "romulan": {"enabled": True, "strength": 0.2, "scope": "frame"},
           "ferengi": {"enabled": True, "strength": 0.2, "scope": "frame"}, "frontier": {"enabled": True, "strength": 0.3, "scope": "frame+hue"}}
SHAKE = {"tng": {"enabled": True, "scale": 1.0}, "soft": {"enabled": True, "scale": 0.6}, "ops": {"enabled": True, "scale": 1.0}, "tos": {"enabled": True, "scale": 1.2},
         "klingon": {"enabled": True, "scale": 1.4}, "romulan": {"enabled": True, "scale": 0.9}, "ferengi": {"enabled": True, "scale": 0.8}, "frontier": {"enabled": True, "scale": 1.3}}
ALERT_POS = {"tng": (20, 640, 190, 60, 30), "soft": (30, 570, 180, 48, 6), "ops": (30, 388, 190, 36, 3), "klingon": (30, 790, 160, 50, 0), "romulan": (36, 650, 170, 50, 3),
             "tos": (1380, 30, 190, 50, 14), "ferengi": (40, 476, 180, 44, 22), "frontier": (26, 540, 190, 52, 3)}


def finish(t):
    """Turn the per-theme sketch (stacked rectangles, old cell dict) into the final format: the wide side layout is primary
    (`port`, `content`, `slots`, `arrange`), the narrow layout goes under `stacked`; arrangements for all fourteen built-in
    screens in both layouts and both classes; the cell rendition from gen_cells; the alert control."""
    import gen_cells as GC
    tid = t["id"].split("-grand")[0] if t["id"].startswith("frontier") else t["id"]
    stacked_v, wide_v = GC.VARIANT_OF[tid]
    t.pop("arrange_wide", None)
    old = t["port"]
    t["stacked"] = {"port": {"compact": old["compact"], "rect": old["rect"], "expanded": old["expanded"]}, "content": {"rect": CONTENT},
                    "slots": GC.generic_slots(stacked_v, CONTENT), "arrange": GC.gpu_arrange(stacked_v, CONTENT)}
    t["port"] = {"side": "left", "max_cols": 80, "compact": PORT_SC, "rect": PORT_S, "expanded": PORT_SX, "frame": old["frame"]}
    t["content"] = {"rect": CONTENT_S}
    t["slots"] = GC.generic_slots(wide_v, CONTENT_S)
    t["arrange"] = GC.gpu_arrange(wide_v, CONTENT_S)
    t["type"] = {"mono": 16}
    t["alert_recolour"] = RECOLOUR[tid]
    t["alert_pulse"] = PULSE[tid]
    t["alert_ambient"] = AMBIENT[tid]
    t["hit_shake"] = SHAKE[tid]
    x, y, w, h, r = ALERT_POS[tid]
    t["alert_control"] = {"x": x, "y": y, "w": w, "h": h, "r": r, "size": 22, "role": "r", "align": "center", "style": "pill", "label": "ALERT {alert|upper}", "color": "@bg"}
    cell = GC.CELLS[tid]()
    cell["arrange"] = GC.cell_arrange(wide_v)
    cell["stacked_arrange"] = GC.cell_arrange(stacked_v)
    t["cell"] = cell
    t.pop("slots_wide", None)
    return t


# ------------------------------------------------------------------------------------------------ test themes (not built into any client)
def rivets(y, x0, x1, step, id_):
    return [{"type": "circle", "id": "%s%d" % (id_, i), "x": x, "y": y, "r": 4, "fill": "#8b949c", "stroke": "#14161a", "width": 1}
            for i, x in enumerate(range(x0, x1, step))]


def hazard(id_, x0, x1, y, h, step=28):
    """alternating diagonal hazard stripes (expanded to plain polygons)"""
    out = [{"type": "rect", "id": id_ + "bg", "x": x0, "y": y, "w": x1 - x0, "h": h, "fill": "#14161a"}]
    x = x0
    i = 0
    while x + step < x1:
        out.append({"type": "polygon", "id": "%s%d" % (id_, i), "points": [x, y + h, x + step // 2, y + h, x + step // 2 + h // 2, y, x + h // 2, y], "fill": "@p"})
        x += step
        i += 1
    return out


def frontier():
    f = [{"type": "rect", "id": "top", "x": 14, "y": 10, "w": 1572, "h": 84, "r": 4, "fill": "@t", "stroke": "@q", "width": 3},
         {"type": "rect", "id": "left", "x": 14, "y": 112, "w": 214, "h": 778, "r": 4, "fill": "@t", "stroke": "@q", "width": 3},
         {"type": "rect", "id": "bottom", "x": 236, "y": 826, "w": 1350, "h": 64, "r": 4, "fill": "@t", "stroke": "@q", "width": 3},
         {"type": "line", "id": "seam1", "x1": 14, "y1": 52, "x2": 1586, "y2": 52, "stroke": "@q", "width": 2, "opacity": 0.7},
         {"type": "line", "id": "seam2", "x1": 120, "y1": 112, "x2": 120, "y2": 890, "stroke": "@q", "width": 2, "opacity": 0.5}]
    f += hazard("hz_top", 14, 1586, 96, 14)
    f += hazard("hz_bot", 236, 1586, 810, 14)
    f += rivets(22, 30, 1590, 70, "rv_t") + rivets(878, 30, 1590, 70, "rv_b")
    f += [{"type": "circle", "id": "rv_l%d" % i, "x": 26, "y": 140 + i * 90, "r": 4, "fill": "#8b949c", "stroke": "#14161a", "width": 1} for i in range(8)]
    f += [txt("t1", 40, 44, "{ship}", 34, "@x", weight="700"), txt("t2", 520, 44, "{class}   //   {mode|upper}", 26, "@s"),
          txt("t3", 1570, 44, "SD {sd|%.1f}", 26, "@k", "right"),
          txt("b1", 250, 864, {"by": "alert", "map": {"red": "HULL {hull|%d}%   CORE {core|%d}%   LOCK {lock}   ** ALERT **"}, "default": "HULL {hull|%d}%   CORE {core|%d}%   LOCK {lock}   HAULING"}, 24, "@x"),
          {"type": "rect", "id": "plate_stamp", "x": 30, "y": 760, "w": 182, "h": 110, "r": 3, "fill": "none", "stroke": "@p", "width": 3, "opacity": 0.8},
          txt("stamp", 120, 806, "FRONTIER", 26, "@p", "center", weight="700"), txt("stamp2", 120, 840, "INDEPENDENT TRADER", 14, "@s", "center")]
    cell = {"margin": {"top": 1, "bottom": 1, "left": 0, "right": 0},
            "frame": [{"op": "strip", "edge": "top", "size": 1, "chars": "▚▞", "role": "p"}, {"op": "strip", "edge": "bottom", "size": 1, "chars": "▞▚", "role": "p"},
                      {"op": "rivets", "edge": "top", "every": 8, "chars": "o", "role": "s"},
                      {"op": "text", "edge": "top", "align": "left", "text": "{ship} / {class}", "role": "x"},
                      {"op": "text", "edge": "bottom", "align": "left", "text": "HULL {hull|%d} CORE {core|%d} LOCK {lock} {alert|upper}", "role": "x"}],
            "nav": {"items": nav_items([("NAV", "x"), ("POWER", "p"), ("TAC", "s"), ("DAMAGE", "q"), ("OPS", "k")]), "width": 12, "style": "box", "marker": "▐", "min_cols": 100},
            "log": {"shrink": "LOG -", "expand": "LOG +", "role": "x"}, "port": {"border": "heavy", "role": "x"},
            "widgets": {"bar": {"full": "▰", "empty": "▱", "gradient": [[0, "p"], [1, "x"]]}, "button": {"left": "[", "right": "]", "role": "x"},
                        "panel": {"kind": "heavy", "role": "s"}, "table": {"rule": "─", "role": "q"}},
            "arrange": cell_arrange()}
    return base("frontier", "Frontier trader", "A rough independent trader look for the SS Booty King: dark steel, rust-orange, hazard stripes, riveted plates and utilitarian amber cells. A test theme that no client embeds.", "frontier",
                {"family": "Barlow Condensed", "weight": "600", "tscale": 1.0, "ctscale": 0.9, "files": [{"family": "Barlow Condensed", "path": "fonts/BarlowCondensed-SemiBold.ttf", "weight": "600"}]},
                pal("#d9622b #9aa3ab #2b3036 #4a5560 #ffb000 #c0392b #e6a23c #0d0f11".split(), "#ff3b1f #c9a0a0 #3a1c1c #5a2a2a #ffd24a #ff2a1f #ff9a5a #140808".split()),
                frame=f, sharp=True, bloom=0.2, density=1.0, alert_edge={"color": "#ff3b1f", "width": 8, "r": 4},
                nav={"items": nav_items([("NAV", "x"), ("POWER", "p"), ("TAC", "s"), ("DAMAGE", "q"), ("OPS", "k")]),
                     "x": 26, "y": 130, "w": 190, "h": 52, "dy": 64, "r": 3, "size": 28, "align": "left", "color": "#0d0f11", "stroke": "#14161a"},
                log={"x": 26, "y": 470, "w": 190, "h": 52, "r": 3, "role": "x", "size": 26, "align": "left", "color": "#0d0f11", "label": {"shrink": "LOG - SHRINK", "expand": "LOG - EXPAND"}},
                port={"layout": "stacked", "compact": PORT_C, "rect": PORT, "expanded": PORT_X, "frame": {"role": "x", "r": 3, "width": 3, "glow": 0, "inset": 5}},
                widgets=widgets(bar={"h": 16, "r": 2, "glow": 0}, button={"h": 48, "r": 3}, panel={"kind": "box"}, viewscreen={"frame": "rect", "r": 3, "width": 3, "role": "p"}),
                effects={"bloom": 0.2, "grain": 0.25}, cell=cell)


def frontier_grand():
    """The same look with a heavy weathering layer (scratches, seams, rust) and arrangements for all fourteen built-in screens:
    about 170 KiB, to force the HTTPS delivery path. Everything stays inside the limits (<= 256 shapes, paths <= 8 KiB)."""
    import random
    rnd = random.Random(1701)
    t = finish(frontier())
    t["id"], t["title"], t["name"] = "frontier-grand", "Frontier trader (grand)", "frontier-grand"
    t["description"] = "frontier with a weathering layer (scratches, panel seams, rust blooms) and per-screen arrangements for all fourteen built-in screens: large on purpose, to exercise the HTTPS delivery path."
    fr = t["frame"][:]
    n_extra = 256 - len(fr)
    for i in range(n_extra):
        kind = "scratch" if i % 3 else "rust"
        x, y = rnd.uniform(1030, 1570), rnd.uniform(100, 820)
        pts = []
        d = ["M %.1f %.1f" % (x, y)]
        for _ in range(115):
            x = min(1590, max(10, x + rnd.uniform(-9, 9) + (6 if kind == "scratch" else 0)))
            y = min(890, max(10, y + rnd.uniform(-9, 9)))
            d.append("L %.1f %.1f" % (x, y))
        fr.append({"type": "path", "id": "%s%d" % (kind, i), "d": " ".join(d), "stroke": "@q" if kind == "scratch" else "@r", "width": 1 if kind == "scratch" else 2,
                   "fill": "none", "opacity": 0.35 if kind == "scratch" else 0.25, "z": -4})
    t["frame"] = fr
    return t


def klingon_101():
    t = finish(klingon())
    t["version"] = "1.0.1"
    t["title"] = "Klingon (1.0.1: override test)"
    t["frame"].append(txt("ver", 262, 78, "1.0.1 OVERRIDE TEST", 22, "@x"))
    t["cell"]["frame"].append({"op": "text", "edge": "bottom", "align": "right", "text": "v1.0.1", "role": "x"})
    return t


def write(name, doc, compact=False):
    b = (json.dumps(doc, separators=(",", ":"), ensure_ascii=False) if compact else json.dumps(doc, indent=1, ensure_ascii=False)) + "\n"
    with open(os.path.join(OUT, name), "wb") as fh:
        fh.write(b.encode())
    return hashlib.sha256(b.encode()).hexdigest(), len(b.encode())


def main():
    sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
    import cmcp_ref as ref
    os.makedirs(OUT, exist_ok=True)
    forms = [(f, False) for f in (tng, soft, ops, klingon, romulan, tos, ferengi)]
    docs = [(finish(f()), False, None) for f, _ in forms]
    docs += [(finish(frontier()), True, None), (frontier_grand(), True, None), (klingon_101(), False, "klingon-1.0.1")]
    index, hosting = [], {}
    for t, compact, fname in docs:
        name = fname or t["id"]
        gpu, cell = ref.split_theme(t)
        ent = {"id": t["id"], "kind": "theme", "version": t["version"], "renditions": {}}
        for form, doc, suffix in (("combined", t, ""), ("gpu", gpu, ".gpu"), ("cell", cell, ".cell")):
            sha, size = write(name + suffix + ".json", doc, compact)
            hosting[sha] = name + suffix + ".json"
            if form == "combined":
                ent["sha256"], ent["size"] = sha, size
            else:
                ent["renditions"][form] = {"sha256": sha, "size": size, "inline": size <= ref.THEME_LIMITS["inline_bytes"]}
        ent["inline"] = ent["size"] <= ref.THEME_LIMITS["inline_bytes"]
        index.append(ent)
    # the announce set: every reference theme, with klingon replaced by its 1.0.1 override, plus the two frontier test themes
    ann = [e for e in index if not (e["id"] == "klingon" and e["version"] == "1.0.0")]
    with open(os.path.join(OUT, "index.json"), "w") as fh:
        json.dump({"format": 1, "game": "frontier-space (reference)", "packs": ann}, fh, indent=1)
        fh.write("\n")
    with open(os.path.join(OUT, "hosting.json"), "w") as fh:
        json.dump({"description": "sha256 -> file name in examples/themes/, for a host that serves /cmcp/v1/blob/<sha256> (chapter 8)", "files": hosting}, fh, indent=1, sort_keys=True)
        fh.write("\n")
    print("wrote themes:", ", ".join("%s %s (%d B)" % (e["id"], e["version"], e["size"]) for e in index))


if __name__ == "__main__":
    main()
