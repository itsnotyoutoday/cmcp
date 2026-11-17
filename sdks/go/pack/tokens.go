package pack

import (
	"regexp"
	"strings"
)

// DefaultTokens are the client defaults of spec 6.7 (the last step of token resolution). A theme
// replaces them; a pack's own tokens sit between.
func DefaultTokens() map[string]any {
	return map[string]any{
		"color.bg": "#06080c", "color.panel": "#0e1218", "color.text": "#e8e0d0", "color.dim": "#7a8a9a",
		"color.accent": "#ff9900", "color.accent2": "#33ccff", "color.ok": "#66dd88", "color.warn": "#ffcc33",
		"color.alert": "#ff3030", "radius": 4.0, "stroke": 1.0,
	}
}

// Tokens resolves design tokens: the client theme first, then the pack, then the defaults.
type Tokens struct {
	Theme map[string]any
	Pack  map[string]any
}

// Resolve returns the value of a token name such as "color.accent".
func (t Tokens) Resolve(name string) (any, bool) {
	if v, ok := t.Theme[name]; ok {
		return v, true
	}
	if v, ok := t.Pack[name]; ok {
		return v, true
	}
	v, ok := DefaultTokens()[name]
	return v, ok
}

var tokenRE = regexp.MustCompile(`^@[a-z][a-z0-9_.]*$`)

// IsToken reports whether s is a token reference ("@color.alert").
func IsToken(s string) bool { return tokenRE.MatchString(s) }

// Color resolves a colour: a literal "#..." or colour name passes through; "@token" is looked up
// (a token whose value is another token is followed up to 4 times). ok is false for an unknown token.
func (t Tokens) Color(s string) (string, bool) {
	for i := 0; i < 4; i++ {
		if !IsToken(s) {
			return s, true
		}
		v, ok := t.Resolve(strings.TrimPrefix(s, "@"))
		if !ok {
			return s, false
		}
		str, ok := v.(string)
		if !ok {
			return s, false
		}
		s = str
	}
	return s, !IsToken(s)
}

// substitute walks a decoded JSON tree and replaces every string that is a token reference with
// its colour. ok is false if any token is unresolvable.
func (t Tokens) substitute(v any) (any, bool) {
	switch x := v.(type) {
	case string:
		if IsToken(x) {
			return t.Color(x)
		}
		return x, true
	case []any:
		out := make([]any, len(x))
		ok := true
		for i, e := range x {
			r, k := t.substitute(e)
			out[i], ok = r, ok && k
		}
		return out, ok
	case map[string]any:
		out := make(map[string]any, len(x))
		ok := true
		for k, e := range x {
			r, kk := t.substitute(e)
			out[k], ok = r, ok && kk
		}
		return out, ok
	}
	return v, true
}
