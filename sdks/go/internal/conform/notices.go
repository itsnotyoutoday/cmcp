package conform

import (
	"encoding/json"
	"sort"
	"strings"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/notice"
)

func init() { register("notices.json", runNotices) }

func runNotices(root string, raw []byte, rep *Report) {
	type rec struct {
		ID       string `json:"id"`
		Kind     string `json:"kind"`
		Text     string `json:"text"`
		State    string `json:"state"`
		TTLMS    int64  `json:"ttl_ms"`
		Progress *struct {
			Pct   *int  `json:"pct"`
			Done  int64 `json:"done"`
			Total int64 `json:"total"`
		} `json:"progress"`
	}
	var f struct {
		Constants struct {
			MinMS    int64 `json:"min_ms"`
			QueueMax int64 `json:"queue_max"`
			FadeMS   int64 `json:"fade_ms"`
			TTL      map[string]int64
		}
		Fade []struct {
			Reduced bool
			Expect  int64
		}
		Scenarios []struct {
			Name   string
			Events []struct {
				T    int64
				Post rec
			}
			Samples []struct {
				T      int64
				Expect *string
			}
			Log []string
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	c := f.Constants
	ms := time.Millisecond
	rep.Check("constants", c.MinMS == int64(notice.MinVisible/ms) && c.QueueMax == notice.MaxQueued && c.FadeMS == int64(notice.FadeIn/ms) &&
		c.TTL["done"] == int64(notice.DoneTTL/ms) && c.TTL["failed"] == int64(notice.FailedTTL/ms) && c.TTL["info"] == int64(notice.InfoTTL/ms) && c.TTL["error"] == int64(notice.ErrorTTL/ms), "%+v", c)
	for _, fd := range f.Fade {
		rep.Check("fade", int64(notice.FadeFor(fd.Reduced)/ms) == fd.Expect, "reduced=%v", fd.Reduced)
	}
	base := time.Unix(1_000_000, 0)
	for _, sc := range f.Scenarios {
		type step struct {
			t      int64
			post   *rec
			sample *int
		}
		var steps []step
		for _, e := range sc.Events {
			e := e
			steps = append(steps, step{t: e.T, post: &e.Post})
		}
		for i, s := range sc.Samples {
			steps = append(steps, step{t: s.T, sample: &[]int{i}[0]})
		}
		// posts before samples at the same time
		sort.SliceStable(steps, func(i, j int) bool {
			if steps[i].t != steps[j].t {
				return steps[i].t < steps[j].t
			}
			return steps[i].post != nil && steps[j].post == nil
		})
		var q notice.Queue
		ok, detail := true, ""
		for _, st := range steps {
			now := base.Add(time.Duration(st.t) * ms)
			if st.post != nil {
				p := st.post
				n := notice.Notice{ID: p.ID, Kind: p.Kind, Text: p.Text, State: p.State, TTL: time.Duration(p.TTLMS) * ms}
				if p.Progress != nil {
					n.Progress = &notice.Progress{Done: p.Progress.Done, Total: p.Progress.Total}
					if p.Progress.Pct != nil {
						n.Progress.Pct, n.Progress.HasPct = *p.Progress.Pct, true
					}
				}
				q.Post(now, n)
				continue
			}
			s := sc.Samples[*st.sample]
			got := q.Text(now)
			want := ""
			if s.Expect != nil {
				want = *s.Expect
			}
			if got != want && ok {
				ok, detail = false, "t="+time.Duration(s.T).String()+": got "+got+" want "+want
			}
		}
		if ok && strings.Join(q.Log(), "\n") != strings.Join(sc.Log, "\n") {
			ok, detail = false, "log "+strings.Join(q.Log(), "|")
		}
		rep.Check(sc.Name, ok, "%s", detail)
	}
}
