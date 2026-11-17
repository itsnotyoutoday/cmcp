package session

import (
	"fmt"
	"sort"
	"strings"

	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
)

// ConsoleOrder is the order of the nine consoles used to pick "who to man" for a locked screen (spec 18.1).
var ConsoleOrder = []string{"command", "navigation", "tactical", "operations", "engineering", "science", "communications", "medical", "security"}

// ConsoleScreens is the screen mapping of one console (spec 18.2.1): its own built-in screen and the alternates.
type ConsoleScreens struct {
	Own        string
	Alternates []string
}

// DefaultScreenMapping is 18.2.1.
var DefaultScreenMapping = map[string]ConsoleScreens{
	"command":        {"std.command", nil},
	"navigation":     {"std.helm", nil},
	"tactical":       {"std.tactical", nil},
	"operations":     {"std.operations", []string{"std.power", "std.damage"}},
	"engineering":    {"std.power", []string{"std.damage"}},
	"science":        {"std.sensors", nil},
	"communications": {"std.communications", nil},
	"medical":        {"std.medical", nil},
	"security":       {"std.security", nil},
	// shiproom is the pseudo-console of the generic ship room (3.3.3): its screen is its own and only it.
	"shiproom": {"std.shiproom", nil},
}

// ScreenMeta is a catalogue entry for the menu: the packages the screen reads and whether it is a
// context-only screen (shown only while its context is active).
type ScreenMeta struct {
	ID          string
	Needs       []string
	ContextOnly bool
}

// Menu entry states.
const (
	StateOwn       = "own"       // the console's primary screen
	StateAlternate = "alternate" // an alternate of 18.2.1
	StateViewable  = "viewable"  // another screen whose packages the console may subscribe to
	StateContext   = "context"   // a context-only screen while its context is active
	StateLocked    = "locked"    // needs a package the console may NOT subscribe to: dimmed with a hint
)

// MenuEntry is one entry of the screen menu.
type MenuEntry struct {
	Screen string
	State  string
	Hint   string // "man <console> to use" for a locked entry
}

func subset(needs []string, have map[string]bool) bool {
	for _, p := range needs {
		if !have[p] {
			return false
		}
	}
	return true
}

// AvailableScreens builds the screen menu for the manned console (spec 6.14). Order: own, alternates, then the
// rest in catalogue order. permitted maps each console to the packages it may subscribe to (Space.Ship.Status
// implied by the caller). A screen whose packages the console may not subscribe to is locked, with the hint to
// man the console that owns it (or the first console, in consoleOrder, that may); context-only screens appear only
// while their context is active (contexts).
func AvailableScreens(console string, mapping map[string]ConsoleScreens, catalogue []ScreenMeta, permitted map[string]map[string]bool, consoleOrder []string, contexts []string) []MenuEntry {
	have := permitted[console]
	m := mapping[console]
	meta := map[string]ScreenMeta{}
	for _, c := range catalogue {
		meta[c.ID] = c
	}
	isAlt := map[string]bool{}
	for _, a := range m.Alternates {
		isAlt[a] = true
	}
	order := []string{m.Own}
	for _, a := range m.Alternates {
		if a != m.Own {
			order = append(order, a)
		}
	}
	for _, c := range catalogue {
		if c.ID != m.Own && !isAlt[c.ID] {
			order = append(order, c.ID)
		}
	}
	active := map[string]bool{}
	for _, c := range contexts {
		active[c] = true
	}
	var out []MenuEntry
	for _, id := range order {
		c, ok := meta[id]
		if !ok {
			continue
		}
		if c.ContextOnly && !active[id] && id != m.Own {
			continue
		}
		state := StateViewable
		switch {
		case id == m.Own:
			state = StateOwn
		case isAlt[id]:
			state = StateAlternate
		case c.ContextOnly:
			state = StateContext
		}
		e := MenuEntry{Screen: id, State: state}
		if !subset(c.Needs, have) && id != m.Own && !c.ContextOnly {
			who := ""
			for con, mm := range mapping {
				if mm.Own == id {
					who = con
				}
			}
			if who == "" {
				for _, con := range consoleOrder {
					if subset(c.Needs, permitted[con]) {
						who = con
						break
					}
				}
			}
			hint := "not available"
			if who != "" {
				hint = "man " + who + " to use"
			}
			e = MenuEntry{Screen: id, State: StateLocked, Hint: hint}
		}
		out = append(out, e)
	}
	return out
}

// PermittedSet is the set of packages a console may subscribe to according to the packages table of
// schemas/index.json (spec 5.3, 18.6), with Space.Ship.Status implied.
func PermittedSet(console string) map[string]bool {
	loadIndex()
	out := map[string]bool{msg.PkgShipStatus: true}
	for p, cs := range idxCons {
		if len(cs) > 0 && DefaultCanSubscribe(console, p) {
			out[p] = true
		}
	}
	return out
}

// ScreenView is the LOCAL view state of the screen menu (spec 6.14) as a pure state machine: which available
// screen is displayed without changing the manned console, and which explicit subscriptions that costs
// (reference counted, released on switching away). Actions are strings: subscribe:<pkg>, unsubscribe:<pkg>,
// show:<screen>, pinned, unpinned, denied:locked, denied:unknown, hint:<text>. Client uses the same rules.
type ScreenView struct {
	Console string
	Own     string
	View    string
	Pinned  bool
	refs    map[string]int
}

// NewScreenView returns an empty view.
func NewScreenView() *ScreenView { return &ScreenView{refs: map[string]int{}} }

func (v *ScreenView) acquire(pkgs []string, implicit map[string]bool) []string {
	var acts []string
	for _, p := range sortedCopy(pkgs) {
		if implicit[p] {
			continue
		}
		v.refs[p]++
		if v.refs[p] == 1 {
			acts = append(acts, "subscribe:"+p)
		}
	}
	return acts
}

func (v *ScreenView) release(pkgs []string, implicit map[string]bool) []string {
	var acts []string
	for _, p := range sortedCopy(pkgs) {
		if implicit[p] {
			continue
		}
		if _, ok := v.refs[p]; !ok {
			continue
		}
		v.refs[p]--
		if v.refs[p] == 0 {
			delete(v.refs, p)
			acts = append(acts, "unsubscribe:"+p)
		}
	}
	return acts
}

func sortedCopy(s []string) []string {
	out := append([]string(nil), s...)
	sort.Strings(out)
	return out
}

// Pin pins (or unpins) the current local view: it survives a console change while it stays available there.
func (v *ScreenView) Pin(on bool) []string {
	v.Pinned = on
	if on {
		return []string{"pinned"}
	}
	return []string{"unpinned"}
}

// Man handles a change of the manned console or context screen: every explicit subscription of the old local
// view is released; the view resets to the console's own screen UNLESS pinned and still unlocked in the new
// menu (then it stays and acquires what it needs beyond the new implicit set).
func (v *ScreenView) Man(console, own string, implicit map[string]bool, needs map[string][]string, menu []MenuEntry) []string {
	var held []string
	for p := range v.refs {
		held = append(held, p)
	}
	sort.Strings(held)
	acts := make([]string, 0, len(held)+2)
	for _, p := range held {
		acts = append(acts, "unsubscribe:"+p)
	}
	v.refs = map[string]int{}
	v.Console, v.Own = console, own
	keep := false
	if v.Pinned && v.View != "" {
		for _, e := range menu {
			if e.Screen == v.View && e.State != StateLocked {
				keep = true
			}
		}
	}
	if keep {
		acts = append(acts, v.acquire(needs[v.View], implicit)...)
		acts = append(acts, "show:"+v.View)
	} else {
		v.View, v.Pinned = own, false
		acts = append(acts, "show:"+own)
	}
	return acts
}

// Select switches the local view: subscribe first (no gap in the data), then release the old screen's, then show.
func (v *ScreenView) Select(screen string, menu []MenuEntry, implicit map[string]bool, needs map[string][]string) []string {
	var entry *MenuEntry
	for i := range menu {
		if menu[i].Screen == screen {
			entry = &menu[i]
		}
	}
	if entry == nil {
		return []string{"denied:not_listed"}
	}
	if entry.State == StateLocked {
		return []string{"denied:locked", "hint:" + entry.Hint}
	}
	if screen == v.View {
		return nil
	}
	acts := v.acquire(needs[screen], implicit)
	acts = append(acts, v.release(needs[v.View], implicit)...)
	v.View = screen
	return append(acts, "show:"+screen)
}

// Step moves to the previous (-1) or next (+1) UNLOCKED entry, wrapping.
func (v *ScreenView) Step(delta int, menu []MenuEntry, implicit map[string]bool, needs map[string][]string) []string {
	var ok []string
	for _, e := range menu {
		if e.State != StateLocked {
			ok = append(ok, e.Screen)
		}
	}
	idx := -1
	for i, s := range ok {
		if s == v.View {
			idx = i
		}
	}
	if len(ok) == 0 || idx < 0 {
		return nil
	}
	return v.Select(ok[((idx+delta)%len(ok)+len(ok))%len(ok)], menu, implicit, needs)
}

// Nth is a digit key n (1-9): the nth entry of the menu; locked entries count and answer with their hint.
func (v *ScreenView) Nth(n int, menu []MenuEntry, implicit map[string]bool, needs map[string][]string) []string {
	if n < 1 || n > len(menu) {
		return nil
	}
	return v.Select(menu[n-1].Screen, menu, implicit, needs)
}

// CommandState is the state of a button on a viewed screen: its command follows the MANNED console's
// permissions, not the viewed screen's. It returns "enabled", "not_available" (with the "man <console>" hint)
// or "unknown_cmd".
func CommandState(catalogue map[string]msg.CommandSpec, console, cmd string) (state, hint string) {
	spec, ok := catalogue[cmd]
	if !ok {
		return "unknown_cmd", ""
	}
	if len(spec.Consoles) == 0 {
		return "enabled", ""
	}
	first := ""
	for _, c := range spec.Consoles {
		if c == console || c == "*" {
			return "enabled", ""
		}
		if first == "" && c != "*" && !strings.Contains(c, ":") {
			first = c
		}
	}
	if first != "" {
		return "not_available", "man " + first
	}
	return "not_available", ""
}

// MenuOf is the screen MENU (6.14): only the screens the console may use, in order. Locked entries are never
// listed; they appear in the directory (ScreenDirectory) on request. AvailableScreens computes both.
func MenuOf(entries []MenuEntry) []MenuEntry {
	out := make([]MenuEntry, 0, len(entries))
	for _, e := range entries {
		if e.State != StateLocked {
			out = append(out, e)
		}
	}
	return out
}

// ScreenLabels are the short names the menu and directory show.
var ScreenLabels = map[string]string{
	"std.operations": "OPS", "std.power": "POWER", "std.damage": "DAMAGE", "std.sensors": "SENSORS", "std.tactical": "TACTICAL",
	"std.helm": "HELM", "std.command": "COMMAND", "std.engineering": "ENG", "std.communications": "COMMS", "std.medical": "MEDICAL",
	"std.security": "SECURITY", "std.shiproom": "ROOM", "std.transporter": "TRANSPORT", "std.cargo": "CARGO", "std.away": "AWAY",
}

// DirectoryRow is one line of the screen directory.
type DirectoryRow struct {
	Screen    string
	Label     string
	Available bool
	Hint      string // "man <console> to use" when not available
}

// ScreenDirectory is the discoverability list (`/cmcp screens`, the `consoles` text command): EVERY catalogue
// screen, whether the manned console can use it and, if not, which console provides it. Never the menu.
func ScreenDirectory(console string, mapping map[string]ConsoleScreens, catalogue []ScreenMeta, permitted map[string]map[string]bool, consoleOrder []string, labels map[string]string, contexts []string) []DirectoryRow {
	avail := map[string]bool{}
	for _, e := range MenuOf(AvailableScreens(console, mapping, catalogue, permitted, consoleOrder, contexts)) {
		avail[e.Screen] = true
	}
	var rows []DirectoryRow
	for _, c := range catalogue {
		label := labels[c.ID]
		if label == "" {
			label = c.ID
		}
		if avail[c.ID] {
			rows = append(rows, DirectoryRow{Screen: c.ID, Label: label, Available: true})
			continue
		}
		if c.ContextOnly { // shown only in its own room or context (shiproom, transporter, cargo, away)
			rows = append(rows, DirectoryRow{Screen: c.ID, Label: label, Hint: "shown in its own room"})
			continue
		}
		who := ""
		for _, con := range consoleOrder {
			if mapping[con].Own == c.ID {
				who = con
				break
			}
		}
		if who == "" {
			for _, con := range consoleOrder {
				if subset(c.Needs, permitted[con]) {
					who = con
					break
				}
			}
		}
		hint := "not available"
		if who != "" {
			hint = "man " + who + " to use"
		}
		rows = append(rows, DirectoryRow{Screen: c.ID, Label: label, Hint: hint})
	}
	return rows
}

// DirectoryLines is the text the directory prints: `  LABEL     - available` or `  LABEL     - man <console> to use`.
func DirectoryLines(rows []DirectoryRow) []string {
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		s := "available"
		if !r.Available {
			s = r.Hint
		}
		out = append(out, fmt.Sprintf("  %-9s - %s", r.Label, s))
	}
	return out
}

// MenuRow is a visible row of the screen menu.
type MenuRow struct {
	Screen    string
	Current   bool // the displayed screen
	Highlight bool // the focus cursor (only while the menu area has focus)
}

// MenuRows are the rows of the menu: only the listed screens, no dim rows and no non-screen rows.
func MenuRows(menu []MenuEntry, cursor int, current string) []MenuRow {
	rows := make([]MenuRow, len(menu))
	for i, e := range menu {
		rows[i] = MenuRow{Screen: e.Screen, Current: e.Screen == current, Highlight: i == cursor}
	}
	return rows
}
