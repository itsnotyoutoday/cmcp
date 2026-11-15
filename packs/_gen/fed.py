"""Federation-like (Meridian Accord) ships: clean saucers, tapered nacelles on swept pylons, a dish below. Original design."""
from common import *

HULL = Mat("#e6ecf2", "#b4bfcc", "#74808f", "#f2f7fc")
DARK = Mat("#9aa6b5", "#68758a", "#3b4555", "#aebdd0")
NAC = Mat("#cfdbe8", "#93a4ba", "#4f5c72", "#cde8ff")
GLASS = Mat("#bff0ff", "#58c0ee", "#1c6c9c", "#e2f8ff")
DISH = Mat("#ffe2a8", "#e8a640", "#8c5a16", "#fff0cc")
WEAP = Mat("#d8e2ee", "#5b6a80", "#222a38", "#ffd27a")
RED = Mat("#ff9a6a", "#e0502a", "#7a1c10", "#ffb48a")

def family(cls):
    """parameters per class"""
    P = dict(
        cruiser=dict(sa=60, sb=56, hu=11, hl=6, sx=30, sz=15, hl_len=(-92, 48), hr=(14, 12), nlen=(-104, 14), ny=40, nz=22, nr=(8.2, 7), L=200),
        frigate=dict(sa=42, sb=36, hu=9, hl=5, sx=22, sz=11, hl_len=(-62, 40), hr=(13, 11), nlen=(-70, 6), ny=23, nz=11, nr=(6.5, 5.8), L=150),
        scout=dict(sa=22, sb=15, hu=5, hl=3, sx=26, sz=6, hl_len=(-34, 36), hr=(7, 6), nlen=(-58, 0), ny=19, nz=4, nr=(4.2, 3.8), L=105),
    )[cls]
    return P

def make_saucer(cls):
    p = family(cls)
    parts = []
    sx, sz = p["sx"], p["sz"]
    hz = 0 if cls != "scout" else 0
    h0, h1 = p["hl_len"]
    hry, hrz = p["hr"]
    cz = sz - p["hu"] - hrz - 2 if cls != "scout" else sz
    if cls == "scout":
        # slim dart hull with a small saucer-like head; nacelles on a wing
        parts.append(Loft("hull", HULL, [(h0, 2, 2, 0, 0), (h0 + 6, hry * .8, hrz * .8, 0, 0), (-10, hry, hrz, 0, 1), (18, hry * .7, hrz * .7, 0, 1.5), (h1, 1.5, 1.5, 0, 1.5)], zone="hull"))
        parts.append(Disc("head", HULL, (sx, 0, sz), p["sa"], p["sb"], p["hu"], p["hl"], zone="hull"))
        wing = [(-40, 8, 0), (-14, 8, 0), (-30, p["ny"], 2), (-54, p["ny"], 2)]
        for sgn, side in ((1, "starboard"), (-1, "port")):
            parts.append(Plate("wing_" + side, DARK, [(a, b * sgn, c) for a, b, c in wing], t=2, zone="hull"))
    else:
        parts.append(Loft("hull2", HULL, [(h0, 4, 4, 0, cz), (h0 + 12, hry * .85, hrz * .8, 0, cz), (h0 + 40, hry, hrz, 0, cz), (h1 - 24, hry * .9, hrz * .95, 0, cz), (h1 - 6, hry * .5, hrz * .6, 0, cz), (h1, 2, 2.5, 0, cz)], zone="hull"))
        parts.append(Loft("neck", DARK, [(sx - 46, 7, 5, 0, cz + hrz), (sx - 20, 9, 6, 0, cz + hrz + 3), (sx + 2, 7, 5, 0, cz + hrz + 3)], zone="hull"))
        parts.append(Disc("saucer", HULL, (sx, 0, sz), p["sa"], p["sb"], p["hu"], p["hl"], zone="hull"))
        parts.append(Ball("bridge", HULL, (sx + p["sa"] * .15, 0, sz + p["hu"] * .85), p["sa"] * .13, p["sa"] * .13, p["hu"] * .45, zone="hull", bias=1))
    # nacelles
    ny, nz = p["ny"], p["nz"]
    n0, n1 = p["nlen"]
    r1, r2 = p["nr"]
    for sgn, side in ((1, "starboard"), (-1, "port")):
        zid = side + "_nacelle"
        if cls != "scout":
            py = [(n0 + 50, 6 * sgn, cz + hrz * .3), (n0 + 78, 6 * sgn, cz + hrz * .3), (n0 + 72, ny * sgn, nz - r2 * .5), (n0 + 40, ny * sgn, nz - r2 * .5)]
            parts.append(Plate("pylon_" + side, DARK, py, t=2.6, zone="hull"))
        L = n1 - n0
        secs = [(n0, 2.5, 2.5), (n0 + L * .04, r1 * .8, r2 * .8), (n0 + L * .2, r1, r2), (n0 + L * .7, r1 * .92, r2 * .92), (n1 - 3, r1 * .6, r2 * .6), (n1, 2, 2)]
        parts.append(Loft("nacelle_" + side, NAC, [(x, ry, rz, ny * sgn, nz) for x, ry, rz in secs], zone=zid))
        parts.append(Ball("bussard_" + side, GLASS, (n1 - 1, ny * sgn, nz), r1 * .45, r1 * .5, r2 * .5, zone=zid, bias=1))
        parts.append(Marks("grille_" + side, NAC, [("line", (n0 + L * .22, ny * sgn, nz + r2 * .6), (n1 - L * .3, ny * sgn, nz + r2 * .6), 1.3, "#7fd6ff", ("side", "top")),
                                                   ("line", (n0 + L * .22, ny * sgn * 1.0, nz - r2 * .2), (n1 - L * .18, ny * sgn, nz - r2 * .2), 1.0, "#7fd6ff", ("side",))],
                           center=(n0 + L * .5, ny * sgn, nz + 1), zone=zid, bias=1))
    # internals
    if cls == "scout":
        parts.append(Ball("deflector", DISH, (h1 + 1, 0, 1.5), 2, 4, 4, zone="sensor_array", bias=1))
        parts.append(Marks("core_window", GLASS, [("line", (-18, 0, 4.2), (-6, 0, 4.2), 2, "#7fe0ff", ("side", "top", "front", "rear"))], zone="warp_core", bias=1))
        parts.append(Ball("impulse", RED, (-34, 0, 0), 3, 5, 2.5, zone="impulse_engine", bias=1))
        parts.append(Ball("shield_emitter", DISH, (sx, 0, sz + p["hu"] * .5), 3, 5, 1.4, zone="shield_generator", bias=2))
        parts.append(weapon("fore_phaser", "fore_phaser", WEAP, (sx + p["sa"] * .9, 0, sz + .5), 2, 1.2))
        zones = ["hull", "port_nacelle", "starboard_nacelle", "warp_core", "impulse_engine", "sensor_array", "shield_generator", "fore_phaser"]
        glows = glow_set((n0, ny, nz), (n0, -ny, nz), (-36, 0, 0), (sx, -p["sb"] * .95, sz), (sx, p["sb"] * .95, sz), (sx + 4, 0, sz + p["hu"] + 3), er=6, ir=5, br=2.4)
        return parts, zones, glows
    deckz = cz + hrz
    parts.append(Ball("deflector", DISH, (h1 - 3, 0, cz - hrz * .1), 3, hry * .38, hrz * .42, zone="sensor_array", bias=1))
    parts.append(Marks("core_window", GLASS, [("line", (h0 + 36, hry * .98, cz - 2), (h0 + 36, hry * .98, cz + 4), 2.6, "#7fe0ff", ("side",)),
                                              ("line", (h0 + 28, 0, deckz + .6), (h0 + 52, 0, deckz + .6), 1.6, "#7fe0ff", ("top",))], zone="warp_core", bias=2))
    parts.append(Ball("impulse", RED, (sx - p["sa"] * .5, 0, sz + p["hu"] * .15), 4, p["sa"] * .16, 2.4, zone="impulse_engine", bias=2))
    parts.append(Marks("shield_emitters", DISH, [("dot", (sx + p["sa"] * a, p["sb"] * b, sz + .5), 2.2, "#ffd27a", ("top",)) for a, b in ((.7, .72), (.7, -.72), (-.7, .72), (-.7, -.72))] +
                       [("dot", (sx + p["sa"] * a, p["sb"] * b, sz + p["hu"] * .4), 1.8, "#ffd27a", ("front", "rear", "side")) for a, b in ((.7, .72), (-.7, -.72))],
                       center=(sx, 0, sz + 1), zone="shield_generator", bias=2))
    if cls == "cruiser":
        parts.append(weapon("fore_phaser", "fore_phaser", WEAP, (sx + p["sa"] * .93, 0, sz + 1.5), 2.6))
        parts.append(weapon("port_phaser", "port_phaser", WEAP, (sx, -p["sb"] * .96, sz + 1.5), 2.6))
        parts.append(weapon("starboard_phaser", "starboard_phaser", WEAP, (sx, p["sb"] * .96, sz + 1.5), 2.6))
        parts.append(weapon("aft_phaser", "aft_phaser", WEAP, (sx - p["sa"] * .93, 0, sz + 1.5), 2.6))
        parts.append(weapon("torpedo_launcher", "torpedo_launcher", WEAP, (h1 - 14, 0, deckz + .5), 3.4, 2))
        parts.append(Ball("tractor", DISH, (h0 + 24, 0, cz - hrz * .95), 6, 3, 1.6, zone="tractor_beam", bias=1))
        zones = ["hull", "port_nacelle", "starboard_nacelle", "warp_core", "impulse_engine", "sensor_array", "shield_generator",
                 "fore_phaser", "port_phaser", "starboard_phaser", "aft_phaser", "torpedo_launcher", "tractor_beam"]
    else:
        parts.append(weapon("fore_phaser", "fore_phaser", WEAP, (sx + p["sa"] * .93, 0, sz + 1.2), 2.2))
        parts.append(weapon("aft_phaser", "aft_phaser", WEAP, (sx - p["sa"] * .93, 0, sz + 1.2), 2.2))
        parts.append(weapon("torpedo_launcher", "torpedo_launcher", WEAP, (h1 - 10, 0, deckz + .5), 3, 1.8))
        zones = ["hull", "port_nacelle", "starboard_nacelle", "warp_core", "impulse_engine", "sensor_array", "shield_generator",
                 "fore_phaser", "aft_phaser", "torpedo_launcher"]
    glows = glow_set((n0 + 2, ny, nz), (n0 + 2, -ny, nz), (sx - p["sa"] * .56, 0, sz + p["hu"] * .15),
                     (sx, -p["sb"] * .97, sz), (sx, p["sb"] * .97, sz), (sx + p["sa"] * .15, 0, sz + p["hu"] + 3), er=p["nr"][0] * 1.3)
    return parts, zones, glows


def make(cls):
    return {"cruiser": make_saucer, "frigate": make_saucer, "scout": make_saucer, "freighter": make_freighter,
            "marauder": make_marauder, "station": make_station}[cls](cls)

CARGO = Mat("#c9b99a", "#8d7e60", "#4d4432", "#e4d6b8")
CARGO2 = Mat("#9fb4c4", "#6a8296", "#3a4c5c", "#c4dcec")

def make_freighter(cls):
    parts = []
    parts.append(Loft("spine", DARK, [(-70, 5, 5, 0, 0), (-60, 11, 10, 0, 0), (50, 11, 10, 0, 0), (70, 6, 6, 0, 0), (80, 2, 2, 0, 0)], zone="hull"))
    for i, x in enumerate((-48, -16, 16, 48)):
        for zz, mat in ((19, CARGO), (-19, CARGO2)):
            parts.append(Loft("box_%d_%d" % (i, zz > 0), mat, [(x - 13, 13, 8, 0, zz), (x + 13, 13, 8, 0, zz)], k=.78, zone="hull"))
    parts.append(Ball("bridge", HULL, (66, 0, 6), 12, 9, 7, zone="hull", bias=1))
    parts.append(Ball("deflector", DISH, (80, 0, 0), 3, 5, 5, zone="sensor_array", bias=2))
    for sgn, side in ((1, "starboard"), (-1, "port")):
        zid = side + "_nacelle"
        parts.append(Strut("strut_" + side, DARK, (-50, 10 * sgn, 0), (-72, 30 * sgn, 0), 3, zone="hull"))
        parts.append(Loft("pod_" + side, NAC, [(-104, 2, 2, 30 * sgn, 0), (-98, 7, 7, 30 * sgn, 0), (-60, 9, 9, 30 * sgn, 0), (-40, 5, 5, 30 * sgn, 0), (-37, 2, 2, 30 * sgn, 0)], zone=zid))
    parts.append(Ball("impulse", RED, (-62, 0, 0), 3, 8, 7, zone="impulse_engine", bias=2))
    parts.append(Marks("core_window", GLASS, [("line", (-30, 11.5, 0), (-10, 11.5, 0), 2.4, "#7fe0ff", ("side",)), ("line", (-30, 0, 10.5), (-10, 0, 10.5), 2, "#7fe0ff", ("top",))], center=(-20, 0, 0), zone="warp_core", bias=3))
    parts.append(Marks("shield_pads", DISH, [("dot", (x, y, 0), 2.2, "#ffd27a", ("side", "top")) for x, y in ((40, 11.5), (-40, 11.5))], center=(0, 0, 0), zone="shield_generator", bias=3))
    parts.append(weapon("fore_phaser", "fore_phaser", WEAP, (74, 0, 7), 2.4))
    parts.append(Ball("tractor", DISH, (0, 0, -10.5), 8, 4, 1.4, zone="tractor_beam", bias=2))
    zones = ["hull", "port_nacelle", "starboard_nacelle", "warp_core", "impulse_engine", "sensor_array", "shield_generator", "fore_phaser", "tractor_beam"]
    glows = glow_set((-104, 30, 0), (-104, -30, 0), (-62, 0, 0), (20, -28, 0), (20, 28, 0), (66, 0, 15), er=8)
    return parts, zones, glows

def make_marauder(cls):
    parts = []
    parts.append(Loft("hull", HULL, [(-50, 12, 5, 0, 0), (-20, 22, 8, 0, 0), (20, 20, 7, 0, 0), (50, 8, 4, 0, 0), (66, 1.5, 2, 0, 0)], k=.7, zone="hull"))
    parts.append(Loft("deck", DARK, [(-24, 8, 3, 0, 8), (4, 9, 3.4, 0, 8), (20, 6, 2.4, 0, 7)], zone="hull", bias=1))
    for sgn, side in ((1, "starboard"), (-1, "port")):
        zid = side + "_nacelle"
        parts.append(Strut("strut_" + side, DARK, (-10, 16 * sgn, 0), (-18, 34 * sgn, 1), 3, zone="hull"))
        L = [(-64, 2, 2), (-60, 5, 4), (-10, 6, 5), (12, 3.5, 3), (15, 1.5, 1.5)]
        parts.append(Loft("nacelle_" + side, NAC, [(x, ry, rz, 34 * sgn, 1) for x, ry, rz in L], zone=zid))
        parts.append(Ball("bussard_" + side, GLASS, (14, 34 * sgn, 1), 2.5, 3, 3, zone=zid, bias=1))
    parts.append(Ball("impulse", RED, (-48, 0, 1), 3, 9, 3, zone="impulse_engine", bias=2))
    parts.append(Ball("deflector", DISH, (64, 0, 0), 2.5, 3, 2.5, zone="sensor_array", bias=2))
    parts.append(Marks("core_window", GLASS, [("line", (-10, 20.5, 0), (8, 20.5, 0), 2.4, "#7fe0ff", ("side",)), ("line", (-8, 0, 8.2), (6, 0, 8.2), 1.8, "#7fe0ff", ("top",))], center=(0, 0, 0), zone="warp_core", bias=3))
    parts.append(Marks("shield_pads", DISH, [("dot", (30, 14, 3), 2, "#ffd27a", ("top", "front", "rear")), ("dot", (30, -14, 3), 2, "#ffd27a", ("top", "front", "rear")), ("dot", (0, 21, 0), 2, "#ffd27a", ("side",))], center=(0, 0, 0), zone="shield_generator", bias=3))
    parts.append(weapon("fore_phaser", "fore_phaser", WEAP, (56, 0, 3), 2.4))
    parts.append(weapon("torpedo_launcher", "torpedo_launcher", WEAP, (40, 0, 5), 2.8, 1.6))
    parts.append(Ball("tractor", DISH, (-5, 0, -7), 6, 3, 1.4, zone="tractor_beam", bias=2))
    zones = ["hull", "port_nacelle", "starboard_nacelle", "warp_core", "impulse_engine", "sensor_array", "shield_generator", "fore_phaser", "torpedo_launcher", "tractor_beam"]
    glows = glow_set((-64, 34, 1), (-64, -34, 1), (-50, 0, 1), (10, -34, 1), (10, 34, 1), (-20, 0, 10), er=7)
    return parts, zones, glows

def make_station(cls):
    parts = []
    parts.append(Ring("ring", HULL, (0, 0, 0), 92, 7, zone="hull"))
    for ang in (0, 90, 180, 270):
        a = math.radians(ang)
        parts.append(Strut("spoke_%d" % ang, DARK, (14 * math.cos(a), 14 * math.sin(a), 0), (88 * math.cos(a), 88 * math.sin(a), 0), 4, zone="hull"))
    parts.append(Ball("hub", HULL, (0, 0, 0), 24, 24, 20, zone="hull", bias=1))
    parts.append(Loft("tower_up", DARK, [(0, 8, 44, 0, 0)], k=.55, zone="hull", bias=2) if False else Ball("tower_up", DARK, (0, 0, 24), 9, 9, 28, zone="hull", bias=2))
    parts.append(Ball("tower_dn", DARK, (0, 0, -22), 8, 8, 24, zone="hull", bias=2))
    parts.append(Ball("sensor", DISH, (0, 0, 54), 12, 12, 4, zone="sensor_array", bias=3))
    parts.append(Ball("core", GLASS, (0, 0, 0), 12, 12, 9, zone="warp_core", bias=4))
    parts.append(Ball("impulse", RED, (-8, 0, -48), 8, 6, 3, zone="impulse_engine", bias=3))
    parts.append(Ball("shield_gen", DISH, (0, 0, 40), 10, 10, 3, zone="shield_generator", bias=3))
    parts.append(Ball("tractor", DISH, (6, 6, -42), 5, 5, 3, zone="tractor_beam", bias=3))
    parts.append(Ball("torpedo_launcher", WEAP, (22, 0, 12), 4, 4, 3, zone="torpedo_launcher", bias=3))
    for nm, c in (("north", (95, 0, 8)), ("east", (0, 95, 8)), ("south", (-95, 0, 8)), ("west", (0, -95, 8))):
        parts.append(weapon(nm + "_phaser", nm + "_phaser", WEAP, c, 4.5, 3))
    zones = ["hull", "warp_core", "impulse_engine", "sensor_array", "shield_generator", "torpedo_launcher", "tractor_beam", "north_phaser", "east_phaser", "south_phaser", "west_phaser"]
    g = [("impulse", (-8, 0, -48), 12, "@color.impulse", IMP_BIND, {}),
         ("beacon_p", (0, -95, 0), 5, "#ff3a2a", BEACON_BIND, {}), ("beacon_s", (0, 95, 0), 5, "#3aff6a", BEACON_BIND, {}), ("beacon_t", (0, 0, 58), 5, "#ffffff", BEACON_BIND, {})]
    return parts, zones, g
