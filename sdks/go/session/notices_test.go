package session

import (
	"testing"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/ambient"
	"github.com/itsnotyoutoday/cmcp/sdks/go/fetch"
	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
	"github.com/itsnotyoutoday/cmcp/sdks/go/notice"
	"github.com/itsnotyoutoday/cmcp/sdks/go/pulse"
	"github.com/itsnotyoutoday/cmcp/sdks/go/shake"
)

func TestNoticeLifecycle(t *testing.T) {
	c := NewClient(Config{Name: "t", Version: "1", Kind: "gui"})
	ref := msg.PackRef{ID: "frontier", Kind: "theme", Version: "2.0.0"}
	c.PackProgress(t0, ref, 50, 100)
	n := c.Notice(t0)
	if n == nil || n.Text != "Downloading frontier theme pack" || n.Line() != "Downloading frontier theme pack 50%" {
		t.Fatal(n)
	}
	c.PackFailed(t0.Add(1), ref, "hash mismatch")
	if n = c.Notice(t0.Add(2)); n.State != notice.Failed || n.Text != "Could not download frontier theme pack: hash mismatch, using built-in" {
		t.Fatal(n)
	}
	if d := c.PackVerified(t0, ref, "game.example", fetch.EventMajorBump); d.Action != fetch.ConsentApply || !d.Notice {
		t.Fatal(d)
	}
	c.Tick(t0.Add(2e9))
	if u := c.UI(); u.Notice == nil || u.Notice.Text != "Accepted interface pack frontier 2.0.0 from game.example" {
		t.Fatal(u.Notice)
	}
	c2 := NewClient(Config{PackConsent: fetch.ConsentNever})
	if d := c2.PackVerified(t0, ref, "h", fetch.EventFirstUse); d.Action != fetch.ConsentRefuse {
		t.Fatal(d)
	}
}

func TestPulseRestartsOnAlertChange(t *testing.T) {
	c := NewClient(Config{Name: "t", Version: "1", Kind: "tui"})
	c.SetPulse(&PulseConfig{Class: "cell", Tuning: pulse.Default(), Mode: "full"})
	c.m.OnConsole(&msg.Console{Rev: 1, Ship: msg.ShipInfo{ID: "s", Epoch: 1}}, t0) // aboard
	c.alert, c.alertSince = "red", t0
	if st := c.Pulse(t0.Add(400e6)); !st.Active || st.Phase != "on" {
		t.Fatal(st)
	}
	if st := c.Pulse(t0.Add(600e6)); st.Phase != "dim" {
		t.Fatal(st)
	}
	c.Tick(t0.Add(600e6))
	r := c.UI().Rev
	c.Tick(t0.Add(700e6))
	if c.UI().Rev != r {
		t.Fatal("no phase flip, no repaint")
	}
	c.Tick(t0.Add(1100e6))
	if c.UI().Rev == r {
		t.Fatal("phase flip must dirty the UI")
	}
}

func TestHitShakeAndAmbient(t *testing.T) {
	c := NewClient(Config{Name: "t", Version: "1", Kind: "tui"})
	c.SetShake(&ShakeConfig{Class: "cell", Tuning: shake.Default()})
	c.SetAmbient(&AmbientConfig{Tuning: ambient.Default(), RecolourMode: "edge", ThemeEdge: "#ff7a3a"})
	c.m.OnConsole(&msg.Console{Rev: 1, Ship: msg.ShipInfo{ID: "s", Epoch: 1}}, t0) // aboard
	c.alert, c.alertSince = "red", t0
	if l := c.Ambient(t0); l.Edge != "#ff7a3a" {
		t.Fatal(l)
	}
	f := false
	c.m.OnContext(&msg.Context{Rev: 2, Ship: msg.ContextShip{ID: "s", Epoch: 1}, Op: "push", Context: &msg.ContextEntry{Key: "room:x", Kind: "room", ID: "x", Screen: "std.command", Ambient: &f}}, t0)
	if l := c.Ambient(t0); l.Edge != "" {
		t.Fatal("context opted out", l)
	}
	hit := func(now time.Time, data map[string]any) {
		c.mu.Lock()
		c.onHit(now, &msg.Event{Type: "hit", Data: data})
		c.mu.Unlock()
	}
	hit(t0, map[string]any{"cid": "other", "strength": 1.0})
	if c.Shake(t0).Active {
		t.Fatal("not our ship")
	}
	hit(t0, map[string]any{"cid": "self", "strength": 1.0, "facing": "port"})
	if st := c.Shake(t0.Add(150e6)); !st.Active || st.Step != [2]int{-1, 0} || st.Index != 1 {
		t.Fatal(st)
	}
	r := c.UI().Rev
	c.Tick(t0.Add(50e6))
	c.Tick(t0.Add(150e6))
	if c.UI().Rev == r {
		t.Fatal("cell step must dirty the UI")
	}
	if c.Shake(t0.Add(time.Second)).Active {
		t.Fatal("shake over")
	}
}
