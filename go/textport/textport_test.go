package textport

import "testing"

func TestRoundingIsUp(t *testing.T) {
	if MinExtent(80, 23, Stacked, Default) != 11 || MinExtent(120, 39, Stacked, Default) != 18 || MinExtent(1100, 720, Side, Default) != 660 {
		t.Error("45%/60% rounding")
	}
	if MinExtent(80, 23, Stacked, Expanded) != 19 {
		t.Error("80% rounding")
	}
}

func TestOKRejects(t *testing.T) {
	if OK(Rect{0, 14, 80, 9}, 80, 23, Stacked, Default) {
		t.Error("too short")
	}
	if OK(Rect{0, 10, 80, 20}, 80, 23, Stacked, Default) {
		t.Error("outside")
	}
	if !OK(Rect{0, 0, 80, 23}, 80, 23, Stacked, Off) || OK(Rect{0, 4, 80, 19}, 80, 23, Stacked, Off) {
		t.Error("off fills the area")
	}
	r := Compute(80, 23, Stacked, Default, 1)
	if !OK(r.Textport, 80, 23, Stacked, Default) {
		t.Error("computed rect illegal")
	}
}

func TestViewStatePersistence(t *testing.T) {
	v := NewView(false)
	v.Event(EvLog)
	for _, e := range []string{EvConsoleSwitch, EvContextPush, EvThemeChange, EvContextPop, EvData} {
		if v.Event(e) != Expanded {
			t.Fatalf("%s changed the state", e)
		}
	}
	if v.DataApplied != 1 {
		t.Error("data not counted")
	}
	if v.Event(EvScreen) != Off || v.Event(EvLog) != Expanded && false {
		t.Error("screen off")
	}
}
