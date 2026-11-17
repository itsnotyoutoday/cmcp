package conform

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
	"github.com/itsnotyoutoday/cmcp/sdks/go/schema"
	"github.com/itsnotyoutoday/cmcp/sdks/go/session"
)

// RunV2 executes every conformance/v2/*.json under root against the protocol 2 core (session.ModelV2, session.Negotiate,
// session.ChooseSurface). The v2 vectors live in their own directory so that the v1 runner (Run), which globs conformance/*.json and
// fails on a file it has no runner for, stays unchanged. Each handshake and presentation scenario and each step of a
// definitions, scopes or contexts scenario is one case; every message and definition document is also validated against schemas/v2.
func RunV2(root string) []Case {
	files, _ := filepath.Glob(filepath.Join(root, "conformance", "v2", "*.json"))
	sort.Strings(files)
	var all []Case
	for _, f := range files {
		name := "v2/" + filepath.Base(f)
		rep := &Report{file: name}
		raw, err := os.ReadFile(f)
		if err != nil {
			rep.Fail("read", "%v", err)
			all = append(all, rep.Cases...)
			continue
		}
		var run Runner
		switch filepath.Base(f) {
		case "handshake.json":
			run = runV2Handshake
		case "presentation.json":
			run = runV2Presentation
		case "levels.json":
			run = runV2Levels
		case "definitions.json", "scopes.json", "contexts.json":
			run = runV2Model
		}
		if run == nil {
			rep.Fail("no runner", "conformance/v2/%s has no runner in internal/conform", filepath.Base(f))
		} else {
			func() {
				defer func() {
					if x := recover(); x != nil {
						rep.Fail("panic", "%v", x)
					}
				}()
				run(root, raw, rep)
			}()
		}
		all = append(all, rep.Cases...)
	}
	return all
}

func runV2Handshake(_ string, raw []byte, rep *Report) {
	var f struct {
		Scenarios []struct {
			Name           string
			ClientSupports []string `json:"client_supports"`
			ServerServes   []int    `json:"server_serves"`
			AnswersPrefix  bool     `json:"answers_prefix"`
			Expect         string
			Details        map[string]any
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	for _, sc := range f.Scenarios {
		out, det := session.Negotiate(sc.ClientSupports, sc.ServerServes, sc.AnswersPrefix)
		ok := string(out) == sc.Expect
		why := fmt.Sprintf("outcome %q != %q", out, sc.Expect)
		for k, v := range sc.Details {
			if !reflect.DeepEqual(det[k], v) && !(det[k] == nil && v == nil) {
				// JSON numbers decode as float64: compare through the same form
				if fmt.Sprint(det[k]) != fmt.Sprint(v) {
					ok = false
					why = fmt.Sprintf("details[%s] %v != %v", k, det[k], v)
				}
			}
		}
		rep.Check(sc.Name, ok, "%s", why)
	}
}

func runV2Presentation(_ string, raw []byte, rep *Report) {
	var f struct {
		Scenarios []struct {
			Name       string
			Prefs      []string
			Surfaces   []string
			Remembered *string
			Expect     string
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	for _, sc := range f.Scenarios {
		rem := ""
		if sc.Remembered != nil {
			rem = *sc.Remembered
		}
		got := session.ChooseSurface(sc.Prefs, sc.Surfaces, rem)
		rep.Check(sc.Name, got == sc.Expect, "%q != %q", got, sc.Expect)
	}
}

type v2Step struct {
	DefsRef *msg.DefRef `json:"defs_ref"`
	Defs    *struct {
		Doc    json.RawMessage `json:"doc"`
		SHA256 string          `json:"sha256"`
	} `json:"defs"`
	Subscribe  string              `json:"subscribe"`
	Msg        []json.RawMessage   `json:"msg"`
	Expect     *[]string           `json:"expect"`
	Stack      *[]string           `json:"stack"`
	Active     *string             `json:"active"`
	Owners     map[string]*string  `json:"owners"`
	Refcounts  map[string]int      `json:"refcounts"`
	TextClient *bool               `json:"text_client"`
	Panes      map[string][]string `json:"panes"`
}

func runV2Model(_ string, raw []byte, rep *Report) {
	var f struct {
		Scenarios []struct {
			Name     string
			Surfaces []string
			Steps    []v2Step
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	sch := schema.Default()
	now := time.Unix(1700000000, 0)
	for _, sc := range f.Scenarios {
		m := session.NewModelV2()
		m.SetSurfaces(sc.Surfaces, nil)
		for i, st := range sc.Steps {
			name := fmt.Sprintf("%s step %d", sc.Name, i)
			var got []string
			var problems []string
			switch {
			case st.DefsRef != nil:
				got = m.OnServerDef(*st.DefsRef)
			case st.Defs != nil:
				docBytes, err := orderedCompact(st.Defs.Doc)
				if err != nil {
					rep.Fail(name, "doc: %v", err)
					continue
				}
				if errs := sch.ValidateJSON("v2/definition.json", docBytes); len(errs) > 0 && !strings.Contains(sc.Name, "reject") && st.Expect != nil && !hasReject(*st.Expect) {
					problems = append(problems, "definition schema: "+errs[0].Error())
				}
				got, _ = m.OnDefs(docBytes, st.Defs.SHA256)
			case st.Subscribe != "":
				m.AddExplicit([]msg.SubSpec{{Pkg: st.Subscribe}})
			case len(st.Msg) == 2:
				var pkg string
				_ = json.Unmarshal(st.Msg[0], &pkg)
				body := st.Msg[1]
				if file := schema.V2Schema(pkg); file != "" {
					if errs := sch.ValidateJSON(file, body); len(errs) > 0 {
						problems = append(problems, pkg+" schema: "+errs[0].Error())
					}
				}
				v, err := msg.DecodeV2(pkg, body, func(p string) bool {
					d := m.Definition()
					return d != nil && d.HasPackage(p)
				})
				if err != nil {
					rep.Fail(name, "decode %s: %v", pkg, err)
					continue
				}
				switch x := v.(type) {
				case *msg.Scope:
					got = m.OnScope(x)
				case *msg.ContextV2:
					got = m.OnContext(x, now)
				case *msg.Layout:
					got = m.OnLayout(x)
				case *msg.DataV2:
					got, _ = m.OnData(pkg, x, now)
				default:
					// a package the definition does not declare (the reference model ignores it)
					got = []string{session.ActIgnoreUnkPkg}
					if m.Definition() == nil {
						got = []string{session.ActIgnoreNoDefs}
					}
				}
			default:
				rep.Fail(name, "unknown step")
				continue
			}
			if st.Expect != nil && !equalStrings(got, *st.Expect) {
				problems = append(problems, fmt.Sprintf("actions %v != %v", got, *st.Expect))
			}
			if st.Stack != nil && !equalStrings(m.StackKeys(), *st.Stack) {
				problems = append(problems, fmt.Sprintf("stack %v != %v", m.StackKeys(), *st.Stack))
			}
			if st.Active != nil {
				a := m.ActiveLayout()
				if a == "" {
					a = "none"
				}
				if a != *st.Active {
					problems = append(problems, fmt.Sprintf("active %q != %q", a, *st.Active))
				}
			}
			if st.Owners != nil {
				have := map[string]*string{}
				for s, o := range m.Owners() {
					if o == nil {
						have[s] = nil
					} else {
						v := o.ID + "@" + strconv.Itoa(o.EpochOrOne())
						have[s] = &v
					}
				}
				if !reflect.DeepEqual(have, st.Owners) {
					b1, _ := json.Marshal(have)
					b2, _ := json.Marshal(st.Owners)
					problems = append(problems, fmt.Sprintf("owners %s != %s", b1, b2))
				}
			}
			if st.Refcounts != nil && !reflect.DeepEqual(m.Refcounts(), st.Refcounts) {
				problems = append(problems, fmt.Sprintf("refcounts %v != %v", m.Refcounts(), st.Refcounts))
			}
			if st.Panes != nil && !reflect.DeepEqual(m.Panes(), st.Panes) {
				problems = append(problems, fmt.Sprintf("panes %v != %v", m.Panes(), st.Panes))
			}
			if st.TextClient != nil && m.TextClient() != *st.TextClient {
				problems = append(problems, fmt.Sprintf("text_client %v != %v", m.TextClient(), *st.TextClient))
			}
			rep.Check(name, len(problems) == 0, "%s", strings.Join(problems, "; "))
		}
	}
}

func hasReject(a []string) bool {
	for _, s := range a {
		if strings.HasPrefix(s, "reject_defs") {
			return true
		}
	}
	return false
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

var _ = bytes.Equal

func runV2Levels(_ string, raw []byte, rep *Report) {
	var f struct {
		Scenarios []struct {
			Name         string
			ContextLevel *int `json:"context_level"`
			ClientCap    *int `json:"client_cap"`
			Expect       int
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	for _, sc := range f.Scenarios {
		a, b := 0, 0
		if sc.ContextLevel != nil {
			a = *sc.ContextLevel
		}
		if sc.ClientCap != nil {
			b = *sc.ClientCap
		}
		got := session.EffectiveLevel(a, b)
		rep.Check(sc.Name, got == sc.Expect, "%d != %d", got, sc.Expect)
	}
}
