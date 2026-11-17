package focus

import (
	"strings"
	"testing"
	"time"
)

func TestAreas(t *testing.T) {
	m := New([]Panel{{ID: "menu", Kind: Menu, Label: "Screens"}, {ID: "contacts", Kind: List, Items: 2}, {ID: "tabs", Kind: Row, Items: 2}}, nil, "")
	m.SetNav([]NavItem{{Screen: "helm"}, {Screen: "tactical", Locked: true, Hint: "man tactical to use"}}, 0)
	now := time.Now()
	m.Key("tab", true, now)
	if h := m.Header(); !strings.HasPrefix(h, "Screens:") {
		t.Fatal(h)
	}
	if a := m.Key("up", true, now); a[0] != Ignore {
		t.Fatal(a)
	}
	m.Key("down", true, now)
	if a := m.Key("enter", true, now); a[0] != "denied:man tactical to use" {
		t.Fatal(a)
	}
	m.Key("up", true, now)
	if a := m.Key("enter", true, now); a[0] != "open:helm" || m.Area() != "contacts" {
		t.Fatal(a, m.Area())
	}
	if a := m.Key("down", true, now); a[0] != "move:+1" {
		t.Fatal(a)
	}
	if a := m.Key("down", true, now); a[0] != Ignore {
		t.Fatal(a)
	}
	m.Key("tab", true, now)
	if a := m.Key("right", true, now); a[0] != "move:+1" {
		t.Fatal(a)
	}
	if a := m.Key("tab", true, now); a[0] != "focus:menu" {
		t.Fatal(a)
	}
}
