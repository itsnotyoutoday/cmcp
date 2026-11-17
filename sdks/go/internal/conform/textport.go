package conform

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/itsnotyoutoday/cmcp/sdks/go/textport"
)

func init() { register("textport.json", runTextport) }

func rectPtr(r *textport.Rect) []float64 {
	if r == nil {
		return nil
	}
	return r[:]
}

func eqF(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func runTextport(root string, raw []byte, rep *Report) {
	var f struct {
		Vectors []struct {
			Name      string
			Area      [2]float64
			Class     string
			Layout    string
			State     string
			MaxCols   int     `json:"max_cols"`
			Cap       float64 `json:"cap"`
			Scale     float64 `json:"scale"`
			MinExtent float64 `json:"min_extent"`
			Textport  []float64
			Panels    []float64
		}
		Bad []struct {
			Name   string
			Area   [2]float64
			Class  string
			Layout string
			State  string
			Cap    float64
			Rect   textport.Rect
		}
		Layouts []struct {
			Name    string
			Setting string
			Class   string
			Width   float64
			Expect  struct {
				Layout string
				Side   *string
			}
		}
		Tween struct {
			Plans []struct {
				Name    string
				Class   string
				Calm    bool
				Reduced bool
				Slow    bool
				Same    bool
				Expect  struct {
					DurationMS int    `json:"duration_ms"`
					Steps      int    `json:"steps"`
					Easing     string `json:"easing"`
				}
			}
			Ease []struct {
				Easing string
				T      float64
				Expect float64
			}
			CellSteps []struct {
				Name     string
				From, To textport.Rect
				Steps    int
				Expect   []textport.Rect
			} `json:"cell_steps"`
			PanelsOpacity []struct {
				Progress   float64
				ToExpanded bool `json:"to_expanded"`
				Expect     float64
			} `json:"panels_opacity"`
		}
		Toggles []struct {
			Name            string
			StartCollapsed  bool   `json:"start_collapsed"`
			TextportDefault string `json:"textport_default"`
			Events          []string
			Expect          []string
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	for _, v := range f.Vectors {
		r := textport.ComputeOpts(v.Area[0], v.Area[1], textport.Layout(v.Layout), textport.State(v.State), textport.Opts{Cell: v.Class == "cell", Cap: v.Cap, Strip: 1})
		ok := r.MinExtent == v.MinExtent && eqF(r.Textport[:], v.Textport) && eqF(rectPtr(r.Panels), v.Panels)
		ok = ok && textport.OKOpts(r.Textport, v.Area[0], v.Area[1], textport.Layout(v.Layout), textport.State(v.State), textport.Opts{Cell: v.Class == "cell", Cap: v.Cap})
		if v.Scale > 0 && v.Class == "gpu" {
			ok = ok && textport.CapUnits(false, v.MaxCols, v.Scale, 16) == v.Cap
		}
		if v.Class == "cell" && v.MaxCols > 0 {
			ok = ok && textport.CapUnits(true, v.MaxCols, 1, 16) == v.Cap
		}
		rep.Check(v.Name, ok, "got %+v panels %v, want textport %v panels %v min %v", r.Textport, rectPtr(r.Panels), v.Textport, v.Panels, v.MinExtent)
	}
	for _, b := range f.Bad {
		got := textport.OKOpts(b.Rect, b.Area[0], b.Area[1], textport.Layout(b.Layout), textport.State(b.State), textport.Opts{Cell: b.Class == "cell", Cap: b.Cap})
		rep.Check("bad:"+b.Name, !got, "illegal rectangle accepted")
	}
	for _, l := range f.Layouts {
		got := textport.ResolveLayout(l.Setting, l.Class == "cell", l.Width)
		side := ""
		if l.Expect.Side != nil {
			side = *l.Expect.Side
		}
		rep.Check("layout:"+l.Name, string(got.Layout) == l.Expect.Layout && got.Side == side, "got %+v", got)
	}
	for _, t := range f.Toggles {
		v := textport.NewViewWith(t.StartCollapsed, textport.State(t.TextportDefault))
		var got []string
		for _, e := range t.Events {
			got = append(got, string(v.Event(e)))
		}
		rep.Check("toggle:"+t.Name, strings.Join(got, ",") == strings.Join(t.Expect, ","), "%s", fmt.Sprint(got, " want ", t.Expect))
	}

	for _, p := range f.Tween.Plans {
		got := textport.PlanTween(p.Class == "cell", p.Calm, p.Reduced, p.Slow, p.Same)
		rep.Check("tween:"+p.Name, got.DurationMS == p.Expect.DurationMS && got.Steps == p.Expect.Steps && got.Easing == p.Expect.Easing, "got %+v", got)
	}
	for _, e := range f.Tween.Ease {
		got := textport.Ease(e.Easing, e.T)
		rep.Check(fmt.Sprintf("ease:%s@%v", e.Easing, e.T), got > e.Expect-1e-9 && got < e.Expect+1e-9, "got %v want %v", got, e.Expect)
	}
	for _, c := range f.Tween.CellSteps {
		got := textport.CellFrames(c.From, c.To, c.Steps)
		ok := len(got) == len(c.Expect)
		for i := 0; ok && i < len(got); i++ {
			ok = got[i] == c.Expect[i]
		}
		rep.Check("cell_steps:"+c.Name, ok, "got %v want %v", got, c.Expect)
	}
	for _, o := range f.Tween.PanelsOpacity {
		got := textport.PanelsOpacity(o.Progress, o.ToExpanded)
		rep.Check(fmt.Sprintf("panels_opacity:%v/%v", o.Progress, o.ToExpanded), got > o.Expect-1e-9 && got < o.Expect+1e-9, "got %v", got)
	}
}
