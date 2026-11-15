#!/usr/bin/env python3
"""Generate examples/ (messages, packs, sprites, recipes, sound pack, transcripts).

    python3 tools/gen_examples.py

Numbers come from the real CobraMUSH dev game ("SS Booty King", Marauder class) as printed by
dmg stat, dmg team stat, power, pg arrays, op stat, tractor stat, srs and a passive scan.
The files are committed; validate them with tools/validate.py.
"""
import hashlib
import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from cmcp_ref import encode_frame  # noqa: E402
import crew_game as G  # noqa: E402
import crew_screens as CS  # noqa: E402

ROOT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..")
EX = os.path.join(ROOT, "examples")
MSG = os.path.join(EX, "messages")
for d in (MSG, os.path.join(EX, "packs", "fspace-std", "sprites"), os.path.join(EX, "packs", "fspace-sounds"),
          os.path.join(EX, "recipes"), os.path.join(EX, "transcripts")):
    os.makedirs(d, exist_ok=True)


def dump(path, obj):
    with open(path, "w") as f:
        json.dump(obj, f, indent=2, ensure_ascii=False)
        f.write("\n")


def msg(package, name, payload):
    dump(os.path.join(MSG, "%s--%s.json" % (package, name)), {"package": package, "payload": payload})


SHIP = "ss-booty-king"
EPOCH = 1


def data(seq, d, full, **kw):
    out = {"seq": seq, "ship": SHIP, "epoch": EPOCH, "full": full, "d": d}
    out.update(kw)
    return out


# ----------------------------------------------------------------------------- the pack (written first: its hash goes in Welcome)

def n(widget, id=None, props=None, bind=None, on=None, layout=None, children=None, fallback=None, show_if=None):
    o = {"widget": widget}
    if id:
        o["id"] = id
    for k, v in (("props", props), ("bind", bind), ("on", on), ("layout", layout), ("children", children),
                 ("fallback", fallback), ("show_if", show_if)):
        if v:
            o[k] = v
    return o


def col(children, gap=6, weight=None):
    lay = {"dir": "col", "gap": gap}
    if weight:
        lay["weight"] = weight
    return {"widget": "label", "props": {"text": ""}, "layout": lay, "children": children}


def row(children, gap=6, weight=None):
    lay = {"dir": "row", "gap": gap}
    if weight:
        lay["weight"] = weight
    return {"widget": "label", "props": {"text": ""}, "layout": lay, "children": children}


def btn(text, cmd, args=None, tone="accent", **kw):
    a = {"cmd": cmd}
    if args:
        a["args"] = args
    return n("button", props={"text": text, "tone": tone}, on={"click": a}, **kw)


SYS = "@Space.Ship.Status"
operations = {
    "title": "Operations", "console": "operations", "suggest_theme": "ops",
    "root": col([
        n("label", bind={"text": "'OPERATIONS  -  ' + upper(%s:name)" % SYS}, layout={"size": 28}),
        row([
            col([
                n("label", props={"text": "VESSEL"}),
                n("label", bind={"text": "'Name: ' + @Space.Ops.Stat:vessel.name"}),
                n("label", bind={"text": "'Class: ' + @Space.Ops.Stat:vessel.class"}),
                n("label", bind={"text": "'Transponder: ' + (@Space.Ops.Stat:transponder.on ? 'On  ' + @Space.Ops.Stat:transponder.code : 'Off')"}),
                n("label", bind={"text": "'Hatch: ' + upper(@Space.Ops.Stat:hatch)"}),
                n("label", bind={"text": "'Docking doors: ' + @Space.Ops.Stat:docking_doors"}),
                row([btn("HATCH", "hatch.toggle"),
                     btn("DOORS OPEN", "dock.doors", {"state": "open"}, show_if="@Space.Ops.Stat:docking_doors != 'not_present'"),
                     btn("DOORS CLOSE", "dock.doors", {"state": "close"}, show_if="@Space.Ops.Stat:docking_doors != 'not_present'")]),
            ], weight=1),
            col([
                n("label", props={"text": "TRACTOR BEAM"}),
                n("bar", id="tractor_integrity", props={"label": "Integrity"}, bind={"value": "@Space.Tractor:integrity_pct", "max": "100"}),
                n("label", bind={"text": "'Lock: ' + (has(@Space.Tractor:lock) ? @Space.Tractor:lock.name : 'none')"}),
                n("label", bind={"text": "'Destination: ' + (has(@Space.Tractor:destination) ? @Space.Tractor:destination.room : 'not set')"}),
                row([btn("LOCK", "tractor.lock", {"cid": "=$ui.cid"}), btn("ENGAGE", "tractor.engage"), btn("RESET", "tractor.reset")]),
            ], weight=1),
            col([
                n("label", props={"text": "CONTACTS"}),
                n("contact-picker", id="picker", bind={"contacts": "@Space.Contacts:contacts", "selected": "$ui.cid"},
                  on={"select": {"set": "ui.cid", "to": "=$value"}}, layout={"weight": 1}),
                row([btn("SRS", "scan.srs"), btn("LRS", "scan.lrs"), btn("PASSIVE", "scan.passive", {"cid": "=$ui.cid"})]),
            ], weight=1),
            CS.power_overview(),
        ], weight=1),
        n("textport", id="text", layout={"size": 160}),
    ])}

sensors = {
    "title": "Sensors", "console": "science", "suggest_theme": "tng",
    "root": col([
        n("label", bind={"text": "'SENSORS  -  ' + upper(%s:name)" % SYS}),
        row([
            n("viewscreen", id="view", props={"scene": "main"}, bind={"contacts": "@Space.Contacts:contacts", "heading": "@Space.Nav:heading"}, layout={"weight": 2}),
            n("radar", id="radar", bind={"contacts": "@Space.Contacts:contacts", "selected": "$ui.cid"},
              on={"select": {"set": "ui.cid", "to": "=$value"}}, layout={"weight": 1}, fallback=["contact-picker", "table"]),
            CS.scan_panel(weight=2),
        ], weight=1),
        CS.scan_tabs(),
        n("textport", id="text", layout={"size": 140}),
    ])}

power = {
    "title": "Power / Engineering", "console": "operations", "suggest_theme": "tng",
    "root": col([
        n("label", bind={"text": "'POWER  -  ' + si(@Space.Power:pools.total_w, 'W') + ' total'"}),
        row([
            col([
                n("group-picker", id="groups", bind={"groups": "@Space.Power:groups", "selected": "$ui.group"},
                  on={"select": {"set": "ui.group", "to": "=$value"}}, layout={"weight": 1}),
                n("label", bind={"text": "'Main ' + si(@Space.Power:pools.main_w,'W') + '   Aux ' + si(@Space.Power:pools.aux_w,'W') + '   Battery ' + si(@Space.Power:pools.battery_w,'W')"}),
                n("bar", props={"label": "Components"}, bind={"value": "@Space.Power:components.pct", "max": "100"}),
            ], weight=1),
            col([
                n("label", bind={"text": "'GROUP ' + get(get(@Space.Power:groups, $ui.group), 'name')"}),
                n("table", id="components",
                  props={"columns": [{"key": "share_pct", "title": "SHARE"}, {"key": "consumption_pct", "title": "USE"},
                                     {"key": "powered_pct", "title": "POWERED"}, {"key": "priority", "title": "PRIO"}]},
                  bind={"rows": "get(get(@Space.Power.Group:groups, $ui.group), 'components')"}, layout={"weight": 1}),
                row([btn(t, "power.set", {"target": "=get(get(@Space.Power:groups, $ui.group), 'name')", "value": v})
                     for t, v in (("0%", "0%"), ("25%", "25%"), ("50%", "50%"), ("100%", "100%"), ("MAX", "max"), ("OFF", "off"))]),
                n("slider", id="set", props={"min": 0, "max": 100, "step": 5, "label": "Set group"},
                  bind={"value": "get(get(@Space.Power:groups, $ui.group), 'pct')"},
                  on={"change": {"cmd": "power.set", "args": {"target": "=get(get(@Space.Power:groups, $ui.group), 'name')", "value": "=fmt($value, 0) + '%'"}}}),
                row([btn("MAIN 100%", "eng.main", {"value": "100%"}), btn("AUX 100%", "eng.aux", {"value": "100%"})]),
            ], weight=1),
        ], weight=1),
        n("textport", id="text", layout={"size": 140}),
    ])}

tactical = {
    "title": "Tactical", "console": "tactical", "suggest_theme": "klingon",
    "root": col([
        n("label", bind={"text": "'TACTICAL  -  ' + upper(%s:name) + '   ' + upper(%s:alert) + ' ALERT'" % (SYS, SYS)}),
        row([
            n("scope", id="scope", bind={"contacts": "@Space.Contacts:contacts", "selected": "$ui.cid"},
              on={"select": {"set": "ui.cid", "to": "=$value"}}, layout={"weight": 1}, fallback=["radar", "contact-picker"]),
            col([
                n("bar-list", id="mounts", props={"label": "Weapons"}, bind={"rows": "@Space.Weapons:mounts"}),
                n("table", id="shields", props={"columns": [{"key": "pct", "title": "SHIELD %"}]}, bind={"rows": "@Space.Shields:facings"}),
                row([btn("LOCK", "target.lock", {"cid": "=$ui.cid"}),
                     btn("FIRE PHASERS", "weapon.fire", {"mount": "all"}, tone="alert"),
                     btn("TORPEDO", "weapon.torpedo", {"tube": 1}, tone="alert")]),
            ], weight=1),
        ], weight=1),
        n("textport", id="text", layout={"size": 140}),
    ])}

damage = {
    "title": "Damage Control", "console": "operations", "suggest_theme": "ops",
    "root": col([
        n("label", bind={"text": "'DAMAGE CONTROL  -  hull ' + fmt(@Space.Damage.Stat:hull.cur, 2) + ' / ' + fmt(@Space.Damage.Stat:hull.max, 2)"}),
        row([
            n("team-assigner", id="teams", bind={"teams": "@Space.Damage.Teams:teams", "systems": "@Space.Damage.Teams:assignable"},
              on={"assign": {"cmd": "dmg.assign", "args": {"team": "=$value.team", "system": "=$value.system"}}}, layout={"weight": 1},
              fallback=["table"]),
            n("schematic", id="ship", props={"sprite": "marauder"},
              on={"click": {"cmd": "dmg.assign", "args": {"team": "=$ui.team", "system": "=$value"}}}, layout={"weight": 2},
              fallback=["bar-list"]),
            n("bar-list", id="stat", props={"label": "Damage statistics"}, bind={"rows": "@Space.Damage.Stat:systems"}, layout={"weight": 1}),
        ], weight=1),
        n("graph", id="hull", props={"label": "Hull integrity", "samples": 120}, bind={"value": "pct(@Space.Damage.Stat:hull.cur, @Space.Damage.Stat:hull.max)"},
          layout={"size": 50}),
        n("textport", id="text", layout={"size": 140}),
    ])}

helm = {
    "title": "Helm", "console": "navigation", "suggest_theme": "tos",
    "root": col([
        n("label", bind={"text": "'HELM  -  speed ' + fmt(@Space.Nav:speed_mps, 1) + ' mps   bearing ' + fmt(@Space.Nav:bearing.az, 0) + ' mark ' + fmt(@Space.Nav:bearing.mark, 0)"}),
        row([
            n("viewscreen", id="view", props={"scene": "main"}, bind={"contacts": "@Space.Contacts:contacts", "heading": "@Space.Nav:heading"}, layout={"weight": 2}),
            n("radar", id="radar", bind={"contacts": "@Space.Contacts:contacts", "selected": "$ui.cid"}, on={"select": {"set": "ui.cid", "to": "=$value"}},
              layout={"weight": 1}, fallback=["contact-picker", "table"]),
            n("joystick", id="stick", props={"label": "HELM"}, fallback=["helm-controls"], layout={"weight": 1},
              bind={"bearing": "@Space.Nav:bearing", "warp": "@Space.Nav:warp", "speed_mps": "@Space.Nav:speed_mps", "contacts": "@Space.Contacts:contacts", "selected": "$ui.cid"},
              on=CS.HELM_EVENTS),
        ], weight=1),
        CS.contacts_list(size=120),
        n("textport", id="text", layout={"size": 140}),
    ])}

pack = {
    "format": 1, "id": "fspace-std", "version": "1.0.0",
    "title": "Frontier Space standard consoles (reference screens)",
    "description": "The five reference screens plus helm. Built-in clients implement the same screens as std.*; this pack replaces them when the server sends it.",
    "needs": {"proto": 1},
    "tokens": {"color.bg": "#06080c", "color.panel": "#0e1218", "color.text": "#e8e0d0", "color.dim": "#7a8a9a",
               "color.accent": "#ff9900", "color.accent2": "#33ccff", "color.ok": "#66dd88", "color.warn": "#ffcc33", "color.alert": "#ff3030"},
    "screens": {"operations": operations, "sensors": sensors, "power": power, "tactical": tactical, "damage": damage, "helm": helm},
    "scenes": {"main": {
        "fov_deg": 60,
        "backdrop": {"kind": "stars", "seed": 4711, "density": 0.35, "color": "@color.dim"},
        "contacts": {"art": {"marauder": "marauder"}, "default": "marker", "min_px": 3, "views": {"blend": True, "perspective": False}},
        "planets": {"model": "planet-m", "params": {"lit": 0.7}},
        "effects": {
            "fire.phaser": {"effect": "beam", "color": "@color.warn", "duration_ms": 400, "width": 2},
            "fire.torpedo": {"effect": "torpedo", "color": "@color.accent2", "duration_ms": 1500},
            "hit.shield": {"effect": "shield_flash", "color": "@color.accent2", "duration_ms": 500},
            "hit": {"effect": "flash", "color": "@color.alert", "duration_ms": 300},
            "destroyed": {"effect": "explosion", "color": "@color.accent", "duration_ms": 2500, "size": 1.0}}}},
    "sprites": {},
}
def grad(y1, y2, c1, c2):
    return {"type": "linear", "x1": 0, "y1": y1, "x2": 0, "y2": y2, "stops": [[0, c1], [1, c2]]}


def dmg(sysname):
    return "1 - @Space.Damage.Stat:systems.%s.cur / @Space.Damage.Stat:systems.%s.max" % (sysname, sysname)


HULLDMG = "1 - @Space.Damage.Stat:hull.cur / @Space.Damage.Stat:hull.max"
ZONES = [
    {"id": "hull", "color": "@color.alert", "tint": HULLDMG, "contact_tint": "1 - coalesce($contact.integrity.hull, 1)", "label": "Hull"},
    {"id": "port_nacelle", "color": "@color.alert", "tint": dmg("Port_Nacelle"), "contact_tint": "1 - coalesce($contact.integrity.port_nacelle, 1)", "label": "Port nacelle"},
    {"id": "starboard_nacelle", "color": "@color.alert", "tint": dmg("Starboard_Nacelle"), "contact_tint": "1 - coalesce($contact.integrity.starboard_nacelle, 1)", "label": "Starboard nacelle"},
]
POWER = "@Space.Power:groups.6.pct / 100"
marauder = {
    "format": 1, "id": "marauder", "kind": "ship", "size_m": 120, "view": "side",
    "views": {
        "side": {
            "viewBox": [0, 0, 200, 80], "preserveAspect": "xMidYMid meet",
            "layers": [
                {"id": "pylons", "shapes": [
                    {"type": "polygon", "points": [92, 22, 104, 22, 104, 14, 92, 14], "fill": "@color.panel", "stroke": {"paint": "@color.dim", "width": 1}},
                    {"type": "polygon", "points": [92, 58, 104, 58, 104, 66, 92, 66], "fill": "@color.panel", "stroke": {"paint": "@color.dim", "width": 1}}]},
                {"id": "nacelles", "shapes": [
                    {"type": "path", "d": "M 66 6 L 132 6 L 142 14 L 66 14 Z", "zone": "port_nacelle", "fill": grad(6, 14, "#6a7a8c", "#2c3748"),
                     "stroke": {"paint": "@color.accent2", "width": 1.5, "join": "round"}},
                    {"type": "path", "d": "M 66 66 L 132 66 L 142 74 L 66 74 Z", "zone": "starboard_nacelle", "fill": grad(66, 74, "#6a7a8c", "#2c3748"),
                     "stroke": {"paint": "@color.accent2", "width": 1.5, "join": "round"}}]},
                {"id": "hull", "shapes": [
                    {"type": "path", "d": "M 20 40 L 60 22 L 150 28 L 178 40 L 150 52 L 60 58 Z", "zone": "hull", "fill": grad(22, 58, "#8c9db2", "#34404f"),
                     "stroke": {"paint": "@color.accent2", "width": 1.5, "join": "round"}},
                    {"type": "ellipse", "cx": 100, "cy": 40, "rx": 34, "ry": 7, "fill": "none", "stroke": {"paint": "@color.dim", "width": 0.8}},
                    {"type": "path", "d": "M 150 34 A 16 6 0 0 1 164 38 L 164 42 A 16 6 0 0 1 150 46 Z", "fill": "@color.accent"}]}],
            "zones": ZONES,
            "glows": [{"id": "engine_p", "x": 66, "y": 10, "r": 12, "color": "@color.accent2", "bind": POWER, "contact_bind": "0.6"},
                      {"id": "engine_s", "x": 66, "y": 70, "r": 12, "color": "@color.accent2", "bind": POWER, "contact_bind": "0.6"}]},
        "front": {
            "viewBox": [0, 0, 80, 60], "preserveAspect": "xMidYMid meet",
            "layers": [{"id": "all", "shapes": [
                {"type": "rect", "x": 4, "y": 8, "w": 18, "h": 8, "rx": 3, "zone": "port_nacelle", "fill": "#4c5b70", "stroke": {"paint": "@color.accent2", "width": 1}},
                {"type": "rect", "x": 58, "y": 8, "w": 18, "h": 8, "rx": 3, "zone": "starboard_nacelle", "fill": "#4c5b70", "stroke": {"paint": "@color.accent2", "width": 1}},
                {"type": "ellipse", "cx": 40, "cy": 32, "rx": 22, "ry": 16, "zone": "hull", "fill": grad(16, 48, "#8c9db2", "#34404f"),
                 "stroke": {"paint": "@color.accent2", "width": 1.2}},
                {"type": "circle", "cx": 40, "cy": 28, "r": 4, "fill": "@color.accent"}]}],
            "zones": ZONES,
            "glows": [{"id": "engine_p", "x": 13, "y": 12, "r": 9, "color": "@color.accent2", "bind": POWER},
                      {"id": "engine_s", "x": 67, "y": 12, "r": 9, "color": "@color.accent2", "bind": POWER}]},
        "top": {
            "viewBox": [0, 0, 200, 100], "preserveAspect": "xMidYMid meet",
            "layers": [{"id": "all", "shapes": [
                {"type": "path", "d": "M 66 8 L 132 8 L 142 16 L 66 16 Z", "zone": "port_nacelle", "fill": "#4c5b70", "stroke": {"paint": "@color.accent2", "width": 1.2}},
                {"type": "path", "d": "M 66 84 L 132 84 L 142 92 L 66 92 Z", "zone": "starboard_nacelle", "fill": "#4c5b70", "stroke": {"paint": "@color.accent2", "width": 1.2}},
                {"type": "path", "d": "M 20 50 L 60 28 L 150 34 L 178 50 L 150 66 L 60 72 Z", "zone": "hull", "fill": grad(28, 72, "#8c9db2", "#34404f"),
                 "stroke": {"paint": "@color.accent2", "width": 1.5}},
                {"type": "circle", "cx": 157, "cy": 50, "r": 5, "fill": "@color.accent"}]}],
            "zones": ZONES,
            "glows": [{"id": "engine_p", "x": 66, "y": 12, "r": 12, "color": "@color.accent2", "bind": POWER},
                      {"id": "engine_s", "x": 66, "y": 88, "r": 12, "color": "@color.accent2", "bind": POWER}]}},
    "ansi": [
        "      \x1b[36m▄▄▄▄▄▄▄▄▄▄\x1b[0m",
        "  \x1b[36m▄▄▄\x1b[0m\x1b[37m▀▀▀▀▀▀▀▀▀▀▀▀\x1b[36m▄▄\x1b[0m",
        " \x1b[37m▐████████████████▌\x1b[33m■\x1b[0m",
        "  \x1b[36m▀▀▀\x1b[0m\x1b[37m▄▄▄▄▄▄▄▄▄▄▄▄\x1b[36m▀▀\x1b[0m",
        "      \x1b[36m▀▀▀▀▀▀▀▀▀▀\x1b[0m"],
}
pack["sprites"]["marauder"] = marauder
pack_path = os.path.join(EX, "packs", "fspace-std", "pack.json")
dump(pack_path, pack)
dump(os.path.join(EX, "packs", "fspace-std", "sprites", "marauder.json"), marauder)
pack_bytes = open(pack_path, "rb").read()
PACK_SHA = hashlib.sha256(pack_bytes).hexdigest()
PACK_SIZE = len(pack_bytes)

# ----------------------------------------------------------------------------- the crew pack (spec/18)
os.makedirs(os.path.join(EX, "packs", "fspace-crew", "sprites"), exist_ok=True)
crew_pack = {
    "format": 1, "id": "fspace-crew", "version": "1.0.0", "title": "Frontier Space crew stations and rooms (spec/18)",
    "description": "One screen per role (command, navigation, tactical, operations, engineering, science, communications, medical, security) and the room screens (transporter, cargo, away).",
    "needs": {"proto": 1}, "tokens": CS.TOKENS, "screens": CS.SCREENS, "scenes": CS.SCENES,
    "sprites": {"marauder": marauder, "decks": CS.DECKS}, "sound_pack": {"id": "fspace-sounds", "version": "1.0.0"},
}
dump(os.path.join(EX, "packs", "fspace-crew", "pack.json"), crew_pack)
dump(os.path.join(EX, "packs", "fspace-crew", "sprites", "decks.json"), CS.DECKS)
crew_bytes = open(os.path.join(EX, "packs", "fspace-crew", "pack.json"), "rb").read()
CREW_SHA, CREW_SIZE = hashlib.sha256(crew_bytes).hexdigest(), len(crew_bytes)

# ----------------------------------------------------------------------------- recipes + sound pack

def adsr(peak, a, d, s, r):
    return {"peak": peak, "a": a, "d": d, "s": s, "r": r}


recipes = {
    "red_alert": {
        "format": 1, "id": "red_alert", "duration": 1.6, "loop": True,
        "voices": [
            {"type": "osc", "wave": "square", "freq": {"start": 880, "end": 620, "curve": "exp", "time": 0.8}, "amp": adsr(0.25, 0.01, 0.1, 0.8, 0.1),
             "lfo": {"target": "amp", "rate": 1.25, "depth": 0.6, "wave": "square"}},
            {"type": "osc", "wave": "saw", "freq": {"start": 440, "end": 310, "curve": "exp", "time": 0.8}, "amp": adsr(0.15, 0.01, 0.1, 0.8, 0.1),
             "detune_cents": 7, "lfo": {"target": "amp", "rate": 1.25, "depth": 0.6, "wave": "square"}}],
        "master": {"gain": 0.8},
        "vary": {"pitch_cents": [-8, 8], "gain_db": [-1, 0], "seed": "event"}},
    "phaser": {
        "format": 1, "id": "phaser", "duration": 0.7,
        "voices": [
            {"type": "osc", "wave": "saw", "freq": {"start": {"param": "power", "map": [[0, 900], [1, 1400]], "default": 1100}, "end": 260, "curve": "exp"},
             "amp": adsr(0.35, 0.005, 0.1, 0.5, 0.25)},
            {"type": "noise", "color": "white", "filter": {"type": "bandpass", "cutoff": {"start": 3000, "end": 800, "curve": "exp"}, "q": 4},
             "amp": adsr(0.12, 0.002, 0.08, 0.3, 0.2)}],
        "master": {"pan": {"param": "pan", "map": [[-1, -0.8], [1, 0.8]], "default": 0}},
        "vary": {"pitch_cents": [-40, 40], "time_pct": [-8, 8], "gain_db": [-2, 0], "seed": "event"},
        "params": {"power": {"min": 0, "max": 1, "default": 0.5}, "pan": {"min": -1, "max": 1, "default": 0}}},
    "torpedo_launch": {
        "format": 1, "id": "torpedo_launch", "duration": 1.4,
        "voices": [
            {"type": "osc", "wave": "sine", "freq": {"start": 90, "end": 40, "curve": "exp"}, "amp": adsr(0.5, 0.01, 0.2, 0.4, 0.6)},
            {"type": "noise", "color": "pink", "filter": {"type": "lowpass", "cutoff": {"start": 2500, "end": 300, "curve": "exp"}, "q": 1},
             "amp": adsr(0.3, 0.01, 0.4, 0.2, 0.7)},
            {"type": "osc", "wave": "triangle", "freq": {"start": 300, "end": 1200, "curve": "exp", "time": 0.5}, "amp": adsr(0.1, 0.02, 0.2, 0.3, 0.5), "delay": 0.1}],
        "vary": {"pitch_cents": [-25, 25], "time_pct": [-6, 6], "gain_db": [-2, 0], "seed": "event"}},
    "torpedo_hit": {
        "format": 1, "id": "torpedo_hit", "duration": 1.8,
        "voices": [
            {"type": "noise", "color": "brown", "filter": {"type": "lowpass", "cutoff": {"start": {"param": "damage", "map": [[0, 900], [1, 3000]], "default": 1800}, "end": 120, "curve": "exp"}, "q": 0.8},
             "amp": adsr({"param": "damage", "map": [[0, 0.4], [1, 0.9]], "default": 0.6}, 0.002, 0.3, 0.2, 1.0)},
            {"type": "osc", "wave": "sine", "freq": {"start": 70, "end": 28, "curve": "exp"}, "amp": adsr(0.6, 0.002, 0.3, 0.3, 0.9)}],
        "vary": {"pitch_cents": [-30, 30], "time_pct": [-5, 5], "gain_db": [-2, 0], "seed": "event"},
        "params": {"damage": {"min": 0, "max": 1, "default": 0.5}}},
    "shield_hit": {
        "format": 1, "id": "shield_hit", "duration": 0.9,
        "voices": [
            {"type": "osc", "wave": "sine", "freq": {"start": {"param": "strength", "map": [[0, 500], [1, 1100]], "default": 800}, "end": 180, "curve": "exp"},
             "amp": adsr({"param": "strength", "map": [[0, 0.15], [1, 0.45]], "default": 0.3}, 0.002, 0.12, 0.2, 0.5)},
            {"type": "noise", "color": "white", "filter": {"type": "highpass", "cutoff": {"start": 4000, "end": 1500, "curve": "exp"}, "q": 1},
             "amp": adsr(0.1, 0.001, 0.05, 0.1, 0.3), "lfo": {"target": "amp", "rate": 30, "depth": 0.7, "wave": "triangle"}}],
        "master": {"pan": {"param": "pan", "map": [[-1, -0.7], [1, 0.7]], "default": 0}},
        "vary": {"pitch_cents": [-30, 30], "time_pct": [-6, 6], "gain_db": [-2, 0], "seed": "event"},
        "params": {"strength": {"min": 0, "max": 1, "default": 0.5}, "pan": {"min": -1, "max": 1, "default": 0}}},
    "hull_hit": {
        "format": 1, "id": "hull_hit", "duration": 1.1,
        "voices": [
            {"type": "noise", "color": "brown", "filter": {"type": "lowpass", "cutoff": {"start": {"param": "damage", "map": [[0, 600], [1, 2400]], "default": 1200}, "end": 100, "curve": "exp"}, "q": 1.2},
             "amp": adsr({"param": "damage", "map": [[0, 0.3], [1, 0.8]], "default": 0.5}, 0.001, 0.2, 0.2, 0.7)},
            {"type": "osc", "wave": "square", "freq": {"start": 120, "end": 45, "curve": "exp"}, "amp": adsr(0.25, 0.001, 0.12, 0.1, 0.4)},
            {"type": "osc", "wave": "triangle", "freq": {"start": 1800, "end": 900, "curve": "exp"}, "amp": adsr(0.08, 0.001, 0.2, 0.1, 0.4), "delay": 0.05,
             "lfo": {"target": "freq", "rate": 9, "depth": 120, "wave": "sine"}}],
        "vary": {"pitch_cents": [-35, 35], "time_pct": [-8, 8], "gain_db": [-2, 0], "seed": "event"},
        "params": {"damage": {"min": 0, "max": 1, "default": 0.5}}},
    "explosion": {
        "format": 1, "id": "explosion", "duration": 3.0,
        "voices": [
            {"type": "noise", "color": "brown", "filter": {"type": "lowpass", "cutoff": {"start": 4000, "end": 80, "curve": "exp"}, "q": 0.7},
             "amp": adsr({"param": "size", "map": [[0, 0.5], [1, 1.0]], "default": 0.8}, 0.003, 0.5, 0.3, 2.0)},
            {"type": "osc", "wave": "sine", "freq": {"start": 60, "end": 22, "curve": "exp"}, "amp": adsr(0.8, 0.003, 0.5, 0.4, 1.8)},
            {"type": "noise", "color": "white", "filter": {"type": "bandpass", "cutoff": {"start": 1800, "end": 300, "curve": "exp"}, "q": 0.9},
             "amp": adsr(0.25, 0.002, 0.3, 0.1, 1.2), "delay": 0.02}],
        "vary": {"pitch_cents": [-50, 50], "time_pct": [-8, 8], "gain_db": [-2, 0], "seed": "event"},
        "params": {"size": {"min": 0, "max": 1, "default": 0.8}}},
    "comm_beep": {
        "format": 1, "id": "comm_beep", "duration": 0.32,
        "voices": [
            {"type": "osc", "wave": "sine", "freq": {"start": 1760}, "amp": adsr(0.3, 0.003, 0.04, 0.5, 0.05)},
            {"type": "osc", "wave": "sine", "freq": {"start": 2349}, "amp": adsr(0.3, 0.003, 0.04, 0.5, 0.08), "delay": 0.12}],
        "vary": {"pitch_cents": [-12, 12], "gain_db": [-1, 0], "seed": "event"}},
}
recipes.update({
    "alert_off": {"format": 1, "id": "alert_off", "duration": 1.4,
                  "voices": [{"type": "osc", "wave": "sine", "freq": {"start": 660, "end": 440, "curve": "exp"}, "amp": adsr(0.22, 0.005, 0.1, 0.5, 0.2)},
                             {"type": "osc", "wave": "sine", "freq": {"start": 440, "end": 330, "curve": "exp"}, "amp": adsr(0.22, 0.005, 0.1, 0.5, 0.3), "delay": 0.4}],
                  "vary": {"pitch_cents": [-8, 8], "seed": "event"}},
    "yellow_alert": {"format": 1, "id": "yellow_alert", "duration": 3.0, "loop": True,
                     "voices": [{"type": "osc", "wave": "square", "freq": {"start": 660}, "amp": adsr(0.14, 0.01, 0.1, 0.8, 0.1),
                                 "lfo": {"target": "amp", "rate": 0.66, "depth": 0.8, "wave": "square"}},
                                {"type": "osc", "wave": "triangle", "freq": {"start": 550}, "amp": adsr(0.12, 0.01, 0.1, 0.8, 0.1), "delay": 0.75,
                                 "lfo": {"target": "amp", "rate": 0.66, "depth": 0.8, "wave": "square"}}]},
    "beam_shimmer": {"format": 1, "id": "beam_shimmer", "duration": 3.0,
                     "voices": [{"type": "noise", "color": "white", "filter": {"type": "bandpass", "cutoff": {"start": 2600, "end": 4200, "curve": "exp"}, "q": 6},
                                 "amp": adsr(0.12, 0.3, 0.3, 0.7, 0.8), "lfo": {"target": "amp", "rate": 14, "depth": 0.6, "wave": "sine"}},
                                {"type": "osc", "wave": "sine", "freq": {"start": 1800, "end": 2400, "curve": "lin"}, "amp": adsr(0.1, 0.3, 0.3, 0.6, 0.8),
                                 "lfo": {"target": "freq", "rate": 6, "depth": 60, "wave": "sine"}}]},
    "docking_door": {"format": 1, "id": "docking_door", "duration": 2.2,
                     "voices": [{"type": "osc", "wave": "saw", "freq": {"start": 120, "end": 90, "curve": "lin"}, "amp": adsr(0.15, 0.1, 0.2, 0.7, 0.4)},
                                {"type": "noise", "color": "pink", "filter": {"type": "lowpass", "cutoff": {"start": 900, "end": 300, "curve": "exp"}, "q": 1},
                                 "amp": adsr(0.12, 0.05, 0.3, 0.5, 0.5)},
                                {"type": "noise", "color": "white", "filter": {"type": "highpass", "cutoff": {"start": 3000}, "q": 1}, "amp": adsr(0.15, 0.001, 0.03, 0.0, 0.05), "delay": 1.9}]},
    "lock_acquired": {"format": 1, "id": "lock_acquired", "duration": 0.5,
                      "voices": [{"type": "osc", "wave": "sine", "freq": {"start": 1000}, "amp": adsr(0.22, 0.003, 0.03, 0.6, 0.05)},
                                 {"type": "osc", "wave": "sine", "freq": {"start": 1500}, "amp": adsr(0.22, 0.003, 0.03, 0.6, 0.08), "delay": 0.12}]},
    "lock_lost": {"format": 1, "id": "lock_lost", "duration": 0.7,
                  "voices": [{"type": "osc", "wave": "triangle", "freq": {"start": 900, "end": 300, "curve": "exp"}, "amp": adsr(0.22, 0.005, 0.1, 0.5, 0.3),
                              "lfo": {"target": "freq", "rate": 12, "depth": 40, "wave": "sine"}}]},
    "phaser_hit": {"format": 1, "id": "phaser_hit", "duration": 0.6,
                   "voices": [{"type": "noise", "color": "white", "filter": {"type": "bandpass", "cutoff": {"start": {"param": "damage", "map": [[0, 1200], [1, 3000]], "default": 2000}, "end": 500, "curve": "exp"}, "q": 3},
                               "amp": adsr({"param": "damage", "map": [[0, 0.15], [1, 0.4]], "default": 0.25}, 0.002, 0.08, 0.2, 0.2)},
                              {"type": "osc", "wave": "sine", "freq": {"start": 140, "end": 60, "curve": "exp"}, "amp": adsr(0.3, 0.002, 0.1, 0.2, 0.2)}],
                   "params": {"damage": {"min": 0, "max": 1, "default": 0.5}}, "vary": {"pitch_cents": [-30, 30], "seed": "event"}},
    "power_up": {"format": 1, "id": "power_up", "duration": 2.0,
                 "voices": [{"type": "osc", "wave": "sine", "freq": {"start": 80, "end": 400, "curve": "exp"}, "amp": adsr(0.25, 0.4, 0.3, 0.7, 0.5)},
                            {"type": "noise", "color": "pink", "filter": {"type": "lowpass", "cutoff": {"start": 300, "end": 2000, "curve": "exp"}, "q": 1}, "amp": adsr(0.1, 0.4, 0.3, 0.6, 0.5)}]},
    "shield_up": {"format": 1, "id": "shield_up", "duration": 1.6,
                  "voices": [{"type": "osc", "wave": "sine", "freq": {"start": 300, "end": 1200, "curve": "exp"}, "amp": adsr(0.22, 0.2, 0.3, 0.6, 0.4),
                              "lfo": {"target": "amp", "rate": 18, "depth": 0.4, "wave": "sine"}},
                             {"type": "noise", "color": "white", "filter": {"type": "highpass", "cutoff": {"start": 2500}, "q": 1}, "amp": adsr(0.06, 0.3, 0.2, 0.5, 0.4)}]},
    "torpedo_travel": {"format": 1, "id": "torpedo_travel", "duration": 2.0, "loop": True,
                       "voices": [{"type": "osc", "wave": "saw", "freq": {"start": 70}, "amp": adsr(0.12, 0.05, 0.1, 0.9, 0.05), "lfo": {"target": "amp", "rate": 5, "depth": 0.3, "wave": "sine"}},
                                  {"type": "noise", "color": "brown", "filter": {"type": "lowpass", "cutoff": {"start": 500}, "q": 1}, "amp": adsr(0.1, 0.05, 0.1, 0.9, 0.05)}]},
    "tractor_engage": {"format": 1, "id": "tractor_engage", "duration": 2.0,
                       "voices": [{"type": "osc", "wave": "sine", "freq": {"start": 200}, "amp": adsr(0.22, 0.2, 0.3, 0.7, 0.4), "lfo": {"target": "freq", "rate": 4, "depth": 30, "wave": "sine"}},
                                  {"type": "noise", "color": "pink", "filter": {"type": "bandpass", "cutoff": {"start": 700, "end": 1100, "curve": "lin"}, "q": 2}, "amp": adsr(0.1, 0.2, 0.3, 0.6, 0.4)}]},
    "transporter_energize": {"format": 1, "id": "transporter_energize", "duration": 3.0,
                             "voices": [{"type": "osc", "wave": "sine", "freq": {"start": 1200, "end": 2400, "curve": "lin"}, "amp": adsr(0.14, 0.4, 0.3, 0.7, 0.8),
                                         "lfo": {"target": "amp", "rate": 9, "depth": 0.5, "wave": "sine"}},
                                        {"type": "osc", "wave": "sine", "freq": {"start": 1800, "end": 3000, "curve": "lin"}, "amp": adsr(0.1, 0.4, 0.3, 0.7, 0.8), "delay": 0.15,
                                         "lfo": {"target": "amp", "rate": 11, "depth": 0.5, "wave": "sine"}},
                                        {"type": "noise", "color": "white", "filter": {"type": "highpass", "cutoff": {"start": 3500}, "q": 1}, "amp": adsr(0.05, 0.5, 0.3, 0.6, 0.8)}]},
})
recipes.update({
    "order_new": {"format": 1, "id": "order_new", "duration": 0.5,
                  "voices": [{"type": "osc", "wave": "sine", "freq": {"start": 880}, "amp": adsr(0.25, 0.005, 0.05, 0.5, 0.08)},
                             {"type": "osc", "wave": "sine", "freq": {"start": 1320}, "amp": adsr(0.25, 0.005, 0.05, 0.5, 0.15), "delay": 0.12}],
                  "vary": {"pitch_cents": [-10, 10], "seed": "event"}},
    "order_flash": {"format": 1, "id": "order_flash", "duration": 0.9,
                    "voices": [{"type": "osc", "wave": "square", "freq": {"start": 1200}, "amp": adsr(0.22, 0.002, 0.02, 0.8, 0.02),
                                "lfo": {"target": "amp", "rate": 8, "depth": 0.9, "wave": "square"}}],
                    "master": {"gain": 0.8}, "vary": {"gain_db": [-1, 0], "seed": "event"}},
    "hail_incoming": {"format": 1, "id": "hail_incoming", "duration": 1.6, "loop": True,
                      "voices": [{"type": "osc", "wave": "sine", "freq": {"start": 1480}, "amp": adsr(0.2, 0.005, 0.05, 0.6, 0.1),
                                  "lfo": {"target": "amp", "rate": 1.2, "depth": 1.0, "wave": "square"}},
                                 {"type": "osc", "wave": "sine", "freq": {"start": 1760}, "amp": adsr(0.2, 0.005, 0.05, 0.6, 0.1), "delay": 0.1,
                                  "lfo": {"target": "amp", "rate": 1.2, "depth": 1.0, "wave": "square"}}]},
    "announce": {"format": 1, "id": "announce", "duration": 0.9,
                 "voices": [{"type": "osc", "wave": "triangle", "freq": {"start": 523}, "amp": adsr(0.22, 0.01, 0.1, 0.4, 0.2)},
                            {"type": "osc", "wave": "triangle", "freq": {"start": 659}, "amp": adsr(0.22, 0.01, 0.1, 0.4, 0.25), "delay": 0.18},
                            {"type": "osc", "wave": "triangle", "freq": {"start": 784}, "amp": adsr(0.22, 0.01, 0.1, 0.4, 0.35), "delay": 0.36}]},
    "objective_done": {"format": 1, "id": "objective_done", "duration": 1.0,
                       "voices": [{"type": "osc", "wave": "sine", "freq": {"start": 659}, "amp": adsr(0.2, 0.005, 0.1, 0.4, 0.2)},
                                  {"type": "osc", "wave": "sine", "freq": {"start": 880}, "amp": adsr(0.2, 0.005, 0.1, 0.4, 0.3), "delay": 0.15},
                                  {"type": "osc", "wave": "sine", "freq": {"start": 1319}, "amp": adsr(0.2, 0.005, 0.1, 0.4, 0.5), "delay": 0.3}]},
    "casualty": {"format": 1, "id": "casualty", "duration": 0.8,
                 "voices": [{"type": "osc", "wave": "saw", "freq": {"start": {"param": "severity", "map": [[0, 440], [1, 330]], "default": 400}, "end": 220, "curve": "exp"},
                             "amp": adsr({"param": "severity", "map": [[0, 0.15], [1, 0.3]], "default": 0.2}, 0.005, 0.1, 0.4, 0.3)}],
                 "params": {"severity": {"min": 0, "max": 1, "default": 0.5}}},
})
for k, v in recipes.items():
    dump(os.path.join(EX, "recipes", k + ".json"), v)


def fake_sha(name):  # placeholder digests for the example manifest; the real manifest is produced by the sound-generation tooling
    return hashlib.sha256(("cmcp-example-sound:" + name).encode()).hexdigest()


events = {
    "red_alert": [{"recipe": "red_alert"}, {"sample": "red_alert.ogg"}],
    "phaser_fire": [{"sample": "phaser.ogg"}, {"recipe": "phaser"}],
    "torpedo_launch": [{"recipe": "torpedo_launch"}, {"sample": "torpedo_launch.ogg"}],
    "torpedo_hit": [{"recipe": "torpedo_hit"}, {"sample": "torpedo_hit.ogg"}],
    "shield_hit": [{"recipe": "shield_hit"}], "hull_hit": [{"recipe": "hull_hit"}],
    "explosion": [{"recipe": "explosion"}], "ship_destroyed": [{"recipe": "explosion"}], "comm_beep": [{"recipe": "comm_beep"}],
}
events.update({"alert_off": [{"recipe": "alert_off"}], "yellow_alert": [{"recipe": "yellow_alert"}], "beam_shimmer": [{"recipe": "beam_shimmer"}],
               "docking_door": [{"recipe": "docking_door"}], "lock_acquired": [{"recipe": "lock_acquired"}], "lock_lost": [{"recipe": "lock_lost"}],
               "phaser_hit": [{"recipe": "phaser_hit"}], "power_up": [{"recipe": "power_up"}], "shield_up": [{"recipe": "shield_up"}],
               "torpedo_travel": [{"recipe": "torpedo_travel"}], "tractor_engage": [{"recipe": "tractor_engage"}], "transporter_energize": [{"recipe": "transporter_energize"}]})
events.update({"order_new": [{"recipe": "order_new"}], "order_flash": [{"recipe": "order_flash"}], "request_new": [{"recipe": "order_new"}],
               "hail_incoming": [{"recipe": "hail_incoming"}], "announce": [{"recipe": "announce"}], "objective_done": [{"recipe": "objective_done"}],
               "casualty": [{"recipe": "casualty"}]})
sound_pack = {
    "format": 1, "id": "fspace-sounds", "version": "1.0.0", "title": "Frontier Space sounds", "license": "CC0-1.0",
    "files": {
        "red_alert.ogg": {"sha256": fake_sha("red_alert.ogg"), "size": 41000, "format": "ogg", "duration_ms": 1600, "loop": True, "channels": 1, "rate": 44100,
                          "source": "generated", "author": "cmcp sound tools", "license": "CC0-1.0"},
        "phaser.ogg": {"sha256": fake_sha("phaser.ogg"), "size": 18000, "format": "ogg", "duration_ms": 700, "channels": 1, "rate": 44100,
                       "source": "generated", "author": "cmcp sound tools", "license": "CC0-1.0"},
        "torpedo_launch.ogg": {"sha256": fake_sha("torpedo_launch.ogg"), "size": 30000, "format": "ogg", "duration_ms": 1400, "channels": 2, "rate": 44100,
                               "source": "generated", "author": "cmcp sound tools", "license": "CC0-1.0"},
        "torpedo_hit.ogg": {"sha256": fake_sha("torpedo_hit.ogg"), "size": 36000, "format": "ogg", "duration_ms": 1800, "channels": 2, "rate": 44100,
                            "source": "generated", "author": "cmcp sound tools", "license": "CC0-1.0"}},
    "recipes": recipes, "events": events}
dump(os.path.join(EX, "packs", "fspace-sounds", "sound-pack.json"), sound_pack)
sp_bytes = open(os.path.join(EX, "packs", "fspace-sounds", "sound-pack.json"), "rb").read()
SP_SHA, SP_SIZE = hashlib.sha256(sp_bytes).hexdigest(), len(sp_bytes)

# a second worked example: per-empire sound pack with a STAGED, escalating red alert and third-party CC0 samples (placeholders for the real files)
os.makedirs(os.path.join(EX, "packs", "fspace-klingon-sounds"), exist_ok=True)
kl = {
    "format": 1, "id": "fspace-klingon-sounds", "version": "1.0.0", "title": "Klingon-style ship sounds (staged alert example)", "license": "CC0-1.0",
    "files": {
        "kl_klaxon_a.ogg": {"sha256": fake_sha("kl_klaxon_a.ogg"), "size": 52000, "format": "ogg", "duration_ms": 2400, "loop": True, "channels": 1, "rate": 44100,
                            "source": "https://example.org/cc0/klaxon-a (placeholder URL)", "author": "Example Author", "license": "CC0-1.0",
                            "license_url": "https://creativecommons.org/publicdomain/zero/1.0/"},
        "kl_klaxon_b.ogg": {"sha256": fake_sha("kl_klaxon_b.ogg"), "size": 58000, "format": "ogg", "duration_ms": 1800, "loop": True, "channels": 1, "rate": 44100,
                            "source": "https://example.org/cc0/klaxon-b (placeholder URL)", "author": "Example Author", "license": "CC0-1.0"},
        "kl_yellow.ogg": {"sha256": fake_sha("kl_yellow.ogg"), "size": 30000, "format": "ogg", "duration_ms": 3000, "loop": True, "channels": 1, "rate": 44100,
                          "source": "generated", "author": "cmcp sound tools", "license": "CC0-1.0"},
        "kl_stand_down.ogg": {"sha256": fake_sha("kl_stand_down.ogg"), "size": 24000, "format": "ogg", "duration_ms": 1500, "channels": 1, "rate": 44100,
                              "source": "https://example.org/cc0/stand-down (placeholder URL)", "author": "Example Author", "license": "CC0-1.0"}},
    "recipes": {"red_alert": recipes["red_alert"]},
    "events": {
        "red_alert": [
            {"stages": [{"at_s": 0, "sample": "kl_klaxon_a.ogg", "loop": True},
                        {"at_s": 45, "sample": "kl_klaxon_b.ogg", "loop": True, "crossfade_ms": 800},
                        {"at_s": 180, "recipe": "red_alert", "loop": True, "gain": 0.6, "crossfade_ms": 1500}],
             "on_stop": {"sample": "kl_stand_down.ogg"}},
            {"recipe": "red_alert"}],
        "alert": [
            {"when": {"param": "level", "in": ["yellow"]}, "sample": "kl_yellow.ogg"},
            {"when": {"param": "level", "in": ["red"]}, "stages": [{"at_s": 0, "sample": "kl_klaxon_a.ogg", "loop": True}], "on_stop": {"sample": "kl_stand_down.ogg"}}]}}
dump(os.path.join(EX, "packs", "fspace-klingon-sounds", "sound-pack.json"), kl)

# ----------------------------------------------------------------------------- era maps (no audio: names of files the player supplies)
os.makedirs(os.path.join(EX, "era-maps"), exist_ok=True)


def era(id_, title, folder, alert_stages, extra_notes=""):
    f = folder
    ev = {
        "red_alert": [{"stages": alert_stages, "on_stop": {"file": f + "/alert_off.wav"}}],
        "yellow_alert": [{"file": f + "/yellow_alert.wav", "loop": True}],
        "alert_off": [{"file": f + "/alert_off.wav"}],
        "phaser_fire": [{"files": [f + "/phaser_1.wav", f + "/phaser_2.wav"]}],
        "torpedo_launch": [{"file": f + "/torpedo_launch.wav"}],
        "torpedo_hit": [{"file": f + "/torpedo_hit.wav"}],
        "shield_hit": [{"file": f + "/shield_hit.wav"}],
        "hull_hit": [{"files": [f + "/hull_hit_1.wav", f + "/hull_hit_2.wav"]}],
        "explosion": [{"file": f + "/explosion.wav"}],
        "ship_destroyed": [{"file": f + "/ship_destroyed.wav"}],
        "hatch_open": [{"file": f + "/hatch_open.wav"}],
        "docking_door": [{"file": f + "/docking_door.wav"}],
        "phaser_hit": [{"file": f + "/phaser_hit.wav"}],
        "torpedo_travel": [{"file": f + "/torpedo_travel.wav", "loop": True, "volume": 0.4}],
        "hatch_close": [{"file": f + "/hatch_close.wav"}],
        "comm_beep": [{"file": f + "/comm_beep.wav"}],
        "hail": [{"file": f + "/hail.wav"}],
        "tractor_engage": [{"file": f + "/tractor.wav"}],
        "warp_engage": [{"file": f + "/warp_engage.wav"}],
        "warp_disengage": [{"file": f + "/warp_disengage.wav"}],
        "impulse_loop": [{"file": f + "/impulse_loop.wav", "loop": True, "volume": 0.3}],
        "warp_core_hum": [{"file": f + "/warp_core_hum.wav", "loop": True, "volume": 0.3}],
    }
    return {"format": 1, "id": id_, "title": title, "folder": folder,
            "notes": "Contains no audio. Put your own recordings in <local sound folder>/%s/ using these names; any file you leave out falls back to the pack's sound, then to a synthesised one. %s" % (folder, extra_notes), "events": ev}


eras = {
    "tos": era("tos", "Original-series style", "tos", [{"at_s": 0, "file": "tos/red_alert.wav", "loop": True}]),
    "tng": era("tng", "Next-generation style", "tng", [{"at_s": 0, "file": "tng/red_alert.wav", "loop": True}]),
    "ds9": era("ds9", "Deep-space-station style", "ds9", [{"at_s": 0, "file": "ds9/red_alert.wav", "loop": True}]),
    "voy": era("voy", "Long-voyage style", "voy", [{"at_s": 0, "file": "voy/red_alert.wav", "loop": True},
                                                  {"at_s": 60, "file": "voy/red_alert_long.wav", "loop": True, "crossfade_ms": 1000}]),
    "klingon": era("klingon", "Klingon-style (staged klaxon)", "klingon", [{"at_s": 0, "file": "klingon/red_alert_a.wav", "loop": True},
                                                                         {"at_s": 45, "file": "klingon/red_alert_b.wav", "loop": True, "crossfade_ms": 800}]),
    "romulan": era("romulan", "Romulan-style", "romulan", [{"at_s": 0, "file": "romulan/red_alert.wav", "loop": True}]),
    "ferengi": era("ferengi", "Ferengi-style", "ferengi", [{"at_s": 0, "file": "ferengi/red_alert.wav", "loop": True}]),
    "any": era("any", "Generic fallback (era-independent sounds)", "any", [{"at_s": 0, "file": "any/red_alert.wav", "loop": True}],
               "The generic era: tried when the active era has no usable file for an event."),
}
eras["any"]["unmapped"] = ["torpedo_travel", "tractor_release"]
for _ev in ("torpedo_travel", "tractor_release"):
    eras["any"]["events"].pop(_ev, None)
for k, v in eras.items():
    dump(os.path.join(EX, "era-maps", k + ".json"), v)
dump(os.path.join(EX, "era-maps", "index.json"), {"format": 1, "generic_era": "any", "theme_to_era": {"tos": "tos", "tng": "tng", "soft": "tng", "ops": "tng", "ds9": "ds9", "voy": "voy",
                                                                           "klingon": "klingon", "romulan": "romulan", "ferengi": "ferengi"}, "default": "tng"})

# ----------------------------------------------------------------------------- control messages

msg("Cobra.Server", "evennia", {"proto": [1], "server": "Evennia", "game": "CMCP proof of concept", "build": "poc-0.1", "max": 16384})
msg("Cobra.Server", "cobramush", {"proto": [1], "server": "CobraMUSH", "game": "Frontier Space", "build": "7.0.0", "max": 65536})
msg("Cobra.Hello", "squatclient", {
    "proto": 1, "client": {"name": "SquatClient", "version": "0.0.3", "kind": "gui"}, "max": 262144,
    "render": {"kind": "gpu", "fps": 60}, "context": True,
    "input": {"mouse": True, "keyboard": True, "gamepad": False, "touch": True, "drag_drop": True},
    "widgets": {"joystick": 1, "scope": 1, "lights": 1},
    "themes": ["tng", "soft", "romulan", "klingon", "tos", "ferengi", "ops"], "theme": "tng",
    "audio": {"play": True, "formats": ["ogg", "wav"], "recipes": True, "voices": 16},
    "packs": {"formats": [1], "inline": True, "https": True, "cache": [{"id": "fspace-std", "version": "0.9.0", "sha256": "0" * 64}]}})
msg("Cobra.Hello", "gtf", {
    "proto": 1, "client": {"name": "gtf", "version": "0.0.2", "kind": "tty"}, "max": 65536,
    "render": {"kind": "cell"}, "context": True,
    "input": {"mouse": False, "keyboard": True},
    "themes": ["plain"], "theme": "plain",
    "audio": {"play": False}, "packs": {"formats": [1], "inline": True, "https": True}})
msg("Cobra.Hello", "squatter", {
    "proto": 1, "client": {"name": "squatterd", "version": "0.4.0", "kind": "squatter"}, "max": 65536,
    "render": {"kind": "gpu"}, "context": True, "input": {"mouse": True, "keyboard": True, "touch": True, "drag_drop": True}, "widgets": {"joystick": 1, "scope": 1},
    "audio": {"play": True, "formats": ["ogg"]},
    "peers": [{"id": "dev-ab12", "kind": "gui", "role": "operator", "widgets": {"joystick": 1, "scope": 1}},
              {"id": "dev-cd34", "kind": "tty", "role": "viewer"}]})

COMMANDS = G.VERBS
dump(os.path.join(EX, "commands.catalogue.json"), COMMANDS)
SHIPREF = {"id": SHIP, "name": "SS Booty King", "class": "Marauder", "empire": "federation", "epoch": EPOCH, "ai": False,
           "theme": "tng", "pack": {"id": "fspace-std", "version": "1.0.0", "sha256": PACK_SHA}}
def chunk_commands(cmds, limit=9000):
    parts, cur, size = [], [], 0
    for c_ in cmds:
        sz = len(json.dumps(c_, separators=(",", ":")))
        if cur and size + sz > limit:
            parts.append(cur)
            cur, size = [], 0
        cur.append(c_)
        size += sz
    parts.append(cur)
    return parts


CPARTS = chunk_commands(COMMANDS)
PACKAGES = ["Space.Ship.Status", "Space.Damage.Stat", "Space.Damage.Teams", "Space.Power", "Space.Power.Group", "Space.Ops.Stat", "Space.Tractor",
            "Space.Contacts", "Space.Nav", "Space.Weapons", "Space.Shields", "Space.Fuel", "Space.Comms", "Space.Scan.Report", "Space.Map", "Space.Analysis",
            "Space.Transporter", "Ship.Orders", "Ship.Target", "Ship.Viewscreen", "Ship.Log", "Ship.Cargo", "Crew.Roster", "Crew.Medical", "Crew.Security",
            "Crew.Away", "Comms.Hails", "Comms.Treaties", "Mission.Objectives", "Mission.Offers"]
CONSOLES = [{"id": c_, "name": nm, "role": r_, "screens": [G.CONSOLE_SCREENS[c_]["pack"], G.CONSOLE_SCREENS[c_]["std"]] + G.CONSOLE_SCREENS[c_]["alternates"]}
            for r_, c_, nm, _ in G.ROLES]
msg("Cobra.Welcome", "std", {
    "proto": 1, "session": "s-7f3a91", "server": {"name": "Evennia", "build": "poc-0.1"},
    "ship": {"id": SHIP, "name": "SS Booty King", "class": "Marauder"},
    "packages": PACKAGES, "commands": CPARTS[0], "commands_parts": len(CPARTS), "consoles": CONSOLES,
    "limits": {"max_subs": 24, "cmd_rate_per_s": 10, "max_msg": 16384, "max_resync_per_s": 1},
    "assets": {"origin": "https://game.example:4443", "base": "/cmcp/v1"},
    "packs": [{"id": "fspace-std", "kind": "layout", "version": "1.0.0", "sha256": PACK_SHA, "size": PACK_SIZE, "inline": True,
               "url": "https://game.example:4443/cmcp/v1/blob/" + PACK_SHA, "needs": {"proto": 1}},
              {"id": "fspace-crew", "kind": "layout", "version": "1.0.0", "sha256": CREW_SHA, "size": CREW_SIZE,
               "url": "https://game.example:4443/cmcp/v1/blob/" + CREW_SHA, "needs": {"proto": 1}},
              {"id": "fspace-sounds", "kind": "sounds", "version": "1.0.0", "sha256": SP_SHA, "size": SP_SIZE,
               "url": "https://game.example:4443/cmcp/v1/blob/" + SP_SHA}],
    "features": ["sound.recipes", "ships", "packs.inline", "context.stack", "crew"]})
for i_, part_ in enumerate(CPARTS[1:], start=2):
    msg("Cobra.Commands", "part%d" % i_, {"part": i_, "parts": len(CPARTS), "commands": part_})
msg("Cobra.Bye", "no-common-version", {"reason": "no_common_version", "text": "server speaks proto 1 only"})
msg("Cobra.Error", "not-ready", {"code": "not_ready", "text": "send Cobra.Hello first"})

SUBS = [{"pkg": "Space.Damage.Stat", "rate_ms": 1000}, {"pkg": "Space.Damage.Teams"}, {"pkg": "Space.Power", "rate_ms": 1000},
        {"pkg": "Space.Power.Group", "rate_ms": 1000}, {"pkg": "Space.Ops.Stat"}, {"pkg": "Space.Tractor"}, {"pkg": "Space.Contacts", "rate_ms": 1000},
        {"pkg": "Space.Ship.Status", "rate_ms": 1000}]
msg("Cobra.Console", "manned-operations", {
    "rev": 3, "ship": SHIPREF, "console": {"id": "operations", "name": "Operations Console", "manned_by": "Nveid"},
    "reason": "manned", "screen": "fspace-std/operations", "title": "Operations", "subscribe": SUBS,
    "commands": ["dmg.assign", "power.set", "eng.main", "eng.aux", "hatch.toggle", "dock.doors", "tractor.lock", "tractor.engage", "tractor.reset",
                 "scan.srs", "scan.lrs", "scan.passive", "scan.internal", "scan.dock"]})
msg("Cobra.Console", "unmanned", {"rev": 4, "ship": SHIPREF, "console": None, "reason": "unmanned", "subscribe": [{"pkg": "Space.Ship.Status", "rate_ms": 1000}], "commands": []})
boarded = dict(SHIPREF, id="kdf-bortas", name="IKV Bortas", **{"class": "Raider"}, empire="klingon", epoch=2, theme="klingon",
               pack={"id": "fspace-klingon", "version": "1.2.0", "sha256": "ab" * 32},
               packs=[{"id": "fspace-klingon", "kind": "layout", "version": "1.2.0", "sha256": "ab" * 32, "size": 48211,
                       "url": "https://game.example:4443/cmcp/v1/blob/" + "ab" * 32}])
msg("Cobra.Console", "boarded-klingon", {"rev": 5, "ship": boarded, "console": {"id": "tactical", "name": "Tactical Console", "manned_by": "Nveid"},
                                         "reason": "boarded", "screen": "fspace-klingon/tactical",
                                         "subscribe": [{"pkg": "Space.Weapons", "rate_ms": 500}, {"pkg": "Space.Shields"}, {"pkg": "Space.Contacts", "rate_ms": 1000},
                                                       {"pkg": "Space.Ship.Status", "rate_ms": 1000}],
                                         "commands": ["target.lock", "weapon.fire", "weapon.torpedo"]})
ai = dict(boarded, ai=True)
msg("Cobra.Console", "ai-takeover", {"rev": 6, "ship": ai, "console": {"id": "tactical", "name": "Tactical Console", "manned_by": "AI"},
                                     "readonly": True, "reason": "ai_on", "screen": "fspace-klingon/tactical",
                                     "subscribe": [{"pkg": "Space.Weapons", "rate_ms": 500}, {"pkg": "Space.Shields"}, {"pkg": "Space.Contacts", "rate_ms": 1000},
                                                   {"pkg": "Space.Ship.Status", "rate_ms": 1000}], "commands": []})
msg("Cobra.Console", "taken-by-other", {"rev": 7, "ship": SHIPREF, "console": {"id": "operations", "name": "Operations Console", "manned_by": "Jamie"},
                                        "readonly": True, "reason": "taken", "screen": "fspace-std/operations",
                                        "subscribe": [{"pkg": "Space.Ops.Stat"}, {"pkg": "Space.Ship.Status"}], "commands": []})
msg("Cobra.Subscribe", "extra", {"subs": [{"pkg": "Space.Nav", "rate_ms": 500}, {"pkg": "Space.Fuel"}]})
msg("Cobra.Unsubscribe", "extra", {"pkgs": ["Space.Fuel"]})
msg("Cobra.Subscribed", "set", {"subs": [{"pkg": "Space.Power", "ok": True, "rate_ms": 1000, "source": "console"},
                                         {"pkg": "Space.Nav", "ok": True, "rate_ms": 500, "source": "client"},
                                         {"pkg": "Space.Weapons", "ok": False, "err": "not_subscribable"}]})
msg("Cobra.Resync", "power", {"pkg": "Space.Power", "have": 41})
msg("Cobra.Cmd", "dmg-assign", {"id": 17, "cmd": "dmg.assign", "args": {"team": 3, "system": "Port_Nacelle"}, "epoch": EPOCH})
msg("Cobra.Cmd", "power-set", {"id": 18, "cmd": "power.set", "args": {"target": "Weapons", "value": "50%"}, "epoch": EPOCH})
msg("Cobra.Cmd", "tractor-lock", {"id": 19, "cmd": "tractor.lock", "args": {"cid": 17}, "epoch": EPOCH})
msg("Cobra.Cmd", "scan-lrs-text-none", {"id": 31, "cmd": "scan.lrs", "text": "none", "epoch": EPOCH})
msg("Cobra.Cmd", "scan-passive-text-none", {"id": 32, "cmd": "scan.passive", "args": {"cid": 17}, "text": "none", "epoch": EPOCH})
msg("Cobra.Cmd", "alert-set", {"id": 33, "cmd": "alert.set", "args": {"level": "red"}, "epoch": EPOCH})
msg("Cobra.Context.Close", "console", {"id": 41, "key": "console", "ctx": 4, "kind": "console", "reason": "user"})
msg("Cobra.Context.Close", "special-room", {"id": 42, "key": "room:transporter", "ctx": 3, "kind": "room"})
msg("Cobra.Reply", "close-refused", {"id": 43, "ok": False, "err": "not_permitted", "hint": "Hold position: boarders are on deck 4."})
msg("Cobra.Console", "no-ship", {"rev": 23, "ship": {"id": "none", "name": "No ship", "epoch": 2, "ai": False}, "console": None, "reason": "unmanned", "subscribe": [], "commands": []})
msg("Cobra.Reply", "ok", {"id": 17, "ok": True})
msg("Cobra.Reply", "text-suppressed", {"id": 31, "ok": True, "text": "suppressed"})
msg("Cobra.Reply", "not-available", {"id": 21, "ok": False, "err": "not_available", "hint": "That function is not available from this console.", "hint_cmd": "man opera"})
msg("Cobra.Reply", "ship-on-ai", {"id": 22, "ok": False, "err": "ship_on_ai", "hint": "This ship is under AI control. Take it back with: ai off", "hint_cmd": "ai off"})
msg("Cobra.Reply", "stale-ship", {"id": 23, "ok": False, "err": "stale_ship", "hint": "You boarded another ship; the command was for the old one."})
msg("Cobra.Event", "red-alert", {"type": "alert", "level": "red", "text": "Red alert!", "t": 1794674000000})
msg("Cobra.Event", "fire-phaser", {"type": "fire", "data": {"kind": "phaser", "from": "self", "to": 17, "mount": "Fore_Phaser_1"}, "t": 1794674004000})
msg("Cobra.Event", "hit-shield", {"type": "hit", "data": {"cid": "self", "shield": True, "facing": "port", "strength": 0.7}, "t": 1794674004100})
msg("Cobra.Event", "hit-hull", {"type": "hit", "data": {"cid": "self", "shield": False, "facing": "starboard", "damage": 180}, "t": 1794674004600})
msg("Cobra.Event", "destroyed", {"type": "destroyed", "data": {"cid": 17}, "t": 1794674009000})
msg("Cobra.Pack.Get", "std", {"id": "fspace-std", "version": "1.0.0", "sha256": PACK_SHA})
msg("Cobra.Pack.Data", "part1", {"id": "fspace-std", "version": "1.0.0", "sha256": PACK_SHA, "part": 1, "parts": 3, "data": "eyJmb3JtYXQiOjEs"})
msg("Cobra.Pack.Cancel", "std", {"id": "fspace-std", "sha256": PACK_SHA})
msg("Cobra.Pack.Fail", "std", {"id": "fspace-std", "sha256": PACK_SHA, "err": "not_found"})
msg("Sound.Play", "red-alert", {"key": "alert", "event": "red_alert", "loop": True, "volume": 0.8, "priority": 8})
msg("Sound.Play", "hull-hit", {"event": "hull_hit", "params": {"damage": 0.35}, "pan": -0.4})
msg("Sound.Play", "shield-hit", {"event": "shield_hit", "params": {"facing": "port", "strength": 0.7, "pan": -0.7}})
msg("Sound.Stop", "alert", {"key": "alert", "fade_ms": 300})

# ----------------------------------------------------------------------------- data packages (real numbers from the live dev game)

msg("Space.Damage.Stat", "full", data(1, {"hull": {"cur": 806.16, "max": 875.0},
                                         "systems": {"Port_Nacelle": {"cur": 86.4, "max": 100.0}, "Starboard_Nacelle": {"cur": 86.4, "max": 100.0}}}, True,
                                     t=1794674001000, tick=4412))
msg("Space.Damage.Stat", "delta", data(2, {"hull": {"cur": 806.9}}, False, t=1794674002000, tick=4413))
msg("Space.Damage.Teams", "full", data(1, {"teams": {str(i): {"crew": 10, "assign": "Hull"} for i in range(1, 6)},
                                          "assignable": ["Hull", "Port_Nacelle", "Starboard_Nacelle"]}, True))
msg("Space.Damage.Teams", "delta", data(2, {"teams": {"3": {"assign": "Port_Nacelle"}}}, False))
msg("Space.Power", "full", data(1, {
    "pools": {"main_w": 5.4e9, "aux_w": 1e9, "battery_w": 4e6, "total_w": 6.4e9},
    "components": {"w": 3.855e9, "pct": 60}, "repair": {"w": 0, "pct": 0}, "battery_charge": {"w": 150, "pct": 0},
    "generators": {"Warp_Core": {"kind": "main", "setting_pct": 100, "output_w": 5.4e9, "max_w": 5.4e9, "status": "running"},
                   "Impulse_Engine": {"kind": "aux", "setting_pct": 100, "output_w": 1e9, "max_w": 1e9, "status": "running"},
                   "Battery": {"kind": "emergency", "setting_pct": 100, "status": "standing by"}},
    "groups": {"1": {"name": "Arrays", "pct": 5, "w": 350e6}, "2": {"name": "Cloak", "pct": 0, "w": 0}, "3": {"name": "Fuel", "pct": 0, "w": 0},
               "4": {"name": "Operations", "pct": 0, "w": 4.5e6}, "5": {"name": "Shields", "pct": 0, "w": 0},
               "6": {"name": "Warp", "pct": 55, "w": 3.5e9}, "7": {"name": "Weapons", "pct": 0, "w": 0}}}, True))
msg("Space.Power", "delta", data(2, {"groups": {"7": {"pct": 50, "w": 3.2e9}}, "components": {"pct": 61}}, False))
msg("Space.Power.Group", "full", data(1, {"groups": {"1": {"name": "Arrays", "pct": 5, "w": 350e6, "components": {
    "Long_Range_Sensor": {"share_pct": 30, "consumption_pct": 13, "powered_pct": 100, "priority": "Normal", "requested_w": 45000.0, "unit_w": 45000.0},
    "Short_Range_Sensor": {"share_pct": 3, "consumption_pct": 1, "powered_pct": 100, "priority": "Normal", "requested_w": 5000.0, "unit_w": 5000.0},
    "Subspace_Array": {"share_pct": 67, "consumption_pct": 86, "powered_pct": 100, "priority": "Normal", "requested_w": 300000.0, "unit_w": 300000.0}}}}}, True))
msg("Space.Ops.Stat", "full", data(1, {
    "transponder": {"on": True, "code": "FCGR7043"}, "vessel": {"name": "SS Booty King", "class": "Marauder", "mass": {"value": 0.02, "unit": "gt"}, "visibility_m": 6404092.62},
    "hatch": "closed", "can_land": True, "can_launch": True, "docking_doors": "not_present"}, True))
msg("Space.Tractor", "full", data(1, {"power_pct": 100, "integrity_pct": 100, "destination": None, "lock": None, "engaged": False}, True))
msg("Space.Tractor", "delta", data(2, {"lock": {"cid": 17, "name": "UFP40EA1"}}, False))
AU = 149597870700.0
msg("Space.Contacts", "full", data(1, {"contacts": {
    "3": {"cid": 3, "name": "Vulcan", "bearing": {"az": 333, "mark": 22}, "rel": {"az": 271, "mark": -27}, "distance_m": 394044000.0, "distance_text": "394044km", "facing": "lP:la", "type": "Planet", "class": "M", "empire": "vulcan", "faction": "Vulcan"},
    "5": {"cid": 5, "name": "40 Eridani A", "bearing": {"az": 94, "mark": 33}, "rel": {"az": 166, "mark": -4}, "distance_m": 0.87 * AU, "distance_text": "0.87AU", "facing": "-A:LP"},
    "17": {"cid": 17, "name": "UFP40EA1", "bearing": {"az": 108, "mark": 22}, "rel": {"az": 152, "mark": 3}, "distance_m": 1.09 * AU, "distance_text": "1.09AU", "facing": "-a:hP",
            "type": "Ship", "class": "Marauder", "empire": "federation", "faction": "United Federation", "iff": "friend", "size_m": 120,
            "heading": {"az": 20, "mark": 0, "roll": 0}, "integrity": {"hull": 0.9, "port_nacelle": 1.0, "starboard_nacelle": 0.8}},
    "15": {"cid": 15, "name": "UFPTRukh", "bearing": {"az": 337, "mark": 26}, "rel": {"az": 265, "mark": -28}, "distance_m": 775968000.0, "distance_text": "775968km", "facing": "lP:LA"},
    "11": {"cid": 11, "name": "AST5716", "bearing": {"az": 258, "mark": -89}, "rel": {"az": 0, "mark": 60}, "distance_m": 797.8, "distance_text": "797.8m", "facing": "AF:AS"}}}, True))
msg("Space.Contacts", "delta", data(2, {"contacts": {"11": {"distance_m": 640.2, "distance_text": "640.2m"}, "15": None}}, False))
msg("Space.Ship.Status", "full", data(1, {"name": "SS Booty King", "class": "Marauder", "alert": "green", "hull": {"cur": 806.16, "max": 875.0},
                                          "shields_pct": 0, "core_pct": 60, "power_pct": 100, "lock": None}, True))
msg("Space.Nav", "full", data(1, {"speed_mps": 0.0, "bearing": {"az": 258.52, "mark": -30.0}, "heading": {"az": 0.0, "mark": 0.0, "roll": 1.7},
                                  "warp": {"factor": 0.0, "max": 9.0},
                                  "position": {"quadrant": "Beta+", "sector": [1300, 0, 2], "system": [1187, 482, 1500]}}, True))
msg("Space.Weapons", "full", data(1, {"mounts": {"Fore_Phaser_1": {"type": "phaser", "state": "ready", "charge_pct": 100, "arc": "fore", "range_m": 500000.0},
                                                 "Aft_Phaser_1": {"type": "phaser", "state": "charging", "charge_pct": 42, "arc": "aft", "range_m": 500000.0}},
                                      "tubes": {"1": {"state": "loaded", "loaded": "Photon"}, "2": {"state": "empty", "loaded": None}},
                                      "stock": {"Photon": 12}, "target": None}, True))
msg("Space.Shields", "full", data(1, {"up": True, "facings": {"fore": {"pct": 100, "strength": 1.0}, "aft": {"pct": 100, "strength": 1.0},
                                                              "port": {"pct": 80, "strength": 0.8}, "starboard": {"pct": 100, "strength": 1.0}}, "frequency": 1.5}, True))
msg("Space.Longrange", "full", data(1, {"mode": "lrs", "range_m": 2.0e9, "taken_at": 1763158203000, "contacts": {
    "1": {"lrid": 1, "name": "warp signature", "bearing": {"az": 31.0, "mark": 2.0}, "distance_m": 1.62e9, "distance_text": "1.62 Gm", "signature": "warp signature", "iff": "unknown"},
    "2": {"lrid": 2, "bearing": {"az": 204.5, "mark": -8.0}, "distance_m": 9.4e8, "distance_text": "940 Mm", "signature": "starbase", "type": "station", "iff": "friend"}}}, True))
msg("Space.Fuel", "full", data(1, {"tanks": {"Deuterium": {"cur": 498814, "max": 500000, "unit": "kg"}, "Antimatter": {"cur": 299334, "max": 300000, "unit": "kg"}}}, True))
msg("Space.Comms", "full", data(1, {"channels": {"1": {"name": "Hailing", "freq": 1.2, "active": True}}, "transmitting": False}, True))
msg("Space.Scan.Report", "passive", {
    "ship": SHIP, "epoch": EPOCH, "cid": 3, "kind": "passive", "transponder_id": "UFPVulcan",
    "position": {"quadrant": "Beta+", "sector": [1300, 0, 2], "system": [47312360764586.085938, 47193927984920.625000, 47230845394871.898438]},
    "fields": {"heading": "0.0/0.0", "roll": 1.7, "speed_mps": 0.0, "angular_size": 0.943, "angular_velocity": 0.0, "visibility_m": 2319914.94,
               "power_output": "0.9 tW", "radius_km": 6593, "type": "Planet", "class": "M", "other": "No unusual readings detected"},
    "text": ["  Passive Scan Report", "  Transponder ID: UFPVulcan", "  Type: Planet", "  Class: M"], "t": 1794674003000})

# ----------------------------------------------------------------------------- the crew game (spec/18): consoles, contexts, new packages
T0 = 1794674100000
SHIPID = {"id": SHIP, "epoch": EPOCH}
ROSTER = {"roles": {
    "captain": {"console": "command", "holder": "Mara", "ai": False, "ai_mode": "off", "efficiency": 1.0, "status": "ok"},
    "helm": {"console": "navigation", "holder": None, "ai": True, "ai_mode": "auto", "efficiency": 0.85, "status": "ok"},
    "tactical": {"console": "tactical", "holder": "Ilex", "ai": False, "ai_mode": "advise", "efficiency": 1.0, "status": "ok"},
    "operations": {"console": "operations", "holder": "Dov", "ai": False, "ai_mode": "auto", "efficiency": 0.9, "status": "degraded"},
    "engineering": {"console": "engineering", "holder": None, "ai": True, "ai_mode": "auto", "efficiency": 0.8, "status": "ok"},
    "science": {"console": "science", "holder": None, "ai": True, "ai_mode": "advise", "efficiency": 0.8, "status": "ok"},
    "communications": {"console": "communications", "holder": None, "ai": True, "ai_mode": "auto", "efficiency": 0.8, "status": "ok"},
    "medical": {"console": "medical", "holder": None, "ai": True, "ai_mode": "auto", "efficiency": 0.8, "status": "ok"},
    "security": {"console": "security", "holder": None, "ai": True, "ai_mode": "auto", "efficiency": 0.8, "status": "ok"}},
    "crew": {"c1": {"name": "Lt. Okonkwo", "role": "engineering", "deck": "deck2", "status": "ok", "efficiency": 0.9},
             "c2": {"name": "Ens. Pell", "role": "operations", "deck": "deck1", "status": "injured", "efficiency": 0.6}},
    "totals": {"aboard": 24, "injured": 2, "dead": 0, "away": 0}}

# consoles: a captain's chair, an AI-held console and the hand-off when a player takes it
cmd_console = dict(SHIPREF)
msg("Cobra.Console", "command-chair", {
    "rev": 10, "ship": dict(SHIPREF, pack={"id": "fspace-crew", "version": "1.0.0", "sha256": CREW_SHA}),
    "console": {"id": "command", "name": "Command Chair", "manned_by": "Mara"}, "reason": "manned", "screen": "fspace-crew/command", "title": "Command",
    "subscribe": [{"pkg": p_, "rate_ms": 1000} for p_ in G.console_packages("command") if p_ != "Space.Ship.Status"][:12],
    "commands": G.verbs_for("command")})
msg("Cobra.Console", "ai-holds-console", {
    "rev": 11, "ship": SHIPREF, "console": {"id": "engineering", "name": "Engineering Console", "manned_by": "AI crew (Lt. Okonkwo)", "ai": True},
    "readonly": True, "reason": "unmanned", "screen": "fspace-crew/engineering",
    "subscribe": [{"pkg": "Space.Power", "rate_ms": 1000}, {"pkg": "Space.Damage.Stat", "rate_ms": 1000}], "commands": []})
msg("Cobra.Console", "handoff-to-player", {
    "rev": 12, "ship": SHIPREF, "console": {"id": "engineering", "name": "Engineering Console", "manned_by": "Dov", "ai": False},
    "reason": "handoff", "screen": "fspace-crew/engineering",
    "subscribe": [{"pkg": p_, "rate_ms": 1000} for p_ in ("Space.Power", "Space.Power.Group", "Space.Damage.Stat", "Space.Damage.Teams")],
    "commands": G.verbs_for("engineering")})

# the context stack
TR = G.ROOMS["transporter"]
msg("Cobra.Context", "push-shiproom", {"rev": 12, "ship": {"id": "ss-booty-king", "epoch": EPOCH}, "op": "push", "reason": "entered",
    "context": {"key": "room:shiproom", "ctx": 9, "kind": "room", "id": "shiproom", "name": "Corridor 2", "screen": "std.shiproom", "title": "Corridor 2", "priority": 35, "subscribe": [], "commands": []}})
msg("Cobra.Context", "push-transporter-room", {
    "rev": 13, "ship": SHIPID, "op": "push", "reason": "entered",
    "context": {"key": "room:transporter", "ctx": 3, "kind": "room", "id": "transporter", "name": TR["name"], "screen": TR["screen"], "priority": 50,
                "subscribe": [{"pkg": p_, "rate_ms": 500} for p_ in TR["subscribe"]], "commands": TR["commands"]}})
msg("Cobra.Context", "pop-transporter-room", {"rev": 14, "ship": SHIPID, "op": "pop", "reason": "left", "key": "room:transporter", "ctx": 3})
msg("Cobra.Context", "push-boarding-event", {
    "rev": 15, "ship": SHIPID, "op": "push", "reason": "event",
    "context": {"key": "event:boarding", "ctx": 4, "kind": "event", "id": "boarding", "name": "Boarding alert", "screen": "fspace-crew/security", "priority": 80,
                "ttl_s": 600, "subscribe": [{"pkg": "Crew.Security", "rate_ms": 500}], "commands": ["security.deploy", "security.seal", "security.lockdown"]}})
msg("Cobra.Context", "set-resume", {
    "rev": 16, "ship": SHIPID, "op": "set", "reason": "resume",
    "stack": [{"key": "console", "ctx": 10, "kind": "console", "id": "operations", "name": "Operations Console", "screen": "fspace-crew/operations", "priority": 100,
               "subscribe": [{"pkg": "Space.Power", "rate_ms": 1000}, {"pkg": "Space.Transporter", "rate_ms": 500}], "commands": G.verbs_for("operations")},
              {"key": "room:transporter", "ctx": 11, "kind": "room", "id": "transporter", "name": TR["name"], "screen": TR["screen"], "priority": 50,
               "subscribe": [{"pkg": "Space.Transporter", "rate_ms": 500}], "commands": TR["commands"]}]})
msg("Cobra.Context", "clear", {"rev": 17, "ship": SHIPID, "op": "clear", "reason": "reset"})

# data: ship-level packages
msg("Ship.Orders", "full", data(1, {"stance": "balanced", "orders": {
    "12": {"id": 12, "kind": "order", "from": "captain", "to": "tactical", "priority": "urgent", "text": "Hold fire until they cross the line", "state": "acked", "t": T0,
           "expires_t": T0 + 300000},
    "13": {"id": 13, "kind": "request", "from": "tactical", "to": "engineering", "priority": "priority", "text": "Weapons need more power", "state": "issued",
           "req_kind": "power", "group": "Weapons", "pct": 60, "t": T0 + 5000}}}, True, t=T0))
msg("Ship.Orders", "delta", data(2, {"orders": {"13": {"state": "accepted"}}}, False, t=T0 + 9000))
msg("Ship.Target", "full", data(1, {"designated": {"cid": 17, "by": "science", "t": T0, "note": "Port shield is thin"}, "secondary": {"11": {"by": "tactical"}}}, True))
msg("Ship.Viewscreen", "full", data(1, {"mode": "target", "cid": 17, "by": "captain", "hail": None}, True))
msg("Ship.Log", "full", data(1, {"entries": {
    "1": {"id": 1, "t": T0 - 60000, "kind": "system", "text": "Red alert cleared", "severity": "info"},
    "2": {"id": 2, "t": T0, "kind": "order", "text": "Captain to tactical: hold fire until they cross the line", "from": "captain", "severity": "info"},
    "3": {"id": 3, "t": T0 + 5000, "kind": "request", "text": "Tactical asks engineering for 60% power to Weapons", "from": "tactical", "severity": "info"}}}, True))
msg("Ship.Log", "delta", data(2, {"entries": {"4": {"id": 4, "t": T0 + 9000, "kind": "announce", "text": "All hands: shields up", "from": "captain", "severity": "warn"}}}, False))
msg("Ship.Cargo", "full", data(1, {"bays": {
    "bay1": {"name": "Main bay", "capacity": 2000, "used": 740, "items": {"rations": {"name": "Rations", "qty": 300, "kind": "supply", "mass": 150},
                                                                         "probe": {"name": "Sensor probes", "qty": 6, "kind": "equipment", "mass": 60}}},
    "bay2": {"name": "Aft bay", "capacity": 800, "used": 0, "items": {}}}, "jettison_ok": True}, True))
msg("Crew.Roster", "full", data(1, ROSTER, True))
msg("Crew.Roster", "delta", data(2, {"roles": {"security": {"holder": "Quill", "ai": False, "status": "ok", "efficiency": 1.0}}}, False))
msg("Crew.Medical", "full", data(1, {"sickbay": {"beds": 6, "used": 2}, "casualties": {
    "k1": {"name": "Ens. Pell", "role": "operations", "deck": "deck1", "injury": "serious", "state": "treating", "eta_s": 120, "team": "med1"},
    "k2": {"name": "Cpl. Voss", "role": "security", "deck": "deck3", "injury": "minor", "state": "untreated", "eta_s": 0, "team": None}},
    "teams": {"med1": {"size": 3, "assign": "k1", "state": "busy"}, "med2": {"size": 2, "assign": None, "state": "ready"}},
    "quarantine": {"deck4": False}, "penalty": {"operations": 0.1}}, True))
msg("Crew.Security", "full", data(1, {
    "decks": {"deck1": {"name": "Bridge deck", "integrity": 100, "sealed": False, "intruders": 0, "atmosphere": "ok"},
              "deck2": {"name": "Engineering", "integrity": 92, "sealed": False, "intruders": 0, "atmosphere": "ok"},
              "deck3": {"name": "Crew quarters", "integrity": 70, "sealed": True, "intruders": 3, "atmosphere": "ok"},
              "deck4": {"name": "Cargo", "integrity": 100, "sealed": False, "intruders": 0, "atmosphere": "ok"}},
    "intruders": {"i1": {"deck": "deck3", "count": 3, "state": "engaged", "armed": True}},
    "teams": {"sec1": {"name": "Security Alpha", "size": 4, "state": "engaged", "deck": "deck3", "order": "repel", "arm": "armed"},
              "sec2": {"name": "Security Bravo", "size": 4, "state": "standby", "deck": None, "order": "guard", "arm": "standby"}},
    "cells": {"cell1": {"occupant": None, "state": "empty"}, "cell2": {"occupant": "Raider captain", "state": "occupied"}}, "lockdown": False}, True))
msg("Crew.Away", "full", data(1, {"teams": {"alpha": {"name": "Away Team Alpha", "members": 3, "state": "away", "location": {"cid": 11, "name": "AST5716"},
                                                      "order": "explore", "health_pct": 100, "report": "Surface scan under way"}}}, True))
msg("Comms.Hails", "full", data(1, {"frequency": 412.5, "hails": {"5": {
    "id": 5, "cid": 17, "name": "UFP40EA1", "faction": "Federation", "state": "negotiating",
    "portrait": {"model": "face", "params": {"seed": 12, "tint": "#8fa3ff"}, "mood": "friendly"},
    "lines": {"1": {"from": "them", "text": "Marauder, state your intentions."}, "2": {"from": "us", "text": "Passing through. We mean no harm."}},
    "options": {"o1": {"text": "Request safe passage", "kind": "offer", "enabled": True}, "o2": {"text": "Offer trade", "kind": "offer", "enabled": True},
                "o3": {"text": "Warn them off", "kind": "threat", "enabled": True}},
    "attitude": 25, "deadline_s": 90}}}, True))
msg("Comms.Treaties", "full", data(1, {"treaties": {"2": {"id": 2, "with": "Federation", "kind": "passage", "state": "active", "terms": "Free passage through the 40 Eridani system",
                                                          "since_t": T0 - 3600000, "expires_t": T0 + 7200000}}}, True))
msg("Mission.Objectives", "full", data(1, {"mission": {"id": "m-salvage", "title": "Salvage run", "briefing": "Recover the beacon from the asteroid AST5716 and return."},
                                           "objectives": {"o1": {"id": "o1", "title": "Reach AST5716", "text": "Fly to the asteroid and match speed", "state": "done", "optional": False},
                                                          "o2": {"id": "o2", "title": "Recover the beacon", "text": "Send an away team", "state": "active", "optional": False,
                                                                 "progress": {"cur": 1, "max": 3}, "waypoint": "wp1"},
                                                          "o3": {"id": "o3", "title": "Avoid detection", "text": "Stay under Yellow alert", "state": "active", "optional": True}},
                                           "tracked": "o2", "running": {"m-salvage": {"title": "Salvage run", "done": 1, "total": 3},
                                                                          "m-escort": {"title": "Escort the freighter", "done": 0, "total": 2}}}, True))
msg("Mission.Offers", "full", data(1, {"offers": {
    "m-survey": {"id": "m-survey", "title": "Survey the nebula", "briefing": "Map the ion storm at the edge of the sector.", "giver": "Starfleet Operations",
                 "reward": "400 credits", "difficulty": 3, "expires_t": T0 + 1800000},
    "m-patrol": {"id": "m-patrol", "title": "Border patrol", "briefing": "Two hours on the Klingon border.", "giver": "Admiral Voss", "difficulty": 5}}}, True))
msg("Space.Map", "full", data(1, {"sector": {"id": "40-eridani", "name": "40 Eridani", "size_m": 2e9},
                                  "bodies": {"star-a": {"id": "star-a", "kind": "star", "name": "40 Eridani A", "pos_m": [1.1e9, 0.9e9, 1.0e9], "radius_m": 7e8},
                                             "vulcan": {"id": "vulcan", "kind": "planet", "name": "Vulcan", "pos_m": [0.3e9, 1.2e9, 1.0e9], "radius_m": 6.5e6},
                                             "ast5716": {"id": "ast5716", "kind": "asteroids", "name": "AST5716", "pos_m": [1.0e9, 1.0e9, 1.0e9], "radius_m": 400}},
                                  "waypoints": {"wp1": {"id": "wp1", "name": "Beacon site", "pos_m": [1.0e9, 1.0e9, 1.0e9], "by": "science"}},
                                  "course": {"legs": ["wp1"], "leg": 0, "eta_s": 540, "dist_m": 8.2e7, "mode": "impulse", "engaged": True}}, True))
msg("Space.Map", "delta", data(2, {"waypoints": {"wp2": {"id": "wp2", "name": "Fallback", "pos_m": [0.9e9, 0.9e9, 1.0e9], "by": "navigation"}}}, False))
msg("Space.Analysis", "full", data(1, {"analyses": {"17": {
    "cid": 17, "kind": "shields", "state": "done", "progress": 100, "by": "science",
    "findings": {"class": "Marauder", "hull_pct": 100, "shield_freq": 412.5, "weak_facing": "port",
                 "weaknesses": {"w1": {"system": "port_shield_emitter", "effect": "Shield drops 30% faster on the port facing", "bonus": 0.3}},
                 "crew": 18, "cargo": "mining equipment", "threat": 3.5}}}}, True))
msg("Space.Transporter", "full", data(1, {
    "state": "ready", "mode": None,
    "pads": {"1": {"label": "Pad 1", "state": "occupied", "occupants": {"a1": {"name": "Lt. Okonkwo", "role": "engineering", "kind": "crew"}, "a2": {"name": "Ens. Pell", "role": "operations", "kind": "crew"}}},
             "2": {"label": "Pad 2", "state": "empty", "occupants": {}}, "3": {"label": "Pad 3", "state": "empty", "occupants": {}}, "4": {"label": "Pad 4", "state": "empty", "occupants": {}}},
    "destinations": {"11": {"cid": 11, "name": "AST5716", "distance_m": 797.8, "distance_text": "797.8m", "in_range": True, "status": "ready", "reasons": [], "lock_quality": 0.82},
                     "15": {"cid": 15, "name": "UFPTRukh", "distance_m": 775968000.0, "in_range": False, "status": "blocked", "reasons": ["range", "shields"], "reason_text": "out of range; their shields are up", "lock_quality": 0.0},
                     "17": {"cid": 17, "name": "UFP40EA1", "distance_m": 1.63e11, "in_range": False, "status": "blocked", "reasons": ["range"], "lock_quality": 0.0}},
    "selected": {"cid": 11}, "lock": {"state": "held", "quality": 0.82, "dest": 11}, "buffer": {"level": 0.7, "integrity": 0.96},
    "power": {"draw_w": 2.4e6, "available_w": 6.0e6, "allocated_pct": 40}, "tune": {"power_pct": 40, "pattern_pct": 65},
    "progress": {"pct": 0, "phase": "idle", "eta_s": 0}, "range_m": 40000.0, "cooldown_s": 0.0}, True))
msg("Space.Transporter", "delta", data(2, {"state": "energizing", "mode": "down", "progress": {"pct": 35, "phase": "transit", "eta_s": 4}, "buffer": {"level": 0.35}}, False))

# ----------------------------------------------------------------------------- transcripts (human-readable wire traces)

def hexs(b):
    return " ".join("%02x" % x for x in b)


def frame_line(direction, pkg, payload):
    f = encode_frame(pkg, payload)
    return "%s  %-18s %s\n      %s" % (direction, pkg, json.dumps(payload, separators=(",", ":"), ensure_ascii=False)[:150], hexs(f)[:240] + (" ..." if len(hexs(f)) > 240 else ""))


T = []
T.append("# Transcript 1: full session, Evennia PoC, SquatClient. S->C server to client, C->S client to server.\n"
         "# Telnet commands are shown as words with their bytes. GMCP frames show the package, the JSON and the frame in hex.\n")
T += ["S->C  IAC WILL GMCP          ff fb c9", "C->S  IAC DO GMCP            ff fd c9",
      "      (TTYPE, NAWS, CHARSET negotiation happens in parallel and is unchanged; the first TTYPE answer is TINYFUGUE)"]
T.append(frame_line("C->S", "Core.Hello", {"client": "SquatClient", "version": "0.0.3"}))
T.append(frame_line("C->S", "Core.Supports.Set", ["Cobra 1"]))
T.append(frame_line("S->C", "Cobra.Server", json.load(open(os.path.join(MSG, "Cobra.Server--evennia.json")))["payload"]))
T.append(frame_line("C->S", "Cobra.Hello", {"proto": 1, "client": {"name": "SquatClient", "version": "0.0.3", "kind": "gui"}, "max": 262144}))
T.append("S->C  Cobra.Welcome        (see examples/messages/Cobra.Welcome--std.json: packages, commands, consoles, packs)")
T.append("C->S  Cobra.Pack.Get       fspace-std 1.0.0   (only if the client has no cached copy with that sha256)")
T.append("S->C  Cobra.Pack.Data x N  (base64 chunks; the client verifies sha256 over the reassembled bytes)")
T.append("      # the player types: man opera")
T.append(frame_line("S->C", "Cobra.Console", json.load(open(os.path.join(MSG, "Cobra.Console--manned-operations.json")))["payload"]))
T.append("S->C  Space.Damage.Stat    full seq 1 ... then Space.Power, Space.Power.Group, Space.Ops.Stat, Space.Tractor, Space.Contacts, Space.Ship.Status (each full, seq 1)")
T.append("      # the player clicks team 3, then Port_Nacelle")
T.append(frame_line("C->S", "Cobra.Cmd", {"id": 17, "cmd": "dmg.assign", "args": {"team": 3, "system": "Port_Nacelle"}, "epoch": 1}))
T.append("      # the client echoes the text form to the output pane:   > dmg assign 3=Port_Nacelle")
T.append(frame_line("S->C", "Cobra.Reply", {"id": 17, "ok": True}))
T.append(frame_line("S->C", "Space.Damage.Teams", {"seq": 2, "ship": SHIP, "epoch": 1, "full": False, "d": {"teams": {"3": {"assign": "Port_Nacelle"}}}}))
T.append("      # the player types: unman")
T.append(frame_line("S->C", "Cobra.Console", json.load(open(os.path.join(MSG, "Cobra.Console--unmanned.json")))["payload"]))
open(os.path.join(EX, "transcripts", "01-full-session.txt"), "w").write("\n".join(T) + "\n")

T = ["# Transcript 2: a stock GMCP client (Mudlet-like) connects to the same server. No CMCP traffic is ever sent to it.\n",
     "S->C  IAC WILL GMCP          ff fb c9", "C->S  IAC DO GMCP            ff fd c9",
     frame_line("C->S", "Core.Hello", {"client": "Mudlet", "version": "4.17"}),
     frame_line("C->S", "Core.Supports.Set", ["Char 1", "Room 1", "Comm 1"]),
     "      # the server sees no \"Cobra\" entry: state stays OFF, nothing named Cobra.* or Space.* is sent, ever.",
     "      # Standard packages the client declared (Char.*, Room.*) may be sent as usual; the game plays as text."]
open(os.path.join(EX, "transcripts", "02-stock-client.txt"), "w").write("\n".join(T) + "\n")

T = ["# Transcript 3: boarding another ship, then an AI takeover while a screen is open.\n",
     "      # player is manning Operations on ss-booty-king (epoch 1), data flowing with seq 41 ...",
     "      # the player types: board bortas"]
T.append(frame_line("S->C", "Cobra.Console", json.load(open(os.path.join(MSG, "Cobra.Console--boarded-klingon.json")))["payload"]))
T.append("      # client: ship id/epoch changed -> discard ALL old state, drop old subscriptions, show built-in theme while it fetches pack fspace-klingon")
T.append("S->C  Space.Weapons        full seq 1 epoch 2 (ship kdf-bortas); a late Space.Power seq 42 epoch 1 for ss-booty-king is DROPPED as stale")
T.append("      # an admin runs: ai on   (on the boarded ship)")
T.append(frame_line("S->C", "Cobra.Console", json.load(open(os.path.join(MSG, "Cobra.Console--ai-takeover.json")))["payload"]))
T.append("      # the screen stays open, read-only; the player clicks FIRE anyway (should not be possible, but a click raced the message):")
T.append(frame_line("C->S", "Cobra.Cmd", {"id": 31, "cmd": "weapon.fire", "args": {"mount": "all"}, "epoch": 2}))
T.append(frame_line("S->C", "Cobra.Reply", {"id": 31, "ok": False, "err": "ship_on_ai", "hint": "This ship is under AI control. Take it back with: ai off", "hint_cmd": "ai off"}))
open(os.path.join(EX, "transcripts", "03-boarding-and-ai.txt"), "w").write("\n".join(T) + "\n")

with open(os.path.join(EX, "constants.json"), "w") as f:
    json.dump({"crew_pack_sha256": CREW_SHA, "pack_sha256": PACK_SHA, "pack_size": PACK_SIZE, "sound_pack_sha256": SP_SHA, "sound_pack_size": SP_SIZE}, f, indent=2)
    f.write("\n")
print("examples written; fspace-std sha256", PACK_SHA)
