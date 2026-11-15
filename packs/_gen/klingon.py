"""Klingon-like (Karath Hegemony) ships: angular blades, a boom-and-head layout, drooped swept wings. Original design."""
from common import *

HULL = Mat("#9aa591", "#66725f", "#313c33", "#c0cdb6")
DARK = Mat("#555b52", "#343a32", "#171b17", "#8a9784")
RED = Mat("#c2403a", "#7c2222", "#330c0c", "#f06a5c")
GOLD = Mat("#f0dc96", "#b99a4c", "#5e4a1a", "#fff0b8")
WEAP = Mat("#d9cfa6", "#6e5a2a", "#241c0c", "#ffd25a")
ENG = Mat("#7e867a", "#4a5246", "#1e241e", "#b6e08a")
GLASS = Mat("#c8f09a", "#6ab040", "#2a5a1a", "#e8ffc0")

P = dict(
    cruiser=dict(L=210, head=(40, 100), hw=15, boom=(-12, 46), body=(-90, -6), bw=21, wing=1.0, ny=44),
    frigate=dict(L=150, head=(30, 76), hw=11, boom=(-8, 34), body=(-62, -4), bw=15, wing=.72, ny=30),
    scout=dict(L=100, head=(22, 58), hw=7, boom=(-8, 26), body=(-40, -4), bw=8, wing=.5, ny=18),
)

def make(cls):
    if cls == "station": return make_station()
    p = P[cls]; w = p["wing"]
    parts = []
    h0, h1 = p["head"]; hw = p["hw"]
    b0, b1 = p["body"]; bw = p["bw"]
    parts.append(Loft("body", HULL, [(b0, bw * .5, 5 * w + 2, 0, -2), (b0 + 14, bw, 8 * w + 2, 0, -2), (b1 - 22, bw * .9, 8 * w + 2, 0, -2), (b1, bw * .35, 4 * w + 2, 0, -2)], k=.72, tension=.35, zone="hull"))
    parts.append(Loft("boom", DARK, [(p["boom"][0], 5 * w + 2, 4 * w + 1.5, 0, 1), (p["boom"][1], 5 * w + 2, 4 * w + 1.5, 0, 2)], k=.7, zone="hull"))
    parts.append(Loft("head", HULL, [(h0, hw * .5, 4 * w + 2, 0, 3), (h0 + 8, hw, 5.5 * w + 2, 0, 3.5), (h1 - 14, hw * .62, 3.6 * w + 1.5, 0, 3), (h1, 1.4, 1.6, 0, 2.5)], k=.7, tension=.35, zone="hull"))
    parts.append(Loft("crest", RED, [(h0 + 6, 2.5 * w + 1, 2.2 * w + 1, 0, 3.5 + 5 * w), (h1 - 10, 1.5, 1.3, 0, 3 + 4 * w)], k=.7, zone="hull", bias=1))
    for sgn, side in ((1, "starboard"), (-1, "port")):
        ny = p["ny"]
        wing = [(18 * w + 6, 8 * sgn, 2), (-22 * w - 2, 12 * sgn, -1), (-74 * w, ny * 1.55 * sgn, -15 * w - 3), (-40 * w, ny * 1.75 * sgn, -18 * w - 3), (6 * w, ny * 1.15 * sgn, -8 * w)]
        parts.append(Plate("wing_" + side, HULL, wing, t=3, zone="hull", flip=True))
        blade = [(-30 * w, ny * 1.5 * sgn, -13 * w - 2), (-74 * w, ny * 1.55 * sgn, -15 * w - 3), (-90 * w - 4, ny * 1.3 * sgn, -12 * w - 2), (-60 * w, ny * 1.2 * sgn, -9 * w)]
        parts.append(Plate("blade_" + side, RED, blade, t=2.2, zone="hull", bias=1))
        zid = side + "_nacelle"
        ex = -58 * w - 6
        parts.append(Strut("estrut_" + side, DARK, (-30 * w, 14 * sgn, -2), (ex + 20 * w, ny * sgn, -6 * w - 2), 3, zone="hull"))
        secs = [(ex - 30 * w - 6, 2, 2), (ex - 24 * w - 6, 5.5 * w + 1.5, 5 * w + 1.5), (ex, 6.5 * w + 1.5, 5.8 * w + 1.5), (ex + 34 * w + 8, 3, 3), (ex + 40 * w + 10, 1.5, 1.5)]
        parts.append(Loft("engine_" + side, ENG, [(x, ry, rz, ny * sgn, -6 * w - 2) for x, ry, rz in secs], k=.68, zone=zid))
        parts.append(Marks("vent_" + side, ENG, [("line", (ex - 20 * w, ny * sgn, -6 * w - 2 + 5.8 * w + 1.5), (ex + 24 * w, ny * sgn, -6 * w - 2 + 5.8 * w + 1.5), 1.4, "#9be05a", ("side", "top"))],
                           center=(ex, ny * sgn, -6 * w), zone=zid, bias=2))
    # internals
    parts.append(Ball("dish", GOLD, (h0 + 18, 0, 3 + 5 * w + 4), 4 * w + 1.5, 4 * w + 1.5, 1.6, zone="sensor_array", bias=2))
    parts.append(Marks("core_window", GLASS, [("line", (b0 + 28, bw * .96, -2), (b0 + 28, bw * .96, 2 + 2 * w), 2.6, "#9be05a", ("side",)), ("line", (b0 + 20, 0, 6 * w + 3), (b0 + 44, 0, 6 * w + 3), 1.8, "#9be05a", ("top",))], center=(b0 + 28, 0, 0), zone="warp_core", bias=2))
    parts.append(Ball("impulse", RED, (b0 + 1, 0, -1), 3, bw * .4, 3 * w + 1, zone="impulse_engine", bias=2))
    parts.append(Marks("shield_pads", GOLD, [("dot", (b1 - 10, bw * .8, -2), 2, "#ffe08a", ("top",)), ("dot", (b1 - 10, -bw * .8, -2), 2, "#ffe08a", ("top",)), ("dot", (b1 - 4, bw * .96, 0), 2, "#ffe08a", ("side",)), ("dot", (b1 - 4, 0, 6 * w + 3), 2, "#ffe08a", ("front", "rear"))], center=(b1, 0, 0), zone="shield_generator", bias=2))
    if cls == "cruiser":
        gun = [("fore_disruptor_a", (h1 - 8, -5, 4.5)), ("fore_disruptor_b", (h1 - 8, 5, 4.5)), ("port_wing_disruptor", (-70 * w, -p["ny"] * 1.45, -14 * w - 2)), ("starboard_wing_disruptor", (-70 * w, p["ny"] * 1.45, -14 * w - 2)), ("aft_disruptor", (b0 + 4, 0, 6 * w + 2))]
    elif cls == "frigate":
        gun = [("fore_phaser", (h1 - 8, 0, 4)), ("aft_phaser", (b0 + 4, 0, 4 * w + 3))]
    else:
        gun = [("fore_phaser", (h1 - 6, 0, 3))]
    for z, c in gun: parts.append(weapon(z, z, WEAP, c, 2.6 * (1 if cls == "cruiser" else .8), 1.8))
    zones = ["hull", "port_nacelle", "starboard_nacelle", "warp_core", "impulse_engine", "sensor_array", "shield_generator"] + [g[0] for g in gun]
    if cls != "scout":
        parts.append(weapon("torpedo_launcher", "torpedo_launcher", WEAP, (h0 + 4, 0, 2), 3, 2))
        zones.append("torpedo_launcher")
    ex = -58 * w - 6
    ny = p["ny"]
    glows = glow_set((ex - 30 * w - 5, ny, -6 * w - 2), (ex - 30 * w - 5, -ny, -6 * w - 2), (b0 + 1, 0, -1),
                     (-60 * w, -ny * 1.5, -14 * w), (-60 * w, ny * 1.5, -14 * w), (h0 + 18, 0, 3 + 5 * w + 6), er=7 * w + 4, ir=6 * w + 2)
    return parts, zones, glows

def make_station():
    parts = []
    parts.append(Ball("hub", HULL, (0, 0, 0), 30, 30, 26, zone="hull"))
    for i, ang in enumerate(range(0, 360, 90)):
        a = math.radians(ang); ca, sa = math.cos(a), math.sin(a)
        def R(r, t): return (r * ca - t * sa, r * sa + t * ca, 0)
        blade = [R(18, 12), R(92, 4), R(112, 0), R(92, -4), R(18, -12)]
        parts.append(Plate("blade_%d" % ang, HULL if i % 2 == 0 else RED, [(x, y, z - 3 * (i % 2)) for x, y, z in blade], t=6, zone="hull", bias=1, flip=True))
    for sgn, nm in ((1, "up"), (-1, "dn")):
        parts.append(Plate("spike_" + nm, DARK, [(8, 0, 20 * sgn), (-8, 0, 20 * sgn), (0, 0, 78 * sgn)], t=9, zone="hull", bias=2))
    parts.append(Ball("sensor", GOLD, (0, 0, 24), 10, 10, 4, zone="sensor_array", bias=3))
    parts.append(Ball("core", GLASS, (0, 0, 0), 11, 11, 8, zone="warp_core", bias=4))
    parts.append(Ball("impulse", RED, (-14, 0, -22), 8, 6, 3, zone="impulse_engine", bias=3))
    parts.append(Ball("shield_gen", GOLD, (14, 0, 20), 8, 8, 3, zone="shield_generator", bias=3))
    parts.append(Ball("tractor", GOLD, (0, 12, -22), 5, 5, 3, zone="tractor_beam", bias=3))
    parts.append(Ball("torpedo_launcher", WEAP, (24, 0, 8), 4, 4, 3, zone="torpedo_launcher", bias=3))
    for nm, c in (("north", (108, 0, 2)), ("east", (0, 108, 2)), ("south", (-108, 0, 2)), ("west", (0, -108, 2))):
        parts.append(weapon(nm + "_phaser", nm + "_phaser", WEAP, c, 4.5, 3))
    zones = ["hull", "warp_core", "impulse_engine", "sensor_array", "shield_generator", "torpedo_launcher", "tractor_beam", "north_phaser", "east_phaser", "south_phaser", "west_phaser"]
    g = [("impulse", (-14, 0, -22), 12, "@color.impulse", IMP_BIND, {}), ("beacon_p", (0, -112, 0), 5, "#ff3a2a", BEACON_BIND, {}),
         ("beacon_s", (0, 112, 0), 5, "#3aff6a", BEACON_BIND, {}), ("beacon_t", (0, 0, 80), 5, "#ffffff", BEACON_BIND, {})]
    return parts, zones, g
