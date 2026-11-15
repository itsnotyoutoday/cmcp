#!/usr/bin/env python3
"""sheet.py <frames_dir> <out.png> [--states base,glow,alldmg] [--sprites a,b] [--views ...]
Composes a contact sheet from render_preview frames: one row per sprite/state, one column per view."""
import json, sys, os, argparse
from PIL import Image, ImageDraw, ImageFont
ap = argparse.ArgumentParser()
ap.add_argument('d'); ap.add_argument('out')
ap.add_argument('--states', default='base,glow,alldmg')
ap.add_argument('--sprites', default='')
ap.add_argument('--bg', default='#05070b')
ap.add_argument('--cellw', type=int, default=0)
ap.add_argument('--title', default='')
a = ap.parse_args()
man = json.load(open(os.path.join(a.d, 'manifest.json')))
states = a.states.split(',')
sprites = a.sprites.split(',') if a.sprites else sorted({m['sprite'] for m in man})
try:
    font = ImageFont.truetype('/System/Library/Fonts/Menlo.ttc', 13)
except Exception:
    font = ImageFont.load_default()
VORDER = ['front', 'side', 'rear', 'top', '_']
by = {(m['sprite'], m['view'], m['state']): m for m in man}
rows = []
for s in sprites:
    views = [v for v in VORDER if any((s, v, st) in by for st in states)]
    views += sorted({m['view'] for m in man if m['sprite'] == s} - set(views))
    for st in states:
        for stn in ([st] if st != 'zones' else sorted({m['state'] for m in man if m['sprite'] == s and m['state'].startswith('z:')})):
            if any((s, v, stn) in by for v in views):
                rows.append((s, stn, views))
if not rows: sys.exit('nothing to draw')
cw = max(m['W'] for m in man); ch = max(m['H'] for m in man)
# per-sprite cell size
def cell(s):
    ms = [m for m in man if m['sprite'] == s]
    return max(m['W'] for m in ms), max(m['H'] for m in ms)
lab = 130
maxcols = max(len(r[2]) for r in rows)
W = lab + sum(max(cell(r[0])[0] for r in rows if len(r[2]) > i) + 6 for i in range(maxcols)) + 6
colw = [max(cell(r[0])[0] for r in rows if len(r[2]) > i) for i in range(maxcols)]
H = 24 + sum(cell(r[0])[1] + 6 for r in rows)
im = Image.new('RGB', (W, H), a.bg); d = ImageDraw.Draw(im)
if a.title: d.text((6, 4), a.title, fill='#cccccc', font=font)
y = 24
for s, st, views in rows:
    cwid, chei = cell(s)
    d.text((4, y + 4), s, fill='#ffffff', font=font); d.text((4, y + 20), st, fill='#aaaaaa', font=font)
    x = lab
    for i, v in enumerate(views):
        m = by.get((s, v, st))
        if m:
            f = Image.open(os.path.join(a.d, m['file']))
            im.paste(f, (x, y)); d.text((x + 2, y + 1), v, fill='#778899', font=font)
        x += colw[i] + 6
    y += chei + 6
im.save(a.out); print(a.out, im.size)
