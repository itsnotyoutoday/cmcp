"""Romulan-like (Vael Star Empire) ships: an egg-shaped body between two long swept crescent wings. Original design."""
from common import *

HULL = Mat("#a6dcbc", "#58a07c", "#21503c", "#d2f8e2")
WING = Mat("#7cc29c", "#3f8666", "#173c2c", "#b8f0d2")
DARK = Mat("#3a5a4c", "#22382e", "#0c1812", "#78d6a8")
AMBER = Mat("#ffe0a0", "#e8a63a", "#8a5614", "#fff0c8")
WEAP = Mat("#e8f2dc", "#4f7a5a", "#142018", "#ffc86a")
GLASS = Mat("#c8ffe0", "#4ad49a", "#126a4a", "#e8fff4")

def make(cls):
    if cls == "station": return make_station()
    s = {"warbird": 1.0, "frigate": .66, "scout": .4}[cls]
    parts = []
    L0, L1 = -62 * s - 4, 72 * s + 6
    parts.append(Loft("body", HULL, [(L0, 2, 2, 0, 0), (L0 + 12 * s, 14 * s + 3, 8 * s + 2, 0, 0), (-4 * s, 22 * s + 3, 11 * s + 2, 0, 1), (40 * s, 14 * s + 2, 8 * s + 2, 0, 1), (L1 - 8, 5, 4, 0, 0), (L1, 1.5, 1.5, 0, 0)], k=.6, zone="hull"))
    parts.append(Loft("spine", DARK, [(-44 * s, 3, 3, 0, 11 * s + 3), (-4 * s, 5, 4, 0, 13 * s + 3), (34 * s, 3, 3, 0, 9 * s + 3)], k=.6, zone="hull", bias=1))
    parts.append(Ball("eye", GLASS, (44 * s, 0, 8 * s + 2), 6 * s + 1.5, 5 * s + 1.5, 3, zone="hull", bias=2))
    for sgn, side in ((1, "starboard"), (-1, "port")):
        zid = side + "_nacelle"
        w = [(20 * s, 14 * sgn, 0), (30 * s, 58 * s * sgn + 0, -3), (44 * s + 4, 110 * s * sgn, -7 * s - 1), (-18 * s, 100 * s * sgn, -6 * s), (-46 * s, 62 * s * sgn, -3), (-32 * s, 18 * sgn, 0)]
        parts.append(Plate("wing_" + side, WING, w, t=2.6, smooth=True, tension=.42, zone="hull", flip=(sgn < 0)))
        w2 = [(8 * s, 38 * s * sgn, .2), (22 * s, 80 * s * sgn, -3), (-6 * s, 88 * s * sgn, -4), (-30 * s, 60 * s * sgn, -1.5)]
        parts.append(Plate("wingpanel_" + side, DARK, w2, t=2, smooth=True, tension=.42, zone="hull", bias=1))
        ex, ey = -34 * s, 70 * s * sgn
        secs = [(ex - 18 * s - 3, 2, 2), (ex - 14 * s - 3, 5 * s + 2, 4 * s + 2), (ex + 6 * s, 6 * s + 2.5, 4.6 * s + 2), (ex + 18 * s + 3, 2.5, 2)]
        parts.append(Loft("engine_" + side, DARK, [(x, ry, rz, ey, -4 * s - 2) for x, ry, rz in secs], k=.6, zone=zid, bias=1))
        parts.append(Marks("engine_glow_" + side, AMBER, [("line", (ex - 10 * s, ey, -4 * s - 2 + 4.6 * s + 2), (ex + 12 * s, ey, -4 * s - 2 + 4.6 * s + 2), 1.3, "#ffd27a", ("side", "top"))], center=(ex, ey, -2), zone=zid, bias=2))
    parts.append(Ball("dish", AMBER, (60 * s + 4, 0, -2), 4 * s + 1.5, 6 * s + 1.5, 3, zone="sensor_array", bias=2))
    parts.append(Marks("core_window", GLASS, [("line", (-16 * s, 22 * s + 3, 1), (-16 * s, 22 * s + 3, 8 * s), 2.6, "#4affb0", ("side",)), ("line", (-30 * s, 0, 13 * s + 4), (-4 * s, 0, 13 * s + 4), 1.8, "#4affb0", ("top",))], center=(-16 * s, 0, 3), zone="warp_core", bias=3))
    parts.append(Ball("impulse", AMBER, (L0 + 2, 0, 0), 3, 9 * s + 2, 4 * s + 2, zone="impulse_engine", bias=2))
    parts.append(Marks("shield_pads", AMBER, [("dot", (22 * s, 17 * s + 3, 0), 2, "#ffe8a0", ("top",)), ("dot", (22 * s, -17 * s - 3, 0), 2, "#ffe8a0", ("top",)), ("dot", (30 * s, 15 * s + 3, 1), 2, "#ffe8a0", ("side",)), ("dot", (24 * s, 0, 10 * s + 3), 2, "#ffe8a0", ("front", "rear"))], center=(22 * s, 0, 0), zone="shield_generator", bias=3))
    if cls == "warbird":
        gun = [("fore_plasma_lance", (L1 - 4, 0, 0)), ("port_plasma_lance", (44 * s + 2, -110 * s, -7 * s - 1)), ("starboard_plasma_lance", (44 * s + 2, 110 * s, -7 * s - 1))]
    elif cls == "frigate":
        gun = [("fore_phaser", (L1 - 4, 0, 0)), ("aft_phaser", (L0 + 6, 0, 3))]
    else:
        gun = [("fore_phaser", (L1 - 4, 0, 0))]
    for z, c in gun: parts.append(weapon(z, z, WEAP, c, 2.6 if cls != "scout" else 1.8, 1.8))
    zones = ["hull", "port_nacelle", "starboard_nacelle", "warp_core", "impulse_engine", "sensor_array", "shield_generator"] + [g[0] for g in gun]
    if cls != "scout":
        parts.append(weapon("torpedo_launcher", "torpedo_launcher", WEAP, (52 * s + 4, 0, -3), 3, 2)); zones.append("torpedo_launcher")
    if cls == "warbird":
        parts.append(Ball("cloak", GLASS, (-4 * s, 0, 14 * s + 5), 14, 14, 2, zone="cloaking_device", bias=4))
        zones.append("cloaking_device")
    ex, ey = -34 * s, 70 * s
    glows = glow_set((ex - 18 * s - 3, ey, -4 * s - 2), (ex - 18 * s - 3, -ey, -4 * s - 2), (L0 + 2, 0, 0),
                     (44 * s + 2, -110 * s, -7 * s), (44 * s + 2, 110 * s, -7 * s), (44 * s, 0, 8 * s + 6), er=6 * s + 3, ir=5 * s + 3)
    return parts, zones, glows

def make_station():
    parts = []
    parts.append(Ball("hub", HULL, (0, 0, 0), 30, 30, 18, zone="hull"))
    for i, ang in enumerate((0, 90, 180, 270)):
        a = math.radians(ang); ca, sa = math.cos(a), math.sin(a)
        def R(r, t, z=0): return (r * ca - t * sa, r * sa + t * ca, z)
        petal = [R(20, 10), R(60, 36, -4), R(100, 24, -8), R(112, -6, -8), R(70, 4, -2), R(24, -14)]
        parts.append(Plate("petal_%d" % ang, WING, petal, t=4, smooth=True, tension=.4, zone="hull", bias=1, flip=(i % 2 == 1)))
    parts.append(Ball("sensor", AMBER, (0, 0, 18), 10, 10, 3.5, zone="sensor_array", bias=3))
    parts.append(Ball("core", GLASS, (0, 0, 0), 11, 11, 8, zone="warp_core", bias=4))
    parts.append(Ball("impulse", AMBER, (-14, 0, -16), 8, 6, 3, zone="impulse_engine", bias=3))
    parts.append(Ball("shield_gen", AMBER, (14, 0, 16), 8, 8, 3, zone="shield_generator", bias=3))
    parts.append(Ball("tractor", AMBER, (0, 14, -16), 5, 5, 3, zone="tractor_beam", bias=3))
    parts.append(Ball("torpedo_launcher", WEAP, (24, 0, 8), 4, 4, 3, zone="torpedo_launcher", bias=3))
    for nm, (x, y) in (("north", (110, -6)), ("east", (6, 110)), ("south", (-110, 6)), ("west", (-6, -110))):
        parts.append(weapon(nm + "_phaser", nm + "_phaser", WEAP, (x, y, -8), 4.5, 3))
    zones = ["hull", "warp_core", "impulse_engine", "sensor_array", "shield_generator", "torpedo_launcher", "tractor_beam", "north_phaser", "east_phaser", "south_phaser", "west_phaser"]
    g = [("impulse", (-14, 0, -16), 12, "@color.impulse", IMP_BIND, {}), ("beacon_p", (-6, -110, -8), 5, "#ff3a2a", BEACON_BIND, {}),
         ("beacon_s", (6, 110, -8), 5, "#3aff6a", BEACON_BIND, {}), ("beacon_t", (0, 0, 24), 5, "#ffffff", BEACON_BIND, {})]
    return parts, zones, g
