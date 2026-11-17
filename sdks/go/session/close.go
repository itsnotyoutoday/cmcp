package session

import (
	"errors"
	"fmt"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
	"github.com/itsnotyoutoday/cmcp/sdks/go/notice"
)

// Cobra.Context.Close (spec 3.3.4): the player closes the screen they are on and the client TELLS the game, which
// decides. The client never hides the screen itself: it sends, then waits for the game's update.

// Close tracker constants (conformance/close.json).
const (
	CloseTimeout   = 5 * time.Second
	CloseMaxPerSec = 2
)

// Close errors.
var (
	ErrNoActiveContext   = errors.New("session: no active context to close")
	ErrCloseThrottled    = errors.New("session: closing too fast (2 per second); dropped")
	ErrContextlessClient = errors.New("session: a context-less client closes its console with the console.unman verb")
)

// CloseReasons: user is the default.
const (
	CloseUser   = "user"
	CloseClient = "client"
)

// CloseSends says whether an event sends Cobra.Context.Close and with which reason (spec 3.3.4): the player closes the
// screen (close_control, close_key, close_command) or the client's window is closed (window_closed). Never for a screen
// merely replaced, a context the game popped, set or cleared, a ttl expiry, a disconnect or ship hop, screen off (local
// only) or a dismissed notice. The event names are those of conformance/close.json.
func CloseSends(event string) (send bool, reason string) {
	switch event {
	case "user_close_control", "user_close_key", "user_close_command":
		return true, CloseUser
	case "client_window_closed":
		return true, CloseClient
	}
	return false, ""
}

// CloseTracker is the client side of a close request as a pure state machine (times are supplied by the caller). Its
// results are action strings: send:<id>:<key>:<ctx>, rate_limited, await_update:<key>, keep:<key> and
// notice:error:<text>, ignore.
type CloseTracker struct {
	pending map[uint32]closeReq
	sent    []time.Time
}

type closeReq struct {
	key  string
	sent time.Time
}

// Request records a close request of context key/ctx with the id the client chose.
func (t *CloseTracker) Request(now time.Time, id uint32, key string, ctx int64) []string {
	if t.pending == nil {
		t.pending = map[uint32]closeReq{}
	}
	keep := t.sent[:0]
	for _, s := range t.sent {
		if now.Sub(s) < time.Second {
			keep = append(keep, s)
		}
	}
	t.sent = keep
	if len(t.sent) >= CloseMaxPerSec {
		return []string{"rate_limited"}
	}
	t.sent = append(t.sent, now)
	t.pending[id] = closeReq{key: key, sent: now}
	return []string{fmt.Sprintf("send:%d:%s:%d", id, key, ctx)}
}

// Owns reports whether the id is an open close request.
func (t *CloseTracker) Owns(id uint32) bool { _, ok := t.pending[id]; return ok }

// ReplyOK handles ok: wait for the pop or the Cobra.Console null.
func (t *CloseTracker) ReplyOK(now time.Time, id uint32) []string {
	r, ok := t.pending[id]
	if !ok {
		return nil
	}
	delete(t.pending, id)
	return []string{"await_update:" + r.key}
}

// ReplyErr handles a refusal: the context stays and an error notice shows the hint; not_found is ignored quietly.
func (t *CloseTracker) ReplyErr(now time.Time, id uint32, errName, hint string) []string {
	r, ok := t.pending[id]
	if !ok {
		return nil
	}
	delete(t.pending, id)
	if errName == "not_found" {
		return []string{"ignore"}
	}
	if hint == "" {
		hint = "The game did not allow closing this screen"
	}
	return []string{"keep:" + r.key, "notice:error:" + hint}
}

// Tick treats a request unanswered for CloseTimeout as refused (no answer).
func (t *CloseTracker) Tick(now time.Time) []string {
	var out []string
	for id, r := range t.pending {
		if now.Sub(r.sent) >= CloseTimeout {
			delete(t.pending, id)
			out = append(out, "keep:"+r.key, "notice:error:no answer")
		}
	}
	return out
}

func (c *Client) closeNotice(now time.Time, text string) {
	c.notices.Post(now, notice.Notice{ID: "close", Kind: notice.Error, Text: text})
}

// CloseContext sends Cobra.Context.Close for the ACTIVE context (the screen shown, even when the player switched the
// local view through the menu) with reason user (the default) or client, and tracks it. It never hides the screen:
// the game's update (a pop with reason closed, or Cobra.Console null) does. A refusal keeps the context and posts an
// error notice with the hint; 5 s without a reply is treated as refused ("no answer"); not_found is ignored. At most
// two requests per second (ErrCloseThrottled). A context-less client gets ErrContextlessClient: it sends the
// console.unman verb through Cobra.Cmd instead. It returns the request id (shared with Cobra.Cmd).
func (c *Client) CloseContext(now time.Time, reason string) (uint32, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.v2 {
		return c.closeContext2(now, reason)
	}
	if c.cfg.NoContext {
		return 0, ErrContextlessClient
	}
	e := c.m.ActiveEntry()
	if e == nil {
		return 0, ErrNoActiveContext
	}
	id := c.nextID
	acts := c.closing.Request(now, id, e.Key, e.Ctx)
	if len(acts) == 1 && acts[0] == "rate_limited" {
		return 0, ErrCloseThrottled
	}
	c.nextID++
	if c.nextID == 0 {
		c.nextID = 1
	}
	if reason == "" {
		reason = CloseUser
	}
	c.send(msg.PkgContextClose, msg.ContextClose{ID: id, Key: e.Key, Ctx: e.Ctx, Kind: e.Kind, Reason: reason})
	c.dirty()
	return id, nil
}

// applyClose posts the notice of a tracker result.
func (c *Client) applyClose(now time.Time, acts []string) {
	for _, a := range acts {
		if len(a) > 13 && a[:13] == "notice:error:" {
			c.closeNotice(now, a[13:])
			c.dirty()
		}
	}
}

// ClosePolicy is the REFERENCE server behaviour for a Cobra.Context.Close (spec 3.3.4); a game decides for itself
// and may refuse. kind and key describe the context, readonly marks a console view held by someone else or the AI,
// stale says the ctx or key no longer matches, refuse is the game's refusal hint ("" none). It returns the reply
// and the actions: unman, pop, suppress:reenter (special rooms and the generic ship room are not re-pushed until the
// player re-enters), suppress:next_dock, suppress:next_event.
func ClosePolicy(kind string, readonly, stale bool, refuse string) (reply msg.Reply, actions []string) {
	if stale {
		return msg.Reply{Err: "not_found"}, nil
	}
	if refuse != "" {
		return msg.Reply{Err: "not_permitted", Hint: refuse}, nil
	}
	reply = msg.Reply{OK: true}
	switch kind {
	case "console":
		if readonly {
			return reply, []string{"pop"}
		}
		return reply, []string{"unman", "pop"}
	case "room":
		return reply, []string{"pop", "suppress:reenter"}
	case "dock":
		return reply, []string{"pop", "suppress:next_dock"}
	case "away":
		return reply, []string{"pop", "suppress:next_event"}
	}
	return reply, []string{"pop"}
}
