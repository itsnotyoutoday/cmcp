// Package notice is the one-line notice queue both clients render (spec 6.16): sticky, transient status messages
// (pack downloads, the accepted-pack line, warnings, errors) on ONE visible line, as a pure state machine over the
// caller's clock. It ports NoticeLine of tools/cmcp_ref.py and passes conformance/notices.json.
//
// Rules: a notice with a known id is replaced in place. A new id shows at once when the line is empty, or the
// visible notice has been up MinVisible and nothing waits; otherwise it queues (FIFO, at most MaxQueued, the oldest
// waiting non-sticky one dropped). Each notice shows at least MinVisible. Linger starts when it becomes visible (or
// is updated while visible): done 5.5 s, failed 8 s, info 4 s, error 8 s, an explicit TTL wins. An active notice is
// sticky: it never expires, yields to a newer notice and returns when no non-sticky notice is visible or waiting.
package notice

import (
	"fmt"
	"time"
)

// Kinds.
const (
	Download = "download"
	Accepted = "accepted"
	Using    = "using"
	Warning  = "warning"
	Error    = "error"
	Info     = "info"
)

// States.
const (
	Active = "active"
	Done   = "done"
	Failed = "failed"
)

// Constants (conformance/notices.json).
const (
	MinVisible = 1200 * time.Millisecond
	MaxQueued  = 4
	FadeIn     = 150 * time.Millisecond
	DoneTTL    = 5500 * time.Millisecond
	FailedTTL  = 8000 * time.Millisecond
	InfoTTL    = 4000 * time.Millisecond
	ErrorTTL   = 8000 * time.Millisecond
)

// FadeFor is the fade duration: none in reduced motion.
func FadeFor(reduced bool) time.Duration {
	if reduced {
		return 0
	}
	return FadeIn
}

// Progress of an active notice: Pct when the sender knows it, else Done of Total, else only the bytes Done.
type Progress struct {
	Pct    int
	HasPct bool
	Done   int64
	Total  int64
}

// Notice is one line.
type Notice struct {
	ID       string
	Kind     string
	Text     string
	State    string    // active | done | failed; empty means done
	Progress *Progress // shown while active
	TTL      time.Duration
}

func (n Notice) state() string {
	if n.State == "" {
		return Done
	}
	return n.State
}

// Sticky says whether the notice stays until its state changes: it is active (a transfer in progress).
func (n Notice) Sticky() bool { return n.state() == Active }

// Linger is how long the notice stays after it becomes visible; ok is false while it is sticky.
func (n Notice) Linger() (d time.Duration, ok bool) {
	if n.Sticky() {
		return 0, false
	}
	switch {
	case n.TTL > 0:
		return n.TTL, true
	case n.Kind == Info:
		return InfoTTL, true
	case n.Kind == Error:
		return ErrorTTL, true
	case n.state() == Failed:
		return FailedTTL, true
	}
	return DoneTTL, true
}

func size(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1048576:
		return fmt.Sprintf("%.1f KiB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MiB", float64(n)/1048576)
}

// Line is what the line shows: the text plus the progress when known: " 37%" with a percent or a total,
// " (12.0 KiB)" with only bytes.
func (n Notice) Line() string {
	if p := n.Progress; n.state() == Active && p != nil {
		switch {
		case p.HasPct:
			return fmt.Sprintf("%s %d%%", n.Text, p.Pct)
		case p.Total > 0:
			return fmt.Sprintf("%s %d%%", n.Text, 100*p.Done/p.Total)
		case p.Done > 0:
			return fmt.Sprintf("%s (%s)", n.Text, size(p.Done))
		}
	}
	return n.Text
}

// Queue is the notice line. The zero value is ready. Not safe for concurrent use (the session guards it).
type Queue struct {
	recs    map[string]Notice
	visible string
	has     bool
	shownAt time.Time
	start   map[string]time.Time
	pending []string
	log     []string
	cur     time.Time
}

func (q *Queue) init() {
	if q.recs == nil {
		q.recs, q.start = map[string]Notice{}, map[string]time.Time{}
	}
}

func (q *Queue) sticky(id string) bool { return q.recs[id].Sticky() }

func (q *Queue) expiry(id string) (time.Time, bool) {
	d, ok := q.recs[id].Linger()
	st, started := q.start[id]
	if !ok || !started {
		return time.Time{}, false
	}
	return st.Add(d), true
}

func (q *Queue) show(id string, now time.Time) {
	q.visible, q.has, q.shownAt, q.start[id] = id, true, now, now
}

func (q *Queue) firstNonSticky() (int, bool) {
	for i, id := range q.pending {
		if !q.sticky(id) {
			return i, true
		}
	}
	return 0, false
}

func (q *Queue) remove(i int) string {
	id := q.pending[i]
	q.pending = append(q.pending[:i:i], q.pending[i+1:]...)
	return id
}

func (q *Queue) settle(now time.Time) {
	if q.has {
		if e, ok := q.expiry(q.visible); ok && !e.After(now) {
			delete(q.recs, q.visible)
			q.has = false
		}
	}
	ns, hasNS := q.firstNonSticky()
	if !q.has {
		switch {
		case hasNS:
			q.show(q.remove(ns), now)
		case len(q.pending) > 0:
			q.show(q.remove(0), now)
		}
	} else if hasNS && now.Sub(q.shownAt) >= MinVisible {
		old := q.visible
		pick := q.remove(ns)
		if q.sticky(old) {
			q.pending = append(q.pending, old)
		} else {
			delete(q.recs, old)
		}
		q.show(pick, now)
	}
}

func (q *Queue) nextTime(after, upto time.Time) (time.Time, bool) {
	var best time.Time
	found := false
	add := func(c time.Time) {
		if c.After(after) && !c.After(upto) && (!found || c.Before(best)) {
			best, found = c, true
		}
	}
	if q.has {
		if e, ok := q.expiry(q.visible); ok {
			add(e)
		}
		if _, ok := q.firstNonSticky(); ok {
			add(q.shownAt.Add(MinVisible))
		}
	}
	return best, found
}

func (q *Queue) advance(t time.Time) {
	q.init()
	cur := q.cur
	for {
		nt, ok := q.nextTime(cur, t)
		if !ok {
			break
		}
		q.settle(nt)
		cur = nt
	}
	q.cur = t
	q.settle(t)
}

// Tick advances the queue to now.
func (q *Queue) Tick(now time.Time) { q.advance(now) }

// Post adds or updates a notice. Failures and errors are also appended to the log (Log).
func (q *Queue) Post(now time.Time, n Notice) {
	q.advance(now)
	if n.Kind == Error || n.State == Failed {
		q.log = append(q.log, n.Line())
	}
	if _, known := q.recs[n.ID]; known {
		q.recs[n.ID] = n
		if q.has && n.ID == q.visible {
			q.start[n.ID] = now
		}
		return
	}
	q.recs[n.ID] = n
	switch {
	case !q.has:
		q.show(n.ID, now)
	case now.Sub(q.shownAt) >= MinVisible && len(q.pending) == 0:
		old := q.visible
		if q.sticky(old) {
			q.pending = append(q.pending, old)
		} else {
			delete(q.recs, old)
		}
		q.show(n.ID, now)
	default:
		q.pending = append(q.pending, n.ID)
		for len(q.pending) > MaxQueued {
			drop := 0
			if i, ok := q.firstNonSticky(); ok {
				drop = i
			}
			delete(q.recs, q.remove(drop))
		}
	}
}

// Current returns the notice to show at now, or nil.
func (q *Queue) Current(now time.Time) *Notice {
	q.advance(now)
	if !q.has {
		return nil
	}
	n := q.recs[q.visible]
	return &n
}

// Text is Current's line text, or "" when none.
func (q *Queue) Text(now time.Time) string {
	if n := q.Current(now); n != nil {
		return n.Line()
	}
	return ""
}

// Log returns the failure and error lines posted so far (they also belong in the output log).
func (q *Queue) Log() []string { return append([]string(nil), q.log...) }

// Pending is the number of queued notices behind the visible one.
func (q *Queue) Pending() int { return len(q.pending) }

// Clear empties the queue.
func (q *Queue) Clear() { *q = Queue{} }
