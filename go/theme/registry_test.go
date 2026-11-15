package theme

import "testing"

func TestRegistryVersionOverride(t *testing.T) {
	r := NewRegistry(ClassCell)
	r.SetBuiltin(map[string]string{"frontier": "1.0.0"})
	r.NoteVerified("frontier", "1.0.0", []string{ClassCell})
	if id, src := r.Resolve("frontier"); id != "frontier" || src != SourceBuiltin {
		t.Fatal(id, src)
	}
	r.SetForce(true)
	if _, src := r.Resolve("frontier"); src != SourcePack {
		t.Fatal(src)
	}
	r.SetForce(false)
	r.NoteVerified("frontier", "1.0.1", []string{ClassCell})
	if _, src := r.Resolve("frontier"); src != SourcePack {
		t.Fatal(src)
	}
	r.NoteVerified("klingon", "2.0.0", []string{ClassGPU}) // no cell part, not embedded
	if id, src := r.Resolve("klingon"); id != "plain" || src != SourcePlain {
		t.Fatal(id, src)
	}
}
