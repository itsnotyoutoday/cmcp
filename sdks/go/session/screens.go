package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
	"github.com/itsnotyoutoday/cmcp/sdks/go/schema"
)

// ScreenInfo describes a screen the client can show: what it needs and which console it belongs to.
// The client supplies the catalogue (Config.ScreenCatalog; package pack provides one for the
// built-in std.* screens and loaded packs) because the session knows nothing about pack contents.
type ScreenInfo struct {
	ID      string // "std.sensors" or "<packid>/<screen>"
	Title   string
	Console string   // the console this screen is designed for ("" = any)
	Needs   []string // packages it reads (besides Space.Ship.Status, always on)
	// ContextOnly: shown in the menu only while its context (room, away team) is active.
	ContextOnly bool
}

// ScreenOption is one entry of the screen menu (UI.Screens): what the player may switch the locally
// displayed screen to.
type ScreenOption struct {
	ID    string
	Title string
	// Available is true when the current console may subscribe to every package the screen needs.
	Available bool
	// Reason and HintCmd say why a screen is dimmed and how to get it: "needs Crew.Medical" /
	// "man medical".
	Reason  string
	HintCmd string
	Active  bool // the screen currently shown (local override or the context's own)
	Needs   []string
	// State is own | alternate | viewable | context | locked (spec 6.14); Hint is "man <console> to use" when locked.
	State string
	Hint  string
}

// MenuScreens is what the screen menu shows (6.14): only the AVAILABLE screens, in menu order, the current
// one marked Active. UI.Screens keeps the full list with the reasons for listings.
func MenuScreens(all []ScreenOption) []ScreenOption {
	var out []ScreenOption
	for _, o := range all {
		if o.Available {
			out = append(out, o)
		}
	}
	return out
}

// MenuScreens returns the available screens of the screen menu.
func (u UI) MenuScreens() []ScreenOption { return MenuScreens(u.Screens) }

// Screen menu errors.
var (
	ErrNoSuchScreen      = errors.New("session: no such screen")
	ErrScreenUnavailable = errors.New("session: this console may not subscribe to the data of that screen")
)

// ScreenError carries the hint for an unavailable screen.
type ScreenError struct {
	Screen  string
	Reason  string
	HintCmd string
}

func (e *ScreenError) Error() string {
	return fmt.Sprintf("session: screen %s unavailable: %s (%s)", e.Screen, e.Reason, e.HintCmd)
}
func (e *ScreenError) Unwrap() error { return ErrScreenUnavailable }

var (
	idxOnce sync.Once
	idxCons map[string][]string // package -> consoles ("*" = every console)
	idxOrd  []string            // console ids in first-seen order
)

func loadIndex() {
	idxOnce.Do(func() {
		idxCons = map[string][]string{}
		raw, err := schema.File("index.json")
		if err != nil {
			return
		}
		var f struct {
			Packages map[string]struct{ Consoles []string } `json:"packages"`
		}
		if json.Unmarshal(raw, &f) != nil {
			return
		}
		seen := map[string]bool{}
		for p, v := range f.Packages {
			idxCons[p] = v.Consoles
			for _, c := range v.Consoles {
				if c != "*" && !seen[c] {
					seen[c] = true
					idxOrd = append(idxOrd, c)
				}
			}
		}
		sort.Strings(idxOrd)
	})
}

// DefaultCanSubscribe says whether a console may subscribe to a package, from schemas/index.json
// (spec 5.3, 18.6). Packages the index does not list, and Space.Ship.Status, are allowed. A server
// that differs announces its own table; clients may pass Config.CanSubscribe.
func DefaultCanSubscribe(console, pkg string) bool {
	loadIndex()
	if pkg == msg.PkgShipStatus {
		return true
	}
	cs, ok := idxCons[pkg]
	if !ok || len(cs) == 0 {
		return true
	}
	for _, c := range cs {
		if c == "*" || c == console {
			return true
		}
	}
	return false
}

// consolesFor lists the consoles that may subscribe to every package in needs, preferred first.
func consolesFor(preferred string, needs []string, can func(console, pkg string) bool) []string {
	loadIndex()
	cands := append([]string{}, idxOrd...)
	if preferred != "" {
		cands = append([]string{preferred}, cands...)
	}
	var out []string
	seen := map[string]bool{}
	for _, c := range cands {
		if seen[c] {
			continue
		}
		seen[c] = true
		ok := true
		for _, p := range needs {
			if !can(c, p) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, c)
		}
	}
	return out
}

func (c *Client) canSub(console, pkg string) bool {
	if c.cfg.CanSubscribe != nil {
		return c.cfg.CanSubscribe(console, pkg)
	}
	return DefaultCanSubscribe(console, pkg)
}

// currentConsole returns the id of the console the player mans ("" when none).
func (c *Client) currentConsole() string {
	if _, it := c.m.find("console"); it != nil && it.e.ID != "console" {
		return it.e.ID
	}
	return ""
}

// screenOptions computes the screen menu (spec 6.14) with AvailableScreens: the console's own screen and
// alternates (18.2.1), then the rest of the catalogue; screens needing packages the console may not subscribe
// to are locked (dimmed, "man <console>"); context-only screens appear while their context is active. Screens
// the catalogue does not know (Welcome.consoles screens, the active pack screen) are listed as viewable.
// Caller holds c.mu.
func (c *Client) screenOptions(shown string) []ScreenOption {
	if c.v2 {
		return c.screenOptions2(shown)
	}
	console := c.currentConsole()
	var catalogue []ScreenMeta
	infos := map[string]ScreenInfo{}
	if c.cfg.ScreenCatalog != nil {
		for _, i := range c.cfg.ScreenCatalog() {
			infos[i.ID] = i
			catalogue = append(catalogue, ScreenMeta{ID: i.ID, Needs: i.Needs, ContextOnly: i.ContextOnly})
		}
	}
	permitted := map[string]map[string]bool{}
	for _, con := range ConsoleOrder {
		if c.cfg.CanSubscribe == nil {
			permitted[con] = PermittedSet(con)
			continue
		}
		set := map[string]bool{msg.PkgShipStatus: true}
		for _, m := range catalogue {
			for _, p := range m.Needs {
				if c.cfg.CanSubscribe(con, p) {
					set[p] = true
				}
			}
		}
		permitted[con] = set
	}
	var contexts []string
	for _, e := range c.m.StackSnapshot() {
		contexts = append(contexts, e.Screen, BuiltinScreenFor(e.Kind, e.ID))
	}
	var entries []MenuEntry
	if _, ok := DefaultScreenMapping[console]; ok {
		entries = AvailableScreens(console, DefaultScreenMapping, catalogue, permitted, ConsoleOrder, contexts)
	} else {
		for _, m := range catalogue {
			if !m.ContextOnly {
				entries = append(entries, MenuEntry{Screen: m.ID, State: StateViewable})
			}
		}
	}
	seen := map[string]bool{}
	for _, e := range entries {
		seen[e.Screen] = true
	}
	extra := func(id, title string) {
		// a menu entry is a screen id ("std.helm"), never a pack id ("fspace-std")
		if _, known := infos[id]; id != "" && !seen[id] && (known || strings.Contains(id, ".")) {
			seen[id] = true
			entries = append(entries, MenuEntry{Screen: id, State: StateViewable})
			if _, ok := infos[id]; !ok {
				infos[id] = ScreenInfo{ID: id, Title: title}
			}
		}
	}
	if c.welcome != nil {
		for _, cd := range c.welcome.Consoles {
			if cd.ID == console {
				for _, sc := range cd.Screens {
					extra(sc, sc)
				}
			}
		}
	}
	if a := c.m.ActiveEntry(); a != nil {
		extra(a.Screen, a.Screen)
	}
	out := make([]ScreenOption, 0, len(entries))
	for _, e := range entries {
		i := infos[e.Screen]
		o := ScreenOption{ID: e.Screen, Title: i.Title, Needs: i.Needs, State: e.State, Hint: e.Hint, Available: e.State != StateLocked, Active: e.Screen == shown}
		if o.Title == "" {
			o.Title = e.Screen
		}
		if !o.Available {
			var bad []string
			for _, p := range i.Needs {
				if !permitted[console][p] {
					bad = append(bad, p)
				}
			}
			o.Reason = "needs " + strings.Join(bad, ", ")
			o.HintCmd = strings.TrimSuffix(e.Hint, " to use")
		}
		out = append(out, o)
	}
	return out
}

// ShowScreen switches the LOCALLY displayed screen to id (spec 18.2.1 screen menu). It adds the
// explicit subscriptions the screen needs through the same reference-counted machinery as any other
// holder (only packages nobody holds yet cost a Cobra.Subscribe) and releases the previous screen's.
// A screen whose data the current console may not subscribe is refused with a *ScreenError carrying
// the "man <console>" hint; nothing changes then. The override lasts until ClearScreen, a console
// change, a ship hop or a disconnect (unless pinned, PinScreen).
func (c *Client) ShowScreen(now time.Time, id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state != StateReady {
		return ErrNotReady
	}
	if c.v2 {
		return c.showScreen2(id)
	}
	var opt *ScreenOption
	opts := c.screenOptions(c.effectiveScreenID())
	for i := range opts {
		if opts[i].ID == id {
			opt = &opts[i]
		}
	}
	if opt == nil {
		return ErrNoSuchScreen
	}
	if !opt.Available {
		return &ScreenError{Screen: id, Reason: opt.Reason, HintCmd: opt.HintCmd}
	}
	if a := c.m.ActiveEntry(); a != nil && a.Screen == id && c.m.local == "" {
		return nil // already the context's own screen
	}
	c.acquireScreen(id, opt.Needs)
	return nil
}

func (c *Client) effectiveScreenID() string {
	if c.v2 {
		if a := c.m2.active(); a != nil {
			return c.layoutRef(a)
		}
		return ""
	}
	if c.m.local != "" {
		return c.m.local
	}
	if a := c.m.ActiveEntry(); a != nil {
		return a.Screen
	}
	return ""
}

// acquireScreen sets the local override and (un)subscribes. Caller holds c.mu.
func (c *Client) acquireScreen(id string, needs []string) {
	c.releaseScreenLocked()
	c.m.local = id
	var fresh []msg.SubSpec
	refs := c.m.Refcounts()
	for _, p := range needs {
		if p == msg.PkgShipStatus || c.m.screenHold[p] {
			continue
		}
		c.m.screenHold[p] = true
		if refs[p] == 0 {
			fresh = append(fresh, msg.SubSpec{Pkg: p})
			c.m.screenSent[p] = true
		}
	}
	if len(fresh) > 0 {
		c.send(msg.PkgSubscribe, msg.Subscribe{Subs: fresh})
	}
	c.note(Note{Kind: NoteConsole, Text: "screen:" + id})
	c.dirty()
}

// releaseScreenLocked drops the local override's holds; packages it subscribed on the wire are
// unsubscribed and their state forgotten when nobody else holds them.
func (c *Client) releaseScreenLocked() {
	if len(c.m.screenHold) == 0 && c.m.local == "" {
		return
	}
	var unsub []string
	for p := range c.m.screenHold {
		if c.m.screenSent[p] {
			unsub = append(unsub, p)
		}
	}
	held := make([]string, 0, len(c.m.screenHold))
	for p := range c.m.screenHold {
		held = append(held, p)
	}
	sort.Strings(held)
	sort.Strings(unsub)
	c.m.screenHold = map[string]bool{}
	c.m.screenSent = map[string]bool{}
	c.m.local = ""
	if len(unsub) > 0 {
		c.send(msg.PkgUnsubscribe, msg.Unsubscribe{Pkgs: unsub})
	}
	c.applyActions(c.m.dropOrphans(held))
}

// ClearScreen returns to the context's own screen (releasing the local override's subscriptions)
// and unpins.
func (c *Client) ClearScreen(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.v2 {
		c.m2.local, c.m2.pinned = "", false
		c.note(Note{Kind: NoteConsole, Text: "screen:"})
		c.dirty()
		return
	}
	c.m.pinned = false
	c.releaseScreenLocked()
	c.note(Note{Kind: NoteConsole, Text: "screen:"})
	c.dirty()
}

// PinScreen keeps the local override across console changes (ship hops and disconnects still clear
// it). Unpinning leaves the screen shown until the next console change.
func (c *Client) PinScreen(now time.Time, pin bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.v2 {
		c.m2.pinned = pin && c.m2.local != ""
	} else {
		c.m.pinned = pin && c.m.local != ""
	}
	c.dirty()
}

// NextScreen / PrevScreen cycle the local screen through the AVAILABLE menu entries (keyboard
// cycling), wrapping; they return the id switched to.
func (c *Client) NextScreen(now time.Time) (string, error) { return c.cycleScreen(now, 1) }

// PrevScreen is NextScreen backwards.
func (c *Client) PrevScreen(now time.Time) (string, error) { return c.cycleScreen(now, -1) }

func (c *Client) cycleScreen(now time.Time, dir int) (string, error) {
	c.mu.Lock()
	opts := c.screenOptions(c.effectiveScreenID())
	c.mu.Unlock()
	var avail []ScreenOption
	cur := -1
	for _, o := range opts {
		if o.Available {
			if o.Active {
				cur = len(avail)
			}
			avail = append(avail, o)
		}
	}
	if len(avail) == 0 {
		return "", ErrNoSuchScreen
	}
	next := 0
	if cur >= 0 {
		next = (cur + dir + len(avail)) % len(avail)
	} else if dir < 0 {
		next = len(avail) - 1
	}
	id := avail[next].ID
	return id, c.ShowScreen(now, id)
}

// consoleChanged resets the local view when the manned console changed: every subscription of the old local
// view is released; the view returns to the console's own screen UNLESS the player pinned it and it is still
// available (not locked) in the new menu, in which case it stays and re-acquires what it now needs. Caller
// holds c.mu.
func (c *Client) consoleChanged(before string) {
	if after := c.currentConsole(); after == before || c.m.local == "" {
		return
	}
	id, pinned := c.m.local, c.m.pinned
	c.releaseScreenLocked()
	if !pinned {
		return
	}
	for _, o := range c.screenOptions(id) {
		if o.ID == id && o.Available {
			c.acquireScreen(id, o.Needs)
			c.m.pinned = true
			return
		}
	}
	c.m.pinned = false
}
