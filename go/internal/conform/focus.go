package conform

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/itsnotyoutoday/cmcp/focus"
)

func init() {
	register("focus.json", runFocus)
	register("mnemonics.json", runMnemonics)
}

func runFocus(root string, raw []byte, rep *Report) {
	var f struct {
		Panels []struct {
			ID     string `json:"id"`
			Kind   string `json:"kind"`
			HoldMS int    `json:"hold_ms"`
		}
		Mnemonics map[string]string
		Scenarios []struct {
			Name     string
			FocusKey string `json:"focus_key"`
			Steps    []struct {
				Key       string
				LineEmpty *bool `json:"line_empty"`
				Expect    []string
			}
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	var panels []focus.Panel
	for _, p := range f.Panels {
		k := focus.Kind(p.Kind)
		switch p.Kind {
		case "list", "table":
			k = focus.List
		}
		panels = append(panels, focus.Panel{ID: p.ID, Kind: k, HoldMS: p.HoldMS})
	}
	for _, sc := range f.Scenarios {
		m := focus.New(panels, f.Mnemonics, sc.FocusKey)
		now := time.Unix(1_000_000, 0)
		ok, detail := true, ""
		for i, st := range sc.Steps {
			empty := st.LineEmpty == nil || *st.LineEmpty
			got := m.Key(st.Key, empty, now)
			now = now.Add(100 * time.Millisecond)
			if strings.Join(got, ",") != strings.Join(st.Expect, ",") {
				ok, detail = false, fmt.Sprintf("step %d key %q: %v, want %v", i+1, st.Key, got, st.Expect)
				break
			}
		}
		rep.Check(sc.Name, ok, "%s", detail)
	}
}

func runMnemonics(root string, raw []byte, rep *Report) {
	var f struct {
		Vectors []struct {
			Name     string
			Controls []focus.Control                  `json:"-"`
			Raw      []struct{ ID, Text, Key string } `json:"controls"`
			Reserved []string
			Expect   map[string]*string
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	for _, v := range f.Vectors {
		var cs []focus.Control
		for _, c := range v.Raw {
			cs = append(cs, focus.Control{ID: c.ID, Text: c.Text, Key: c.Key})
		}
		got := focus.AssignMnemonics(cs, v.Reserved)
		ok := true
		for id, want := range v.Expect {
			g, has := got[id]
			if want == nil && has || want != nil && (!has || g != *want) {
				ok = false
			}
		}
		rep.Check(v.Name, ok, "got %v want %v", got, v.Expect)
	}
}
