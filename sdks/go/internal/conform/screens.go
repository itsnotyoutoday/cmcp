package conform

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
	"github.com/itsnotyoutoday/cmcp/sdks/go/pack"
	"github.com/itsnotyoutoday/cmcp/sdks/go/session"
)

func init() { register("screens.json", runScreens) }

// orderedKeys returns the keys of a JSON object in file order.
func orderedKeys(raw json.RawMessage) []string {
	dec := json.NewDecoder(bytes.NewReader(raw))
	var keys []string
	if t, _ := dec.Token(); t != json.Delim('{') {
		return nil
	}
	for dec.More() {
		k, _ := dec.Token()
		keys = append(keys, k.(string))
		var skip json.RawMessage
		_ = dec.Decode(&skip)
	}
	return keys
}

func runScreens(root string, raw []byte, rep *Report) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	var cat map[string]struct {
		Needs       []string
		ContextOnly bool `json:"context_only"`
	}
	_ = json.Unmarshal(top["catalogue"], &cat)
	var catalogue []session.ScreenMeta
	needs := map[string][]string{}
	for _, id := range orderedKeys(top["catalogue"]) {
		catalogue = append(catalogue, session.ScreenMeta{ID: id, Needs: cat[id].Needs, ContextOnly: cat[id].ContextOnly})
		needs[id] = cat[id].Needs
	}
	var mapping map[string]struct {
		Own        string
		Alternates []string
	}
	_ = json.Unmarshal(top["mapping"], &mapping)
	sm := map[string]session.ConsoleScreens{}
	for c, m := range mapping {
		sm[c] = session.ConsoleScreens{Own: m.Own, Alternates: m.Alternates}
	}
	var perm, implicit map[string][]string
	_ = json.Unmarshal(top["permitted"], &perm)
	_ = json.Unmarshal(top["implicit"], &implicit)
	permitted := map[string]map[string]bool{}
	for c, l := range perm {
		set := map[string]bool{}
		for _, p := range l {
			set[p] = true
		}
		permitted[c] = set
	}
	var order []string
	_ = json.Unmarshal(top["console_order"], &order)

	// the embedded tables agree with the vectors
	got := pack.SessionCatalog()
	same := len(got) == len(catalogue)
	for i := 0; same && i < len(got); i++ {
		a, b := append([]string(nil), got[i].Needs...), append([]string(nil), catalogue[i].Needs...)
		sort.Strings(a)
		sort.Strings(b)
		same = got[i].ID == catalogue[i].ID && strings.Join(a, ",") == strings.Join(b, ",") && got[i].ContextOnly == catalogue[i].ContextOnly
		if !same {
			rep.Fail("catalogue", "built-in screen %s needs %v (context_only %v), vectors say %v (%v)", got[i].ID, a, got[i].ContextOnly, b, catalogue[i].ContextOnly)
		}
	}
	if same {
		rep.Pass("catalogue matches the built-in screens")
	}
	okMap := true
	for c, m := range sm {
		if session.DefaultScreenMapping[c].Own != m.Own || strings.Join(session.DefaultScreenMapping[c].Alternates, ",") != strings.Join(m.Alternates, ",") {
			okMap = false
		}
	}
	rep.Check("mapping matches 18.2.1", okMap, "session.DefaultScreenMapping differs")
	permOK := true
	for c, set := range permitted {
		have := session.PermittedSet(c)
		for p := range set {
			if !have[p] {
				permOK = false
				rep.Fail("permitted:"+c, "index table lacks %s", p)
			}
		}
		for p := range have {
			if !set[p] {
				permOK = false
				rep.Fail("permitted:"+c, "index table allows %s, vectors do not", p)
			}
		}
	}
	if permOK {
		rep.Pass("permitted tables match schemas/index.json")
	}

	var menus []struct {
		Name     string
		Console  string
		Contexts []string
		Expect   []struct{ Screen, State, Hint string }
	}
	_ = json.Unmarshal(top["menus"], &menus)
	for _, m := range menus {
		menu := session.MenuOf(session.AvailableScreens(m.Console, sm, catalogue, permitted, order, m.Contexts))
		ok := len(menu) == len(m.Expect)
		for i := 0; ok && i < len(menu); i++ {
			ok = menu[i].Screen == m.Expect[i].Screen && menu[i].State == m.Expect[i].State && menu[i].Hint == m.Expect[i].Hint
		}
		rep.Check("menu:"+m.Name, ok, "got %v", menu)
	}

	var sw []struct {
		Name        string
		Console     string
		StartExpect []string `json:"start_expect"`
		Steps       []struct {
			Do      string
			Screen  string
			Delta   int
			N       int
			Console string
			Expect  []string
		}
	}
	_ = json.Unmarshal(top["switching"], &sw)
	for _, sc := range sw {
		impl := func(c string) map[string]bool {
			s := map[string]bool{}
			for _, p := range implicit[c] {
				s[p] = true
			}
			return s
		}
		menuFor := func(c string) []session.MenuEntry {
			return session.MenuOf(session.AvailableScreens(c, sm, catalogue, permitted, order, nil))
		}
		v := session.NewScreenView()
		acts := v.Man(sc.Console, sm[sc.Console].Own, impl(sc.Console), needs, menuFor(sc.Console))
		ok := true
		detail := ""
		if strings.Join(acts, ",") != strings.Join(sc.StartExpect, ",") {
			ok, detail = false, fmt.Sprintf("start %v want %v", acts, sc.StartExpect)
		}
		cur := sc.Console
		for i, st := range sc.Steps {
			if !ok {
				break
			}
			var got []string
			switch st.Do {
			case "select":
				got = v.Select(st.Screen, menuFor(cur), impl(cur), needs)
			case "step":
				got = v.Step(st.Delta, menuFor(cur), impl(cur), needs)
			case "nth":
				got = v.Nth(st.N, menuFor(cur), impl(cur), needs)
			case "pin":
				got = v.Pin(true)
			case "man":
				cur = st.Console
				got = v.Man(cur, sm[cur].Own, impl(cur), needs, menuFor(cur))
			}
			if strings.Join(got, ",") != strings.Join(st.Expect, ",") {
				ok, detail = false, fmt.Sprintf("step %d %s: %v want %v", i+1, st.Do, got, st.Expect)
			}
		}
		rep.Check("switching:"+sc.Name, ok, "%s", detail)
	}

	var labels map[string]string
	_ = json.Unmarshal(top["labels"], &labels)
	rep.Check("labels match", reflect.DeepEqual(labels, session.ScreenLabels), "session.ScreenLabels differs")
	var dirs []struct {
		Name       string
		Console    string
		Contexts   []string
		ExpectRows []struct {
			Screen, Label, Hint string
			Available           bool
		} `json:"expect_rows"`
		ExpectLines []string `json:"expect_lines"`
	}
	_ = json.Unmarshal(top["directory"], &dirs)
	for _, d := range dirs {
		rows := session.ScreenDirectory(d.Console, sm, catalogue, permitted, order, labels, d.Contexts)
		ok := len(rows) == len(d.ExpectRows)
		for i := 0; ok && i < len(rows); i++ {
			e := d.ExpectRows[i]
			ok = rows[i].Screen == e.Screen && rows[i].Label == e.Label && rows[i].Available == e.Available && rows[i].Hint == e.Hint
		}
		ok = ok && strings.Join(session.DirectoryLines(rows), "\n") == strings.Join(d.ExpectLines, "\n")
		rep.Check("directory:"+d.Name, ok, "got %v", rows)
	}
	var mrs []struct {
		Name    string
		Console string
		Current string
		Cursor  int
		Expect  []struct {
			Screen             string
			Current, Highlight bool
		}
	}
	_ = json.Unmarshal(top["menu_rows"], &mrs)
	for _, m := range mrs {
		rows := session.MenuRows(session.MenuOf(session.AvailableScreens(m.Console, sm, catalogue, permitted, order, nil)), m.Cursor, m.Current)
		ok := len(rows) == len(m.Expect)
		for i := 0; ok && i < len(rows); i++ {
			ok = rows[i].Screen == m.Expect[i].Screen && rows[i].Current == m.Expect[i].Current && rows[i].Highlight == m.Expect[i].Highlight
		}
		rep.Check("menu_rows:"+m.Name, ok, "got %v", rows)
	}

	var cmds []struct {
		Name    string
		Console string
		Cmd     string
		Expect  []*string
	}
	_ = json.Unmarshal(top["commands"], &cmds)
	var cc map[string]struct{ Consoles []string }
	_ = json.Unmarshal(top["command_catalogue"], &cc)
	cmap := map[string]msg.CommandSpec{}
	for n, c := range cc {
		cmap[n] = msg.CommandSpec{Name: n, Consoles: c.Consoles}
	}
	for _, c := range cmds {
		state, hint := session.CommandState(cmap, c.Console, c.Cmd)
		wantHint := ""
		if c.Expect[1] != nil {
			wantHint = *c.Expect[1]
		}
		rep.Check("commands:"+c.Name, state == *c.Expect[0] && hint == wantHint, "got %s %q", state, hint)
	}
}
