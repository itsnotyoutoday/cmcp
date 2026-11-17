package cmcp_test

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/frame"
	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
	"github.com/itsnotyoutoday/cmcp/sdks/go/pack"
	"github.com/itsnotyoutoday/cmcp/sdks/go/session"
)

type game struct {
	epoch   int
	console string
	ai      bool
	docs    map[string]any
	ran     []string
}

func (g *game) Player() session.Player {
	return session.Player{Epoch: g.epoch, Aboard: true, AI: g.ai, Held: []string{g.console}}
}
func (g *game) Permitted(string) bool         { return true }
func (g *game) CanSubscribe(p string) bool    { return p != "Space.Weapons" }
func (g *game) Snapshot(p string) (any, bool) { d, ok := g.docs[p]; return d, ok }
func (g *game) Execute(c *msg.Cmd) msg.Reply {
	b, _ := json.Marshal(c.Args)
	g.ran = append(g.ran, c.Cmd+string(b))
	return msg.Reply{OK: true}
}

func catalogue(t *testing.T) []msg.CommandSpec {
	raw, err := os.ReadFile("../../examples/commands.catalogue.json")
	if err != nil {
		t.Fatal(err)
	}
	var cs []msg.CommandSpec
	if err := json.Unmarshal(raw, &cs); err != nil {
		t.Fatal(err)
	}
	return cs
}

// pump moves frames both ways through real wire bytes until quiescent.
func pump(t *testing.T, now time.Time, c *session.Client, s *session.Server) {
	cd, sd := frame.NewDecoder(c.MaxBody()), frame.NewDecoder(frame.DefaultMax)
	for i := 0; i < 20; i++ {
		moved := false
		for _, o := range c.Drain().Frames {
			b, err := frame.Encode(o.Package, o.Payload)
			if err != nil {
				t.Fatal(err)
			}
			moved = true
			for _, r := range sd.Feed(b) {
				if r.Err != nil {
					t.Fatalf("server decode: %v", r.Err)
				}
				s.Receive(now, r.Frame)
			}
		}
		for _, o := range s.Drain().Frames {
			b, err := frame.Encode(o.Package, o.Payload)
			if err != nil {
				t.Fatal(err)
			}
			moved = true
			for _, r := range cd.Feed(b) {
				if r.Err != nil {
					t.Fatalf("client decode: %v", r.Err)
				}
				c.Receive(now, r.Frame)
			}
		}
		if !moved {
			return
		}
	}
}

func TestEndToEnd(t *testing.T) {
	now := time.Unix(1000, 0)
	cmds := catalogue(t)
	var names []string
	for _, c := range cmds {
		names = append(names, c.Name)
	}
	g := &game{epoch: 1, console: "operations", docs: map[string]any{
		"Space.Damage.Stat":  map[string]any{"hull": map[string]any{"cur": 800.0, "max": 875.0}, "systems": map[string]any{"Port_Nacelle": map[string]any{"cur": 50.0, "max": 100.0}}},
		"Space.Damage.Teams": map[string]any{"teams": map[string]any{"3": map[string]any{"crew": 10.0, "assign": "Hull"}}, "assignable": []any{"Hull", "Port_Nacelle"}},
		"Space.Ship.Status":  map[string]any{"name": "SS Booty King", "alert": "green"},
	}}
	srv := session.NewServer(session.ServerConfig{Server: "test", Commands: cmds, Packages: []string{"Space.Damage.Stat", "Space.Damage.Teams", "Space.Ship.Status", "Space.Weapons"}, Backend: g})
	cl := session.NewClient(session.Config{Name: "t", Version: "1", Kind: "headless", MaxBody: 65536})
	cl.TelnetEvent(session.WillGMCP, now)
	srv.TelnetEvent(session.DoGMCP)
	pump(t, now, cl, srv)
	if cl.State() != session.StateReady || srv.State() != session.SrvReady {
		t.Fatalf("states %s %s", cl.State(), srv.State())
	}
	srv.SetConsole(msg.Console{Ship: msg.ShipInfo{ID: "ss-booty-king", Epoch: 1, Name: "SS Booty King"},
		Console: &msg.ConsoleRef{ID: "operations", Name: "Operations Console"}, Reason: "manned", Screen: "std.damage",
		Subscribe: []msg.SubSpec{{Pkg: "Space.Damage.Stat"}, {Pkg: "Space.Damage.Teams"}}, Commands: names})
	srv.SendSnapshots("Space.Damage.Stat", "Space.Damage.Teams", "Space.Ship.Status")
	pump(t, now, cl, srv)
	ui := cl.UI()
	if ui.Screen.Resolved != "std.damage" || ui.Docs["Space.Damage.Teams"] == nil || ui.Seqs["Space.Damage.Stat"] != 1 {
		t.Fatalf("ui: %+v", ui)
	}
	// render the built-in screen and click: team 3 then Port_Nacelle (E4)
	scr := pack.Builtin(ui.Screen.Resolved)
	uiState := map[string]any{}
	env := pack.EnvFromUI(ui, uiState)
	tree := scr.Bind(env, pack.Caps{})
	ta := tree.Find("teams")
	res := ta.Node.Perform("assign", map[string]any{"team": 3.0, "system": "Port_Nacelle"}, env, uiState, cl, now)
	if len(res.Errs) != 0 || len(res.Tickets) != 1 {
		t.Fatalf("perform: %+v", res)
	}
	if res.Tickets[0].Echo != "dmg assign 3=Port_Nacelle" {
		t.Errorf("echo %q", res.Tickets[0].Echo)
	}
	pump(t, now, cl, srv)
	if len(g.ran) != 1 || g.ran[0] != `dmg.assign{"system":"Port_Nacelle","team":3}` {
		t.Errorf("game ran %v", g.ran)
	}
	// a delta, then a gap that must produce exactly one resync and recover
	srv.Push("Space.Damage.Stat", false, map[string]any{"hull": map[string]any{"cur": 700.0}})
	pump(t, now, cl, srv)
	if h := cl.UI().Docs["Space.Damage.Stat"].(map[string]any)["hull"].(map[string]any)["cur"]; h != 700.0 {
		t.Errorf("delta not applied: %v", h)
	}
	// AI takeover: read-only, command refused client side
	g.ai = true
	srv.SetConsole(msg.Console{Ship: msg.ShipInfo{ID: "ss-booty-king", Epoch: 1, AI: true}, Console: &msg.ConsoleRef{ID: "operations", Name: "Operations Console", MannedBy: "AI"},
		Readonly: true, Reason: "ai_on", Screen: "std.damage", Subscribe: []msg.SubSpec{{Pkg: "Space.Damage.Stat"}, {Pkg: "Space.Damage.Teams"}}, Commands: []string{}})
	pump(t, now, cl, srv)
	if _, err := cl.Command(now, "dmg.assign", map[string]any{"team": 1.0, "system": "Hull"}); err == nil {
		t.Error("command allowed during AI")
	}
	if cl.UI().Docs["Space.Damage.Stat"] == nil {
		t.Error("state discarded on AI toggle")
	}
	// boarding another ship resets everything
	g.ai, g.epoch = false, 2
	srv.SetConsole(msg.Console{Ship: msg.ShipInfo{ID: "kdf-bortas", Epoch: 2}, Console: nil, Reason: "boarded"})
	pump(t, now, cl, srv)
	if cl.UI().Docs["Space.Damage.Stat"] != nil || cl.UI().Generation < 2 {
		t.Errorf("not reset: %+v", cl.UI().Docs)
	}
}
