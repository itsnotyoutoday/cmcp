package main

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"regexp"
	"strconv"
	"testing"

	"github.com/itsnotyoutoday/cmcp/sdks/go/svgconv"
)

// The numbers -check prints are those of tools/sprite_metrics: running the check on the reference
// sprite must meet conformance/sprite-parity.json (coverage +-0.03, bbox edges +-6 px).
func TestCheckMatchesSpriteParity(t *testing.T) {
	raw, err := os.ReadFile("../../../../conformance/sprite-parity.json")
	if err != nil {
		t.Fatal(err)
	}
	var par struct {
		Sprite string
		Tokens map[string]string
		Views  []struct {
			View     string
			W, H     int
			Coverage float64
			Bbox     [4]int
		}
	}
	if err := json.Unmarshal(raw, &par); err != nil {
		t.Fatal(err)
	}
	sp, err := os.ReadFile("../../../../" + par.Sprite)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Views map[string]json.RawMessage
	}
	json.Unmarshal(sp, &doc)
	var bodies []svgconv.Body
	for _, v := range par.Views {
		var b struct {
			ViewBox [4]float64
			Zones   []struct{ ID string }
			Glows   []struct{ ID string }
		}
		json.Unmarshal(doc.Views[v.View], &b)
		body := svgconv.Body{Name: v.View, JSON: doc.Views[v.View], ViewBox: b.ViewBox}
		for _, z := range b.Zones {
			body.Zones = append(body.Zones, z.ID)
		}
		for _, g := range b.Glows {
			body.Glows = append(body.Glows, g.ID)
		}
		bodies = append(bodies, body)
	}
	var out bytes.Buffer
	if !checkBodies(bodies, par.Tokens, &out) {
		t.Fatalf("check failed on the reference sprite:\n%s", out.String())
	}
	re := regexp.MustCompile(`view (\w+): (\d+)x(\d+) px, coverage ([0-9.]+), bbox \[(\d+) (\d+) (\d+) (\d+)\]`)
	got := map[string][]string{}
	for _, m := range re.FindAllStringSubmatch(out.String(), -1) {
		got[m[1]] = m[2:]
	}
	for _, v := range par.Views {
		g, ok := got[v.View]
		if !ok {
			t.Fatalf("no metrics for %s in:\n%s", v.View, out.String())
		}
		w, _ := strconv.Atoi(g[0])
		h, _ := strconv.Atoi(g[1])
		cov, _ := strconv.ParseFloat(g[2], 64)
		if w != v.W || h != v.H {
			t.Errorf("%s: size %dx%d, want %dx%d", v.View, w, h, v.W, v.H)
		}
		if math.Abs(cov-v.Coverage) > 0.03 {
			t.Errorf("%s: coverage %.4f vs %.4f", v.View, cov, v.Coverage)
		}
		for i := 0; i < 4; i++ {
			e, _ := strconv.Atoi(g[3+i])
			if d := e - v.Bbox[i]; d > 6 || d < -6 {
				t.Errorf("%s: bbox edge %d is %d, want %d +-6", v.View, i, e, v.Bbox[i])
			}
		}
	}
}
