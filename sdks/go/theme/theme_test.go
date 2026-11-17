package theme

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReferenceThemesParse(t *testing.T) {
	files, _ := filepath.Glob("../../../examples/themes/*.json")
	files = filterThemeFiles(files)
	for _, f := range files {
		raw, _ := os.ReadFile(f)
		p, err := Parse(raw)
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		if p.ID == "" || len(p.Pal["normal"]) != 8 || !p.HasSet("red") {
			t.Errorf("%s: %+v", f, p.ID)
		}
		a := p.CellContentArea(80, 24)
		if a[2] <= 0 || a[3] <= 0 {
			t.Errorf("%s: area %v", f, a)
		}
	}
}

func TestTemplateEdgeCases(t *testing.T) {
	vars := map[string]any{"hull": 99.5, "sd": 41153.74, "mode": "sensors", "core": 2.5, "ship": nil}
	cases := map[string]string{
		"{hull|%d}":       "100",
		"{core|%d}":       "3",
		"{sd|%.1f}":       "41153.7",
		"{mode|upper}":    "SENSORS",
		"{ship}":          "-",
		"{lock}":          "-",
		"100% {hull|%d}%": "100% 100%",
		"{sd|%.0f}":       "41154",
	}
	for in, want := range cases {
		got, err := Render(in, vars)
		if err != nil || got != want {
			t.Errorf("%q = %q (%v), want %q", in, got, err, want)
		}
	}
	if _, err := Render("{bogus}", vars); err == nil {
		t.Error("unknown variable accepted")
	}
	if checkTemplate("{hull|%zz}") == nil || checkTemplate("{nope}") == nil {
		t.Error("checkTemplate accepts junk")
	}
}

func TestRecolourMath(t *testing.T) {
	if s, ms := Recolour("red", false, true, false, 800); s != "red" || ms != 2000 {
		t.Error(s, ms)
	}
	if s, ms := Recolour("yellow", false, false, false, 800); s != "normal" || ms != 800 {
		t.Errorf("yellow without a yellow set: %s %d", s, ms)
	}
	if _, ms := Recolour("red", true, true, true, 800); ms != 0 {
		t.Error("reduced motion must be instant")
	}
}

func TestBuiltinThemesAreTheReferencePacks(t *testing.T) {
	for _, id := range []string{"tng", "soft", "ops", "klingon", "romulan", "tos", "ferengi"} {
		want, _ := os.ReadFile("../../../examples/themes/" + id + ".json")
		got, err := os.ReadFile(filepath.Join("builtin", id+".json"))
		if err != nil || string(got) != string(want) {
			t.Errorf("builtin/%s.json is stale: run `go run ./cmd/genstd` in go/", id)
		}
	}
	if len(BuiltinIDs()) != 7 || Builtin("tng") == nil || Builtin("plain") != nil {
		t.Errorf("%v", BuiltinIDs())
	}
	bv := BuiltinVersions()
	if id, src := Resolve("klingon", ClassGPU, map[string]PackState{"klingon": {Status: PackInvalid, Version: "2.0.0", Parts: []string{ClassGPU}}}, bv, false); id != "klingon" || src != SourceBuiltin {
		t.Error(id, src)
	}
	if id, src := Resolve("andorian", ClassGPU, nil, bv, false); id != "plain" || src != SourcePlain {
		t.Error(id, src)
	}
}

// filterThemeFiles keeps the combined, gpu and cell files of every theme (not index.json or hosting.json).
func filterThemeFiles(files []string) []string {
	var out []string
	for _, f := range files {
		b := filepath.Base(f)
		if b == "index.json" || b == "hosting.json" {
			continue
		}
		out = append(out, f)
	}
	return out
}

func TestAllShippedThemeFilesParseAndAuthorWell(t *testing.T) {
	files, _ := filepath.Glob("../../../examples/themes/*.json")
	n := 0
	for _, f := range filterThemeFiles(files) {
		raw, _ := os.ReadFile(f)
		p, err := Parse(raw)
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		n++
		if probs := p.AuthoringProblems(); len(probs) > 0 {
			t.Errorf("%s: %v", f, probs)
		}
		switch {
		case strings.HasSuffix(f, ".cell.json"):
			if p.Form != FormCell || !p.Serves(ClassCell) || p.Serves(ClassGPU) {
				t.Errorf("%s: form %s parts %v", f, p.Form, p.Parts)
			}
		case strings.HasSuffix(f, ".gpu.json"):
			if p.Form != FormGPU || !p.Serves(ClassGPU) || p.Serves(ClassCell) {
				t.Errorf("%s: form %s parts %v", f, p.Form, p.Parts)
			}
		default:
			if !p.Serves(ClassGPU) || !p.Serves(ClassCell) {
				t.Errorf("%s: combined file lacks a part: %v", f, p.Parts)
			}
		}
	}
	if n != 30 {
		t.Errorf("%d theme files parsed, want 30", n)
	}
}

func TestVersionOverrideAndForce(t *testing.T) {
	bv := map[string]string{"klingon": "1.0.0"}
	packs := map[string]PackState{"klingon": {Status: PackOK, Version: "1.0.1", Parts: []string{ClassGPU, ClassCell}}}
	if _, src := Resolve("klingon", ClassCell, packs, bv, false); src != SourcePack {
		t.Error("1.0.1 must override 1.0.0")
	}
	packs["klingon"] = PackState{Status: PackOK, Version: "1.0.0", Parts: []string{ClassGPU}}
	if _, src := Resolve("klingon", ClassCell, packs, bv, false); src != SourceBuiltin {
		t.Error("a pack without the cell part is not selectable")
	}
	if _, src := Resolve("klingon", ClassGPU, packs, bv, true); src != SourcePack {
		t.Error("dev_force_theme_download prefers the pack")
	}
	if SemverCmp("1.10.0", "1.9.0") != 1 || SemverCmp("1.0.1-rc.1", "1.0.1") != -1 || SemverCmp("1.0.0-alpha.2", "1.0.0-alpha.10") != -1 {
		t.Error("semver")
	}
}
