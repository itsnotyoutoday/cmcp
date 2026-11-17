package audio

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func read(t *testing.T, rel string) []byte {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", rel))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSoundResolutionVectors(t *testing.T) {
	var f struct {
		Vectors []struct {
			Name       string
			Event      string
			Era, Pack  string
			LocalFiles []string `json:"local_files"`
			Params     map[string]any
			Caps       Caps
			Expect     []json.RawMessage
		}
		EraSelection []struct {
			Name        string
			PlayerEra   string `json:"player_era"`
			ThemeMode   string `json:"theme_mode"`
			ShipTheme   string `json:"ship_theme"`
			PlayerTheme string `json:"player_theme"`
			Expect      string
		} `json:"era_selection"`
	}
	if err := json.Unmarshal(read(t, "conformance/sound-resolution.json"), &f); err != nil {
		t.Fatal(err)
	}
	for _, v := range f.Vectors {
		var era *EraMap
		if v.Era != "" {
			era, _ = ParseEraMap(read(t, "examples/era-maps/"+v.Era+".json"))
		}
		var pk *Pack
		if v.Pack != "" {
			var err error
			if pk, err = ParsePack(read(t, "examples/packs/"+v.Pack+"/sound-pack.json")); err != nil {
				t.Fatal(err)
			}
		}
		local := map[string]bool{}
		for _, l := range v.LocalFiles {
			local[l] = true
		}
		got := Resolve(v.Event, v.Params, era, local, pk, v.Caps)
		var kind string
		_ = json.Unmarshal(v.Expect[0], &kind)
		if string(got.Kind) != kind {
			t.Errorf("%s: kind %s want %s", v.Name, got.Kind, kind)
			continue
		}
		switch got.Kind {
		case Local, FromPack, Recipe:
			var name string
			_ = json.Unmarshal(v.Expect[1], &name)
			if got.Name != name {
				t.Errorf("%s: name %s want %s", v.Name, got.Name, name)
			}
		case Staged:
			var stages [][]string
			_ = json.Unmarshal(v.Expect[1], &stages)
			if len(stages) != len(got.Stages) {
				t.Errorf("%s: stages %d", v.Name, len(got.Stages))
				continue
			}
			for i, s := range stages {
				if string(got.Stages[i].Kind) != s[0] || got.Stages[i].Name != s[1] {
					t.Errorf("%s: stage %d = %v want %v", v.Name, i, got.Stages[i], s)
				}
			}
		}
	}
	idx, _ := ParseEraIndex(read(t, "examples/era-maps/index.json"))
	for _, v := range f.EraSelection {
		if got := SelectEra(v.PlayerEra, v.ThemeMode, v.ShipTheme, v.PlayerTheme, *idx); got != v.Expect {
			t.Errorf("era %s: %s want %s", v.Name, got, v.Expect)
		}
	}
}

func TestRecipeVectors(t *testing.T) {
	var f struct {
		Vectors []struct {
			Name   string
			Value  json.RawMessage
			Params map[string]any
			Expect float64
		}
		RecipeCases []struct {
			Name   string
			Recipe string
			Voice  int
			Path   []string
			Params map[string]any
			Expect float64
		} `json:"recipe_cases"`
		VaryCases []struct {
			Name   string
			Seed   uint32
			Vary   Vary
			Expect Variation2
		} `json:"vary_cases"`
	}
	if err := json.Unmarshal(read(t, "conformance/recipe-params.json"), &f); err != nil {
		t.Fatal(err)
	}
	for _, v := range f.Vectors {
		var val Value
		if err := json.Unmarshal(v.Value, &val); err != nil {
			t.Errorf("%s: %v", v.Name, err)
			continue
		}
		if got := val.Resolve(v.Params); math.Abs(got-v.Expect) > 1e-9 {
			t.Errorf("%s: %v want %v", v.Name, got, v.Expect)
		}
	}
	for _, c := range f.RecipeCases {
		raw := read(t, "examples/recipes/"+c.Recipe+".json")
		var doc map[string]any
		_ = json.Unmarshal(raw, &doc)
		node := doc["voices"].([]any)[c.Voice]
		for _, p := range c.Path {
			node = node.(map[string]any)[p]
		}
		b, _ := json.Marshal(node)
		var val Value
		if err := json.Unmarshal(b, &val); err != nil {
			t.Fatal(err)
		}
		if got := val.Resolve(c.Params); math.Abs(got-c.Expect) > 1e-9 {
			t.Errorf("%s: %v want %v", c.Name, got, c.Expect)
		}
	}
	for _, c := range f.VaryCases {
		got := DrawVary(c.Vary, c.Seed)
		if math.Abs(got.PitchCents-c.Expect.PitchCents) > 1e-6 || math.Abs(got.TimePct-c.Expect.TimePct) > 1e-6 || math.Abs(got.GainDB-c.Expect.GainDB) > 1e-6 {
			t.Errorf("%s: %+v want %+v", c.Name, got, c.Expect)
		}
	}
}

type Variation2 struct {
	PitchCents float64 `json:"pitch_cents"`
	TimePct    float64 `json:"time_pct"`
	GainDB     float64 `json:"gain_db"`
}

func TestExampleRecipesParse(t *testing.T) {
	files, _ := filepath.Glob("../../../examples/recipes/*.json")
	if len(files) == 0 {
		t.Fatal("no recipes")
	}
	for _, f := range files {
		raw, _ := os.ReadFile(f)
		if _, err := ParseRecipe(raw); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
}

func TestHostileRecipes(t *testing.T) {
	good := `{"format":1,"id":"x","duration":1,"voices":[{"type":"osc","wave":"sine","freq":{"start":440},"amp":{"peak":0.5,"a":0.01,"d":0.1,"r":0.1}}]}`
	if _, err := ParseRecipe([]byte(good)); err != nil {
		t.Fatalf("good recipe rejected: %v", err)
	}
	bads := map[string]string{
		"freq too high": `{"format":1,"id":"x","duration":1,"voices":[{"type":"osc","wave":"sine","freq":{"start":90000},"amp":{"peak":0.5}}]}`,
		"gain over 1":   `{"format":1,"id":"x","duration":1,"voices":[{"type":"osc","wave":"sine","freq":{"start":440},"amp":{"peak":3}}]}`,
		"duration 60":   `{"format":1,"id":"x","duration":60,"voices":[{"type":"osc","wave":"sine","freq":{"start":440},"amp":{"peak":0.5}}]}`,
		"adsr > dur":    `{"format":1,"id":"x","duration":1,"voices":[{"type":"osc","wave":"sine","freq":{"start":440},"amp":{"peak":0.5,"a":5}}]}`,
		"no voices":     `{"format":1,"id":"x","duration":1,"voices":[]}`,
	}
	for n, b := range bads {
		if _, err := ParseRecipe([]byte(b)); err == nil {
			t.Errorf("%s accepted", n)
		}
	}
	// 50 voices
	v := `{"type":"osc","wave":"sine","freq":{"start":440},"amp":{"peak":0.1}}`
	big := `{"format":1,"id":"x","duration":1,"voices":[` + v
	for i := 0; i < 49; i++ {
		big += "," + v
	}
	big += "]}"
	if _, err := ParseRecipe([]byte(big)); err == nil {
		t.Error("50 voices accepted")
	}
}
