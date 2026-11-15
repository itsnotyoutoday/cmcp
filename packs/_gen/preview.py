#!/usr/bin/env python3
"""preview.py <frames_dir> <out.png> <title> [sprite,...]
Contact sheet for one empire pack from render_preview frames: per ship the four views with engines/beacons lit, then
the top view pristine, with every glow lit, fully damaged, and with each damage zone tinted on its own (scaled down)."""
import json, os, sys
from PIL import Image, ImageDraw, ImageFont
d, out, title = sys.argv[1:4]
man = json.load(open(os.path.join(d, 'manifest.json')))
by = {(m['sprite'], m['view'], m['state']): m for m in man}
ships = sys.argv[4].split(',') if len(sys.argv) > 4 else [s for s in dict.fromkeys(m['sprite'] for m in man) if not s.startswith(('planet', 'asteroid', 'transporter', 'decks'))]
extra = [s for s in dict.fromkeys(m['sprite'] for m in man) if s.startswith(('planet', 'asteroid', 'transporter', 'decks'))]
try: F = ImageFont.truetype('/System/Library/Fonts/Menlo.ttc', 12)
except Exception: F = ImageFont.load_default()
BG = '#05070b'
def img(m): return Image.open(os.path.join(d, m['file']))
blocks = []
for s in ships:
    views = [v for v in ('front', 'side', 'rear', 'top') if (s, v, 'glow') in by]
    ims = [img(by[(s, v, 'glow')]) for v in views]
    h = max(i.height for i in ims)
    row1 = Image.new('RGB', (sum(i.width for i in ims) + 6 * len(ims), h), BG)
    x = 0
    for i in ims: row1.paste(i, (x, 0)); x += i.width + 6
    states = ['base', 'glow', 'alldmg'] + sorted({m['state'] for m in man if m['sprite'] == s and m['view'] == 'top' and m['state'].startswith('z:')})
    T = 150
    tiles = []
    for st in states:
        m = by.get((s, 'top', st))
        if not m: continue
        i = img(m); sc = T / i.height
        tiles.append((st, i.resize((max(1, int(i.width * sc)), T), Image.LANCZOS)))
    W = row1.width
    rows, cur, cw = [], [], 0
    for st, t in tiles:
        if cw + t.width + 4 > W and cur: rows.append(cur); cur, cw = [], 0
        cur.append((st, t)); cw += t.width + 4
    if cur: rows.append(cur)
    blk = Image.new('RGB', (W, 18 + row1.height + 6 + len(rows) * (T + 16)), BG)
    dr = ImageDraw.Draw(blk); dr.text((2, 2), s, fill='#ffffff', font=F)
    blk.paste(row1, (0, 18)); y = 18 + row1.height + 6
    for r in rows:
        x = 0
        for st, t in r:
            blk.paste(t, (x, y + 14)); dr.text((x + 2, y), st.replace('z:', 'dmg: '), fill='#8899aa', font=F); x += t.width + 4
        y += T + 16
    blocks.append(blk)
for s in extra:
    pass
W = max(b.width for b in blocks)
# planets / pad row
ex = []
for s in extra:
    v = [m for m in man if m['sprite'] == s and m['state'] == 'base']
    if v:
        i = img(v[0]); sc = 150 / i.height; ex.append((s, i.resize((int(i.width * sc), 150))))
H = 26 + sum(b.height + 10 for b in blocks) + (170 if ex else 0)
sheet = Image.new('RGB', (W, H), BG); dr = ImageDraw.Draw(sheet); dr.text((4, 6), title, fill='#ffffff', font=F)
y = 26
for b in blocks: sheet.paste(b, (0, y)); y += b.height + 10
x = 0
for s, i in ex:
    sheet.paste(i, (x, y + 16)); dr.text((x + 2, y), s, fill='#8899aa', font=F); x += i.width + 6
sheet.save(out); print(out, sheet.size)
