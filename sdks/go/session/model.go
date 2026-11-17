package session

import (
	"sort"
	"strings"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/data"
	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
)

// Model is the console, context and data half of the client (spec 3.1, 3.2, 3.3, 16): which ship,
// epoch and contexts are current, which packages are held, and the merged documents. It is the
// "ClientModel" of the reference tool; the vectors of conformance/seq.json, scenarios.json and
// contexts.json run against it directly. Client embeds one and adds the handshake, commands and
// sound rules.
//
// The context stack. Cobra.Console is the "console" entry of the stack (key "console", default
// priority 100); Cobra.Context pushes, pops, clears and sets the others (rooms 50, away teams 60,
// events 80, docking 40). The ACTIVE context is the one with the highest priority, ties broken by
// the most recent arrival; it alone decides the screen and the offered commands. Every context keeps
// its data while another is on top: packages are reference counted (each context listing a package
// is one holder, each explicit client subscription another) and a package's state is dropped only
// when its last holder goes.
//
// Model is not safe for concurrent use.
type Model struct {
	// retired maps a ship id to the epoch the player left it at: late messages naming it at that epoch or lower
	// are ignored (spec 3.1.1).
	retired map[string]int
	ship    string
	epoch   int
	rev     int
	ai      bool
	have    bool
	stack   []*ctxItem // push order
	arrival int64
	shown   string // effective active screen id announced last ("" = none)

	explicit map[string]msg.SubSpec // client subscriptions
	// local screen override (the screen menu): its id, whether it survives console changes, the packages
	// it holds and the ones it subscribed on the wire
	local      string
	pinned     bool
	screenHold map[string]bool
	screenSent map[string]bool
	granted    map[string]msg.SubStatus // last Cobra.Subscribed (informational)
	shipInfo   msg.ShipInfo
	reason     string

	store *data.Store
}

type ctxItem struct {
	e        msg.ContextEntry
	prio     int
	arrival  int64
	deadline time.Time // zero: no ttl
}

// NewModel returns an empty model.
func NewModel() *Model {
	return &Model{retired: map[string]int{}, store: data.NewStore("", 0), explicit: map[string]msg.SubSpec{}, granted: map[string]msg.SubStatus{}, screenHold: map[string]bool{}, screenSent: map[string]bool{}}
}

// Store exposes the data store (read-mostly).
func (m *Model) Store() *data.Store { return m.store }

// Action names returned by the model (the vocabulary of the vectors).
const (
	ActIgnoreOldConsole = "ignore_old_console"
	ActIgnoreOldContext = "ignore_old_context"
	ActIgnoreRetired    = "ignore_retired_ship"
	ActNoShip           = "no_ship"
	ActIgnoreStalePush  = "ignore_stale_push"
	ActIgnoreStalePop   = "ignore_stale_pop"
	ActResetShip        = "reset_ship"
	ActDropState        = "drop_state:"
	ActShow             = "show:"
	ActNeedPack         = "need_pack:"
	ActPush             = "push:"
	ActPop              = "pop:"
	ActExpire           = "expire:"
	ActSet              = "set"
	ActClear            = "clear"
	ActClearAll         = "clear_all"
)

// MaxStack is the largest stack a server may set (schema maxItems).
const MaxStack = 16

func (m *Model) active() *ctxItem {
	var best *ctxItem
	for _, it := range m.stack {
		if best == nil || it.prio > best.prio || (it.prio == best.prio && it.arrival > best.arrival) {
			best = it
		}
	}
	return best
}

func (m *Model) activeScreen() string {
	if a := m.active(); a != nil {
		return a.e.Screen
	}
	return ""
}

func (m *Model) find(key string) (int, *ctxItem) {
	for i, it := range m.stack {
		if it.e.Key == key {
			return i, it
		}
	}
	return -1, nil
}

// CanSend mirrors ClientModel.can_send of the reference tool: commands come from the active
// context only; none when read-only, on an AI ship or without a context; and only verbs the
// context listed (all, when it listed none).
func (m *Model) CanSend(cmd string) bool {
	a := m.active()
	if a == nil || m.ai || a.e.Readonly {
		return false
	}
	if a.e.Commands == nil {
		return true
	}
	for _, c := range a.e.Commands {
		if c == cmd {
			return true
		}
	}
	return false
}

// Refcounts returns, per package, the number of holders: contexts listing it plus explicit
// client subscriptions.
func (m *Model) Refcounts() map[string]int {
	r := map[string]int{}
	for _, it := range m.stack {
		seen := map[string]bool{}
		for _, s := range it.e.Subscribe {
			if !seen[s.Pkg] {
				seen[s.Pkg] = true
				r[s.Pkg]++
			}
		}
	}
	for p := range m.explicit {
		r[p]++
	}
	for p := range m.screenHold {
		r[p]++
	}
	return r
}

// Active reports whether pkg is wanted: held by a context or an explicit subscription, or the
// always-on Space.Ship.Status (spec 3.2.4).
func (m *Model) Active(pkg string) bool {
	if pkg == msg.PkgShipStatus {
		return true
	}
	return m.Refcounts()[pkg] > 0
}

// StackKeys returns the context keys in push order.
func (m *Model) StackKeys() []string {
	keys := make([]string, 0, len(m.stack))
	for _, it := range m.stack {
		keys = append(keys, it.e.Key)
	}
	return keys
}

// ActiveScreen returns the screen id of the active context ("" when none).
func (m *Model) ActiveScreen() string { return m.activeScreen() }

// dropOrphans forgets the state of packages in candidates (ordered, de-duplicated by the caller)
// that no longer have a holder, and returns the drop_state actions.
func (m *Model) dropOrphans(candidates []string) []string {
	refs := m.Refcounts()
	var acts []string
	seen := map[string]bool{}
	for _, p := range candidates {
		if seen[p] || refs[p] > 0 || p == msg.PkgShipStatus {
			continue
		}
		seen[p] = true
		if _, ok := m.store.Info(p); ok {
			m.store.Forget(p)
		}
		acts = append(acts, ActDropState+p)
	}
	return acts
}

func subPkgs(items ...*ctxItem) []string {
	var out []string
	for _, it := range items {
		for _, s := range it.e.Subscribe {
			out = append(out, s.Pkg)
		}
	}
	return out
}

func (m *Model) resetShip(id string, epoch int) {
	if m.ship != "" && m.ship != NoShipID && m.ship != id {
		if m.retired[m.ship] < m.epoch {
			m.retired[m.ship] = m.epoch // leaving a ship for another retires it too
		}
	}
	m.store.Reset(id, epoch)
	m.explicit = map[string]msg.SubSpec{}
	m.granted = map[string]msg.SubStatus{}
	m.stack = nil
	m.ai = false
	m.shown = ""
	m.local, m.pinned = "", false
	m.screenHold, m.screenSent = map[string]bool{}, map[string]bool{}
	m.ship, m.epoch = id, epoch
}

// NoShipID is the ship id of the "no ship" sentinel Cobra.Console (spec 3.1.1); it is never a real ship.
const NoShipID = "none"

// Aboard is true only while the most recent Cobra.Console or Cobra.Context of this connection names a real ship
// (id not "none"). A retained ship, ship id or Space.Ship.Status is never proof of being aboard.
func (m *Model) Aboard() bool { return m.ship != "" && m.ship != NoShipID }

func (m *Model) retiredShip(id string, epoch int) bool {
	e, ok := m.retired[id]
	return ok && id != NoShipID && epoch <= e
}

// Disconnect discards everything, including the rev counter (the server's counters restart on a
// new connection): the "clear_all" of conformance/contexts.json.
func (m *Model) Disconnect() []string {
	*m = *NewModel()
	return []string{ActClearAll}
}

func (m *Model) showAct() string {
	s := m.activeScreen()
	if s == "" {
		s = "none"
	}
	return ActShow + s
}

func (m *Model) newItem(e msg.ContextEntry, now time.Time) *ctxItem {
	e.Name, e.Title, e.MannedBy = msg.SanitizeText(e.Name), msg.SanitizeText(e.Title), msg.SanitizeText(e.MannedBy)
	m.arrival++
	it := &ctxItem{e: e, prio: e.DefaultPriority(), arrival: m.arrival}
	if e.TTLS > 0 {
		it.deadline = now.Add(time.Duration(e.TTLS * float64(time.Second)))
	}
	return it
}

// OnConsole applies a Cobra.Console and returns the actions taken, in order. The console becomes
// (or replaces) the "console" entry of the stack; with console null and no read-only flag the entry
// is removed. A show action is always emitted (the screen the client should now draw).
func (m *Model) OnConsole(c *msg.Console, now time.Time) []string {
	if c.Rev <= m.rev {
		return []string{ActIgnoreOldConsole}
	}
	m.rev = c.Rev
	var acts []string
	sh := c.Ship
	if m.retiredShip(sh.ID, sh.Epoch) {
		return []string{ActIgnoreRetired}
	}
	if sh.ID == NoShipID {
		// 3.1.1: the "no ship" state: drop the ship model, every data document, all subscriptions (explicit too)
		// and all contexts; remember the retired ship; draw no CMCP screen. A repeated sentinel changes nothing.
		if m.Aboard() {
			if e := m.retired[m.ship]; m.epoch > e || e == 0 {
				m.retired[m.ship] = m.epoch
			}
		}
		if m.ship != NoShipID || m.epoch != sh.Epoch || len(m.stack) > 0 || len(m.explicit) > 0 {
			m.resetShip(NoShipID, sh.Epoch)
			acts = append(acts, ActResetShip)
		}
		m.ai, m.shipInfo, m.have, m.reason = false, msg.ShipInfo{}, false, c.Reason
		m.shown = ""
		return append(acts, ActNoShip, ActShow+"none")
	}
	if sh.ID != m.ship || sh.Epoch != m.epoch {
		m.resetShip(sh.ID, sh.Epoch)
		acts = append(acts, ActResetShip)
	}
	i, old := m.find("console")
	var oldPkgs []string
	if old != nil {
		oldPkgs = subPkgs(old)
	}
	m.ai = sh.AI
	if c.Console != nil || c.Readonly {
		e := msg.ContextEntry{Key: "console", Kind: "console", Screen: c.Screen, Title: c.Title, Subscribe: c.Subscribe,
			Commands: c.Commands, Readonly: c.Readonly || sh.AI, Theme: c.Theme}
		if c.Console != nil {
			e.ID, e.Name, e.MannedBy = c.Console.ID, c.Console.Name, c.Console.MannedBy
		} else {
			e.ID = "console"
		}
		it := m.newItem(e, now)
		if old != nil {
			it.arrival = old.arrival
			m.stack[i] = it
		} else {
			m.stack = append(m.stack, it)
		}
	} else if old != nil {
		m.stack = append(m.stack[:i], m.stack[i+1:]...)
	}
	acts = append(acts, m.dropOrphans(oldPkgs)...)
	m.shipInfo, m.have, m.reason = sh, true, c.Reason
	m.shown = m.activeScreen()
	acts = append(acts, m.showAct())
	if sh.Pack != nil {
		acts = append(acts, ActNeedPack+sh.Pack.ID)
	}
	return acts
}

// OnContext applies a Cobra.Context (push, pop, clear, set) and returns the actions taken. The
// rev counter is shared with Cobra.Console. A show action is emitted only when the active screen changed.
func (m *Model) OnContext(c *msg.Context, now time.Time) []string {
	if c.Rev <= m.rev {
		return []string{ActIgnoreOldContext}
	}
	m.rev = c.Rev
	var acts []string
	if m.retiredShip(c.Ship.ID, c.Ship.Epoch) {
		return []string{ActIgnoreRetired}
	}
	if c.Ship.ID != m.ship || c.Ship.Epoch != m.epoch {
		m.resetShip(c.Ship.ID, c.Ship.Epoch)
		m.shipInfo = msg.ShipInfo{ID: c.Ship.ID, Epoch: c.Ship.Epoch}
		m.have = true
		acts = append(acts, ActResetShip)
	}
	before := m.activeScreen()
	replaced, replacedKey := false, ""
	switch c.Op {
	case "push":
		e := *c.Context
		i, ex := m.find(e.Key)
		if ex != nil && e.Ctx < ex.e.Ctx {
			return append(acts, ActIgnoreStalePush)
		}
		if ex != nil && e.Ctx == ex.e.Ctx {
			acts = append(acts, ActPush+e.Key) // idempotent re-announce
			break
		}
		it := m.newItem(e, now)
		var old []string
		if ex != nil {
			replaced, replacedKey = true, e.Key
			old = subPkgs(ex)
			m.stack = append(m.stack[:i], m.stack[i+1:]...)
		}
		m.stack = append(m.stack, it)
		acts = append(acts, ActPush+e.Key)
		acts = append(acts, m.dropOrphans(old)...)
	case "pop":
		i, ex := m.find(c.Key)
		if ex == nil || ex.e.Ctx != c.Ctx {
			return append(acts, ActIgnoreStalePop)
		}
		m.stack = append(m.stack[:i], m.stack[i+1:]...)
		acts = append(acts, ActPop+c.Key)
		acts = append(acts, m.dropOrphans(subPkgs(ex))...)
	case "clear":
		old := subPkgs(m.stack...)
		m.stack = nil
		acts = append(acts, ActClear)
		acts = append(acts, m.dropOrphans(old)...)
	case "set":
		old := subPkgs(m.stack...)
		m.stack = nil
		for _, e := range c.Stack {
			m.stack = append(m.stack, m.newItem(e, now))
		}
		acts = append(acts, ActSet)
		acts = append(acts, m.dropOrphans(old)...)
	}
	if after := m.activeScreen(); after != before || (replaced && m.active() != nil && m.active().e.Key == replacedKey) {
		acts = append(acts, m.showAct()) // also when the active room context was replaced (a new name)
	}
	m.shown = m.activeScreen()
	return acts
}

// OnTick expires contexts whose ttl_s is up (spec 3.3) and returns the actions taken.
func (m *Model) OnTick(now time.Time) []string {
	var acts []string
	before := m.activeScreen()
	var keep []*ctxItem
	var gone []*ctxItem
	for _, it := range m.stack {
		if !it.deadline.IsZero() && !now.Before(it.deadline) {
			gone = append(gone, it)
			continue
		}
		keep = append(keep, it)
	}
	if len(gone) == 0 {
		return nil
	}
	m.stack = keep
	for _, it := range gone {
		acts = append(acts, ActExpire+it.e.Key)
		acts = append(acts, m.dropOrphans(subPkgs(it))...)
	}
	if m.activeScreen() != before {
		acts = append(acts, m.showAct())
	}
	m.shown = m.activeScreen()
	return acts
}

// OnData applies one data envelope for pkg.
func (m *Model) OnData(pkg string, d *msg.Data, now time.Time) data.Result {
	if d.Ship != m.ship || d.Epoch != m.epoch {
		return data.Result{Actions: []data.Action{data.DropStale}}
	}
	if !m.Active(pkg) {
		return data.Result{Actions: []data.Action{data.DropUnsubscribed}}
	}
	return m.store.Apply(pkg, d, now)
}

// AddExplicit records client subscriptions (sent in Cobra.Subscribe); each is one holder of its package.
func (m *Model) AddExplicit(subs []msg.SubSpec) {
	for _, s := range subs {
		m.explicit[s.Pkg] = s
	}
}

// RemoveExplicit records Cobra.Unsubscribe and returns the drop_state actions for packages whose
// last holder it was.
func (m *Model) RemoveExplicit(pkgs []string) []string {
	for _, p := range pkgs {
		delete(m.explicit, p)
		delete(m.granted, p)
	}
	return m.dropOrphans(pkgs)
}

// SetGranted records a Cobra.Subscribed (the complete active set the server reports). Requests the
// server rejected stop being holders and their state is dropped.
func (m *Model) SetGranted(subs []msg.SubStatus) []string {
	m.granted = map[string]msg.SubStatus{}
	var failed []string
	for _, s := range subs {
		m.granted[s.Pkg] = s
		if !s.OK {
			if _, ok := m.explicit[s.Pkg]; ok {
				delete(m.explicit, s.Pkg)
				failed = append(failed, s.Pkg)
			}
			if m.screenHold[s.Pkg] {
				delete(m.screenHold, s.Pkg)
				delete(m.screenSent, s.Pkg)
				failed = append(failed, s.Pkg)
			}
		}
	}
	return m.dropOrphans(failed)
}

// ResolveScreen applies spec 16.6: a pack screen whose pack is unavailable shows the built-in
// screen of the same console (or room) meanwhile: "std.<id>".
func (m *Model) ResolveScreen(packAvailable func(packID string) bool) ScreenRef {
	if m.local != "" {
		ref := ScreenRef{ID: m.local, Resolved: m.local}
		if i := strings.IndexByte(m.local, '/'); i > 0 {
			ref.PackID = m.local[:i]
			if packAvailable == nil || !packAvailable(ref.PackID) {
				ref.Fallback = true
				name := m.local[i+1:]
				if s, ok := consoleScreen[name]; ok {
					ref.Resolved = s
				} else {
					ref.Resolved = "std." + name
				}
			}
		}
		return ref
	}
	a := m.active()
	if a == nil {
		return ScreenRef{}
	}
	screen := a.e.Screen
	ref := ScreenRef{ID: screen, Resolved: screen}
	i := strings.IndexByte(screen, '/')
	if i < 0 {
		return ref
	}
	ref.PackID = screen[:i]
	if m.shipInfo.Pack != nil && m.shipInfo.Pack.ID == ref.PackID {
		p := *m.shipInfo.Pack
		ref.PackWanted = &p
	}
	if packAvailable != nil && packAvailable(ref.PackID) {
		return ref
	}
	ref.Fallback = true
	ref.Resolved = BuiltinScreenFor(a.e.Kind, a.e.ID)
	return ref
}

// StackSnapshot returns the stack ordered by priority ascending (the active entry is last).
func (m *Model) StackSnapshot() []StackEntry {
	act := m.active()
	out := make([]StackEntry, 0, len(m.stack))
	for _, it := range m.stack {
		out = append(out, StackEntry{ContextEntry: it.e, Priority: it.prio, Expires: it.deadline, Active: it == act, arrival: it.arrival})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority < out[j].Priority
		}
		return out[i].arrival < out[j].arrival
	})
	return out
}

// consoleRef returns the console entry as a ConsoleRef, or nil.
func (m *Model) consoleRef() *msg.ConsoleRef {
	if _, it := m.find("console"); it != nil && it.e.ID != "console" {
		return &msg.ConsoleRef{ID: it.e.ID, Name: it.e.Name, MannedBy: it.e.MannedBy}
	}
	if _, it := m.find("console"); it != nil {
		return nil
	}
	return nil
}

// ActiveEntry returns a copy of the active context entry, or nil.
func (m *Model) ActiveEntry() *msg.ContextEntry {
	if a := m.active(); a != nil {
		e := a.e
		return &e
	}
	return nil
}

var consoleScreen = map[string]string{
	"command": "std.command", "navigation": "std.helm", "tactical": "std.tactical", "operations": "std.operations",
	"engineering": "std.power", "science": "std.sensors", "communications": "std.communications",
	"medical": "std.medical", "security": "std.security",
}

var roomScreen = map[string]string{
	"transporter": "std.transporter", "sickbay": "std.medical", "engineering": "std.engineering",
	"cargo": "std.cargo", "brig": "std.security", "shiproom": "std.shiproom",
}

// BuiltinScreenFor maps a context to its built-in std.* screen (spec 18.2.1): navigation -> std.helm,
// science -> std.sensors, engineering -> std.power, the other consoles to the screen of their own
// name; rooms transporter/sickbay/engineering/cargo/brig to std.transporter/medical/engineering/cargo/
// security; away teams to std.away. An unknown id falls back to "std.<id>" (clients then check that
// pack.Builtin knows it).
func BuiltinScreenFor(kind, id string) string {
	switch kind {
	case "console":
		if s, ok := consoleScreen[id]; ok {
			return s
		}
	case "room":
		if s, ok := roomScreen[id]; ok {
			return s
		}
	case "away":
		return "std.away"
	}
	return "std." + id
}
