"""The cell renditions' glyph library (spec 19.8): corner patterns, edge tiles, radar sets, pill glyphs, quadrant table.
Client-owned vocabulary: a theme pack names a style, the client draws these patterns. Written to conformance/cell-glyphs.json."""

QUADRANTS = " ▘▝▀▖▌▞▛▗▚▐▜▄▙▟█"      # index = UL(1) | UR(2) | LL(4) | LR(8)

# corner patterns for the TOP-LEFT corner; the other three are mirrors (see MIRROR_H / MIRROR_V)
CORNERS = {
    "square": ["┌─", "│ "],
    "round": ["╭──", "│  "],
    "chamfer": ["◢▀▀", "▌  "],
    "double": ["╔══", "║  "],
    "heavy": ["┏━━", "┃  "],
    "jagged": ["◢█▀▀▀", "██◤  ", "█◤   "],
    "sweep": ["╭────▔", "│     ", "╰╮    "],
    "ornate": ["╔═◆══", "║◇   ", "◆    "],
}
# left-right and top-bottom mirror maps for every glyph used above (glyphs not listed are symmetric)
MIRROR_H = {"┌": "┐", "┐": "┌", "└": "┘", "┘": "└", "╭": "╮", "╮": "╭", "╰": "╯", "╯": "╰", "╔": "╗", "╗": "╔", "╚": "╝", "╝": "╚",
            "┏": "┓", "┓": "┏", "┗": "┛", "┛": "┗", "◢": "◣", "◣": "◢", "◤": "◥", "◥": "◤", "▌": "▐", "▐": "▌",
            "▛": "▜", "▜": "▛", "▙": "▟", "▟": "▙", "▘": "▝", "▝": "▘", "▖": "▗", "▗": "▖", "▚": "▞", "▞": "▚"}
MIRROR_V = {"┌": "└", "└": "┌", "┐": "┘", "┘": "┐", "╭": "╰", "╰": "╭", "╮": "╯", "╯": "╮", "╔": "╚", "╚": "╔", "╗": "╝", "╝": "╗",
            "┏": "┗", "┗": "┏", "┓": "┛", "┛": "┓", "◢": "◥", "◥": "◢", "◣": "◤", "◤": "◣", "▀": "▄", "▄": "▀", "▔": "▁", "▁": "▔",
            "▛": "▙", "▙": "▛", "▜": "▟", "▟": "▜", "▘": "▖", "▖": "▘", "▝": "▗", "▗": "▝"}

# a repeating one-row tile for the top and the bottom edge
EDGES = {
    "plain": {"top": "▀", "bottom": "▄"},
    "zigzag": {"top": "◥◤", "bottom": "◢◣"},
    "teeth": {"top": "▼", "bottom": "▲"},
    "wave": {"top": "▁▂▃▂", "bottom": "▔▔▀▔"},
    "ornate": {"top": "◆═◇═", "bottom": "◇═◆═"},
    "hazard": {"top": "▚▞", "bottom": "▞▚"},
    "rule": {"top": "─", "bottom": "─"},
    "double": {"top": "═", "bottom": "═"},
}

# the cell radar: the client rasterises `shape` into the widget's rectangle with these characters
RADARS = {
    "dish": {"shape": "ellipse", "rings": 4, "ring_chars": "·:○", "axis": "┼", "sweep": "╱", "contacts": {"F": "◆", "H": "▼", "N": "●", "U": "?"}},
    "hex": {"shape": "hexagon", "rings": 4, "ring_chars": "╱╲│─", "axis": "┼", "sweep": "▒", "contacts": {"F": "◇", "H": "◆", "N": "●", "U": "?"}},
    "rings": {"shape": "ellipse", "rings": 3, "ring_chars": "∙○◎", "axis": "┼", "sweep": "╱", "contacts": {"F": "+", "H": "x", "N": "o", "U": "?"}},
    "wing": {"shape": "wing", "rings": 4, "ring_chars": "╲╱◜◝", "axis": "┼", "sweep": "▓", "contacts": {"F": "◆", "H": "▼", "N": "●", "U": "?"}},
}

PILL = {"left": "◖", "right": "◗", "fill": "█", "empty": "░", "parts": "▏▎▍▌▋▊▉", "ascii": {"left": "(", "right": ")", "fill": "#", "empty": "-", "parts": ""}}

# elbow vectors: (corner, w, h, bar rows, side cols, ro rows, ri rows) -> rows of quadrant glyphs, computed by cmcp_ref.elbow_grid
ELBOW_CASES = [
    {"name": "tl-small", "corner": "tl", "w": 12, "h": 7, "bar": 2, "side": 4, "ro": 3, "ri": 1},
    {"name": "tr-mirror", "corner": "tr", "w": 12, "h": 7, "bar": 2, "side": 4, "ro": 3, "ri": 1},
    {"name": "bl-thick", "corner": "bl", "w": 14, "h": 8, "bar": 2, "side": 5, "ro": 4, "ri": 1},
    {"name": "br-sharp-inner", "corner": "br", "w": 10, "h": 6, "bar": 1, "side": 3, "ro": 2, "ri": 0},
    {"name": "tl-no-outer-radius", "corner": "tl", "w": 9, "h": 5, "bar": 1, "side": 3, "ro": 0, "ri": 1},
]
