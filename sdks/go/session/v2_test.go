package session

import (
	"encoding/base64"
	"encoding/json"
	"github.com/itsnotyoutoday/cmcp/sdks/go/fetch"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/defs"
	"github.com/itsnotyoutoday/cmcp/sdks/go/frame"
	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
)

const testDefJSON = `{"context_types":{"ship.console":{"layout":"by:console","priority":100,"scope":"ship"},"ship.room":{"ambient":true,"layout":"std.shiproom","priority":50,"scope":"ship"},"world.place":{"ambient":false,"layout":"fspace-concourse/concourse","layouts":["fspace-concourse/concourse","fspace-concourse/concourse-compact"],"priority":20,"scope":"world"}},"format":1,"id":"fspace","packages":{"Space.Power":{"scope":"ship"},"Space.Ship.Status":{"always":true,"scope":"ship"}},"scopes":{"ship":{"owner":{"epoch":true,"id":"id"},"title":"aboard a ship"},"world":{"owner":{"fixed":"testgame"},"title":"in the world"}},"version":"2.0.0"}`

func v2client(t *testing.T) (*Client, time.Time) {
	t.Helper()
	now := time.Unix(1700000000, 0)
	c := NewClient(Config{Name: "t", Version: "1", Kind: "tty", Protos: []int{2}, Render: &msg.Render{Kind: "cell"}, Surfaces: []string{"screen", "panel"}})
	c.TelnetEvent(WillGMCP, now)
	o := c.Drain()
	if len(o.Frames) != 2 || o.Frames[1].Package != msg.PkgCoreSupportsSet {
		t.Fatalf("gate frames: %+v", o.Frames)
	}
	if g := o.Frames[1].Payload.([]string); len(g) != 1 || g[0] != "Cobra 2" {
		t.Fatalf("gate %v", g)
	}
	return c, now
}

func send2(c *Client, now time.Time, pkg string, v any) {
	b, _ := json.Marshal(v)
	c.Receive(now, frame.Frame{Package: pkg, Payload: b})
}

func TestV2DefinitionFlow(t *testing.T) {
	c, now := v2client(t)
	sha := defs.Hash([]byte(testDefJSON))
	ref := msg.DefRef{ID: "fspace", Version: "2.0.0", SHA256: sha, Size: len(testDefJSON)}
	send2(c, now, msg.PkgServer, msg.Server{Proto: []int{2}, Server: "Evennia", Max: 16384, Def: &ref})
	o := c.Drain()
	if len(o.Frames) != 1 || o.Frames[0].Package != msg.PkgHello {
		t.Fatalf("want Hello, got %+v", o.Frames)
	}
	h := o.Frames[0].Payload.(msg.Hello)
	if h.Proto != 2 || h.Context || len(h.Render.Surfaces) != 2 {
		t.Fatalf("hello %+v", h)
	}
	send2(c, now, msg.PkgWelcome, msg.WelcomeV2{Proto: 2, Session: "s-1", Commands: []msg.CommandSpec{{Name: "world.board", Args: map[string]msg.ArgSpec{}}}, Def: &ref,
		Assets: &msg.Assets{Origin: "https://127.0.0.1:4443", Routes: map[string]string{"definition": "https://127.0.0.1:8443/cmcp/v1"}}})
	o = c.Drain()
	if len(o.Frames) != 1 || o.Frames[0].Package != msg.PkgDefsGet {
		t.Fatalf("want Defs.Get, got %+v", o.Frames)
	}
	// a Ref off the announced route is refused
	send2(c, now, msg.PkgDefsRef, msg.DefsRef{ID: "fspace", Version: "2.0.0", SHA256: sha, Size: 10, URL: "https://evil.example/cmcp/v1/blob/" + sha})
	o = c.Drain()
	for _, n := range o.Notes {
		if n.Kind == NoteDefFetch {
			t.Fatal("off-route ref accepted")
		}
	}
	if !c.UI().TextClient {
		t.Fatal("want text client after refused ref")
	}
	// the right route
	c2, now := v2client(t)
	send2(c2, now, msg.PkgServer, msg.Server{Proto: []int{2}, Max: 16384, Def: &ref})
	send2(c2, now, msg.PkgWelcome, msg.WelcomeV2{Proto: 2, Session: "s-1", Commands: []msg.CommandSpec{}, Def: &ref,
		Assets: &msg.Assets{Origin: "https://127.0.0.1:4443", Routes: map[string]string{"definition": "https://127.0.0.1:8443/cmcp/v1"}}})
	c2.Drain()
	send2(c2, now, msg.PkgDefsRef, msg.DefsRef{ID: "fspace", Version: "2.0.0", SHA256: sha, Size: len(testDefJSON), URL: "https://127.0.0.1:8443/cmcp/v1/blob/" + sha})
	var fetched bool
	for _, n := range c2.Drain().Notes {
		if n.Kind == NoteDefFetch && n.Blob.Kind == "definition" {
			fetched = true
		}
	}
	if !fetched {
		t.Fatal("no NoteDefFetch")
	}
	// bad bytes: text client
	if err := c2.DefinitionAvailable(now, []byte(testDefJSON+" ")); err == nil {
		t.Fatal("hash mismatch accepted")
	}
	if u := c2.UI(); !u.TextClient || u.TextReason != "hash" {
		t.Fatalf("ui %+v", u.TextReason)
	}
	// good bytes
	if err := c2.DefinitionAvailable(now, []byte(testDefJSON)); err != nil {
		t.Fatal(err)
	}
	o = c2.Drain()
	if len(o.Frames) != 1 || o.Frames[0].Package != msg.PkgDefsHave {
		t.Fatalf("want Have, got %+v", o.Frames)
	}
	u := c2.UI()
	if u.TextClient || u.Def == nil || u.Def.SHA256 != sha || u.Scopes["world"].Owner == nil || u.HasOwner("ship") {
		t.Fatalf("ui after defs: %+v", u.Scopes)
	}
	// world place with no ship; then boarding; ambient follows the type
	send2(c2, now, msg.PkgContext, msg.ContextV2{Rev: 1, Op: "push", Context: &msg.ContextEntryV2{Key: "place:concourse", Ctx: 1, Type: "world.place", ID: "concourse",
		Data: json.RawMessage(`{"title":"Concourse"}`)}})
	u = c2.UI()
	if u.CtxType != "world.place" || u.CtxLayout != "fspace-concourse/concourse" || u.CtxAmbient || u.CtxData["title"] != "Concourse" || u.CtxSurface != "screen" {
		t.Fatalf("active %+v", u)
	}
	if d := u.CtxLocal()["data"].(map[string]any); d["title"] != "Concourse" {
		t.Fatalf("ctx local %v", u.CtxLocal())
	}
	send2(c2, now, msg.PkgScope, msg.Scope{Rev: 2, Scope: "ship", Owner: &msg.ScopeOwner{ID: "ss-a", Epoch: 1}})
	send2(c2, now, msg.PkgContext, msg.ContextV2{Rev: 3, Op: "push", Context: &msg.ContextEntryV2{Key: "room:shiproom", Ctx: 2, Type: "ship.room", ID: "shiproom",
		Subscribe: []msg.SubSpec{{Pkg: "Space.Power"}}}})
	send2(c2, now, "Space.Ship.Status", msg.DataV2{Seq: 1, Scope: "ship", Owner: "ss-a", Epoch: 1, Full: true, D: json.RawMessage(`{"alert":"red"}`)})
	u = c2.UI()
	if u.CtxType != "ship.room" || !u.CtxAmbient || !u.Ambience || u.Alert != "red" || !u.HasOwner("ship") || !u.Aboard() {
		t.Fatalf("aboard %+v alert=%q", u.CtxType, u.Alert)
	}
	// the ship leaves: world place shows again, ship data gone, world untouched
	send2(c2, now, msg.PkgScope, msg.Scope{Rev: 4, Scope: "ship"})
	u = c2.UI()
	if u.CtxType != "world.place" || u.HasOwner("ship") || len(u.Docs) != 0 || u.Alert != "" || !u.HasOwner("world") {
		t.Fatalf("left %+v %v", u.CtxType, u.Docs)
	}
	// Cobra.Layout
	send2(c2, now, msg.PkgLayout, msg.Layout{Rev: 5, Key: "place:concourse", Ctx: 1, Layout: "fspace-concourse/concourse-compact"})
	if l := c2.UI().CtxLayout; l != "fspace-concourse/concourse-compact" {
		t.Fatalf("layout %s", l)
	}
}

func TestV2InlineDefinitionAndSilentServer(t *testing.T) {
	c, now := v2client(t)
	sha := defs.Hash([]byte(testDefJSON))
	ref := msg.DefRef{ID: "fspace", Version: "2.0.0", SHA256: sha, Size: len(testDefJSON)}
	send2(c, now, msg.PkgServer, msg.Server{Proto: []int{2}, Max: 16384, Def: &ref})
	send2(c, now, msg.PkgWelcome, msg.WelcomeV2{Proto: 2, Session: "s-1", Commands: []msg.CommandSpec{}, Def: &ref})
	c.Drain()
	half := len(testDefJSON) / 2
	for i, part := range []string{testDefJSON[:half], testDefJSON[half:]} {
		send2(c, now, msg.PkgDefsData, msg.DefsData{ID: "fspace", Version: "2.0.0", SHA256: sha, Part: i + 1, Parts: 2, Data: base64.StdEncoding.EncodeToString([]byte(part))})
	}
	if u := c.UI(); u.Def == nil || u.TextClient {
		t.Fatal("inline definition not applied")
	}
	// silent server: a notice after cmcp_wait
	s, now := v2client(t)
	s.Tick(now.Add(2 * time.Second))
	if n := s.Notice(now.Add(2 * time.Second)); n != nil {
		t.Fatalf("early notice %v", n)
	}
	s.Tick(now.Add(4 * time.Second))
	if n := s.Notice(now.Add(4 * time.Second)); n == nil || n.Text != NoticeV1OnlyText {
		t.Fatalf("want v1-only notice, got %v", n)
	}
	// a v1-only server answering: Bye + notice
	v, now := v2client(t)
	send2(v, now, msg.PkgServer, msg.Server{Proto: []int{1}, Max: 16384})
	o := v.Drain()
	if len(o.Frames) != 1 || o.Frames[0].Package != msg.PkgBye {
		t.Fatalf("frames %+v", o.Frames)
	}
	if n := v.Notice(now); n == nil || n.Text != NoticeV1OnlyText {
		t.Fatalf("notice %v", n)
	}
}

func TestV2LateServerAfterWait(t *testing.T) {
	c, now := v2client(t)
	c.Tick(now.Add(5 * time.Second))
	send2(c, now.Add(6*time.Second), msg.PkgServer, msg.Server{Proto: []int{2}, Max: 16384})
	if o := c.Drain(); len(o.Frames) != 1 || o.Frames[0].Package != msg.PkgHello {
		t.Fatalf("late Server not honoured: %+v", o.Frames)
	}
}

// pump moves frames between a client and a server until both are quiet.
func pump(t *testing.T, c *Client, s *Server, now time.Time) {
	t.Helper()
	for i := 0; i < 20; i++ {
		busy := false
		for _, f := range c.Drain().Frames {
			busy = true
			b, _ := json.Marshal(f.Payload)
			s.Receive(now, frame.Frame{Package: f.Package, Payload: b})
		}
		for _, f := range s.Drain().Frames {
			busy = true
			b, _ := json.Marshal(f.Payload)
			c.Receive(now, frame.Frame{Package: f.Package, Payload: b})
		}
		if !busy {
			return
		}
	}
}

func TestV2ClientServerLoop(t *testing.T) {
	now := time.Unix(1700000000, 0)
	sha := defs.Hash([]byte(testDefJSON))
	srv := NewServer(ServerConfig{Protos: []int{2}, Server: "ref", Definition: &ServedDefinition{
		Ref: msg.DefRef{ID: "fspace", Version: "2.0.0", SHA256: sha, Size: len(testDefJSON)}, Bytes: []byte(testDefJSON)}})
	srv.TelnetEvent(DoGMCP)
	c := NewClient(Config{Name: "t", Version: "1", Kind: "tty", Protos: []int{2}})
	c.TelnetEvent(WillGMCP, now)
	pump(t, c, srv, now)
	if u := c.UI(); u.Def == nil || u.State != StateReady {
		t.Fatalf("no definition: %+v", u.State)
	}
	if !srv.DefsReady() {
		t.Fatal("server never got Have")
	}
	srv.SetScope("ship", &msg.ScopeOwner{ID: "ss-a", Epoch: 2})
	srv.SendContext(msg.ContextV2{Op: "push", Context: &msg.ContextEntryV2{Key: "room:bridge", Ctx: 1, Type: "ship.room", ID: "bridge", Subscribe: []msg.SubSpec{{Pkg: "Space.Power"}}}})
	srv.PushScoped("ship", "Space.Power", true, map[string]any{"x": 1})
	pump(t, c, srv, now)
	u := c.UI()
	if u.CtxType != "ship.room" || u.Owner("ship").EpochOrOne() != 2 || u.Docs["Space.Power"] == nil {
		t.Fatalf("state %+v %v", u.CtxType, u.Docs)
	}
	// a v1-only client gets nothing from a v2-only server
	s2 := NewServer(ServerConfig{Protos: []int{2}})
	s2.TelnetEvent(DoGMCP)
	s2.Receive(now, frame.Frame{Package: msg.PkgCoreSupportsSet, Payload: json.RawMessage(`["Cobra 1"]`)})
	if len(s2.Drain().Frames) != 0 {
		t.Fatal("v2-only server answered a v1 client")
	}
}

// The real testgame definition (generated by world/cmcp/defs.py build_definition) and its real message shapes.
func TestRealTestgameDefinition(t *testing.T) {
	raw, err := os.ReadFile("testdata/testgame-definition.json")
	if err != nil {
		t.Fatal(err)
	}
	d, err := defs.Parse(raw, "")
	if err != nil {
		t.Fatal(err)
	}
	if d.ContextTypes["ship.console"].AmbientOn() != true || d.ContextTypes["world.place"].AmbientOn() || d.ContextTypes["ship.away"].AmbientOn() {
		t.Fatal("ambient flags")
	}
	m := NewModelV2()
	if acts := m.ApplyDefinition(d); len(acts) != 2 || acts[0] != "set_owner:world:testgame:1" {
		t.Fatalf("apply %v", acts)
	}
	dec := func(pkg, body string) any {
		v, err := msg.DecodeV2(pkg, json.RawMessage(body), func(p string) bool { return d.HasPackage(p) })
		if err != nil {
			t.Fatalf("%s: %v", pkg, err)
		}
		return v
	}
	now := time.Unix(1700000000, 0)
	m.OnScope(dec(msg.PkgScope, `{"rev":1,"scope":"ship","owner":null}`).(*msg.Scope))
	acts := m.OnContext(dec(msg.PkgContext, `{"rev":2,"op":"push","reason":"entered","context":{"key":"place:concourse","ctx":1,"type":"world.place","scope":"world","id":"concourse","name":"Spacedock Concourse","commands":["world.board","world.home"],"data":{"title":"Spacedock Concourse"}}}`).(*msg.ContextV2), now)
	if m.ActiveLayout() != "fspace-concourse/concourse" || len(acts) != 2 || m.AmbientActive() {
		t.Fatalf("place %v %s", acts, m.ActiveLayout())
	}
	m.OnScope(dec(msg.PkgScope, `{"rev":3,"scope":"ship","owner":{"id":"ss-booty-king","epoch":3,"name":"SS Booty King","theme":"ops"}}`).(*msg.Scope))
	m.OnContext(dec(msg.PkgContext, `{"rev":4,"op":"set","reason":"boarded","stack":[
	 {"key":"room:shiproom","ctx":2,"type":"ship.shiproom","id":"shiproom","layout":"std.shiproom","subscribe":[{"pkg":"Space.Power","rate_ms":500}]},
	 {"key":"console","ctx":3,"type":"ship.console","id":"helm","name":"Helm","layout":"fspace-std/helm","priority":100,"subscribe":[{"pkg":"Space.Nav","rate_ms":250}],"commands":["helm.stick"]},
	 {"key":"place:concourse","ctx":1,"type":"world.place","scope":"world","id":"concourse"}]}`).(*msg.ContextV2), now)
	if m.ActiveLayout() != "fspace-std/helm" || !m.AmbientActive() || m.ActiveScope() != "ship" {
		t.Fatalf("aboard %s", m.ActiveLayout())
	}
	_, rs := m.OnData("Space.Nav", dec("Space.Nav", `{"seq":1,"scope":"ship","owner":"ss-booty-king","epoch":3,"full":true,"d":{"x":1}}`).(*msg.DataV2), now)
	if rs != nil || m.Store().Doc("Space.Nav") == nil {
		t.Fatal("nav data")
	}
	if a, _ := m.OnData("Space.Nav", dec("Space.Nav", `{"seq":2,"scope":"ship","owner":"ss-booty-king","epoch":2,"full":true,"d":{"x":2}}`).(*msg.DataV2), now); a[0] != ActIgnoreStaleOwn {
		t.Fatalf("stale epoch %v", a)
	}
	m.OnScope(dec(msg.PkgScope, `{"rev":5,"scope":"ship","owner":null}`).(*msg.Scope))
	if m.ActiveLayout() != "fspace-concourse/concourse" || m.HasOwner("ship") || !m.HasOwner("world") || m.Store().Doc("Space.Nav") != nil || len(m.StackKeys()) != 1 {
		t.Fatalf("left %s %v", m.ActiveLayout(), m.StackKeys())
	}
}

func TestLayoutBy(t *testing.T) {
	c, now := v2client(t)
	doc := `{"id":"g","version":"1.0.0","scopes":{"s":{"owner":{"fixed":"x"}}},"context_types":{"s.console":{"scope":"s","layout":"by:console"},"s.room":{"scope":"s","layout":"by:room"},"s.p":{"scope":"s","layout":"by:id"}}}`
	c.m2.ApplyDefinition(mustParse(t, doc))
	c.state, c.v2 = StateReady, true
	push := func(rev int, key, typ, id string) *UI {
		send2(c, now, msg.PkgContext, msg.ContextV2{Rev: rev, Op: "push", Context: &msg.ContextEntryV2{Key: key, Ctx: int64(rev), Type: typ, ID: id}})
		return c.UI()
	}
	if u := push(1, "console", "s.console", "helm"); u.LayoutBy != "console" || u.LayoutByValue != "helm" || u.LayoutFallback != "std.helm" {
		t.Fatalf("%+v", u.LayoutByValue)
	}
	if u := push(2, "room:cargo", "s.room", "cargo-bay"); u.LayoutBy != "room" || u.LayoutByValue != "cargo" {
		t.Fatalf("%+v", u.LayoutByValue)
	}
	if u := push(3, "place:x", "s.p", "lobby"); u.LayoutBy != "id" || u.LayoutByValue != "lobby" {
		t.Fatalf("%+v", u.LayoutByValue)
	}
}

func mustParse(t *testing.T, doc string) *defs.Doc {
	t.Helper()
	d, err := defs.Parse([]byte(doc), "")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestDefinitionOnlyLayoutPack(t *testing.T) {
	c, now := v2client(t)
	sha := strings.Repeat("c", 64)
	doc := `{"id":"g","version":"1.0.0","scopes":{"w":{"owner":{"fixed":"x"}}},"context_types":{"w.p":{"scope":"w","layout":"only-pack/screen"}},"layouts":[{"id":"only-pack","version":"1.2.0","sha256":"` + sha + `"}]}`
	d := mustParse(t, doc)
	c.m2.ApplyDefinition(d)
	c.v2, c.state, c.welcome = true, StateReady, &msg.Welcome{Proto: 2}
	if l := c.DefinitionLayouts(); len(l) != 1 || l[0].ID != "only-pack" || l[0].SHA256 != sha || l[0].Kind != "layout" {
		t.Fatalf("%+v", l)
	}
	if !c.WantPack("only-pack") {
		t.Fatal("WantPack does not find a definition-only pack")
	}
	send2(c, now, msg.PkgContext, msg.ContextV2{Rev: 1, Op: "push", Context: &msg.ContextEntryV2{Key: "place:a", Ctx: 1, Type: "w.p"}})
	if u := c.UI(); len(u.DefLayouts) != 1 {
		t.Fatal("UI.DefLayouts")
	}
	var wanted bool
	for _, n := range c.Drain().Notes {
		if n.Kind == NotePackWanted && n.PackRef.ID == "only-pack" {
			wanted = true
		}
	}
	if !wanted {
		t.Fatal("no NotePackWanted")
	}
	if b := fetch.BlobFor(fetch.Origin{Origin: "https://h"}, c.DefinitionLayouts()[0]); !b.AnySize {
		t.Fatal("blob should accept an unannounced size")
	}
}

func TestV2PanesAndTextport(t *testing.T) {
	now := time.Unix(1700000000, 0)
	doc := `{"id":"g","version":"1.0.0","scopes":{"w":{"owner":{"fixed":"x"}}},"context_types":{"w.place":{"scope":"w","priority":20,"layout":"p/place"},"w.briefing":{"scope":"w","priority":10,"layout":"p/brief","presentation":["dock","float","screen"],"dock":"right","resizable":true,"title":"Briefing"}}}`
	for _, tc := range []struct {
		surf      []string
		mainKey   string
		pane      string
		wantPanes int
	}{{[]string{"screen", "dock"}, "place:a", "dock", 1}, {[]string{"screen"}, "place:a", "", 0}} {
		c := NewClient(Config{Name: "t", Version: "1", Kind: "tty", Protos: []int{2}, Surfaces: tc.surf})
		c.m2.ApplyDefinition(mustParse(t, doc))
		c.v2, c.state, c.gmcpOn = true, StateReady, true
		send2(c, now, msg.PkgContext, msg.ContextV2{Rev: 1, Op: "push", Context: &msg.ContextEntryV2{Key: "place:a", Ctx: 1, Type: "w.place"}})
		send2(c, now, msg.PkgContext, msg.ContextV2{Rev: 2, Op: "push", Context: &msg.ContextEntryV2{Key: "panel:briefing", Ctx: 2, Type: "w.briefing", Data: json.RawMessage(`{"a":1}`)}})
		u := c.UI()
		if u.CtxKey != tc.mainKey || len(u.Panes[tc.pane]) != tc.wantPanes {
			t.Fatalf("%v: main %s panes %+v", tc.surf, u.CtxKey, u.Panes)
		}
		if tc.pane != "" {
			p := u.Panes["dock"][0]
			if p.Dock != "right" || !p.Resizable || p.Title != "Briefing" || !p.OmitTextport || p.Data["a"] == nil || p.Layout != "p/brief" {
				t.Fatalf("%+v", p)
			}
		}
	}
}

func TestV2CloseContextKeyAndLayouts(t *testing.T) {
	now := time.Unix(1700000000, 0)
	doc := `{"id":"g","version":"1.0.0","scopes":{"w":{"owner":{"fixed":"x"}},"ship":{"owner":{"id":"id","epoch":true}}},"context_types":{"w.place":{"scope":"w","priority":20,"layout":"p/place"},"w.briefing":{"scope":"w","priority":10,"layout":"p/brief","presentation":["dock","screen"]},"ship.console":{"scope":"ship","priority":100,"layout":"by:console","layouts":["type/a","type/b"]}}}`
	c := NewClient(Config{Name: "t", Version: "1", Kind: "tty", Protos: []int{2}, Surfaces: []string{"screen", "dock"}})
	c.m2.ApplyDefinition(mustParse(t, doc))
	c.v2, c.state, c.gmcpOn = true, StateReady, true
	send2(c, now, msg.PkgContext, msg.ContextV2{Rev: 1, Op: "push", Context: &msg.ContextEntryV2{Key: "place:a", Ctx: 1, Type: "w.place"}})
	send2(c, now, msg.PkgContext, msg.ContextV2{Rev: 2, Op: "push", Context: &msg.ContextEntryV2{Key: "panel:briefing", Ctx: 7, Type: "w.briefing"}})
	c.Drain()
	if _, err := c.CloseContextKey(now, "nope", ""); err != ErrNoSuchContext {
		t.Fatalf("want ErrNoSuchContext, got %v", err)
	}
	id, err := c.CloseContextKey(now, "panel:briefing", "")
	if err != nil {
		t.Fatal(err)
	}
	fr := c.Drain().Frames
	if len(fr) != 1 || fr[0].Package != msg.PkgContextClose {
		t.Fatalf("frames %+v", fr)
	}
	cl := fr[0].Payload.(msg.ContextCloseV2)
	if cl.Key != "panel:briefing" || cl.Ctx != 7 || cl.Type != "w.briefing" || cl.ID != id {
		t.Fatalf("%+v", cl)
	}
	send2(c, now, msg.PkgReply, msg.Reply{ID: id, OK: true})
	if u := c.UI(); len(u.Panes["dock"]) != 1 || u.CtxKey != "place:a" {
		t.Fatal("pane must stay until the game pops it")
	}
	send2(c, now, msg.PkgContext, msg.ContextV2{Rev: 3, Op: "pop", Reason: "closed", Key: "panel:briefing", Ctx: 7})
	if u := c.UI(); len(u.Panes["dock"]) != 0 || u.CtxKey != "place:a" || len(c.m2.StackKeys()) != 1 {
		t.Fatalf("pane not removed: %+v", u.Panes)
	}

	// allowed layouts: the context's own list, else the type's, else its own layout (the testgame sends layouts on every ship.console)
	send2(c, now, msg.PkgScope, msg.Scope{Rev: 4, Scope: "ship", Owner: &msg.ScopeOwner{ID: "s1", Epoch: 1}})
	send2(c, now, msg.PkgContext, msg.ContextV2{Rev: 5, Op: "push", Context: &msg.ContextEntryV2{Key: "console", Ctx: 8, Type: "ship.console", ID: "helm",
		Layout: "fspace-std/helm", Layouts: []string{"fspace-std/helm", "fspace-std/tactical", "fspace-std/power"}}})
	u := c.UI()
	if got := strings.Join(u.Layouts, ","); got != "fspace-std/helm,fspace-std/tactical,fspace-std/power" {
		t.Fatalf("layouts %s", got)
	}
	var ids []string
	for _, o := range u.Screens {
		ids = append(ids, o.ID)
	}
	if strings.Join(ids, ",") != strings.Join(u.Layouts, ",") {
		t.Fatalf("screens %v", ids)
	}
	send2(c, now, msg.PkgContext, msg.ContextV2{Rev: 6, Op: "push", Context: &msg.ContextEntryV2{Key: "console", Ctx: 9, Type: "ship.console", ID: "helm", Layout: "fspace-std/helm"}})
	if got := strings.Join(c.UI().Layouts, ","); got != "type/a,type/b" {
		t.Fatalf("type layouts %s", got)
	}
	send2(c, now, msg.PkgContext, msg.ContextV2{Rev: 7, Op: "push", Context: &msg.ContextEntryV2{Key: "place:a", Ctx: 10, Type: "w.place"}})
	c.Drain()
	send2(c, now, msg.PkgContext, msg.ContextV2{Rev: 8, Op: "pop", Key: "console", Ctx: 9})
	if got := strings.Join(c.UI().Layouts, ","); got != "p/place" {
		t.Fatalf("own layout %s", got)
	}
}

func TestV2Levels(t *testing.T) {
	now := time.Unix(1700000000, 0)
	doc := `{"id":"g","version":"1.0.0","scopes":{"w":{"owner":{"fixed":"x"}},"ship":{"owner":{"id":"id","epoch":true}}},"context_types":{"world.place":{"scope":"w","priority":20,"layout":"p/place","level":2},"world.briefing":{"scope":"w","priority":10,"layout":"p/b","level":2,"presentation":["dock","screen"]},"ship.console":{"scope":"ship","priority":100,"layout":"s/helm","level":3}}}`
	c := NewClient(Config{Name: "t", Version: "1", Kind: "tty", Protos: []int{2}, Surfaces: []string{"screen", "dock"}, LevelCap: 1})
	c.m2.ApplyDefinition(mustParse(t, doc))
	c.v2, c.state, c.gmcpOn = true, StateReady, true
	send2(c, now, msg.PkgContext, msg.ContextV2{Rev: 1, Op: "push", Context: &msg.ContextEntryV2{Key: "place:a", Ctx: 1, Type: "world.place"}})
	send2(c, now, msg.PkgContext, msg.ContextV2{Rev: 2, Op: "push", Context: &msg.ContextEntryV2{Key: "panel:briefing", Ctx: 2, Type: "world.briefing"}})
	u := c.UI()
	if u.CtxLevel != 2 || u.EffectiveLevel != 1 || u.Panes["dock"][0].Level != 2 {
		t.Fatalf("level %d eff %d pane %d", u.CtxLevel, u.EffectiveLevel, u.Panes["dock"][0].Level)
	}
	c.cfg.LevelCap = 0
	c.dirty()
	send2(c, now, msg.PkgScope, msg.Scope{Rev: 3, Scope: "ship", Owner: &msg.ScopeOwner{ID: "s", Epoch: 1}})
	send2(c, now, msg.PkgContext, msg.ContextV2{Rev: 4, Op: "push", Context: &msg.ContextEntryV2{Key: "console", Ctx: 3, Type: "ship.console", ID: "helm"}})
	if u := c.UI(); u.CtxLevel != 3 || u.EffectiveLevel != 3 {
		t.Fatalf("console %d %d", u.CtxLevel, u.EffectiveLevel)
	}
	// a context's own level wins over its type's
	send2(c, now, msg.PkgContext, msg.ContextV2{Rev: 5, Op: "push", Context: &msg.ContextEntryV2{Key: "console", Ctx: 4, Type: "ship.console", ID: "helm", Level: 1}})
	if u := c.UI(); u.CtxLevel != 1 {
		t.Fatalf("own level %d", u.CtxLevel)
	}
	for _, tc := range [][3]int{{0, 0, 3}, {3, 2, 2}, {2, 3, 2}, {1, 0, 1}, {0, 2, 2}, {9, 9, 3}} {
		if g := EffectiveLevel(tc[0], tc[1]); g != tc[2] {
			t.Errorf("EffectiveLevel(%d,%d)=%d want %d", tc[0], tc[1], g, tc[2])
		}
	}
}
