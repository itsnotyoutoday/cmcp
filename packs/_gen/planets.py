"""Original vector planets and an asteroid cluster for the viewscreen scenes (kind planet / icon). Seeded, deterministic."""
import random, math
from art import n

def circ(cx, cy, r, **kw):
    d = dict(type="circle", cx=cx, cy=cy, r=r); d.update(kw); return d

def blob(rng, cx, cy, r, k=7, jitter=.35):
    pts = []
    for i in range(k):
        a = 2 * math.pi * i / k + rng.uniform(-.2, .2)
        rr = r * (1 + rng.uniform(-jitter, jitter))
        pts.append((cx + rr * math.cos(a), cy + rr * math.sin(a)))
    from art import d_smooth_closed
    return d_smooth_closed(pts)

def shade(r=48):
    return [dict(id="terminator", shapes=[circ(50, 50, r, fill=dict(type="radial", cx=36, cy=34, r=78, stops=[[0, "#ffffff00"], [.55, "#00000000"], [.85, "#000000a0"], [1, "#000000e0"]]))])]

def atmo(color, r=48):
    return dict(id="atmosphere", shapes=[circ(50, 50, r, fill="none", stroke=dict(paint=color, width=2.2))])

def planet(kind, seed, atmo_color):
    rng = random.Random(seed)
    clip = circ(50, 50, 48)
    L = []
    if kind == "m":
        L.append(dict(id="ocean", shapes=[circ(50, 50, 48, fill=dict(type="radial", cx=38, cy=36, r=80, stops=[[0, "#5fb4e8"], [.6, "#2a6cb4"], [1, "#0d2f66"]]))]))
        land = [dict(type="path", d=blob(rng, rng.uniform(24, 76), rng.uniform(28, 72), rng.uniform(9, 17)), fill=dict(type="linear", x1=0, y1=0, x2=0, y2=100, stops=[[0, "#8fc060"], [1, "#4a7a38"]])) for _ in range(5)]
        L.append(dict(id="land", clip=clip, shapes=land))
        cl = [dict(type="path", d=blob(rng, rng.uniform(15, 85), rng.uniform(15, 85), rng.uniform(5, 11), 6, .45), fill="#ffffffb0") for _ in range(9)]
        L.append(dict(id="clouds", clip=clip, opacity=.8, shapes=cl))
        L.append(dict(id="cap", clip=clip, shapes=[dict(type="ellipse", cx=50, cy=4, rx=26, ry=9, fill="#f4faffd0"), dict(type="ellipse", cx=50, cy=97, rx=20, ry=6, fill="#f4faffd0")]))
    elif kind == "j":
        cols = ["#e8c898", "#b88a58", "#f0dcb8", "#a86c40", "#d8b078", "#8a5a38", "#e8c898", "#c49660"]
        bands = [dict(type="rect", x=0, y=i * 13 - 2, w=100, h=14.5, fill=cols[i % len(cols)]) for i in range(9)]
        L.append(dict(id="bands", clip=clip, shapes=bands))
        L.append(dict(id="storm", clip=clip, shapes=[dict(type="ellipse", cx=62, cy=60, rx=13, ry=7, fill="#b5483a"), dict(type="ellipse", cx=62, cy=60, rx=7, ry=3.5, fill="#e08a6a")]))
        L.append(dict(id="swirl", clip=clip, opacity=.5, shapes=[dict(type="path", d="M 0 38 C 30 30 60 46 100 36", fill="none", stroke=dict(paint="#ffffff", width=1.5))]))
    elif kind == "d":
        L.append(dict(id="sand", shapes=[circ(50, 50, 48, fill=dict(type="radial", cx=38, cy=36, r=80, stops=[[0, "#e0c090"], [.6, "#b08850"], [1, "#6a4a28"]]))]))
        cr = [circ(rng.uniform(15, 85), rng.uniform(15, 85), rng.uniform(2.5, 7), fill="#6a4a2840", stroke=dict(paint="#f0d8a860", width=.8)) for _ in range(12)]
        L.append(dict(id="craters", clip=clip, shapes=cr))
    elif kind == "k":
        L.append(dict(id="rust", shapes=[circ(50, 50, 48, fill=dict(type="radial", cx=38, cy=36, r=80, stops=[[0, "#e89868"], [.6, "#b05a38"], [1, "#4a1c10"]]))]))
        dk = [dict(type="path", d=blob(rng, rng.uniform(25, 75), rng.uniform(30, 70), rng.uniform(8, 15)), fill="#5a241a70") for _ in range(4)]
        L.append(dict(id="maria", clip=clip, shapes=dk))
        L.append(dict(id="cap", clip=clip, shapes=[dict(type="ellipse", cx=50, cy=3, rx=18, ry=7, fill="#fdeee0c0")]))
    L += shade()
    L.append(atmo(atmo_color))
    return dict(format=1, id="planet-" + kind, kind="planet", size_m=12000000 if kind != "j" else 140000000, model="planet-m",
                viewBox=[0, 0, 100, 100], preserveAspect="xMidYMid meet", layers=L)

def asteroids(seed=7):
    rng = random.Random(seed)
    shapes = []
    for i in range(14):
        cx, cy, r = rng.uniform(8, 92), rng.uniform(15, 85), rng.uniform(3, 9)
        shapes.append(dict(type="path", d=blob(rng, cx, cy, r, 7, .3), fill=dict(type="radial", cx=cx - r * .3, cy=cy - r * .3, r=r * 1.5, stops=[[0, "#b8aa98"], [1, "#4a4036"]]), stroke=dict(paint="#d8ccb860", width=.5)))
    return dict(format=1, id="asteroids", kind="icon", size_m=40000, viewBox=[0, 0, 100, 100], preserveAspect="xMidYMid meet", layers=[dict(id="rocks", shapes=shapes)])

def all_planets(atmo_color="#8ad0ff"):
    return {"planet-" + k: planet(k, i + 11, atmo_color) for i, k in enumerate("mjdk")} | {"asteroids": asteroids()}
