package conform

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/itsnotyoutoday/cmcp/sdks/go/data"
	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
	"github.com/itsnotyoutoday/cmcp/sdks/go/textport"
	"github.com/itsnotyoutoday/cmcp/sdks/go/theme"
)

func init() { register("themes.json", runThemes) }

// walk returns the container holding the last path element and that element's key.
func walk(root any, path string) (parent any, key string) {
	parts := strings.Split(path, "/")
	cur := root
	for _, p := range parts[:len(parts)-1] {
		cur = child(cur, p)
	}
	return cur, parts[len(parts)-1]
}

func child(v any, k string) any {
	switch x := v.(type) {
	case map[string]any:
		return x[k]
	case []any:
		i, _ := strconv.Atoi(k)
		return x[i]
	}
	return nil
}

func setChild(parent any, k string, v any) {
	switch x := parent.(type) {
	case map[string]any:
		x[k] = v
	case []any:
		i, _ := strconv.Atoi(k)
		x[i] = v
	}
}

// applyOps mutates doc (returns the possibly replaced root).
func applyOps(doc map[string]any, ops []map[string]any) {
	for _, op := range ops {
		path, _ := op["path"].(string)
		parent, key := walk(doc, path)
		switch op["op"] {
		case "set":
			setChild(parent, key, op["value"])
		case "delete":
			if m, ok := parent.(map[string]any); ok {
				delete(m, key)
			}
		case "append":
			// path names the list itself
			holder, k := walk(doc, path)
			lst, _ := child(holder, k).([]any)
			setChild(holder, k, append(lst, op["value"]))
		case "repeat":
			// path "frame/0": replace the list "frame" by count copies of its element 0
			cut := strings.LastIndex(path, "/")
			ph, pk := walk(doc, path[:cut])
			i, _ := strconv.Atoi(path[cut+1:])
			lst, _ := child(ph, pk).([]any)
			n := int(op["count"].(float64))
			out := make([]any, 0, n)
			for j := 0; j < n; j++ {
				out = append(out, lst[i])
			}
			setChild(ph, pk, out)
		}
	}
}

func runThemes(root string, raw []byte, rep *Report) {
	var f struct {
		Limits []struct {
			Name   string
			Ops    []map[string]any
			Size   int
			Expect string
		}
		Selection []struct {
			Name      string
			Mode      string
			Player    string
			Console   string
			Ship      string
			Suggest   string
			Pack      string
			Available []string
			Expect    string
		}
		Builtin  map[string]string
		Fallback []struct {
			Name           string
			Want           string
			Cls            string
			Force          bool
			BuiltinVersion string `json:"builtin_version"`
			Packs          map[string]struct {
				Status  string
				Version string
				Parts   []string
			}
			Expect []string
		}
		Versions []struct {
			A, B   string
			Expect int
		}
		Renditions []struct {
			Name    string
			Packref msg.PackRef
			Cls     string
			Expect  *struct {
				Via    string
				SHA256 string
				Size   int
				Inline bool
				URL    *string
			}
		}
		PeerSets []struct {
			Name        string
			Packref     msg.PackRef
			Classes     []string
			ExpectFetch []string `json:"expect_fetch"`
		} `json:"peer_sets"`
		Verify []struct {
			Name      string
			Choice    theme.Choice
			Cls       string
			GotSHA256 string `json:"got_sha256"`
			GotSize   int    `json:"got_size"`
			Doc       map[string]any
			Expect    string
		}
		SlotsTheme map[string]any `json:"slots_theme"`
		Slots      []struct {
			Name, Screen, Widget string
			N                    int
			Expect               []float64
		}
		Templates []struct {
			Name     string
			Template any
			Vars     map[string]any
			Expect   string
		}
		Alert []struct {
			Name    string
			Alert   string
			Calm    bool
			Reduced bool
			Expect  struct {
				Set    string
				EaseMS int `json:"ease_ms"`
			}
		}
		Cell struct {
			Margin  map[string]float64
			Nav     map[string]any
			Vectors []struct {
				Cols, Rows int
				ExpectArea [4]int `json:"expect_area"`
			}
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	base := readRel(root, "examples/themes/tng.json")
	for _, c := range f.Limits {
		tree, _ := data.Decode(base)
		doc := tree.(map[string]any)
		applyOps(doc, c.Ops)
		b, _ := json.Marshal(doc)
		if c.Size > len(b) {
			b = append(b, []byte(strings.Repeat(" ", c.Size-len(b)))...)
		}
		_, err := theme.Parse(b)
		got := "ok"
		if err != nil {
			got = err.(*theme.Error).Kind
		}
		rep.Check("limits:"+c.Name, got == c.Expect, "got %s want %s (%v)", got, c.Expect, err)
	}
	for _, c := range f.Selection {
		av := map[string]bool{}
		for _, a := range c.Available {
			av[a] = true
		}
		got := theme.Select(c.Mode, c.Player, c.Console, c.Ship, c.Suggest, c.Pack, av)
		rep.Check("selection:"+c.Name, got == c.Expect, "got %s", got)
	}
	for _, c := range f.Fallback {
		packs := map[string]theme.PackState{}
		for id, p := range c.Packs {
			packs[id] = theme.PackState{Status: p.Status, Version: p.Version, Parts: p.Parts}
		}
		bv := map[string]string{}
		for k, v := range f.Builtin {
			bv[k] = v
		}
		if c.BuiltinVersion != "" {
			bv[c.Want] = c.BuiltinVersion
		}
		id, src := theme.Resolve(c.Want, c.Cls, packs, bv, c.Force)
		rep.Check("fallback:"+c.Name, id == c.Expect[0] && src == c.Expect[1], "got %s %s", id, src)
	}
	for _, v := range f.Versions {
		rep.Check(fmt.Sprintf("semver:%s vs %s", v.A, v.B), theme.SemverCmp(v.A, v.B) == v.Expect, "got %d", theme.SemverCmp(v.A, v.B))
	}
	for _, c := range f.Renditions {
		got := theme.ChooseRendition(c.Packref, c.Cls)
		ok := (got == nil) == (c.Expect == nil)
		if ok && got != nil {
			url := ""
			if c.Expect.URL != nil {
				url = *c.Expect.URL
			}
			ok = got.Via == c.Expect.Via && got.SHA256 == c.Expect.SHA256 && got.Size == c.Expect.Size && got.Inline == c.Expect.Inline && got.URL == url
		}
		rep.Check("renditions:"+c.Name, ok, "got %v", got)
	}
	for _, c := range f.PeerSets {
		_, fetch := theme.ChooseRenditions(c.Packref, c.Classes)
		rep.Check("peer_sets:"+c.Name, strings.Join(fetch, ",") == strings.Join(c.ExpectFetch, ","), "got %v", fetch)
	}
	for _, c := range f.Verify {
		got := theme.VerifyThemeFile(c.Choice, c.Cls, c.GotSHA256, c.GotSize, c.Doc)
		rep.Check("verify:"+c.Name, got == c.Expect, "got %s", got)
	}
	// slots: a minimal theme pack carrying only slots and arrange
	st := &theme.Pack{Slots: map[string]textport.Rect{}, Arrange: map[string]map[string]textport.Rect{}}
	toRect := func(v any) textport.Rect {
		var r textport.Rect
		for i, e := range v.([]any) {
			r[i] = e.(float64)
		}
		return r
	}
	for k, v := range f.SlotsTheme["slots"].(map[string]any) {
		st.Slots[k] = toRect(v)
	}
	for scr, v := range f.SlotsTheme["arrange"].(map[string]any) {
		m := map[string]textport.Rect{}
		for k, r := range v.(map[string]any)["slots"].(map[string]any) {
			m[k] = toRect(r)
		}
		st.Arrange[scr] = m
	}
	for _, c := range f.Slots {
		got := st.ResolveSlot(c.Screen, c.Widget, c.N)
		ok := (got == nil) == (c.Expect == nil) && (got == nil || eqF(got[:], c.Expect))
		rep.Check("slots:"+c.Name, ok, "got %v want %v", got, c.Expect)
	}
	for _, c := range f.Templates {
		got, err := theme.Render(c.Template, c.Vars)
		rep.Check("templates:"+c.Name, err == nil && got == c.Expect, "got %q (%v) want %q", got, err, c.Expect)
	}
	for _, c := range f.Alert {
		// the vectors state no theme: a theme with a yellow set is assumed for the yellow case
		set, ms := theme.Recolour(c.Alert, true, c.Calm, c.Reduced, 800)
		rep.Check("alert:"+c.Name, set == c.Expect.Set && ms == c.Expect.EaseMS, "got %s %d", set, ms)
	}
	cp := &theme.Cell{Nav: &theme.CellNav{Items: make([]theme.CellNavItem, len(f.Cell.Nav["items"].([]any))), Width: int(f.Cell.Nav["width"].(float64)), MinCols: int(f.Cell.Nav["min_cols"].(float64))}}
	cp.Margin.Top, cp.Margin.Bottom = int(f.Cell.Margin["top"]), int(f.Cell.Margin["bottom"])
	cp.Margin.Left, cp.Margin.Right = int(f.Cell.Margin["left"]), int(f.Cell.Margin["right"])
	for _, c := range f.Cell.Vectors {
		got := cp.ContentArea(c.Cols, c.Rows)
		rep.Check(fmt.Sprintf("cell:%dx%d", c.Cols, c.Rows), got == c.ExpectArea, "got %v want %v", got, c.ExpectArea)
	}
}
