package session

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/frame"
	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
)

// ServerState is the server-side connection state of spec 1.6.
type ServerState string

// Server states, named as in conformance/handshake.json.
const (
	SrvOff     ServerState = "off"
	SrvOffered ServerState = "offered"
	SrvReady   ServerState = "ready"
	SrvClosed  ServerState = "closed"
)

// OfferTimeout is how long an offer waits for Hello before returning to off (spec 1.6).
const OfferTimeout = 10 * time.Second

// Game is what the server endpoint needs to know about the player and the game. The Evennia PoC and
// CobraMUSH implement their own side in Python and C; this interface exists so the reference
// behaviour of spec 4.3 is executable in Go tests and in the squatter.
type Game interface {
	// Player returns the commanding player's ship, console and context state (Ready is set by the
	// server). A Backend with no notion of ships returns Player{Aboard: true, Epoch: 1}.
	Player() Player
	// Permitted applies flags and locks (step 7 of 4.3).
	Permitted(cmd string) bool
	// CanSubscribe reports whether the current console may subscribe to pkg (spec 5.3).
	CanSubscribe(pkg string) bool
	// Execute runs the verb through the same code path as typing (step 10).
	Execute(c *msg.Cmd) msg.Reply
	// Snapshot returns the full state document of pkg for a subscription or Resync.
	Snapshot(pkg string) (doc any, ok bool)
}

// ServerConfig configures a Server.
type ServerConfig struct {
	Protos   []int
	Server   string
	GameName string
	Build    string
	MaxBody  int // Cobra.Server.max (0 = 16384)
	// Welcome builds the Welcome for a validated Hello. nil: a minimal Welcome with the given
	// commands and packages.
	Commands []msg.CommandSpec
	Packages []string
	Limits   *msg.Limits
	Assets   *msg.Assets
	Packs    []msg.PackRef
	Features []string
	Backend  Game
	// Definition (CMCP 2): the definition document this server serves; announced in Cobra.Server.def and Cobra.Welcome.def and sent on
	// Cobra.Defs.Get (a Ref when Definition.URL is set, else Cobra.Defs.Data chunks). Protos [2] makes this a v2 server: it refuses a v1
	// Hello with Bye no_common_version and sends no CMCP at all to a client that announced only "Cobra 1" (spec 20.2.3).
	Definition *ServedDefinition
}

type served struct {
	reply msg.Reply
	at    time.Time
}

// Server is one connection's server-side CMCP endpoint. Safe for concurrent use.
type Server struct {
	mu  sync.Mutex
	cfg ServerConfig

	gmcpOn  bool
	state   ServerState
	proto   int
	hello   *msg.Hello
	offerAt time.Time
	sessN   int

	out Output

	v2         bool // this connection speaks protocol 2
	defsReady  bool
	owners     map[string]msg.ScopeOwner
	rev        int
	ship       string
	epoch      int
	implicit   []msg.SubSpec
	explicit   map[string]msg.SubSpec
	seq        map[string]int64
	lastResync map[string]time.Time
	cmds       map[uint32]served
	lastCmd    map[string]time.Time
	cmdWin     []time.Time
	badWin     []time.Time
}

// NewServer returns a server endpoint in state off.
func NewServer(cfg ServerConfig) *Server {
	if len(cfg.Protos) == 0 {
		cfg.Protos = []int{1}
	}
	return &Server{cfg: cfg, state: SrvOff, explicit: map[string]msg.SubSpec{}, seq: map[string]int64{},
		lastResync: map[string]time.Time{}, cmds: map[uint32]served{}, lastCmd: map[string]time.Time{}}
}

// State returns the connection state.
func (s *Server) State() ServerState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// Hello returns the client's last Hello, or nil.
func (s *Server) Hello() *msg.Hello {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.hello
}

func (s *Server) send(pkg string, payload any) {
	s.out.Frames = append(s.out.Frames, Out{pkg, payload})
}

// Drain returns and clears the frames produced since the last call.
func (s *Server) Drain() Output {
	s.mu.Lock()
	defer s.mu.Unlock()
	o := s.out
	s.out = Output{}
	return o
}

// TelnetEvent reports option 201 changes: DoGMCP, DontGMCP, WontGMCP, or the string
// "timeout_gmcp" (the client never answered the WILL; GMCP is off).
func (s *Server) TelnetEvent(ev TelnetEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch ev {
	case DoGMCP:
		s.gmcpOn = true
	case DontGMCP, WontGMCP, "timeout_gmcp":
		s.gmcpOn = false
		s.state = SrvOff
		s.resetStreams()
	}
}

func (s *Server) resetStreams() {
	s.rev, s.ship, s.epoch = 0, "", 0
	s.v2, s.defsReady, s.owners = false, false, nil
	s.implicit = nil
	s.explicit = map[string]msg.SubSpec{}
	s.seq = map[string]int64{}
}

func declaresCobra(payload json.RawMessage) bool {
	var names []any
	if json.Unmarshal(payload, &names) != nil {
		return false
	}
	for _, n := range names {
		if str, ok := n.(string); ok && strings.SplitN(str, " ", 2)[0] == "Cobra" {
			return true
		}
	}
	return false
}

// Receive handles one frame from the client. Everything Cobra.* from a connection that has not
// declared CMCP is ignored without a reply (spec 1.5 rule 3).
func (s *Server) Receive(now time.Time, f frame.Frame) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.gmcpOn || s.state == SrvClosed {
		return
	}
	switch f.Package {
	case msg.PkgCoreSupportsSet, msg.PkgCoreSupportsAdd:
		if declaresCobra(f.Payload) && s.state == SrvOff {
			protos := s.cfg.Protos
			if serves(s.cfg.Protos, 2) {
				asked := announcedVersions(f.Payload)
				best := 0
				for _, a := range asked {
					if serves(s.cfg.Protos, a) && a > best {
						best = a
					}
				}
				if best == 0 {
					return // a v1-only client on a v2-only server: no CMCP at all (the game prints the upgrade line)
				}
				protos = []int{best}
				s.v2 = best == 2
			}
			s.state = SrvOffered
			s.offerAt = now
			srv := msg.Server{Proto: protos, Server: s.cfg.Server, Game: s.cfg.GameName, Build: s.cfg.Build, Max: frame.ClampMax(s.cfg.MaxBody)}
			if s.v2 && s.cfg.Definition != nil {
				r := s.cfg.Definition.Ref
				srv.Def = &r
			}
			s.send(msg.PkgServer, srv)
		}
		return
	case msg.PkgCoreSupportsRemove:
		if declaresCobra(f.Payload) {
			s.state = SrvOff
			s.resetStreams()
		}
		return
	}
	if s.state == SrvOff || !strings.HasPrefix(f.Package, "Cobra.") {
		return
	}
	if s.v2 {
		if s.receiveV2(now, f) {
			return
		}
	}
	if f.Package == msg.PkgCmd {
		var c *msg.Cmd
		if v, err := msg.Decode(f.Package, f.Payload); err == nil {
			c = v.(*msg.Cmd)
		}
		s.onCmd(now, f.Payload, c)
		return
	}
	v, err := msg.Decode(f.Package, f.Payload)
	if err != nil {
		if f.Package == msg.PkgHello {
			s.send(msg.PkgError, msg.Error{Code: msg.ErrBadRequest})
		}
		return
	}
	switch m := v.(type) {
	case *msg.Hello:
		s.onHello(now, m)
	case *msg.Bye:
		s.state = SrvClosed
	case *msg.Subscribe:
		s.onSubscribe(now, m)
	case *msg.Unsubscribe:
		for _, p := range m.Pkgs {
			delete(s.explicit, p)
		}
		s.sendSubscribed()
	case *msg.Resync:
		s.onResync(now, m)
	}
}

// ReceiveError counts malformed frames; more than 20 in 10 s ends CMCP (spec 1.7).
func (s *Server) ReceiveError(now time.Time, e *frame.Error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == SrvOff || s.state == SrvClosed {
		return
	}
	s.badWin = prune(append(s.badWin, now), now, MalformedWindow)
	if len(s.badWin) > MalformedLimit {
		s.send(msg.PkgBye, msg.Bye{Reason: msg.ByeProtocolError})
		s.state = SrvClosed
	}
}

// Tick runs the offer timeout (10 s without Hello returns to off).
func (s *Server) Tick(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == SrvOffered && now.Sub(s.offerAt) >= OfferTimeout {
		s.state = SrvOff
	}
}

func (s *Server) onHello(now time.Time, h *msg.Hello) {
	ok := false
	for _, p := range s.cfg.Protos {
		if p == h.Proto {
			ok = true
		}
	}
	if !ok {
		s.send(msg.PkgBye, msg.Bye{Reason: msg.ByeNoCommonVersion})
		s.state = SrvClosed
		return
	}
	if s.v2 && h.Proto != 2 {
		s.send(msg.PkgBye, msg.Bye{Reason: msg.ByeNoCommonVersion})
		s.state = SrvClosed
		return
	}
	s.proto, s.hello, s.state = h.Proto, h, SrvReady
	s.sessN++
	if s.v2 {
		w2 := msg.WelcomeV2{Proto: 2, Session: "s-" + itoa(s.sessN), Commands: nonNilCmds(s.cfg.Commands), Limits: s.cfg.Limits, Assets: s.cfg.Assets,
			Packs: s.cfg.Packs, Features: s.cfg.Features}
		if s.cfg.Definition != nil {
			r := s.cfg.Definition.Ref
			w2.Def = &r
			s.defsReady = false
			for _, d := range h.Defs {
				if d.SHA256 == r.SHA256 {
					s.defsReady = true
				}
			}
		} else {
			s.defsReady = true
		}
		s.send(msg.PkgWelcome, w2)
		return
	}
	w := msg.Welcome{
		Proto: h.Proto, Session: "s-" + itoa(s.sessN), Packages: nonNil(s.cfg.Packages), Commands: nonNilCmds(s.cfg.Commands),
		Limits: s.cfg.Limits, Assets: s.cfg.Assets, Packs: s.cfg.Packs, Features: s.cfg.Features,
	}
	s.send(msg.PkgWelcome, w)
}

func itoa(n int) string { return strings.TrimSpace(strings.Join([]string{jsonInt(n)}, "")) }
func jsonInt(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
func nonNilCmds(s []msg.CommandSpec) []msg.CommandSpec {
	if s == nil {
		return []msg.CommandSpec{}
	}
	return s
}

func (s *Server) cmdSpec(name string) *msg.CommandSpec {
	for i := range s.cfg.Commands {
		if s.cfg.Commands[i].Name == name {
			return &s.cfg.Commands[i]
		}
	}
	return nil
}

func (s *Server) reply(now time.Time, r msg.Reply) {
	s.cmds[r.ID] = served{r, now}
	s.send(msg.PkgReply, r)
}

// onCmd follows the processing order of spec 4.3 exactly (Authorize does steps 1 to 8).
func (s *Server) onCmd(now time.Time, raw json.RawMessage, c *msg.Cmd) {
	// 4.7 idempotence: a repeated id within 60 s answers with the original reply
	for id, sv := range s.cmds {
		if now.Sub(sv.at) > 60*time.Second {
			delete(s.cmds, id)
		}
	}
	if c != nil {
		if sv, ok := s.cmds[c.ID]; ok {
			s.send(msg.PkgReply, sv.reply)
			return
		}
	}
	g := s.cfg.Backend
	p := Player{Aboard: true, Epoch: 1}
	var permitted func(string) bool
	var known CIDSet
	if g != nil {
		p = g.Player()
		permitted = g.Permitted
		if doc, ok := g.Snapshot(msg.PkgContacts); ok {
			known = CIDsFromContacts(doc)
		}
	}
	p.Ready = s.state == SrvReady
	cat := make(map[string]msg.CommandSpec, len(s.cfg.Commands))
	for _, cs := range s.cfg.Commands {
		cat[cs.Name] = cs
	}
	v, cmd := Authorize(cat, p, raw, permitted, known)
	if !v.OK {
		if cmd == nil { // steps 1 and 2 answer with Cobra.Error
			s.send(msg.PkgError, msg.Error{Code: v.Err})
			return
		}
		s.reply(now, msg.Reply{ID: cmd.ID, Err: v.Err, Hint: v.Hint, HintCmd: v.HintCmd})
		return
	}
	spec := cat[cmd.Cmd]
	// 9 rate limits
	limited := false
	if spec.RatePerS > 0 {
		if last, ok := s.lastCmd[spec.Name]; ok && now.Sub(last) < time.Duration(float64(time.Second)/spec.RatePerS) {
			limited = true
		}
	}
	total := DefaultCmdRate
	if s.cfg.Limits != nil && s.cfg.Limits.CmdRatePerS > 0 {
		total = s.cfg.Limits.CmdRatePerS
	}
	s.cmdWin = prune(s.cmdWin, now, time.Second)
	if float64(len(s.cmdWin)) >= total {
		limited = true
	}
	if limited {
		s.reply(now, msg.Reply{ID: cmd.ID, Err: msg.ErrRateLimited})
		return
	}
	s.lastCmd[spec.Name] = now
	s.cmdWin = append(s.cmdWin, now)
	if g == nil {
		s.reply(now, msg.Reply{ID: cmd.ID, OK: true})
		return
	}
	r := g.Execute(cmd) // 10
	r.ID = cmd.ID
	if r.OK && r.Text == "" && spec.ResultDoc != nil {
		r.Text = TextPolicy(spec, cmd.Text)
	}
	s.reply(now, r)
}

// SetConsole sends a Cobra.Console (rev is assigned here) and updates the implicit set. When the
// ship or epoch changes, every stream restarts at seq 1 and explicit subscriptions are dropped.
// Per spec 3.1 it is sent before any data of the set it introduces; the caller then pushes
// snapshots (SendSnapshots or Push).
func (s *Server) SetConsole(c msg.Console) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != SrvReady {
		return
	}
	s.rev++
	c.Rev = s.rev
	if c.Ship.ID != s.ship || c.Ship.Epoch != s.epoch {
		s.ship, s.epoch = c.Ship.ID, c.Ship.Epoch
		s.seq = map[string]int64{}
		s.explicit = map[string]msg.SubSpec{}
	}
	s.implicit = append([]msg.SubSpec(nil), c.Subscribe...)
	s.send(msg.PkgConsole, c)
}

func (s *Server) active(pkg string) bool {
	if pkg == msg.PkgShipStatus {
		return true
	}
	for _, i := range s.implicit {
		if i.Pkg == pkg {
			return true
		}
	}
	_, ok := s.explicit[pkg]
	return ok
}

// Push sends one data message of pkg and returns false when the package is not in the allowed
// set (the server MUST NOT push outside it, spec 3.1). full=true sends d as a snapshot; the
// seq is the next number of the package's stream.
func (s *Server) Push(pkg string, full bool, d any) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.push(pkg, full, d)
}

func (s *Server) push(pkg string, full bool, d any) bool {
	if s.state != SrvReady || !s.active(pkg) || s.ship == "" {
		return false
	}
	s.seq[pkg]++
	raw, err := json.Marshal(d)
	if err != nil {
		s.seq[pkg]--
		return false
	}
	s.send(pkg, msg.Data{Seq: s.seq[pkg], Ship: s.ship, Epoch: s.epoch, Full: full, D: raw})
	return true
}

// SendSnapshots pushes a full snapshot (from Game.Snapshot) of each given package that is active.
func (s *Server) SendSnapshots(pkgs ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.cfg.Backend
	for _, p := range pkgs {
		if g == nil {
			continue
		}
		if doc, ok := g.Snapshot(p); ok {
			s.push(p, true, doc)
		}
	}
}

func (s *Server) onSubscribe(now time.Time, m *msg.Subscribe) {
	max := DefaultMaxSubs
	if s.cfg.Limits != nil && s.cfg.Limits.MaxSubs > 0 {
		max = s.cfg.Limits.MaxSubs
	}
	known := map[string]bool{}
	for _, p := range s.cfg.Packages {
		known[p] = true
	}
	var accepted []string
	failed := map[string]string{}
	for _, sub := range m.Subs {
		switch {
		case !known[sub.Pkg]:
			failed[sub.Pkg] = msg.ErrNoSuchPackage
		case s.cfg.Backend != nil && !s.cfg.Backend.CanSubscribe(sub.Pkg):
			failed[sub.Pkg] = msg.ErrNotSubscribable
		default:
			if !s.active(sub.Pkg) && s.activeCount() >= max {
				failed[sub.Pkg] = msg.ErrTooManySubs
				continue
			}
			s.explicit[sub.Pkg] = sub
			accepted = append(accepted, sub.Pkg)
		}
	}
	s.sendSubscribedWith(failed)
	for _, p := range accepted {
		if s.cfg.Backend != nil {
			if doc, ok := s.cfg.Backend.Snapshot(p); ok {
				s.push(p, true, doc)
			}
		}
	}
}

func (s *Server) activeCount() int {
	set := map[string]bool{}
	for _, i := range s.implicit {
		set[i.Pkg] = true
	}
	for p := range s.explicit {
		set[p] = true
	}
	return len(set)
}

func (s *Server) sendSubscribed() { s.sendSubscribedWith(nil) }

func (s *Server) sendSubscribedWith(failed map[string]string) {
	var subs []msg.SubStatus
	seen := map[string]bool{}
	for _, i := range s.implicit {
		subs = append(subs, msg.SubStatus{Pkg: i.Pkg, OK: true, RateMS: i.RateMS, Source: "console"})
		seen[i.Pkg] = true
	}
	for p, e := range s.explicit {
		if !seen[p] {
			subs = append(subs, msg.SubStatus{Pkg: p, OK: true, RateMS: e.RateMS, Source: "client"})
		}
	}
	for p, code := range failed {
		subs = append(subs, msg.SubStatus{Pkg: p, OK: false, Err: code})
	}
	if subs == nil {
		subs = []msg.SubStatus{}
	}
	s.send(msg.PkgSubscribed, msg.Subscribed{Subs: subs})
}

func (s *Server) onResync(now time.Time, m *msg.Resync) {
	if !s.active(m.Pkg) {
		s.send(msg.PkgError, msg.Error{Code: msg.ErrNotSubscribable, Ref: m.Pkg})
		return
	}
	per := 1.0
	if s.cfg.Limits != nil && s.cfg.Limits.MaxResyncPerS > 0 {
		per = s.cfg.Limits.MaxResyncPerS
	}
	if last, ok := s.lastResync[m.Pkg]; ok && now.Sub(last) < time.Duration(float64(time.Second)/per) {
		return
	}
	s.lastResync[m.Pkg] = now
	if s.cfg.Backend != nil {
		if doc, ok := s.cfg.Backend.Snapshot(m.Pkg); ok {
			s.push(m.Pkg, true, doc)
		}
	}
}
