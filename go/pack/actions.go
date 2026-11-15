package pack

import (
	"time"

	"github.com/itsnotyoutoday/cmcp/session"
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
}

// SoundCue is a local UI sound request from a `sound` action.
type SoundCue struct {
	Event  string
	Params map[string]any
}

// Perform runs the actions of node n for event ev (for example "click", "select", "assign")
// with $value = value. `set` actions write into ui (the screen's $ui map); `cmd` actions are
// validated and queued on c (nil c: validated only, nothing sent) and their echo text returned.
func (n *Node) Perform(ev string, value any, env *Env, ui map[string]any, c *session.Client, now time.Time) Result {
	return Result{}
}

// CanPerform reports whether every cmd action of event ev is currently sendable (for the
// disabled look of buttons).
func (n *Node) CanPerform(ev string, u *session.UI) bool { return false }
