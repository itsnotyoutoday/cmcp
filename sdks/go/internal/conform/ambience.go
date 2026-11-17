package conform

import (
	"encoding/json"
	"math"
	"reflect"

	"github.com/itsnotyoutoday/cmcp/sdks/go/ambient"
	"github.com/itsnotyoutoday/cmcp/sdks/go/shake"
)

func init() {
	register("alert-ambient.json", runAmbient)
	register("hit-shake.json", runHitShake)
}

func partialAmbient(raw json.RawMessage) ambient.Tuning {
	t := ambient.Default()
	if len(raw) > 0 && string(raw) != "null" {
		_ = json.Unmarshal(raw, &t)
	}
	return t
}

func partialShake(raw json.RawMessage) shake.Tuning {
	t := shake.Default()
	if len(raw) > 0 && string(raw) != "null" {
		_ = json.Unmarshal(raw, &t)
	}
	return t
}

type lookWant struct {
	Edge  *string
	Roles []string
	Hue   *struct {
		Colour string
		Amount float64
	}
}

func (w lookWant) matches(l ambient.Look) bool {
	if nullStr(w.Edge) != l.Edge || len(w.Roles) != len(l.Roles) || (w.Hue == nil) != (l.Hue == nil) {
		return false
	}
	for i := range w.Roles {
		if w.Roles[i] != l.Roles[i] {
			return false
		}
	}
	return w.Hue == nil || (w.Hue.Colour == l.Hue.Colour && math.Abs(w.Hue.Amount-l.Hue.Amount) < 1e-9)
}

func runAmbient(root string, raw []byte, rep *Report) {
	var f struct {
		Defaults  ambient.Tuning
		EdgeRoles []string `json:"edge_roles"`
		Enabled   []struct {
			Player *string
			Theme  json.RawMessage
			Expect bool
		}
		Cases []struct {
			Name, Alert, Recolour string
			Theme                 json.RawMessage
			Player                *string
			Expect                lookWant
		}
		Pulse []struct {
			Alert  string
			Level  float64
			Expect lookWant
		}
		Tint []struct {
			Bg, Colour string
			Amount     float64
			Expect     string
		}
		ReferenceThemes map[string]ambient.Tuning `json:"reference_themes"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	rep.Check("defaults", f.Defaults == ambient.Default(), "got %+v", ambient.Default())
	for i, e := range f.Enabled {
		rep.Check("enabled:"+itoa(i), ambient.Enabled(nullStr(e.Player), partialAmbient(e.Theme)) == e.Expect, "player %v theme %s", nullStr(e.Player), e.Theme)
	}
	for _, c := range f.Cases {
		got := ambient.LookFor(c.Alert, partialAmbient(c.Theme), nullStr(c.Player), c.Recolour, "#ff7a3a", "", 1)
		rep.Check(c.Name, c.Expect.matches(got), "got %+v", got)
	}
	for i, p := range f.Pulse {
		got := ambient.LookFor(p.Alert, ambient.Tuning{Enabled: true, Strength: 0.3, Scope: "frame+hue"}, "", "edge", "#ff7a3a", "", p.Level)
		rep.Check("pulse:"+itoa(i), p.Expect.matches(got), "got %+v hue %+v", got, got.Hue)
	}
	for _, t := range f.Tint {
		rep.Check("tint:"+t.Expect, ambient.Tint(t.Bg, t.Colour, t.Amount) == t.Expect, "got %s", ambient.Tint(t.Bg, t.Colour, t.Amount))
	}
	for id, want := range f.ReferenceThemes {
		p := refTheme(root, id)
		rep.Check("reference:"+id, p != nil && p.AlertAmbient == want, "got %+v want %+v", p, want)
	}
}

func runHitShake(root string, raw []byte, rep *Report) {
	type sample struct {
		T      float64
		Expect [2]float64
	}
	var f struct {
		Constants struct {
			AmpPx         float64 `json:"amp_px"`
			HullFactor    float64 `json:"hull_factor"`
			AmpMaxPx      float64 `json:"amp_max_px"`
			Hz            float64 `json:"hz"`
			CalmAmp       float64 `json:"calm_amp"`
			OverrideDelta float64 `json:"override_delta"`
			MinStrength   float64 `json:"min_strength"`
			MS            [2]int  `json:"ms"`
			CooldownMS    int     `json:"cooldown_ms"`
			OverrideMinMS int     `json:"override_min_ms"`
			MaxPerS       int     `json:"max_per_s"`
			CellStepMS    int     `json:"cell_step_ms"`
		}
		Strength []struct {
			Data    map[string]any
			HullMax *float64 `json:"hull_max"`
			Expect  float64
		}
		Effective []struct {
			Data    map[string]any
			HullMax *float64 `json:"hull_max"`
			Expect  float64
		}
		Floor []struct {
			Name   string
			Data   map[string]any
			T      float64
			Expect [2]float64
			Params struct {
				Amp   float64
				DurMS int `json:"dur_ms"`
			}
			Cell [][2]int
		}
		Layer []struct {
			Data   map[string]any
			Expect string
		}
		Enabled []struct {
			Player *string
			Theme  json.RawMessage
			Expect bool
		}
		GPU []struct {
			Name     string
			Strength float64
			Layer    string
			Facing   string
			Params   struct {
				Amp   float64
				DurMS int `json:"dur_ms"`
			}
			Samples []sample
		}
		Modifiers []struct {
			Name string
			Args struct {
				Strength float64
				Layer    string
				Facing   string
				Scale    *float64
				Calm     bool
				Reduced  bool
			}
			T      float64
			Expect [2]float64
		}
		Cell []struct {
			Name     string
			Strength float64
			Layer    string
			Facing   string
			Calm     bool
			Reduced  bool
			Expect   [][2]int
		}
		Schedule []struct {
			Name   string
			Hits   []struct{ T, Strength float64 }
			Expect []int
		}
		ReferenceThemes map[string]float64 `json:"reference_themes"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	c := f.Constants
	rep.Check("constants", c.MinStrength == shake.MinStrength && c.AmpPx == shake.AmpPx && c.HullFactor == shake.HullFactor && c.AmpMaxPx == shake.AmpMaxPx && c.MS == [2]int{shake.MinMS, shake.MaxMS} &&
		c.Hz == shake.Hz && c.CalmAmp == shake.CalmAmp && c.CooldownMS == shake.CooldownMS && c.OverrideDelta == shake.OverrideDelta &&
		c.OverrideMinMS == shake.OverrideMinMS && c.MaxPerS == shake.MaxPerSecond && c.CellStepMS == shake.CellStepMS, "%+v", c)
	for i, s := range f.Strength {
		hm := 0.0
		if s.HullMax != nil {
			hm = *s.HullMax
		}
		got := shake.RawStrength(s.Data, hm)
		rep.Check("strength:"+itoa(i), math.Abs(got-s.Expect) < 1e-9, "got %v want %v", got, s.Expect)
	}
	for i, e := range f.Effective {
		hm := 0.0
		if e.HullMax != nil {
			hm = *e.HullMax
		}
		got := shake.Strength(e.Data, hm)
		rep.Check("effective:"+itoa(i), math.Abs(got-e.Expect) < 1e-9, "got %v want %v", got, e.Expect)
	}
	for _, fl := range f.Floor {
		st, layer := shake.Strength(fl.Data, 0), shake.Layer(fl.Data)
		facing, _ := fl.Data["facing"].(string)
		p := shake.ParamsFor(st, layer, 1, false)
		off := shake.Offset(fl.T, st, layer, facing, 1, false, false)
		cell := shake.CellSteps(st, layer, facing, false, false)
		rep.Check("floor:"+fl.Name, p.Amp == fl.Params.Amp && p.DurMS == fl.Params.DurMS && off == fl.Expect && reflect.DeepEqual(cell, fl.Cell),
			"params %+v offset %v cell %v", p, off, cell)
	}
	for i, l := range f.Layer {
		rep.Check("layer:"+itoa(i), shake.Layer(l.Data) == l.Expect, "got %s", shake.Layer(l.Data))
	}
	for i, e := range f.Enabled {
		rep.Check("enabled:"+itoa(i), shake.Enabled(nullStr(e.Player), partialShake(e.Theme)) == e.Expect, "player %v", nullStr(e.Player))
	}
	for _, g := range f.GPU {
		p := shake.ParamsFor(g.Strength, g.Layer, 1, false)
		ok := p.Amp == g.Params.Amp && p.DurMS == g.Params.DurMS
		detail := ""
		for _, s := range g.Samples {
			got := shake.Offset(s.T, g.Strength, g.Layer, g.Facing, 1, false, false)
			if got != s.Expect && ok {
				ok, detail = false, "t="+itoa(int(s.T))+": got "+jsonStr(got)+" want "+jsonStr(s.Expect)
			}
		}
		rep.Check("gpu:"+g.Name, ok, "params %+v want %+v %s", p, g.Params, detail)
	}
	for _, m := range f.Modifiers {
		a := m.Args
		scale := 1.0
		if a.Scale != nil {
			scale = *a.Scale
		}
		got := shake.Offset(m.T, a.Strength, a.Layer, a.Facing, scale, a.Calm, a.Reduced)
		rep.Check("modifier:"+m.Name, got == m.Expect, "got %v want %v", got, m.Expect)
	}
	for _, c := range f.Cell {
		got := shake.CellSteps(c.Strength, c.Layer, c.Facing, c.Calm, c.Reduced)
		rep.Check("cell:"+c.Name, reflect.DeepEqual(got, c.Expect) || (len(got) == 0 && len(c.Expect) == 0), "got %v want %v", got, c.Expect)
	}
	for _, s := range f.Schedule {
		var hits []shake.Hit
		for _, h := range s.Hits {
			hits = append(hits, shake.Hit{T: h.T, Strength: h.Strength})
		}
		got := shake.Schedule(hits)
		rep.Check("schedule:"+s.Name, reflect.DeepEqual(got, s.Expect), "got %v want %v", got, s.Expect)
	}
	for id, want := range f.ReferenceThemes {
		p := refTheme(root, id)
		rep.Check("reference:"+id, p != nil && p.HitShake.Scale == want, "scale %v want %v", p != nil, want)
	}
}
