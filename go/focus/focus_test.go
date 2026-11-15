package focus

import (
	"strings"
	"testing"
	"time"
)

func TestHoldToConfirm(t *testing.T) {
	m := New([]Panel{{ID: "go", Kind: Button, HoldMS: 1500}}, map[string]string{"go": "g"}, "")
	t0 := time.Unix(0, 0)
	m.Key("tab", true, t0)
	join := func(a []string) string { return strings.Join(a, ",") }
	if got := join(m.Key("enter", true, t0)); got != "hold:go:1" {
		t.Error(got)
	}
	if got := join(m.Key("g", true, t0.Add(500*time.Millisecond))); got != "hold:go:2" {
		t.Error(got)
	}
	if got := join(m.Key("enter", true, t0.Add(time.Second))); got != "press:go" {
		t.Errorf("third press within 2 s: %s", got)
	}
	// presses spread beyond two seconds restart the count
	m.Key("enter", true, t0.Add(10*time.Second))
	m.Key("enter", true, t0.Add(10500*time.Millisecond))
	if got := join(m.Key("enter", true, t0.Add(13*time.Second))); got != "hold:go:1" {
		t.Errorf("window expiry: %s", got)
	}
}

func TestNoPanelsNeverEntersFocus(t *testing.T) {
	m := New(nil, nil, "")
	if got := m.Key("tab", true, time.Now()); got[0] != "input:tab" || m.InFocus() {
		t.Error(got)
	}
}

func TestSetPanelsKeepsFocus(t *testing.T) {
	m := New([]Panel{{ID: "a", Kind: List}, {ID: "b", Kind: Slider}}, nil, "")
	m.Key("tab", true, time.Now())
	m.Key("tab", true, time.Now())
	m.SetPanels([]Panel{{ID: "z", Kind: List}, {ID: "a", Kind: List}, {ID: "b", Kind: Slider}}, nil)
	if p, ok := m.Focused(); !ok || p.ID != "b" {
		t.Errorf("%v %v", p, ok)
	}
	m.SetPanels(nil, nil)
	if m.InFocus() {
		t.Error("focus kept with no panels")
	}
}

func TestMnemonicsNeverReuseALetter(t *testing.T) {
	var cs []Control
	for i := 0; i < 40; i++ {
		cs = append(cs, Control{ID: string(rune('A' + i)), Text: "same"})
	}
	seen := map[string]bool{}
	got := AssignMnemonics(cs, nil)
	for _, l := range got {
		if seen[l] {
			t.Fatalf("letter %s twice", l)
		}
		seen[l] = true
	}
	if len(got) != 36 {
		t.Errorf("%d letters assigned, want 36 (a-z0-9)", len(got))
	}
}
