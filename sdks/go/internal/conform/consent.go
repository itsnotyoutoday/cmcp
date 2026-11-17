package conform

import (
	"encoding/json"

	"github.com/itsnotyoutoday/cmcp/sdks/go/fetch"
)

func init() { register("consent.json", runConsent) }

func runConsent(root string, raw []byte, rep *Report) {
	var f struct {
		Default       string
		NoticeExample struct{ ID, Version, Host, Expect string } `json:"notice_example"`
		Cases         []struct {
			Name, Setting, Event string
			Expect               struct {
				Action string
				Notice bool
			}
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	rep.Check("default", f.Default == fetch.ConsentAlways, "default %q", f.Default)
	e := f.NoticeExample
	rep.Check("notice line", fetch.ConsentNotice(e.ID, e.Version, e.Host) == e.Expect, "got %q", fetch.ConsentNotice(e.ID, e.Version, e.Host))
	for _, c := range f.Cases {
		d := fetch.ConsentPolicy(c.Setting, c.Event)
		rep.Check(c.Name, d.Action == c.Expect.Action && d.Notice == c.Expect.Notice, "got %+v", d)
	}
}
