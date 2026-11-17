package theme

import (
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

var tplVar = regexp.MustCompile(`\{([a-z]+(?:\|[a-z%.0-9]+)?)\}`)
var tplFilter = regexp.MustCompile(`^%(?:\.(\d))?([df])$`)

func isVar(name string) bool {
	for _, v := range Vars {
		if v == name {
			return true
		}
	}
	return false
}

// checkTemplate validates a template (a string or a by-map): length, closed variable names, filters.
func checkTemplate(t any) error {
	switch x := t.(type) {
	case string:
		if len(x) > MaxTextChars {
			return fmt.Errorf("template longer than %d", MaxTextChars)
		}
		for _, m := range tplVar.FindAllStringSubmatch(x, -1) {
			name, flt, _ := strings.Cut(m[1], "|")
			if !isVar(name) {
				return fmt.Errorf("unknown variable %q", name)
			}
			if flt != "" && flt != "upper" && flt != "lower" && !tplFilter.MatchString(flt) {
				return fmt.Errorf("unknown filter %q", flt)
			}
		}
		return nil
	case map[string]any:
		by, _ := x["by"].(string)
		if by != "mode" && by != "alert" && by != "lock" {
			return fmt.Errorf("by-map on %q", by)
		}
		m, _ := x["map"].(map[string]any)
		for _, v := range m {
			if err := checkTemplate(v); err != nil {
				return err
			}
		}
		if d, ok := x["default"]; ok {
			return checkTemplate(d)
		}
		return nil
	}
	return fmt.Errorf("template must be a string or a by-map")
}

// Render evaluates a template (a string with {name} / {name|filter}, or a by-map
// {"by": var, "map": {value: template}, "default": template}) against vars. A missing value renders
// "-". Filters: %d (half-up integer), %.Nf (half-up N decimals), upper, lower. An unknown variable or
// filter is an error (a valid pack cannot contain one).
func Render(t any, vars map[string]any) (string, error) {
	if m, ok := t.(map[string]any); ok {
		by, _ := m["by"].(string)
		key := ""
		if v, ok := vars[by]; ok && v != nil {
			key = fmt.Sprint(v)
		}
		mp, _ := m["map"].(map[string]any)
		next, ok := mp[key]
		if !ok {
			next = m["default"]
			if next == nil {
				next = ""
			}
		}
		return Render(next, vars)
	}
	s, ok := t.(string)
	if !ok {
		return "", fmt.Errorf("template must be a string or a by-map")
	}
	var firstErr error
	out := tplVar.ReplaceAllStringFunc(s, func(m string) string {
		name, flt, _ := strings.Cut(m[1:len(m)-1], "|")
		if !isVar(name) {
			firstErr = fmt.Errorf("unknown variable %q", name)
			return ""
		}
		v, ok := vars[name]
		if !ok || v == nil {
			return "-"
		}
		switch flt {
		case "":
			return plain(v)
		case "upper":
			return strings.ToUpper(plain(v))
		case "lower":
			return strings.ToLower(plain(v))
		}
		mm := tplFilter.FindStringSubmatch(flt)
		if mm == nil {
			firstErr = fmt.Errorf("unknown filter %q", flt)
			return ""
		}
		f, ok := toFloat(v)
		if !ok {
			return plain(v)
		}
		d := 0
		if mm[2] == "f" && mm[1] != "" {
			d, _ = strconv.Atoi(mm[1])
		}
		return halfUp(f, d)
	})
	return out, firstErr
}

func plain(v any) string {
	if f, ok := v.(float64); ok {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

func toFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	}
	return 0, false
}

// halfUp formats x with d decimals, ties away from zero, on the shortest decimal form of x.
func halfUp(x float64, d int) string {
	r, _ := new(big.Rat).SetString(strconv.FormatFloat(x, 'f', -1, 64))
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(d)), nil)
	v := new(big.Rat).Mul(r, new(big.Rat).SetInt(scale))
	neg := v.Sign() < 0
	if neg {
		v.Neg(v)
	}
	v.Add(v, big.NewRat(1, 2))
	q := new(big.Int).Quo(v.Num(), v.Denom())
	s := q.String()
	if d > 0 {
		for len(s) <= d {
			s = "0" + s
		}
		s = s[:len(s)-d] + "." + s[len(s)-d:]
	}
	if neg && strings.Trim(s, "0.") != "" {
		s = "-" + s
	}
	return s
}
