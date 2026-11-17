package pack

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/frame"
	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
	"github.com/itsnotyoutoday/cmcp/sdks/go/session"
)

// helmClient returns a READY client manning the navigation console with the full catalogue and a
// contact 17 in Space.Contacts.
func helmClient(t *testing.T) (*session.Client, time.Time) {
	t.Helper()
	now := time.Unix(1_000_000, 0)
	raw, err := os.ReadFile("../../../examples/commands.catalogue.json")
	if err != nil {
		t.Fatal(err)
	}
	var cs []msg.CommandSpec
	if err := json.Unmarshal(raw, &cs); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range cs {
		names = append(names, c.Name)
	}
	c := session.NewClient(session.Config{Name: "t", Version: "1", Kind: "headless"})
	send := func(pkg string, v any) {
		b, _ := json.Marshal(v)
		c.Receive(now, frame.Frame{Package: pkg, Payload: b})
	}
	c.TelnetEvent(session.WillGMCP, now)
	send(msg.PkgServer, msg.Server{Proto: []int{1}, Server: "x", Max: 65536})
	send(msg.PkgWelcome, msg.Welcome{Proto: 1, Session: "s", Packages: []string{}, Commands: cs})
	send(msg.PkgConsole, msg.Console{Rev: 1, Ship: msg.ShipInfo{ID: "s", Epoch: 1}, Console: &msg.ConsoleRef{ID: "navigation", Name: "Nav"},
		Screen: "std.helm", Commands: names, Subscribe: []msg.SubSpec{{Pkg: "Space.Contacts"}, {Pkg: "Space.Nav"}}})
	send("Space.Contacts", msg.Data{Seq: 1, Ship: "s", Epoch: 1, Full: true, D: json.RawMessage(`{"contacts":{"17":{"cid":17,"name":"Vulcan"}}}`)})
	c.Drain()
	return c, now
}

func TestHelmControlsFallbackResolution(t *testing.T) {
	scr := Builtin("std.helm")
	env := &Env{Docs: map[string]any{}, UI: map[string]any{}}
	// a client that lists no joystick gets helm-controls (the default Caps: core widgets only)
	n := scr.Bind(env, Caps{}).Find("stick")
	if n == nil || n.Widget != "helm-controls" {
		t.Fatalf("no-joystick client: %+v", n)
	}
	// a pointer client that implements it keeps the joystick
	n = scr.Bind(env, Caps{Has: func(w string) bool { return w == "joystick" || IsCoreWidget(w) }}).Find("stick")
	if n.Widget != "joystick" {
		t.Errorf("joystick client: %s", n.Widget)
	}
	if !IsCoreWidget("helm-controls") || IsCoreWidget("joystick") {
		t.Error("core flags: helm-controls core, joystick optional")
	}
}

func TestHelmControlsEvents(t *testing.T) {
	c, now := helmClient(t)
	scr := Builtin("std.helm")
	ui := c.UI()
	ui2 := map[string]any{}
	env := EnvFromUI(ui, ui2)
	n := scr.Bind(env, Caps{}).Find("stick")
	if !n.Enabled {
		t.Fatal("helm controls disabled for a navigation console")
	}
	cases := []struct {
		event string
		value any
		cmd   string
		echo  string
	}{
		{"heading", map[string]any{"az": 90.0, "mark": -10.0}, "helm.heading", "heading 90 -10"},
		{"speed", 50.0, "helm.speed", "speed 50"},
		{"warp", 4.0, "helm.warp", "warp 4"},
		{"stop", nil, "helm.stop", "stop"},
		{"engage", "warp", "nav.engage", "engage warp"},
		{"course", 17.0, "nav.plot_to", "plot to 17"},
		{"dock", 17.0, "helm.dock", "dock 17"},
		{"undock", nil, "helm.undock", "undock"},
	}
	for i, tc := range cases {
		later := now.Add(time.Duration(i) * time.Second)
		res := n.Node.Perform(tc.event, tc.value, env, ui2, c, later)
		if len(res.Errs) != 0 || len(res.Tickets) != 1 {
			t.Errorf("%s: %+v", tc.event, res)
			continue
		}
		if res.Tickets[0].Cmd != tc.cmd || res.Tickets[0].Echo != tc.echo {
			t.Errorf("%s: cmd %s echo %q, want %s %q", tc.event, res.Tickets[0].Cmd, res.Tickets[0].Echo, tc.cmd, tc.echo)
		}
		out := c.Drain()
		if len(out.Frames) != 1 || out.Frames[0].Package != msg.PkgCmd {
			t.Errorf("%s: frames %+v", tc.event, out.Frames)
		}
	}
	// invalid values never reach the wire
	for _, bad := range []struct {
		event string
		value any
	}{{"heading", map[string]any{"az": 400.0, "mark": 0.0}}, {"speed", 101.0}, {"engage", "hyper"}, {"course", 99.0}} {
		res := n.Node.Perform(bad.event, bad.value, env, ui2, c, now.Add(time.Hour))
		if len(res.Errs) != 1 || len(res.Tickets) != 0 {
			t.Errorf("%s %v accepted: %+v", bad.event, bad.value, res)
		}
	}
	if len(c.Drain().Frames) != 0 {
		t.Error("invalid helm command sent")
	}
}
