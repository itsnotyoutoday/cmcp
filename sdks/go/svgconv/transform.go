package svgconv

import (
	"math"
	"strings"
)

// Mat is an affine matrix [a b c d e f] as in SVG matrix(a b c d e f).
type Mat [6]float64

var ident = Mat{1, 0, 0, 1, 0, 0}

// Mul returns m·n (n is applied first).
func (m Mat) Mul(n Mat) Mat {
	return Mat{
		m[0]*n[0] + m[2]*n[1], m[1]*n[0] + m[3]*n[1],
		m[0]*n[2] + m[2]*n[3], m[1]*n[2] + m[3]*n[3],
		m[0]*n[4] + m[2]*n[5] + m[4], m[1]*n[4] + m[3]*n[5] + m[5],
	}
}

func (m Mat) Apply(x, y float64) (float64, float64) {
	return m[0]*x + m[2]*y + m[4], m[1]*x + m[3]*y + m[5]
}

func (m Mat) Det() float64 { return m[0]*m[3] - m[1]*m[2] }

// ScaleFactor is sqrt(|det|), the mean linear scale.
func (m Mat) ScaleFactor() float64 { return math.Sqrt(math.Abs(m.Det())) }

func (m Mat) isIdentity() bool {
	for i := range m {
		if math.Abs(m[i]-ident[i]) > 1e-9 {
			return false
		}
	}
	return true
}

func (m Mat) finite() bool {
	for _, v := range m {
		if !finite(v) || math.Abs(v) > hardMax {
			return false
		}
	}
	return true
}

func rotM(deg float64) Mat {
	r := deg * math.Pi / 180
	s, c := math.Sincos(r)
	return Mat{c, s, -s, c, 0, 0}
}

// parseTransform reads an SVG transform list (translate rotate scale matrix
// skewX skewY). ok is false on a syntax error; the message says what.
func parseTransform(s string) (Mat, string) {
	m := ident
	if len(s) > 4096 {
		return ident, "transform list too long"
	}
	i := 0
	n := len(s)
	ops := 0
	for {
		for i < n && (isSpace(s[i]) || s[i] == ',') {
			i++
		}
		if i >= n {
			return m, ""
		}
		j := i
		for j < n && s[j] >= 'a' && s[j] <= 'z' || j < n && s[j] >= 'A' && s[j] <= 'Z' {
			j++
		}
		name := s[i:j]
		for j < n && isSpace(s[j]) {
			j++
		}
		if j >= n || s[j] != '(' {
			return ident, "bad transform near " + quoteShort(s[i:])
		}
		k := strings.IndexByte(s[j:], ')')
		if k < 0 {
			return ident, "unterminated transform function " + name
		}
		args, ok := parseNumberList(s[j+1 : j+k])
		if !ok {
			return ident, "bad numbers in " + name + "()"
		}
		i = j + k + 1
		ops++
		if ops > 64 {
			return ident, "more than 64 transform functions"
		}
		var t Mat
		switch name {
		case "translate":
			switch len(args) {
			case 1:
				t = Mat{1, 0, 0, 1, args[0], 0}
			case 2:
				t = Mat{1, 0, 0, 1, args[0], args[1]}
			default:
				return ident, "translate() takes 1 or 2 numbers"
			}
		case "scale":
			switch len(args) {
			case 1:
				t = Mat{args[0], 0, 0, args[0], 0, 0}
			case 2:
				t = Mat{args[0], 0, 0, args[1], 0, 0}
			default:
				return ident, "scale() takes 1 or 2 numbers"
			}
		case "rotate":
			switch len(args) {
			case 1:
				t = rotM(args[0])
			case 3:
				t = Mat{1, 0, 0, 1, args[1], args[2]}.Mul(rotM(args[0])).Mul(Mat{1, 0, 0, 1, -args[1], -args[2]})
			default:
				return ident, "rotate() takes 1 or 3 numbers"
			}
		case "matrix":
			if len(args) != 6 {
				return ident, "matrix() takes 6 numbers"
			}
			copy(t[:], args)
		case "skewX":
			if len(args) != 1 {
				return ident, "skewX() takes 1 number"
			}
			t = Mat{1, 0, math.Tan(args[0] * math.Pi / 180), 1, 0, 0}
		case "skewY":
			if len(args) != 1 {
				return ident, "skewY() takes 1 number"
			}
			t = Mat{1, math.Tan(args[0] * math.Pi / 180), 0, 1, 0, 0}
		default:
			return ident, "unknown transform function " + quoteShort(name)
		}
		m = m.Mul(t)
		if !m.finite() {
			return ident, "transform overflows"
		}
	}
}

func quoteShort(s string) string {
	if len(s) > 24 {
		s = s[:24] + "..."
	}
	return "\"" + s + "\""
}

// formatTransform writes m as the simplest equivalent SVG transform list:
// translate(), rotate/scale decomposition for similarities, scale() for
// diagonal matrices, else matrix(). Transform factors keep 6 decimals.
func formatTransform(m Mat) string {
	const eps = 1e-9
	if m.isIdentity() {
		return ""
	}
	p := func(v float64) string { return fmtFloat(v, 6) }
	a, b, c, d, e, f := m[0], m[1], m[2], m[3], m[4], m[5]
	var parts []string
	if math.Abs(e) > eps || math.Abs(f) > eps {
		parts = append(parts, "translate("+p(e)+" "+p(f)+")")
	}
	switch {
	case math.Abs(a-1) < eps && math.Abs(d-1) < eps && math.Abs(b) < eps && math.Abs(c) < eps:
	case math.Abs(b) < eps && math.Abs(c) < eps:
		if math.Abs(a-d) < eps {
			parts = append(parts, "scale("+p(a)+")")
		} else {
			parts = append(parts, "scale("+p(a)+" "+p(d)+")")
		}
	case math.Abs(a-d) < eps && math.Abs(b+c) < eps && a*a+b*b > eps:
		s := math.Hypot(a, b)
		ang := math.Atan2(b, a) * 180 / math.Pi
		parts = append(parts, "rotate("+p(ang)+")")
		if math.Abs(s-1) > eps {
			parts = append(parts, "scale("+p(s)+")")
		}
	default:
		return "matrix(" + strings.Join([]string{p(a), p(b), p(c), p(d), p(e), p(f)}, " ") + ")"
	}
	return strings.Join(parts, " ")
}
