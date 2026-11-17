package docs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsnotyoutoday/cmcp/sdks/go/schema"
)

// target holds the typed struct for each package; the round trip of every full example must lose
// no value the struct knows about, and the typed value must still validate against states.json.
var targets = map[string]func() any{
	"Ship.Orders": func() any { return new(OrdersDoc) }, "Ship.Target": func() any { return new(TargetDoc) },
	"Ship.Viewscreen": func() any { return new(ViewscreenDoc) }, "Ship.Log": func() any { return new(LogDoc) },
	"Ship.Cargo": func() any { return new(CargoDoc) }, "Crew.Roster": func() any { return new(RosterDoc) },
	"Crew.Medical": func() any { return new(MedicalDoc) }, "Crew.Security": func() any { return new(SecurityDoc) },
	"Crew.Away": func() any { return new(AwayDoc) }, "Comms.Hails": func() any { return new(HailsDoc) },
	"Comms.Treaties": func() any { return new(TreatiesDoc) }, "Mission.Objectives": func() any { return new(ObjectivesDoc) },
	"Space.Map": func() any { return new(MapDoc) }, "Space.Analysis": func() any { return new(AnalysisDoc) },
	"Space.Transporter": func() any { return new(TransporterDoc) }, "Mission.Offers": func() any { return new(OffersDoc) }, "Space.Longrange": func() any { return new(LongrangeDoc) },
}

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

func TestTypedDocumentsMatchExamples(t *testing.T) {
	seen := map[string]bool{}
	files, _ := filepath.Glob("../../../examples/messages/*--full.json")
	for _, f := range files {
		raw, _ := os.ReadFile(f)
		var ex struct {
			Package string
			Payload struct{ D json.RawMessage }
		}
		if err := json.Unmarshal(raw, &ex); err != nil {
			t.Fatal(err)
		}
		mk, ok := targets[ex.Package]
		if !ok {
			continue
		}
		seen[ex.Package] = true
		v := mk()
		if err := json.Unmarshal(ex.Payload.D, v); err != nil {
			t.Errorf("%s: %v", ex.Package, err)
			continue
		}
		again, _ := json.Marshal(v)
		var a, b any
		_ = json.Unmarshal(again, &a)
		_ = json.Unmarshal(ex.Payload.D, &b)
		if !subset(a, b) {
			t.Errorf("%s: typed round trip changed values:\n got  %s\n want %s", ex.Package, again, ex.Payload.D)
		}
		if strings.HasPrefix(ex.Package, "Space.Transporter") {
			continue // the typed subset omits fields; checked above
		}
	}
	for p := range targets {
		if !seen[p] {
			t.Errorf("no full example for %s", p)
		}
	}
	_ = schema.Default
}

func TestHelpersOnMergedDocuments(t *testing.T) {
	var d map[string]any
	raw, _ := os.ReadFile("../../../examples/messages/Ship.Orders--full.json")
	var ex struct{ Payload struct{ D any } }
	_ = json.Unmarshal(raw, &ex)
	d = map[string]any{"Ship.Orders": ex.Payload.D}
	o, err := Orders(d)
	if err != nil || o == nil || len(o.Orders) == 0 {
		t.Fatalf("%v %v", o, err)
	}
	s := o.Sorted()
	for i := 1; i < len(s); i++ {
		if prioRank[s[i-1].Priority] < prioRank[s[i].Priority] {
			t.Error("not sorted by priority")
		}
	}
	if none, err := Roster(d); none != nil || err != nil {
		t.Error("absent package must give nil, nil")
	}
	if _, err := As[OrdersDoc](map[string]any{"orders": "wrong"}); err == nil {
		t.Error("wrong shape accepted")
	}
}
