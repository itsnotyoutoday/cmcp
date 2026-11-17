package conform

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/itsnotyoutoday/cmcp/sdks/go/focus"
)

func init() {
	register("focus.json", runFocus)
	register("mnemonics.json", runMnemonics)
}

func runFocus(root string, raw []byte, rep *Report) {
	var f struct {
		Menu struct {
			Current string
			Items   []struct {
				Screen, Label, Hint string
				Locked              bool
			}
		}
		Screens   map[string][]focus.AreaPanel
		Mnemonics map[string]string
		Scenarios []struct {
			Name     string
			FocusKey string `json:"focus_key"`
			PrevKey  string `json:"prev_key"`
			NextKey  string `json:"next_key"`
			Steps    []struct {
				Key       string
				LineEmpty *bool `json:"line_empty"`
				Expect    []string
				Header    string
			}
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	var items []focus.MenuItem
	for _, it := range f.Menu.Items {
		items = append(items, focus.MenuItem{Screen: it.Screen, Label: it.Label, Locked: it.Locked, Hint: it.Hint})
	}
	for _, sc := range f.Scenarios {
		m := focus.NewAreas(items, f.Menu.Current, f.Screens, f.Mnemonics, sc.FocusKey, sc.PrevKey, sc.NextKey)
		ok, detail := true, ""
		for i, st := range sc.Steps {
			empty := st.LineEmpty == nil || *st.LineEmpty
			got := m.Key(st.Key, empty)
			if strings.Join(got, ",") != strings.Join(st.Expect, ",") {
				ok, detail = false, fmt.Sprintf("step %d key %q: %v, want %v", i+1, st.Key, got, st.Expect)
				break
			}
			if st.Header != "" && m.Header() != st.Header {
				ok, detail = false, fmt.Sprintf("step %d key %q: header %q, want %q", i+1, st.Key, m.Header(), st.Header)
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
