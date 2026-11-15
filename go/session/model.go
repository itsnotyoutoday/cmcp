package session

import (
	"strings"
	"time"

	"github.com/itsnotyoutoday/cmcp/data"
	"github.com/itsnotyoutoday/cmcp/msg"
)

// Model is the console and data half of the client (spec 3.1, 3.2, 16): which ship, epoch,
// console and screen are current, which packages are active, and the merged documents. It is
// the "ClientModel" of the reference tool; conformance/seq.json and scenarios.json run against it
// directly. Client embeds one and adds the handshake, commands and sound rules.
//
// Model is not safe for concurrent use.
type Model struct {
	ship     string
	epoch    int
	rev      int
	console  *msg.ConsoleRef
	readonly bool
	ai       bool
	commands []string // nil = every verb of the catalogue (the Console message did not restrict)
	implicit []msg.SubSpec
	explicit map[string]msg.SubSpec   // client subscriptions
	granted  map[string]msg.SubStatus // last Cobra.Subscribed set (complete active set)
	screen   string
	title    string
	reason   string
	shipInfo msg.ShipInfo
	have     bool
	conTheme string

	store *data.Store
}

// NewModel returns an empty model.
func NewModel() *Model {
	return &Model{store: data.NewStore("", 0), explicit: map[string]msg.SubSpec{}, granted: map[string]msg.SubStatus{}}
}

// Store exposes the data store (read-mostly).
func (m *Model) Store() *data.Store { return m.store }

// CanSend mirrors ClientModel.can_send of the reference tool: no commands when read-only or
// without a console, and only verbs the Console message listed (all, if it listed none).
func (m *Model) CanSend(cmd string) bool {
	if m.readonly || m.console == nil {
		return false
	}
	if m.commands == nil {
		return true
	}
	for _, c := range m.commands {
		if c == cmd {
			return true
		}
	}
	return false
}

// Active reports whether pkg is in the active set: implicit (the console), explicit (the client
// asked, or the server confirmed) or the always-on Space.Ship.Status (spec 3.2.4).
func (m *Model) Active(pkg string) bool {
	if pkg == msg.PkgShipStatus {
		return true
	}
	for _, s := range m.implicit {
		if s.Pkg == pkg {
			return true
		}
	}
	if _, ok := m.explicit[pkg]; ok {
		return true
	}
	if g, ok := m.granted[pkg]; ok && g.OK {
		return true
	}
	return false
}

// Action names returned by OnConsole (the vocabulary of the vectors).
const (
	ActIgnoreOldConsole = "ignore_old_console"
	ActResetShip        = "reset_ship"
	ActDropState        = "drop_state:"
	ActShow             = "show:"
	ActNeedPack         = "need_pack:"
)

// OnConsole applies a Cobra.Console and returns the actions taken, in order.
func (m *Model) OnConsole(c *msg.Console) []string {
	if c.Rev <= m.rev {
		return []string{ActIgnoreOldConsole}
	}
	m.rev = c.Rev
	var acts []string
	sh := c.Ship
	if sh.ID != m.ship || sh.Epoch != m.epoch {
		m.store.Reset(sh.ID, sh.Epoch)
		m.explicit = map[string]msg.SubSpec{}
		m.granted = map[string]msg.SubStatus{}
		acts = append(acts, ActResetShip)
		m.ship, m.epoch = sh.ID, sh.Epoch
	}
	newSet := map[string]bool{}
	for _, s := range c.Subscribe {
		newSet[s.Pkg] = true
	}
	for _, old := range m.implicit {
		if !newSet[old.Pkg] {
			// the server stopped it; an explicit subscription for the same package keeps it alive
			if _, ex := m.explicit[old.Pkg]; !ex {
				m.store.Forget(old.Pkg)
				acts = append(acts, ActDropState+old.Pkg)
			}
		}
	}
	m.implicit = append([]msg.SubSpec(nil), c.Subscribe...)
	m.ai = sh.AI
	m.console = c.Console
	m.readonly = c.Readonly || m.ai
	m.commands = c.Commands
	m.screen = c.Screen
	m.title = c.Title
	m.reason = c.Reason
	m.shipInfo = sh
	m.conTheme = c.Theme
	m.have = true
	if m.console != nil || m.readonly {
		s := m.screen
		if s == "" {
			s = "none"
		}
		acts = append(acts, ActShow+s)
	} else {
		acts = append(acts, ActShow+"none")
	}
	if sh.Pack != nil {
		acts = append(acts, ActNeedPack+sh.Pack.ID)
	}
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

// SetGranted records a Cobra.Subscribed (the complete active set) and forgets packages that
// left it and are neither implicit nor Space.Ship.Status.
func (m *Model) SetGranted(subs []msg.SubStatus) (dropped []string) {
	old := m.granted
	m.granted = map[string]msg.SubStatus{}
	for _, s := range subs {
		m.granted[s.Pkg] = s
	}
	for pkg, s := range old {
		if !s.OK {
			continue
		}
		if g, ok := m.granted[pkg]; ok && g.OK {
			continue
		}
		if m.Active(pkg) && !m.requestedExplicitly(pkg) {
			continue
		}
		if !m.Active(pkg) {
			m.store.Forget(pkg)
			dropped = append(dropped, pkg)
		}
	}
	// failed requests are no longer "explicit"
	for _, s := range subs {
		if !s.OK {
			delete(m.explicit, s.Pkg)
		}
	}
	return dropped
}

func (m *Model) requestedExplicitly(pkg string) bool {
	_, ok := m.explicit[pkg]
	return ok
}

// AddExplicit records client subscriptions (sent in Cobra.Subscribe).
func (m *Model) AddExplicit(subs []msg.SubSpec) {
	for _, s := range subs {
		m.explicit[s.Pkg] = s
	}
}

// RemoveExplicit records Cobra.Unsubscribe and forgets state of packages no longer active.
func (m *Model) RemoveExplicit(pkgs []string) (dropped []string) {
	for _, p := range pkgs {
		delete(m.explicit, p)
		delete(m.granted, p)
		if !m.Active(p) {
			m.store.Forget(p)
			dropped = append(dropped, p)
		}
	}
	return dropped
}

// ResolveScreen applies spec 16.6: a pack screen whose pack is unavailable shows the built-in
// screen of the same console meanwhile.
func (m *Model) ResolveScreen(packAvailable func(packID string) bool) ScreenRef {
	ref := ScreenRef{ID: m.screen, Resolved: m.screen}
	if m.screen == "" {
		return ref
	}
	i := strings.IndexByte(m.screen, '/')
	if i < 0 {
		return ref
	}
	ref.PackID = m.screen[:i]
	if m.shipInfo.Pack != nil && m.shipInfo.Pack.ID == ref.PackID {
		p := *m.shipInfo.Pack
		ref.PackWanted = &p
	}
	if packAvailable != nil && packAvailable(ref.PackID) {
		return ref
	}
	ref.Fallback = true
	switch {
	case m.console != nil:
		ref.Resolved = "std." + m.console.ID
	default:
		ref.Resolved = ""
	}
	return ref
}
