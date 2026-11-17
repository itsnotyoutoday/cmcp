package svgconv

import (
	"math"
	"strconv"
	"strings"
)

const hardMax = 1e12 // refuse absurd numbers at parse time; the 1e6 limit is applied on output

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }

// scanNumber reads an SVG number at s[i:]. ok is false when none starts there.
func scanNumber(s string, i int) (v float64, next int, ok bool) {
	j := i
	if j < len(s) && (s[j] == '+' || s[j] == '-') {
		j++
	}
	d0 := j
	for j < len(s) && isDigit(s[j]) {
		j++
	}
	intDigits := j - d0
	fracDigits := 0
	if j < len(s) && s[j] == '.' {
		k := j + 1
		for k < len(s) && isDigit(s[k]) {
			k++
		}
		fracDigits = k - j - 1
		if intDigits > 0 || fracDigits > 0 {
			j = k
		}
	}
	if intDigits == 0 && fracDigits == 0 {
		return 0, i, false
	}
	if j < len(s) && (s[j] == 'e' || s[j] == 'E') {
		k := j + 1
		if k < len(s) && (s[k] == '+' || s[k] == '-') {
			k++
		}
		if k < len(s) && isDigit(s[k]) {
			for k < len(s) && isDigit(s[k]) {
				k++
			}
			j = k
		}
	}
	f, err := strconv.ParseFloat(s[i:j], 64)
	if err != nil && !math.IsInf(f, 0) {
		return 0, i, false
	}
	if math.IsInf(f, 0) || math.Abs(f) > hardMax {
		return 0, i, false
	}
	return f, j, true
}

func skipWSComma(s string, i int) int {
	for i < len(s) && (isSpace(s[i]) || s[i] == ',') {
		i++
	}
	return i
}

// parseNumberList reads a whitespace/comma separated list of numbers.
func parseNumberList(s string) ([]float64, bool) {
	var out []float64
	i := skipWSComma(s, 0)
	for i < len(s) {
		v, n, ok := scanNumber(s, i)
		if !ok {
			return nil, false
		}
		out = append(out, v)
		i = skipWSComma(s, n)
	}
	return out, true
}

// parseLength reads a number with an optional absolute unit and returns user
// units (CSS px). Relative units are rejected.
func parseLength(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	v, n, ok := scanNumber(s, 0)
	if !ok {
		return 0, false
	}
	switch strings.ToLower(strings.TrimSpace(s[n:])) {
	case "", "px":
		return v, true
	case "pt":
		return v * 4 / 3, true
	case "pc":
		return v * 16, true
	case "in":
		return v * 96, true
	case "cm":
		return v * 96 / 2.54, true
	case "mm":
		return v * 96 / 25.4, true
	}
	return 0, false
}

// parseNumber reads exactly one plain number.
func parseNumber(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	v, n, ok := scanNumber(s, 0)
	if !ok || n != len(s) {
		return 0, false
	}
	return v, true
}

// parseUnit reads a number or a percentage (0..1 for "50%") for opacity-like values.
func parseUnit(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if strings.HasSuffix(s, "%") {
		v, ok := parseNumber(strings.TrimSuffix(s, "%"))
		return v / 100, ok
	}
	return parseNumber(s)
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
