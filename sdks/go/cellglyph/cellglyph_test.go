package cellglyph

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestLibraryMatchesConformance(t *testing.T) {
	raw, err := os.ReadFile("../../../conformance/cell-glyphs.json")
	if err != nil {
		t.Fatal(err)
	}
	var f Library
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(&f, Lib()) {
		t.Fatal("cellglyph/glyphs.json drifted from conformance/cell-glyphs.json: copy the library keys again")
	}
}

func TestMirrorsAndEdges(t *testing.T) {
	l := Lib()
	tr, _ := l.CornerPattern("round", "tr")
	if tr[0] != "──╮" || tr[1] != "  │" {
		t.Errorf("%q", tr)
	}
	if _, err := l.CornerPattern("nope", "tl"); err == nil {
		t.Error("unknown style")
	}
	row, _ := l.EdgeRow("zigzag", "top", 5)
	if row != "◥◤◥◤◥" {
		t.Errorf("%q", row)
	}
	if e := l.ElbowGrid("tl", 12, 7, 2, 4, 3, 1); len(e) != 7 || len([]rune(e[0])) != 12 {
		t.Error("elbow size")
	}
}
