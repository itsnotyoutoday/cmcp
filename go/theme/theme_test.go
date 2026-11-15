package theme

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReferenceThemesParse(t *testing.T) {
	files, _ := filepath.Glob("../../examples/themes/*.json")
	if len(files) != 7 {
		t.Fatalf("%d reference themes", len(files))
	}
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
	files, _ := filepath.Glob("../../examples/themes/*.json")
	for _, f := range files {
		want, _ := os.ReadFile(f)
		got, err := os.ReadFile(filepath.Join("builtin", filepath.Base(f)))
		if err != nil || string(got) != string(want) {
			t.Errorf("builtin/%s is stale: run `go run ./cmd/genstd` in go/", filepath.Base(f))
		}
	}
	if len(BuiltinIDs()) != 7 || Builtin("tng") == nil || Builtin("plain") != nil {
		t.Errorf("%v", BuiltinIDs())
	}
	if id, src := Resolve("klingon", map[string]string{"klingon": PackInvalid}, BuiltinSet()); id != "klingon" || src != SourceBuiltin {
		t.Error(id, src)
	}
	if id, src := Resolve("andorian", nil, BuiltinSet()); id != "plain" || src != SourcePlain {
		t.Error(id, src)
	}
}
