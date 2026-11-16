#!/usr/bin/env python3
"""Generates packs/fspace-concourse/pack.json: the first CMCP 2 pack (needs.proto 2). One screen, `concourse`, for the `world.place` context of a
spacedock concourse. Core widgets only (label, table, button, textport), so it draws in gtf's cell renderer and SquatClient's gpu renderer alike.
All the text arrives in `$ctx.data` (spec 20.4.2); the buttons send verbs the game advertises.

    python3 packs/_gen/concourse.py
"""
import json
import os

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.abspath(os.path.join(HERE, "..", "fspace-concourse"))


def N(widget, **kw):
    n = {"widget": widget}
    n.update({k: v for k, v in kw.items() if v is not None})
    return n


def box(children, dir="col", gap=6, weight=None, size=None, cell=None):
    lay = {"dir": dir, "gap": gap}
    if weight is not None:
        lay["weight"] = weight
    if size is not None:
        lay["size"] = size
    if cell:
        lay["cell"] = cell
    return N("label", props={"text": ""}, layout=lay, children=children)


def lab(bind=None, text=None, style=None, size=None, weight=None, cell=None):
    lay = {}
    if size:
        lay["size"] = size
    if weight is not None:
        lay["weight"] = weight
    if cell:
        lay["cell"] = cell
    props = {"text": text if text is not None else ""}
    if style:
        props["style"] = style
    return N("label", props=props, bind={"text": bind} if bind else None, layout=lay or None)


def btn(text, cmd, args=None, tone="accent", show_if=None, key=None):
    props = {"text": text, "tone": tone}
    if key:
        props["key"] = key
    n = {"widget": "button", "props": props, "on": {"click": {"cmd": cmd, **({"args": args} if args else {})}}}
    if show_if:
        n["show_if"] = show_if
    return n


# the main screen is deliberately bare: a title, one line, a few buttons and the text pane. The informative text lives in the guide pane (tabs).
root = box([
    lab(bind="$ctx.data.title", style="title", size=30, cell={"size": 2}),
    lab(bind="$ctx.data.blurb", size=40, cell={"size": 2}),
    box([
        btn("MAP", "world.map", key="m"),
        btn("GUIDE", "world.guide", key="g"),
        btn("HOME", "world.home", tone="warn", key="h"),
        btn("ABOUT", "world.about", key="a"),
    ], "row", size=40, cell={"size": 3}),
    N("textport", id="text", layout={"size": 150}),
])

compact = box([
    lab(bind="$ctx.data.title", style="title", size=30, cell={"size": 2}),
    box([btn("HOME", "world.home", tone="warn", key="h"), btn("ABOUT", "world.about", key="a")], "row", size=40, cell={"size": 3}),
    N("textport", id="text", layout={"size": 150}),
])

# the dock/panel/float test screen (spec 20.14): a layout for an OFF-screen surface, so it has no textport (the game text stays in the main output)
# The guide pane: plain text, directly in the pane (no title card, no list, no tabs). Static text, so it lives in the pack, not in the context data.
SQ = "https://github.com/itsnotyoutoday/squatclient"
GT = "https://github.com/itsnotyoutoday/gtf"
# The guide pane says only what the room text does NOT say (the room already has the blurb, the commands and the numbered ships): what to test, getting around,
# where the clients are, where to send feedback.
GUIDE = [
    ("TEST", ["Board a ship, man a console", "(man helm, man tac, man ops).", "Try alert yellow and alert red.", "Beam to a planet: beam list.",
              "Resize, reconnect, restart the", "client: tell us what breaks."]),
    ("GETTING AROUND", ["map            deck plan", "map sector     the sector", "where          what is near you", "lift           decks d1 to d4",
                        "option         rich/classic text"]),
    ("THE CLIENTS", ["SquatClient (desktop):", SQ + "/releases", "gtf (terminal, TinyFugue-like):", GT + "/releases"]),
    ("FEEDBACK", ["Tell us what you find:", SQ + "/issues", GT + "/issues"]),
]
_kids = []
for head, lines in GUIDE:
    _kids.append(lab(text=head, style="section", size=24, cell={"size": 1}))
    _kids += [lab(text=t, size=20, cell={"size": 1}) for t in lines]
    _kids.append(lab(text="", size=8, cell={"size": 1}))
briefing = box(_kids, gap=2)

pack = {
    "format": 1, "id": "fspace-concourse", "version": "1.0.0",
    "title": "Frontier Space: the Spacedock concourse (CMCP 2 world place)",
    "description": "The concourse: a bare main screen (title, one line, four buttons, the text pane), a compact variant the server can switch to with Cobra.Layout, and a guide pane of plain text (welcome, test, getting aboard, getting around, the clients, feedback) for a dock, panel or float. Core widgets only; needs CMCP 2.",
    "needs": {"proto": 2},
    "tokens": {"color.bg": "#02030a", "color.panel": "#14101e", "color.text": "#ffe3c2", "color.dim": "#9a8fb8", "color.accent": "#ff9900", "color.accent2": "#99ccff",
               "color.ok": "#66dd88", "color.warn": "#ffcc66", "color.alert": "#ff3b30", "font.body": "Antonio", "font.title": "Antonio", "radius": 22, "stroke": 2},
    "screens": {"concourse": {"title": "Spacedock Concourse", "suggest_theme": "tng", "root": root},
                "concourse-compact": {"title": "Spacedock Concourse (compact)", "suggest_theme": "tng", "root": compact},
                "briefing": {"title": "Dock status", "suggest_theme": "tng", "root": briefing}},
}

os.makedirs(OUT, exist_ok=True)
with open(os.path.join(OUT, "pack.json"), "w") as f:
    json.dump(pack, f, indent=1, sort_keys=False, ensure_ascii=False)
    f.write("\n")
print("wrote", os.path.join(OUT, "pack.json"))
