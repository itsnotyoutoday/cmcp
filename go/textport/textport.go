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

// State is the view state.
type State string

// States.
const (
	Default  State = "default"  // compact: the textport has at least 45% (stacked, of the height) or 60% (side, of the width)
	Expanded State = "expanded" // the LOG toggle: at least 80%, panels shrink to a one-line strip
	Off      State = "off"      // the screen-off toggle: the text fills the whole area
)

// Rect is [x, y, w, h].
type Rect [4]float64

// Fraction is the minimum share of the stacked height / side width the textport must reach.
func Fraction(l Layout, s State) float64 {
	switch s {
	case Expanded:
		return 0.80
	case Off:
		return 1.0
	}
	if l == Side {
		return 0.60
	}
	return 0.45
}

// MinExtent is the smallest legal textport extent (height if stacked, width if side), rounded UP to
// whole units (cells or pixels).
func MinExtent(w, h float64, l Layout, s State) float64 {
	dim := h
	if l == Side {
		dim = w
	}
	return math.Ceil(Fraction(l, s)*dim - 1e-9)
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
// the client's content, EXCLUDING the real input line). The textport sits at the bottom (stacked) or
// the right (side).
func Compute(w, h float64, l Layout, s State, strip float64) Rects {
	n := MinExtent(w, h, l, s)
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
func OK(r Rect, w, h float64, l Layout, s State) bool {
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
	return ext >= MinExtent(w, h, l, s)
}

// View is the per-session view state: the LOG toggle and the screen-off toggle. Both survive console
// switches, context pushes and theme changes. Not safe for concurrent use.
type View struct {
	expanded bool
	off      bool
	// DataApplied counts data events seen while any state held (the data plane never pauses).
	DataApplied int
}

// NewView returns a view; startCollapsed (a player setting) begins with the screen off.
func NewView(startCollapsed bool) *View { return &View{off: startCollapsed} }

// Event names of the state machine.
const (
	EvLog           = "log_toggle"
	EvScreen        = "screen_toggle"
	EvData          = "data"
	EvConsoleSwitch = "console_switch"
	EvContextPush   = "context_push"
	EvContextPop    = "context_pop"
	EvThemeChange   = "theme_change"
)

// Event applies one event and returns the resulting state. LOG while the screen is off first brings
// the screen back (and does not expand); every other event leaves the state alone. Unknown events
// are ignored.
func (v *View) Event(ev string) State {
	switch ev {
	case EvLog:
		if v.off {
			v.off = false
		} else {
			v.expanded = !v.expanded
		}
	case EvScreen:
		v.off = !v.off
	case EvData:
		v.DataApplied++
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
	return Default
}
