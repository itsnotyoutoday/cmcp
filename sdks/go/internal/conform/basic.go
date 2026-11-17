package conform

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/data"
	"github.com/itsnotyoutoday/cmcp/sdks/go/frame"
	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
	"github.com/itsnotyoutoday/cmcp/sdks/go/pack"
	"github.com/itsnotyoutoday/cmcp/sdks/go/session"
)

func init() {
	register("frames.json", runFrames)
	register("malformed.json", runMalformed)
	register("expr.json", runExpr)
	register("seq.json", runScenarios)
	register("scenarios.json", runScenarios)
	register("contexts.json", runScenarios)
	register("handshake.json", runHandshake)
}

func hexBytes(s string) []byte {
	b, _ := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
	return b
}

func anyJSON(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	v, _ := data.Decode(raw)
	return v
}

func runFrames(root string, raw []byte, rep *Report) {
	var f struct {
		Vectors []struct {
			Name   string
			Hex    string
			Max    int
			Expect []struct {
				Package string          `json:"package"`
				Payload json.RawMessage `json:"payload"`
				Error   string          `json:"error"`
			}
			Encode *struct {
				Package string          `json:"package"`
				Payload json.RawMessage `json:"payload"`
			}
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	for _, v := range f.Vectors {
		stream := hexBytes(v.Hex)
		got := frame.Split(stream, v.Max)
		ok := len(got) == len(v.Expect)
		detail := ""
		for i := 0; ok && i < len(got); i++ {
			e := v.Expect[i]
			switch {
			case e.Error != "":
				ok = got[i].Err != nil && got[i].Err.Code == e.Error
			case got[i].Err != nil:
				ok = false
			default:
				ok = got[i].Frame.Package == e.Package && data.Equal(anyJSON(got[i].Frame.Payload), anyJSON(e.Payload)) &&
					got[i].Frame.HasPayload() == (len(e.Payload) > 0 && string(e.Payload) != "null")
			}
			if !ok {
				detail = "frame " + string(rune('0'+i)) + " differs"
			}
		}
		rep.Check(v.Name+" decode", ok, "%s: got %d results %v", detail, len(got), got)
		if v.Encode != nil {
			var payload any
			if len(v.Encode.Payload) > 0 {
				c, err := orderedCompact(v.Encode.Payload)
				if err != nil {
					rep.Fail(v.Name+" encode", "%v", err)
					continue
				}
				payload = json.RawMessage(c)
			}
			enc, err := frame.Encode(v.Encode.Package, payload)
			rep.Check(v.Name+" encode", err == nil && bytes.Equal(enc, stream), "encoded %x want %x (%v)", enc, stream, err)
		}
	}
}

func runMalformed(root string, raw []byte, rep *Report) {
	var f struct {
		Vectors []struct {
			Name         string
			Hex          string
			Max          int
			ExpectErrors []string `json:"expect_errors"`
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	for _, v := range f.Vectors {
		got := frame.Split(hexBytes(v.Hex), v.Max)
		var codes []string
		for _, r := range got {
			if r.Err != nil {
				codes = append(codes, r.Err.Code)
			} else {
				codes = append(codes, "")
			}
		}
		rep.Check(v.Name, strings.Join(codes, ",") == strings.Join(v.ExpectErrors, ","), "got %v want %v", codes, v.ExpectErrors)
	}
}

func runExpr(root string, raw []byte, rep *Report) {
	var f struct {
		Vectors []struct {
			Name   string
			Expr   string
			Data   map[string]any
			Scopes map[string]any
			Value  any
			Error  any
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	for _, v := range f.Vectors {
		e, err := pack.ParseExpr(v.Expr)
		if v.Error != nil {
			rep.Check(v.Name, err != nil, "expected a parse error for %q", v.Expr)
			continue
		}
		if err != nil {
			rep.Fail(v.Name, "%v", err)
			continue
		}
		m := func(x any) map[string]any { r, _ := x.(map[string]any); return r }
		got := e.Eval(&pack.Env{Docs: v.Data, UI: m(v.Scopes["ui"]), Row: v.Scopes["row"], Value: v.Scopes["value"], Index: v.Scopes["index"], Ctx: v.Scopes["ctx"]})
		rep.Check(v.Name, data.Equal(got, v.Value), "%q = %#v want %#v", v.Expr, got, v.Value)
	}
}

type step struct {
	Msg         []json.RawMessage `json:"msg"`
	Advance     *float64          `json:"advance"`
	Subscribe   []string          `json:"subscribe"`
	Unsubscribe []string          `json:"unsubscribe"`
	Disconnect  bool              `json:"disconnect"`
	Expect      []string          `json:"expect"`
	State       map[string]any    `json:"state"`
	CanSend     map[string]bool   `json:"can_send"`
	Stack       *[]string         `json:"stack"`
	Active      *string           `json:"active"`
	Refcounts   map[string]int    `json:"refcounts"`
	Aboard      *bool             `json:"aboard"`
}

func runScenarios(root string, raw []byte, rep *Report) {
	var f struct {
		Scenarios []struct {
			Name  string
			Steps []step
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	for _, sc := range f.Scenarios {
		now := time.Unix(1_000_000, 0)
		m := session.NewModel()
		ok := true
		failf := func(label, format string, a ...any) { rep.Fail(label, format, a...); ok = false }
		for i, st := range sc.Steps {
			label := fmt.Sprintf("%s step %d", sc.Name, i+1)
			var acts []string
			have := false
			switch {
			case len(st.Msg) == 2:
				have = true
				var pkg string
				_ = json.Unmarshal(st.Msg[0], &pkg)
				v, err := msg.Decode(pkg, st.Msg[1])
				if err != nil || v == nil {
					failf(label, "decode %s: %v", pkg, err)
					continue
				}
				switch pkg {
				case msg.PkgConsole:
					acts = m.OnConsole(v.(*msg.Console), now)
				case msg.PkgContext:
					acts = m.OnContext(v.(*msg.Context), now)
				default:
					r := m.OnData(pkg, v.(*msg.Data), now)
					for _, a := range r.Actions {
						acts = append(acts, string(a))
					}
				}
			case st.Advance != nil:
				have = true
				now = now.Add(time.Duration(*st.Advance * float64(time.Second)))
				acts = m.OnTick(now)
			case st.Subscribe != nil:
				have = true
				var subs []msg.SubSpec
				for _, p := range st.Subscribe {
					subs = append(subs, msg.SubSpec{Pkg: p})
				}
				m.AddExplicit(subs)
			case st.Unsubscribe != nil:
				have = true
				acts = m.RemoveExplicit(st.Unsubscribe)
			case st.Disconnect:
				have = true
				acts = m.Disconnect()
			}
			if have && st.Expect != nil || have && len(acts) > 0 {
				if strings.Join(acts, ",") != strings.Join(st.Expect, ",") {
					failf(label, "actions %v, want %v", acts, st.Expect)
				}
			}
			for k, want := range st.State {
				if !data.Equal(m.Store().Doc(k), want) {
					failf(label, "state[%s] = %v, want %v", k, m.Store().Doc(k), want)
				}
			}
			for cmd, want := range st.CanSend {
				if m.CanSend(cmd) != want {
					failf(label, "can_send(%s) should be %v", cmd, want)
				}
			}
			if st.Stack != nil && strings.Join(m.StackKeys(), ",") != strings.Join(*st.Stack, ",") {
				failf(label, "stack %v, want %v", m.StackKeys(), *st.Stack)
			}
			if st.Active != nil && m.ActiveScreen() != *st.Active {
				failf(label, "active %q, want %q", m.ActiveScreen(), *st.Active)
			}
			if st.Aboard != nil && m.Aboard() != *st.Aboard {
				failf(label, "aboard %v, want %v", m.Aboard(), *st.Aboard)
			}
			if st.Refcounts != nil {
				got := m.Refcounts()
				for k, v := range got {
					if v == 0 {
						delete(got, k)
					}
				}
				if fmt.Sprint(got) != fmt.Sprint(st.Refcounts) {
					failf(label, "refcounts %v, want %v", got, st.Refcounts)
				}
			}
		}
		if ok {
			rep.Pass(sc.Name)
		}
	}
}

func runHandshake(root string, raw []byte, rep *Report) {
	var f struct {
		Scenarios []struct {
			Name         string
			ClientProtos []int `json:"client_protos"`
			ServerProtos []int `json:"server_protos"`
			Steps        []struct {
				To      string
				Telnet  string
				Pkg     string
				Payload json.RawMessage
				Sends   []json.RawMessage
				State   string
			}
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	now := time.Unix(1_000_000, 0)
	for _, sc := range f.Scenarios {
		srv := session.NewServer(session.ServerConfig{Protos: sc.ServerProtos, Server: "conform"})
		cli := session.NewClient(session.Config{Name: "conform", Version: "1", Kind: "headless", Protos: sc.ClientProtos})
		ok := true
		for i, st := range sc.Steps {
			label := sc.Name + " step " + string(rune('1'+i))
			var sent []session.Out
			var state string
			if st.To == "server" {
				if st.Telnet != "" {
					srv.TelnetEvent(session.TelnetEvent(st.Telnet))
				} else {
					srv.Receive(now, frame.Frame{Package: st.Pkg, Payload: st.Payload})
				}
				sent = srv.Drain().Frames
				state = string(srv.State())
			} else {
				if st.Telnet != "" {
					cli.TelnetEvent(session.TelnetEvent(st.Telnet), now)
				} else {
					cli.Receive(now, frame.Frame{Package: st.Pkg, Payload: st.Payload})
				}
				sent = cli.Drain().Frames
				state = string(cli.State())
			}
			var got, want []string
			for _, o := range sent {
				got = append(got, o.Package)
			}
			for _, w := range st.Sends {
				var arr []json.RawMessage
				_ = json.Unmarshal(w, &arr)
				var p string
				_ = json.Unmarshal(arr[0], &p)
				want = append(want, p)
			}
			if strings.Join(got, ",") != strings.Join(want, ",") {
				rep.Fail(label, "sent %v, want %v", got, want)
				ok = false
			}
			if st.State != "" && state != st.State {
				rep.Fail(label, "state %s, want %s", state, st.State)
				ok = false
			}
		}
		if ok {
			rep.Pass(sc.Name)
		}
	}
}
