package msg

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsnotyoutoday/cmcp/sdks/go/schema"
)

type example struct {
	Package string          `json:"package"`
	Payload json.RawMessage `json:"payload"`
}

func loadIndex(t *testing.T) map[string]string {
	raw, err := schema.File("index.json")
	if err != nil {
		t.Fatal(err)
	}
	var idx struct {
		Packages map[string]struct{ Schema string } `json:"packages"`
	}
	if err := json.Unmarshal(raw, &idx); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for k, v := range idx.Packages {
		out[k] = v.Schema
	}
	return out
}

// subset reports whether every member of got appears with an equal value in want (typed structs
// drop unknown fields, so the round trip must be a subset of the original).
func subset(got, want any) bool {
	switch g := got.(type) {
	case map[string]any:
		w, ok := want.(map[string]any)
		if !ok {
			return false
		}
		for k, v := range g {
			if !subset(v, w[k]) {
				return false
			}
		}
		return true
	case []any:
		w, ok := want.([]any)
		if !ok || len(g) != len(w) {
			return false
		}
		for i := range g {
			if !subset(g[i], w[i]) {
				return false
			}
		}
		return true
	}
	a, _ := json.Marshal(got)
	b, _ := json.Marshal(want)
	return string(a) == string(b)
}

// Every example message validates against its schema, decodes into its typed struct, and the typed
// struct re-encodes to JSON that still validates and loses nothing it knows about.
func TestExamplesMatchSchemasAndTypes(t *testing.T) {
	idx := loadIndex(t)
	files, _ := filepath.Glob("../../../examples/messages/*.json")
	if len(files) < 30 {
		t.Fatalf("only %d examples", len(files))
	}
	for _, f := range files {
		raw, _ := os.ReadFile(f)
		var ex example
		if err := json.Unmarshal(raw, &ex); err != nil {
			t.Fatal(err)
		}
		sch, ok := idx[ex.Package]
		if !ok {
			t.Errorf("%s: package %s not in index", f, ex.Package)
			continue
		}
		if errs := schema.Default().ValidateJSON(sch, ex.Payload); len(errs) > 0 {
			t.Errorf("%s: schema: %v", filepath.Base(f), errs[0])
			continue
		}
		v, err := Decode(ex.Package, ex.Payload)
		if err != nil {
			t.Errorf("%s: decode: %v", filepath.Base(f), err)
			continue
		}
		if v == nil {
			continue // a package with no typed struct (state documents are generic)
		}
		if _, isData := v.(*Data); isData {
			continue
		}
		again, _ := json.Marshal(v)
		if errs := schema.Default().ValidateJSON(sch, again); len(errs) > 0 {
			t.Errorf("%s: re-encoded: %v\n%s", filepath.Base(f), errs[0], again)
		}
		var a, b any
		_ = json.Unmarshal(again, &a)
		_ = json.Unmarshal(ex.Payload, &b)
		if !subset(a, b) {
			t.Errorf("%s: typed round trip changed values:\n got  %s\n want %s", filepath.Base(f), again, ex.Payload)
		}
	}
}

func TestDataEnvelopeForAllNamespaces(t *testing.T) {
	for _, p := range []string{"Space.Power", "Ship.Orders", "Crew.Roster", "Comms.Hails", "Mission.Objectives"} {
		if !IsData(p) {
			t.Errorf("%s not data", p)
		}
	}
	for _, p := range []string{"Space.Scan.Report", "Cobra.Event", "Sound.Play", "Core.Ping", "Space"} {
		if IsData(p) {
			t.Errorf("%s is data", p)
		}
	}
}

func TestDecodeUnknownAndMalformed(t *testing.T) {
	if v, err := Decode("Xp.Future", json.RawMessage(`{}`)); v != nil || err != nil {
		t.Errorf("unknown package: %v %v", v, err)
	}
	bad := map[string]string{
		PkgHello:     `{"proto":1}`,
		PkgCmd:       `{"id":0,"cmd":"a.b"}`,
		PkgCmd + "2": ``,
		PkgConsole:   `{"rev":0,"ship":{"id":"s","epoch":1},"console":null}`,
		PkgContext:   `{"rev":1,"ship":{"id":"s","epoch":1},"op":"push"}`,
		PkgSoundPlay: `{"volume":2,"event":"x"}`,
	}
	for pkg, body := range bad {
		pkg = strings.TrimSuffix(pkg, "2")
		if _, err := Decode(pkg, json.RawMessage(body)); err == nil {
			t.Errorf("%s %s accepted", pkg, body)
		}
	}
	// unknown fields are ignored (spec 11.1)
	if _, err := Decode(PkgBye, json.RawMessage(`{"reason":"disabled","future":[1,2,3]}`)); err != nil {
		t.Errorf("unknown field rejected: %v", err)
	}
	// wrong JSON type of a known field
	if _, err := Decode(PkgBye, json.RawMessage(`{"reason":5}`)); err == nil {
		t.Error("type mismatch accepted")
	}
}

func TestContextPriorities(t *testing.T) {
	want := map[string]int{"console": 100, "event": 80, "away": 60, "room": 50, "dock": 40}
	for k, p := range want {
		if got := (ContextEntry{Kind: k}).DefaultPriority(); got != p {
			t.Errorf("%s: %d", k, got)
		}
	}
	x := 7
	if (ContextEntry{Kind: "room", Priority: &x}).DefaultPriority() != 7 {
		t.Error("explicit priority")
	}
}

func FuzzDecode(f *testing.F) {
	files, _ := filepath.Glob("../../../examples/messages/*.json")
	for _, fl := range files {
		raw, _ := os.ReadFile(fl)
		var ex example
		if json.Unmarshal(raw, &ex) == nil {
			f.Add(ex.Package, []byte(ex.Payload))
		}
	}
	f.Fuzz(func(t *testing.T, pkg string, payload []byte) {
		if !json.Valid(payload) {
			return
		}
		v, err := Decode(pkg, payload)
		if err == nil && v != nil {
			if _, err := json.Marshal(v); err != nil {
				t.Fatalf("decoded value does not re-encode: %v", err)
			}
		}
	})
}
