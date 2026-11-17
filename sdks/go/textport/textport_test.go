package textport

import "testing"

func TestRoundingIsUpAndCellFloors(t *testing.T) {
	if MinExtent(80, 23, Stacked, Balanced, true) != 9 || MinExtent(120, 39, Stacked, Balanced, true) != 14 || MinExtent(1100, 720, Side, Balanced, false) != 550 {
		t.Error("35%/50% rounding")
	}
	if MinExtent(80, 23, Stacked, Expanded, true) != 19 {
		t.Error("80% rounding")
	}
	if MinExtent(80, 12, Stacked, Balanced, true) != 8 || MinExtent(80, 23, Stacked, Compact, true) != 6 || MinExtent(1600, 900, Stacked, Compact, false) != 180 {
		t.Error("cell row floors")
	}
	if MinExtent(1600, 900, Stacked, Large, false) != 450 || MinExtent(1600, 900, Side, Large, false) != 1040 {
		t.Error("large")
	}
}

func TestOKRejects(t *testing.T) {
	if OK(Rect{0, 15, 80, 8}, 80, 23, Stacked, Balanced, true) {
		t.Error("too short")
	}
	if OK(Rect{0, 10, 80, 20}, 80, 23, Stacked, Balanced, true) {
		t.Error("outside")
	}
	if !OK(Rect{0, 0, 80, 23}, 80, 23, Stacked, Off, true) || OK(Rect{0, 4, 80, 19}, 80, 23, Stacked, Off, true) {
		t.Error("off fills the area")
	}
	for _, st := range []State{Compact, Balanced, Large, Expanded, Off} {
		r := Compute(80, 23, Stacked, st, 1, true)
		if !OK(r.Textport, 80, 23, Stacked, st, true) {
			t.Errorf("computed rect illegal in %s", st)
		}
	}
}

func TestViewStatePersistenceAndSetting(t *testing.T) {
	v := NewViewWith(false, Compact)
	if v.State() != Compact {
		t.Fatal("resting size")
	}
	v.Event(EvLog)
	for _, e := range []string{EvConsoleSwitch, EvContextPush, EvThemeChange, EvContextPop, EvData, "setting:large"} {
		if v.Event(e) != Expanded {
			t.Fatalf("%s changed the state", e)
		}
	}
	if v.Event(EvLog) != Large {
		t.Error("returns to the player's current setting")
	}
	if v.Event(EvScreen) != Off || v.Event(EvLog) != Large {
		t.Error("LOG while off restores the screen")
	}
	if v.DataApplied != 1 {
		t.Error("data not counted")
	}
}

func TestTweenHelpers(t *testing.T) {
	if p := PlanTween(false, false, false, false, false); p != (Plan{320, 0, "inOutCubic"}) {
		t.Error(p)
	}
	if p := PlanTween(true, true, false, false, false); p != (Plan{300, 4, "linear"}) {
		t.Error(p)
	}
	if p := PlanTween(true, false, false, true, false); p != (Plan{0, 1, "none"}) {
		t.Error("slow terminal")
	}
	if Ease("inOutCubic", 0.25) != 0.0625 || Ease("inOutCubic", 0.5) != 0.5 || Ease("linear", 0.3) != 0.3 {
		t.Error("ease")
	}
	from, to := Rect{0, 12, 80, 11}, Rect{0, 4, 80, 19}
	fr := CellFrames(from, to, 4)
	if len(fr) != 4 || fr[3] != to {
		t.Fatal(fr)
	}
	for _, r := range fr { // every intermediate lies inside the area (y >= 0, bottom <= 23)
		if r[1] < 0 || r[1]+r[3] > 23 {
			t.Errorf("outside: %v", r)
		}
	}
	if PanelsOpacity(0.25, true) != 0.75 || PanelsOpacity(0.25, false) != 0.25 {
		t.Error("opacity")
	}
}
