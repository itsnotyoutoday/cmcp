package session

import (
	"fmt"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/fetch"
	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
	"github.com/itsnotyoutoday/cmcp/sdks/go/notice"
)

// The notice line (see package notice). The host reports the pack/theme/sound fetch lifecycle through these
// methods; the client renders UI.Notice (or Notice(now)) on one status line. Texts are the shared ones so gtf and
// SquatClient say the same thing.

func packName(ref msg.PackRef) string { return fmt.Sprintf("%s %s pack", ref.ID, ref.Kind) }

func packNoticeID(ref msg.PackRef) string { return "pack:" + ref.Kind + ":" + ref.ID }

// post adds a notice and marks the UI dirty. Callers hold no lock.
func (c *Client) post(now time.Time, n notice.Notice) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastNow = now
	c.notices.Post(now, n)
	c.dirty()
}

// PackProgress reports a download under way: "Downloading <id> <kind> pack", progress 0..1 (negative when the
// size is unknown: the line then shows the bytes). Call it as often as bytes arrive; the line is updated in place.
func (c *Client) PackProgress(now time.Time, ref msg.PackRef, got, total int64) {
	c.post(now, notice.Notice{ID: packNoticeID(ref), Kind: notice.Download, State: notice.Active, Text: "Downloading " + packName(ref),
		Progress: &notice.Progress{Done: got, Total: total}})
}

// PackDownloaded reports a finished, verified download.
func (c *Client) PackDownloaded(now time.Time, ref msg.PackRef) {
	c.post(now, notice.Notice{ID: packNoticeID(ref), Kind: notice.Download, State: notice.Done, Text: "Downloaded " + packName(ref)})
}

// PackFailed reports a download or verification failure: the built-in is used.
func (c *Client) PackFailed(now time.Time, ref msg.PackRef, reason string) {
	c.post(now, notice.Notice{ID: packNoticeID(ref), Kind: notice.Download, State: notice.Failed,
		Text: fmt.Sprintf("Could not download %s: %s, using built-in", packName(ref), reason)})
}

// PackVerified applies the pack_consent policy (Config.PackConsent, default always) to a pack that passed every
// other check and returns the decision (apply, prompt or refuse). Under always, a major bump or a changed key
// applies and posts the "Accepted interface pack <id> <version> from <host>" line.
func (c *Client) PackVerified(now time.Time, ref msg.PackRef, host, event string) fetch.ConsentDecision {
	d := fetch.ConsentPolicy(c.cfg.PackConsent, event)
	if d.Notice {
		c.post(now, notice.Notice{ID: "accepted:" + ref.ID, Kind: notice.Accepted, Text: fetch.ConsentNotice(ref.ID, ref.Version, host)})
	}
	return d
}

// ThemeInUse reports the theme now applied: "Using theme <id> v<version> (downloaded)" or "(built-in)".
func (c *Client) ThemeInUse(now time.Time, id, version string, downloaded bool) {
	src := "built-in"
	if downloaded {
		src = "downloaded"
	}
	c.post(now, notice.Notice{ID: "theme", Kind: notice.Using, Text: fmt.Sprintf("Using theme %s v%s (%s)", id, version, src)})
}

// Notify posts a free notice (warning, error, info).
func (c *Client) Notify(now time.Time, n notice.Notice) { c.post(now, n) }

// Notice is the notice line to show at now, or nil.
func (c *Client) Notice(now time.Time) *notice.Notice {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.notices.Current(now)
}

// tickNotices advances the queue and reports whether the visible line changed (the caller marks the UI dirty).
func (c *Client) tickNotices(now time.Time) bool {
	cur := c.notices.Current(now)
	changed := (cur == nil) != (c.shownNotice == nil) || (cur != nil && (cur.ID != c.shownNotice.ID || cur.Line() != c.shownNotice.Line()))
	c.shownNotice = cur
	return changed
}
