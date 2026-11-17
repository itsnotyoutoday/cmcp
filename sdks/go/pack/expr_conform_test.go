package pack

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/itsnotyoutoday/cmcp/sdks/go/data"
)

func TestExprVectors(t *testing.T) {
	raw, err := os.ReadFile("../../../conformance/expr.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Vectors []struct {
			Name   string
			Expr   string
			Data   map[string]any
			Scopes map[string]any
			Value  any
			Error  any
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	for _, v := range f.Vectors {
		e, err := ParseExpr(v.Expr)
		if v.Error != nil {
			if err == nil {
				t.Errorf("%s: expected parse error for %q", v.Name, v.Expr)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", v.Name, err)
			continue
		}
		env := &Env{Docs: v.Data, UI: asMap(v.Scopes["ui"]), Row: v.Scopes["row"], Value: v.Scopes["value"], Index: v.Scopes["index"], Ctx: v.Scopes["ctx"]}
		got := e.Eval(env)
		if fl, ok := got.(float64); ok && math.IsNaN(fl) {
			t.Errorf("%s: NaN", v.Name)
		}
		if !data.Equal(got, v.Value) {
			t.Errorf("%s: %q = %#v, want %#v", v.Name, v.Expr, got, v.Value)
		}
	}
}

func asMap(v any) map[string]any { m, _ := v.(map[string]any); return m }

func TestExprLimits(t *testing.T) {
	long := ""
	for i := 0; i < 600; i++ {
		long += "1+"
	}
	if _, err := ParseExpr(long + "1"); err == nil {
		t.Error("expression over 512 chars accepted")
	}
	deep := ""
	for i := 0; i < 20; i++ {
		deep += "("
	}
	deep += "1"
	for i := 0; i < 20; i++ {
		deep += ")"
	}
	if _, err := ParseExpr(deep); err == nil {
		t.Error("depth 20 accepted")
	}
	b := 3
	env := &Env{Budget: &b}
	e := MustParseExpr("1+2+3+4+5")
	if e.Eval(env) != nil || !env.Exhausted {
		t.Error("budget not enforced")
	}
}
