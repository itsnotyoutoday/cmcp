package pack

import (
	"fmt"
	"strings"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/session"
)

// Result is what performing an event's actions did.
type Result struct {
	// Tickets are the commands queued (one per cmd action), each with its echo text.
	Tickets []session.Ticket
	// Errs are per-action failures (a verb not allowed, a bad argument): the widget should be
	// shown disabled for these; nothing was sent for them.
	Errs []error
	// Show is the screen id to switch to (client-local), or "".
	Show string
	// Sounds are UI sound events to play locally (event id, params).
	Sounds []SoundCue
	// Set lists the ui keys written (without the "ui." prefix); re-Bind after a change.
	Set []string
}

// SoundCue is a local UI sound request from a `sound` action.
type SoundCue struct {
	Event  string
	Params map[string]any
}

// EnvFromUI builds an Env from a session UI snapshot and the screen's own $ui state.
func EnvFromUI(u *session.UI, ui map[string]any) *Env {
	return &Env{Docs: u.Docs, UI: ui, CanSend: u.CanSend}
}

// Perform runs the actions of node n for event ev (for example "click", "select", "assign")
// with $value = value. `set` actions write into ui (the screen's $ui map, which must be non-nil
// for set to work); `cmd` actions are validated and queued on c (nil c: skipped, nothing sent)
// and their Tickets (with echo text) returned. A cmd whose verb is not allowed, or whose args
// do not satisfy the verb's spec, is not sent and appears in Errs (spec 6.9).
func (n *Node) Perform(ev string, value any, env *Env, ui map[string]any, c *session.Client, now time.Time) Result {
	var res Result
	e := *env
	e.Value = value
	e.UI = ui
	for _, a := range n.On[ev] {
		switch a.Kind {
		case ActCmd:
			if c == nil {
				continue
			}
			args := make(map[string]any, len(a.Args))
			for k, v := range a.Args {
				if v.Expr != nil {
					if r := v.Expr.Eval(&e); r != nil {
						args[k] = r
					}
				} else {
					args[k] = v.Lit
				}
			}
			t, err := c.CommandWith(now, a.Cmd, args, a.Text)
			if err != nil {
				res.Errs = append(res.Errs, fmt.Errorf("%s: %w", a.Cmd, err))
				continue
			}
			res.Tickets = append(res.Tickets, t)
		case ActSet:
			if ui == nil || !strings.HasPrefix(a.Key, "ui.") {
				continue
			}
			key := strings.TrimPrefix(a.Key, "ui.")
			var v any
			if a.To.Expr != nil {
				v = a.To.Expr.Eval(&e)
			} else {
				v = a.To.Lit
			}
			setPath(ui, key, v)
			res.Set = append(res.Set, key)
		case ActSound:
			res.Sounds = append(res.Sounds, SoundCue{Event: a.Sound, Params: a.Params})
		case ActShow:
			res.Show = a.Screen
		}
	}
	return res
}

// setPath writes v at a dotted path inside m, creating objects as needed; nil deletes.
func setPath(m map[string]any, path string, v any) {
	parts := strings.Split(path, ".")
	for _, p := range parts[:len(parts)-1] {
		next, ok := m[p].(map[string]any)
		if !ok {
			next = map[string]any{}
			m[p] = next
		}
		m = next
	}
	last := parts[len(parts)-1]
	if v == nil {
		delete(m, last)
		return
	}
	m[last] = v
}

// CanPerform reports whether every cmd action of event ev is currently sendable (for the
// disabled look of buttons). Events without cmd actions are always performable.
func (n *Node) CanPerform(ev string, u *session.UI) bool {
	for _, a := range n.On[ev] {
		if a.Kind == ActCmd && !u.CanSend(a.Cmd) {
			return false
		}
	}
	return true
}
