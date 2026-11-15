// Package ambient is the ship-wide alert ambience (spec 6.17.1, 19.3) as pure functions: what a ship in yellow or
// red alert shows on EVERY screen aboard, not only console screens. It ports ambient_enabled, ambient_look and tint
// of tools/cmcp_ref.py and passes conformance/alert-ambient.json. A leaf package so theme and session share it.
package ambient

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Scopes of the theme's alert_ambient.
const (
	ScopeFrame    = "frame"
	ScopeFrameHue = "frame+hue"
	ScopeOff      = "off"
)

// Tuning is a theme's alert_ambient field with defaults applied.
type Tuning struct {
	Enabled  bool    `json:"enabled"`
	Strength float64 `json:"strength"` // 0.05..0.6
	Scope    string  `json:"scope"`    // frame | frame+hue | off
}

// Default is the tuning of a theme without alert_ambient.
func Default() Tuning { return Tuning{Enabled: true, Strength: 0.3, Scope: ScopeFrame} }

// Validate checks the ranges.
func (t Tuning) Validate() error {
	if t.Strength < 0.05 || t.Strength > 0.6 {
		return fmt.Errorf("alert_ambient.strength %v outside 0.05..0.6", t.Strength)
	}
	switch t.Scope {
	case ScopeFrame, ScopeFrameHue, ScopeOff:
		return nil
	}
	return fmt.Errorf("alert_ambient.scope %q", t.Scope)
}

// Enabled applies the player setting alert_ambient (theme | on | off; "" is theme). on shows it even when the
// theme turned it off (the theme's strength and scope, scope frame if the theme says off).
func Enabled(player string, t Tuning) bool {
	switch player {
	case "off":
		return false
	case "on":
		return true
	}
	return t.Enabled && t.Scope != ScopeOff
}

// Hue is a tint of the frame background toward Colour by Amount.
type Hue struct {
	Colour string
	Amount float64
}

// Look is what the ambience shows: Edge the alert colour of the frame ("" none), Roles the palette roles that take
// the alert colours (the alert pill and the title accent), Hue the optional background tint (nil none).
type Look struct {
	Edge  string
	Roles []string
	Hue   *Hue
}

// YellowEdgeDefault is the edge of a yellow alert when the theme has no yellow set.
const YellowEdgeDefault = "#ffcc33"

// LookFor is the ambience. recolourMode is the effective alert_recolour (full|edge|off); the ambience always draws
// the edge as in edge mode, whatever it says, but a red alert already recoloured by `full` gets no extra hue.
// themeEdge is the theme's red edge colour; yellowR the yellow set's role r ("" when the theme has no yellow set);
// level is the pulse level (1 = full) so the hue breathes with alert_pulse. Green, or ambience off: nothing.
func LookFor(alert string, t Tuning, player, recolourMode, themeEdge, yellowR string, level float64) Look {
	if (alert != "red" && alert != "yellow") || !Enabled(player, t) {
		return Look{}
	}
	edge := themeEdge
	if alert == "yellow" {
		edge = yellowR
		if edge == "" {
			edge = YellowEdgeDefault
		}
	}
	look := Look{Edge: edge, Roles: []string{"r", "x"}}
	scope := t.Scope
	if scope == ScopeOff {
		scope = ScopeFrame
	}
	if scope == ScopeFrameHue && !(recolourMode == "full" && alert == "red") {
		k := 1.0
		if alert == "yellow" {
			k = 0.5
		}
		look.Hue = &Hue{Colour: edge, Amount: math.Round(t.Strength*k*level*1e4) / 1e4}
	}
	return look
}

func hex3(c string) [3]float64 {
	c = strings.TrimPrefix(c, "#")
	if len(c) == 3 {
		c = string([]byte{c[0], c[0], c[1], c[1], c[2], c[2]})
	}
	var o [3]float64
	for i := 0; i < 3 && len(c) >= 6; i++ {
		v, _ := strconv.ParseUint(c[i*2:i*2+2], 16, 8)
		o[i] = float64(v)
	}
	return o
}

// Tint is the frame background tinted toward the alert colour: lerp(bg, colour, amount), rounded half up.
func Tint(bg, colour string, amount float64) string {
	a, b := hex3(bg), hex3(colour)
	var o [3]int
	for i := range o {
		o[i] = int(math.Floor(a[i] + (b[i]-a[i])*amount + 0.5))
	}
	return fmt.Sprintf("#%02x%02x%02x", o[0], o[1], o[2])
}
