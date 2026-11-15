package session

import (
	"testing"

	"github.com/itsnotyoutoday/cmcp/fetch"
	"github.com/itsnotyoutoday/cmcp/msg"
	"github.com/itsnotyoutoday/cmcp/notice"
	"github.com/itsnotyoutoday/cmcp/pulse"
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
