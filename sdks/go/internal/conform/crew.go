package conform

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/itsnotyoutoday/cmcp/sdks/go/crew"
	"github.com/itsnotyoutoday/cmcp/sdks/go/frame"
	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
	"github.com/itsnotyoutoday/cmcp/sdks/go/pack"
	"github.com/itsnotyoutoday/cmcp/sdks/go/session"
)

func init() {
	register("orders.json", runOrders)
	register("roster.json", runRoster)
	register("commands.json", runCommands)
	register("art-lookup.json", runArtLookup)
}

func runOrders(root string, raw []byte, rep *Report) {
	var f struct {
		Vectors []struct {
			Name  string
			Order struct {
				Kind, From, To, State string
				ExpiresT              *float64 `json:"expires_t"`
			}
			Steps []struct {
				Action, Actor string
				Now           float64
				Expect        string
				ExpectErr     string `json:"expect_err"`
			}
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	for _, v := range f.Vectors {
		o := crew.Order{Kind: v.Order.Kind, From: v.Order.From, To: v.Order.To, State: v.Order.State, ExpiresT: v.Order.ExpiresT}
		ok, detail := true, ""
		for i, s := range v.Steps {
			state, code := o.Apply(s.Action, s.Actor, s.Now)
			if s.ExpectErr != "" && code != s.ExpectErr || s.ExpectErr == "" && (code != "" || state != s.Expect) {
				ok, detail = false, fmt.Sprintf("step %d %s by %s: got state=%q err=%q, want state=%q err=%q", i+1, s.Action, s.Actor, state, code, s.Expect, s.ExpectErr)
				break
			}
		}
		rep.Check(v.Name, ok, "%s", detail)
	}
}

func runRoster(root string, raw []byte, rep *Report) {
	var f struct {
		Scenarios []struct {
			Name   string
			Roster crew.Roster
			Steps  []struct {
				Event  crew.Event
				Result string
				Role   string
				Holder *string
				AI     bool
			}
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	for _, sc := range f.Scenarios {
		ok, detail := true, ""
		for i, st := range sc.Steps {
			res := sc.Roster.Apply(st.Event)
			r := sc.Roster[st.Role]
			holder := ""
			if r != nil && r.Holder != nil {
				holder = *r.Holder
			}
			want := ""
			if st.Holder != nil {
				want = *st.Holder
			}
			if res != st.Result || r == nil || (r.Holder == nil) != (st.Holder == nil) || holder != want || r.AI != st.AI {
				ok, detail = false, fmt.Sprintf("step %d: result %s holder %q ai %v, want %s %q %v", i+1, res, holder, r != nil && r.AI, st.Result, want, st.AI)
				break
			}
		}
		rep.Check(sc.Name, ok, "%s", detail)
	}
}

func runCommands(root string, raw []byte, rep *Report) {
	var cs []msg.CommandSpec
	cat := map[string]msg.CommandSpec{}
	if err := json.Unmarshal(readRel(root, "examples/commands.catalogue.json"), &cs); err != nil {
		rep.Fail("catalogue", "%v", err)
		return
	}
	for _, c := range cs {
		cat[c.Name] = c
	}
	var f struct {
		Vectors []struct {
			Name  string
			State struct {
				Ready     bool
				Epoch     int
				AI        bool
				Held      []string
				Readonly  bool
				KnownCIDs []int64 `json:"known_cids"`
			}
			Msg    json.RawMessage
			Expect struct {
				OK      bool
				Err     string
				HintCmd string `json:"hint_cmd"`
			}
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	for _, v := range f.Vectors {
		known := map[int64]bool{}
		for _, c := range v.State.KnownCIDs {
			known[c] = true
		}
		p := session.Player{Ready: v.State.Ready, Epoch: v.State.Epoch, Aboard: true, AI: v.State.AI, Held: v.State.Held, Readonly: v.State.Readonly}
		got, _ := session.Authorize(cat, p, v.Msg, nil, func(cid int64) bool { return known[cid] })
		ok := got.OK == v.Expect.OK && got.Err == v.Expect.Err && got.HintCmd == v.Expect.HintCmd
		rep.Check(v.Name, ok, "got ok=%v err=%q hint_cmd=%q, want ok=%v err=%q hint_cmd=%q", got.OK, got.Err, got.HintCmd, v.Expect.OK, v.Expect.Err, v.Expect.HintCmd)
	}
}

func runArtLookup(root string, raw []byte, rep *Report) {
	var f struct {
		Norm   []struct{ In, Out string }
		Art    map[string]string
		Select []struct {
			Name, Empire, Class, Type, Expect string
		}
		SelectEmptyMap struct {
			Art                         map[string]string
			Empire, Class, Type, Expect string
		} `json:"select_empty_map"`
		Chain []struct {
			Empire, Class, Type string
			Expect              []string
		}
		ZoneMatches []struct {
			Zone, System string
			Expect       bool
		} `json:"zone_matches"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	for _, n := range f.Norm {
		rep.Check("norm:"+n.In, pack.NormKey(n.In) == n.Out, "got %q want %q", pack.NormKey(n.In), n.Out)
	}
	for _, s := range f.Select {
		got := pack.LookupArt(f.Art, s.Empire, s.Class, s.Type, "marker")
		rep.Check("select:"+s.Name, got == s.Expect, "got %q want %q", got, s.Expect)
	}
	e := f.SelectEmptyMap
	rep.Check("select-empty-map", pack.LookupArt(e.Art, e.Empire, e.Class, e.Type, "marker") == e.Expect, "got %q", pack.LookupArt(e.Art, e.Empire, e.Class, e.Type, "marker"))
	for i, c := range f.Chain {
		got := pack.ArtKeyChain(c.Empire, c.Class, c.Type)
		rep.Check(fmt.Sprintf("chain %d", i), fmt.Sprint(got) == fmt.Sprint(c.Expect), "got %v want %v", got, c.Expect)
	}
	for _, z := range f.ZoneMatches {
		rep.Check("zone:"+z.Zone+"/"+z.System, pack.ZoneMatches(z.Zone, z.System) == z.Expect, "wrong")
	}
}

var _ = frame.DefaultMax
var _ = os.ReadFile
var _ = filepath.Join
