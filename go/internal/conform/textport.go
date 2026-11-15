package conform

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/itsnotyoutoday/cmcp/textport"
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
			Layout    string
			State     string
			MinExtent float64 `json:"min_extent"`
			Textport  []float64
			Panels    []float64
		}
		Bad []struct {
			Name   string
			Area   [2]float64
			Layout string
			State  string
			Rect   textport.Rect
		}
		Toggles []struct {
			Name           string
			StartCollapsed bool `json:"start_collapsed"`
			Events         []string
			Expect         []string
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	for _, v := range f.Vectors {
		r := textport.Compute(v.Area[0], v.Area[1], textport.Layout(v.Layout), textport.State(v.State), 1)
		ok := r.MinExtent == v.MinExtent && eqF(r.Textport[:], v.Textport) && eqF(rectPtr(r.Panels), v.Panels)
		ok = ok && textport.OK(r.Textport, v.Area[0], v.Area[1], textport.Layout(v.Layout), textport.State(v.State))
		rep.Check(v.Name, ok, "got %+v panels %v, want textport %v panels %v min %v", r.Textport, rectPtr(r.Panels), v.Textport, v.Panels, v.MinExtent)
	}
	for _, b := range f.Bad {
		got := textport.OK(b.Rect, b.Area[0], b.Area[1], textport.Layout(b.Layout), textport.State(b.State))
		rep.Check("bad:"+b.Name, !got, "illegal rectangle accepted")
	}
	for _, t := range f.Toggles {
		v := textport.NewView(t.StartCollapsed)
		var got []string
		for _, e := range t.Events {
			got = append(got, string(v.Event(e)))
		}
		rep.Check("toggle:"+t.Name, strings.Join(got, ",") == strings.Join(t.Expect, ","), "%s", fmt.Sprint(got, " want ", t.Expect))
	}
}
