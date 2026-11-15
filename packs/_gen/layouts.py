"""Per-empire screen arrangements (spec 6.13): reorders and re-weights the panels of every screen, and adds per-class hints
(layout.cell / layout.gpu: order, hidden, size). The screens themselves (widgets, bindings, verbs) are built in screens.py and
adapted from fspace-crew in build.py; this module only decides ARRANGEMENT and EMPHASIS:
  w          new flex weights of the main row's panels (indices as built)
  order      new physical order of those panels (GPU reading order); indices as built
  cell_order focus / stacking order of the panels in the cell class (gtf); default = order
  cell_hide  panels omitted in the cell class (decorative or duplicated data only)
  root       root-level strips: {index: {"gpu": {...}, "cell": {...}}}
Automatic reflow (6.13) stacks a row whose panels do not fit, so one definition serves 80x24 and 120x40 terminals: the cell
hints only (a) put the important panel first in focus order, (b) drop decorative panels, (c) shrink the header and order strips,
(d) keep the text pane at 8 rows (size 128 units) so the real input line is never crowded."""

# ------------------------------------------------------------------------------------------------ federation (LCARS-like)
# a column of controls at the left, the big instrument (viewscreen, radar, schematic, contact list) in the centre, data at the right
FED = {
    "operations": dict(order=[0, 2, 1, 3], w=[1, 1.2, 3, 1.5], cell_order=[2, 3, 0, 1], root={2: {"cell": {"size": 64}}}),
    "power": dict(w=[1, 3], cell_order=[0, 1]),
    "damage": dict(w=[1, 2.4, 1.4], cell_order=[1, 0, 2], root={2: {"cell": {"hidden": True}}}),
    "sensors": dict(w=[3, 1, 2], cell_order=[2, 1, 0]),
    "tactical": dict(order=[1, 0], w=[3, 1.6], cell_order=[1, 0], root={2: {"cell": {"size": 64}}}),
    "helm": dict(order=[1, 0, 2], w=[3, 1.4, 1.6], cell_order=[1, 2, 0]),
    "transporter": dict(w=[3, 2], cell_order=[1, 0], root={2: {"cell": {"size": 96}}}),
    "command": dict(w=[4, 2, 2], cell_order=[1, 0, 2], root={2: {"cell": {"hidden": True}}}),
    "navigation": dict(order=[2, 0, 1, 3], w=[3, 2, 1.6, 1.4], cell_order=[2, 3, 1, 0]),
    "engineering": dict(w=[1, 3, 2], cell_order=[1, 0, 2]),
    "science": dict(w=[4, 2, 3, 2], cell_order=[2, 0, 1, 3]),
    "communications": dict(w=[2, 4, 2], cell_order=[0, 1, 2]),
    "medical": dict(w=[3, 3, 2], cell_order=[0, 1, 2]),
    "security": dict(w=[2, 2, 3], cell_order=[2, 1, 0]),
    "cargo": dict(w=[1, 2], cell_order=[0, 1]),
    "away": dict(w=[2, 2], cell_order=[0, 1]),
}
# ------------------------------------------------------------------------------------------------ klingon (mirrored, aggressive)
# right-to-left reading order, the weapons and the target lists first and large, hard-edged blocks (the theme draws the jags)
KLI = {
    "operations": dict(order=[2, 3, 1, 0], w=[1, 1, 3.4, 1.6], cell_order=[2, 3, 1, 0], root={2: {"cell": {"size": 48}}}),
    "power": dict(order=[1, 0], w=[1, 2.6], cell_order=[1, 0]),
    "damage": dict(order=[2, 1, 0], w=[1, 2.4, 1.8], cell_order=[2, 0, 1], root={2: {"cell": {"hidden": True}, "gpu": {"size": 36}}}),
    "sensors": dict(order=[2, 1, 0], w=[1.2, 1, 3], cell_order=[2, 1, 0]),
    "tactical": dict(order=[1, 0], w=[1.2, 3], cell_order=[1, 0], root={2: {"cell": {"size": 48}}}),
    "helm": dict(order=[2, 1, 0], w=[1.4, 2.4, 2.6], cell_order=[2, 1, 0]),
    "transporter": dict(order=[1, 0], w=[2, 3], cell_order=[1, 0], root={2: {"gpu": {"size": 200}, "cell": {"size": 96}}}),
    "command": dict(order=[2, 1, 0], w=[2, 3.4, 2], cell_order=[1, 2, 0], root={2: {"cell": {"hidden": True}}}),
    "navigation": dict(order=[3, 2, 1, 0], w=[1.2, 2, 2.4, 2.4], cell_order=[3, 2, 1, 0]),
    "engineering": dict(order=[2, 1, 0], w=[1, 2, 3], cell_order=[2, 1, 0]),
    "science": dict(order=[2, 1, 0, 3], w=[2, 2, 4, 2], cell_order=[2, 1, 3, 0]),
    "communications": dict(order=[2, 1, 0], w=[2, 3, 2], cell_order=[1, 0, 2]),
    "medical": dict(order=[2, 1, 0], w=[3, 3, 2], cell_order=[0, 1, 2]),
    "security": dict(order=[2, 1, 0], w=[2, 2, 4], cell_order=[2, 1, 0]),
    "cargo": dict(order=[1, 0], w=[1, 2], cell_order=[1, 0]),
    "away": dict(order=[1, 0], w=[2, 2], cell_order=[1, 0]),
}
# ------------------------------------------------------------------------------------------------ romulan (wide, sweeping)
# one very wide instrument between narrow side panels; sensors and the cloak lead
ROM = {
    "operations": dict(order=[0, 2, 3, 1], w=[.8, .8, 4, 1.2], cell_order=[2, 3, 0, 1], root={2: {"cell": {"size": 56}}}),
    "power": dict(w=[.8, 3.2], cell_order=[1, 0]),
    "damage": dict(w=[.8, 5, .8], cell_order=[1, 0, 2], root={2: {"gpu": {"size": 36}, "cell": {"size": 48}}}),
    "sensors": dict(order=[0, 2, 1], w=[5, 1, 1.6], cell_order=[0, 2, 1]),
    "tactical": dict(w=[5, 1.2], cell_order=[0, 1], root={2: {"cell": {"size": 56}}}),
    "helm": dict(order=[0, 2, 1], w=[4.5, 1.2, 1.2], cell_order=[0, 1, 2]),
    "transporter": dict(w=[4, 1.5], cell_order=[0, 1], root={2: {"cell": {"size": 96}}}),
    "command": dict(order=[1, 0, 2], w=[1.5, 4.5, 1.5], cell_order=[1, 0, 2], root={2: {"cell": {"hidden": True}}}),
    "navigation": dict(order=[0, 1, 3, 2], w=[2, 4.5, 1.2, 1.2], cell_order=[1, 3, 2, 0]),
    "engineering": dict(w=[.9, 3, 1.6], cell_order=[1, 0, 2]),
    "science": dict(w=[5, 1.2, 2.5, 1.2], cell_order=[0, 2, 1, 3]),
    "communications": dict(w=[1.5, 4, 1.5], cell_order=[1, 0, 2]),
    "medical": dict(w=[3, 3, 1], cell_order=[0, 1, 2]),
    "security": dict(w=[3, 1.5, 1.5], cell_order=[0, 1, 2]),
    "cargo": dict(w=[1, 3], cell_order=[1, 0]),
    "away": dict(w=[3, 1.5], cell_order=[0, 1]),
}
# ------------------------------------------------------------------------------------------------ ferengi (ornate, centre-weighted)
# a heavy centre panel flanked by smaller ones; the cargo, fuel and trade (destination, counterparty) panels are prominent
FER = {
    "operations": dict(order=[1, 0, 2, 3], w=[3, 1, 2, 1.5], cell_order=[0, 3, 2, 1], root={2: {"cell": {"size": 64}}}),
    "power": dict(w=[1.5, 2], cell_order=[0, 1]),
    "damage": dict(w=[1.2, 3.2, 1.2], cell_order=[1, 0, 2], root={2: {"gpu": {"size": 60}}}),
    "sensors": dict(order=[1, 0, 2], w=[3, 1.5, 2], cell_order=[2, 0, 1]),
    "tactical": dict(w=[3.4, 2], cell_order=[0, 1], root={2: {"cell": {"size": 64}}}),
    "helm": dict(order=[1, 0, 2], w=[2.6, 1.4, 1.4], cell_order=[1, 0, 2]),
    "transporter": dict(w=[2.5, 2.5], cell_order=[1, 0], root={2: {"gpu": {"size": 210}, "cell": {"size": 128}}}),
    "command": dict(w=[2, 3, 2], cell_order=[1, 0, 2], root={2: {"cell": {"hidden": True}}}),
    "navigation": dict(order=[2, 1, 0, 3], w=[2, 3, 2, 1.5], cell_order=[2, 1, 3, 0]),
    "engineering": dict(w=[1.6, 3, 3], cell_order=[0, 1, 2]),
    "science": dict(order=[1, 2, 0, 3], w=[2, 3, 2.5, 2], cell_order=[2, 1, 0, 3]),
    "communications": dict(w=[2, 3, 2], cell_order=[1, 0, 2]),
    "medical": dict(w=[3, 3, 1.5], cell_order=[0, 1, 2]),
    "security": dict(w=[2, 3, 2], cell_order=[1, 0, 2]),
    "cargo": dict(w=[1, 2.6], cell_order=[1, 0]),
    "away": dict(w=[2, 2], cell_order=[0, 1]),
}
PLANS = {"federation": FED, "klingon": KLI, "romulan": ROM, "ferengi": FER}

def _lay(n):
    return n.setdefault("layout", {})

def _hint(n, cls, **kw):
    _lay(n).setdefault(cls, {}).update(kw)

def main_row(root):
    for c in root.get("children", []):
        l = c.get("layout") or {}
        if l.get("dir") == "row" and l.get("weight") == 1: return c
    raise ValueError("no main row")

def apply(pack, empire):
    plans = PLANS[empire]
    for sid, scr in pack["screens"].items():
        root = scr["root"]
        kids = root["children"]
        # universal cell rules: one-row header, text pane at least 8 rows (128 units)
        _hint(kids[0], "cell", size=16)
        _hint(kids[-1], "cell", size=128)
        plan = plans.get(sid)
        if not plan: continue
        m = main_row(root)
        ch = m["children"]
        for k in ("w", "order", "cell_order"):
            if k in plan and len(plan[k]) != len(ch): raise ValueError("%s: plan %s has %d entries, the screen has %d panels" % (sid, k, len(plan[k]), len(ch)))
        for c, w in zip(ch, plan.get("w", [])): _lay(c)["weight"] = w
        for rank, i in enumerate(plan.get("cell_order", [])): _hint(ch[i], "cell", order=rank)
        for i in plan.get("cell_hide", []): _hint(ch[i], "cell", hidden=True)
        if plan.get("order"): m["children"] = [ch[i] for i in plan["order"]]
        for idx, h in plan.get("root", {}).items():
            for cls, kw in h.items(): _hint(kids[idx], cls, **kw)
