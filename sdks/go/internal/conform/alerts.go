package conform

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"

	"github.com/itsnotyoutoday/cmcp/sdks/go/pulse"
	"github.com/itsnotyoutoday/cmcp/sdks/go/theme"
)

func init() {
	register("alert-pulse.json", runAlertPulse)
	register("recolour.json", runRecolour)
}

// partialPulse decodes a theme_pulse object (possibly partial or null) onto the defaults.
func partialPulse(raw json.RawMessage) pulse.Tuning {
	t := pulse.Default()
	if len(raw) > 0 && string(raw) != "null" {
		_ = json.Unmarshal(raw, &t)
	}
	return t
}

func nullStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

type pulseWant struct {
	Active   bool
	Level    float64
	Phase    string
	PeriodMS *int `json:"period_ms"`
}

func (w pulseWant) matches(s pulse.State) bool {
	per := 0
	if w.PeriodMS != nil {
		per = *w.PeriodMS
	}
	return s.Active == w.Active && math.Abs(s.Level-w.Level) < 1e-9 && s.Phase == w.Phase && s.PeriodMS == per
}

func runAlertPulse(root string, raw []byte, rep *Report) {
	var f struct {
		Default pulse.Tuning
		Range   map[string][2]float64
		Roles   []string
		CellMin int     `json:"cell_min_ms"`
		Floor   float64 `json:"contrast_floor"`
		Enabled []struct {
			Player *string
			Theme  json.RawMessage
			Expect bool
		}
		CellBoundaries []struct {
			T      float64
			Expect string
		} `json:"cell_boundaries"`
		Cases []struct {
			Name       string
			Cls, Alert string
			Calm       bool
			ThemePulse json.RawMessage `json:"theme_pulse"`
			Player     *string
			Samples    []struct {
				T      float64
				Expect pulseWant
			}
		}
		Steady []struct {
			Name string
			Args struct {
				Alert, Cls string
				ThemePulse json.RawMessage `json:"theme_pulse"`
				Player     *string
				Calm       bool
				Reduced    bool
				Mode       string
			}
			T      float64
			Expect pulseWant
		}
		Colours []struct {
			Alert, Bg string
			Level     float64
			Expect    string
			Contrast  float64
		}
		ReferenceThemes map[string]pulse.Tuning `json:"reference_themes"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	rep.Check("defaults", f.Default == pulse.Default() && f.CellMin == pulse.CellMinMS && f.Floor == pulse.ContrastFloor &&
		f.Range["period_ms"] == [2]float64{pulse.MinPeriodMS, pulse.MaxPeriodMS} && f.Range["depth"] == [2]float64{pulse.MinDepth, pulse.MaxDepth}, "constants differ")
	for i, e := range f.Enabled {
		rep.Check("enabled:"+string(rune('a'+i)), pulse.Enabled(nullStr(e.Player), partialPulse(e.Theme)) == e.Expect, "player %v theme %s", nullStr(e.Player), e.Theme)
	}
	for _, b := range f.CellBoundaries {
		s := pulse.Compute("red", b.T, "cell", pulse.Default(), "", false, false, "full")
		rep.Check("cell-boundary:"+itoa(int(b.T)), s.Phase == b.Expect, "got %+v", s)
	}
	for _, c := range f.Cases {
		ok, detail := true, ""
		for _, s := range c.Samples {
			got := pulse.Compute(c.Alert, s.T, c.Cls, partialPulse(c.ThemePulse), nullStr(c.Player), c.Calm, false, "full")
			if !s.Expect.matches(got) && ok {
				ok, detail = false, "t="+itoa(int(s.T))+": got "+jsonStr(got)
			}
		}
		rep.Check(c.Name, ok, "%s", detail)
	}
	for _, s := range f.Steady {
		a := s.Args
		got := pulse.Compute(a.Alert, s.T, a.Cls, partialPulse(a.ThemePulse), nullStr(a.Player), a.Calm, a.Reduced, a.Mode)
		rep.Check("steady:"+s.Name, s.Expect.matches(got), "got %+v", got)
	}
	for _, c := range f.Colours {
		got := pulse.Colour(c.Alert, c.Bg, c.Level)
		ratio := math.Round(pulse.Contrast(got, c.Bg)*100) / 100
		rep.Check("colour:"+c.Alert+"@"+jsonStr(c.Level), got == c.Expect && math.Abs(ratio-c.Contrast) < 0.011, "got %s (%.2f) want %s (%.2f)", got, ratio, c.Expect, c.Contrast)
	}
	for id, want := range f.ReferenceThemes {
		p := refTheme(root, id)
		rep.Check("reference:"+id, p != nil && p.AlertPulse == want, "theme tuning %+v want %+v", pulseOf(p), want)
	}
}

func pulseOf(p *theme.Pack) any {
	if p == nil {
		return nil
	}
	return p.AlertPulse
}

func jsonStr(v any) string { b, _ := json.Marshal(v); return string(b) }

func itoa(n int) string { return strings.TrimSpace(jsonStr(n)) }

func runRecolour(root string, raw []byte, rep *Report) {
	var f struct {
		Normal, Red, Yellow map[string]string
		ThemeEdge           string   `json:"theme_edge"`
		EdgeRoles           []string `json:"edge_roles"`
		Effective           []struct {
			Player *string
			Theme  string
			Expect string
		}
		Palettes []struct {
			Name, Mode, Alert string
			Yellow            bool
			Expect            map[string]string
			Edge              *string
		}
		Plans []struct {
			Name, Alert, Mode string
			Calm, Reduced     bool
			Pulse             bool
			Expect            struct {
				Set    string
				Roles  any
				EaseMS int `json:"ease_ms"`
				Pulse  bool
			}
		}
		ReferenceThemes map[string]string `json:"reference_themes"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	rep.Check("edge roles", reflect.DeepEqual(f.EdgeRoles, theme.EdgeRoles), "got %v", theme.EdgeRoles)
	for i, e := range f.Effective {
		rep.Check("effective:"+itoa(i), theme.EffectiveRecolour(nullStr(e.Player), e.Theme) == e.Expect, "player %v theme %s", nullStr(e.Player), e.Theme)
	}
	for _, p := range f.Palettes {
		var y map[string]string
		if p.Yellow {
			y = f.Yellow
		}
		got := theme.AlertPalette(f.Normal, f.Red, p.Mode, p.Alert, y)
		edge := theme.AlertEdgeColour(f.ThemeEdge, p.Mode, p.Alert, y)
		wantEdge := nullStr(p.Edge)
		rep.Check("palette:"+p.Name+"/"+p.Mode+"/"+p.Alert, reflect.DeepEqual(got, p.Expect) && edge == wantEdge, "got %v edge %q; want %v edge %q", got, edge, p.Expect, wantEdge)
	}
	for _, pl := range f.Plans {
		got := theme.AlertPlan(pl.Alert, pl.Mode, pl.Calm, pl.Reduced, 800, pl.Pulse)
		roles := "[]"
		switch {
		case got.AllRol:
			roles = `"all"`
		case len(got.Roles) > 0:
			roles = jsonStr(got.Roles)
		}
		want := jsonStr(pl.Expect.Roles)
		rep.Check("plan:"+pl.Name, got.Set == pl.Expect.Set && roles == want && got.EaseMS == pl.Expect.EaseMS && got.Pulse == pl.Expect.Pulse,
			"got %+v want %+v", got, pl.Expect)
	}
	for id, want := range f.ReferenceThemes {
		p := refTheme(root, id)
		rep.Check("reference:"+id, p != nil && p.AlertRecolour == want, "mode %v want %s", p != nil && p.AlertRecolour != "", want)
	}
}

// refTheme is the built-in theme of the id, else the example theme file (frontier is not embedded).
func refTheme(root, id string) *theme.Pack {
	if p := theme.Builtin(id); p != nil {
		return p
	}
	p, err := theme.Parse(readRel(root, "examples/themes/"+id+".json"))
	if err != nil {
		return nil
	}
	return p
}
