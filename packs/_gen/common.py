from art import *

# game components by class (ev: ~/mush/evennia/testgame/space/data.py and ship.py); zone id = lower-case system key
PHASERS = {
    "scout": ["Fore_Phaser"], "frigate": ["Fore_Phaser", "Aft_Phaser"],
    "cruiser": ["Fore_Phaser", "Port_Phaser", "Starboard_Phaser", "Aft_Phaser"],
    "warbird": ["Fore_Phaser", "Port_Wing_Phaser", "Starboard_Wing_Phaser"],
    "marauder": ["Fore_Phaser"], "freighter": ["Fore_Phaser"],
    "station": ["North_Phaser", "East_Phaser", "South_Phaser", "West_Phaser"],
}
LABEL = {"hull": "Hull", "port_nacelle": "Port nacelle", "starboard_nacelle": "Starboard nacelle", "warp_core": "Warp core",
         "impulse_engine": "Impulse engine", "sensor_array": "Sensor array", "shield_generator": "Shield generator",
         "torpedo_launcher": "Torpedo launcher", "tractor_beam": "Tractor beam", "cloaking_device": "Cloaking device"}

def sysname(zid):
    return "_".join(w.capitalize() for w in zid.split("_"))

def zone_list(ids):
    out = []
    for z in ids:
        lab = LABEL.get(z) or z.replace("_", " ").capitalize()
        out.append((z, lab, HULL_TINT if z == "hull" else tint(sysname(z))))
    return out

ENG_BIND = "@Space.Power:groups.6.pct / 100"
IMP_BIND = "coalesce(@Space.Power:generators.Impulse_Engine.setting_pct, 100) / 100"
BEACON_BIND = "@Space.Ship.Status:alert == 'red' ? 1 : 0.55"

def glow_set(engine_p, engine_s, impulse, beacon_p, beacon_s, beacon_t, er=9, ir=7, br=3.2, ov=None):
    ov = ov or {}
    g = []
    if engine_p: g.append(("engine_p", engine_p, er, "@color.engine", ENG_BIND, ov.get("engine_p", {})))
    if engine_s: g.append(("engine_s", engine_s, er, "@color.engine", ENG_BIND, ov.get("engine_s", {})))
    g.append(("impulse", impulse, ir, "@color.impulse", IMP_BIND, ov.get("impulse", {})))
    g.append(("beacon_p", beacon_p, br, "#ff3a2a", BEACON_BIND, {}))
    g.append(("beacon_s", beacon_s, br, "#3aff6a", BEACON_BIND, {}))
    g.append(("beacon_t", beacon_t, br, "#ffffff", BEACON_BIND, {}))
    return g

def weapon(name, zone, mat, c, r=2.4, flat=1.6):
    return Ball(name, mat, c, r, r, flat, zone=zone, bias=1)

def pair(fn, **kw):
    """call fn(side, y_sign) for starboard (+1) and port (-1)"""
    return [fn("starboard", 1), fn("port", -1)]
