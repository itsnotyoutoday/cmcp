package pack

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/itsnotyoutoday/cmcp/sdks/go/data"
)

// Expression limits (spec 6.8).
const (
	MaxExprLen   = 512
	MaxExprDepth = 16
)

// DefaultBudget is the per-frame, per-screen evaluation budget of spec 10.3.
const DefaultBudget = 4096

// Expr is a parsed expression of the language of spec 6.8. Parsing happens once, at pack load.
// An Expr is immutable and safe for concurrent use.
type Expr struct {
	Src  string
	root *enode
}

type nkind uint8

const (
	nLit nkind = iota
	nRef
	nLoc
	nTern
	nNot
	nNeg
	nAnd
	nOr
	nBin
	nCall
)

type enode struct {
	k       nkind
	op      string
	lit     any
	pkg     string
	path    []any // string or int
	a, b, c *enode
	args    []*enode
	fn      string
}

// Env is everything an expression can read.
type Env struct {
	// Docs are the merged data documents by package name (session.UI.Docs).
	Docs map[string]any
	// UI is the screen's UI state ($ui), written by `set` actions; keys without the "ui." prefix.
	UI map[string]any
	// Row, Value and Index are the locals $row, $value, $index of an event or a list row.
	Row, Value, Index any
	// Ctx is $ctx: a read-only view of the ACTIVE context (key, kind, id, name, title, screen), for example
	// `$ctx.name` on the generic ship room (spec 6.8; session.UI.CtxLocal builds it). Nil when there is none.
	Ctx any
	// Contact is $contact: the Space.Contacts entry of the contact being drawn. Only sprite
	// contact_tint / contact_bind expressions use it (spec 7.2.3); there @ references are null.
	Contact any
	// T is $t: the closed theme locals (sd mode hull core lock alert ship class title, power.<system>) that
	// a theme pack's frame shapes may bind to (spec 19.4). Nil everywhere else.
	T any
	// Budget, when non-nil, is decremented per node evaluated; at zero evaluation yields null and
	// Exhausted is set (spec 10.3: 4096 node evaluations per frame per screen).
	Budget    *int
	Exhausted bool
	// CanSend, when non-nil, tells Bind whether a verb may be sent now (session.UI.CanSend), so
	// BoundNode.Enabled can show buttons disabled (spec 6.9). nil: everything is enabled.
	CanSend func(cmd string) bool
}

// NewBudget returns a pointer to a fresh DefaultBudget counter.
func NewBudget() *int { b := DefaultBudget; return &b }

// ParseError is a parse failure of an expression.
type ParseError struct {
	Src string
	Msg string
}

func (e *ParseError) Error() string { return fmt.Sprintf("expression %q: %s", trunc(e.Src, 60), e.Msg) }

func trunc(s string, n int) string {
	if len(s) > n {
		return s[:n] + "..."
	}
	return s
}

var exprFuncs = map[string]bool{"min": true, "max": true, "clamp": true, "round": true, "floor": true, "ceil": true, "abs": true,
	"pct": true, "fmt": true, "si": true, "upper": true, "lower": true, "len": true, "has": true, "coalesce": true, "get": true}

type tok struct {
	kind string // num str at loc id op end
	text string
	num  string
}

func lex(src string) ([]tok, error) {
	if len(src) > MaxExprLen {
		return nil, errors.New("too long")
	}
	var out []tok
	i, n := 0, len(src)
	isDigit := func(c byte) bool { return c >= '0' && c <= '9' }
	isIDStart := func(c byte) bool { return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }
	isIDChar := func(c byte) bool { return isIDStart(c) || isDigit(c) }
	for i < n {
		c := src[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v':
			i++
		case isDigit(c):
			j := i
			for j < n && isDigit(src[j]) {
				j++
			}
			if j+1 < n && src[j] == '.' && isDigit(src[j+1]) {
				j++
				for j < n && isDigit(src[j]) {
					j++
				}
			}
			if j < n && (src[j] == 'e' || src[j] == 'E') {
				k := j + 1
				if k < n && (src[k] == '+' || src[k] == '-') {
					k++
				}
				if k < n && isDigit(src[k]) {
					for k < n && isDigit(src[k]) {
						k++
					}
					j = k
				}
			}
			out = append(out, tok{kind: "num", text: src[i:j]})
			i = j
		case c == '\'' || c == '"':
			q := c
			j := i + 1
			var sb strings.Builder
			closed := false
			for j < n {
				if src[j] == '\\' && j+1 < n {
					sb.WriteByte(src[j+1])
					j += 2
					continue
				}
				if src[j] == q {
					closed = true
					j++
					break
				}
				sb.WriteByte(src[j])
				j++
			}
			if !closed {
				return nil, errors.New("unterminated string")
			}
			out = append(out, tok{kind: "str", text: sb.String()})
			i = j
		case c == '@':
			// @Package.Name:  with segments [A-Z][a-z0-9]*
			j := i + 1
			seg := func() bool {
				if j < n && src[j] >= 'A' && src[j] <= 'Z' {
					j++
					for j < n && ((src[j] >= 'a' && src[j] <= 'z') || isDigit(src[j])) {
						j++
					}
					return true
				}
				return false
			}
			if !seg() {
				return nil, errors.New("bad token")
			}
			for j < n && src[j] == '.' {
				save := j
				j++
				if !seg() {
					j = save
					break
				}
			}
			if j >= n || src[j] != ':' {
				return nil, errors.New("bad token")
			}
			out = append(out, tok{kind: "at", text: src[i+1 : j]})
			i = j + 1
		case c == '$':
			j := i + 1
			if j < n && src[j] >= 'a' && src[j] <= 'z' {
				j++
				for j < n && ((src[j] >= 'a' && src[j] <= 'z') || isDigit(src[j]) || src[j] == '_') {
					j++
				}
				out = append(out, tok{kind: "loc", text: src[i+1 : j]})
				i = j
			} else {
				return nil, errors.New("bad token")
			}
		case isIDStart(c):
			j := i
			for j < n && isIDChar(src[j]) {
				j++
			}
			out = append(out, tok{kind: "id", text: src[i:j]})
			i = j
		default:
			two := ""
			if i+1 < n {
				two = src[i : i+2]
			}
			switch two {
			case "||", "&&", "==", "!=", "<=", ">=":
				out = append(out, tok{kind: "op", text: two})
				i += 2
				continue
			}
			if strings.IndexByte("-+*/%<>!?:().,[]", c) >= 0 {
				out = append(out, tok{kind: "op", text: string(c)})
				i++
				continue
			}
			return nil, errors.New("bad token")
		}
	}
	return out, nil
}

type parser struct {
	t     []tok
	i     int
	depth int
}

func (p *parser) peek() tok {
	if p.i < len(p.t) {
		return p.t[p.i]
	}
	return tok{kind: "end"}
}
func (p *parser) take() tok { t := p.peek(); p.i++; return t }
func (p *parser) expect(v string) error {
	if t := p.take(); t.text != v || t.kind != "op" {
		return fmt.Errorf("expected %s", v)
	}
	return nil
}
func (p *parser) enter() error {
	p.depth++
	if p.depth > MaxExprDepth {
		return errors.New("too deep")
	}
	return nil
}

// ParseExpr parses src (limits: 512 chars, depth 16).
func ParseExpr(src string) (*Expr, error) {
	toks, err := lex(src)
	if err != nil {
		return nil, &ParseError{src, err.Error()}
	}
	p := &parser{t: toks}
	n, err := p.ternary()
	if err == nil && p.peek().kind != "end" {
		err = errors.New("trailing input")
	}
	if err != nil {
		return nil, &ParseError{src, err.Error()}
	}
	return &Expr{Src: src, root: n}, nil
}

// MustParseExpr is ParseExpr that panics (for tables of constants).
func MustParseExpr(src string) *Expr {
	e, err := ParseExpr(src)
	if err != nil {
		panic(err)
	}
	return e
}

func (p *parser) ternary() (*enode, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer func() { p.depth-- }()
	c, err := p.binary(0)
	if err != nil {
		return nil, err
	}
	if t := p.peek(); t.kind == "op" && t.text == "?" {
		p.take()
		a, err := p.ternary()
		if err != nil {
			return nil, err
		}
		if err := p.expect(":"); err != nil {
			return nil, err
		}
		b, err := p.ternary()
		if err != nil {
			return nil, err
		}
		return &enode{k: nTern, a: c, b: a, c: b}, nil
	}
	return c, nil
}

var levels = [][]string{{"||"}, {"&&"}, {"==", "!="}, {"<", "<=", ">", ">="}, {"+", "-"}, {"*", "/", "%"}}

func (p *parser) binary(lv int) (*enode, error) {
	if lv == len(levels) {
		return p.unary()
	}
	left, err := p.binary(lv + 1)
	if err != nil {
		return nil, err
	}
	for {
		t := p.peek()
		if t.kind != "op" || !contains(levels[lv], t.text) {
			return left, nil
		}
		p.take()
		right, err := p.binary(lv + 1)
		if err != nil {
			return nil, err
		}
		switch t.text {
		case "&&":
			left = &enode{k: nAnd, a: left, b: right}
		case "||":
			left = &enode{k: nOr, a: left, b: right}
		default:
			left = &enode{k: nBin, op: t.text, a: left, b: right}
		}
	}
}

func contains(s []string, x string) bool {
	for _, e := range s {
		if e == x {
			return true
		}
	}
	return false
}

func (p *parser) unary() (*enode, error) {
	if t := p.peek(); t.kind == "op" && (t.text == "!" || t.text == "-") {
		p.take()
		if err := p.enter(); err != nil {
			return nil, err
		}
		x, err := p.unary()
		p.depth--
		if err != nil {
			return nil, err
		}
		if t.text == "!" {
			return &enode{k: nNot, a: x}, nil
		}
		return &enode{k: nNeg, a: x}, nil
	}
	return p.primary()
}

func (p *parser) path() ([]any, error) {
	var segs []any
	for {
		t := p.peek()
		if t.kind == "op" && t.text == "." {
			p.take()
			t2 := p.take()
			if t2.kind == "id" {
				segs = append(segs, t2.text)
			} else if t2.kind == "num" && isAllDigits(t2.text) {
				segs = append(segs, t2.text)
			} else {
				return nil, errors.New("bad path")
			}
		} else if t.kind == "op" && t.text == "[" {
			p.take()
			t2 := p.take()
			switch t2.kind {
			case "num":
				f, _ := strconv.ParseFloat(t2.text, 64)
				segs = append(segs, int(f))
			case "str":
				segs = append(segs, t2.text)
			default:
				return nil, errors.New("bad path")
			}
			if err := p.expect("]"); err != nil {
				return nil, err
			}
		} else {
			return segs, nil
		}
	}
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func (p *parser) primary() (*enode, error) {
	t := p.take()
	switch t.kind {
	case "num":
		f, err := strconv.ParseFloat(t.text, 64)
		if err != nil || math.IsInf(f, 0) {
			return nil, errors.New("bad number")
		}
		return &enode{k: nLit, lit: f}, nil
	case "str":
		return &enode{k: nLit, lit: t.text}, nil
	case "at":
		t2 := p.take()
		if t2.kind != "id" {
			return nil, errors.New("bad ref")
		}
		rest, err := p.path()
		if err != nil {
			return nil, err
		}
		return &enode{k: nRef, pkg: t.text, path: append([]any{t2.text}, rest...)}, nil
	case "loc":
		path, err := p.path()
		if err != nil {
			return nil, err
		}
		return &enode{k: nLoc, fn: t.text, path: path}, nil
	case "id":
		switch t.text {
		case "true":
			return &enode{k: nLit, lit: true}, nil
		case "false":
			return &enode{k: nLit, lit: false}, nil
		case "null":
			return &enode{k: nLit, lit: nil}, nil
		}
		if !exprFuncs[t.text] {
			return nil, errors.New("unknown function")
		}
		if err := p.expect("("); err != nil {
			return nil, err
		}
		var args []*enode
		if pk := p.peek(); !(pk.kind == "op" && pk.text == ")") {
			for {
				a, err := p.ternary()
				if err != nil {
					return nil, err
				}
				args = append(args, a)
				if pk := p.peek(); pk.kind == "op" && pk.text == "," {
					p.take()
					continue
				}
				break
			}
		}
		if err := p.expect(")"); err != nil {
			return nil, err
		}
		return &enode{k: nCall, fn: t.text, args: args}, nil
	case "op":
		if t.text == "(" {
			if err := p.enter(); err != nil {
				return nil, err
			}
			n, err := p.ternary()
			p.depth--
			if err != nil {
				return nil, err
			}
			if err := p.expect(")"); err != nil {
				return nil, err
			}
			return n, nil
		}
	}
	return nil, errors.New("unexpected " + t.text + t.kind)
}

// ---------------------------------------------------------------------------- evaluation

// Eval evaluates the expression. The result is nil, bool, float64, string, []any or map[string]any.
func (e *Expr) Eval(env *Env) any {
	if env == nil {
		env = &Env{}
	}
	return env.eval(e.root)
}

// EvalString parses and evaluates src once (tests, tools).
func EvalString(src string, env *Env) (any, error) {
	e, err := ParseExpr(src)
	if err != nil {
		return nil, err
	}
	return e.Eval(env), nil
}

func isNum(v any) bool { _, ok := v.(float64); return ok }

func lookup(root any, path []any) any {
	cur := root
	for _, seg := range path {
		switch c := cur.(type) {
		case map[string]any:
			switch s := seg.(type) {
			case string:
				cur = c[s]
			case int:
				cur = c[strconv.Itoa(s)]
			}
		case []any:
			idx := -1
			switch s := seg.(type) {
			case int:
				idx = s
			case string:
				if n, err := strconv.Atoi(s); err == nil {
					idx = n
				}
			}
			if idx < 0 || idx >= len(c) {
				return nil
			}
			cur = c[idx]
		default:
			return nil
		}
		if cur == nil {
			return nil
		}
	}
	return cur
}

func (env *Env) eval(n *enode) any {
	if env.Budget != nil {
		if *env.Budget <= 0 {
			env.Exhausted = true
			return nil
		}
		*env.Budget--
	}
	switch n.k {
	case nLit:
		return n.lit
	case nRef:
		return lookup(env.Docs[n.pkg], n.path)
	case nLoc:
		var root any
		switch n.fn {
		case "ui":
			if env.UI != nil {
				root = env.UI
			}
		case "row":
			root = env.Row
		case "value":
			root = env.Value
		case "index":
			root = env.Index
		case "ctx":
			root = env.Ctx
		case "contact":
			root = env.Contact
		case "t":
			root = env.T
		}
		return lookup(root, n.path)
	case nTern:
		if env.eval(n.a) == true {
			return env.eval(n.b)
		}
		return env.eval(n.c)
	case nNot:
		if b, ok := env.eval(n.a).(bool); ok {
			return !b
		}
		return nil
	case nNeg:
		if f, ok := env.eval(n.a).(float64); ok {
			return -f
		}
		return nil
	case nAnd:
		if env.eval(n.a) != true {
			return false
		}
		return env.eval(n.b) == true
	case nOr:
		if env.eval(n.a) == true {
			return true
		}
		return env.eval(n.b) == true
	case nBin:
		return binop(n.op, env.eval(n.a), env.eval(n.b))
	case nCall:
		args := make([]any, len(n.args))
		for i, a := range n.args {
			args[i] = env.eval(a)
		}
		return callFn(n.fn, args)
	}
	return nil
}

func eqVals(a, b any) bool {
	_, ab := a.(bool)
	_, bb := b.(bool)
	if ab != bb {
		return false
	}
	if isNum(a) != isNum(b) {
		return false
	}
	return data.Equal(a, b)
}

func binop(op string, a, b any) any {
	switch op {
	case "==":
		return eqVals(a, b)
	case "!=":
		return !eqVals(a, b)
	}
	if op == "+" {
		_, as := a.(string)
		_, bs := b.(string)
		if (as || bs) && a != nil && b != nil {
			return toStr(a) + toStr(b)
		}
	}
	switch op {
	case "<", "<=", ">", ">=":
		if x, ok := a.(float64); ok {
			if y, ok := b.(float64); ok {
				return cmp(op, x < y, x == y)
			}
		}
		if x, ok := a.(string); ok {
			if y, ok := b.(string); ok {
				return cmp(op, x < y, x == y)
			}
		}
		return false
	}
	x, ok1 := a.(float64)
	y, ok2 := b.(float64)
	if !ok1 || !ok2 {
		return nil
	}
	switch op {
	case "+":
		return x + y
	case "-":
		return x - y
	case "*":
		return x * y
	}
	if y == 0 {
		return nil
	}
	if op == "/" {
		return x / y
	}
	return math.Mod(x, y)
}

func cmp(op string, lt, eq bool) bool {
	switch op {
	case "<":
		return lt
	case "<=":
		return lt || eq
	case ">":
		return !lt && !eq
	}
	return !lt
}

// toStr renders a value as `+` concatenation does: integral numbers without ".0".
func toStr(v any) string {
	switch x := v.(type) {
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		if x == math.Trunc(x) && math.Abs(x) < 1e15 {
			return strconv.FormatInt(int64(x), 10)
		}
		return pyFloat(x)
	case string:
		return x
	case nil:
		return "null"
	}
	b, _ := jsonMarshal(v)
	return string(b)
}

// pyFloat formats like Python repr(float): shortest digits, exponent form outside 1e-4..1e16.
func pyFloat(x float64) string {
	if x == 0 {
		return "0.0"
	}
	a := math.Abs(x)
	if a >= 1e-4 && a < 1e16 {
		s := strconv.FormatFloat(x, 'f', -1, 64)
		if !strings.Contains(s, ".") {
			s += ".0"
		}
		return s
	}
	s := strconv.FormatFloat(x, 'e', -1, 64) // 1e+20 / 1.5e-05
	mant, exp, _ := strings.Cut(s, "e")
	sign := exp[0]
	digits := strings.TrimLeft(exp[1:], "0")
	if len(digits) < 2 {
		digits = strings.Repeat("0", 2-len(digits)) + digits
	}
	return mant + "e" + string(sign) + digits
}

// ratOf returns the exact decimal value of the shortest representation of x (Python Decimal(repr(x))).
func ratOf(x float64) *big.Rat {
	r, _ := new(big.Rat).SetString(strconv.FormatFloat(x, 'f', -1, 64))
	return r
}

// roundHalfAway quantises r to d decimals (d may be negative), ties away from zero.
func roundHalfAway(r *big.Rat, d int) *big.Int {
	scale := new(big.Rat).SetInt(pow10(abs(d)))
	v := new(big.Rat).Set(r)
	if d >= 0 {
		v.Mul(v, scale)
	} else {
		v.Quo(v, scale)
	}
	neg := v.Sign() < 0
	if neg {
		v.Neg(v)
	}
	half := big.NewRat(1, 2)
	v.Add(v, half)
	q := new(big.Int).Quo(v.Num(), v.Denom()) // floor for positives
	if neg {
		q.Neg(q)
	}
	return q
}

func abs(i int) int {
	if i < 0 {
		return -i
	}
	return i
}

func pow10(n int) *big.Int { return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil) }

// fmtFixed is fmt(x,d): fixed d decimals, half-up (away from zero).
func fmtFixed(x float64, d int) string {
	if d < 0 {
		d = 0
	}
	q := roundHalfAway(ratOf(x), d)
	neg := q.Sign() < 0 || (q.Sign() == 0 && (x < 0 || (x == 0 && math.Signbit(x))))
	s := new(big.Int).Abs(q).String()
	if d > 0 {
		for len(s) <= d {
			s = "0" + s
		}
		s = s[:len(s)-d] + "." + s[len(s)-d:]
	}
	if neg && d > 0 {
		s = "-" + s
	} else if neg && q.Sign() < 0 {
		s = "-" + s
	}
	return s
}

var siPrefix = []struct {
	scale float64
	p     string
}{{1e15, "P"}, {1e12, "T"}, {1e9, "G"}, {1e6, "M"}, {1e3, "k"}, {1, ""}}

func pow10Rat(e int) *big.Rat {
	if e >= 0 {
		return new(big.Rat).SetInt(pow10(e))
	}
	return new(big.Rat).SetFrac(big.NewInt(1), pow10(-e))
}

// sig3 rounds r (>0) to three significant digits (half away from zero) and returns the decimal string.
func sig3(r *big.Rat) (string, *big.Rat) {
	f, _ := r.Float64()
	exp := int(math.Floor(math.Log10(f)))
	for r.Cmp(pow10Rat(exp)) < 0 {
		exp--
	}
	for r.Cmp(pow10Rat(exp+1)) >= 0 {
		exp++
	}
	d := 2 - exp
	q := roundHalfAway(r, d)
	val := new(big.Rat).SetInt(q)
	val.Mul(val, pow10Rat(-d))
	return ratString(val), val
}

func maxi(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// ratString prints an exact terminating decimal without trailing zeros.
func ratString(v *big.Rat) string {
	s := v.FloatString(12)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(s, "0")
		s = strings.TrimSuffix(s, ".")
	}
	return s
}

func siFormat(x float64, unit string) string {
	if x == 0 {
		return "0 " + unit
	}
	sign := ""
	if x < 0 {
		sign = "-"
	}
	a := math.Abs(x)
	idx := len(siPrefix) - 1
	for i, p := range siPrefix {
		if a >= p.scale {
			idx = i
			break
		}
	}
	scaled := new(big.Rat).Quo(ratOf(a), ratOf(siPrefix[idx].scale))
	s, val := sig3(scaled)
	if val.Cmp(big.NewRat(1000, 1)) >= 0 && idx > 0 {
		idx--
		scaled = new(big.Rat).Quo(ratOf(a), ratOf(siPrefix[idx].scale))
		s, _ = sig3(scaled)
	}
	return sign + s + " " + siPrefix[idx].p + unit
}

func callFn(name string, a []any) any {
	nums := func(n int) ([]float64, bool) {
		if len(a) != n {
			return nil, false
		}
		out := make([]float64, n)
		for i, v := range a {
			f, ok := v.(float64)
			if !ok {
				return nil, false
			}
			out[i] = f
		}
		return out, true
	}
	switch name {
	case "min", "max":
		if len(a) == 0 {
			return nil
		}
		best := 0.0
		for i, v := range a {
			f, ok := v.(float64)
			if !ok {
				return nil
			}
			if i == 0 || (name == "min" && f < best) || (name == "max" && f > best) {
				best = f
			}
		}
		return best
	case "clamp":
		n, ok := nums(3)
		if !ok {
			return nil
		}
		return math.Max(n[1], math.Min(n[2], n[0]))
	case "round":
		if len(a) < 1 || len(a) > 2 {
			return nil
		}
		x, ok := a[0].(float64)
		if !ok {
			return nil
		}
		d := 0.0
		if len(a) == 2 {
			var ok2 bool
			if d, ok2 = a[1].(float64); !ok2 {
				return nil
			}
		}
		if d > 0 {
			f, _ := strconv.ParseFloat(fmtFixed(x, int(d)), 64)
			return f
		}
		f, _ := strconv.ParseFloat(fmtFixed(x, 0), 64)
		return f
	case "floor", "ceil", "abs":
		if len(a) != 1 {
			return nil
		}
		x, ok := a[0].(float64)
		if !ok {
			return nil
		}
		switch name {
		case "floor":
			return math.Floor(x)
		case "ceil":
			return math.Ceil(x)
		}
		return math.Abs(x)
	case "pct":
		n, ok := nums(2)
		if !ok || n[1] == 0 {
			return nil
		}
		return 100.0 * n[0] / n[1]
	case "fmt":
		n, ok := nums(2)
		if !ok {
			return nil
		}
		return fmtFixed(n[0], int(n[1]))
	case "si":
		if len(a) != 2 {
			return nil
		}
		x, ok := a[0].(float64)
		u, ok2 := a[1].(string)
		if !ok || !ok2 {
			return nil
		}
		return siFormat(x, u)
	case "upper", "lower":
		if len(a) != 1 {
			return nil
		}
		s, ok := a[0].(string)
		if !ok {
			return nil
		}
		if name == "upper" {
			return strings.ToUpper(s)
		}
		return strings.ToLower(s)
	case "len":
		if len(a) != 1 {
			return nil
		}
		switch x := a[0].(type) {
		case string:
			return float64(len([]rune(x)))
		case []any:
			return float64(len(x))
		case map[string]any:
			return float64(len(x))
		}
		return nil
	case "get":
		if len(a) != 2 {
			return nil
		}
		switch o := a[0].(type) {
		case map[string]any:
			switch k := a[1].(type) {
			case string:
				return o[k]
			case float64:
				if k == math.Trunc(k) {
					return o[strconv.Itoa(int(k))]
				}
			}
		case []any:
			if k, ok := a[1].(float64); ok && k == math.Trunc(k) && k >= 0 && int(k) < len(o) {
				return o[int(k)]
			}
		}
		return nil
	case "has":
		if len(a) != 1 {
			return nil
		}
		return a[0] != nil
	case "coalesce":
		for _, v := range a {
			if v != nil {
				return v
			}
		}
		return nil
	}
	return nil
}
