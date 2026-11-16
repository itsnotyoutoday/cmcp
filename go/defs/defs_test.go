package defs

import "testing"

const doc = `{"format":1,"id":"g","version":"1.2.3","scopes":{"a":{"owner":{"fixed":"x"}}},"context_types":{"a.t":{"scope":"a","presentation":["dock"]}}}`

func TestParse(t *testing.T) {
	d, err := Parse([]byte(doc), Hash([]byte(doc)))
	if err != nil || d.ID != "g" || d.ContextTypes["a.t"].DefaultPriority() != 50 || len(d.ContextTypes["a.t"].Surfaces()) != 2 {
		t.Fatalf("%v %+v", err, d)
	}
	cases := map[string]string{ReasonHash: Hash([]byte("x")), ReasonJSON: ""}
	if _, err := Parse([]byte(doc), cases[ReasonHash]); err == nil {
		t.Fatal("hash")
	} else if e, _ := IsError(err); e.Reason != ReasonHash {
		t.Fatal(e)
	}
	for body, want := range map[string]string{`{"id":"g"}`: ReasonJSON, `[1]`: ReasonJSON, `{"id":"g","format":2,"context_types":{}}`: ReasonFormat, `garbage`: ReasonJSON} {
		_, err := Parse([]byte(body), "")
		if e, ok := IsError(err); !ok || e.Reason != want {
			t.Errorf("%s: %v want %s", body, err, want)
		}
	}
	a, _ := Parse([]byte(doc), "")
	b, _ := Parse([]byte(`{"id":"g","version":"1.3.0","context_types":{}}`), "")
	c, _ := Parse([]byte(`{"id":"g","version":"2.0.0","context_types":{}}`), "")
	if Diff(a, b) != "minor" || Diff(a, c) != "major" || Diff(a, a) != "patch" {
		t.Fatal("diff")
	}
}
