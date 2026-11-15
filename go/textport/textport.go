// Package textport is the geometry and view state of the text view (spec 6.13.1, "the text comes
// first"): the smallest legal textport rectangle for an available area, layout and state, the check
// that a theme's or renderer's rectangle is legal, and the LOG and screen-off toggle state machine.
// It is shared by every renderer class so both clients compute the same rectangles.
package textport

import "math"

// Layout says where the panels sit relative to the text.
type Layout string

// Layouts.
const (
	Stacked Layout = "stacked" // panels above the text
	Side    Layout = "side"    // panels beside the text
)

// State is a textport state. The player's setting textport_default picks the resting one of
// Compact, Balanced, Large; the LOG toggle moves to Expanded and back; the screen-off toggle gives Off.
type State string

// States.
const (
	Compact  State = "compact"  // the theme's own small size: >= 20% (stacked) / 40% (side), >= 6 rows in cell
	Balanced State = "balanced" // the default: >= 35% of the height (stacked) / 50% of the width (side)
	Large    State = "large"    // >= 50% / 65%
	Expanded State = "expanded" // the LOG toggle: >= 80%
	Off      State = "off"      // the screen-off toggle: the text fills the whole area

	// Default is the pre-textport_default name of Balanced.
	Default = Balanced
)

// Cell floors for a stacked textport: compact at least 6 rows, balanced and large at least 8.
const (
	CellMinRows         = 6
	CellBalancedMinRows = 8
)

// Rect is [x, y, w, h].
type Rect [4]float64

// Fraction is the minimum share of the stacked height / side width the textport must reach.
func Fraction(l Layout, s State) float64 {
	switch s {
	case Compact:
		if l == Side {
			return 0.40
		}
		return 0.20
	case Large:
		if l == Side {
			return 0.65
		}
		return 0.50
	case Expanded:
		return 0.80
	case Off:
		return 1.0
	}
	if l == Side {
		return 0.50
	}
	return 0.35
}

// Opts are the class- and theme-dependent inputs of the geometry.
type Opts struct {
	Cell  bool    // the cell renderer class (row floors)
	Cap   float64 // side layout: the width cap of compact/balanced/large in the area's units (0 = none); see CapUnits
	Side  string  // side layout: "left" (default: text on the left, widgets on the right) or "right" (mirrored)
	Strip float64 // the expanded state's one-line summary strip (default 1)
}

// Port width cap (spec 6.13.1, port.max_cols): default 80 text columns, allowed 60..120.
const (
	MaxColsDefault = 80
	MaxColsMin     = 60
	MaxColsMax     = 120
	GlyphAdvance   = 0.6 // monospace advance as a fraction of the font size
	MonoDefaultPx  = 16
)

// CapUnits is the width cap of a side-layout textport in the area's own units: max_cols cells for the
// cell class; for gpu device pixels from the monospace metrics (max_cols x 0.6 x mono x scale), rounded up.
func CapUnits(cell bool, maxCols int, scale, mono float64) float64 {
	if maxCols <= 0 {
		maxCols = MaxColsDefault
	}
	if cell {
		return float64(maxCols)
	}
	if mono <= 0 {
		mono = MonoDefaultPx
	}
	return math.Ceil(float64(maxCols)*GlyphAdvance*mono*scale - 1e-9)
}

// Wide thresholds of textport_layout auto: the side layout from this many columns / pixels of width.
const (
	WideCols = 120
	WidePx   = 1100
)

// LayoutChoice is the outcome of the textport_layout setting.
type LayoutChoice struct {
	Layout Layout
	Side   string // "left" | "right" for the side layout, "" for stacked
}

// ResolveLayout applies the player setting textport_layout (auto | left | right | stacked, default auto).
// auto: side with the text on the LEFT when the width is at least 120 cells / 1100 px, stacked below;
// left/right force the side layout on that side; stacked forces stacked.
func ResolveLayout(setting string, cell bool, width float64) LayoutChoice {
	switch setting {
	case "stacked":
		return LayoutChoice{Stacked, ""}
	case "left", "right":
		return LayoutChoice{Side, setting}
	}
	min := float64(WidePx)
	if cell {
		min = WideCols
	}
	if width >= min {
		return LayoutChoice{Side, "left"}
	}
	return LayoutChoice{Stacked, ""}
}

func capped(s State) bool { return s == Compact || s == Balanced || s == Large }

// MinExtentOpts is the smallest legal textport extent (height if stacked, width if side), rounded UP to
// whole units. In the cell class a stacked compact textport is at least 6 rows and a balanced/large one
// at least 8. In the side layout compact/balanced/large never exceed Opts.Cap (expanded is not capped):
// the minimum is then min(fraction, cap).
func MinExtentOpts(w, h float64, l Layout, s State, o Opts) float64 {
	dim := h
	if l == Side {
		dim = w
	}
	n := math.Ceil(Fraction(l, s)*dim - 1e-9)
	if o.Cell && l == Stacked {
		floor := 0.0
		switch s {
		case Compact:
			floor = CellMinRows
		case Balanced, Large:
			floor = CellBalancedMinRows
		}
		if n < floor {
			n = floor
		}
		if n > h {
			n = h
		}
	}
	if l == Side && o.Cap > 0 && capped(s) && n > o.Cap {
		n = o.Cap
	}
	return n
}

// MinExtent is MinExtentOpts without a cap.
func MinExtent(w, h float64, l Layout, s State, cell bool) float64 {
	return MinExtentOpts(w, h, l, s, Opts{Cell: cell})
}

// Rects is the reference geometry: the smallest legal textport and the area left for the panels
// (nil when off). Expanded leaves a strip for the panels. A client may use a larger textport, never a
// smaller one, except that in the side layout compact/balanced/large are capped.
type Rects struct {
	Textport  Rect
	Panels    *Rect
	MinExtent float64
}

// ComputeOpts returns the textport and panels rectangles inside an area of w x h (the space available to
// the client's content, EXCLUDING the real input line). Stacked: the textport at the bottom. Side: the text on
// Opts.Side (left by default) and the widget column on the other side; expanded leaves the strip at the far edge.
func ComputeOpts(w, h float64, l Layout, s State, o Opts) Rects {
	n := MinExtentOpts(w, h, l, s, o)
	strip := o.Strip
	if strip <= 0 {
		strip = 1
	}
	if s == Off {
		return Rects{Textport: Rect{0, 0, w, h}, MinExtent: n}
	}
	if l == Side {
		pw := w - n
		if s == Expanded {
			pw = math.Min(strip, w-n)
		}
		if o.Side == "right" {
			p := Rect{0, 0, pw, h}
			return Rects{Textport: Rect{w - n, 0, n, h}, Panels: &p, MinExtent: n}
		}
		p := Rect{n, 0, pw, h}
		if s == Expanded {
			p = Rect{w - pw, 0, pw, h}
		}
		return Rects{Textport: Rect{0, 0, n, h}, Panels: &p, MinExtent: n}
	}
	p := Rect{0, 0, w, h - n}
	if s == Expanded {
		p = Rect{0, 0, w, math.Min(strip, h-n)}
	}
	return Rects{Textport: Rect{0, h - n, w, n}, Panels: &p, MinExtent: n}
}

// Compute is ComputeOpts with the cell flag, no cap, text on the left and the given strip.
func Compute(w, h float64, l Layout, s State, strip float64, cell bool) Rects {
	return ComputeOpts(w, h, l, s, Opts{Cell: cell, Strip: strip})
}

// OKOpts reports whether r lies inside the area, is at least the required extent and, in the side
// layout, not wider than the cap (compact/balanced/large); in the off state it must fill the area.
func OKOpts(r Rect, w, h float64, l Layout, s State, o Opts) bool {
	x, y, rw, rh := r[0], r[1], r[2], r[3]
	if x < 0 || y < 0 || x+rw > w+1e-9 || y+rh > h+1e-9 {
		return false
	}
	if s == Off {
		return x == 0 && y == 0 && rw == w && rh == h
	}
	ext := rh
	if l == Side {
		ext = rw
	}
	if ext < MinExtentOpts(w, h, l, s, o) {
		return false
	}
	if l == Side && o.Cap > 0 && capped(s) && rw > o.Cap {
		return false
	}
	return true
}

// OK is OKOpts without a cap.
func OK(r Rect, w, h float64, l Layout, s State, cell bool) bool {
	return OKOpts(r, w, h, l, s, Opts{Cell: cell})
}

// View is the per-session view state: the player's textport_default setting, the LOG toggle and the
// screen-off toggle. All survive console switches, context pushes and theme changes. Not safe for
// concurrent use.
type View struct {
	resting  State // compact | balanced | large
	expanded bool
	off      bool
	// DataApplied counts data events seen while any state held (the data plane never pauses).
	DataApplied int
}

// NewView returns a view with the balanced resting size; startCollapsed (a player setting) begins with
// the screen off.
func NewView(startCollapsed bool) *View { return &View{resting: Balanced, off: startCollapsed} }

// NewViewWith also sets textport_default (Compact, Balanced or Large; anything else is Balanced).
func NewViewWith(startCollapsed bool, resting State) *View {
	v := NewView(startCollapsed)
	v.SetResting(resting)
	return v
}

// SetResting changes the player's textport_default. It takes effect at rest; while the textport is
// expanded or the screen is off it applies when the view returns to rest.
func (v *View) SetResting(s State) {
	switch s {
	case Compact, Balanced, Large:
		v.resting = s
	default:
		v.resting = Balanced
	}
}

// Event names of the state machine.
const (
	EvLog           = "log_toggle"
	EvScreen        = "screen_toggle"
	EvData          = "data"
	EvConsoleSwitch = "console_switch"
	EvContextPush   = "context_push"
	EvContextPop    = "context_pop"
	EvThemeChange   = "theme_change"
	EvSettingPrefix = "setting:" // "setting:large"
)

// Event applies one event and returns the resulting state. LOG while the screen is off first brings
// the screen back (and does not expand); LOG otherwise toggles between the resting size and expanded.
// "setting:<compact|balanced|large>" changes textport_default. Every other event leaves the state
// alone; unknown events are ignored.
func (v *View) Event(ev string) State {
	switch {
	case ev == EvLog:
		if v.off {
			v.off = false
		} else {
			v.expanded = !v.expanded
		}
	case ev == EvScreen:
		v.off = !v.off
	case ev == EvData:
		v.DataApplied++
	case len(ev) > len(EvSettingPrefix) && ev[:len(EvSettingPrefix)] == EvSettingPrefix:
		v.SetResting(State(ev[len(EvSettingPrefix):]))
	}
	return v.State()
}

// State returns the current state.
func (v *View) State() State {
	switch {
	case v.off:
		return Off
	case v.expanded:
		return Expanded
	}
	return v.resting
}

// ---------------------------------------------------------------------------- the toggle's animation (6.13.1)

// Plan is how the textport rectangle moves between two states.
type Plan struct {
	DurationMS int
	Steps      int    // 0: continuous (gpu); N whole-unit frames (cell); 1: instant
	Easing     string // "inOutCubic" (gpu), "linear" (cell), "none" (instant)
}

// Reference durations and the calm factor.
const (
	GPUDurationMS  = 320 // allowed 250-400
	CellDurationMS = 200 // allowed 150-250
	CellSteps      = 4
	CalmFactor     = 1.5 // never above 2
)

// PlanTween returns the animation plan: gpu eased 320 ms continuous; cell 4 linear whole-unit steps
// over 200 ms; calm mode x1.5; reduced motion, a slow terminal (cell) or no change at all is instant
// (0 ms, 1 step). The final rectangle always equals the target state's rectangle exactly.
func PlanTween(cell, calm, reduced, slow, same bool) Plan {
	if reduced || same || (cell && slow) {
		return Plan{0, 1, "none"}
	}
	f := 1.0
	if calm {
		f = CalmFactor
	}
	if cell {
		return Plan{int(math.Round(CellDurationMS * f)), CellSteps, "linear"}
	}
	return Plan{int(math.Round(GPUDurationMS * f)), 0, "inOutCubic"}
}

// Ease maps progress t (0..1) through an easing: "inOutCubic", "linear"; anything else is t.
func Ease(name string, t float64) float64 {
	switch {
	case t <= 0:
		return 0
	case t >= 1:
		return 1
	}
	switch name {
	case "inOutCubic":
		if t < 0.5 {
			return 4 * t * t * t
		}
		u := -2*t + 2
		return 1 - u*u*u/2
	}
	return t
}

// Lerp is the rectangle at progress p (0..1) between from and to; every value is rounded to whole
// units when whole is true (cell), half up, independently per component.
func Lerp(from, to Rect, p float64, whole bool) Rect {
	var r Rect
	for i := range r {
		v := from[i] + (to[i]-from[i])*p
		if whole {
			v = math.Floor(v + 0.5)
		}
		r[i] = v
	}
	return r
}

// CellFrames returns the cell tween: `steps` whole-cell rectangles from the first step to exactly
// `to` (linear, half-up rounding). Every intermediate rectangle lies between from and to, hence
// inside the area when both do.
func CellFrames(from, to Rect, steps int) []Rect {
	if steps < 1 {
		steps = 1
	}
	out := make([]Rect, steps)
	for k := 1; k <= steps; k++ {
		out[k-1] = Lerp(from, to, float64(k)/float64(steps), true)
	}
	out[steps-1] = to
	return out
}

// PanelsOpacity is the opacity of the other panels during the tween at progress p: they fade out
// while the textport grows to expanded (1 - p) and back in on the way back (p).
func PanelsOpacity(progress float64, toExpanded bool) float64 {
	if toExpanded {
		return 1 - progress
	}
	return progress
}
