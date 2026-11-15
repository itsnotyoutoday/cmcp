package focus

import (
	"fmt"
	"strings"
)

// Areas is the focus model of spec 6.12 with AREAS: the screen menu first, then the screen's panels; the input
// line is outside. It ports FocusModel of tools/cmcp_ref.py and is what both clients drive. The older Model
// remains for clients that have not moved over.
//
// Key returns action strings: enter_focus, leave_focus, ignore, area:<id> (focus moved; "menu" is the menu),
// menu:<screen> (highlight moved), open:<screen>, denied:<hint>, move:<row> (list/table), tab:<n> (tab row or
// button row), adjust:+1/-1, activate:<panel>:<n>, press:<id> (mnemonic), input:<key>.
type Areas struct {
	items    []MenuItem
	screen   string
	screens  map[string][]AreaPanel
	mn       map[string]string // control id -> letter
	focusKey string
	prevKey  string
	nextKey  string
	in       bool
	area     string // "input", "menu" or a panel id
	cursor   int
	pos      map[string]int
	note     string
}

// MenuItem is one screen of the menu.
type MenuItem struct {
	Screen string
	Label  string
	Locked bool
	Hint   string
}

// AreaPanel is one focusable panel. Kind is list|table|tabs|buttons|slider; Items is the row or tab count.
type AreaPanel struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Kind  string `json:"kind"`
	Items int    `json:"items"`
}

// PageSize is how far PgUp/PgDn jump.
const PageSize = 5

// NewAreas builds the model. screens maps a screen to its panels (SetScreen updates one after a rebuild).
func NewAreas(items []MenuItem, current string, screens map[string][]AreaPanel, mnemonics map[string]string, focusKey, prevKey, nextKey string) *Areas {
	if focusKey == "" {
		focusKey = "tab"
	}
	if prevKey == "" {
		prevKey = DefaultPrevScreenKey
	}
	if nextKey == "" {
		nextKey = DefaultNextScreenKey
	}
	a := &Areas{items: availableOnly(items), screen: current, screens: screens, mn: mnemonics, focusKey: focusKey, prevKey: prevKey, nextKey: nextKey, area: "input", pos: map[string]int{}}
	if a.screens == nil {
		a.screens = map[string][]AreaPanel{}
	}
	for i, it := range a.items {
		if it.Screen == current {
			a.cursor = i
		}
	}
	return a
}

// availableOnly drops locked entries: the screen menu shows only the screens the console may use (6.14), so
// Up/Down, the bracket aliases and the digits all count over available screens, and nothing is ever denied.
func availableOnly(items []MenuItem) []MenuItem {
	out := make([]MenuItem, 0, len(items))
	for _, it := range items {
		if !it.Locked {
			out = append(out, it)
		}
	}
	return out
}

// SetScreen replaces the panels of a screen (after the client rebuilt it).
func (a *Areas) SetScreen(screen string, panels []AreaPanel) { a.screens[screen] = panels }

// SetMenu replaces the menu items (availability changed), keeping the cursor on the same screen when possible.
func (a *Areas) SetMenu(items []MenuItem) {
	cur := ""
	if a.cursor < len(a.items) {
		cur = a.items[a.cursor].Screen
	}
	a.items, a.cursor = availableOnly(items), 0
	for i, it := range a.items {
		if it.Screen == cur {
			a.cursor = i
		}
	}
}

// InFocus reports whether focus mode is active.
func (a *Areas) InFocus() bool { return a.in }

// Area is the focused area: "input", "menu" or a panel id.
func (a *Areas) Area() string { return a.area }

// Screen is the screen whose panels are listed.
func (a *Areas) Screen() string { return a.screen }

// Cursor is the menu highlight index.
func (a *Areas) Cursor() int { return a.cursor }

// Pos is the row/tab/button index of a panel.
func (a *Areas) Pos(id string) int { return a.pos[id] }

func (a *Areas) panels() []AreaPanel { return a.screens[a.screen] }

func (a *Areas) areas() []string {
	out := []string{"menu"}
	for _, p := range a.panels() {
		out = append(out, p.ID)
	}
	return out
}

func (a *Areas) panel(id string) AreaPanel {
	for _, p := range a.panels() {
		if p.ID == id {
			return p
		}
	}
	return AreaPanel{}
}

func (a *Areas) label() string {
	if a.cursor < len(a.items) {
		return a.items[a.cursor].Label
	}
	return ""
}

// Header is the exact header/status line (6.12.2) naming the area and listing the keys valid there.
func (a *Areas) Header() string {
	if !a.in {
		return "INPUT - Tab or F2: screen menu   Shift+Tab: last panel"
	}
	if a.area == "menu" {
		if a.note != "" {
			return fmt.Sprintf("MENU %s - locked: %s", a.label(), a.note)
		}
		return fmt.Sprintf("MENU %s - Up/Down choose   Enter open   Home/End ends   Tab next area   Esc input line", a.label())
	}
	p := a.panel(a.area)
	switch p.Kind {
	case "list", "table":
		return fmt.Sprintf("PANEL %s - Up/Down row   Enter select   Tab next area   Shift+Tab back   Esc input line", p.Title)
	case "tabs":
		return fmt.Sprintf("PANEL %s - Left/Right tab   Enter open   Tab next area   Shift+Tab back   Esc input line", p.Title)
	case "buttons":
		return fmt.Sprintf("PANEL %s - Left/Right button   Enter press   letter presses   Tab next area   Esc input line", p.Title)
	}
	return fmt.Sprintf("PANEL %s - Left/Right adjust   Tab next area   Shift+Tab back   Esc input line", p.Title)
}

func (a *Areas) goTo(area string) string {
	a.area, a.note = area, ""
	return "area:" + area
}

func (a *Areas) open(idx int, alias bool) []string {
	it := a.items[idx]
	a.cursor = idx
	if it.Locked {
		a.note = it.Hint
		out := []string{"denied:" + it.Hint}
		if alias && a.area != "menu" { // an alias pressed in a panel: focus goes to the menu so the hint is visible
			a.area = "menu"
			out = append(out, "area:menu")
		}
		return out
	}
	a.screen = it.Screen
	a.pos = map[string]int{}
	first := "menu"
	if ps := a.panels(); len(ps) > 0 {
		first = ps[0].ID
	}
	return []string{"open:" + it.Screen, a.goTo(first)}
}

func clamp(v, n int) int {
	if v > n-1 {
		v = n - 1
	}
	if v < 0 {
		v = 0
	}
	return v
}

func (a *Areas) leave(extra ...string) []string {
	a.in, a.area = false, "input"
	return append([]string{LeaveFocus}, extra...)
}

// Key processes one key. lineEmpty says whether the input line is empty.
func (a *Areas) Key(k string, lineEmpty bool) []string {
	if !a.in {
		if (k == a.focusKey && (a.focusKey != "tab" || lineEmpty)) || (k == "f2" && a.focusKey != "f2") {
			a.in = true
			return []string{EnterFocus, a.goTo("menu")}
		}
		if k == "shift_tab" && lineEmpty && len(a.panels()) > 0 {
			ps := a.panels()
			a.in = true
			return []string{EnterFocus, a.goTo(ps[len(ps)-1].ID)}
		}
		return []string{"input:" + k}
	}
	a.note = ""
	areas := a.areas()
	i := 0
	for j, x := range areas {
		if x == a.area {
			i = j
		}
	}
	switch k {
	case "tab", "f2":
		return []string{a.goTo(areas[(i+1)%len(areas)])}
	case "shift_tab":
		return []string{a.goTo(areas[(i-1+len(areas))%len(areas)])}
	case "esc":
		return a.leave()
	}
	if k == a.prevKey || k == a.nextKey {
		var ok []int
		cur := 0
		for j, it := range a.items {
			if !it.Locked {
				if j == a.cursor {
					cur = len(ok)
				}
				ok = append(ok, j)
			}
		}
		if len(ok) == 0 {
			return []string{Ignore}
		}
		d := -1
		if k == a.nextKey {
			d = 1
		}
		return a.open(ok[((cur+d)%len(ok)+len(ok))%len(ok)], true)
	}
	if len(k) == 1 && k[0] >= '1' && k[0] <= '9' {
		n := int(k[0] - '0')
		if n <= len(a.items) {
			return a.open(n-1, true)
		}
		return []string{Ignore}
	}
	if a.area == "menu" {
		n := len(a.items)
		moved := map[string]int{"up": (a.cursor - 1 + n) % n, "down": (a.cursor + 1) % n, "home": 0, "end": n - 1,
			"pgup": max(0, a.cursor-PageSize), "pgdn": min(n-1, a.cursor+PageSize)}
		if v, ok := moved[k]; ok && n > 0 {
			a.cursor = v
			return []string{"menu:" + a.items[v].Screen}
		}
		if k == "enter" && n > 0 {
			return a.open(a.cursor, false)
		}
		if isPrintable(k) {
			return a.leave("input:" + k)
		}
		return []string{Ignore}
	}
	p := a.panel(a.area)
	cur := a.pos[p.ID]
	n := p.Items
	switch p.Kind {
	case "list", "table":
		d := map[string]int{"up": cur - 1, "down": cur + 1, "home": 0, "end": n - 1, "pgup": cur - PageSize, "pgdn": cur + PageSize}
		if v, ok := d[k]; ok {
			a.pos[p.ID] = clamp(v, n)
			return []string{fmt.Sprintf("move:%d", a.pos[p.ID])}
		}
	case "tabs", "buttons":
		d := map[string]int{"left": cur - 1, "up": cur - 1, "right": cur + 1, "down": cur + 1, "home": 0, "end": n - 1}
		if v, ok := d[k]; ok {
			a.pos[p.ID] = clamp(v, n)
			return []string{fmt.Sprintf("tab:%d", a.pos[p.ID])}
		}
	case "slider":
		switch k {
		case "right", "up", "+":
			return []string{"adjust:+1"}
		case "left", "down", "-":
			return []string{"adjust:-1"}
		}
	}
	if k == "enter" {
		if p.Kind == "slider" {
			return []string{Ignore}
		}
		return []string{fmt.Sprintf("activate:%s:%d", p.ID, cur)}
	}
	for id, l := range a.mn {
		if strings.EqualFold(l, k) {
			return []string{"press:" + id}
		}
	}
	if isPrintable(k) {
		return a.leave("input:" + k)
	}
	return []string{Ignore}
}
