// Package pulse is the red-alert pulse (spec 19.3, 6.17) as pure functions: the deterministic level and phase from
// the time since the current alert level started, and the contrast-floored colour of a pulsing element. It ports
// alert_pulse, pulse_colour and contrast of tools/cmcp_ref.py and passes conformance/alert-pulse.json. It is a
// leaf package so the theme parser and the session can both use it.
package pulse

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Tuning is a theme's alert_pulse field with defaults applied.
type Tuning struct {
	Enabled  bool    `json:"enabled"`
	PeriodMS int     `json:"period_ms"`
	Depth    float64 `json:"depth"`
	Yellow   string  `json:"yellow"` // gentle | off
}

// Default is the tuning of a theme without an alert_pulse field: red alert pulses by default.
func Default() Tuning { return Tuning{Enabled: true, PeriodMS: 1000, Depth: 0.35, Yellow: "gentle"} }

// Ranges of the tuning (schema).
const (
	MinPeriodMS = 400
	MaxPeriodMS = 4000
	MinDepth    = 0.1
	MaxDepth    = 0.8
	// CellMinMS: a terminal repaints coarsely, the cell cadence is never faster than one cycle per second.
	CellMinMS = 1000
	// ContrastFloor is the minimum contrast ratio of a pulsing colour against the background.
	ContrastFloor = 3.0
)

// Validate checks the ranges.
func (t Tuning) Validate() error {
	if t.PeriodMS < MinPeriodMS || t.PeriodMS > MaxPeriodMS {
		return fmt.Errorf("alert_pulse.period_ms %d outside %d..%d", t.PeriodMS, MinPeriodMS, MaxPeriodMS)
	}
	if t.Depth < MinDepth || t.Depth > MaxDepth {
		return fmt.Errorf("alert_pulse.depth %v outside %v..%v", t.Depth, MinDepth, MaxDepth)
	}
	if t.Yellow != "gentle" && t.Yellow != "off" {
		return fmt.Errorf("alert_pulse.yellow %q", t.Yellow)
	}
	return nil
}

// Enabled applies the player setting alert_pulse (theme | on | off; "" is theme): off is steady, on pulses even
// when the theme turned it off (with the theme's tuning), theme follows the theme's own enabled flag.
func Enabled(player string, t Tuning) bool {
	switch player {
	case "off":
		return false
	case "on":
		return true
	}
	return t.Enabled
}

// State is the pulse at one instant. Level 1 is the full alert colour; lower values are dimmer (see Colour).
type State struct {
	Active   bool
	Level    float64
	Phase    string // on | dim
	PeriodMS int    // 0 when not active
}

// Steady is the state when nothing pulses.
var Steady = State{Level: 1, Phase: "on"}

func round4(v float64) float64 { return math.Round(v*1e4) / 1e4 }

// Compute is the pulse for an alert level. tMS is the time since the CURRENT alert level started (it restarts at
// every level change); class is "cell" or "gpu"; mode is the effective recolour mode (full|edge|off).
//
//	period P = period_ms, yellow x2, calm x2; cell: P = max(P, 1000 x calm x yellow factor)
//	depth  D = depth, yellow x0.5 (yellow "off": no yellow pulse)
//	gpu:  level = 1 - D (1 - cos(2 pi t / P)) / 2   (smooth, 1 at t = 0, minimum 1 - D at P/2)
//	cell: on while (t mod P) < P/2 then dim; level 1 on, 1 - D dim
//
// Not active (level 1, steady) for a green alert, recolour mode off, a disabled pulse, and reduced motion.
func Compute(alert string, tMS float64, class string, t Tuning, player string, calm, reduced bool, mode string) State {
	if (alert != "red" && alert != "yellow") || mode == "off" || reduced || !Enabled(player, t) {
		return Steady
	}
	if alert == "yellow" && t.Yellow == "off" {
		return Steady
	}
	yellow, calmF := 1.0, 1.0
	if alert == "yellow" {
		yellow = 2
	}
	if calm {
		calmF = 2
	}
	P := float64(t.PeriodMS) * yellow * calmF
	D := t.Depth
	if alert == "yellow" {
		D *= 0.5
	}
	if tMS < 0 {
		tMS = 0
	}
	if class == "cell" {
		P = math.Max(P, CellMinMS*calmF*yellow)
		on := math.Mod(tMS, P) < P/2
		if on {
			return State{Active: true, Level: 1, Phase: "on", PeriodMS: int(P)}
		}
		return State{Active: true, Level: round4(1 - D), Phase: "dim", PeriodMS: int(P)}
	}
	lv := 1 - D*(1-math.Cos(2*math.Pi*math.Mod(tMS, P)/P))/2
	ph := "dim"
	if lv >= 1-D/2 {
		ph = "on"
	}
	return State{Active: true, Level: round4(lv), Phase: ph, PeriodMS: int(P)}
}

func hexRGB(c string) [3]float64 {
	c = strings.TrimPrefix(c, "#")
	if len(c) == 3 {
		c = string([]byte{c[0], c[0], c[1], c[1], c[2], c[2]})
	}
	var out [3]float64
	for i := 0; i < 3 && len(c) >= 6; i++ {
		v, _ := strconv.ParseUint(c[i*2:i*2+2], 16, 8)
		out[i] = float64(v)
	}
	return out
}

func lum(c string) float64 {
	ch := func(v float64) float64 {
		v /= 255
		if v <= 0.03928 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	r := hexRGB(c)
	return 0.2126*ch(r[0]) + 0.7152*ch(r[1]) + 0.0722*ch(r[2])
}

// Contrast is the WCAG contrast ratio of two #rrggbb colours.
func Contrast(c1, c2 string) float64 {
	a, b := lum(c1), lum(c2)
	if a < b {
		a, b = b, a
	}
	return (a + 0.05) / (b + 0.05)
}

func mix(alert, bg string, lv float64) string {
	a, b := hexRGB(alert), hexRGB(bg)
	var o [3]int
	for i := range o {
		o[i] = int(math.Floor(b[i] + (a[i]-b[i])*lv + 0.5))
	}
	return fmt.Sprintf("#%02x%02x%02x", o[0], o[1], o[2])
}

// Colour is the colour of a pulsing element at level: a blend from the background (level 0) to the alert colour
// (level 1), RAISED until its contrast against the background is at least 3:1, so the dim phase never hides text
// drawn in that colour.
func Colour(alert, bg string, level float64) string {
	lv := level
	for lv < 1 && Contrast(mix(alert, bg, lv), bg) < ContrastFloor {
		lv = round4(lv + 0.01)
	}
	return mix(alert, bg, math.Min(lv, 1))
}
