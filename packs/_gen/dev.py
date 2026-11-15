import sys, json, importlib
sys.path.insert(0, '.')
from art import *
from common import zone_list
SIZE = {"cruiser": 300, "frigate": 150, "scout": 70, "warbird": 280, "freighter": 220, "marauder": 120, "station": 2000}
mod, classes, out = sys.argv[1], sys.argv[2].split(','), sys.argv[3]
m = importlib.import_module(mod)
tok = {"color.panel": "#0e1218", "color.damage": "#ff3030b8", "color.engine": "#66ccff", "color.impulse": "#ff9a3a"}
sp = {}
for c in classes:
    parts, zones, glows = m.make(c)
    sp[c] = build(c, "ship", SIZE[c], parts, zone_list(zones), glows)
json.dump({"tokens": tok, "sprites": sp}, open(out, 'w'))
print({k: len(json.dumps(v, separators=(',', ':'))) for k, v in sp.items()})
