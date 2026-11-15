package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/itsnotyoutoday/cmcp/msg"
	"github.com/itsnotyoutoday/cmcp/schema"
)

// ScreenInfo describes a screen the client can show: what it needs and which console it belongs to.
// The client supplies the catalogue (Config.ScreenCatalog; package pack provides one for the
// built-in std.* screens and loaded packs) because the session knows nothing about pack contents.
type ScreenInfo struct {
	ID      string // "std.sensors" or "<packid>/<screen>"
	Title   string
	Console string   // the console this screen is designed for ("" = any)
	Needs   []string // packages it reads (besides Space.Ship.Status, always on)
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
}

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

// screenOptions computes the menu: the built-in/catalogued screens, the screens Welcome.consoles lists
// for the current console, and the active screen itself. Caller holds c.mu.
func (c *Client) screenOptions(shown string) []ScreenOption {
	console := c.currentConsole()
	infos := map[string]ScreenInfo{}
	var order []string
	add := func(i ScreenInfo) {
		if _, ok := infos[i.ID]; !ok {
			order = append(order, i.ID)
		}
		infos[i.ID] = i
	}
	if c.cfg.ScreenCatalog != nil {
		for _, i := range c.cfg.ScreenCatalog() {
			add(i)
		}
	}
	if c.welcome != nil {
		for _, cd := range c.welcome.Consoles {
			if cd.ID == console {
				for _, s := range cd.Screens {
					if _, ok := infos[s]; !ok {
						add(ScreenInfo{ID: s, Title: s, Console: console})
					}
				}
			}
		}
	}
	if a := c.m.ActiveEntry(); a != nil {
		if _, ok := infos[a.Screen]; !ok && a.Screen != "" {
			add(ScreenInfo{ID: a.Screen, Title: a.Screen})
		}
	}
	out := make([]ScreenOption, 0, len(order))
	for _, id := range order {
		i := infos[id]
		o := ScreenOption{ID: id, Title: i.Title, Needs: i.Needs, Available: true, Active: id == shown}
		if o.Title == "" {
			o.Title = id
		}
		if console != "" {
			var bad []string
			for _, p := range i.Needs {
				if !c.canSub(console, p) {
					bad = append(bad, p)
				}
			}
			if len(bad) > 0 {
				o.Available = false
				o.Reason = "needs " + strings.Join(bad, ", ")
				if cs := consolesFor(i.Console, i.Needs, c.canSub); len(cs) > 0 {
					o.HintCmd = "man " + cs[0]
				}
			}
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
	c.m.pinned = pin && c.m.local != ""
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

// consoleChanged resets the local view when the manned console changed (unless pinned). Caller holds c.mu.
func (c *Client) consoleChanged(before string) {
	if after := c.currentConsole(); after != before && c.m.local != "" && !c.m.pinned {
		c.releaseScreenLocked()
	}
}
