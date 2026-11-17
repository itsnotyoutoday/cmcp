package pack

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/focus"
)

func hintPack(t *testing.T) *Pack {
	btn := func(text string, extra map[string]any, layout map[string]any) map[string]any {
		props := map[string]any{"text": text}
		for k, v := range extra {
			props[k] = v
		}
		n := map[string]any{"widget": "button", "props": props, "on": map[string]any{"click": map[string]any{"set": "ui.x", "to": text}}}
		if layout != nil {
			n["layout"] = layout
		}
		return n
	}
	root := map[string]any{"widget": "label", "props": map[string]any{"text": ""}, "layout": map[string]any{"dir": "col"}, "children": []any{
		btn("ACK", nil, map[string]any{"cell": map[string]any{"order": 2}, "gpu": map[string]any{"order": 0}}),
		btn("DONE", map[string]any{"key": "n"}, map[string]any{"cell": map[string]any{"order": 1, "weight": 5.0}}),
		btn("DECOR", nil, map[string]any{"cell": map[string]any{"hidden": true}, "weight": 1.0}),
		btn("ENERGIZE", map[string]any{"hold_ms": 1500}, nil),
		map[string]any{"widget": "textport"},
	}}
	pk := map[string]any{"format": 1, "id": "h", "version": "1.0.0", "needs": map[string]any{"proto": 1},
		"screens": map[string]any{"s": map[string]any{"title": "S", "root": root}}}
	b, _ := json.Marshal(pk)
	p, err := Parse(b, Options{})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func texts(b *BoundNode) []string {
	var out []string
	for _, c := range b.Children {
		if c.Visible && c.Widget == "button" {
			out = append(out, c.Props["text"].(string))
		}
	}
	return out
}

func TestPerClassLayoutHints(t *testing.T) {
	s := hintPack(t).Screens["s"]
	cell := s.Bind(&Env{}, Caps{Class: "cell"})
	if got := texts(cell); len(got) != 3 || got[0] != "ACK" && got[0] != "DONE" {
		t.Errorf("cell: %v", got)
	}
	if got := texts(cell); got[0] != "DONE" || got[1] != "ACK" {
		t.Errorf("cell order hints: %v", got)
	}
	for _, c := range cell.Children {
		if c.Node.Props["text"] == "DECOR" && c.Visible {
			t.Error("cell-hidden node visible in cell class")
		}
		if c.Node.Props["text"] == "DONE" && c.Layout.Weight != 5 {
			t.Errorf("hint value not applied: %+v", c.Layout)
		}
	}
	gpu := s.Bind(&Env{}, Caps{Class: "gpu"})
	if got := texts(gpu); len(got) != 4 || got[0] != "ACK" {
		t.Errorf("gpu keeps the node and its own order: %v", got)
	}
	for _, c := range gpu.Children {
		if c.Node.Props["text"] == "DONE" && c.Layout.Weight != 0 {
			t.Error("cell hint leaked into gpu")
		}
	}
	none := s.Bind(&Env{}, Caps{})
	if got := texts(none); len(got) != 4 || got[0] != "ACK" || got[1] != "DONE" {
		t.Errorf("no class, no hints: %v", got)
	}
}

func TestFocusPlanOnABoundScreen(t *testing.T) {
	s := hintPack(t).Screens["s"]
	tree := s.Bind(&Env{}, Caps{Class: "cell"})
	panels, mn, nodes := tree.FocusPlan([]string{"q"})
	if len(panels) != 3 || len(nodes) != 3 {
		t.Fatalf("%d panels", len(panels))
	}
	// order: DONE, ACK, ENERGIZE; explicit key n; ACK takes a; ENERGIZE takes e
	want := []string{"DONE", "ACK", "ENERGIZE"}
	for i, n := range nodes {
		if n.Props["text"] != want[i] {
			t.Errorf("focus order %d: %v", i, n.Props["text"])
		}
	}
	if mn[nodes[0].Node.Path] != "n" || mn[nodes[1].Node.Path] != "a" || mn[nodes[2].Node.Path] != "e" {
		t.Errorf("mnemonics %v", mn)
	}
	if panels[2].HoldMS != 1500 || panels[0].Kind != focus.Button {
		t.Errorf("%+v", panels)
	}
	// drive it with the shared focus model: Tab, then the mnemonic of ENERGIZE three times
	m := focus.New(panels, mn, "")
	now := time.Unix(0, 0)
	m.Key("tab", true, now)
	var last []string
	for i := 0; i < 3; i++ {
		last = m.Key("e", true, now.Add(time.Duration(i)*300*time.Millisecond))
	}
	if len(last) != 1 || last[0] != "press:"+nodes[2].Node.Path {
		t.Errorf("hold-to-confirm: %v", last)
	}
}

func TestBuiltinScreensHaveKeyboardReachableControls(t *testing.T) {
	for _, id := range BuiltinScreenIDs() {
		tree := Builtin(id).Bind(&Env{Docs: map[string]any{}, UI: map[string]any{}}, Caps{Class: "cell"})
		panels, mn, _ := tree.FocusPlan(nil)
		// std.cargo and std.shiproom (3.3.3: status strip, room name, textport) are display-only by design; the focus
		// model still reaches the screen menu on them (areas, 6.12).
		if id != "std.cargo" && id != "std.shiproom" && len(panels) == 0 {
			t.Errorf("%s: no focusable control", id)
		}
		seen := map[string]bool{}
		for _, l := range mn {
			if seen[l] {
				t.Errorf("%s: letter %s twice", id, l)
			}
			seen[l] = true
		}
	}
}
