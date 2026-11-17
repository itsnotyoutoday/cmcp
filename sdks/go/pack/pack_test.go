package pack

import (
	"bytes"
	"fmt"
	"github.com/itsnotyoutoday/cmcp/sdks/go/session"
	"strings"

	"encoding/json"
	"github.com/itsnotyoutoday/cmcp/sdks/go/internal/stdpack"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/itsnotyoutoday/cmcp/sdks/go/data"
	"github.com/itsnotyoutoday/cmcp/sdks/go/raster"
)

func TestBuiltinParses(t *testing.T) {
	bp := BuiltinPack()
	if len(bp.Screens) < 6 {
		t.Fatalf("screens: %v", bp.ScreenIDs)
	}
	for _, id := range []string{"operations", "power", "damage", "sensors", "tactical", "helm"} {
		if Builtin("std."+id) == nil {
			t.Errorf("missing std.%s", id)
		}
	}
}

func TestExamplePackMatchesBuiltin(t *testing.T) {
	raw, err := os.ReadFile("../../../examples/packs/fspace-std/pack.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(raw, Options{}); err != nil {
		t.Fatal(err)
	}
}

func damageDocs() map[string]any {
	d := func(s string) any { v, _ := data.Decode([]byte(s)); return v }
	return map[string]any{
		"Space.Damage.Stat":  d(`{"hull":{"cur":806.16,"max":875},"systems":{"Port_Nacelle":{"cur":50,"max":100},"Starboard_Nacelle":{"cur":100,"max":100}}}`),
		"Space.Damage.Teams": d(`{"teams":{"1":{"crew":10,"assign":"Hull"}},"assignable":["Hull","Port_Nacelle"]}`),
		"Space.Power":        d(`{"groups":{"6":{"name":"Warp","pct":55,"w":3.5e9}}}`),
		"Space.Ship.Status":  d(`{"name":"SS Booty King","alert":"green"}`),
	}
}

func TestBindDamageScreen(t *testing.T) {
	scr := Builtin("std.damage")
	env := &Env{Docs: damageDocs(), UI: map[string]any{}}
	tree := scr.Bind(env, Caps{})
	if tree.Exhausted {
		t.Fatal("budget exhausted")
	}
	ta := tree.Find("teams")
	if ta == nil || ta.Widget != "team-assigner" {
		t.Fatalf("teams node: %+v", ta)
	}
	if m, ok := ta.Props["teams"].(map[string]any); !ok || len(m) != 1 {
		t.Errorf("teams prop: %#v", ta.Props["teams"])
	}
	hull := tree.Find("hull")
	if f, _ := hull.Props["value"].(float64); math.Abs(f-92.13) > 0.01 {
		t.Errorf("hull pct: %v", hull.Props["value"])
	}
}

func TestSpriteEvaluate(t *testing.T) {
	sp := BuiltinPack().Sprites["marauder"]
	if sp == nil {
		t.Fatal("no marauder")
	}
	if len(sp.ViewNames) < 3 {
		t.Fatalf("views: %v", sp.ViewNames)
	}
	env := &Env{Docs: damageDocs()}
	a := sp.Evaluate("side", env)
	if got := a.Zones["port_nacelle"]; math.Abs(got-0.5) > 1e-9 {
		t.Errorf("port_nacelle tint %v zones=%v", got, a.Zones)
	}
	if got := a.Glows["engine_p"]; math.Abs(got-0.55) > 1e-9 {
		t.Errorf("engine glow %v glows=%v", got, a.Glows)
	}
	empty := sp.Evaluate("side", &Env{})
	for id, v := range empty.Zones {
		if v != 0 {
			t.Errorf("zone %s tinted %v with no data", id, v)
		}
	}
	rs, err := sp.Resolve("side", Tokens{})
	if err != nil {
		t.Fatal(err)
	}
	cells, err := raster.RenderCells(rs, 40, 12, a.Params(), raster.Options{}, nil)
	if err != nil || cells == nil {
		t.Fatalf("render: %v", err)
	}
}

func TestParseRejects(t *testing.T) {
	raw, _ := os.ReadFile("../../../examples/packs/fspace-std/pack.json")
	var tree map[string]any
	_ = json.Unmarshal(raw, &tree)
	mut := func(f func(map[string]any)) []byte {
		var c map[string]any
		_ = json.Unmarshal(raw, &c)
		f(c)
		b, _ := json.Marshal(c)
		return b
	}
	cases := map[string][]byte{
		"newer format": mut(func(m map[string]any) { m["format"] = 2 }),
		"bad expr": mut(func(m map[string]any) {
			root := m["screens"].(map[string]any)["operations"].(map[string]any)["root"].(map[string]any)
			root["bind"] = map[string]any{"text": "1 +"}
		}),
		"unknown widget": mut(func(m map[string]any) {
			s := m["screens"].(map[string]any)["operations"].(map[string]any)
			s["root"].(map[string]any)["widget"] = "hologram"
		}),
		"not json": []byte("{nope"),
	}
	for name, b := range cases {
		if _, err := Parse(b, Options{}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := Parse(make([]byte, MaxPackBytes+1), Options{}); err == nil {
		t.Error("oversize accepted")
	}
	// a screen with no textport is valid (a layout presented off the main screen, spec 20.14.1a); two are not
	no := mut(func(m map[string]any) {
		delete(m["screens"].(map[string]any), "power")
		s := m["screens"].(map[string]any)["operations"].(map[string]any)
		s["root"] = map[string]any{"widget": "label", "props": map[string]any{"text": "x"}}
	})
	if _, err := Parse(no, Options{}); err != nil {
		t.Errorf("zero textports refused: %v", err)
	}
	two := mut(func(m map[string]any) {
		s := m["screens"].(map[string]any)["operations"].(map[string]any)
		tp := map[string]any{"widget": "textport"}
		s["root"] = map[string]any{"widget": "stack", "children": []any{tp, tp}}
	})
	if _, err := Parse(two, Options{}); err == nil {
		t.Error("two textports accepted")
	}
}

func TestNodeLimit(t *testing.T) {
	children := make([]any, 520)
	for i := range children {
		children[i] = map[string]any{"widget": "label", "props": map[string]any{"text": "x"}}
	}
	children = append(children, map[string]any{"widget": "textport"})
	pk := map[string]any{"format": 1, "id": "big", "version": "1.0.0", "needs": map[string]any{"proto": 1},
		"screens": map[string]any{"s": map[string]any{"title": "S", "root": map[string]any{"widget": "label", "props": map[string]any{"text": ""}, "children": children}}}}
	b, _ := json.Marshal(pk)
	if _, err := Parse(b, Options{}); err == nil {
		t.Error("520 nodes accepted")
	}
}

func TestRasterAndViewsVectors(t *testing.T) {
	var rv struct {
		Vectors []struct {
			Name    string
			W, H    int
			Palette []string
			Rle     string
			Pixels  []float64
			Cells   [][][3]*string
			Error   any
		}
	}
	raw, _ := os.ReadFile("../../../conformance/raster.json")
	if err := json.Unmarshal(raw, &rv); err != nil {
		t.Fatal(err)
	}
	for _, v := range rv.Vectors {
		px, err := DecodeRLE(v.W, v.H, v.Palette, v.Rle)
		if v.Error != nil {
			if err == nil {
				t.Errorf("%s: expected error", v.Name)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", v.Name, err)
			continue
		}
		for i, p := range px {
			if float64(p) != v.Pixels[i] {
				t.Errorf("%s: pixel %d", v.Name, i)
			}
		}
		cells := HalfBlocks(v.W, v.H, v.Palette, px)
		for r, row := range cells {
			for c, cell := range row {
				w := v.Cells[r][c]
				sv := func(p *string) string {
					if p == nil {
						return ""
					}
					return *p
				}
				if cell.Glyph != sv(w[0]) || cell.FG != sv(w[1]) || cell.BG != sv(w[2]) {
					t.Errorf("%s: cell %d,%d = %+v want %v", v.Name, r, c, cell, w)
				}
			}
		}
	}
}

func TestViewsVectors(t *testing.T) {
	var vv struct {
		Select []struct {
			Name      string
			Available []string
			Az, El    float64
			Expect    []any
		}
		Blend []struct {
			Name      string
			Available []string
			Az        float64
			Expect    [][]any
		}
		Apparent []struct {
			Name             string `json:"name"`
			SizeM, DistanceM float64
			FovDeg           float64 `json:"fov_deg"`
			Expect           float64
		} `json:"apparent_fraction"`
		Project []struct {
			Name           string
			RelAz, RelMark float64
			FovDeg, Aspect float64
			Visible        bool
			X, Y           float64
		}
	}
	raw, _ := os.ReadFile("../../../conformance/views.json")
	// field names in the file are snake case
	type alias = map[string]any
	var generic map[string][]alias
	_ = json.Unmarshal(raw, &generic)
	_ = vv
	f := func(m alias, k string, def float64) float64 {
		if v, ok := m[k].(float64); ok {
			return v
		}
		return def
	}
	strs := func(v any) []string {
		var out []string
		for _, x := range v.([]any) {
			out = append(out, x.(string))
		}
		return out
	}
	for _, v := range generic["select"] {
		view, mirror := SelectView(strs(v["available"]), f(v, "az", 0), f(v, "el", 0))
		exp := v["expect"].([]any)
		if view != exp[0].(string) || mirror != exp[1].(bool) {
			t.Errorf("select %v: got %s %v want %v", v["name"], view, mirror, exp)
		}
	}
	for _, v := range generic["blend"] {
		got := BlendViews(strs(v["available"]), f(v, "az", 0))
		exp := v["expect"].([]any)
		if len(got) != len(exp) {
			t.Errorf("blend %v: %v", v["name"], got)
			continue
		}
		for i, e := range exp {
			ev := e.([]any)
			if got[i].View != ev[0].(string) || math.Abs(got[i].Weight-ev[1].(float64)) > 1e-6 {
				t.Errorf("blend %v: %v want %v", v["name"], got, exp)
			}
		}
	}
	for _, v := range generic["apparent_fraction"] {
		got := ApparentFraction(f(v, "size_m", 0), f(v, "distance_m", 1), f(v, "fov_deg", 60))
		if math.Abs(got-f(v, "expect", 0)) > 1e-6 {
			t.Errorf("apparent %v: %v", v["name"], got)
		}
	}
	for _, v := range generic["project"] {
		x, y, vis := Project(f(v, "rel_az", 0), f(v, "rel_mark", 0), f(v, "fov_deg", 60), f(v, "aspect", 0.5625))
		if vis != v["visible"].(bool) || (vis && (math.Abs(x-f(v, "x", 0)) > 1e-4 || math.Abs(y-f(v, "y", 0)) > 1e-4)) {
			t.Errorf("project %v: %v %v %v", v["name"], x, y, vis)
		}
	}
}

func TestSpriteParityBuiltinFiles(t *testing.T) {
	files, _ := filepath.Glob("../../../examples/packs/*/sprites/*.json")
	for _, f := range files {
		raw, _ := os.ReadFile(f)
		if _, err := parseSprite("x", raw, Tokens{}); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
}

func TestBuiltinIsGeneratedFromReferencePacks(t *testing.T) {
	want, err := stdpack.Build("../../../examples/packs/fspace-std/pack.json", "../../../examples/packs/fspace-crew/pack.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(want, stdPackJSON) {
		t.Fatal("pack/builtin/std.json is stale: run `go run ./cmd/genstd` in go/ and commit")
	}
	for _, id := range stdpack.Required {
		if Builtin("std."+id) == nil {
			t.Errorf("missing built-in screen std.%s", id)
		}
	}
	if len(BuiltinScreenIDs()) != 15 {
		t.Errorf("%d built-in screens, want 15: %v", len(BuiltinScreenIDs()), BuiltinScreenIDs())
	}
}

func TestContactTintIsSeparateFromOwnShip(t *testing.T) {
	raw := `{"format":1,"id":"c","kind":"ship","size_m":50,"viewBox":[0,0,100,100],
	"layers":[{"id":"l","shapes":[{"type":"rect","x":10,"y":10,"w":50,"h":50,"fill":"#ffffff","zone":"hull"}]}],
	"zones":[{"id":"hull","color":"#ff0000","tint":"1 - @Space.Damage.Stat:hull.cur / @Space.Damage.Stat:hull.max","contact_tint":"1 - $contact.integrity.hull"}],
	"glows":[{"id":"eng","x":10,"y":10,"r":5,"color":"#00ffff","bind":"@Space.Power:groups.6.pct/100","contact_bind":"$contact.speed > 0 ? 1 : 0.2"}]}`
	sp, err := ParseSprite("c", []byte(raw), Tokens{})
	if err != nil {
		t.Fatal(err)
	}
	contact := map[string]any{"integrity": map[string]any{"hull": 0.25}, "speed": 10.0}
	a := sp.EvaluateContact("", contact)
	if math.Abs(a.Zones["hull"]-0.75) > 1e-9 || a.Glows["eng"] != 1 {
		t.Errorf("contact amounts %+v", a)
	}
	own := sp.Evaluate("", &Env{Docs: damageDocs()})
	if math.Abs(own.Zones["hull"]-(1-806.16/875)) > 1e-9 {
		t.Errorf("own amounts %+v", own)
	}
	// a contact without data stays untinted; @ refs are null on contacts
	none := sp.EvaluateContact("", nil)
	if none.Zones["hull"] != 0 || none.Glows["eng"] != 0.2 {
		t.Errorf("empty contact: %+v", none)
	}
}

func spriteDoc(layers, shapesPerLayer int, path string) string {
	var ls []string
	for i := 0; i < layers; i++ {
		var ss []string
		for j := 0; j < shapesPerLayer; j++ {
			ss = append(ss, `{"type":"path","d":"`+path+`","fill":"#ffffff"}`)
		}
		ls = append(ls, `{"id":"l`+fmt.Sprint(i)+`","shapes":[`+strings.Join(ss, ",")+`]}`)
	}
	return `{"format":1,"id":"h","kind":"icon","viewBox":[0,0,100,100],"layers":[` + strings.Join(ls, ",") + `]}`
}

// chapter 10.3: hostile sprites and packs are rejected whole.
func TestHostileSprites(t *testing.T) {
	if _, err := ParseSprite("h", []byte(spriteDoc(1, 1, "M0 0L10 10L0 10Z")), Tokens{}); err != nil {
		t.Fatalf("control sprite rejected: %v", err)
	}
	cases := map[string]string{
		"65 layers":         spriteDoc(65, 1, "M0 0L1 1Z"),
		"5000 shapes":       spriteDoc(10, 500, "M0 0L1 1Z"),
		"60000 segments":    spriteDoc(1, 1, "M0 0"+strings.Repeat("L1 1", 60000)+"Z"),
		"huge coordinates":  spriteDoc(1, 1, "M0 0L1e9 1e9Z"),
		"unresolved token":  strings.Replace(spriteDoc(1, 1, "M0 0L1 1Z"), "#ffffff", "@color.nonexistent", 1),
		"bad path chars":    spriteDoc(1, 1, "M0 0 <script>"),
		"oversize document": spriteDoc(1, 1, "M0 0"+strings.Repeat("L1 1", 80000)+"Z"),
	}
	for name, doc := range cases {
		if _, err := ParseSprite("h", []byte(doc), Tokens{}); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestHostilePackExpressions(t *testing.T) {
	mk := func(expr string) []byte {
		pk := map[string]any{"format": 1, "id": "e", "version": "1.0.0", "needs": map[string]any{"proto": 1},
			"screens": map[string]any{"s": map[string]any{"title": "S", "root": map[string]any{"widget": "label", "props": map[string]any{"text": ""},
				"bind": map[string]any{"text": expr}, "children": []any{map[string]any{"widget": "textport"}}}}}}
		b, _ := json.Marshal(pk)
		return b
	}
	if _, err := Parse(mk("1+2"), Options{}); err != nil {
		t.Fatalf("control: %v", err)
	}
	for name, e := range map[string]string{
		"too long":   strings.Repeat("1+", 300) + "1",
		"too deep":   strings.Repeat("(", 20) + "1" + strings.Repeat(")", 20),
		"loop-like":  "while(true)",
		"call":       "system('rm -rf /')",
		"assign":     "$ui.x = 1",
		"unknown fn": "eval('1')",
	} {
		if _, err := Parse(mk(e), Options{}); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestEvaluationBudgetPerScreen(t *testing.T) {
	// a screen whose bindings together exceed 4096 node evaluations keeps going without hanging
	var children []any
	for i := 0; i < 200; i++ {
		children = append(children, map[string]any{"widget": "label", "props": map[string]any{"text": ""}, "bind": map[string]any{"text": "1+1+1+1+1+1+1+1+1+1+1+1+1+1+1+1+1+1+1+1+1+1+1"}})
	}
	children = append(children, map[string]any{"widget": "textport"})
	pk := map[string]any{"format": 1, "id": "b", "version": "1.0.0", "needs": map[string]any{"proto": 1},
		"screens": map[string]any{"s": map[string]any{"title": "S", "root": map[string]any{"widget": "label", "props": map[string]any{"text": ""}, "children": children}}}}
	b, _ := json.Marshal(pk)
	p, err := Parse(b, Options{})
	if err != nil {
		t.Fatal(err)
	}
	tree := p.Screens["s"].Bind(&Env{}, Caps{})
	if !tree.Exhausted {
		t.Error("budget exhaustion not reported")
	}
}

func TestCrossOriginIsNotThePacksBusiness(t *testing.T) {
	// a pack cannot name a URL anywhere that the client would fetch: art refs are ids, not URLs
	raw, _ := os.ReadFile("../../../examples/packs/fspace-std/pack.json")
	var tree map[string]any
	_ = json.Unmarshal(raw, &tree)
	tree["art"] = map[string]any{"x": map[string]any{"ref": "https://evil.example/x"}}
	b, _ := json.Marshal(tree)
	if _, err := Parse(b, Options{}); err == nil {
		t.Error("a pack carrying a URL as an art ref was accepted")
	}
}

func TestLayoutPackThemeRef(t *testing.T) {
	pk := map[string]any{"format": 1, "id": "t", "version": "1.0.0", "needs": map[string]any{"proto": 1},
		"theme":   map[string]any{"id": "klingon", "version": "1.0.0"},
		"screens": map[string]any{"s": map[string]any{"title": "S", "root": map[string]any{"widget": "textport"}}}}
	b, _ := json.Marshal(pk)
	p, err := Parse(b, Options{})
	if err != nil || p.Theme == nil || p.Theme.ID != "klingon" || p.Theme.Version != "1.0.0" {
		t.Fatalf("%v %+v", err, p.Theme)
	}
	e, _ := ParseExpr("$t.hull > 50 && $t.power.warp < 10")
	env := &Env{T: map[string]any{"hull": 80.0, "power": map[string]any{"warp": 5.0}}}
	if e.Eval(env) != true {
		t.Error("$t locals")
	}
	if e.Eval(&Env{}) != false {
		t.Error("$t absent must be null/false")
	}
}

func TestEveryFallbackTargetExists(t *testing.T) {
	for _, id := range []string{"std.command", "std.helm", "std.tactical", "std.operations", "std.power", "std.sensors", "std.communications",
		"std.medical", "std.security", "std.transporter", "std.engineering", "std.cargo", "std.away"} {
		if Builtin(id) == nil {
			t.Errorf("fallback target %s is not a built-in screen", id)
		}
	}
}

func TestSessionCatalogNeeds(t *testing.T) {
	cat := SessionCatalog()
	if len(cat) != 15 {
		t.Fatalf("%d screens, want 15", len(cat))
	}
	by := map[string]session.ScreenInfo{}
	for _, s := range cat {
		by[s.ID] = s
	}
	has := func(id, pkg string) bool {
		for _, p := range by[id].Needs {
			if p == pkg {
				return true
			}
		}
		return false
	}
	if !has("std.damage", "Space.Damage.Stat") || !has("std.damage", "Space.Damage.Teams") {
		t.Errorf("damage needs %v", by["std.damage"].Needs)
	}
	if has("std.damage", "Space.Ship.Status") {
		t.Error("always-on package listed")
	}
	// through a client: an operations console sees which built-in screens are dimmed
	c, _ := helmClient(t)
	_ = c
}
