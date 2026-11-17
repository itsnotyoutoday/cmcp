package schema

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestEmbeddedSchemasMatchRepository(t *testing.T) {
	for _, n := range FileNames() {
		want, err := os.ReadFile(filepath.Join("..", "..", "..", "schemas", n))
		if err != nil {
			t.Fatalf("%s: %v (run schema/sync.sh)", n, err)
		}
		got, _ := File(n)
		if !bytes.Equal(got, want) {
			t.Errorf("%s drifted from ../../../schemas: run go/schema/sync.sh", n)
		}
	}
	for _, n := range FileNamesV2() {
		want, err := os.ReadFile(filepath.Join("..", "..", "..", "schemas", n))
		if err != nil {
			t.Fatalf("%s: %v (run schema/sync.sh)", n, err)
		}
		got, _ := File(n)
		if !bytes.Equal(got, want) {
			t.Errorf("%s drifted from ../../../schemas: run go/schema/sync.sh", n)
		}
	}
	v2, _ := filepath.Glob(filepath.Join("..", "..", "..", "schemas", "v2", "*.json"))
	if len(v2) != len(FileNamesV2()) {
		t.Errorf("schemas/v2 has %d files, embedded %d: run go/schema/sync.sh", len(v2), len(FileNamesV2()))
	}
	ents, _ := filepath.Glob(filepath.Join("..", "..", "..", "schemas", "*.json"))
	if len(ents) != len(FileNames()) {
		t.Errorf("schemas/ has %d files, embedded %d: run go/schema/sync.sh", len(ents), len(FileNames()))
	}
}

func TestExamplesValidate(t *testing.T) {
	s := Default()
	files, _ := filepath.Glob(filepath.Join("..", "..", "..", "examples", "recipes", "*.json"))
	if len(files) == 0 {
		t.Fatal("no recipes found")
	}
	for _, f := range files {
		raw, _ := os.ReadFile(f)
		if errs := s.ValidateJSON("sound-recipe.json", raw); len(errs) > 0 {
			t.Errorf("%s: %v", f, errs[0])
		}
	}
}

func TestRejects(t *testing.T) {
	s := Default()
	if errs := s.ValidateJSON("cobra.bye.json", []byte(`{"reason":"nope"}`)); len(errs) == 0 {
		t.Error("bad enum accepted")
	}
	if errs := s.ValidateJSON("cobra.bye.json", []byte(`{"reason":"disabled"}`)); len(errs) != 0 {
		t.Errorf("good bye rejected: %v", errs)
	}
	if errs := s.ValidateJSON("cobra.bye.json", []byte(`{}`)); len(errs) == 0 {
		t.Error("missing required accepted")
	}
}
