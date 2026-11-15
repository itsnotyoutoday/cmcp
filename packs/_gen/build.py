#!/usr/bin/env python3
"""Generates the four empire packs: python3 packs/_gen/build.py   (writes packs/fspace-*/pack.json, deterministic)."""
import json, os, sys, math
HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
from art import build, n
from common import zone_list
import screens as S
import planets
import fed, klingon, romulan, ferengi
import layouts

OUT = os.path.abspath(os.path.join(HERE, ".."))
SIZE = {"cruiser": 300, "frigate": 150, "scout": 70, "warbird": 280, "freighter": 220, "marauder": 120, "station": 2000}
CLASS_KEYS = {  # contact `class` / `type` keys the scene art maps (keys cannot contain spaces)
}

def tokens(**kw):
    t = {"color.damage": "#ff3030a0"}
    t.update(kw)
    return t

EMPIRES = {
    "federation": dict(
        crew_names=dict(command="Command", navigation="Navigation", engineering="Engineering", science="Science", communications="Communications", medical="Sickbay", security="Security", cargo="Cargo Bay", away="Away Team"),
        words={},
        id="fspace-federation", title="Frontier Space: Meridian Accord consoles (Federation-like)", theme="tng", mod=fed,
        classes=["cruiser", "frigate", "scout", "freighter", "marauder", "station"],
        labels=[("Explorer Cruiser", "cruiser"), ("Cruiser", "cruiser"), ("Frigate", "frigate"), ("Scout", "scout"), ("Freighter", "freighter"), ("Marauder", "marauder"), ("Station", "station")],
        flagship="cruiser", sound=("fspace-sounds", "1.0.0"), era="tng",
        tokens=tokens(**{"color.bg": "#02030a", "color.panel": "#14101e", "color.text": "#ffe3c2", "color.dim": "#9a8fb8", "color.accent": "#ff9900", "color.accent2": "#99ccff",
                         "color.ok": "#66dd88", "color.warn": "#ffcc66", "color.alert": "#ff3b30", "font.body": "Antonio", "font.title": "Antonio", "radius": 22, "stroke": 2,
                         "color.engine": "#7fd0ff", "color.impulse": "#ff9a3a"}),
        backdrop=dict(kind="stars", seed=4711, density=.35, color="@color.dim"), atmo="#8ad0ff", pad="round",
        effects=dict(phaser=("beam", "@color.warn"), torp=("torpedo", "@color.accent2"), shield="@color.accent2", hit="@color.alert", boom="@color.accent"),
        t=dict(operations="Operations", power="Power and Engineering", damage="Damage Control", sensors="Sensors", tactical="Tactical", helm="Helm", transporter="Transporter",
               hatch="HATCH", to_transporter="OPEN TRANSPORTER CONSOLE", main100="MAIN 100%", aux100="AUX 100%", teams="DAMAGE CONTROL TEAMS", stats="Damage statistics",
               weapons="Weapons", shields="Shield facings", fire="FIRE PHASERS", torp_short="PHOTON", helm_label="HELM", pads="Transporter pads", destinations="Destinations",
               lock="Lock", tune="Tuning", pattern="Pattern integrity", energize="ENERGIZE", progress="Transport progress")),
    "klingon": dict(
        crew_names=dict(command="Command Dais", navigation="Helm Deck", engineering="Engine Room", science="Scan Hold", communications="Signal Hall", medical="Healer Hall", security="Guard Hall", cargo="Hold", away="Landing Party"),
        words={"STANCE AND ALERT": "STANCE AND WAR FOOTING", "CREW": "WARRIORS", "HAIL THEM": "CHALLENGE THEM", "CARGO BAY": "HOLD"},
        id="fspace-klingon", title="Frontier Space: Karath Hegemony consoles (Klingon-like)", theme="klingon", mod=klingon,
        classes=["cruiser", "frigate", "scout", "station"],
        labels=[("Battlecruiser", "cruiser"), ("Cruiser", "cruiser"), ("Frigate", "frigate"), ("Scout", "scout"), ("Station", "station")],
        flagship="cruiser", sound=("fspace-klingon-sounds", "1.0.0"), era="klingon",
        tokens=tokens(**{"color.bg": "#050102", "color.panel": "#240709", "color.text": "#e8dcc0", "color.dim": "#8a8d93", "color.accent": "#c9a84c", "color.accent2": "#e63946",
                         "color.ok": "#9bc36a", "color.warn": "#ffd24a", "color.alert": "#ff2a2a", "font.body": "Teko", "font.title": "Teko", "radius": 0, "stroke": 2,
                         "color.engine": "#ff6a2a", "color.impulse": "#ffb03a"}),
        backdrop=dict(kind="stars", seed=5150, density=.28, color="@color.dim"), atmo="#ffb070", pad="angular",
        effects=dict(phaser=("beam", "@color.alert"), torp=("torpedo", "@color.accent"), shield="@color.warn", hit="@color.alert", boom="@color.accent2"),
        t=dict(operations="Operations Deck", power="Engine Room", damage="Repair Crews", sensors="Scan Hold", tactical="War Table", helm="Helm Deck", transporter="Beam Chamber",
               hatch="HATCH", to_transporter="OPEN BEAM CHAMBER", main100="CORE 100%", aux100="IMPULSE 100%", teams="REPAIR CREWS", stats="Damage tally",
               weapons="Weapons", shields="Shield facings", fire="FIRE DISRUPTORS", torp_short="HEAVY", helm_label="HELM", pads="Beam platform", destinations="Targets and landings",
               lock="Lock", tune="Tuning", pattern="Pattern integrity", energize="BEAM", progress="Beam progress")),
    "romulan": dict(
        crew_names=dict(command="Command Deck", navigation="Navigation", engineering="Core Control", science="Sensor Veil", communications="Signals", medical="Medical Ward", security="Watch", cargo="Stores", away="Landing Detail"),
        words={"STANCE AND ALERT": "POSTURE AND ALERT", "CREW": "STATIONS"},
        id="fspace-romulan", title="Frontier Space: Vael Star Empire consoles (Romulan-like)", theme="romulan", mod=romulan,
        classes=["warbird", "frigate", "scout", "station"],
        labels=[("Raptor Warbird", "warbird"), ("Warbird", "warbird"), ("Frigate", "frigate"), ("Scout", "scout"), ("Station", "station")],
        flagship="warbird", sound=("fspace-sounds", "1.0.0"), era="romulan",
        tokens=tokens(**{"color.bg": "#020805", "color.panel": "#0a1a12", "color.text": "#d8f2e4", "color.dim": "#7fc7a5", "color.accent": "#4fe39a", "color.accent2": "#e8a63a",
                         "color.ok": "#4fe39a", "color.warn": "#e8a63a", "color.alert": "#ff7a3a", "font.body": "Rajdhani", "font.title": "Rajdhani", "radius": 4, "stroke": 2,
                         "color.engine": "#5affb0", "color.impulse": "#e8a63a"}),
        backdrop=dict(kind="nebula", seed=8842, density=.3, color="@color.accent"), atmo="#7fffc0", pad="curve",
        effects=dict(phaser=("beam", "@color.accent"), torp=("torpedo", "@color.accent"), shield="@color.accent2", hit="@color.alert", boom="@color.alert"),
        t=dict(operations="Operations", power="Core Control", damage="Repair Detail", sensors="Sensor Veil", tactical="Weapons Control", helm="Navigation", transporter="Transport Bay",
               hatch="HATCH", to_transporter="OPEN TRANSPORT BAY", main100="CORE 100%", aux100="AUX 100%", teams="REPAIR DETAIL", stats="Damage figures",
               weapons="Lances and mounts", shields="Shield facings", fire="FIRE LANCES", torp_short="PLASMA", helm_label="NAV", pads="Transport pads", destinations="Destinations",
               lock="Lock", tune="Tuning", pattern="Pattern integrity", energize="TRANSPORT", progress="Transport progress"),
        ops_extra=[S.lab(bind="'Cloak: ' + (has(@Space.Damage.Stat:systems.Cloaking_Device) ? fmt(pct(@Space.Damage.Stat:systems.Cloaking_Device.cur, @Space.Damage.Stat:systems.Cloaking_Device.max), 0) + '% integrity' : 'not fitted')")]),
    "ferengi": dict(
        crew_names=dict(command="Command Ledger", navigation="Helm", engineering="Power Accounts", science="Market Sensors", communications="Negotiations", medical="Sickbay Billing", security="Security Detail", cargo="Cargo Ledger", away="Trade Party"),
        words={"STANCE AND ALERT": "POSTURE AND ALERT", "CREW": "STAFF", "OFFER TRADE": "OFFER A DEAL", "CARGO BAY": "CARGO LEDGER"},
        id="fspace-ferengi", title="Frontier Space: Ferrin Combine consoles (Ferengi-like)", theme="ferengi", mod=ferengi,
        classes=["frigate", "scout", "freighter", "station"],
        labels=[("Mercantile Raider", "frigate"), ("Frigate", "frigate"), ("Scout", "scout"), ("Freighter", "freighter"), ("Station", "station")],
        flagship="frigate", sound=("fspace-sounds", "1.0.0"), era="ferengi",
        tokens=tokens(**{"color.bg": "#12060a", "color.panel": "#2a0f16", "color.text": "#f6e6b8", "color.dim": "#c9a35a", "color.accent": "#d4a017", "color.accent2": "#e8c872",
                         "color.ok": "#9bc36a", "color.warn": "#f0d98c", "color.alert": "#e0561c", "font.body": "Cinzel", "font.title": "Cinzel", "radius": 14, "stroke": 3,
                         "color.engine": "#ffcf5a", "color.impulse": "#ffe08a"}),
        backdrop=dict(kind="nebula", seed=3303, density=.4, color="@color.accent"), atmo="#ffd98a", pad="ornate",
        effects=dict(phaser=("beam", "@color.accent"), torp=("torpedo", "@color.accent2"), shield="@color.accent2", hit="@color.alert", boom="@color.accent"),
        t=dict(operations="Operations Ledger", power="Power Accounts", damage="Damage Assessment", sensors="Market Sensors", tactical="Armament Ledger", helm="Helm", transporter="Transport Pads",
               hatch="HATCH", to_transporter="OPEN TRANSPORT PADS", main100="MAIN 100%", aux100="AUX 100%", teams="REPAIR CREWS", stats="Cost of damage",
               weapons="Armament", shields="Shield facings", fire="FIRE PULSE CANNONS", torp_short="SLUG", helm_label="HELM", pads="Transport pads", destinations="Counterparties",
               lock="Lock", tune="Tuning", pattern="Pattern integrity", energize="TRANSFER", progress="Transfer progress"),
        ops_extra=[S.sect("CARGO BAYS"), S.N("table", id="cargo_bays", props={"columns": [{"key": "name", "title": "BAY"}, {"key": "used", "title": "USED"}, {"key": "capacity", "title": "CAP"}]}, bind={"rows": "@Ship.Cargo:bays"}, layout={"weight": 1})]),
}

def pad_sprite(style):
    """transporter platform: one top view; zones pad_1..pad_8 (7 around, 8 in the centre) tinted when that pad has occupants
    (Space.Transporter pads.N.occupants); a beam glow bound to progress.pct"""
    L = []
    cx = cy = 100
    if style == "round":
        L.append(dict(id="platform", shapes=[dict(type="circle", cx=cx, cy=cy, r=94, fill=dict(type="radial", cx=100, cy=90, r=110, stops=[[0, "#2a2a3a"], [1, "@color.panel"]]), stroke=dict(paint="@color.accent", width=3)),
                                              dict(type="circle", cx=cx, cy=cy, r=84, fill="none", stroke=dict(paint="@color.dim", width=1.2))]))
    elif style == "angular":
        def ng(r): return [n(v) for i in range(8) for v in (100 + r * math.cos(math.radians(22.5 + 45 * i)), 100 + r * math.sin(math.radians(22.5 + 45 * i)))]
        L.append(dict(id="platform", shapes=[dict(type="polygon", points=ng(96), fill="@color.panel", stroke=dict(paint="@color.accent", width=3)),
                                              dict(type="polygon", points=ng(82), fill="none", stroke=dict(paint="@color.accent2", width=1.4))]))
    elif style == "curve":
        arcs = [dict(type="path", d="M %s %s A 90 90 0 0 1 %s %s" % (n(100 + 90 * math.cos(math.radians(a))), n(100 + 90 * math.sin(math.radians(a))), n(100 + 90 * math.cos(math.radians(a + 100))), n(100 + 90 * math.sin(math.radians(a + 100)))),
                     fill="none", stroke=dict(paint="@color.accent", width=4, cap="round")) for a in (-80, 40, 160)]
        L.append(dict(id="platform", shapes=[dict(type="circle", cx=cx, cy=cy, r=84, fill="@color.panel", stroke=dict(paint="@color.dim", width=1.5))] + arcs))
    else:
        dots = [dict(type="circle", cx=n(100 + 92 * math.cos(math.radians(7.5 * i))), cy=n(100 + 92 * math.sin(math.radians(7.5 * i))), r=1.8, fill="@color.accent2") for i in range(48)]
        L.append(dict(id="platform", shapes=[dict(type="circle", cx=cx, cy=cy, r=96, fill="@color.panel", stroke=dict(paint="@color.accent", width=4)),
                                              dict(type="circle", cx=cx, cy=cy, r=84, fill="none", stroke=dict(paint="@color.accent2", width=1.5))] + dots))
    pads = [(i + 1, 100 + 60 * math.sin(math.radians(360 * i / 7)), 100 - 60 * math.cos(math.radians(360 * i / 7))) for i in range(7)] + [(8, 100, 100)]
    shp, zones, marks = [], [], []
    for i, x, y in pads:
        r = 15 if i != 8 else 19
        shp.append(dict(type="circle", cx=n(x), cy=n(y), r=r, fill="@color.bg", stroke=dict(paint="@color.accent2", width=2), zone="pad_%d" % i))
        shp.append(dict(type="circle", cx=n(x), cy=n(y), r=n(r * .45), fill="none", stroke=dict(paint="@color.accent", width=1.2), zone="pad_%d" % i))
        zones.append(dict(id="pad_%d" % i, color="@color.accent2", tint="len(@Space.Transporter:pads.%d.occupants) > 0 ? 1 : 0" % i, label="Pad %d" % i))
    L.append(dict(id="pads", shapes=shp))
    return dict(format=1, id="transporter-pad", kind="icon", size_m=3, viewBox=[0, 0, 200, 200], preserveAspect="xMidYMid meet", layers=L, zones=zones,
                glows=[dict(id="beam", x=100, y=100, r=80, color="@color.accent2", intensity=.15, bind="coalesce(@Space.Transporter:progress.pct, 0) / 100")])

CREW = os.path.join(OUT, "..", "examples", "packs", "fspace-crew", "pack.json")
ALIASES = {"federation": ["acc", "trd", "rav", "ind"], "klingon": ["kar"], "romulan": ["vae"], "ferengi": ["fer"]}

def norm(s):
    import re
    return re.sub(r"[^a-z0-9]+", "_", s.lower()).strip("_")

def art_map(e):
    """contacts.art (spec 7.8): <empire>.<class> only for this pack's own art, plus <empire>.default; no bare <class> keys, so a
    foreign empire's ship of the same class name is never drawn with this empire's art by accident (it falls to 'default')"""
    emp = e["id"].split("-")[1]
    art = {}
    names = {}
    for lbl, sid in e["labels"]: names[norm(lbl)] = sid
    for k in e["classes"]: names[k] = k
    for em in [emp] + ALIASES.get(emp, []):
        for k, sid in names.items(): art["%s.%s" % (em, k)] = sid
        art["%s.default" % em] = e["flagship"]
    art["asteroid_field"] = "asteroids"
    return art

def scene(e):
    ef = e["effects"]
    art = art_map(e)
    main = {"fov_deg": 60, "backdrop": e["backdrop"],
            "contacts": {"art": art, "default": "marker", "min_px": 3, "views": {"blend": True, "perspective": False}},
            "planets": {"model": "planet-m", "params": {"lit": .7, "atmosphere": e["atmo"]},
                        "art": {"m": "planet-m", "k": "planet-k", "d": "planet-d", "j": "planet-j", "gas_giant": "planet-j"}},
            "effects": {"fire.phaser": {"effect": ef["phaser"][0], "color": ef["phaser"][1], "duration_ms": 400, "width": 2},
                        "fire.torpedo": {"effect": "torpedo", "color": ef["torp"][1], "duration_ms": 1500},
                        "hit.shield": {"effect": "shield_flash", "color": ef["shield"], "duration_ms": 500},
                        "hit": {"effect": "flash", "color": ef["hit"], "duration_ms": 300},
                        "destroyed": {"effect": "explosion", "color": ef["boom"], "duration_ms": 2500, "size": 1.0},
                        "target.designated": {"effect": "reticle", "color": "@color.alert", "duration_ms": 3000},
                        "transporter.beam": {"effect": "transporter", "color": "@color.accent2", "duration_ms": 3000}}}
    crew = json.load(open(CREW))["scenes"]
    sc = {"main": main}
    for k in ("target", "tactical", "ship"):
        s = json.loads(json.dumps(crew[k]))
        if k in ("target", "ship") and "contacts" in s:
            s["contacts"]["art"] = art
        sc[k] = s
    return sc

CREW_NAMES = {}

def adapt_crew(e, pid):
    """fspace-crew's role and room screens, with this empire's wording, theme suggestion and layout orientation (ids unchanged)"""
    crew = json.load(open(CREW))["screens"]
    names = e["crew_names"]
    words = e.get("words", {})
    out = {}
    for sid in ("command", "navigation", "engineering", "science", "communications", "medical", "security", "cargo", "away"):
        scr = json.loads(json.dumps(crew[sid]))
        scr["title"] = names[sid]
        scr["suggest_theme"] = e["theme"]
        def walk(nd):
            p = nd.get("props") or {}
            if isinstance(p.get("text"), str) and p["text"] in words: p["text"] = words[p["text"]]
            bd = nd.get("bind") or {}
            t = bd.get("text")
            if t and t.startswith("'") and "  -  '" in t[:40]:
                old = t[1:t.index("  -  '")]
                bd["text"] = "'%s" % names[sid].upper() + t[t.index("  -  '"):]
            if nd["widget"] == "label" and p.get("text") in ("CARGO BAY",): p["text"] = names[sid].upper()
            if sid == "navigation":   # helm-controls supplies ENGAGE; drop the duplicate buttons
                nd["children"] = [c for c in nd.get("children", []) if not (c["widget"] == "button" and ((c.get("on") or {}).get("click") or {}).get("cmd") == "nav.engage")]
            for c in nd.get("children", []): walk(c)
        walk(scr["root"])
        if e.get("flip"):
            for c in scr["root"].get("children", []):
                if (c.get("layout") or {}).get("dir") == "row" and len(c.get("children", [])) > 1 and (c["layout"].get("weight") or 0) >= 1:
                    c["children"] = c["children"][::-1]; break
        if sid == "navigation":   # the navigator also needs the radar and the contact list (Space.Contacts)
            for ch in scr["root"]["children"]:
                if (ch.get("layout") or {}).get("dir") == "row" and (ch["layout"].get("weight") or 0) == 1:
                    ch["children"].append(S.plot_col(2, picker=False))   # fspace-crew's navigation already carries the contact list table; break
        out[sid] = scr
    return out

def make_pack(key, e):
    pid = e["id"]
    c = dict(t=e["t"], theme=e["theme"], classes=e["labels"], flagship_sprite=e["flagship"], flip=e.get("flip"), ops_extra=e.get("ops_extra", []))
    pack = {"format": 1, "id": pid, "version": "1.0.0", "title": e["title"],
            "description": "Six console screens (ids as in fspace-std) plus a transporter screen, original per-empire ship sprites (front, side, rear, top views) with damage zones and glow anchors, planets, and a viewscreen scene. Sound pack and era are named only (no audio): era map '%s'." % e["era"],
            "needs": {"proto": 1}, "tokens": e["tokens"],
            "screens": {sid: b(c, pid) for sid, b in S.BUILDERS.items()},
            "scenes": scene(e), "sprites": {},
            "sounds": {"events": {"transporter_energize": [{"recipe": "transporter_energize"}, {"sample": "transporter_energize.ogg"}], "transporter_abort": [{"recipe": "transporter_abort"}, {"sample": "transporter_abort.ogg"}]}},
            "sound_pack": {"id": e["sound"][0], "version": e["sound"][1]}}
    pack["screens"].update(adapt_crew(e, pid))
    for sid in ("operations", "tactical"):
        rt = pack["screens"][sid]["root"]
        rt["children"].insert(len(rt["children"]) - 1, S.orders_board(110))
    crew_sprites = json.load(open(CREW))["sprites"]
    pack["sprites"]["decks"] = json.loads(json.dumps(crew_sprites["decks"]))
    for cls in e["classes"]:
        parts, zones, glows = e["mod"].make(cls)
        pack["sprites"][cls] = build(cls, "station" if cls == "station" else "ship", SIZE[cls], parts, zone_list(zones), glows, default="side")
    layouts.apply(pack, key)
    pack["sprites"].update(planets.all_planets(e["atmo"]))
    pack["sprites"]["transporter-pad"] = pad_sprite(e["pad"])
    return pack

if __name__ == "__main__":
    for key, e in EMPIRES.items():
        pk = make_pack(key, e)
        d = os.path.join(OUT, e["id"])
        os.makedirs(d, exist_ok=True)
        s = json.dumps(pk, separators=(",", ":"), ensure_ascii=False)
        open(os.path.join(d, "pack.json"), "w").write(s + "\n")
        print(e["id"], len(s), "bytes", {k: len(json.dumps(v, separators=(",", ":"))) for k, v in pk["sprites"].items() if k in e["classes"]})
