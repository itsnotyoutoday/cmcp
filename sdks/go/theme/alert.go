package theme

import (
	"encoding/json"

	"github.com/itsnotyoutoday/cmcp/sdks/go/ambient"
	"github.com/itsnotyoutoday/cmcp/sdks/go/pulse"
	"github.com/itsnotyoutoday/cmcp/sdks/go/shake"
)

// Pulse is a theme's alert_pulse tuning (19.3) with defaults applied; see package pulse.
type Pulse = pulse.Tuning

// DefaultPulse is the tuning of a theme without alert_pulse.
func DefaultPulse() Pulse { return pulse.Default() }

// AlertPulse computes the pulse; see pulse.Compute.
func AlertPulse(alert string, tMS float64, class string, t Pulse, player string, calm, reduced bool, mode string) pulse.State {
	return pulse.Compute(alert, tMS, class, t, player, calm, reduced, mode)
}

// PulseColour is the colour of a pulsing element at level, raised to a 3:1 contrast against the background.
func PulseColour(alertHex, bgHex string, level float64) string {
	return pulse.Colour(alertHex, bgHex, level)
}

func parsePulse(raw any) (Pulse, error) {
	p := DefaultPulse()
	if raw == nil {
		return p, nil
	}
	b, _ := json.Marshal(raw)
	if err := json.Unmarshal(b, &p); err != nil {
		return p, err
	}
	return p, p.Validate()
}

// Recolour modes (19.3).
const (
	RecolourFull = "full"
	RecolourEdge = "edge"
	RecolourOff  = "off"
)

// EdgeRoles are the palette roles an edge-style recolour swaps: the alert pill (r) and the title accent (x).
var EdgeRoles = []string{"r", "x"}

// YellowEdgeDefault is the alert edge colour of a yellow alert when the theme has no yellow set.
const YellowEdgeDefault = "#ffcc33"

// EffectiveRecolour applies the player setting alert_recolour (theme | full | edge | off; "" is theme) to the
// theme's field (default full).
func EffectiveRecolour(player, themeField string) string {
	if themeField == "" {
		themeField = RecolourFull
	}
	if player == "" || player == "theme" {
		return themeField
	}
	return player
}

// AlertPalette is the palette in effect for an alert level: green or mode off, the normal set; red with full, the
// whole red set; red with edge, normal with only the EdgeRoles from the red set; yellow is edge-style in every
// theme, taking the theme's yellow set when it has one (yellow non-nil), else the red set.
func AlertPalette(normal, red map[string]string, mode, alert string, yellow map[string]string) map[string]string {
	out := map[string]string{}
	copyOf := func(m map[string]string) map[string]string {
		o := map[string]string{}
		for k, v := range m {
			o[k] = v
		}
		return o
	}
	if (alert != "red" && alert != "yellow") || mode == RecolourOff {
		return copyOf(normal)
	}
	if alert == "red" && mode == RecolourFull {
		return copyOf(red)
	}
	src := red
	if alert == "yellow" && yellow != nil {
		src = yellow
	}
	out = copyOf(normal)
	for _, r := range EdgeRoles {
		out[r] = src[r]
	}
	return out
}

// AlertEdgeColour is the colour of the alert edge (frame, port border), "" when it is not drawn: never in mode
// off or on green; yellow uses the yellow set's role r (else YellowEdgeDefault); red the theme's edge colour.
func AlertEdgeColour(themeEdge, mode, alert string, yellow map[string]string) string {
	if mode == RecolourOff || (alert != "red" && alert != "yellow") {
		return ""
	}
	if alert == "yellow" {
		if yellow != nil && yellow["r"] != "" {
			return yellow["r"]
		}
		return YellowEdgeDefault
	}
	return themeEdge
}

// AlertPlanResult says how the recolour is applied.
type AlertPlanResult struct {
	Set    string
	Roles  []string // nil with Set != normal means all roles ("all" in the vectors)
	AllRol bool
	EaseMS int
	Pulse  bool
}

// AlertPlan is how the recolour is applied: the palette set, the roles that change, the easing time (alertMS;
// calm x2.5; reduced motion instant) and whether the pulse runs (red or yellow, recolour not off, not reduced
// motion, pulse enabled).
func AlertPlan(alert, mode string, calm, reduced bool, alertMS int, pulseOn bool) AlertPlanResult {
	_, ease := Recolour(alert, true, calm, reduced, alertMS)
	if mode == RecolourOff || (alert != "red" && alert != "yellow") {
		return AlertPlanResult{Set: "normal", EaseMS: ease}
	}
	run := pulseOn && !reduced
	if alert == "red" && mode == RecolourFull {
		return AlertPlanResult{Set: "red", AllRol: true, EaseMS: ease, Pulse: run}
	}
	set := "red"
	if alert == "yellow" {
		set = "yellow"
	}
	return AlertPlanResult{Set: set, Roles: EdgeRoles, EaseMS: ease, Pulse: run}
}

// Ambient is a theme's alert_ambient tuning and HitShake its hit_shake tuning, defaults applied.
type (
	Ambient  = ambient.Tuning
	HitShake = shake.Tuning
)

func parseInto[T interface{ Validate() error }](def T, raw any) (T, error) {
	if raw == nil {
		return def, nil
	}
	b, _ := json.Marshal(raw)
	if err := json.Unmarshal(b, &def); err != nil {
		return def, err
	}
	return def, def.Validate()
}
