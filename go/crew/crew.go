// Package crew holds the pure state machines of the role-based crew game (spec chapter 18) that
// are fixed by conformance vectors: the lifecycle of orders and requests (18.4.1) and the role
// roster with AI crew and handoff rules (18.5). A server (the Evennia PoC, CobraMUSH) implements
// them in its own language; this package is the reference the vectors run against, and clients
// may use it to disable buttons that the server would refuse.
package crew

// Result codes (the error codes of spec 4.4 plus "ok").
const (
	OK           = "ok"
	NotPermitted = "not_permitted"
	Conflict     = "conflict"
	ConsoleTaken = "console_taken"
)

// Order states.
const (
	Issued    = "issued"
	Acked     = "acked"
	Done      = "done"
	Rejected  = "rejected"
	Cancelled = "cancelled"
	Expired   = "expired"
	Accepted  = "accepted"
	Denied    = "denied"
)

// Order is an order (kind "order": from the captain) or a request (kind "request": from any role).
// To is a role or "all".
type Order struct {
	Kind     string
	From     string
	To       string
	State    string
	ExpiresT *float64 // seconds, absolute on the caller's clock; nil: no deadline
}

func (o *Order) recipient(actor string) bool {
	return o.To == actor || (o.To == "all" && actor != o.From)
}

func (o *Order) open() bool { return o.State == Issued || o.State == Acked }

// Apply performs an action by actor at time now and returns the new state, or the error code
// (not_permitted: wrong actor; conflict: invalid transition). The order is updated on success.
//
// Orders: ack, done, reject by the recipient; cancel by the issuer; expire by "system" once the
// deadline has passed. Requests: accept, deny by the recipient; cancel by the sender; expire.
// An action of the other kind is a conflict. Actions on a closed order or request are conflicts.
func (o *Order) Apply(action, actor string, now float64) (string, string) {
	set := func(s string) (string, string) { o.State = s; return s, "" }
	switch action {
	case "expire":
		if actor != "system" {
			return "", NotPermitted
		}
		if !o.open() || o.ExpiresT == nil || now < *o.ExpiresT {
			return "", Conflict
		}
		return set(Expired)
	case "cancel":
		if actor != o.From {
			return "", NotPermitted
		}
		if !o.open() {
			return "", Conflict
		}
		return set(Cancelled)
	case "ack", "done", "reject":
		if !o.recipient(actor) {
			return "", NotPermitted
		}
		if o.Kind != "order" || !o.open() {
			return "", Conflict
		}
		switch action {
		case "ack":
			if o.State != Issued {
				return "", Conflict
			}
			return set(Acked)
		case "done":
			return set(Done)
		}
		return set(Rejected)
	case "accept", "deny":
		if !o.recipient(actor) || o.Kind == "request" && o.To != actor && o.To != "all" {
			return "", NotPermitted
		}
		if o.Kind != "request" || o.State != Issued {
			return "", Conflict
		}
		if action == "accept" {
			return set(Accepted)
		}
		return set(Denied)
	}
	return "", Conflict
}

// Role is one station of the crew.
type Role struct {
	Holder *string `json:"holder"`
	AI     bool    `json:"ai"`
	AIMode string  `json:"ai_mode"` // off | advise | auto
}

// Roster maps role names to their state. The captain role is "captain".
type Roster map[string]*Role

// Event is one roster change (spec 18.5). Fields used per event:
//
//	leave    role, player (the holder leaves)
//	join     role, player (take a vacant or AI-held role)
//	relieve  role, by (a role name; only the captain may)
//	assign   role, player, by (a role name; only the captain may)
//	handoff  role, player (the new holder), by (the current holder's player name)
//	ai_mode  role, mode, by (a role name; only the captain may)
type Event struct {
	Event  string `json:"event"`
	Role   string `json:"role"`
	Player string `json:"player"`
	By     string `json:"by"`
	Mode   string `json:"mode"`
}

func (r *Role) vacantOrAI() bool { return r.Holder == nil }

// afterLeave puts the role in its resting state: AI-held if its mode is not off, else vacant.
func (r *Role) afterLeave() {
	r.Holder = nil
	r.AI = r.AIMode != "off" && r.AIMode != ""
}

// Apply applies an event and returns the result code. Unknown roles are conflicts.
func (ro Roster) Apply(e Event) string {
	r := ro[e.Role]
	if r == nil {
		return Conflict
	}
	switch e.Event {
	case "leave":
		if r.Holder == nil || *r.Holder != e.Player {
			return Conflict
		}
		r.afterLeave()
	case "join":
		if r.Holder != nil {
			return ConsoleTaken
		}
		p := e.Player
		r.Holder, r.AI = &p, false
	case "relieve":
		if e.By != "captain" {
			return NotPermitted
		}
		if r.Holder == nil {
			return Conflict
		}
		r.afterLeave()
	case "assign":
		if e.By != "captain" {
			return NotPermitted
		}
		p := e.Player
		r.Holder, r.AI = &p, false
	case "handoff":
		if r.Holder == nil || *r.Holder != e.By {
			return NotPermitted
		}
		p := e.Player
		r.Holder = &p
	case "ai_mode":
		if e.By != "captain" {
			return NotPermitted
		}
		r.AIMode = e.Mode
		if r.Holder == nil {
			r.AI = e.Mode != "off"
		}
	default:
		return Conflict
	}
	return OK
}
