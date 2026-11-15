package conform

import "testing"

func TestAllVectors(t *testing.T) {
	cases := Run("../../..")
	t.Log("\n" + Table(cases))
	for _, c := range cases {
		if !c.Pass {
			t.Errorf("%s: %s: %s", c.File, c.Name, c.Detail)
		}
	}
}
