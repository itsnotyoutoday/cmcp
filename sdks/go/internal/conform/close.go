package conform

import (
	"encoding/json"
	"reflect"
	"strings"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/session"
)

func init() { register("close.json", runClose) }

func runClose(root string, raw []byte, rep *Report) {
	var f struct {
		Sends []struct {
			Event  string
			Expect struct {
				Send   bool
				Reason string
			}
		}
		Policy []struct {
			Name string
			Ctx  struct {
				Key, Kind string
				Readonly  bool
			}
			Refuse string
			Stale  bool
			Expect struct {
				Reply struct {
					OK        bool
					Err, Hint string
				}
				Actions []string
			}
		}
		Constants struct {
			TimeoutMS int `json:"timeout_ms"`
			MaxPerS   int `json:"max_per_s"`
		}
		Tracker []struct {
			Step   []any
			Expect []string
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	for _, s := range f.Sends {
		send, reason := session.CloseSends(s.Event)
		rep.Check("sends:"+s.Event, send == s.Expect.Send && reason == s.Expect.Reason, "got %v %q", send, reason)
	}
	for _, p := range f.Policy {
		r, acts := session.ClosePolicy(p.Ctx.Kind, p.Ctx.Readonly, p.Stale, p.Refuse)
		e := p.Expect
		ok := r.OK == e.Reply.OK && r.Err == e.Reply.Err && r.Hint == e.Reply.Hint && (reflect.DeepEqual(acts, e.Actions) || (len(acts) == 0 && len(e.Actions) == 0))
		rep.Check("policy:"+p.Name, ok, "got %+v %v", r, acts)
	}
	rep.Check("constants", time.Duration(f.Constants.TimeoutMS)*time.Millisecond == session.CloseTimeout && f.Constants.MaxPerS == session.CloseMaxPerSec, "%+v", f.Constants)
	var tr session.CloseTracker
	base := time.Unix(1_000_000, 0)
	ok, detail := true, ""
	for i, st := range f.Tracker {
		kind := st.Step[0].(string)
		at := func(i int) time.Time { return base.Add(time.Duration(st.Step[i].(float64)) * time.Millisecond) }
		id := func(i int) uint32 { return uint32(st.Step[i].(float64)) }
		var got []string
		switch kind {
		case "request":
			got = tr.Request(at(1), id(2), st.Step[3].(string), int64(st.Step[4].(float64)))
		case "reply_ok":
			got = tr.ReplyOK(at(1), id(2))
		case "reply_err":
			hint, _ := st.Step[4].(string)
			got = tr.ReplyErr(at(1), id(2), st.Step[3].(string), hint)
		case "tick":
			got = tr.Tick(at(1))
		}
		if strings.Join(got, "|") != strings.Join(st.Expect, "|") {
			ok, detail = false, "step "+itoa(i+1)+" "+kind+": got "+strings.Join(got, "|")+" want "+strings.Join(st.Expect, "|")
			break
		}
	}
	rep.Check("tracker", ok, "%s", detail)
}
