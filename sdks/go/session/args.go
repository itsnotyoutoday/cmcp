package session

import (
	"math"
	"regexp"
	"strconv"
	"unicode"
	"unicode/utf8"

	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
)

// CIDSet reports whether a contact id is known (present in Space.Contacts, or known to the server).
type CIDSet func(cid int64) bool

// CIDsFromContacts builds a CIDSet from a merged Space.Contacts document. With no document
// (nil) every cid is accepted, because the client cannot know.
func CIDsFromContacts(doc any) CIDSet {
	cm, ok := doc.(map[string]any)
	if !ok {
		return nil
	}
	m, ok := cm["contacts"].(map[string]any)
	if !ok {
		return nil
	}
	return func(cid int64) bool { _, ok := m[strconv.FormatInt(cid, 10)]; return ok }
}

// Argument limits (spec 4.2).
const (
	DefaultTextMax = 160
	MaxPosAbs      = 1e13
	DefaultMaxList = 32
)

var idRE = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

// ValidateArgs checks args against a verb's argument specs (spec 4.2) and returns the
// normalised map to send (integers as int64 so they marshal as 3, not 3.0). Unknown arguments are
// ignored and dropped (spec 11.1). known, when non-nil, decides `cid` arguments. The server
// re-validates everything; client-side validation exists to avoid pointless sends.
func ValidateArgs(spec msg.CommandSpec, args map[string]any, known CIDSet) (map[string]any, error) {
	out := map[string]any{}
	for name, as := range spec.Args {
		v, present := args[name]
		if !present || v == nil {
			if as.IsRequired() {
				return nil, &ArgError{name, "missing"}
			}
			continue
		}
		nv, err := checkArg(as, v, known)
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

func fnum(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func checkArg(as msg.ArgSpec, v any, known CIDSet) (any, error) {
	switch as.Type {
	case "int", "cid":
		f, ok := toFloat(v)
		if !ok || f != math.Trunc(f) {
			return nil, argErr("not an integer")
		}
		if as.Min != nil && f < *as.Min {
			return nil, argErr("below minimum " + fnum(*as.Min))
		}
		if as.Max != nil && f > *as.Max {
			return nil, argErr("above maximum " + fnum(*as.Max))
		}
		if as.Type == "cid" && known != nil && !known(int64(f)) {
			return nil, argErr("no such contact")
		}
		return int64(f), nil
	case "number":
		f, ok := toFloat(v)
		if !ok {
			return nil, argErr("not a number")
		}
		if as.Min != nil && f < *as.Min {
			return nil, argErr("below minimum " + fnum(*as.Min))
		}
		if as.Max != nil && f > *as.Max {
			return nil, argErr("above maximum " + fnum(*as.Max))
		}
		return f, nil
	case "bool":
		b, ok := v.(bool)
		if !ok {
			return nil, argErr("not a boolean")
		}
		return b, nil
	case "id":
		s, ok := v.(string)
		if !ok || !idRE.MatchString(s) {
			return nil, argErr("not an id ([A-Za-z0-9_.-]{1,64})")
		}
		return s, nil
	case "text":
		s, ok := v.(string)
		if !ok {
			return nil, argErr("not a string")
		}
		max := as.MaxLen
		if max <= 0 {
			max = DefaultTextMax
		}
		if utf8.RuneCountInString(s) > max {
			return nil, argErr("too long")
		}
		for _, r := range s {
			if unicode.IsControl(r) {
				return nil, argErr("control character")
			}
		}
		return s, nil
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
	case "pos":
		a, ok := v.([]any)
		if !ok || len(a) != 3 {
			return nil, argErr("position must be [x,y,z]")
		}
		out := make([]any, 3)
		for i, e := range a {
			f, ok := toFloat(e)
			if !ok || math.Abs(f) > MaxPosAbs {
				return nil, argErr("position component out of range")
			}
			out[i] = f
		}
		return out, nil
	case "list":
		a, ok := v.([]any)
		if !ok {
			return nil, argErr("not a list")
		}
		max := as.MaxItems
		if max <= 0 {
			max = DefaultMaxList
		}
		if len(a) > max {
			return nil, argErr("too many items")
		}
		if as.Items == nil {
			return nil, argErr("list without item spec")
		}
		out := make([]any, len(a))
		for i, e := range a {
			nv, err := checkArg(*as.Items, e, known)
			if err != nil {
				return nil, argErr("item " + strconv.Itoa(i) + ": " + err.Error())
			}
			out[i] = nv
		}
		return out, nil
	}
	return nil, argErr("unknown argument type " + as.Type)
}
