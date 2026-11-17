package conform

import (
	"encoding/json"
	"reflect"

	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
	"github.com/itsnotyoutoday/cmcp/sdks/go/pack"
	"github.com/itsnotyoutoday/cmcp/sdks/go/session"
)

func init() {
	register("results.json", runResults)
	register("alert.json", runAlert)
}

func catalogueMap(root string) map[string]msg.CommandSpec {
	var cs []msg.CommandSpec
	if err := json.Unmarshal(readRel(root, "examples/commands.catalogue.json"), &cs); err != nil {
		panic(err)
	}
	m := map[string]msg.CommandSpec{}
	for _, c := range cs {
		m[c.Name] = c
	}
	return m
}

func runResults(root string, raw []byte, rep *Report) {
	var f struct {
		ResultDocs map[string]msg.ResultDoc `json:"result_docs"`
		Route      []struct {
			Name   string
			Cmd    string
			Msg    struct{ Text string }
			Expect struct {
				Text string
				Docs []msg.ResultDoc
			}
		}
		Tabs []struct {
			Mode, Label, Cmd string
			NeedsCid         bool `json:"needs_cid"`
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	cat := catalogueMap(root)
	for verb, want := range f.ResultDocs {
		got := cat[verb].ResultDoc
		rep.Check("result_doc:"+verb, got != nil && *got == want, "catalogue says %+v", got)
	}
	for _, r := range f.Route {
		spec, ok := cat[r.Cmd]
		if !ok {
			rep.Fail("route:"+r.Name, "verb %s not in the catalogue", r.Cmd)
			continue
		}
		got := session.ResultRoute(spec, r.Msg.Text)
		docs := got.Docs
		if len(docs) == 0 {
			docs = nil
		}
		want := r.Expect.Docs
		if len(want) == 0 {
			want = nil
		}
		rep.Check("route:"+r.Name, got.Text == r.Expect.Text && reflect.DeepEqual(docs, want), "got %+v want %+v", got, r.Expect)
	}
	// the reference sensors screen carries exactly the scan tabs: a button per mode that sets $ui.scan_mode and
	// sends the scan verb with text none
	scr := pack.Builtin("std.sensors")
	if scr == nil {
		rep.Fail("tabs", "no std.sensors")
		return
	}
	type btn struct{ set, cmd, text string }
	found := map[string]*btn{}
	var walk func(n *pack.Node)
	walk = func(n *pack.Node) {
		if n.Widget == "button" {
			label, _ := n.Props["text"].(string)
			b := &btn{}
			for _, a := range n.On["click"] {
				switch a.Kind {
				case pack.ActSet:
					if a.Key == "ui.scan_mode" {
						b.set, _ = a.To.Lit.(string)
					}
				case pack.ActCmd:
					b.cmd, b.text = a.Cmd, a.Text
				}
			}
			if b.set != "" {
				found[label] = b
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(scr.Root)
	for _, t := range f.Tabs {
		b := found[t.Label]
		rep.Check("tab:"+t.Mode, b != nil && b.set == t.Mode && b.cmd == t.Cmd && b.text == "none", "button %q: %+v", t.Label, b)
	}
}

func runAlert(root string, raw []byte, rep *Report) {
	var f struct {
		Catalogue map[string]msg.CommandSpec
		States    []struct {
			Name     string
			Console  string
			Current  string
			AI       bool
			Readonly bool
			Expect   session.AlertState
		}
		Choices []struct {
			Current string
			Expect  []session.AlertChoice
		}
		Cycle []struct {
			Current string
			Expect  string
		}
		Commands []struct {
			Level  string
			Expect struct {
				Cmd  string
				Args map[string]any
				Echo string
			}
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	for n, c := range f.Catalogue {
		c.Name = n
		f.Catalogue[n] = c
	}
	for _, s := range f.States {
		got := session.AlertControl(f.Catalogue, s.Console, s.Current, s.AI, s.Readonly)
		sameHint := (got.Hint == nil) == (s.Expect.Hint == nil) && (got.Hint == nil || *got.Hint == *s.Expect.Hint)
		rep.Check("state:"+s.Name, got.Enabled == s.Expect.Enabled && sameHint && got.Current == s.Expect.Current, "got %+v", got)
	}
	for _, c := range f.Choices {
		rep.Check("choices:"+c.Current, reflect.DeepEqual(session.AlertChoices(c.Current), c.Expect), "got %v", session.AlertChoices(c.Current))
	}
	for _, c := range f.Cycle {
		rep.Check("cycle:"+c.Current, session.AlertNext(c.Current) == c.Expect, "got %s", session.AlertNext(c.Current))
	}
	for _, c := range f.Commands {
		cmd, args, echo := session.AlertCommand(f.Catalogue, c.Level)
		rep.Check("command:"+c.Level, cmd == c.Expect.Cmd && args["level"] == c.Expect.Args["level"] && echo == c.Expect.Echo, "got %s %v %q", cmd, args, echo)
	}
}
