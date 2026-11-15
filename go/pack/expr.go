package pack

// Expr is a parsed expression of the language of spec 6.8. Parsing happens once, at pack load.
type Expr struct {
	Src  string
	root enode
}

type enode struct{}

// Env is everything an expression can read.
type Env struct {
	// Docs are the merged data documents by package name (session.UI.Docs).
	Docs map[string]any
	// UI is the screen's UI state ($ui), written by `set` actions; keys without the "ui." prefix.
	UI map[string]any
	// Row, Value and Index are the locals $row, $value, $index of an event or a list row.
	Row, Value, Index any
	// Budget, when non-nil, is decremented per node evaluated; at zero evaluation yields null and
	// Exhausted is set (spec 10.3: 4096 node evaluations per frame per screen).
	Budget    *int
	Exhausted bool
}

// DefaultBudget is the per-frame, per-screen evaluation budget of spec 10.3.
const DefaultBudget = 4096

// ParseExpr parses src (limits: 512 chars, depth 16).
func ParseExpr(src string) (*Expr, error) { return nil, ErrNotImplemented }

// Eval evaluates the expression. The result is nil, bool, float64, string, []any or map[string]any.
func (e *Expr) Eval(env *Env) any { return nil }

// EvalString parses and evaluates src once (tests, tools).
func EvalString(src string, env *Env) (any, error) { return nil, ErrNotImplemented }
