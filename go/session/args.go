package session

import (
	"math"
	"regexp"
	"strconv"
	"unicode/utf8"

	"github.com/itsnotyoutoday/cmcp/msg"
)

// ValidateArgs checks args against a verb's argument specs (spec 4.2) and returns the
// normalised map to send (integers as float64 whole numbers are converted to int64 so they
// marshal as 3, not 3.0). contacts is the current Space.Contacts document, used for `cid`.
// The server re-validates everything; this exists to avoid pointless sends.
func ValidateArgs(spec msg.CommandSpec, args map[string]any, contacts any) (map[string]any, error) {
	out := map[string]any{}
	for name := range args {
		if _, ok := spec.Args[name]; !ok {
			return nil, &ArgError{name, "unknown argument"}
		}
	}
	for name, as := range spec.Args {
		v, present := args[name]
		if !present || v == nil {
			if as.IsRequired() {
				return nil, &ArgError{name, "missing"}
			}
			continue
		}
		nv, err := checkArg(as, v, contacts)
		if err != nil {
			return nil, &ArgError{name, err.Error()}
		}
		out[name] = nv
	}
	return out, nil
}

type argErr string

func (e argErr) Error() string { return string(e) }

func toFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, !math.IsNaN(x) && !math.IsInf(x, 0)
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case int32:
		return float64(x), true
	case uint32:
		return float64(x), true
	case uint64:
		return float64(x), true
	case uint:
		return float64(x), true
	}
	return 0, false
}

func checkArg(as msg.ArgSpec, v any, contacts any) (any, error) {
	switch as.Type {
	case "int", "cid":
		f, ok := toFloat(v)
		if !ok || f != math.Trunc(f) {
			return nil, argErr("not an integer")
		}
		if as.Min != nil && f < *as.Min {
			return nil, argErr("below minimum " + strconv.FormatFloat(*as.Min, 'f', -1, 64))
		}
		if as.Max != nil && f > *as.Max {
			return nil, argErr("above maximum " + strconv.FormatFloat(*as.Max, 'f', -1, 64))
		}
		if as.Type == "cid" && contacts != nil {
			if cm, ok := contacts.(map[string]any); ok {
				if m, ok := cm["contacts"].(map[string]any); ok {
					if _, ok := m[strconv.FormatInt(int64(f), 10)]; !ok {
						return nil, argErr("no such contact")
					}
				}
			}
		}
		return int64(f), nil
	case "number":
		f, ok := toFloat(v)
		if !ok {
			return nil, argErr("not a number")
		}
		if as.Min != nil && f < *as.Min {
			return nil, argErr("below minimum")
		}
		if as.Max != nil && f > *as.Max {
			return nil, argErr("above maximum")
		}
		return f, nil
	case "bool":
		b, ok := v.(bool)
		if !ok {
			return nil, argErr("not a boolean")
		}
		return b, nil
	case "string", "enum":
		s, ok := v.(string)
		if !ok {
			return nil, argErr("not a string")
		}
		if as.MaxLen > 0 && utf8.RuneCountInString(s) > as.MaxLen {
			return nil, argErr("too long")
		}
		if as.Type == "enum" || len(as.Values) > 0 {
			found := false
			for _, e := range as.Values {
				if e == s {
					found = true
				}
			}
			if !found {
				return nil, argErr("not one of the allowed values")
			}
		}
		if as.Pattern != "" {
			re, err := regexp.Compile(as.Pattern)
			if err == nil && !re.MatchString(s) {
				return nil, argErr("does not match the pattern")
			}
		}
		return s, nil
	}
	return nil, argErr("unknown argument type " + as.Type)
}
