"""Ferengi-like (Ferrin Combine) ships: ornate rounded hulls, gilded domes, curved vanes, bead-chain freighters. Original design."""
from common import *

GOLD = Mat("#f6e2a0", "#cc9a34", "#6e4812", "#fff2c4")
BRONZE = Mat("#c8884a", "#85501e", "#38200a", "#f0b878")
MAROON = Mat("#b8506a", "#722840", "#2e0e1a", "#ee86a0")
GLASS = Mat("#fff0c0", "#f0b848", "#946414", "#fffae0")
WEAP = Mat("#f0e4c0", "#7a5a2a", "#241808", "#ffd25a")
DOME = Mat("#ffe6a8", "#e0a030", "#7a4c10", "#fff4d0")

def vane(name, pts, mat, zone="hull", t=2.4):
    return Plate(name, mat, pts, t=t, smooth=True, tension=.5, zone=zone, bias=1)

def make(cls):
    if cls == "station": return make_station()
    if cls == "freighter": return make_freighter()
    s = {"frigate": 1.0, "scout": .5}[cls]
    parts = []
    parts.append(Loft("hull", GOLD, [(-62 * s, 3, 3, 0, 0), (-50 * s, 20 * s + 2, 16 * s + 2, 0, 0), (-10 * s, 27 * s + 2, 20 * s + 2, 0, 0), (30 * s, 22 * s + 2, 16 * s + 2, 0, 0), (54 * s, 10 * s + 2, 9 * s + 2, 0, 0), (64 * s, 3, 3, 0, 0)], zone="hull"))
    parts.append(Disc("collar", BRONZE, (44 * s, 0, 0), 5 + 4 * s, 29 * s + 3, 12 * s + 2, 12 * s + 2, k=.7, zone="hull", bias=1))
    parts.append(Ball("dome", DOME, (-8 * s, 0, 18 * s + 2), 15 * s + 2, 13 * s + 2, 8 * s + 2, zone="hull", bias=2))
    parts.append(Ball("lantern", GLASS, (-8 * s, 0, 24 * s + 4), 5 * s + 1.5, 5 * s + 1.5, 4 * s + 1.5, zone="hull", bias=3))
    parts.append(vane("horn", [(-22 * s, 0, 14 * s + 2), (-58 * s, 0, 26 * s + 3), (-76 * s - 2, 0, 46 * s + 5), (-52 * s, 0, 34 * s + 3), (-16 * s, 0, 20 * s + 2)], MAROON))
    for sgn, side in ((1, "starboard"), (-1, "port")):
        zid = side + "_nacelle"
        ny = 36 * s + 4
        parts.append(Strut("arm_" + side, BRONZE, (-10 * s, 20 * s * sgn, -4 * s), (-18 * s, ny * sgn, -2 * s), 4 * s + 1.5, zone="hull"))
        parts.append(Strut("arm2_" + side, BRONZE, (20 * s, 18 * s * sgn, -4 * s), (14 * s, ny * sgn, -2 * s), 4 * s + 1.5, zone="hull"))
        secs = [(-66 * s, 3, 3), (-58 * s, 9 * s + 2, 9 * s + 2), (-10 * s, 12 * s + 2, 12 * s + 2), (28 * s, 9 * s + 2, 9 * s + 2), (36 * s, 3, 3)]
        parts.append(Loft("pod_" + side, BRONZE, [(x, ry, rz, ny * sgn, -2 * s) for x, ry, rz in secs], zone=zid))
        parts.append(Ball("podcap_" + side, GLASS, (30 * s, ny * sgn, -2 * s), 6 * s + 1.5, 6 * s + 1.5, 6 * s + 1.5, zone=zid, bias=1))
        parts.append(Marks("band_" + side, GOLD, [("line", (-40 * s, ny * sgn, -2 * s + 12 * s + 2), (10 * s, ny * sgn, -2 * s + 12 * s + 2), 1.6, "#ffe08a", ("side", "top"))], center=(-15 * s, ny * sgn, 0), zone=zid, bias=2))
    parts.append(Ball("dish", DOME, (62 * s, 0, -4 * s), 3, 5 * s + 1.5, 5 * s + 1.5, zone="sensor_array", bias=4))
    parts.append(Marks("core_window", GLASS, [("line", (-30 * s, 27 * s + 2, -4), (-30 * s, 27 * s + 2, 8 * s + 2), 2.6, "#ffd060", ("side",)), ("line", (-40 * s, 0, 28 * s + 6), (-26 * s, 0, 28 * s + 6), 1.8, "#ffd060", ("top",))], center=(-30 * s, 0, 4), zone="warp_core", bias=4))
    parts.append(Ball("impulse", MAROON, (-62 * s, 0, 0), 3, 10 * s + 2, 8 * s + 2, zone="impulse_engine", bias=2))
    parts.append(Marks("shield_pads", DOME, [("dot", (30 * s, 20 * s + 2, 0), 2.4, "#fff0b0", ("top",)), ("dot", (30 * s, -20 * s - 2, 0), 2.4, "#fff0b0", ("top",)), ("dot", (30 * s, 22 * s, 4), 2.4, "#fff0b0", ("side",)), ("dot", (30 * s, 0, 17 * s + 2), 2.4, "#fff0b0", ("front", "rear"))], center=(30 * s, 0, 0), zone="shield_generator", bias=4))
    if cls == "frigate":
        gun = [("fore_pulse_cannon", (58 * s, 0, 8 * s)), ("aft_pulse_cannon", (-58 * s, 0, 8 * s))]
    else:
        gun = [("fore_phaser", (58 * s, 0, 4))]
    for z, c in gun: parts.append(weapon(z, z, WEAP, c, 2.8 if cls == "frigate" else 1.8, 1.8))
    zones = ["hull", "port_nacelle", "starboard_nacelle", "warp_core", "impulse_engine", "sensor_array", "shield_generator"] + [g[0] for g in gun]
    if cls == "frigate":
        parts.append(weapon("torpedo_launcher", "torpedo_launcher", WEAP, (50 * s, 0, -12 * s), 3.2, 2))
        parts.append(Ball("tractor", DOME, (10 * s, 0, -20 * s - 2), 9, 6, 2.2, zone="tractor_beam", bias=2))
        zones += ["torpedo_launcher", "tractor_beam"]
    ny = 36 * s + 4
    glows = glow_set((-66 * s, ny, -2 * s), (-66 * s, -ny, -2 * s), (-62 * s, 0, 0), (-8 * s, -27 * s - 3, 0), (-8 * s, 27 * s + 3, 0), (-8 * s, 0, 28 * s + 7), er=8 * s + 3, ir=7 * s + 2)
    return parts, zones, glows

def make_freighter():
    parts = []
    xs = (-60, -24, 12, 48)
    parts.append(Loft("chain", BRONZE, [(-70, 4, 4, 0, 0), (62, 4, 4, 0, 0)], zone="hull"))
    for i, x in enumerate(xs):
        r = 17 - i * 1.2 if i < 3 else 14
        parts.append(Ball("bead_%d" % i, GOLD if i % 2 == 0 else DOME, (x, 0, 0), 17, r, r, zone="hull", bias=1))
        parts.append(Disc("collar_%d" % i, BRONZE, (x + 18, 0, 0), 3, r * .9, r * .9, r * .9, k=.7, zone="hull", bias=1))
    parts.append(Ball("bridge", GLASS, (72, 0, 2), 12, 11, 10, zone="hull", bias=2))
    parts.append(vane("horn", [(40, 0, 12), (8, 0, 24), (-14, 0, 40), (-30, 0, 28), (-6, 0, 16)], MAROON))
    parts.append(Ball("dish", DOME, (84, 0, -2), 3, 5, 5, zone="sensor_array", bias=3))
    for sgn, side in ((1, "starboard"), (-1, "port")):
        zid = side + "_nacelle"
        parts.append(Strut("arm_" + side, BRONZE, (-50, 14 * sgn, -2), (-72, 30 * sgn, -2), 4, zone="hull"))
        parts.append(Loft("pod_" + side, BRONZE, [(x, ry, rz, 30 * sgn, -2) for x, ry, rz in [(-108, 3, 3), (-100, 8, 8), (-70, 10, 10), (-50, 6, 6), (-46, 2, 2)]], zone=zid))
        parts.append(Ball("podcap_" + side, GLASS, (-52, 30 * sgn, -2), 5, 5, 5, zone=zid, bias=1))
    parts.append(Ball("impulse", MAROON, (-72, 0, 0), 3, 9, 9, zone="impulse_engine", bias=2))
    parts.append(Marks("core_window", GLASS, [("line", (-24, 17, -4), (-24, 17, 8), 2.6, "#ffd060", ("side",)), ("line", (-34, 0, 18), (-16, 0, 18), 2, "#ffd060", ("top",))], center=(-24, 0, 0), zone="warp_core", bias=4))
    parts.append(Marks("shield_pads", DOME, [("dot", (12, 17, 2), 2.4, "#fff0b0", ("side",)), ("dot", (12, 0, 17), 2.4, "#fff0b0", ("top", "front", "rear"))], center=(12, 0, 0), zone="shield_generator", bias=4))
    parts.append(weapon("fore_phaser", "fore_phaser", WEAP, (82, 0, 8), 2.6))
    parts.append(Ball("tractor", DOME, (30, 0, -16), 8, 5, 2, zone="tractor_beam", bias=2))
    zones = ["hull", "port_nacelle", "starboard_nacelle", "warp_core", "impulse_engine", "sensor_array", "shield_generator", "fore_phaser", "tractor_beam"]
    glows = glow_set((-108, 30, -2), (-108, -30, -2), (-74, 0, 0), (0, -17, 0), (0, 17, 0), (72, 0, 14), er=8)
    return parts, zones, glows

def make_station():
    parts = []
    parts.append(Ball("core_ball", GOLD, (0, 0, 0), 34, 34, 30, zone="hull"))
    parts.append(Ring("band", BRONZE, (0, 0, 0), 50, 5, zone="hull", bias=1))
    for nm, (x, y) in (("n", (84, 0)), ("e", (0, 84)), ("s", (-84, 0)), ("w", (0, -84))):
        parts.append(Strut("arm_" + nm, BRONZE, (x * .4, y * .4, 0), (x, y, 0), 5, zone="hull"))
        parts.append(Ball("bulb_" + nm, DOME, (x, y, 0), 16, 16, 15, zone="hull", bias=2))
    parts.append(Ball("crown", DOME, (0, 0, 32), 18, 18, 10, zone="hull", bias=3))
    parts.append(Ball("sensor", GLASS, (0, 0, 44), 8, 8, 5, zone="sensor_array", bias=4))
    parts.append(Ball("core", MAROON, (0, 0, 0), 13, 13, 11, zone="warp_core", bias=4))
    parts.append(Ball("impulse", MAROON, (-10, 0, -32), 9, 7, 4, zone="impulse_engine", bias=3))
    parts.append(Ball("shield_gen", GLASS, (14, 0, 30), 7, 7, 3, zone="shield_generator", bias=4))
    parts.append(Ball("tractor", GLASS, (0, 14, -30), 6, 6, 3, zone="tractor_beam", bias=3))
    parts.append(Ball("torpedo_launcher", WEAP, (26, 0, 12), 4, 4, 3, zone="torpedo_launcher", bias=4))
    for nm, (x, y) in (("north", (100, 0)), ("east", (0, 100)), ("south", (-100, 0)), ("west", (0, -100))):
        parts.append(weapon(nm + "_phaser", nm + "_phaser", WEAP, (x, y, 4), 4.5, 3))
    zones = ["hull", "warp_core", "impulse_engine", "sensor_array", "shield_generator", "torpedo_launcher", "tractor_beam", "north_phaser", "east_phaser", "south_phaser", "west_phaser"]
    g = [("impulse", (-10, 0, -32), 12, "@color.impulse", IMP_BIND, {}), ("beacon_p", (0, -100, 4), 5, "#ff3a2a", BEACON_BIND, {}),
         ("beacon_s", (0, 100, 4), 5, "#3aff6a", BEACON_BIND, {}), ("beacon_t", (0, 0, 50), 5, "#ffffff", BEACON_BIND, {})]
    return parts, zones, g
