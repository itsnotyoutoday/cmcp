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

// MinExtent is the smallest legal textport extent (height if stacked, width if side), rounded UP to
// whole units (cells or pixels). In the cell class a stacked compact textport is never below 6 rows.
func MinExtent(w, h float64, l Layout, s State, cell bool) float64 {
	dim := h
	if l == Side {
		dim = w
	}
	n := math.Ceil(Fraction(l, s)*dim - 1e-9)
	if cell && l == Stacked {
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
	return n
}

// Rects is the reference geometry: the smallest legal textport and the area left for the panels
// (nil when off). Expanded leaves a strip of `strip` units (the one-line summary) for the panels. A
// client may use a larger textport, never a smaller one.
type Rects struct {
	Textport  Rect
	Panels    *Rect
	MinExtent float64
}

// Compute returns the textport and panels rectangles inside an area of w x h (the space available to
// the client's content, EXCLUDING the real input line). cell selects the cell class rules. The textport
// sits at the bottom (stacked) or the right (side).
func Compute(w, h float64, l Layout, s State, strip float64, cell bool) Rects {
	n := MinExtent(w, h, l, s, cell)
	if s == Off {
		return Rects{Textport: Rect{0, 0, w, h}, MinExtent: n}
	}
	if l == Side {
		p := Rect{0, 0, w - n, h}
		if s == Expanded {
			p = Rect{0, 0, math.Min(strip, w-n), h}
		}
		return Rects{Textport: Rect{w - n, 0, n, h}, Panels: &p, MinExtent: n}
	}
	p := Rect{0, 0, w, h - n}
	if s == Expanded {
		p = Rect{0, 0, w, math.Min(strip, h-n)}
	}
	return Rects{Textport: Rect{0, h - n, w, n}, Panels: &p, MinExtent: n}
}

// OK reports whether r lies inside the area and is at least the required extent; in the off state it
// must fill the area exactly.
func OK(r Rect, w, h float64, l Layout, s State, cell bool) bool {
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
	return ext >= MinExtent(w, h, l, s, cell)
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
