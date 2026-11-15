// Package shake is the hit shake (spec 6.18) as pure functions and a small rate-limiter state: hit strength and
// layer, the deterministic gpu offset, the cell step schedule and the rapid-fire limiter. It ports hit_strength,
// hit_layer, shake_enabled, shake_params, shake_offset, cell_shake and shake_schedule of tools/cmcp_ref.py and
// passes conformance/hit-shake.json.
package shake

import (
	"fmt"
	"math"
)

// Tuning is a theme's hit_shake field with defaults applied.
type Tuning struct {
	Enabled bool    `json:"enabled"`
	Scale   float64 `json:"scale"` // 0.25..2
}

// Default is the tuning of a theme without hit_shake.
func Default() Tuning { return Tuning{Enabled: true, Scale: 1} }

// Validate checks the range.
func (t Tuning) Validate() error {
	if t.Scale < 0.25 || t.Scale > 2 {
		return fmt.Errorf("hit_shake.scale %v outside 0.25..2", t.Scale)
	}
	return nil
}

// Constants of 6.18.
const (
	AmpPx         = 12.0
	HullFactor    = 1.8
	AmpMaxPx      = 36.0
	MinMS         = 150
	MaxMS         = 500
	Hz            = 18.0
	CalmAmp       = 0.5
	CooldownMS    = 300
	OverrideDelta = 0.25
	OverrideMinMS = 100
	MaxPerSecond  = 3
	CellStepMS    = 100
	// MinStrength is the floor of the strength the shake USES for any hit on self: live shield hits often arrive
	// with strength 0, which would not shake at all.
	MinStrength = 0.4
	layerHull   = "hull"
	layerShield = "shield"
)

// Enabled applies the player setting hit_shake (theme | on | off; "" is theme).
func Enabled(player string, t Tuning) bool {
	switch player {
	case "off":
		return false
	case "on":
		return true
	}
	return t.Enabled
}

// Strength is the strength the shake USES: max(RawStrength, MinStrength). A shield hit with strength 0 and any hull
// hit shake at least as a 0.4 hit (gpu amp >= 4.8 px shield / 8.64 px hull, duration >= 262 / 290 ms, cell steps 3
// shield / 4 hull).
func Strength(data map[string]any, hullMax float64) float64 {
	return math.Max(RawStrength(data, hullMax), MinStrength)
}

// RawStrength is the normalised strength 0..1 of a `hit` event as the game sent it: data.strength, else damage / (10% of hullMax, or
// 1000 when unknown, hullMax <= 0), else 0.5.
func RawStrength(data map[string]any, hullMax float64) float64 {
	if v, ok := num(data["strength"]); ok {
		return math.Min(1, math.Max(0, v))
	}
	if v, ok := num(data["damage"]); ok {
		ref := 1000.0
		if hullMax > 0 {
			ref = 0.1 * hullMax
		}
		return round(math.Min(1, math.Max(0, v/ref)), 4)
	}
	return 0.5
}

// Layer is "shield" when data.shield is true, else "hull".
func Layer(data map[string]any) string {
	if b, _ := data["shield"].(bool); b {
		return layerShield
	}
	return layerHull
}

func num(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	}
	return 0, false
}

func round(v float64, n int) float64 { p := math.Pow10(n); return math.Round(v*p) / p }

// Params are the amplitude (scene px) and duration of a gpu shake.
type Params struct {
	Amp   float64
	DurMS int
}

// ParamsFor: amp = 12 x strength x (1.8 hull | 1 shield) x scale, x0.5 calm, capped at 36; duration
// 150 + 350 x strength x (1 hull | 0.8 shield), within 150..500 ms.
func ParamsFor(strength float64, layer string, scale float64, calm bool) Params {
	amp := AmpPx * strength * scale
	if layer == layerHull {
		amp *= HullFactor
	}
	if calm {
		amp *= CalmAmp
	}
	k := 0.8
	if layer == layerHull {
		k = 1
	}
	dur := MinMS + (MaxMS-MinMS)*strength*k
	return Params{Amp: round(math.Min(amp, AmpMaxPx), 2), DurMS: int(math.RoundToEven(math.Min(math.Max(dur, MinMS), MaxMS)))}
}

// Bias is the unit shove of a facing (x right, y down): port +x, starboard -x, fore/dorsal +y, aft/ventral -y;
// an unknown facing shoves like fore.
func Bias(facing string) (int, int) {
	switch facing {
	case "port":
		return 1, 0
	case "starboard":
		return -1, 0
	case "aft", "ventral":
		return 0, -1
	}
	return 0, 1
}

// Offset is the gpu shake offset [dx, dy] in scene px at tMS after the hit, deterministic:
// env = (1 - t/T)^2, phi = 2 pi 18 Hz t, offset = A env (b cos(phi) + 0.35 perp(b) sin(1.7 phi)), rounded to
// 0.1 px. Reduced motion: no shake.
func Offset(tMS float64, strength float64, layer, facing string, scale float64, calm, reduced bool) [2]float64 {
	if reduced {
		return [2]float64{}
	}
	p := ParamsFor(strength, layer, scale, calm)
	T := float64(p.DurMS)
	if tMS < 0 || tMS >= T {
		return [2]float64{}
	}
	env := math.Pow(1-tMS/T, 2)
	phi := 2 * math.Pi * Hz * tMS / 1000
	bx, by := Bias(facing)
	px, py := float64(-by), float64(bx)
	f1, f2 := math.Cos(phi), 0.35*math.Sin(1.7*phi)
	r := func(v float64) float64 { return math.RoundToEven(v*10)/10 + 0 }
	return [2]float64{r(p.Amp * env * (float64(bx)*f1 + px*f2)), r(p.Amp * env * (float64(by)*f1 + py*f2))}
}

// CellSteps is the cell shake: the frame and widgets (never the textport or the input line) jitter by one cell
// along the hit's axis for 2 + round(2 x strength) (+1 hull) steps within 2..4 (calm 2), each CellStepMS long,
// alternating +b, -b, then rest. Empty under reduced motion.
func CellSteps(strength float64, layer, facing string, calm, reduced bool) [][2]int {
	if reduced {
		return nil
	}
	n := 2
	if !calm {
		n = 2 + int(math.Floor(2*strength+0.5))
		if layer == layerHull {
			n++
		}
		if n < 2 {
			n = 2
		}
		if n > 4 {
			n = 4
		}
	}
	bx, by := Bias(facing)
	out := make([][2]int, n)
	for i := range out {
		s := 1
		if i%2 == 1 {
			s = -1
		}
		out[i] = [2]int{bx * s, by * s}
	}
	return out
}

// Hit is a hit for the limiter: time in ms and strength.
type Hit struct {
	T        float64
	Strength float64
}

// Limiter is the rapid-fire limiter: a new shake starts at most every 300 ms unless it is 0.25 stronger than the
// last started one (then after 100 ms), and never more than 3 starts in any 1000 ms.
type Limiter struct {
	started []Hit
	last    *Hit
}

// Admit reports whether the hit starts a shake.
func (l *Limiter) Admit(h Hit) bool {
	recent := 0
	for _, s := range l.started {
		if h.T-s.T < 1000 {
			recent++
		}
	}
	if recent >= MaxPerSecond {
		return false
	}
	ok := true
	if l.last != nil {
		dt := h.T - l.last.T
		ok = dt >= CooldownMS || (h.Strength >= l.last.Strength+OverrideDelta && dt >= OverrideMinMS)
	}
	if ok {
		l.started = append(l.started, h)
		hh := h
		l.last = &hh
		// forget starts older than the window to keep the state small
		keep := l.started[:0]
		for _, s := range l.started {
			if h.T-s.T < 1000 {
				keep = append(keep, s)
			}
		}
		l.started = keep
	}
	return ok
}

// Schedule returns the indices of the hits that start a shake.
func Schedule(hits []Hit) []int {
	var l Limiter
	var out []int
	for i, h := range hits {
		if l.Admit(h) {
			out = append(out, i)
		}
	}
	return out
}
