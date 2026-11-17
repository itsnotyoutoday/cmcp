package theme

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/itsnotyoutoday/cmcp/sdks/go/cellglyph"
	"github.com/itsnotyoutoday/cmcp/sdks/go/textport"
)

// Cell is the typed cell rendition of a theme (spec 19.8): the margins reserved for decoration, the
// edge-anchored frame ops (strip, corner, rule, rivets, text, band, elbow), the status strip with its pills,
// the nav column (the screen menu), the LOG label, the textport border and max_cols, the widget character
// sets and the per-screen arrangements as fractions of the area above the textport.
type Cell struct {
	Margin struct {
		Top    int `json:"top"`
		Bottom int `json:"bottom"`
		Left   int `json:"left"`
		Right  int `json:"right"`
	} `json:"margin"`
	Frame  []CellOp    `json:"frame"`
	Status *CellStatus `json:"status"`
	Nav    *CellNav    `json:"nav"`
	Log    struct {
		Shrink string `json:"shrink"`
		Expand string `json:"expand"`
		Role   string `json:"role"`
	} `json:"log"`
	Port struct {
		Side    string `json:"side"`
		MaxCols int    `json:"max_cols"`
		Border  string `json:"border"`
		Role    string `json:"role"`
	} `json:"port"`
	Widgets        CellWidgets                      `json:"widgets"`
	Arrange        map[string]map[string][4]float64 `json:"arrange"`
	StackedArrange map[string]map[string][4]float64 `json:"stacked_arrange"`
}

// CellOp is one frame op. Which fields apply depends on Op: strip {edge, size, chars|pattern, role|gradient,
// from, to}, corner {corner, style, role}, rule {edge, chars, role}, rivets {edge, every, chars, role}, text
// {edge, align, text, role}, band {edge, rows, segments, from, to}, elbow {corner, w, h, bar, side, ro, ri, role}.
type CellOp struct {
	Op       string            `json:"op"`
	Edge     string            `json:"edge"`
	Corner   string            `json:"corner"`
	Size     int               `json:"size"`
	Chars    string            `json:"chars"`
	Pattern  string            `json:"pattern"`
	Role     string            `json:"role"`
	Gradient [][]any           `json:"gradient"`
	Style    string            `json:"style"`
	Align    string            `json:"align"`
	Every    int               `json:"every"`
	Text     any               `json:"text"` // template string or by-map
	From     *float64          `json:"from"` // fraction of the edge where the op starts
	To       *float64          `json:"to"`
	Rows     int               `json:"rows"`
	Segments []CellBandSegment `json:"segments"`
	W        int               `json:"w"`
	H        int               `json:"h"`
	Bar      int               `json:"bar"`
	Side     int               `json:"side"`
	Ro       int               `json:"ro"`
	Ri       int               `json:"ri"`
}

// CellBandSegment is one segment of a band: a fixed width in cells or "fill" (at most one per band), a role
// and an optional text template.
type CellBandSegment struct {
	W        any     `json:"w"` // float64 cells or "fill"
	Role     string  `json:"role"`
	Text     any     `json:"text"`
	Align    string  `json:"align"`
	Gradient [][]any `json:"gradient"`
}

// Fill reports whether the segment is the "fill" segment.
func (s CellBandSegment) Fill() bool { v, ok := s.W.(string); return ok && v == "fill" }

// CellStatus is the status strip: pills for hull, shields, core, lock and the alert, and free text.
type CellStatus struct {
	Edge     string              `json:"edge"` // top | bottom
	From     *float64            `json:"from"`
	Segments []CellStatusSegment `json:"segments"`
}

// CellStatusSegment is one status pill (kind hull|shields|core|lock|alert|text).
type CellStatusSegment struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	Role  string `json:"role"`
	Style string `json:"style"` // pill | plain
	W     int    `json:"w"`
	Text  any    `json:"text"`
}

// CellNavItem is one entry of the nav column: a label, a role and the std.* screen it switches to (the
// screen menu, 6.14); Console optionally limits the item to one console.
type CellNavItem struct {
	Label   string `json:"label"`
	Role    string `json:"role"`
	Screen  string `json:"screen"`
	Console string `json:"console"`
}

// CellNav is the nav column of the cell rendition, shown only with MinCols columns or more.
type CellNav struct {
	Items   []CellNavItem `json:"items"`
	Width   int           `json:"width"`
	Style   string        `json:"style"` // plain bracket box slant pill
	Marker  string        `json:"marker"`
	MinCols int           `json:"min_cols"`
}

// CellWidgets are the character sets and styles of the cell widgets.
type CellWidgets struct {
	Bar struct {
		Full     string  `json:"full"`
		Empty    string  `json:"empty"`
		Parts    string  `json:"parts"`
		Gradient [][]any `json:"gradient"`
	} `json:"bar"`
	Button struct {
		Style string `json:"style"` // plain bracket pill
		Left  string `json:"left"`
		Right string `json:"right"`
		Role  string `json:"role"`
	} `json:"button"`
	Panel struct {
		Kind string `json:"kind"`
		Role string `json:"role"`
	} `json:"panel"`
	Table struct {
		Rule string `json:"rule"`
		Role string `json:"role"`
	} `json:"table"`
	Radar struct {
		Kind string `json:"kind"` // dish hex rings wing
		Role string `json:"role"`
	} `json:"radar"`
}

func parseCell(v any) (*Cell, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var c Cell
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

// NoticeRows is the height of the notice line at the top of the cell screen (6.16); the content area starts below it.
const NoticeRows = 1

// ContentArea is the rectangle [x, y, w, h] in cells left after the notice line, the margins, the nav column and
// the input line.
func (c *Cell) ContentArea(cols, rows int) [4]int {
	navw := 0
	if c.Nav != nil && len(c.Nav.Items) > 0 {
		min := c.Nav.MinCols
		if min == 0 {
			min = 100
		}
		if cols >= min {
			navw = c.Nav.Width
		}
	}
	x := c.Margin.Left + navw
	y := NoticeRows + c.Margin.Top
	return [4]int{x, y, cols - x - c.Margin.Right, rows - 1 - y - c.Margin.Bottom}
}

// MaxCols is the width cap of the side textport in cells: cell.port.max_cols, else the given gpu port.max_cols.
func (c *Cell) maxCols(fallback int) int {
	if c.Port.MaxCols > 0 {
		return c.Port.MaxCols
	}
	return fallback
}

// StatusAlertPill returns the alert pill of the status strip, if any.
func (c *Cell) StatusAlertPill() *CellStatusSegment {
	if c.Status == nil {
		return nil
	}
	for i := range c.Status.Segments {
		if c.Status.Segments[i].Kind == "alert" {
			return &c.Status.Segments[i]
		}
	}
	return nil
}

func (p *Pack) cellProblems() []string {
	var out []string
	add := func(f string, a ...any) { out = append(out, fmt.Sprintf(f, a...)) }
	c := p.Cell
	lib := cellglyph.Lib()
	mc := c.maxCols(p.MaxCols)
	side := p.SideText
	if c.Port.Side != "" {
		side = c.Port.Side
	}
	for _, sz := range [][2]int{{80, 24}, {120, 40}} {
		area := c.ContentArea(sz[0], sz[1])
		aw, ah := float64(area[2]), float64(area[3])
		for _, lay := range []textport.Layout{textport.Stacked, textport.Side} {
			for _, st := range []textport.State{textport.Compact, textport.Balanced, textport.Large, textport.Expanded} {
				o := textport.Opts{Cell: true, Cap: textport.CapUnits(true, mc, 1, 16), Side: side}
				tp := ComputeOptsFor(aw, ah, lay, st, o)
				minRows := 8.0
				if st == textport.Compact {
					minRows = textport.CellMinRows
				}
				if !textport.OKOpts(tp, aw, ah, lay, st, o) || tp[2] < 20 || tp[3] < minRows {
					add("cell %dx%d %s %s: textport %v too small", sz[0], sz[1], lay, st, tp)
				}
			}
		}
	}
	used := map[string]int{"top": 0, "bottom": 0}
	navw := 0
	if c.Nav != nil {
		navw = c.Nav.Width
	}
	for i, op := range c.Frame {
		where := fmt.Sprintf("cell.frame/%d(%s)", i, op.Op)
		switch op.Op {
		case "text":
			if err := checkTemplate(op.Text); err != nil {
				add("%s: %v", where, err)
			}
		case "strip", "band", "rule":
			if op.Edge == "top" || op.Edge == "bottom" {
				n := op.Size
				if op.Op == "band" {
					n = op.Rows
				}
				if n == 0 {
					n = 1
				}
				used[op.Edge] += n
			}
		}
		switch op.Op {
		case "corner":
			rows, ok := lib.Corners[op.Style]
			edge := "top"
			if op.Corner == "bl" || op.Corner == "br" {
				edge = "bottom"
			}
			margin := c.Margin.Top
			if edge == "bottom" {
				margin = c.Margin.Bottom
			}
			if !ok {
				add("%s: unknown corner style %q", where, op.Style)
			} else if len(rows) > margin {
				add("%s: %s %s is %d rows but the %s margin is %d", where, op.Corner, op.Style, len(rows), edge, margin)
			}
		case "elbow":
			margin := c.Margin.Top
			if op.Corner == "bl" || op.Corner == "br" {
				margin = c.Margin.Bottom
			}
			if op.Bar > margin || op.Side > navw || op.H > 8 || op.W > navw+30 || op.Bar >= op.H {
				add("%s: bar must fit the %s margin and side the nav column", where, op.Corner)
			}
		case "band":
			fills := 0
			for _, sg := range op.Segments {
				if sg.Fill() {
					fills++
				}
				if sg.Text != nil {
					if err := checkTemplate(sg.Text); err != nil {
						add("%s: %v", where, err)
					}
				}
			}
			if fills > 1 {
				add("%s: at most one fill segment", where)
			}
		case "strip":
			if op.Pattern != "" && !lib.HasEdge(op.Pattern) {
				add("%s: unknown pattern %q", where, op.Pattern)
			}
		}
	}
	if c.Status == nil {
		add("cell: the status strip with the alert pill is required (6.15)")
	} else {
		used[c.Status.Edge]++
		if c.StatusAlertPill() == nil {
			add("cell: the status strip must include the alert pill (the alert control, 6.15)")
		}
		for i, sg := range c.Status.Segments {
			if sg.Text != nil {
				if err := checkTemplate(sg.Text); err != nil {
					add("cell.status/%d: %v", i, err)
				}
			}
		}
	}
	if used["top"] > c.Margin.Top {
		add("cell frame uses %d top rows but the margin is %d", used["top"], c.Margin.Top)
	}
	if used["bottom"] > c.Margin.Bottom {
		add("cell frame uses %d bottom rows but the margin is %d", used["bottom"], c.Margin.Bottom)
	}
	if k := c.Widgets.Radar.Kind; k != "" && !lib.HasRadar(k) {
		add("cell radar kind %q", k)
	}
	for name, ar := range map[string]map[string]map[string][4]float64{"arrange": c.Arrange, "stacked_arrange": c.StackedArrange} {
		for scr, sl := range ar {
			for k, fr := range sl {
				if fr[0]+fr[2] > 1.0001 || fr[1]+fr[3] > 1.0001 {
					add("cell %s %s/%s leaves the area", name, scr, k)
				}
			}
		}
	}
	if c.Log.Shrink != "" && !strings.Contains(c.Log.Shrink, "LOG") {
		add("cell log labels must contain LOG")
	}
	return out
}

// ComputeOptsFor is textport.ComputeOpts returning only the textport rectangle.
func ComputeOptsFor(w, h float64, l textport.Layout, s textport.State, o textport.Opts) textport.Rect {
	return textport.ComputeOpts(w, h, l, s, o).Textport
}
