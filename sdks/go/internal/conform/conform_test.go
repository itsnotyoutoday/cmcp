package conform

import (
	"os"
	"strings"
	"testing"
)

func TestAllVectors(t *testing.T) {
	cases := Run("../../../..")
	t.Log("\n" + Table(cases))
	for _, c := range cases {
		if !c.Pass {
			t.Errorf("%s: %s: %s", c.File, c.Name, c.Detail)
		}
	}
}

func TestAllVectorsV2(t *testing.T) {
	cases := RunV2("../../../..")
	t.Log("\n" + Table(cases))
	if len(cases) < 105 {
		t.Errorf("only %d v2 cases ran, want at least 105", len(cases))
	}
	for _, c := range cases {
		if !c.Pass {
			t.Errorf("%s: %s: %s", c.File, c.Name, c.Detail)
		}
	}
}

func TestSignatureVectorsAreReproducible(t *testing.T) {
	want, err := GenerateSignatures()
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("../../../../conformance/signatures.json")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(got)) != strings.TrimSpace(string(want)) {
		t.Fatal("conformance/signatures.json is stale: go run ./cmd/cmcp-conform -gen-signatures > ../../conformance/signatures.json")
	}
}
