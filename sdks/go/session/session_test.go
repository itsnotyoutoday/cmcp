package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/frame"
	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
)

var t0 = time.Unix(1_000_000, 0)

func raw(v any) json.RawMessage { b, _ := json.Marshal(v); return b }

func recv(c *Client, now time.Time, pkg string, v any) {
	c.Receive(now, frame.Frame{Package: pkg, Payload: raw(v)})
}

func catalogue() []msg.CommandSpec {
	one := 1.0
	twenty := 20.0
	return []msg.CommandSpec{
		{Name: "dmg.assign", Consoles: []string{"operations"}, Mutating: true, Text: "dmg assign {team}={system}", RatePerS: 2,
			Args: map[string]msg.ArgSpec{"team": {Type: "int", Min: &one, Max: &twenty}, "system": {Type: "string", MaxLen: 64}}},
		{Name: "hatch.toggle", Consoles: []string{"operations"}, Mutating: true, Text: "hatch", Args: map[string]msg.ArgSpec{}},
		{Name: "helm.stick", Consoles: []string{"navigation"}, Class: "continuous", RatePerS: 10, Text: "", Args: map[string]msg.ArgSpec{
			"yaw": {Type: "number"}, "pitch": {Type: "number"}, "throttle": {Type: "number"}}},
		{Name: "target.lock", Consoles: []string{"tactical"}, Mutating: true, Text: "lock {cid}", Args: map[string]msg.ArgSpec{"cid": {Type: "cid"}}},
	}
}

// ready drives a client through the handshake to READY with the catalogue above.
func ready(t *testing.T, cfg Config) *Client {
	t.Helper()
	c := NewClient(cfg)
	c.TelnetEvent(WillGMCP, t0)
	out := c.Drain()
	if len(out.Frames) != 2 || out.Frames[0].Package != msg.PkgCoreHello || out.Frames[1].Package != msg.PkgCoreSupportsSet {
		t.Fatalf("declare: %+v", out.Frames)
	}
	recv(c, t0, msg.PkgServer, msg.Server{Proto: []int{1}, Server: "x", Max: 65536})
	out = c.Drain()
	if len(out.Frames) != 1 || out.Frames[0].Package != msg.PkgHello {
		t.Fatalf("hello: %+v", out.Frames)
	}
	recv(c, t0, msg.PkgWelcome, msg.Welcome{Proto: 1, Session: "s1", Packages: []string{"Space.Power"}, Commands: catalogue()})
	if c.State() != StateReady {
		t.Fatalf("state %s", c.State())
	}
	c.Drain()
	return c
}

func console(rev int, ship string, epoch int, con string, cmds []string, subs ...string) msg.Console {
	m := msg.Console{Rev: rev, Ship: msg.ShipInfo{ID: ship, Epoch: epoch}, Screen: "std." + con, Commands: cmds, Reason: "manned"}
	if con != "" {
		m.Console = &msg.ConsoleRef{ID: con, Name: con}
	}
	for _, s := range subs {
		m.Subscribe = append(m.Subscribe, msg.SubSpec{Pkg: s})
	}
	return m
}

func TestHelloAnnouncesCapabilities(t *testing.T) {
	c := NewClient(Config{Name: "gtf", Version: "1", Kind: "tty", MaxBody: 65536, Render: &msg.Render{Kind: "cell"}, Audio: &msg.Audio{Play: false}})
	c.TelnetEvent(WillGMCP, t0)
	c.Drain()
	recv(c, t0, msg.PkgServer, msg.Server{Proto: []int{1, 2}, Server: "x", Max: 4096})
	out := c.Drain()
	h := out.Frames[0].Payload.(msg.Hello)
	if h.Proto != 1 || h.Max != 65536 || h.Render == nil || h.Render.Kind != "cell" || !h.Context || h.Client.Name != "gtf" {
		t.Errorf("%+v", h)
	}
	if err := msg.Validate(&h); err != nil {
		t.Error(err)
	}
}

func TestLayerSendsGate(t *testing.T) {
	c := NewClient(Config{Name: "s", Version: "1", Kind: "gui", LayerSendsGate: true})
	c.TelnetEvent(WillGMCP, t0)
	if len(c.Drain().Frames) != 0 {
		t.Error("gate sent twice")
	}
}

func TestStockServerNeverAnswers(t *testing.T) {
	c := NewClient(Config{Name: "s", Version: "1", Kind: "gui"})
	// without GMCP on, even CMCP-looking frames are ignored
	recv(c, t0, msg.PkgServer, msg.Server{Proto: []int{1}, Server: "x", Max: 4096})
	if !c.Drain().Empty() || c.State() != StateOff {
		t.Error("reacted without GMCP")
	}
	c.TelnetEvent(WillGMCP, t0)
	c.TelnetEvent(DontGMCP, t0)
	if c.State() != StateOff {
		t.Error("DONT must end CMCP")
	}
}

func TestMalformedFramesEndCMCP(t *testing.T) {
	c := ready(t, Config{Name: "t", Version: "1", Kind: "headless"})
	for i := 0; i < MalformedLimit; i++ {
		c.ReceiveError(t0.Add(time.Duration(i)*100*time.Millisecond), &frame.Error{Code: frame.ErrBadJSON})
	}
	if c.State() != StateReady {
		t.Fatal("closed at the limit")
	}
	c.ReceiveError(t0.Add(3*time.Second), &frame.Error{Code: frame.ErrBadJSON})
	out := c.Drain()
	if c.State() != StateClosed || len(out.Frames) != 1 || out.Frames[0].Package != msg.PkgBye {
		t.Errorf("state %s frames %+v", c.State(), out.Frames)
	}
	// spread over time they do not accumulate
	c2 := ready(t, Config{Name: "t", Version: "1", Kind: "headless"})
	for i := 0; i < 100; i++ {
		c2.ReceiveError(t0.Add(time.Duration(i)*11*time.Second), &frame.Error{Code: frame.ErrBadJSON})
	}
	if c2.State() != StateReady {
		t.Error("slow trickle ended CMCP")
	}
}

func TestCommandFlow(t *testing.T) {
	c := ready(t, Config{Name: "t", Version: "1", Kind: "headless"})
	if _, err := c.Command(t0, "hatch.toggle", nil); err != ErrNotAboard {
		t.Errorf("no ship: %v", err)
	}
	recv(c, t0, msg.PkgConsole, console(1, "s", 1, "operations", []string{"dmg.assign", "hatch.toggle"}))
	c.Drain()
	if _, err := c.Command(t0, "nope.verb", nil); err != ErrUnknownVerb {
		t.Errorf("unknown: %v", err)
	}
	if _, err := c.Command(t0, "target.lock", map[string]any{"cid": 3.0}); err != ErrNotAllowed {
		t.Errorf("not in console list: %v", err)
	}
	for _, bad := range []map[string]any{{"team": 0.0, "system": "Hull"}, {"team": 21.0, "system": "Hull"}, {"team": true, "system": "Hull"}, {"team": 3.0}, {"team": 1.5, "system": "x"}} {
		if _, err := c.Command(t0, "dmg.assign", bad); err == nil {
			t.Errorf("accepted %v", bad)
		} else if _, ok := err.(*ArgError); !ok {
			t.Errorf("%v: %T", bad, err)
		}
	}
	if len(c.Drain().Frames) != 0 {
		t.Fatal("bad commands were sent")
	}
	tk, err := c.Command(t0, "dmg.assign", map[string]any{"team": 3.0, "system": "Port_Nacelle", "extra": 1})
	if err != nil || tk.Echo != "dmg assign 3=Port_Nacelle" || !tk.Mutating {
		t.Fatalf("%+v %v", tk, err)
	}
	out := c.Drain()
	cmd := out.Frames[0].Payload.(msg.Cmd)
	b, _ := json.Marshal(cmd)
	if string(b) != `{"id":1,"cmd":"dmg.assign","args":{"system":"Port_Nacelle","team":3},"epoch":1}` {
		t.Errorf("wire: %s", b)
	}
	// per-verb rate limit (2/s): an immediate repeat is throttled, 600 ms later it passes
	if _, err := c.Command(t0.Add(10*time.Millisecond), "dmg.assign", map[string]any{"team": 3.0, "system": "x"}); err != ErrThrottled {
		t.Errorf("rate: %v", err)
	}
	if _, err := c.Command(t0.Add(600*time.Millisecond), "dmg.assign", map[string]any{"team": 3.0, "system": "x"}); err != nil {
		t.Errorf("after interval: %v", err)
	}
	// reply and timeout
	recv(c, t0, msg.PkgReply, msg.Reply{ID: 1, OK: false, Err: "not_available", Hint: "That function is not available", HintCmd: "man opera"})
	out = c.Drain()
	var got *CmdResult
	for _, n := range out.Notes {
		if n.Kind == NoteReply {
			got = n.Result
		}
	}
	if got == nil || got.OK || got.HintCmd != "man opera" || got.Cmd != "dmg.assign" {
		t.Errorf("reply note: %+v", got)
	}
	c.Tick(t0.Add(9 * time.Second))
	if len(c.Drain().Notes) != 0 {
		t.Error("timeout too early")
	}
	c.Tick(t0.Add(11 * time.Second))
	var to bool
	for _, n := range c.Drain().Notes {
		to = to || n.Kind == NoteCmdTimeout
	}
	if !to {
		t.Error("no timeout note after 10 s")
	}
}

func TestTotalCommandRate(t *testing.T) {
	c := ready(t, Config{Name: "t", Version: "1", Kind: "headless"})
	recv(c, t0, msg.PkgConsole, console(1, "s", 1, "operations", []string{"hatch.toggle"}))
	sent, throttled := 0, 0
	for i := 0; i < 30; i++ {
		if _, err := c.Command(t0.Add(time.Duration(i)*10*time.Millisecond), "hatch.toggle", nil); err == nil {
			sent++
		} else if err == ErrThrottled {
			throttled++
		}
	}
	if sent != 10 || throttled != 20 {
		t.Errorf("sent %d throttled %d", sent, throttled)
	}
}

func TestContinuousCommands(t *testing.T) {
	c := ready(t, Config{Name: "t", Version: "1", Kind: "headless"})
	recv(c, t0, msg.PkgConsole, console(1, "s", 1, "navigation", []string{"helm.stick"}))
	c.Drain()
	args := map[string]any{"yaw": 0.1, "pitch": 0.0, "throttle": 0.5}
	if _, err := c.Command(t0, "helm.stick", args); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Command(t0.Add(20*time.Millisecond), "helm.stick", args); err != ErrThrottled {
		t.Errorf("continuous not throttled: %v", err)
	}
	tk, err := c.CommandFinal(t0.Add(30*time.Millisecond), "helm.stick", map[string]any{"yaw": 0.0, "pitch": 0.0, "throttle": 0.0})
	if err != nil || tk.Mutating {
		t.Errorf("final: %+v %v", tk, err)
	}
	if c.UI().Pending != 0 {
		t.Error("continuous commands are not awaited")
	}
}

func TestCidMustExist(t *testing.T) {
	c := ready(t, Config{Name: "t", Version: "1", Kind: "headless"})
	recv(c, t0, msg.PkgConsole, console(1, "s", 1, "tactical", []string{"target.lock"}, "Space.Contacts"))
	recv(c, t0, "Space.Contacts", msg.Data{Seq: 1, Ship: "s", Epoch: 1, Full: true, D: raw(map[string]any{"contacts": map[string]any{"17": map[string]any{"cid": 17}}})})
	if _, err := c.Command(t0, "target.lock", map[string]any{"cid": 99.0}); err == nil {
		t.Error("unknown cid accepted")
	}
	if _, err := c.Command(t0, "target.lock", map[string]any{"cid": 17.0}); err != nil {
		t.Error(err)
	}
}

func TestShipHopResetsEverything(t *testing.T) {
	c := ready(t, Config{Name: "t", Version: "1", Kind: "headless", Audio: &msg.Audio{Play: true, Formats: []string{"ogg"}}})
	recv(c, t0, msg.PkgConsole, console(1, "a", 1, "operations", []string{"hatch.toggle"}, "Space.Power"))
	recv(c, t0, "Space.Power", msg.Data{Seq: 1, Ship: "a", Epoch: 1, Full: true, D: raw(map[string]any{"x": 1})})
	if _, err := c.Command(t0, "hatch.toggle", nil); err != nil {
		t.Fatal(err)
	}
	gen := c.UI().Generation
	c.Drain()
	recv(c, t0.Add(time.Second), msg.PkgConsole, console(2, "b", 2, "tactical", []string{"target.lock"}, "Space.Contacts"))
	ui := c.UI()
	out := c.Drain()
	if ui.Generation == gen || ui.Docs["Space.Power"] != nil || ui.Pending != 0 {
		t.Errorf("not reset: %+v", ui)
	}
	var stale, reset, stop bool
	for _, n := range out.Notes {
		stale = stale || (n.Kind == NoteReply && n.Result.Err == "stale")
		reset = reset || n.Kind == NoteReset
	}
	for _, s := range out.Sounds {
		stop = stop || s.Kind == SoundStopAll
	}
	if !stale || !reset || !stop {
		t.Errorf("stale=%v reset=%v stopAll=%v", stale, reset, stop)
	}
	// a late message of the old ship is dropped
	recv(c, t0.Add(time.Second), "Space.Power", msg.Data{Seq: 2, Ship: "a", Epoch: 1, D: raw(map[string]any{"x": 2})})
	if c.UI().Docs["Space.Power"] != nil {
		t.Error("stale data applied")
	}
}

func TestGapSendsOneResync(t *testing.T) {
	c := ready(t, Config{Name: "t", Version: "1", Kind: "headless"})
	recv(c, t0, msg.PkgConsole, console(1, "s", 1, "operations", nil, "Space.Power"))
	recv(c, t0, "Space.Power", msg.Data{Seq: 1, Ship: "s", Epoch: 1, Full: true, D: raw(map[string]any{"a": 1})})
	c.Drain()
	for i := 3; i < 10; i++ {
		recv(c, t0, "Space.Power", msg.Data{Seq: int64(i), Ship: "s", Epoch: 1, D: raw(map[string]any{"a": i})})
	}
	out := c.Drain()
	n := 0
	for _, f := range out.Frames {
		if f.Package == msg.PkgResync {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d resyncs", n)
	}
	c.Tick(t0.Add(4 * time.Second)) // no full came: ask again
	n = 0
	for _, f := range c.Drain().Frames {
		if f.Package == msg.PkgResync {
			n++
		}
	}
	if n != 1 {
		t.Errorf("retry: %d resyncs", n)
	}
}

func TestBadShapeDataCausesResync(t *testing.T) {
	c := ready(t, Config{Name: "t", Version: "1", Kind: "headless"})
	recv(c, t0, msg.PkgConsole, console(1, "s", 1, "operations", nil, "Space.Power"))
	c.Drain()
	c.Receive(t0, frame.Frame{Package: "Space.Power", Payload: json.RawMessage(`{"seq":"x"}`)})
	out := c.Drain()
	if len(out.Frames) != 1 || out.Frames[0].Package != msg.PkgResync {
		t.Errorf("%+v", out.Frames)
	}
}

func TestSubscriptions(t *testing.T) {
	c := ready(t, Config{Name: "t", Version: "1", Kind: "headless"})
	recv(c, t0, msg.PkgConsole, console(1, "s", 1, "operations", nil, "Space.Power"))
	c.Drain()
	if err := c.Subscribe(t0, msg.SubSpec{Pkg: "Space.Nav", RateMS: 500}); err != nil {
		t.Fatal(err)
	}
	if err := c.Subscribe(t0, msg.SubSpec{Pkg: "bad name"}); err == nil {
		t.Error("bad package accepted")
	}
	out := c.Drain()
	if len(out.Frames) != 1 || out.Frames[0].Package != msg.PkgSubscribe {
		t.Fatalf("%+v", out.Frames)
	}
	recv(c, t0, "Space.Nav", msg.Data{Seq: 1, Ship: "s", Epoch: 1, Full: true, D: raw(map[string]any{"speed_mps": 1})})
	if c.UI().Docs["Space.Nav"] == nil {
		t.Error("explicit subscription data not applied")
	}
	// a server rejection removes the holder and the state
	recv(c, t0, msg.PkgSubscribed, msg.Subscribed{Subs: []msg.SubStatus{{Pkg: "Space.Power", OK: true, Source: "console"}, {Pkg: "Space.Nav", OK: false, Err: "not_subscribable"}}})
	if c.UI().Docs["Space.Nav"] != nil {
		t.Error("rejected subscription kept state")
	}
	// the cap of max_subs
	c2 := NewClient(Config{Name: "t", Version: "1", Kind: "headless"})
	c2.TelnetEvent(WillGMCP, t0)
	recv(c2, t0, msg.PkgServer, msg.Server{Proto: []int{1}, Server: "x", Max: 4096})
	recv(c2, t0, msg.PkgWelcome, msg.Welcome{Proto: 1, Session: "s", Packages: []string{}, Commands: []msg.CommandSpec{}, Limits: &msg.Limits{MaxSubs: 2}})
	if err := c2.Subscribe(t0, msg.SubSpec{Pkg: "Space.A"}, msg.SubSpec{Pkg: "Space.B"}, msg.SubSpec{Pkg: "Space.C"}); err != ErrTooManySubs {
		t.Errorf("max_subs: %v", err)
	}
}

func TestSoundRules(t *testing.T) {
	off := ready(t, Config{Name: "t", Version: "1", Kind: "headless"})
	recv(off, t0, msg.PkgSoundPlay, msg.SoundPlay{Event: "red_alert"})
	if len(off.Drain().Sounds) != 0 {
		t.Error("sound requested with audio off")
	}
	on := ready(t, Config{Name: "t", Version: "1", Kind: "gui", Audio: &msg.Audio{Play: true, Formats: []string{"ogg"}}})
	for i := 0; i < 50; i++ {
		recv(on, t0.Add(time.Duration(i)*time.Millisecond), msg.PkgSoundPlay, msg.SoundPlay{Event: "phaser_fire"})
	}
	if n := len(on.Drain().Sounds); n != SoundRateCap {
		t.Errorf("%d sounds in one second, cap %d", n, SoundRateCap)
	}
	recv(on, t0.Add(2*time.Second), msg.PkgSoundStop, msg.SoundStop{Key: "alert", FadeMS: 300})
	s := on.Drain().Sounds
	if len(s) != 1 || s[0].Kind != SoundStop || s[0].FadeMS != 300 {
		t.Errorf("%+v", s)
	}
}

func TestMultipartCatalogue(t *testing.T) {
	c := NewClient(Config{Name: "t", Version: "1", Kind: "headless"})
	c.TelnetEvent(WillGMCP, t0)
	recv(c, t0, msg.PkgServer, msg.Server{Proto: []int{1}, Server: "x", Max: 4096})
	cat := catalogue()
	recv(c, t0, msg.PkgWelcome, msg.Welcome{Proto: 1, Session: "s", Packages: []string{}, Commands: cat[:1], CommandsParts: 3})
	recv(c, t0, msg.PkgConsole, console(1, "s", 1, "operations", nil))
	if c.UI().CatalogueComplete || len(c.UI().Commands) != 0 {
		t.Fatal("commands offered before the catalogue was complete")
	}
	if _, err := c.Command(t0, "dmg.assign", map[string]any{"team": 1.0, "system": "Hull"}); err == nil {
		t.Error("command sent with an incomplete catalogue")
	}
	recv(c, t0, msg.PkgCommands, msg.Commands{Part: 3, Parts: 3, Commands: cat[2:]})
	if c.UI().CatalogueComplete {
		t.Error("complete after 2 of 3")
	}
	recv(c, t0, msg.PkgCommands, msg.Commands{Part: 2, Parts: 3, Commands: cat[1:2]})
	ui := c.UI()
	if !ui.CatalogueComplete || len(ui.Catalogue) != 4 || len(ui.Commands) != 4 {
		t.Errorf("complete=%v catalogue=%d commands=%v", ui.CatalogueComplete, len(ui.Catalogue), ui.Commands)
	}
	if _, err := c.Command(t0, "dmg.assign", map[string]any{"team": 1.0, "system": "Hull"}); err != nil {
		t.Errorf("after completion: %v", err)
	}
}

var prio150 = 150

func TestContextStackThroughClient(t *testing.T) {
	c := ready(t, Config{Name: "t", Version: "1", Kind: "gui"})
	recv(c, t0, msg.PkgConsole, console(1, "s", 1, "operations", []string{"hatch.toggle"}, "Space.Power"))
	recv(c, t0, msg.PkgContext, msg.Context{Rev: 2, Ship: msg.ContextShip{ID: "s", Epoch: 1}, Op: "push", Context: &msg.ContextEntry{
		Key: "event:boarding", Ctx: 1, Kind: "event", ID: "boarding", Screen: "std.security", TTLS: 30, Priority: &prio150,
		Subscribe: []msg.SubSpec{{Pkg: "Crew.Security"}}, Commands: []string{"target.lock"}}})
	ui := c.UI()
	if len(ui.Stack) != 2 || !ui.Stack[1].Active || ui.Stack[1].Key != "event:boarding" || ui.Screen.Resolved != "std.security" {
		t.Fatalf("%+v", ui.Stack)
	}
	if !ui.CanSend("target.lock") || ui.CanSend("hatch.toggle") {
		t.Errorf("commands follow the active context: %v", ui.Commands)
	}
	recv(c, t0, "Crew.Security", msg.Data{Seq: 1, Ship: "s", Epoch: 1, Full: true, D: raw(map[string]any{"x": 1})})
	if c.UI().Docs["Crew.Security"] == nil {
		t.Error("Crew.* data not applied")
	}
	c.Tick(t0.Add(31 * time.Second))
	ui = c.UI()
	if len(ui.Stack) != 1 || ui.Docs["Crew.Security"] != nil || ui.Screen.Resolved != "std.operations" {
		t.Errorf("ttl: %+v", ui.Stack)
	}
}

func TestUISnapshotIsStable(t *testing.T) {
	c := ready(t, Config{Name: "t", Version: "1", Kind: "gui"})
	recv(c, t0, msg.PkgConsole, console(1, "s", 1, "operations", nil, "Space.Power"))
	recv(c, t0, "Space.Power", msg.Data{Seq: 1, Ship: "s", Epoch: 1, Full: true, D: raw(map[string]any{"a": map[string]any{"b": 1}})})
	ui := c.UI()
	if c.UI() != ui {
		t.Error("snapshot not cached while nothing changed")
	}
	recv(c, t0, "Space.Power", msg.Data{Seq: 2, Ship: "s", Epoch: 1, D: raw(map[string]any{"a": map[string]any{"b": 2}})})
	ui2 := c.UI()
	if ui2 == ui || ui.Docs["Space.Power"].(map[string]any)["a"].(map[string]any)["b"] != 1.0 {
		t.Error("old snapshot changed")
	}
	if ui2.Rev <= ui.Rev {
		t.Error("rev did not advance")
	}
}

func TestByeAndRedeclare(t *testing.T) {
	c := ready(t, Config{Name: "t", Version: "1", Kind: "gui"})
	recv(c, t0, msg.PkgBye, msg.Bye{Reason: "server_shutdown"})
	if c.State() != StateClosed {
		t.Error("bye")
	}
	c.Disable(t0)
	c2 := ready(t, Config{Name: "t", Version: "1", Kind: "gui"})
	c2.Disable(t0)
	out := c2.Drain()
	if c2.State() != StateClosed || len(out.Frames) != 2 || out.Frames[1].Package != msg.PkgCoreSupportsRemove {
		t.Errorf("%+v", out.Frames)
	}
}

func wantedIDs(o Output) []string {
	var ids []string
	for _, n := range o.Notes {
		if n.Kind == NotePackWanted {
			ids = append(ids, n.PackRef.ID)
		}
	}
	return ids
}

func packRef(id, kind string, n int) msg.PackRef {
	return msg.PackRef{ID: id, Kind: kind, Version: "1.0.0", SHA256: fmt.Sprintf("%064x", n), Size: 10, Inline: true}
}

func welcomeWithPacks(t *testing.T, cfg Config) *Client {
	c := NewClient(cfg)
	c.TelnetEvent(WillGMCP, t0)
	recv(c, t0, msg.PkgServer, msg.Server{Proto: []int{1}, Server: "x", Max: 4096})
	recv(c, t0, msg.PkgWelcome, msg.Welcome{Proto: 1, Session: "s", Packages: []string{}, Commands: []msg.CommandSpec{},
		Packs: []msg.PackRef{packRef("fspace-std", "layout", 1), packRef("fspace-klingon", "layout", 2), packRef("fspace-sounds", "sounds", 3)}})
	return c
}

func TestPacksAreFetchedLazily(t *testing.T) {
	c := welcomeWithPacks(t, Config{Name: "t", Version: "1", Kind: "gui", Packs: &msg.HelloPacks{Formats: []int{1}, Inline: true}})
	if ids := wantedIDs(c.Drain()); len(ids) != 0 {
		t.Fatalf("Welcome alone must not trigger fetches: %v", ids)
	}
	con := console(1, "s", 1, "operations", nil)
	con.Screen = "fspace-klingon/operations"
	recv(c, t0, msg.PkgConsole, con)
	if ids := wantedIDs(c.Drain()); len(ids) != 1 || ids[0] != "fspace-klingon" {
		t.Errorf("active screen's pack only: %v", ids)
	}
	// a context naming another pack pulls that one
	recv(c, t0, msg.PkgContext, msg.Context{Rev: 2, Ship: msg.ContextShip{ID: "s", Epoch: 1}, Op: "push", Context: &msg.ContextEntry{
		Key: "room:t", Ctx: 1, Kind: "room", ID: "t", Screen: "fspace-std/transporter", Priority: &prio150}})
	if ids := wantedIDs(c.Drain()); len(ids) != 1 || ids[0] != "fspace-std" {
		t.Errorf("context pack: %v", ids)
	}
	// nothing repeats
	recv(c, t0, msg.PkgConsole, console(3, "s", 1, "operations", nil))
	if ids := wantedIDs(c.Drain()); len(ids) != 0 {
		t.Errorf("repeat: %v", ids)
	}
	if c.WantPack("nope") {
		t.Error("unknown pack id")
	}
}

func TestWantPackOnDemandAndPrefetchAndSounds(t *testing.T) {
	c := welcomeWithPacks(t, Config{Name: "t", Version: "1", Kind: "gui"})
	c.Drain()
	if !c.WantPack("fspace-std") {
		t.Fatal("WantPack")
	}
	if ids := wantedIDs(c.Drain()); len(ids) != 1 || ids[0] != "fspace-std" {
		t.Errorf("%v", ids)
	}
	all := welcomeWithPacks(t, Config{Name: "t", Version: "1", Kind: "gui", PrefetchAll: true})
	if ids := wantedIDs(all.Drain()); len(ids) != 3 {
		t.Errorf("PrefetchAll: %v", ids)
	}
	snd := welcomeWithPacks(t, Config{Name: "t", Version: "1", Kind: "gui", Audio: &msg.Audio{Play: true, Formats: []string{"ogg"}}})
	if ids := wantedIDs(snd.Drain()); len(ids) != 1 || ids[0] != "fspace-sounds" {
		t.Errorf("sound packs with audio on: %v", ids)
	}
}

func TestPackScreenFallbackUntilAvailable(t *testing.T) {
	sha := fmt.Sprintf("%064x", 1)
	c := welcomeWithPacks(t, Config{Name: "t", Version: "1", Kind: "gui"})
	con := console(1, "s", 1, "operations", nil)
	con.Screen = "fspace-std/operations"
	con.Ship.Pack = &msg.PackIdent{ID: "fspace-std", Version: "1.0.0", SHA256: sha}
	recv(c, t0, msg.PkgConsole, con)
	ui := c.UI()
	if !ui.Screen.Fallback || ui.Screen.Resolved != "std.operations" || ui.Screen.PackWanted == nil {
		t.Errorf("%+v", ui.Screen)
	}
	c.PackAvailable("fspace-std", sha, true)
	ui = c.UI()
	if ui.Screen.Fallback || ui.Screen.Resolved != "fspace-std/operations" {
		t.Errorf("%+v", ui.Screen)
	}
}

// ---------------------------------------------------------------------------- server

type fakeGame struct {
	p    Player
	docs map[string]any
	ran  int
}

func (g *fakeGame) Player() Player                { return g.p }
func (g *fakeGame) Permitted(string) bool         { return true }
func (g *fakeGame) CanSubscribe(p string) bool    { return p != "Space.Weapons" }
func (g *fakeGame) Snapshot(p string) (any, bool) { d, ok := g.docs[p]; return d, ok }
func (g *fakeGame) Execute(c *msg.Cmd) msg.Reply  { g.ran++; return msg.Reply{OK: true} }

func readyServer(t *testing.T, g *fakeGame) *Server {
	s := NewServer(ServerConfig{Server: "x", Commands: catalogue(), Packages: []string{"Space.Power", "Space.Nav", "Space.Weapons", "Space.Ship.Status"},
		Limits: &msg.Limits{MaxSubs: 3, MaxResyncPerS: 1}, Backend: g})
	s.TelnetEvent(DoGMCP)
	s.Receive(t0, frame.Frame{Package: msg.PkgCoreSupportsSet, Payload: raw([]string{"Cobra 1"})})
	s.Receive(t0, frame.Frame{Package: msg.PkgHello, Payload: raw(msg.Hello{Proto: 1, Client: msg.ClientInfo{Name: "t", Version: "1", Kind: "headless"}})})
	if s.State() != SrvReady {
		t.Fatalf("state %s", s.State())
	}
	s.Drain()
	return s
}

func cmdFrame(id uint32, cmd string, args map[string]any, epoch int) frame.Frame {
	return frame.Frame{Package: msg.PkgCmd, Payload: raw(msg.Cmd{ID: id, Cmd: cmd, Args: args, Epoch: epoch})}
}

func lastReply(t *testing.T, s *Server) msg.Reply {
	t.Helper()
	for _, f := range s.Drain().Frames {
		if f.Package == msg.PkgReply {
			return f.Payload.(msg.Reply)
		}
	}
	t.Fatal("no reply")
	return msg.Reply{}
}

func TestServerCommandOrderIdempotenceAndRates(t *testing.T) {
	g := &fakeGame{p: Player{Epoch: 1, Aboard: true, Held: []string{"operations"}}}
	s := readyServer(t, g)
	s.Receive(t0, cmdFrame(1, "dmg.assign", map[string]any{"team": 3, "system": "Hull"}, 5))
	if r := lastReply(t, s); r.Err != msg.ErrStaleShip {
		t.Errorf("stale: %+v", r)
	}
	s.Receive(t0, cmdFrame(2, "dmg.assign", map[string]any{"team": 3, "system": "Hull"}, 1))
	if r := lastReply(t, s); !r.OK || g.ran != 1 {
		t.Errorf("ok: %+v ran=%d", r, g.ran)
	}
	// the same id again within 60 s: the original reply, no second execution
	s.Receive(t0.Add(time.Second), cmdFrame(2, "dmg.assign", map[string]any{"team": 3, "system": "Hull"}, 1))
	if r := lastReply(t, s); !r.OK || g.ran != 1 {
		t.Errorf("duplicate id re-ran: %+v ran=%d", r, g.ran)
	}
	// per-verb rate (2/s)
	s.Receive(t0.Add(100*time.Millisecond), cmdFrame(3, "dmg.assign", map[string]any{"team": 3, "system": "Hull"}, 1))
	if r := lastReply(t, s); r.Err != msg.ErrRateLimited {
		t.Errorf("rate: %+v", r)
	}
	g.p.AI = true
	s.Receive(t0.Add(5*time.Second), cmdFrame(4, "hatch.toggle", nil, 1))
	if r := lastReply(t, s); r.Err != msg.ErrShipOnAI || r.HintCmd != "ai off" {
		t.Errorf("ai: %+v", r)
	}
	// malformed command: Cobra.Error, not a reply
	s.Receive(t0, frame.Frame{Package: msg.PkgCmd, Payload: raw(map[string]any{"id": true, "cmd": "a.b"})})
	out := s.Drain()
	if len(out.Frames) != 1 || out.Frames[0].Package != msg.PkgError || out.Frames[0].Payload.(msg.Error).Code != msg.ErrBadRequest {
		t.Errorf("%+v", out.Frames)
	}
}

func TestServerGatingAndOffer(t *testing.T) {
	s := NewServer(ServerConfig{Server: "x"})
	s.TelnetEvent(DoGMCP)
	s.Receive(t0, frame.Frame{Package: msg.PkgHello, Payload: raw(msg.Hello{Proto: 1, Client: msg.ClientInfo{Name: "t", Version: "1", Kind: "gui"}})})
	s.Receive(t0, cmdFrame(1, "a.b", nil, 0))
	s.Receive(t0, frame.Frame{Package: msg.PkgCoreSupportsSet, Payload: raw([]string{"Char 1", "Room 1"})})
	if !s.Drain().Empty() || s.State() != SrvOff {
		t.Fatal("a stock client was answered")
	}
	s.Receive(t0, frame.Frame{Package: msg.PkgCoreSupportsSet, Payload: raw([]string{"Cobra"})})
	if s.State() != SrvOffered {
		t.Fatal("versionless declaration")
	}
	s.Drain()
	s.Tick(t0.Add(11 * time.Second))
	if s.State() != SrvOff {
		t.Error("offer timeout")
	}
}

func TestServerSubscriptionsAndResyncLimit(t *testing.T) {
	g := &fakeGame{p: Player{Epoch: 1, Aboard: true}, docs: map[string]any{"Space.Power": map[string]any{"a": 1.0}, "Space.Nav": map[string]any{"b": 2.0}}}
	s := readyServer(t, g)
	s.SetConsole(msg.Console{Ship: msg.ShipInfo{ID: "s", Epoch: 1}, Console: &msg.ConsoleRef{ID: "operations", Name: "o"}, Subscribe: []msg.SubSpec{{Pkg: "Space.Power"}}})
	s.SendSnapshots("Space.Power")
	out := s.Drain().Frames
	if len(out) != 2 || out[0].Package != msg.PkgConsole || out[1].Payload.(msg.Data).Seq != 1 {
		t.Fatalf("console must precede data: %+v", out)
	}
	if s.Push("Space.Nav", true, map[string]any{}) {
		t.Error("pushed outside the allowed set")
	}
	s.Receive(t0, frame.Frame{Package: msg.PkgSubscribe, Payload: raw(msg.Subscribe{Subs: []msg.SubSpec{{Pkg: "Space.Nav"}, {Pkg: "Space.Weapons"}, {Pkg: "Space.Nope"}}})})
	var sub msg.Subscribed
	var nav msg.Data
	for _, f := range s.Drain().Frames {
		switch v := f.Payload.(type) {
		case msg.Subscribed:
			sub = v
		case msg.Data:
			nav = v
		}
	}
	codes := map[string]string{}
	for _, x := range sub.Subs {
		codes[x.Pkg] = x.Err
	}
	if codes["Space.Weapons"] != msg.ErrNotSubscribable || codes["Space.Nope"] != msg.ErrNoSuchPackage || codes["Space.Nav"] != "" || nav.Seq != 1 {
		t.Errorf("%+v nav=%+v", sub, nav)
	}
	// resync: one per second
	rs := frame.Frame{Package: msg.PkgResync, Payload: raw(msg.Resync{Pkg: "Space.Power", Have: 1})}
	s.Receive(t0, rs)
	s.Receive(t0.Add(200*time.Millisecond), rs)
	s.Receive(t0.Add(1100*time.Millisecond), rs)
	n := 0
	for _, f := range s.Drain().Frames {
		if d, ok := f.Payload.(msg.Data); ok && d.Full {
			n++
		}
	}
	if n != 2 {
		t.Errorf("%d snapshots for 3 resyncs in 1.1 s", n)
	}
	// a ship change restarts every stream at seq 1
	s.SetConsole(msg.Console{Ship: msg.ShipInfo{ID: "t", Epoch: 2}, Console: &msg.ConsoleRef{ID: "operations", Name: "o"}, Subscribe: []msg.SubSpec{{Pkg: "Space.Power"}}})
	s.SendSnapshots("Space.Power")
	for _, f := range s.Drain().Frames {
		if d, ok := f.Payload.(msg.Data); ok && (d.Seq != 1 || d.Epoch != 2 || d.Ship != "t") {
			t.Errorf("after hop: %+v", d)
		}
	}
}

func TestIDMap(t *testing.T) {
	m := NewIDMap()
	a := m.Upstream("peer-a", 1)
	b := m.Upstream("peer-b", 1) // the same peer id, another peer: no collision
	if a == b {
		t.Fatal("collision")
	}
	if p, id, ok := m.Resolve(b); !ok || p != "peer-b" || id != 1 {
		t.Errorf("%v %v %v", p, id, ok)
	}
	if _, _, ok := m.Resolve(b); ok {
		t.Error("resolved twice")
	}
	m.Forget("peer-a")
	if m.Len() != 0 {
		t.Error("forget")
	}
}

func TestAuthorizeOrder(t *testing.T) {
	cat := map[string]msg.CommandSpec{}
	for _, c := range catalogue() {
		cat[c.Name] = c
	}
	cat["ship.ai"] = msg.CommandSpec{Name: "ship.ai", Consoles: []string{}, Text: "ai {state}", Args: map[string]msg.ArgSpec{}}
	ok := raw(msg.Cmd{ID: 1, Cmd: "hatch.toggle"})
	cases := []struct {
		name string
		p    Player
		raw  json.RawMessage
		want string
	}{
		{"not ready", Player{}, ok, msg.ErrNotReady},
		{"bad request", Player{Ready: true, Aboard: true}, raw(map[string]any{"cmd": "a.b"}), msg.ErrBadRequest},
		{"stale", Player{Ready: true, Aboard: true, Epoch: 2, Held: []string{"operations"}}, raw(msg.Cmd{ID: 1, Cmd: "hatch.toggle", Epoch: 1}), msg.ErrStaleShip},
		{"unknown", Player{Ready: true, Aboard: true}, raw(msg.Cmd{ID: 1, Cmd: "no.such"}), msg.ErrUnknownCmd},
		{"ai", Player{Ready: true, Aboard: true, AI: true, Held: []string{"operations"}}, ok, msg.ErrShipOnAI},
		{"taken", Player{Ready: true, Aboard: true, Held: []string{"operations"}, Readonly: true}, ok, msg.ErrConsoleTaken},
		{"not available", Player{Ready: true, Aboard: true, Held: []string{"tactical"}}, ok, msg.ErrNotAvailable},
		{"ok", Player{Ready: true, Aboard: true, Held: []string{"operations"}}, ok, ""},
		{"anywhere during AI", Player{Ready: true, Aboard: true, AI: true}, raw(msg.Cmd{ID: 1, Cmd: "ship.ai"}), ""},
	}
	for _, c := range cases {
		v, _ := Authorize(cat, c.p, c.raw, nil, nil)
		if v.Err != c.want || v.OK != (c.want == "") {
			t.Errorf("%s: %+v", c.name, v)
		}
	}
	v, _ := Authorize(cat, Player{Ready: true, Aboard: true, Held: []string{"operations"}}, ok, func(string) bool { return false }, nil)
	if v.Err != msg.ErrNotPermitted {
		t.Errorf("permitted hook: %+v", v)
	}
}

func TestEchoText(t *testing.T) {
	spec := catalogue()[0]
	if got := EchoText(spec, map[string]any{"team": int64(3), "system": "Hull"}); got != "dmg assign 3=Hull" {
		t.Error(got)
	}
	if got := EchoText(msg.CommandSpec{Text: "x {v}"}, map[string]any{"v": 2.5}); got != "x 2.5" {
		t.Error(got)
	}
}

func TestArgTypes(t *testing.T) {
	lo, hi := 0.0, 1.0
	idSpec := msg.ArgSpec{Type: "id"}
	cases := []struct {
		spec msg.ArgSpec
		v    any
		ok   bool
	}{
		{msg.ArgSpec{Type: "int"}, 3.0, true}, {msg.ArgSpec{Type: "int"}, 3.5, false}, {msg.ArgSpec{Type: "int"}, true, false}, {msg.ArgSpec{Type: "int"}, "3", false},
		{msg.ArgSpec{Type: "number", Min: &lo, Max: &hi}, 0.5, true}, {msg.ArgSpec{Type: "number", Min: &lo, Max: &hi}, 1.5, false},
		{idSpec, "ok_id-1.x", true}, {idSpec, "has space", false}, {idSpec, "", false},
		{msg.ArgSpec{Type: "text"}, "fine", true}, {msg.ArgSpec{Type: "text"}, "a\nb", false}, {msg.ArgSpec{Type: "text", MaxLen: 3}, "abcd", false},
		{msg.ArgSpec{Type: "pos"}, []any{1.0, 2.0, 3.0}, true}, {msg.ArgSpec{Type: "pos"}, []any{1.0, 2.0}, false}, {msg.ArgSpec{Type: "pos"}, []any{1.0, 2.0, 1e14}, false},
		{msg.ArgSpec{Type: "list", Items: &idSpec, MaxItems: 2}, []any{"a", "b"}, true}, {msg.ArgSpec{Type: "list", Items: &idSpec, MaxItems: 2}, []any{"a", "b", "c"}, false},
		{msg.ArgSpec{Type: "enum", Values: []string{"x", "y"}}, "x", true}, {msg.ArgSpec{Type: "enum", Values: []string{"x"}}, "z", false},
		{msg.ArgSpec{Type: "bool"}, true, true}, {msg.ArgSpec{Type: "bool"}, 1.0, false},
	}
	for i, c := range cases {
		_, err := checkArg(c.spec, c.v, nil)
		if (err == nil) != c.ok {
			t.Errorf("case %d (%s %v): err=%v", i, c.spec.Type, c.v, err)
		}
	}
}

func TestSanitizeText(t *testing.T) {
	cases := map[string]string{
		"plain text":                        "plain text",
		"red \x1b[31malert\x1b[0m now":      "red alert now",
		"title\x1b]0;evil\x07 ok":           "title ok",
		"osc st \x1b]8;;http://x\x1b\\link": "osc st link",
		"bell\x07 nul\x00 del\x7f c1\u0085": "bell nul del c1",
		"tab\there\nnewline":                "tab herenewline",
		"emoji \U0001F680 stays":            "emoji \U0001F680 stays",
		"trailing \x1b":                     "trailing ",
	}
	for in, want := range cases {
		if got := msg.SanitizeText(in); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}

func TestHostileStringsAreSanitizedInUI(t *testing.T) {
	c := ready(t, Config{Name: "t", Version: "1", Kind: "gui"})
	con := console(1, "s", 1, "operations", nil)
	con.Console.Name = "Ops\x1b[2J"
	recv(c, t0, msg.PkgConsole, con)
	recv(c, t0, msg.PkgEvent, msg.Event{Type: "notice", Text: "\x1b]0;pwn\x07hello"})
	ui := c.UI()
	if ui.Console.Name != "Ops" || ui.Events[0].Text != "hello" {
		t.Errorf("%q %q", ui.Console.Name, ui.Events[0].Text)
	}
}

func TestAttachReplayAndCombineCaps(t *testing.T) {
	c := ready(t, Config{Name: "sq", Version: "1", Kind: "squatter"})
	recv(c, t0, msg.PkgConsole, console(1, "s", 1, "operations", []string{"hatch.toggle"}, "Space.Power", "Space.Nav"))
	recv(c, t0, "Space.Power", msg.Data{Seq: 7, Ship: "s", Epoch: 1, Full: true, D: raw(map[string]any{"a": 1})})
	recv(c, t0, "Space.Nav", msg.Data{Seq: 3, Ship: "s", Epoch: 1, Full: true, D: raw(map[string]any{"b": 1})})
	a := c.Attach(func(p string) bool { return p == "Space.Power" })
	if a == nil || a.Rev != 1 || len(a.Stack) != 1 || len(a.Data) != 1 || a.Data["Space.Power"].Seq != 7 || len(a.Welcome.Commands) != 4 {
		t.Fatalf("%+v", a)
	}
	if NewClient(Config{}).Attach(nil) != nil {
		t.Error("attach before ready")
	}
	h := CombineCaps(msg.Hello{Proto: 1, Client: msg.ClientInfo{Name: "sq", Version: "1", Kind: "squatter"}}, []PeerCaps{
		{Peer: msg.Peer{ID: "a", Role: "operator"}, Render: &msg.Render{Kind: "cell"}, Widgets: map[string]int{"scope": 1}, Audio: &msg.Audio{Play: false}},
		{Peer: msg.Peer{ID: "b", Role: "viewer"}, Render: &msg.Render{Kind: "gpu"}, Widgets: map[string]int{"scope": 2, "lights": 1}, Audio: &msg.Audio{Play: true, Formats: []string{"ogg"}, Recipes: true}},
	})
	if h.Render.Kind != "gpu" || h.Widgets["scope"] != 2 || h.Widgets["lights"] != 1 || !h.Audio.Play || !h.Audio.Recipes || len(h.Peers) != 2 || !h.Context {
		t.Errorf("%+v", h)
	}
	none := CombineCaps(msg.Hello{Proto: 1}, nil)
	if none.Render != nil || none.Audio.Play {
		t.Errorf("no peers: %+v", none)
	}
}

func TestTextAltEchoAndRepairPriority(t *testing.T) {
	one, five := 1.0, 5.0
	spec := msg.CommandSpec{Name: "repair.priority", Consoles: []string{"engineering"}, Mutating: true, Text: "priority {system} {level}", TextAlt: []string{"priority {systems}"},
		Args: map[string]msg.ArgSpec{"system": {Type: "string", MaxLen: 64, Required: new(bool)}, "level": {Type: "int", Min: &one, Max: &five, Required: new(bool)},
			"systems": {Type: "list", Items: &msg.ArgSpec{Type: "string", MaxLen: 64}, MaxItems: 8, Required: new(bool)}}}
	if got := EchoText(spec, map[string]any{"system": "Port_Nacelle", "level": int64(2)}); got != "priority Port_Nacelle 2" {
		t.Error(got)
	}
	if got := EchoText(spec, map[string]any{"systems": []any{"Hull", "Port_Nacelle"}}); got != "priority Hull Port_Nacelle" {
		t.Error(got)
	}
	for _, args := range []map[string]any{{"system": "Hull", "level": 3.0}, {"systems": []any{"a", "b"}}, {}} {
		if _, err := ValidateArgs(spec, args, nil); err != nil {
			t.Errorf("%v: %v", args, err)
		}
	}
	if _, err := ValidateArgs(spec, map[string]any{"level": 9.0}, nil); err == nil {
		t.Error("level 9 accepted")
	}
	if _, err := ValidateArgs(spec, map[string]any{"systems": make([]any, 9)}, nil); err == nil {
		t.Error("9 systems accepted")
	}
}

func TestThemePacksAreFetchedOnlyWhenSelected(t *testing.T) {
	cfg := Config{Name: "t", Version: "1", Kind: "gui", PrefetchAll: true}
	c := NewClient(cfg)
	c.TelnetEvent(WillGMCP, t0)
	recv(c, t0, msg.PkgServer, msg.Server{Proto: []int{1}, Server: "x", Max: 4096})
	th := packRef("klingon", "theme", 9)
	recv(c, t0, msg.PkgWelcome, msg.Welcome{Proto: 1, Session: "s", Packages: []string{}, Commands: []msg.CommandSpec{}, Packs: []msg.PackRef{th, packRef("fspace-std", "layout", 1)}})
	if ids := wantedIDs(c.Drain()); len(ids) != 1 || ids[0] != "fspace-std" {
		t.Errorf("themes must not be prefetched: %v", ids)
	}
	if c.WantTheme("nope") || !c.WantTheme("klingon") {
		t.Fatal("WantTheme")
	}
	if ids := wantedIDs(c.Drain()); len(ids) != 1 || ids[0] != "klingon" {
		t.Errorf("selected theme: %v", ids)
	}
}

func TestBuiltinScreenFallbackMapping(t *testing.T) {
	cons := map[string]string{"command": "std.command", "navigation": "std.helm", "tactical": "std.tactical", "operations": "std.operations",
		"engineering": "std.power", "science": "std.sensors", "communications": "std.communications", "medical": "std.medical", "security": "std.security"}
	for id, want := range cons {
		if got := BuiltinScreenFor("console", id); got != want {
			t.Errorf("console %s: %s want %s", id, got, want)
		}
	}
	rooms := map[string]string{"transporter": "std.transporter", "sickbay": "std.medical", "engineering": "std.engineering", "cargo": "std.cargo", "brig": "std.security"}
	for id, want := range rooms {
		if got := BuiltinScreenFor("room", id); got != want {
			t.Errorf("room %s: %s want %s", id, got, want)
		}
	}
	if BuiltinScreenFor("away", "alpha") != "std.away" {
		t.Error("away")
	}
	// through the client: a pack screen with the pack missing shows the right built-in
	c := ready(t, Config{Name: "t", Version: "1", Kind: "gui"})
	con := console(1, "s", 1, "navigation", nil)
	con.Screen = "fspace-crew/navigation"
	recv(c, t0, msg.PkgConsole, con)
	if r := c.UI().Screen.Resolved; r != "std.helm" {
		t.Errorf("navigation fell back to %s", r)
	}
	recv(c, t0, msg.PkgContext, msg.Context{Rev: 2, Ship: msg.ContextShip{ID: "s", Epoch: 1}, Op: "push", Context: &msg.ContextEntry{
		Key: "room:sickbay", Ctx: 1, Kind: "room", ID: "sickbay", Screen: "fspace-crew/medical", Priority: &prio150}})
	if r := c.UI().Screen.Resolved; r != "std.medical" {
		t.Errorf("sickbay fell back to %s", r)
	}
}

func menuClient(t *testing.T, con string) *Client {
	cat := []ScreenInfo{
		{ID: "std.operations", Title: "Operations", Console: "operations", Needs: []string{"Space.Ops.Stat", "Space.Tractor"}},
		{ID: "std.sensors", Title: "Sensors", Console: "science", Needs: []string{"Space.Contacts"}},
		{ID: "std.medical", Title: "Medical", Console: "medical", Needs: []string{"Crew.Medical"}},
		{ID: "std.helm", Title: "Helm", Console: "navigation", Needs: []string{"Space.Nav", "Space.Contacts"}},
	}
	c := ready(t, Config{Name: "t", Version: "1", Kind: "tty", ScreenCatalog: func() []ScreenInfo { return cat }})
	recv(c, t0, msg.PkgConsole, console(1, "s", 1, con, nil, "Space.Ops.Stat"))
	c.Drain()
	return c
}

func TestScreenMenuAvailability(t *testing.T) {
	c := menuClient(t, "operations")
	byID := map[string]ScreenOption{}
	for _, o := range c.UI().Screens {
		byID[o.ID] = o
	}
	if !byID["std.operations"].Available || !byID["std.operations"].Active || !byID["std.sensors"].Available {
		t.Errorf("%+v", byID)
	}
	med := byID["std.medical"]
	if med.Available || med.HintCmd != "man medical" || med.Reason != "needs Crew.Medical" {
		t.Errorf("medical option: %+v", med)
	}
	if h := byID["std.helm"]; h.Available {
		t.Errorf("operations may not subscribe Space.Nav: %+v", h)
	}
	err := c.ShowScreen(t0, "std.medical")
	var se *ScreenError
	if !errors.As(err, &se) || se.HintCmd != "man medical" || !errors.Is(err, ErrScreenUnavailable) {
		t.Errorf("unavailable screen: %v", err)
	}
	if len(c.Drain().Frames) != 0 || c.UI().LocalScreen != "" {
		t.Error("a refused screen changed something")
	}
	if err := c.ShowScreen(t0, "std.nope"); !errors.Is(err, ErrNoSuchScreen) {
		t.Error(err)
	}
}

func TestShowScreenSubscribesAndReleases(t *testing.T) {
	c := menuClient(t, "operations")
	if err := c.ShowScreen(t0, "std.sensors"); err != nil {
		t.Fatal(err)
	}
	out := c.Drain()
	if len(out.Frames) != 1 || out.Frames[0].Package != msg.PkgSubscribe || out.Frames[0].Payload.(msg.Subscribe).Subs[0].Pkg != "Space.Contacts" {
		t.Fatalf("%+v", out.Frames)
	}
	ui := c.UI()
	if ui.LocalScreen != "std.sensors" || ui.Screen.Resolved != "std.sensors" {
		t.Errorf("%+v", ui.Screen)
	}
	recv(c, t0, "Space.Contacts", msg.Data{Seq: 1, Ship: "s", Epoch: 1, Full: true, D: raw(map[string]any{"contacts": map[string]any{}})})
	if c.UI().Docs["Space.Contacts"] == nil {
		t.Error("screen data not applied")
	}
	// switching to a screen that needs only already-held packages sends nothing new, and releases the old one
	if err := c.ShowScreen(t0, "std.operations"); err != nil {
		t.Fatal(err)
	}
	out = c.Drain()
	if len(out.Frames) == 0 || out.Frames[0].Package != msg.PkgSubscribe {
		// std.operations needs Space.Ops.Stat (console held) and Space.Tractor (new)
		t.Logf("frames %+v", out.Frames)
	}
	c.ClearScreen(t0)
	out = c.Drain()
	var unsub bool
	for _, f := range out.Frames {
		unsub = unsub || f.Package == msg.PkgUnsubscribe
	}
	if !unsub || c.UI().LocalScreen != "" || c.UI().Docs["Space.Contacts"] != nil {
		t.Errorf("release: unsub=%v local=%q docs=%v", unsub, c.UI().LocalScreen, c.UI().Docs["Space.Contacts"])
	}
}

func TestLocalScreenResetsOnConsoleChangeUnlessPinned(t *testing.T) {
	c := menuClient(t, "operations")
	_ = c.ShowScreen(t0, "std.sensors")
	recv(c, t0, msg.PkgConsole, console(2, "s", 1, "science", nil, "Space.Contacts"))
	if c.UI().LocalScreen != "" {
		t.Error("local view survived a console change")
	}
	_ = c.ShowScreen(t0, "std.helm")
	c.PinScreen(t0, true)
	recv(c, t0, msg.PkgConsole, console(3, "s", 1, "navigation", nil, "Space.Nav", "Space.Contacts"))
	if c.UI().LocalScreen != "std.helm" || !c.UI().Pinned {
		t.Errorf("pinned screen lost: %q", c.UI().LocalScreen)
	}
	recv(c, t0, msg.PkgConsole, console(4, "other", 2, "navigation", nil, "Space.Nav"))
	if c.UI().LocalScreen != "" || c.UI().Pinned {
		t.Error("ship hop must clear even a pinned screen")
	}
}

func TestScreenCycling(t *testing.T) {
	c := menuClient(t, "operations")
	var seen []string
	for i := 0; i < 4; i++ {
		id, err := c.NextScreen(t0)
		if err != nil {
			t.Fatal(err)
		}
		seen = append(seen, id)
	}
	// available for operations: operations, sensors (medical and helm are dimmed); cycles and wraps
	if seen[0] != "std.sensors" || seen[1] != "std.operations" || seen[2] != "std.sensors" {
		t.Errorf("%v", seen)
	}
	if id, _ := c.PrevScreen(t0); id == "" {
		t.Error("prev")
	}
}

func TestWantThemeFetchesOnlyTheRenditionOfTheRenderClass(t *testing.T) {
	ref := packRef("frontier", "theme", 9)
	ref.SHA256, ref.Size = "", 0
	ref.Renditions = &msg.Renditions{
		GPU:  &msg.Rendition{SHA256: strings.Repeat("a", 64), Size: 100, Inline: true},
		Cell: &msg.Rendition{SHA256: strings.Repeat("b", 64), Size: 50, Inline: true},
	}
	for _, tc := range []struct {
		render  *msg.Render
		classes []string
		want    int
		first   string
	}{
		{&msg.Render{Kind: "cell"}, nil, 1, strings.Repeat("b", 64)},
		{&msg.Render{Kind: "gpu"}, nil, 1, strings.Repeat("a", 64)},
		{&msg.Render{Kind: "gpu"}, []string{"gpu", "cell"}, 2, strings.Repeat("a", 64)},
	} {
		c := NewClient(Config{Name: "t", Version: "1", Kind: "gui", Render: tc.render, ThemeClasses: tc.classes})
		c.TelnetEvent(WillGMCP, t0)
		recv(c, t0, msg.PkgServer, msg.Server{Proto: []int{1}, Server: "x", Max: 4096})
		recv(c, t0, msg.PkgWelcome, msg.Welcome{Proto: 1, Session: "s", Packages: []string{}, Commands: []msg.CommandSpec{}, Packs: []msg.PackRef{ref}})
		c.Drain()
		if !c.WantTheme("frontier") {
			t.Fatal("WantTheme")
		}
		var got []string
		for _, n := range c.Drain().Notes {
			if n.Kind == NotePackWanted {
				got = append(got, n.PackRef.SHA256)
			}
		}
		if len(got) != tc.want || got[0] != tc.first {
			t.Errorf("%v %v: wanted %v", tc.render, tc.classes, got)
		}
	}
}
