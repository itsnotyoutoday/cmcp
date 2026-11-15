// Package data implements the live-data plane of CMCP (spec 3.2): JSON Merge Patch (RFC 7386)
// and the per-package document store with sequence tracking, epoch checks and resync pacing.
//
// Documents are generic JSON values (map[string]any, []any, float64, string, bool, nil).
// A document published by a Store is IMMUTABLE: merging copies the touched path and shares the
// rest, so a UI goroutine can keep reading an old snapshot while the session writes the next.
package data

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
)

// Decode parses one JSON value. Numbers become float64; non-finite numbers are rejected by
// encoding/json already (1e999 is a range error), which is spec 10.3's "numbers must be finite".
func Decode(raw []byte) (any, error) {
	var v any
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, errors.New("data: trailing JSON")
	}
	return v, nil
}

// MergePatch applies an RFC 7386 merge patch to target and returns the result. Neither
// argument is modified; unchanged subtrees are shared with target.
//
// Objects merge recursively, a null value deletes the key, arrays and scalars replace, and a
// non-object patch replaces the target outright.
func MergePatch(target, patch any) any {
	p, ok := patch.(map[string]any)
	if !ok {
		return patch
	}
	t, _ := target.(map[string]any)
	out := make(map[string]any, len(t)+len(p))
	for k, v := range t {
		out[k] = v
	}
	for k, v := range p {
		if v == nil {
			delete(out, k)
			continue
		}
		out[k] = MergePatch(out[k], v)
	}
	return out
}

// StripNulls removes null object members recursively (merge-patching an empty document does
// this; a full snapshot is "merge into nothing" and so never contains nulls).
func StripNulls(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			if e == nil {
				continue
			}
			out[k] = StripNulls(e)
		}
		return out
	}
	return v
}

// MaxKeys is the per-object key cap of spec 10.3 (contacts and the like).
const MaxKeys = 4096

// OverKeyLimit reports whether any object in v has more than MaxKeys members. Documents are
// shallow keyed maps, so the walk is cheap; it stops descending below depth 6.
func OverKeyLimit(v any) bool { return overKeys(v, 0) }

func overKeys(v any, depth int) bool {
	m, ok := v.(map[string]any)
	if !ok || depth > 6 {
		return false
	}
	if len(m) > MaxKeys {
		return true
	}
	for _, e := range m {
		if overKeys(e, depth+1) {
			return true
		}
	}
	return false
}

// Truncate returns v with every object over MaxKeys cut to its first MaxKeys members in
// sorted key order (deterministic). Used for full snapshots ("excess keys dropped").
func Truncate(v any) any { return truncate(v, 0) }

func truncate(v any, depth int) any {
	m, ok := v.(map[string]any)
	if !ok || depth > 6 {
		return v
	}
	out := make(map[string]any, len(m))
	if len(m) > MaxKeys {
		keys := sortedKeys(m)[:MaxKeys]
		for _, k := range keys {
			out[k] = truncate(m[k], depth+1)
		}
		return out
	}
	for k, e := range m {
		out[k] = truncate(e, depth+1)
	}
	return out
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	// insertion into a sorted slice would be O(n^2); use the stdlib
	sortStrings(keys)
	return keys
}

// Equal reports deep JSON equality (used by tests and the conformance runner).
func Equal(a, b any) bool {
	switch x := a.(type) {
	case nil:
		return b == nil
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case float64:
		y, ok := b.(float64)
		return ok && (x == y || (math.IsNaN(x) && math.IsNaN(y)))
	case string:
		y, ok := b.(string)
		return ok && x == y
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !Equal(x[i], y[i]) {
				return false
			}
		}
		return true
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, e := range x {
			f, ok := y[k]
			if !ok || !Equal(e, f) {
				return false
			}
		}
		return true
	}
	return false
}
