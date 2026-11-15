"""art.py - a tiny orthographic 3D-to-sprite builder for the CMCP empire packs.

Ships are described once as 3D parts (x forward, y starboard, z up, units ~ decimetres of the sprite) and projected
into the CMCP sprite views: side (starboard side, bow right), top (bow right, starboard down), front, rear.
Output is plain CMCP sprite JSON (spec/07): paths, polygons, ellipses, linear gradients, zones and glows only.
All geometry is original; nothing here is traced from any picture.
"""
import math

def n(v):
    v = round(v, 1)
    return int(v) if v == int(v) else v

VIEWS = ("front", "side", "rear", "top")

def proj(view, p):
    x, y, z = p
    if view == "side": return (x, -z)
    if view == "top": return (x, y)
    if view == "front": return (-y, -z)
    return (y, -z)  # rear

# ----------------------------------------------------------------------------- materials / paint
class Mat:
    def __init__(self, hi, mid, lo, rim=None):
        self.hi, self.mid, self.lo, self.rim = hi, mid, lo, rim or hi

def lin(bb, mat, view, flip=False):
    x0, y0, x1, y1 = bb
    if view == "top":
        g = dict(type="linear", x1=n(x0), y1=n(y0), x2=n(x0 + (x1 - x0) * .35), y2=n(y1))
    else:
        g = dict(type="linear", x1=n((x0 + x1) / 2), y1=n(y0), x2=n((x0 + x1) / 2 + (x1 - x0) * .08), y2=n(y1))
    st = [[0, mat.hi], [.5, mat.mid], [1, mat.lo]]
    if flip: st = [[0, mat.lo], [.5, mat.mid], [1, mat.hi]]
    g["stops"] = st
    return g

def rad(cx, cy, r, mat):
    return dict(type="radial", cx=n(cx - r * .3), cy=n(cy - r * .35), r=n(r * 1.35),
                stops=[[0, mat.hi], [.55, mat.mid], [1, mat.lo]])

def stroke(mat, w=.8, op=None):
    c = mat.rim
    return dict(paint=c, width=w, join="round")

# ----------------------------------------------------------------------------- geometry helpers
def cr(points, closed=False, t=.5):
    """Catmull-Rom through points -> list of cubic segments (c1, c2, p)."""
    P = list(points)
    segs = []
    m = len(P)
    rng = range(m) if closed else range(m - 1)
    for i in rng:
        p0 = P[(i - 1) % m] if (closed or i > 0) else P[i]
        p1, p2 = P[i], P[(i + 1) % m]
        p3 = P[(i + 2) % m] if (closed or i + 2 < m) else P[(i + 1) % m]
        c1 = (p1[0] + (p2[0] - p0[0]) * t / 3 * 1.0, p1[1] + (p2[1] - p0[1]) * t / 3 * 1.0)
        c2 = (p2[0] - (p3[0] - p1[0]) * t / 3 * 1.0, p2[1] - (p3[1] - p1[1]) * t / 3 * 1.0)
        segs.append((c1, c2, p2))
    return segs

def pt(p): return "%s %s" % (n(p[0]), n(p[1]))

def d_smooth_closed(points, t=.5):
    segs = cr(points, True, t)
    d = "M " + pt(points[0])
    for c1, c2, p in segs:
        d += " C %s %s %s" % (pt(c1), pt(c2), pt(p))
    return d + " Z"

def d_chain(points, t=.5, move=True):
    segs = cr(points, False, t)
    d = ("M " if move else "L ") + pt(points[0])
    for c1, c2, p in segs:
        d += " C %s %s %s" % (pt(c1), pt(c2), pt(p))
    return d

def d_squircle(cx, cy, rx, ry, k=.5523):
    a, b = rx * k, ry * k
    return ("M %s %s C %s %s %s %s %s %s C %s %s %s %s %s %s C %s %s %s %s %s %s C %s %s %s %s %s %s Z" % tuple(n(v) for v in (
        cx - rx, cy, cx - rx, cy - b, cx - a, cy - ry, cx, cy - ry,
        cx + a, cy - ry, cx + rx, cy - b, cx + rx, cy,
        cx + rx, cy + b, cx + a, cy + ry, cx, cy + ry,
        cx - a, cy + ry, cx - rx, cy + b, cx - rx, cy)))

def poly(points, **kw):
    s = dict(type="polygon", points=[n(v) for p in points for v in p])
    s.update(kw)
    return s

def bbox_of(shapes):
    xs, ys = [], []
    def add(x, y): xs.append(x); ys.append(y)
    def walk(s):
        t = s["type"]
        if t in ("polygon", "polyline"):
            p = s["points"]
            for i in range(0, len(p), 2): add(p[i], p[i + 1])
        elif t == "path":
            nums = [float(v) for v in s["d"].replace("M", " ").replace("C", " ").replace("L", " ").replace("Z", " ").split()]
            for i in range(0, len(nums) - 1, 2): add(nums[i], nums[i + 1])
        elif t == "ellipse":
            add(s["cx"] - s["rx"], s["cy"] - s["ry"]); add(s["cx"] + s["rx"], s["cy"] + s["ry"])
        elif t == "circle":
            add(s["cx"] - s["r"], s["cy"] - s["r"]); add(s["cx"] + s["r"], s["cy"] + s["r"])
        elif t == "line":
            add(s["x1"], s["y1"]); add(s["x2"], s["y2"])
        elif t == "group":
            for c in s["children"]: walk(c)
    for s in shapes: walk(s)
    if not xs: return None
    return (min(xs), min(ys), max(xs), max(ys))

def fill_shape(s, bb, mat, view, flip=False):
    s["fill"] = lin(bb, mat, view, flip)
    s["stroke"] = stroke(mat)
    return s

# ----------------------------------------------------------------------------- parts
class Part:
    zone = None
    views = VIEWS
    name = "part"
    def __init__(self, name, mat, zone=None, views=None, bias=0, depth=None):
        self.name, self.mat, self.zone = name, mat, zone
        if views: self.views = views
        self.bias = bias
        self._depth = depth
    def key(self, view):
        c = self.center
        v = {"side": c[1], "top": c[2], "front": c[0], "rear": -c[0]}[view]
        return v + self.bias * 1000
    def out(self, view):
        if view not in self.views: return []
        sh = self.shapes(view)
        if self.zone:
            for s in sh: s["zone"] = self.zone
        return sh

class Plate(Part):
    """a planar polygon in 3D with thickness t; smooth=True rounds it (closed Catmull-Rom)"""
    def __init__(self, name, mat, pts3, t=1.5, smooth=False, tension=.5, flip=False, **kw):
        super().__init__(name, mat, **kw)
        self.pts3, self.t, self.smooth, self.tension, self.flip = pts3, t, smooth, tension, flip
        self.center = tuple(sum(p[i] for p in pts3) / len(pts3) for i in range(3))
    def shapes(self, view):
        P = [proj(view, p) for p in self.pts3]
        xs, ys = [p[0] for p in P], [p[1] for p in P]
        bb = (min(xs), min(ys), max(xs), max(ys))
        w, h = bb[2] - bb[0], bb[3] - bb[1]
        if min(w, h) < self.t * 1.1 + .4:   # edge-on: a line of the plate's thickness
            tt = max(self.t, 1.0)
            if w >= h:
                ym = (bb[1] + bb[3]) / 2
                pts = [(bb[0], ym), (bb[0] + w * .06, ym - tt / 2), (bb[2] - w * .06, ym - tt / 2), (bb[2], ym), (bb[2] - w * .06, ym + tt / 2), (bb[0] + w * .06, ym + tt / 2)]
            else:
                xm = (bb[0] + bb[2]) / 2
                pts = [(xm, bb[1]), (xm + tt / 2, bb[1] + h * .06), (xm + tt / 2, bb[3] - h * .06), (xm, bb[3]), (xm - tt / 2, bb[3] - h * .06), (xm - tt / 2, bb[1] + h * .06)]
            s = poly(pts)
            return [fill_shape(s, (bb[0], bb[1] - tt, bb[2], bb[3] + tt), self.mat, view, self.flip)]
        if self.smooth:
            s = dict(type="path", d=d_smooth_closed(P, self.tension))
        else:
            s = poly(P)
        return [fill_shape(s, bb, self.mat, view, self.flip)]

class Loft(Part):
    """body along x. sections: (x, ry, rz, cy, cz); k: cross-section roundness (.5523 ellipse .. .8 boxy)"""
    def __init__(self, name, mat, sections, k=.5523, tension=.5, **kw):
        super().__init__(name, mat, **kw)
        self.sec = sorted(sections)
        self.k, self.tension = k, tension
        xs = [s[0] for s in self.sec]
        self.center = ((min(xs) + max(xs)) / 2, sum(s[3] for s in self.sec) / len(self.sec), sum(s[4] for s in self.sec) / len(self.sec))
    def shapes(self, view):
        S = self.sec
        if view in ("top", "side"):
            if view == "top":
                a = [(s[0], s[3] - s[1]) for s in S]; b = [(s[0], s[3] + s[1]) for s in S]
            else:
                a = [(s[0], -(s[4] + s[2])) for s in S]; b = [(s[0], -(s[4] - s[2])) for s in S]
            d = d_chain(a, self.tension) + " " + "L %s " % pt(b[-1]) + d_chain(b[::-1], self.tension, False)[0:] + " Z"
            d = d.replace("L %s L" % pt(b[-1]), "L")
            sh = dict(type="path", d=d)
            bb = bbox_of([sh])
            return [fill_shape(sh, bb, self.mat, view)]
        out = []
        order = sorted(S, key=lambda s: s[0], reverse=(view == "front"))  # far first
        sgn = -1 if view == "front" else 1
        for s in order:
            if s[1] < .3 or s[2] < .3: continue
            cx, cy = sgn * s[3], -s[4]
            sh = dict(type="path", d=d_squircle(cx, cy, s[1], s[2], self.k))
            bb = (cx - s[1], cy - s[2], cx + s[1], cy + s[2])
            out.append(fill_shape(sh, bb, self.mat, view))
        return out

class Disc(Part):
    """saucer / lens: centre c, semi-axes a (x), b (y), heights hu (up), hl (down); k roundness"""
    def __init__(self, name, mat, c, a, b, hu, hl, k=.62, **kw):
        super().__init__(name, mat, **kw)
        self.center, self.a, self.b, self.hu, self.hl, self.k = c, a, b, hu, hl, k
    def lens(self, cx, cy, rx):
        k = self.k
        hu, hl = self.hu, self.hl
        d = ("M %s %s C %s %s %s %s %s %s C %s %s %s %s %s %s C %s %s %s %s %s %s C %s %s %s %s %s %s Z" % tuple(n(v) for v in (
            cx - rx, cy, cx - rx, cy - hu * k * 1.05, cx - rx * k, cy - hu, cx, cy - hu,
            cx + rx * k, cy - hu, cx + rx, cy - hu * k * 1.05, cx + rx, cy,
            cx + rx, cy + hl * k * 1.05, cx + rx * k, cy + hl, cx, cy + hl,
            cx - rx * k, cy + hl, cx - rx, cy + hl * k * 1.05, cx - rx, cy)))
        return d, (cx - rx, cy - hu, cx + rx, cy + hl)
    def shapes(self, view):
        x, y, z = self.center
        if view == "top":
            sh = dict(type="path", d=d_squircle(x, y, self.a, self.b, self.k))
            bb = (x - self.a, y - self.b, x + self.a, y + self.b)
            inner = dict(type="path", d=d_squircle(x, y, self.a * .62, self.b * .62, self.k), fill="none",
                         stroke=dict(paint=self.mat.rim, width=.5), opacity=.5)
            return [fill_shape(sh, bb, self.mat, view), inner]
        if view == "side":
            d, bb = self.lens(x, -z, self.a)
        else:
            d, bb = self.lens(-y if view == "front" else y, -z, self.b)
        return [fill_shape(dict(type="path", d=d), bb, self.mat, view)]

class Ball(Part):
    def __init__(self, name, mat, c, rx, ry, rz, **kw):
        super().__init__(name, mat, **kw)
        self.center, self.r = c, (rx, ry, rz)
    def shapes(self, view):
        x, y, z = self.center
        rx, ry, rz = self.r
        cx, cy, ax, ay = {"side": (x, -z, rx, rz), "top": (x, y, rx, ry), "front": (-y, -z, ry, rz), "rear": (y, -z, ry, rz)}[view]
        s = dict(type="ellipse", cx=n(cx), cy=n(cy), rx=n(ax), ry=n(ay))
        s["fill"] = rad(cx, cy, max(ax, ay), self.mat)
        s["stroke"] = stroke(self.mat)
        return [s]

class Ring(Part):
    def __init__(self, name, mat, c, R, tube, **kw):
        super().__init__(name, mat, **kw)
        self.center, self.R, self.tube = c, R, tube
    def shapes(self, view):
        x, y, z = self.center
        R, t = self.R, self.tube
        if view == "top":
            d = d_squircle(x, y, R + t, R + t, .5523) + " " + d_squircle(x, y, R - t, R - t, .5523)
            s = dict(type="path", d=d, fillRule="evenodd")
            return [fill_shape(s, (x - R - t, y - R - t, x + R + t, y + R + t), self.mat, view)]
        cx = {"side": x, "front": -y, "rear": y}[view]
        s = dict(type="path", d=d_squircle(cx, -z, R + t, t, .75))
        return [fill_shape(s, (cx - R - t, -z - t, cx + R + t, -z + t), self.mat, view)]

class Strut(Part):
    def __init__(self, name, mat, p1, p2, w=1.4, **kw):
        super().__init__(name, mat, **kw)
        self.p1, self.p2, self.w = p1, p2, w
        self.center = tuple((a + b) / 2 for a, b in zip(p1, p2))
    def shapes(self, view):
        a, b = proj(view, self.p1), proj(view, self.p2)
        return [dict(type="line", x1=n(a[0]), y1=n(a[1]), x2=n(b[0]), y2=n(b[1]),
                     stroke=dict(paint=self.mat.mid, width=self.w, cap="round"))]

class Marks(Part):
    """small lights/windows/accent lines. items: ('dot',p3,r,color) ('line',p3a,p3b,w,color) ('ring',p3,rx,ry...) per view filter via views"""
    def __init__(self, name, mat, items, center=None, **kw):
        super().__init__(name, mat, **kw)
        self.items = items
        self.center = center or items[0][1]
        self.vis = kw.get("vis")
    def shapes(self, view):
        out = []
        for it in self.items:
            if len(it) > 5 and view not in it[5]: continue
            if it[0] == "dot":
                p = proj(view, it[1]); out.append(dict(type="circle", cx=n(p[0]), cy=n(p[1]), r=n(it[2]), fill=it[3]))
            elif it[0] == "line":
                a, b = proj(view, it[1]), proj(view, it[2])
                out.append(dict(type="line", x1=n(a[0]), y1=n(a[1]), x2=n(b[0]), y2=n(b[1]), stroke=dict(paint=it[4], width=it[3], cap="round")))
            elif it[0] == "poly":
                out.append(poly([proj(view, p) for p in it[1]], fill=it[3], stroke=dict(paint=it[4], width=.5) if it[4] else None) if it[4] else poly([proj(view, p) for p in it[1]], fill=it[3]))
        return out

# ----------------------------------------------------------------------------- sprite assembly
def mirror(p):  # y -> -y
    return (p[0], -p[1], p[2])

def build(sid, kind, size_m, parts, zones, glows, default="side", pad=5, views=VIEWS, tokens=None):
    """zones: [(id,label,tint_expr)]; glows: [(id, p3, r, color, bind|None, {view: (dx,dy,r)})]"""
    bodies, boxes = {}, {}
    for v in views:
        order = sorted(range(len(parts)), key=lambda i: (parts[i].key(v), i))
        layers = []
        allsh = []
        for i in order:
            sh = parts[i].out(v)
            if sh:
                layers.append(dict(id=parts[i].name, shapes=sh)); allsh += sh
        bodies[v] = layers
        boxes[v] = bbox_of(allsh)
    W = max(b[2] - b[0] for b in boxes.values()) + 2 * pad
    H = max(b[3] - b[1] for b in boxes.values()) + 2 * pad
    sp = dict(format=1, id=sid, kind=kind, size_m=size_m, view=default, views={})
    for v in views:
        b = boxes[v]
        cx, cy = (b[0] + b[2]) / 2, (b[1] + b[3]) / 2
        body = dict(viewBox=[n(cx - W / 2), n(cy - H / 2), n(W), n(H)], preserveAspect="xMidYMid meet", layers=bodies[v])
        body["zones"] = [dict(id=i, color="@color.damage", tint=t, contact_tint="1 - coalesce($contact.integrity.%s, 1)" % i, label=l) for i, l, t in zones]
        body["glows"] = []
        for g in glows:
            gid, p3, r, col, bind = g[:5]
            ov = g[5].get(v) if len(g) > 5 else None
            if ov is None and v == 'front' and gid.startswith('engine'): ov = (0, 0, g[2] * .5)
            p = proj(v, p3)
            gg = dict(id=gid, x=n(p[0] + (ov[0] if ov else 0)), y=n(p[1] + (ov[1] if ov else 0)), r=n(ov[2] if ov else r), color=col, intensity=.8 if (bind is None or gid.startswith("beacon")) else 1)
            if bind: gg["bind"] = bind
            if bind and not gid.startswith("beacon"): gg["contact_bind"] = "0.6"
            body["glows"].append(gg)
        sp["views"][v] = body
    return sp

def tint(sys):
    return "1 - @Space.Damage.Stat:systems.%s.cur / @Space.Damage.Stat:systems.%s.max" % (sys, sys)
HULL_TINT = "1 - @Space.Damage.Stat:hull.cur / @Space.Damage.Stat:hull.max"
