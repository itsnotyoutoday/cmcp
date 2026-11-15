// Package focus is the keyboard model of the cell renderer (spec 6.12) as a pure state machine, so
// gtf and any other keyboard-first client share one implementation: when the focus mode starts, how
// Tab cycles, what arrows and +/- do, mnemonic letters, hold-to-confirm, and when a key falls
// through to the input line. It knows nothing about rendering or the terminal.
//
// Key names are plain strings: "tab", "shift_tab", "esc", "enter", "up", "down", "left", "right",
// "+", "-", function keys such as "f2", modified arrows such as "shift_up" and "alt_left", and any
// single printable character ("a", "z", "5").
package focus

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Kind classifies a focusable panel.
type Kind string

// Panel kinds. Anything else is treated like a button: Enter activates it.
const (
	List   Kind = "list" // also table, bar-list, contact-picker, group-picker, radar: up/down move the selection
	Slider Kind = "slider"
	Button Kind = "button" // also toggle
)

// Panel is one focusable control, in focus order.
type Panel struct {
	ID     string
	Kind   Kind
	HoldMS int // button: activated by pressing its key three times within two seconds
}

// HoldPresses and HoldWindow define the keyboard equivalent of holding a hold_ms button.
const (
	HoldPresses = 3
	HoldWindow  = 2 * time.Second
)

// Action names returned by Key (the vocabulary of conformance/focus.json).
const (
	EnterFocus = "enter_focus"
	LeaveFocus = "leave_focus"
	Ignore     = "ignore"
)

// Model is the focus state of one screen.
type Model struct {
	panels   []Panel
	mnemonic map[string]int // letter -> panel index
	focusKey string
	in       bool
	idx      int
	holdID   string
	holdN    int
	holdT    time.Time
}

// New returns a model for a screen. mnemonics maps panel id to its letter (see AssignMnemonics);
// focusKey is the key that enters focus mode: "tab" (the default, only on an empty input line) or a
// rebound key such as "f2" (always).
func New(panels []Panel, mnemonics map[string]string, focusKey string) *Model {
	if focusKey == "" {
		focusKey = "tab"
	}
	m := &Model{panels: panels, mnemonic: map[string]int{}, focusKey: focusKey}
	for i, p := range panels {
		if l := mnemonics[p.ID]; l != "" {
			m.mnemonic[strings.ToLower(l)] = i
		}
	}
	return m
}

// SetPanels replaces the panels after a screen rebuild, keeping focus on the same id when it still exists.
func (m *Model) SetPanels(panels []Panel, mnemonics map[string]string) {
	keep := ""
	if m.in && m.idx < len(m.panels) {
		keep = m.panels[m.idx].ID
	}
	nm := New(panels, mnemonics, m.focusKey)
	m.panels, m.mnemonic = nm.panels, nm.mnemonic
	m.idx = 0
	for i, p := range panels {
		if p.ID == keep {
			m.idx = i
		}
	}
	if len(panels) == 0 {
		m.in = false
	}
}

// InFocus reports whether focus mode is active.
func (m *Model) InFocus() bool { return m.in }

// Focused returns the focused panel, or false when not in focus mode.
func (m *Model) Focused() (Panel, bool) {
	if !m.in || m.idx >= len(m.panels) {
		return Panel{}, false
	}
	return m.panels[m.idx], true
}

func isPrintable(key string) bool {
	return utf8.RuneCountInString(key) == 1 && key[0] >= 0x20 && key[0] != 0x7f || utf8.RuneCountInString(key) == 1 && key[0] >= 0x80
}

func isModifiedArrow(key string) bool {
	return (strings.HasPrefix(key, "shift_") || strings.HasPrefix(key, "alt_")) && key != "shift_tab"
}

func (m *Model) focusAct() string { return "focus:" + m.panels[m.idx].ID }

// Key processes one key and returns the actions, in order:
//
//	enter_focus, leave_focus, ignore       mode changes and swallowed keys
//	focus:<id>                              focus moved to a panel
//	move:+1 move:-1                         list selection (up/down)
//	adjust:+1 adjust:-1                     slider (left/down -, right/up +, '+' and '-')
//	activate:<id>                           Enter on a list row: the row's select
//	press:<id>                              a button or toggle (Enter or its mnemonic); a hold_ms button
//	                                        reports hold:<id>:<n> for presses 1 and 2 and press:<id> for the third
//	input:<key>                             the key goes to the input line, which always works
//
// lineEmpty says whether the input line is empty (Tab only enters focus mode then). now is used for
// the hold window.
func (m *Model) Key(key string, lineEmpty bool, now time.Time) []string {
	if !m.in {
		if key == m.focusKey && len(m.panels) > 0 && (m.focusKey != "tab" || lineEmpty) {
			m.in, m.idx = true, 0
			return []string{EnterFocus, m.focusAct()}
		}
		return []string{"input:" + key}
	}
	if key == m.focusKey && m.focusKey != "tab" { // the rebound key also moves on
		m.idx = (m.idx + 1) % len(m.panels)
		return []string{m.focusAct()}
	}
	switch key {
	case "tab":
		m.idx = (m.idx + 1) % len(m.panels)
		return []string{m.focusAct()}
	case "shift_tab":
		m.idx = (m.idx - 1 + len(m.panels)) % len(m.panels)
		return []string{m.focusAct()}
	case "esc":
		m.in = false
		return []string{LeaveFocus}
	}
	if isModifiedArrow(key) {
		return []string{Ignore}
	}
	p := m.panels[m.idx]
	switch key {
	case "up", "down", "left", "right":
		d := 1
		if key == "up" || key == "left" {
			d = -1
		}
		switch p.Kind {
		case List:
			if key == "up" || key == "down" {
				return []string{fmt.Sprintf("move:%+d", d)}
			}
		case Slider:
			if key == "up" {
				d = 1
			} else if key == "down" {
				d = -1
			}
			return []string{fmt.Sprintf("adjust:%+d", d)}
		}
		return []string{Ignore}
	case "+", "-":
		if p.Kind == Slider {
			if key == "+" {
				return []string{"adjust:+1"}
			}
			return []string{"adjust:-1"}
		}
		return []string{Ignore}
	case "enter":
		switch p.Kind {
		case List:
			return []string{"activate:" + p.ID}
		case Slider:
			return []string{Ignore}
		}
		return m.press(m.idx, now)
	}
	if isPrintable(key) {
		if i, ok := m.mnemonic[strings.ToLower(key)]; ok {
			m.idx = i
			return m.press(i, now)
		}
		m.in = false
		return []string{LeaveFocus, "input:" + key}
	}
	return []string{Ignore}
}

// press activates a button: immediately, or after three presses within two seconds for hold_ms.
func (m *Model) press(i int, now time.Time) []string {
	p := m.panels[i]
	if p.HoldMS <= 0 {
		return []string{"press:" + p.ID}
	}
	if m.holdID != p.ID || now.Sub(m.holdT) > HoldWindow {
		m.holdID, m.holdN, m.holdT = p.ID, 0, now
	}
	m.holdN++
	if m.holdN >= HoldPresses {
		m.holdID, m.holdN = "", 0
		return []string{"press:" + p.ID}
	}
	return []string{fmt.Sprintf("hold:%s:%d", p.ID, m.holdN)}
}

// Control is a button or toggle that wants a mnemonic letter.
type Control struct {
	ID   string
	Text string
	Key  string // explicit mnemonic from the pack, "" if none
}

const pool = "abcdefghijklmnopqrstuvwxyz0123456789"

func alnum(r rune) bool { return (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') }

// AssignMnemonics gives each control a mnemonic letter (spec 6.12.1), in focus order: explicit keys
// first (a later duplicate loses); every other control takes the first letter of its text (a-z, 0-9,
// case-insensitive) not yet used and not reserved by the client; failing that the first free
// character of a-z0-9; failing that none (reachable by Tab and Enter). The result maps id to the
// letter; controls with none are absent.
func AssignMnemonics(controls []Control, reserved []string) map[string]string {
	used := map[string]bool{}
	for _, r := range reserved {
		used[strings.ToLower(r)] = true
	}
	out := map[string]string{}
	explicit := map[string]bool{}
	for _, c := range controls {
		k := strings.ToLower(c.Key)
		if k == "" || utf8.RuneCountInString(k) != 1 || used[k] {
			continue
		}
		if !alnum(rune(k[0])) {
			continue
		}
		out[c.ID], used[k], explicit[c.ID] = k, true, true
	}
	for _, c := range controls {
		if explicit[c.ID] {
			continue
		}
		picked := ""
		for _, r := range strings.ToLower(c.Text) {
			if alnum(r) && !used[string(r)] {
				picked = string(r)
				break
			}
		}
		if picked == "" {
			for _, r := range pool {
				if !used[string(r)] {
					picked = string(r)
					break
				}
			}
		}
		if picked != "" {
			out[c.ID], used[picked] = picked, true
		}
	}
	return out
}
