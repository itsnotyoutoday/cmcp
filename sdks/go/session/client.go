package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/ambient"
	"github.com/itsnotyoutoday/cmcp/sdks/go/data"
	"github.com/itsnotyoutoday/cmcp/sdks/go/frame"
	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
	"github.com/itsnotyoutoday/cmcp/sdks/go/notice"
	"github.com/itsnotyoutoday/cmcp/sdks/go/pulse"
)

// TelnetEvent is a change of the state of telnet option 201 (GMCP).
type TelnetEvent string

// Telnet option events (spec 1.3).
const (
	WillGMCP TelnetEvent = "will_gmcp" // IAC WILL 201 from the server
	DoGMCP   TelnetEvent = "do_gmcp"   // IAC DO 201 (server side only)
	WontGMCP TelnetEvent = "wont_gmcp"
	DontGMCP TelnetEvent = "dont_gmcp"
)

// Limits of the client side.
const (
	CmdTimeout         = 10 * time.Second // spec 4.3: no reply for 10 s is "no answer"
	DefaultCmdRate     = 10.0             // spec 10.4: total commands per second
	ContinuousRate     = 10.0
	SoundRateCap       = 20 // Sound.Play per second a client MAY drop above (spec 9.3)
	MalformedLimit     = 20
	MalformedWindow    = 10 * time.Second
	MaxEvents          = 32
	DefaultMaxSubs     = 24
	maxPendingCommands = 256
)

// Config describes the client to the server (Hello) and tunes the endpoint.
type Config struct {
	Name, Version string
	Kind          string // gui | tty | squatter | headless
	Render        *msg.Render
	Widgets       map[string]int // optional widgets implemented (core ones are implied)
	Themes        []string
	Theme         string
	Audio         *msg.Audio // nil: no sound
	Packs         *msg.HelloPacks
	Peers         []msg.Peer // squatter only
	// Input announces the input devices (keyboard is forced true). nil: not announced.
	Input *msg.Input

	// MaxBody is Hello.max: the largest body this client accepts (0 = 16384).
	MaxBody int
	// Protos are the versions spoken (default [1]; [2] selects CMCP 2: Core.Supports.Set ["Cobra 2"], scopes, definitions).
	Protos []int
	// LayerSendsGate: the telnet layer already sends Core.Hello and Core.Supports.Set ["Cobra 1"]
	// when GMCP turns on (SquatClient's engine does); the Client then does not send them again.
	LayerSendsGate bool
	// ScreenCatalog lists the screens the client can show, with the packages each needs (the screen menu,
	// UI.Screens). package pack provides one for the built-in screens: pack.SessionCatalog().
	ScreenCatalog func() []ScreenInfo
	// CanSubscribe overrides the default per-console subscription table (schemas/index.json).
	CanSubscribe func(console, pkg string) bool
	// PrefetchAll announces every pack of Welcome.packs as wanted (default false: only the packs the
	// active ship, screen or context names, plus sound packs when audio is on; others via WantPack).
	// ThemeClasses lists the render classes to fetch theme files for (a peer set such as a squatter bridge
	// serves several); empty means the class of Render.Kind.
	ThemeClasses []string
	// PackConsent is the pack_consent setting: always (default) | ask | never (fetch.Consent*).
	PackConsent string
	PrefetchAll bool
	// NoContext: do not announce the context stack in Hello (the client implements it; set only to test the
	// server's console-only path).
	NoContext bool
	// CmcpWait is how long a v2 client waits for Cobra.Server before it posts the "speaks CMCP 1 only" notice (default 3 s, cmcp_wait).
	CmcpWait time.Duration
	// Surfaces are the presentation surfaces announced in Hello.render.surfaces (spec 20.14.2): screen, panel, dock, float.
	// nil: Render.Surfaces as given; absent means ["screen"].
	Surfaces []string
	// Remembered returns the surface the player chose for a context type ("" none), which wins over the game's preference (20.14.5).
	Remembered func(ctxType string) string
	// LevelCap is the most this client (or the player) draws: 1 text, 2 widgets, 3 full console look; 0 = no cap (spec 20.14.9).
	LevelCap int
	// Logf receives diagnostics (frame errors, dropped messages). May be nil.
	Logf func(format string, args ...any)
}

func (c Config) protos() []int {
	if len(c.Protos) == 0 {
		return []int{1}
	}
	return c.Protos
}

// Client errors returned by the user-action methods.
var (
	ErrNotReady    = errors.New("session: CMCP is not ready")
	ErrUnknownVerb = errors.New("session: verb is not in the server's catalogue")
	// ErrNotAboard: with no ship (spec 3.1.1) a verb that needs a console, a room or a team fails with not_available and
	// the hint NotAboardHint.
	ErrNotAboard      = errors.New("session: not_available: " + NotAboardHint)
	ErrNotAllowed     = errors.New("session: verb not allowed from the current console (or read-only)")
	ErrThrottled      = errors.New("session: sending too fast; dropped")
	ErrTooManySubs    = errors.New("session: too many subscriptions")
	ErrTooManyPending = errors.New("session: too many unanswered commands")
)

// ArgError says which argument of a command failed validation.
type ArgError struct {
	Arg, Reason string
}

func (e *ArgError) Error() string { return fmt.Sprintf("session: argument %q: %s", e.Arg, e.Reason) }

// Ticket describes a command that was queued for sending.
type Ticket struct {
	ID       uint32
	Cmd      string
	Mutating bool
	// Echo is the equivalent typed command built from the verb's text template
	// ("dmg assign 3=Port_Nacelle"); clients SHOULD show it as a client-generated line
	// ("lcars> dmg assign 3=Port_Nacelle") before the reply arrives (spec 4.5).
	Echo string
	// ResultDoc is the verb's result document when it has one (4.3.1): the result arrives as data, so a
	// screen watches that package instead of the text pane.
	ResultDoc *msg.ResultDoc
}

type pending struct {
	cmd  string
	sent time.Time
}

// Client is the client-side CMCP endpoint. See the package documentation.
type Client struct {
	mu  sync.Mutex
	cfg Config

	state           State
	gmcpOn          bool
	proto           int
	server          *msg.Server
	welcome         *msg.Welcome
	catalog         map[string]msg.CommandSpec
	catalogOrder    []string
	catalogParts    int
	catalogGot      map[int]bool
	catalogComplete bool
	maxSend         int // server's Cobra.Server.max: bodies we send must stay below

	m          *Model
	rev        uint64
	generation int

	out      Output
	soundWin []time.Time
	badWin   []time.Time

	nextID  uint32
	pend    map[uint32]*pending
	lastCmd map[string]time.Time
	cmdWin  []time.Time

	events      []msg.Event
	alert       string
	cache       map[string]bool // sha256 of packs held or announced as usable
	avail       map[string]bool // pack ids whose screens are loaded
	wanted      map[string]bool // sha256 already reported as wanted
	lastNow     time.Time
	notices     notice.Queue
	alertSince  time.Time
	closing     CloseTracker
	pulseCfg    *PulseConfig
	shownPulse  pulse.State
	fx          fxState
	shownNotice *notice.Notice

	snap  *UI
	scans map[string]msg.ScanReport

	// protocol 2 (client2.go)
	m2          *ModelV2
	v2          bool
	defWant     *msg.DefRef
	defAsked    map[string]bool
	defInl      *defInline
	defCache    []msg.DefIdent
	helloDefs   []msg.DefIdent
	declaredAt  time.Time
	waitNoticed bool
}

// NewClient returns a client in state off.
func NewClient(cfg Config) *Client {
	return &Client{
		cfg: cfg, state: StateOff, m: NewModel(), nextID: 1,
		pend: map[uint32]*pending{}, lastCmd: map[string]time.Time{},
		cache: map[string]bool{}, avail: map[string]bool{}, wanted: map[string]bool{},
		m2: NewModelV2(), defAsked: map[string]bool{},
	}
}

// MaxBody returns the body limit announced to the server (for frame.NewDecoder).
func (c *Client) MaxBody() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return frame.ClampMax(c.cfg.MaxBody)
}

// State returns the connection state.
func (c *Client) State() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state
}

func (c *Client) logf(format string, a ...any) {
	if c.cfg.Logf != nil {
		c.cfg.Logf(format, a...)
	}
}

func (c *Client) dirty() { c.rev++; c.snap = nil }

func (c *Client) send(pkg string, payload any) {
	c.out.Frames = append(c.out.Frames, Out{pkg, payload})
}

func (c *Client) note(n Note) { c.out.Notes = append(c.out.Notes, n) }

func (c *Client) setState(s State) {
	if c.state != s {
		c.state = s
		c.note(Note{Kind: NoteState, Text: string(s)})
		c.dirty()
	}
}

// TelnetEvent reports a change of telnet option 201. WillGMCP declares CMCP (spec 1.3, 1.5);
// WontGMCP/DontGMCP end it and drop all CMCP state.
func (c *Client) TelnetEvent(ev TelnetEvent, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastNow = now
	switch ev {
	case WillGMCP:
		if c.gmcpOn && c.state != StateOff && c.state != StateClosed {
			return
		}
		c.gmcpOn = true
		if !c.cfg.LayerSendsGate {
			c.send(msg.PkgCoreHello, map[string]string{"client": c.cfg.Name, "version": c.cfg.Version})
			c.send(msg.PkgCoreSupportsSet, c.gate())
		}
		c.declaredAt, c.waitNoticed = now, false
		c.setState(StateDeclared)
	case WontGMCP, DontGMCP:
		c.gmcpOn = false
		c.resetAll()
		c.setState(StateOff)
	}
}

// Redeclare is for a server that left the offer unanswered for 10 s (state off): declare again.
func (c *Client) Redeclare(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gmcpOn && c.state == StateDeclared {
		c.send(msg.PkgCoreSupportsSet, c.gate())
	}
}

// Disable ends CMCP at the player's request: Core.Supports.Remove and state off.
func (c *Client) Disable(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state == StateOff || c.state == StateClosed {
		return
	}
	c.send(msg.PkgBye, msg.Bye{Reason: msg.ByeClientRequest})
	c.send(msg.PkgCoreSupportsRemove, []string{"Cobra"})
	c.resetAll()
	c.setState(StateClosed)
}

func (c *Client) resetAll() {
	c.m = NewModel()
	c.m2.Disconnect()
	c.v2, c.defWant, c.defInl, c.defAsked = false, nil, nil, map[string]bool{}
	c.welcome, c.server, c.catalog, c.proto = nil, nil, nil, 0
	c.events, c.alert, c.scans = nil, "", nil
	for id := range c.pend {
		delete(c.pend, id)
	}
	c.generation++
	c.dirty()
}

// ReceiveError reports a frame that could not be decoded (no reply is sent, spec 1.7). More
// than 20 in 10 seconds ends CMCP with Bye{protocol_error}.
func (c *Client) ReceiveError(now time.Time, e *frame.Error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastNow = now
	if c.state == StateOff || c.state == StateClosed {
		return
	}
	c.logf("cmcp: dropped frame: %v", e)
	c.badWin = prune(append(c.badWin, now), now, MalformedWindow)
	if len(c.badWin) > MalformedLimit {
		c.send(msg.PkgBye, msg.Bye{Reason: msg.ByeProtocolError})
		c.note(Note{Kind: NoteBye, Text: msg.ByeProtocolError})
		c.setState(StateClosed)
	}
}

func prune(w []time.Time, now time.Time, d time.Duration) []time.Time {
	i := 0
	for i < len(w) && now.Sub(w[i]) > d {
		i++
	}
	return w[i:]
}

// Receive handles one decoded GMCP frame from the game. Non-CMCP packages are ignored.
func (c *Client) Receive(now time.Time, f frame.Frame) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastNow = now
	if !c.gmcpOn || c.state == StateClosed {
		return
	}
	var v any
	var err error
	if c.v2 {
		if !c.isCMCP2(f.Package) {
			return
		}
		v, err = msg.DecodeV2(f.Package, f.Payload, c.dataPred())
	} else {
		if !isCMCP(f.Package) {
			return
		}
		v, err = msg.Decode(f.Package, f.Payload)
	}
	if err != nil {
		c.logf("cmcp: %v", err)
		// A data message of the wrong shape causes a resync for that package (spec 1.7).
		if c.v2 {
			if c.state == StateReady && c.m2.def != nil && c.m2.def.HasPackage(f.Package) && c.m2.Wanted(f.Package) {
				c.send(msg.PkgResync, msg.Resync{Pkg: f.Package})
			}
		} else if msg.IsData(f.Package) && c.state == StateReady && c.m.Active(f.Package) {
			c.send(msg.PkgResync, msg.Resync{Pkg: f.Package})
		}
		return
	}
	if v == nil {
		return // unknown package: ignored (spec 11.1)
	}
	switch m := v.(type) {
	case *msg.Server:
		c.onServer(now, m)
	case *msg.Welcome:
		c.onWelcome(now, m)
	case *msg.Bye:
		c.note(Note{Kind: NoteBye, Text: m.Reason})
		c.resetAll()
		c.setState(StateClosed)
	case *msg.Error:
		c.note(Note{Kind: NoteError, Text: m.Code})
	default:
		if c.state != StateReady {
			return
		}
		c.onReady(now, f.Package, v)
	}
}

func isCMCP(pkg string) bool {
	return strings.HasPrefix(pkg, "Cobra.") || strings.HasPrefix(pkg, "Sound.") || msg.IsData(pkg) || pkg == msg.PkgScanReport
}

func (c *Client) hello() msg.Hello {
	h := msg.Hello{
		Proto:   c.proto,
		Client:  msg.ClientInfo{Name: c.cfg.Name, Version: c.cfg.Version, Kind: c.cfg.Kind},
		Render:  c.cfg.Render,
		Widgets: c.cfg.Widgets,
		Themes:  c.cfg.Themes,
		Theme:   c.cfg.Theme,
		Audio:   c.cfg.Audio,
		Peers:   c.cfg.Peers,
		Context: !c.cfg.NoContext,
	}
	if c.proto == 2 {
		h.Context = false
		h.Defs = c.heldDefs()
		c.helloDefs = h.Defs
		if c.cfg.Render != nil {
			r := *c.cfg.Render
			if c.cfg.Surfaces != nil {
				r.Surfaces = c.cfg.Surfaces
			}
			h.Render = &r
		}
	}
	if c.cfg.Input != nil {
		in := *c.cfg.Input
		in.Keyboard = true
		h.Input = &in
	}
	if c.cfg.MaxBody != 0 {
		h.Max = frame.ClampMax(c.cfg.MaxBody)
	}
	if c.cfg.Packs != nil {
		p := *c.cfg.Packs
		p.Cache = append([]msg.CacheEntry(nil), p.Cache...)
		if len(p.Cache) > 16 {
			p.Cache = p.Cache[len(p.Cache)-16:]
		}
		h.Packs = &p
	}
	return h
}

func highest(a, b []int) (int, bool) {
	best, ok := 0, false
	for _, x := range a {
		for _, y := range b {
			if x == y && (!ok || x > best) {
				best, ok = x, true
			}
		}
	}
	return best, ok
}

func (c *Client) onServer(now time.Time, s *msg.Server) {
	if c.state != StateDeclared && c.state != StateHelloSent && c.state != StateReady {
		return
	}
	p, ok := highest(c.cfg.protos(), s.Proto)
	if !ok {
		c.send(msg.PkgBye, msg.Bye{Reason: msg.ByeNoCommonVersion})
		c.note(Note{Kind: NoteBye, Text: msg.ByeNoCommonVersion})
		if c.v2Only() {
			c.warn(now, "cmcp-version", NoticeV1OnlyText) // visible, not only under cmcp_debug (spec 20.2.2)
		}
		c.setState(StateClosed)
		return
	}
	if c.state == StateReady {
		c.resetAll() // the server offers again (for example after a reboot): fresh start
	}
	c.proto, c.server = p, s
	c.v2 = p == 2
	c.maxSend = frame.ClampMax(s.Max)
	c.send(msg.PkgHello, c.hello())
	c.setState(StateHelloSent)
}

func (c *Client) onWelcome(now time.Time, w *msg.Welcome) {
	if c.state != StateHelloSent && c.state != StateReady {
		return
	}
	c.welcome = w
	c.catalog = make(map[string]msg.CommandSpec, len(w.Commands))
	c.catalogOrder = nil
	c.catalogGot = map[int]bool{}
	for _, cs := range w.Commands {
		c.catalog[cs.Name] = cs
		c.catalogOrder = append(c.catalogOrder, cs.Name)
	}
	c.catalogParts = w.CommandsParts
	c.catalogComplete = w.CommandsParts <= 1
	first := c.state != StateReady
	c.setState(StateReady)
	c.note(Note{Kind: NoteReady})
	_ = first
	if c.v2 {
		ref := w.Def
		if ref == nil && c.server != nil {
			ref = c.server.Def
		}
		if ref != nil {
			c.onDefRef(now, *ref)
		}
	}
	c.refreshWanted()
	c.dirty()
}

// refreshWanted announces (NotePackWanted) the packs the client actually needs now: with
// Config.PrefetchAll every pack of Welcome.packs; otherwise the layout pack of the active
// ship/screen/context, and the announced sound packs when audio is on. Others are fetched only on
// request (WantPack).
func (c *Client) refreshWanted() {
	if c.welcome == nil {
		return
	}
	if c.v2 {
		c.refreshWanted2()
		return
	}
	if c.cfg.PrefetchAll {
		for i := range c.welcome.Packs {
			if c.welcome.Packs[i].Kind != "theme" {
				c.maybeWant(c.welcome.Packs[i])
			}
		}
		return
	}
	need := map[string]bool{}
	if a := c.m.ActiveEntry(); a != nil {
		if i := strings.IndexByte(a.Screen, '/'); i > 0 {
			need[a.Screen[:i]] = true
		}
	}
	if sh := c.m.shipInfo.Pack; sh != nil {
		need[sh.ID] = true
	}
	for _, p := range c.welcome.Packs {
		if p.Kind == "theme" {
			continue // theme packs are fetched only when selected: WantTheme
		}
		if need[p.ID] && p.Kind != "sounds" || (c.audioOn() && p.Kind == "sounds") {
			c.maybeWant(p)
		}
	}
	if sh := c.m.shipInfo.Pack; sh != nil {
		for _, p := range c.m.shipInfo.Packs {
			if p.SHA256 == sh.SHA256 {
				c.maybeWant(p)
			}
		}
	}
}

// WantTheme asks for the announced theme pack with this id (kind "theme"). Call it only when the
// theme was SELECTED (the player's choice, or the ship's/console's/screen's suggestion in ship mode,
// spec 19.9): announcing a theme costs nothing and nothing is fetched otherwise. Only the rendition that
// matches this client's render class (Hello.render.kind) is requested (19.1); a peer set that serves
// several classes (Config.ThemeClasses, e.g. a squatter bridge) gets each distinct file once. The
// NotePackWanted PackRef carries the chosen file's sha256/size/url. It returns false when no theme pack
// with that id was announced, or it has no part for this client's class (use the built-in theme).
func (c *Client) WantTheme(id string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.welcome == nil {
		return false
	}
	for _, p := range c.welcome.Packs {
		if p.Kind != "theme" || p.ID != id {
			continue
		}
		done, any := map[string]bool{}, false
		for _, cl := range c.themeClasses() {
			pr, ok := p.ForClass(cl)
			if !ok {
				continue
			}
			any = true
			if !done[pr.SHA256] {
				done[pr.SHA256] = true
				c.maybeWant(pr)
			}
		}
		if !any {
			return false
		}
		c.dirty()
		return true
	}
	return false
}

// themeClasses are the render classes this client needs theme files for.
func (c *Client) themeClasses() []string {
	if len(c.cfg.ThemeClasses) > 0 {
		return c.cfg.ThemeClasses
	}
	if c.cfg.Render != nil {
		switch c.cfg.Render.Kind {
		case "gpu", "cell":
			return []string{c.cfg.Render.Kind}
		}
	}
	return []string{"gpu", "cell"}
}

// WantPack asks for a pack announced in Welcome.packs (or the current ship's packs) by id, even
// though the active screen does not name it (a client previewing another screen, a theme chooser).
// It returns false when no announced pack has that id. The pack arrives as NotePackWanted.
func (c *Client) WantPack(id string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	found := false
	try := func(p msg.PackRef) {
		if p.ID == id {
			found = true
			c.maybeWant(p)
		}
	}
	if c.welcome != nil {
		for _, p := range c.welcome.Packs {
			try(p)
		}
	}
	for _, p := range c.m.shipInfo.Packs {
		try(p)
	}
	if c.v2 {
		for _, p := range c.defLayouts() { // layout packs listed only in the definition
			try(p)
		}
	}
	if found {
		c.dirty()
	}
	return found
}

func (c *Client) maybeWant(p msg.PackRef) {
	if c.cache[p.SHA256] || c.wanted[p.SHA256] {
		return
	}
	if c.cfg.Packs != nil {
		for _, e := range c.cfg.Packs.Cache {
			if e.SHA256 == p.SHA256 {
				return
			}
		}
	}
	c.wanted[p.SHA256] = true
	pr := p
	c.note(Note{Kind: NotePackWanted, PackRef: &pr})
}

func (c *Client) onReady(now time.Time, pkg string, v any) {
	if c.v2 {
		c.onReady2(now, pkg, v)
		return
	}
	switch m := v.(type) {
	case *msg.Console:
		c.onConsole(now, m)
	case *msg.Context:
		before := c.currentConsole()
		c.applyActions(c.m.OnContext(m, now))
		c.consoleChanged(before)
		c.refreshWanted()
		c.note(Note{Kind: NoteConsole})
		c.dirty()
	case *msg.Data:
		c.onData(now, pkg, m)
	case *msg.Subscribed:
		c.applyActions(c.m.SetGranted(m.Subs))
		c.note(Note{Kind: NoteConsole})
		c.dirty()
	default:
		c.onReadyShared(now, pkg, v)
	}
}

// onReadyShared handles the messages whose handling is the same in both protocol versions.
func (c *Client) onReadyShared(now time.Time, pkg string, v any) {
	switch m := v.(type) {
	case *msg.Commands:
		c.onCommands(m)
	case *msg.Reply:
		c.onReply(now, m)
	case *msg.Event:
		m.Text = msg.SanitizeText(m.Text)
		c.events = append(c.events, *m)
		if len(c.events) > MaxEvents {
			c.events = c.events[len(c.events)-MaxEvents:]
		}
		ev := *m
		c.onHit(now, m)
		c.note(Note{Kind: NoteEvent, Event: &ev})
		c.dirty()
	case *msg.ScanReport:
		if c.v2 {
			if o := c.m2.Owner("ship"); m.Ship != "" && (o == nil || m.Ship != o.ID || (m.Epoch != 0 && m.Epoch != o.EpochOrOne())) {
				return
			}
		} else if m.Ship != "" && (m.Ship != c.m.ship || (m.Epoch != 0 && m.Epoch != c.m.epoch)) {
			return
		}
		r := *m
		if c.scans == nil {
			c.scans = map[string]msg.ScanReport{}
		}
		c.scans[ScanKey(r.Kind, r.CID)] = r
		c.note(Note{Kind: NoteScanReport, Scan: &r})
		c.dirty()
	case *msg.SoundPlay:
		c.onSoundPlay(now, m)
	case *msg.SoundStop:
		if c.audioOn() {
			c.out.Sounds = append(c.out.Sounds, SoundRequest{Kind: SoundStop, Stop: m, FadeMS: m.FadeMS})
			c.dirty()
		}
	case *msg.PackData, *msg.PackFail:
		// inline pack transfers are driven by package fetch; the client forwards them as notes
		c.note(Note{Kind: NoteLog, Pkg: pkg, Text: "pack transfer message"})
	}
}

func (c *Client) audioOn() bool { return c.cfg.Audio != nil && c.cfg.Audio.Play }

func (c *Client) onSoundPlay(now time.Time, m *msg.SoundPlay) {
	if !c.audioOn() {
		return
	}
	c.soundWin = prune(c.soundWin, now, time.Second)
	if len(c.soundWin) >= SoundRateCap {
		return
	}
	c.soundWin = append(c.soundWin, now)
	c.out.Sounds = append(c.out.Sounds, SoundRequest{Kind: SoundPlay, Play: m})
	c.dirty()
}

func (c *Client) onConsole(now time.Time, m *msg.Console) {
	before := c.currentConsole()
	acts := c.m.OnConsole(m, now)
	if len(acts) == 1 && acts[0] == ActIgnoreOldConsole {
		return
	}
	c.applyActions(acts)
	c.consoleChanged(before)
	if m.Ship.Pack != nil {
		c.wantShipPack(m)
	}
	c.refreshWanted()
	c.note(Note{Kind: NoteConsole})
	c.dirty()
}

// applyActions turns model actions into client-side effects: a ship reset clears everything tied to
// the old ship, a dropped package becomes a data note.
func (c *Client) applyActions(acts []string) {
	for _, a := range acts {
		switch {
		case a == ActResetShip:
			c.generation++
			c.events, c.alert, c.scans = nil, "", nil
			c.alertSince, c.fx.cur, c.fx.shownLook, c.shownPulse = time.Time{}, nil, ambient.Look{}, pulse.Steady
			for id, p := range c.pend {
				c.note(Note{Kind: NoteReply, Result: &CmdResult{ID: id, Cmd: p.cmd, Err: "stale"}})
				delete(c.pend, id)
			}
			c.wanted = map[string]bool{}
			if c.audioOn() {
				c.out.Sounds = append(c.out.Sounds, SoundRequest{Kind: SoundStopAll, FadeMS: 300})
			}
			c.note(Note{Kind: NoteReset})
		case strings.HasPrefix(a, ActDropState):
			c.note(Note{Kind: NoteData, Pkg: strings.TrimPrefix(a, ActDropState)})
		}
	}
}

// onCommands merges part 2..n of a multi-part catalogue (spec 4.8). No command is offered until
// every part has arrived.
func (c *Client) onCommands(m *msg.Commands) {
	if c.welcome == nil || c.catalogComplete {
		return
	}
	if m.Parts != c.catalogParts && c.catalogParts != 0 {
		c.logf("cmcp: Cobra.Commands parts changed from %d to %d", c.catalogParts, m.Parts)
		return
	}
	c.catalogParts = m.Parts
	if c.catalogGot[m.Part] {
		return
	}
	c.catalogGot[m.Part] = true
	for _, cs := range m.Commands {
		c.catalog[cs.Name] = cs
		c.catalogOrder = append(c.catalogOrder, cs.Name)
	}
	if len(c.catalogGot) >= c.catalogParts-1 {
		c.catalogComplete = true
	}
	c.dirty()
}

func (c *Client) wantShipPack(m *msg.Console) {
	id := m.Ship.Pack
	if c.avail[id.ID] || c.cache[id.SHA256] || c.wanted[id.SHA256] {
		return
	}
	var ref *msg.PackRef
	for i := range m.Ship.Packs {
		if m.Ship.Packs[i].SHA256 == id.SHA256 {
			ref = &m.Ship.Packs[i]
		}
	}
	if ref == nil && c.welcome != nil {
		for i := range c.welcome.Packs {
			if c.welcome.Packs[i].SHA256 == id.SHA256 {
				ref = &c.welcome.Packs[i]
			}
		}
	}
	if ref == nil {
		return // announced by hash only and unknown: nothing to fetch from
	}
	c.maybeWant(*ref)
}

func (c *Client) onData(now time.Time, pkg string, m *msg.Data) {
	r := c.m.OnData(pkg, m, now)
	for _, a := range r.Actions {
		if a == data.ApplyFull || a == data.ApplyDelta {
			c.note(Note{Kind: NoteData, Pkg: pkg})
			if pkg == msg.PkgShipStatus {
				if a := alertOf(c.m.Store().Doc(pkg)); a != c.alert {
					c.alert, c.alertSince = a, now // the pulse restarts at every level change
				}
			}
			c.dirty()
		}
	}
	if r.Resync != nil {
		c.send(msg.PkgResync, *r.Resync)
	}
}

func alertOf(doc any) string {
	if m, ok := doc.(map[string]any); ok {
		if s, ok := m["alert"].(string); ok {
			return s
		}
	}
	return ""
}

func (c *Client) onReply(now time.Time, r *msg.Reply) {
	if c.closing.Owns(r.ID) { // a Cobra.Context.Close request shares the id counter with Cobra.Cmd
		if r.OK {
			c.closing.ReplyOK(now, r.ID)
		} else {
			c.applyClose(now, c.closing.ReplyErr(now, r.ID, r.Err, msg.SanitizeText(r.Hint)))
		}
		return
	}
	p, ok := c.pend[r.ID]
	if !ok {
		return // unknown id (continuous verbs, late reply after timeout): ignored
	}
	delete(c.pend, r.ID)
	res := &CmdResult{ID: r.ID, Cmd: p.cmd, OK: r.OK, Err: r.Err, Hint: msg.SanitizeText(r.Hint), HintCmd: msg.SanitizeText(r.HintCmd), Result: r.Result}
	c.note(Note{Kind: NoteReply, Result: res})
	c.dirty()
}

// Tick runs timers: resync retries (3 s) and command timeouts (10 s).
func (c *Client) Tick(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastNow = now
	if c.tickNotices(now) {
		c.dirty()
	}
	if c.tickPulse(now) {
		c.dirty()
	}
	if c.tickFx(now) {
		c.dirty()
	}
	c.applyClose(now, c.closing.Tick(now))
	c.tickWait(now)
	if c.state != StateReady {
		return
	}
	if c.v2 {
		if acts := c.m2.OnTick(now); len(acts) > 0 {
			c.applyActions2(now, acts)
			c.note(Note{Kind: NoteConsole})
			c.dirty()
		}
	} else if acts := c.m.OnTick(now); len(acts) > 0 {
		c.applyActions(acts)
		c.note(Note{Kind: NoteConsole})
		c.dirty()
	}
	for _, r := range c.store().Due(now) {
		c.send(msg.PkgResync, r)
	}
	for id, p := range c.pend {
		if now.Sub(p.sent) >= CmdTimeout {
			delete(c.pend, id)
			c.note(Note{Kind: NoteCmdTimeout, Result: &CmdResult{ID: id, Cmd: p.cmd, Err: "no_answer", TimedOut: true}})
			c.dirty()
		}
	}
}

// Drain returns and clears everything produced since the last call.
func (c *Client) Drain() Output {
	c.mu.Lock()
	defer c.mu.Unlock()
	o := c.out
	c.out = Output{}
	if len(o.Sounds) > 0 {
		c.snap = nil
	}
	return o
}

// ---------------------------------------------------------------------------- user actions

// Subscribe asks for extra packages (spec 3.2.4). The server answers with Cobra.Subscribed.
func (c *Client) Subscribe(now time.Time, subs ...msg.SubSpec) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state != StateReady {
		return ErrNotReady
	}
	max := DefaultMaxSubs
	if c.welcome != nil && c.welcome.Limits != nil && c.welcome.Limits.MaxSubs > 0 {
		max = c.welcome.Limits.MaxSubs
	}
	total := map[string]bool{}
	for p := range c.refs() {
		total[p] = true
	}
	for _, s := range subs {
		total[s.Pkg] = true
	}
	if len(total) > max {
		return ErrTooManySubs
	}
	for i := range subs {
		if !frame.ValidPackage(subs[i].Pkg) {
			return &ArgError{"pkg", "bad package name"}
		}
	}
	if c.v2 {
		c.m2.AddExplicit(subs)
	} else {
		c.m.AddExplicit(subs)
	}
	c.send(msg.PkgSubscribe, msg.Subscribe{Subs: subs})
	c.dirty()
	return nil
}

// Unsubscribe stops explicit packages; packages still in the console's implicit set stay active.
func (c *Client) Unsubscribe(now time.Time, pkgs ...string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state != StateReady {
		return ErrNotReady
	}
	if c.v2 {
		c.m2.RemoveExplicit(pkgs)
		c.applyActions2(c.lastNow, nil)
	} else {
		c.applyActions(c.m.RemoveExplicit(pkgs))
	}
	c.send(msg.PkgUnsubscribe, msg.Unsubscribe{Pkgs: pkgs})
	c.dirty()
	return nil
}

// UpdateConfig changes the client's capabilities (a peer attached, the theme or audio setting
// changed) and, when CMCP is running, sends a fresh Cobra.Hello (spec 2.5).
func (c *Client) UpdateConfig(now time.Time, f func(*Config)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	f(&c.cfg)
	if c.state == StateReady || c.state == StateHelloSent {
		c.send(msg.PkgHello, c.hello())
		c.dirty()
	}
}

// SetPackCache tells the session which packs the client holds (Hello.packs.cache, at most 16
// most recent) and re-Hellos. Pack hashes in the cache are never reported as wanted.
func (c *Client) SetPackCache(now time.Time, entries []msg.CacheEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cfg.Packs == nil {
		c.cfg.Packs = &msg.HelloPacks{Formats: []int{1}}
	}
	c.cfg.Packs.Cache = append([]msg.CacheEntry(nil), entries...)
	for _, e := range entries {
		c.cache[e.SHA256] = true
	}
	if c.state == StateReady || c.state == StateHelloSent {
		c.send(msg.PkgHello, c.hello())
	}
	c.dirty()
}

// PackAvailable tells the session that the pack with this id is verified, validated and loaded
// (ok) or failed (!ok). It re-resolves the screen (spec 16.6): a pack screen replaces the
// built-in fallback without touching the data state.
func (c *Client) PackAvailable(id, sha256 string, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ok {
		c.avail[id] = true
		c.cache[sha256] = true
		c.note(Note{Kind: NoteConsole, Text: "pack:" + id})
	} else {
		delete(c.avail, id)
		delete(c.wanted, sha256) // a later announcement may retry once
	}
	c.dirty()
}

// ---------------------------------------------------------------------------- commands

// Command validates and queues a Cobra.Cmd. It returns a Ticket (with the echo text) or an
// error; on error nothing is sent and the widget should be shown disabled (spec 6.9).
func (c *Client) Command(now time.Time, name string, args map[string]any) (Ticket, error) {
	return c.command(now, name, args, false, "")
}

// CommandWith is Command with the optional Cobra.Cmd.text ("auto" or "none", spec 4.3.1): "none" asks a
// read-only verb with a result_doc to deliver its result as a data document without printing the typed text.
// It is ignored (the text stays) for every other verb, so a client may always send it for a scan button.
func (c *Client) CommandWith(now time.Time, name string, args map[string]any, text string) (Ticket, error) {
	return c.command(now, name, args, false, text)
}

// CommandFinal is Command for the last message of a continuous control (the stick released);
// it is never throttled (spec 4.6).
func (c *Client) CommandFinal(now time.Time, name string, args map[string]any) (Ticket, error) {
	return c.command(now, name, args, true, "")
}

func (c *Client) command(now time.Time, name string, args map[string]any, final bool, text string) (Ticket, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastNow = now
	if c.state != StateReady {
		return Ticket{}, ErrNotReady
	}
	spec, ok := c.catalog[name]
	if !ok {
		return Ticket{}, ErrUnknownVerb
	}
	if c.v2 {
		if err := c.command2Gate(spec, name); err != nil {
			return Ticket{}, err
		}
	} else if !c.m.Aboard() {
		if len(spec.Consoles) > 0 {
			return Ticket{}, ErrNotAboard
		}
		// a verb usable anywhere (board, ai, ...) still works with no ship
	} else if !c.catalogComplete || !c.m.CanSend(name) {
		return Ticket{}, ErrNotAllowed
	}
	norm, err := ValidateArgs(spec, args, CIDsFromContacts(c.store().Doc(msg.PkgContacts)))
	if err != nil {
		return Ticket{}, err
	}
	// rate limits
	if spec.Continuous() {
		rate := spec.RatePerS
		if rate <= 0 {
			rate = ContinuousRate
		}
		if last, ok := c.lastCmd[name]; ok && !final && now.Sub(last) < time.Duration(float64(time.Second)/rate) {
			return Ticket{}, ErrThrottled
		}
	} else {
		if spec.RatePerS > 0 {
			if last, ok := c.lastCmd[name]; ok && now.Sub(last) < time.Duration(float64(time.Second)/spec.RatePerS) {
				return Ticket{}, ErrThrottled
			}
		}
		total := DefaultCmdRate
		if c.welcome != nil && c.welcome.Limits != nil && c.welcome.Limits.CmdRatePerS > 0 {
			total = c.welcome.Limits.CmdRatePerS
		}
		c.cmdWin = prune(c.cmdWin, now, time.Second)
		if float64(len(c.cmdWin)) >= total {
			return Ticket{}, ErrThrottled
		}
		c.cmdWin = append(c.cmdWin, now)
	}
	if !spec.Continuous() && len(c.pend) >= maxPendingCommands {
		return Ticket{}, ErrTooManyPending
	}
	c.lastCmd[name] = now
	id := c.nextID
	c.nextID++
	if c.nextID == 0 {
		c.nextID = 1
	}
	if !spec.Continuous() {
		c.pend[id] = &pending{cmd: name, sent: now}
	}
	ep := c.m.epoch
	if c.v2 {
		ep = c.epoch2()
	}
	c.send(msg.PkgCmd, msg.Cmd{ID: id, Cmd: name, Args: norm, Epoch: ep, Text: text})
	c.dirty()
	return Ticket{ID: id, Cmd: name, Mutating: spec.Mutating && !spec.Continuous(), Echo: EchoText(spec, norm), ResultDoc: spec.ResultDoc}, nil
}

// EchoText fills the verb's typed form with the arguments: "dmg assign {team}={system}". A verb
// with alternate forms (text_alt) uses the first form, primary first, whose placeholders are all
// supplied: repair.priority with {system, level} echoes "priority <system> <level>", with
// {systems: [...]} it echoes the alternate "priority a b".
func EchoText(spec msg.CommandSpec, args map[string]any) string {
	forms := append([]string{spec.Text}, spec.TextAlt...)
	chosen := forms[0]
	for _, f := range forms {
		if allPlaceholders(f, args) {
			chosen = f
			break
		}
	}
	s := chosen
	for k, v := range args {
		s = strings.ReplaceAll(s, "{"+k+"}", fmtArg(v))
	}
	return strings.TrimSpace(s)
}

func allPlaceholders(form string, args map[string]any) bool {
	for {
		i := strings.IndexByte(form, '{')
		if i < 0 {
			return true
		}
		j := strings.IndexByte(form[i:], '}')
		if j < 0 {
			return true
		}
		if _, ok := args[form[i+1:i+j]]; !ok {
			return false
		}
		form = form[i+j+1:]
	}
}

func fmtArg(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		b, _ := json.Marshal(x)
		return string(b)
	case bool:
		if x {
			return "true"
		}
		return "false"
	case int:
		return fmt.Sprint(x)
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = fmtArg(e)
		}
		return strings.Join(parts, " ")
	}
	return fmt.Sprint(v)
}

// ---------------------------------------------------------------------------- UI snapshot

// UI returns the current model as an immutable snapshot.
func (c *Client) UI() *UI {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.snap != nil && len(c.out.Sounds) == 0 {
		return c.snap
	}
	if c.v2 {
		u := &UI{Rev: c.rev, Generation: c.generation, State: c.state, Proto: c.proto, Server: c.server, Welcome: c.welcome,
			Catalogue: c.catalog, CatalogueComplete: c.catalogComplete, Alert: c.alert, Seqs: map[string]int64{},
			Events: append([]msg.Event(nil), c.events...), Sounds: append([]SoundRequest(nil), c.out.Sounds...), Pending: len(c.pend),
			Scans: copyScans(c.scans), Notice: c.shownNotice, Pulse: c.shownPulse}
		c.buildUI2(u)
		if len(u.Sounds) == 0 {
			c.snap = u
		}
		return u
	}
	act := c.m.ActiveEntry()
	u := &UI{
		Rev: c.rev, Generation: c.generation, State: c.state, Proto: c.proto,
		Server: c.server, Welcome: c.welcome,
		Ship: c.m.shipInfo, HaveShip: c.m.have, Console: c.m.consoleRef(), ConsoleRev: c.m.rev,
		Reason: c.m.reason, AI: c.m.ai, ShipTheme: c.m.shipInfo.Theme,
		Stack:     c.m.StackSnapshot(),
		Screen:    c.m.ResolveScreen(func(id string) bool { return c.avail[id] }),
		Catalogue: c.catalog, CatalogueComplete: c.catalogComplete, Alert: c.alert,
		Docs: c.m.Store().Docs(), Seqs: map[string]int64{},
		Events:  append([]msg.Event(nil), c.events...),
		Sounds:  append([]SoundRequest(nil), c.out.Sounds...),
		Pending: len(c.pend),
		Scans:   copyScans(c.scans),
		Notice:  c.shownNotice,
		Pulse:   c.shownPulse,
		aboard:  c.m.Aboard(),
		Ambient: c.fx.shownLook,
	}
	for _, p := range c.m.Store().Packages() {
		if info, ok := c.m.Store().Info(p); ok && info.HaveLast {
			u.Seqs[p] = info.Last
		}
	}
	if act != nil {
		u.Title, u.ConsoleTheme = act.Title, act.Theme
		u.Readonly = act.Readonly || c.m.ai
		if !u.Readonly && c.catalogComplete {
			if act.Commands != nil {
				u.Commands = append([]string(nil), act.Commands...)
			} else {
				u.Commands = append([]string(nil), c.catalogOrder...)
			}
		}
	}
	u.Subs = c.subs()
	u.LocalScreen, u.Pinned = c.m.local, c.m.pinned
	u.Screens = c.screenOptions(u.Screen.ID)
	if len(u.Sounds) == 0 {
		c.snap = u
	}
	return u
}

func (c *Client) subs() []Sub {
	var out []Sub
	seen := map[string]bool{}
	for _, e := range c.m.StackSnapshot() {
		src := "context"
		if e.Key == "console" {
			src = "console"
		}
		for _, sp := range e.Subscribe {
			if !seen[sp.Pkg] {
				out = append(out, Sub{Pkg: sp.Pkg, RateMS: sp.RateMS, Source: src, OK: true})
				seen[sp.Pkg] = true
			}
		}
	}
	var ex []string
	for p := range c.m.explicit {
		ex = append(ex, p)
	}
	sort.Strings(ex)
	for _, p := range ex {
		if !seen[p] {
			s := c.m.explicit[p]
			sub := Sub{Pkg: p, RateMS: s.RateMS, Source: "client", OK: true}
			if g, ok := c.m.granted[p]; ok {
				sub.OK, sub.Err = g.OK, g.Err
				if g.RateMS != 0 {
					sub.RateMS = g.RateMS
				}
			}
			out = append(out, sub)
			seen[p] = true
		}
	}
	if !seen[msg.PkgShipStatus] {
		out = append(out, Sub{Pkg: msg.PkgShipStatus, Source: "always", OK: true})
	}
	return out
}

// ScanKey is the key of UI.Scans: "<kind>/<cid>" ("<kind>/-" for a report without a contact).
func ScanKey(kind string, cid *int) string {
	if cid == nil {
		return kind + "/-"
	}
	return kind + "/" + fmt.Sprint(*cid)
}

func copyScans(m map[string]msg.ScanReport) map[string]msg.ScanReport {
	out := make(map[string]msg.ScanReport, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
