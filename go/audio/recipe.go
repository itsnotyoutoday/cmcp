package audio

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
)

// Recipe limits of spec 10.3 (hard ranges; a recipe violating any is rejected whole).
const (
	MaxRecipeBytes = 8 << 10
	MaxVoices      = 8
	MaxDuration    = 10.0
	MaxMapPoints   = 16
)

// Value is a number or {"param", "map", "default"} (spec 9.6).
type Value struct {
	Lit     float64
	Param   string
	Map     [][2]float64
	Default *float64
	IsParam bool
}

// UnmarshalJSON accepts a number or a param object.
func (v *Value) UnmarshalJSON(b []byte) error {
	var f float64
	if err := json.Unmarshal(b, &f); err == nil {
		*v = Value{Lit: f}
		return nil
	}
	var o struct {
		Param   string       `json:"param"`
		Map     [][2]float64 `json:"map"`
		Default *float64     `json:"default"`
	}
	if err := json.Unmarshal(b, &o); err != nil {
		return err
	}
	if o.Param == "" || len(o.Map) < 2 || len(o.Map) > MaxMapPoints {
		return errors.New("audio: bad param value (need param and 2..16 map points)")
	}
	for i := 1; i < len(o.Map); i++ {
		if !(o.Map[i][0] > o.Map[i-1][0]) {
			return errors.New("audio: map x must be strictly increasing")
		}
	}
	*v = Value{Param: o.Param, Map: o.Map, Default: o.Default, IsParam: true}
	return nil
}

// Resolve evaluates the value for the event parameters: a literal, or the piecewise-linear
// interpolation of the named parameter through the points, clamped at both ends; a missing or
// non-numeric parameter gives the default, or the first point's y when there is none.
func (v Value) Resolve(params map[string]any) float64 {
	if !v.IsParam {
		return v.Lit
	}
	x, ok := params[v.Param].(float64)
	if !ok {
		if n, isInt := params[v.Param].(int); isInt {
			x, ok = float64(n), true
		}
	}
	if !ok || math.IsNaN(x) {
		if v.Default != nil {
			return *v.Default
		}
		return v.Map[0][1]
	}
	pts := v.Map
	if x <= pts[0][0] {
		return pts[0][1]
	}
	if x >= pts[len(pts)-1][0] {
		return pts[len(pts)-1][1]
	}
	for i := 1; i < len(pts); i++ {
		x0, y0, x1, y1 := pts[i-1][0], pts[i-1][1], pts[i][0], pts[i][1]
		if x >= x0 && x <= x1 {
			return y0 + (y1-y0)*(x-x0)/(x1-x0)
		}
	}
	return pts[len(pts)-1][1]
}

// Sweep is {start, end?, curve, time?}.
type Sweep struct {
	Start Value   `json:"start"`
	End   *Value  `json:"end,omitempty"`
	Curve string  `json:"curve,omitempty"`
	Time  float64 `json:"time,omitempty"`
}

// Envelope is an ADSR.
type Envelope struct {
	Peak Value   `json:"peak"`
	A    float64 `json:"a"`
	D    float64 `json:"d"`
	S    *Value  `json:"s,omitempty"`
	R    float64 `json:"r"`
}

// Voice is an oscillator or a noise source.
type Voice struct {
	Type   string `json:"type"`
	Wave   string `json:"wave,omitempty"`
	Color  string `json:"color,omitempty"`
	Freq   *Sweep `json:"freq,omitempty"`
	Filter *struct {
		Type   string `json:"type"`
		Cutoff Sweep  `json:"cutoff"`
		Q      *Value `json:"q,omitempty"`
	} `json:"filter,omitempty"`
	Amp         Envelope `json:"amp"`
	DetuneCents *Value   `json:"detune_cents,omitempty"`
	Delay       float64  `json:"delay,omitempty"`
	Pan         *Value   `json:"pan,omitempty"`
	Gain        *Value   `json:"gain,omitempty"`
	LFO         *struct {
		Target string `json:"target"`
		Rate   Value  `json:"rate"`
		Depth  Value  `json:"depth"`
		Wave   string `json:"wave,omitempty"`
	} `json:"lfo,omitempty"`
}

// Vary is the random spread of a recipe.
type Vary struct {
	PitchCents *[2]float64     `json:"pitch_cents,omitempty"`
	TimePct    *[2]float64     `json:"time_pct,omitempty"`
	GainDB     *[2]float64     `json:"gain_db,omitempty"`
	Seed       json.RawMessage `json:"seed,omitempty"` // integer or "event"
}

// RecipeDoc is a parsed synthesis recipe (schemas/sound-recipe.json).
type RecipeDoc struct {
	Format   int     `json:"format"`
	ID       string  `json:"id"`
	Duration float64 `json:"duration"`
	Loop     bool    `json:"loop,omitempty"`
	Voices   []Voice `json:"voices"`
	Master   *struct {
		Gain *Value `json:"gain,omitempty"`
		Pan  *Value `json:"pan,omitempty"`
	} `json:"master,omitempty"`
	Vary *Vary `json:"vary,omitempty"`
}

func finite(f float64) bool { return !math.IsNaN(f) && !math.IsInf(f, 0) }

func checkRange(name string, f, lo, hi float64) error {
	if !finite(f) || f < lo || f > hi {
		return fmt.Errorf("audio: %s %v outside %v..%v", name, f, lo, hi)
	}
	return nil
}

func valueRange(name string, v Value, lo, hi float64) error {
	if !v.IsParam {
		return checkRange(name, v.Lit, lo, hi)
	}
	for _, p := range v.Map {
		if err := checkRange(name, p[1], lo, hi); err != nil {
			return err
		}
	}
	if v.Default != nil {
		return checkRange(name, *v.Default, lo, hi)
	}
	return nil
}

// ParseRecipe decodes a recipe and enforces the hard ranges of spec 10.3 whole-or-nothing:
// at most 8 KiB, 1..8 voices, duration 0.05..10 s, frequency 10..20000 Hz, q 0.1..30, LFO rate
// 0.01..100 Hz, gains <= 1, ADSR times within the duration, finite numbers.
func ParseRecipe(raw []byte) (*RecipeDoc, error) {
	if len(raw) > MaxRecipeBytes {
		return nil, fmt.Errorf("audio: recipe is %d bytes (max %d)", len(raw), MaxRecipeBytes)
	}
	var r RecipeDoc
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	if r.Format != 1 {
		return nil, errors.New("audio: recipe format must be 1")
	}
	if len(r.Voices) < 1 || len(r.Voices) > MaxVoices {
		return nil, errors.New("audio: recipe needs 1..8 voices")
	}
	if err := checkRange("duration", r.Duration, 0.05, MaxDuration); err != nil {
		return nil, err
	}
	for i, v := range r.Voices {
		p := fmt.Sprintf("voice %d ", i)
		if v.Type != "osc" && v.Type != "noise" {
			return nil, errors.New("audio: " + p + "type")
		}
		if v.Freq != nil {
			if err := valueRange(p+"freq.start", v.Freq.Start, 10, 20000); err != nil {
				return nil, err
			}
			if v.Freq.End != nil {
				if err := valueRange(p+"freq.end", *v.Freq.End, 10, 20000); err != nil {
					return nil, err
				}
			}
		}
		if v.Filter != nil {
			if err := valueRange(p+"cutoff", v.Filter.Cutoff.Start, 10, 20000); err != nil {
				return nil, err
			}
			if v.Filter.Cutoff.End != nil {
				if err := valueRange(p+"cutoff.end", *v.Filter.Cutoff.End, 10, 20000); err != nil {
					return nil, err
				}
			}
			if v.Filter.Q != nil {
				if err := valueRange(p+"q", *v.Filter.Q, 0.1, 30); err != nil {
					return nil, err
				}
			}
		}
		if err := valueRange(p+"amp.peak", v.Amp.Peak, 0, 1); err != nil {
			return nil, err
		}
		for n, t := range map[string]float64{"a": v.Amp.A, "d": v.Amp.D, "r": v.Amp.R, "delay": v.Delay} {
			if err := checkRange(p+"amp."+n, t, 0, r.Duration); err != nil {
				return nil, err
			}
		}
		if v.Gain != nil {
			if err := valueRange(p+"gain", *v.Gain, 0, 1); err != nil {
				return nil, err
			}
		}
		if v.LFO != nil {
			if err := valueRange(p+"lfo.rate", v.LFO.Rate, 0.01, 100); err != nil {
				return nil, err
			}
		}
	}
	if r.Master != nil && r.Master.Gain != nil {
		if err := valueRange("master.gain", *r.Master.Gain, 0, 1); err != nil {
			return nil, err
		}
	}
	return &r, nil
}

// Mulberry32 is the deterministic generator of spec 9.6 for `vary`.
type Mulberry32 struct{ state uint32 }

// NewMulberry32 seeds the generator.
func NewMulberry32(seed uint32) *Mulberry32 { return &Mulberry32{seed} }

// Next returns a float in [0,1).
func (m *Mulberry32) Next() float64 {
	m.state += 0x6D2B79F5
	t := m.state
	t = imul(t^(t>>15), t|1)
	t ^= t + imul(t^(t>>7), t|61)
	return float64((t^(t>>14))>>0) / 4294967296.0
}

func imul(a, b uint32) uint32 { return a * b } // 32-bit wrapping multiply == Math.imul on uint32

// Variation is one draw of a recipe's `vary` ranges.
type Variation struct{ PitchCents, TimePct, GainDB float64 }

// DrawVary draws pitch_cents, time_pct, gain_db in that fixed order from mulberry32(seed);
// a missing range draws nothing and gives 0 (spec 9.6).
func DrawVary(v Vary, seed uint32) Variation {
	rnd := NewMulberry32(seed)
	var out Variation
	if v.PitchCents != nil {
		out.PitchCents = v.PitchCents[0] + (v.PitchCents[1]-v.PitchCents[0])*rnd.Next()
	}
	if v.TimePct != nil {
		out.TimePct = v.TimePct[0] + (v.TimePct[1]-v.TimePct[0])*rnd.Next()
	}
	if v.GainDB != nil {
		out.GainDB = v.GainDB[0] + (v.GainDB[1]-v.GainDB[0])*rnd.Next()
	}
	return out
}
