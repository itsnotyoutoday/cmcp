// Package schema embeds the CMCP JSON Schemas (a copy of ../../schemas, kept in sync by sync.sh and a
// test) and validates documents against them with a small stdlib-only JSON Schema (draft 2020-12)
// subset validator. Only the keywords the CMCP schemas use are supported; an unsupported
// keyword in a schema is reported by Compile, not silently ignored.
//
// Packs, sprites, recipes and sound packs are validated with it at load time (package pack), and
// the tests of every other package use it to prove their messages match the schemas.
package schema

import (
	"embed"
	"encoding/json"
	"fmt"
	"math"
	"path"
	"regexp"
	"sort"
	"strings"
	"sync"
)

//go:embed files/*.json files/v2/*.json
var files embed.FS

// Set is a collection of compiled schemas that can reference one another by $id.
type Set struct {
	byID   map[string]map[string]any
	byName map[string]string // file name -> $id
	res    map[string]*regexp.Regexp
	mu     sync.Mutex
}

var (
	defaultOnce sync.Once
	defaultSet  *Set
)

// Default returns the set of all embedded CMCP schemas.
func Default() *Set {
	defaultOnce.Do(func() {
		s := NewSet()
		for _, n := range append(FileNames(), FileNamesV2()...) {
			raw, _ := files.ReadFile("files/" + n)
			if err := s.AddJSON(n, raw); err != nil {
				panic("schema: embedded " + n + ": " + err.Error())
			}
		}
		defaultSet = s
	})
	return defaultSet
}

// File returns the bytes of an embedded schema file (used by the drift test).
func File(name string) ([]byte, error) { return files.ReadFile("files/" + name) }

// FileNames lists the embedded protocol 1 files (the top level of files/).
func FileNames() []string {
	ents, _ := files.ReadDir("files")
	var out []string
	for _, e := range ents {
		if !e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out
}

// FileNamesV2 lists the embedded protocol 2 files as "v2/<name>" (a copy of ../../schemas/v2). A v2 schema is
// registered and validated under that name: Validate("v2/cobra.scope.json", doc).
func FileNamesV2() []string {
	ents, _ := files.ReadDir("files/v2")
	var out []string
	for _, e := range ents {
		out = append(out, "v2/"+e.Name())
	}
	return out
}

// V2Schema returns the schema file name (relative to schemas/, e.g. "v2/cobra.scope.json" or "cobra.bye.json") that
// validates package pkg in protocol 2, per schemas/v2/index.json; "" when the index does not list it.
func V2Schema(pkg string) string {
	raw, err := files.ReadFile("files/v2/index.json")
	if err != nil {
		return ""
	}
	var idx struct {
		Packages map[string]struct {
			Schema string `json:"schema"`
		} `json:"packages"`
	}
	if json.Unmarshal(raw, &idx) != nil {
		return ""
	}
	return idx.Packages[pkg].Schema
}

// NewSet returns an empty set.
func NewSet() *Set {
	return &Set{byID: map[string]map[string]any{}, byName: map[string]string{}, res: map[string]*regexp.Regexp{}}
}

// AddJSON registers a schema document under its file name and its $id (if it has one).
func (s *Set) AddJSON(name string, raw []byte) error {
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return err
	}
	id, _ := doc["$id"].(string)
	if id == "" {
		return nil // index.json and the widget catalogue are not schemas
	}
	if err := s.check(doc, name); err != nil {
		return err
	}
	s.byID[id] = doc
	s.byName[name] = id
	return nil
}

var supported = map[string]bool{
	"$schema": true, "$id": true, "$ref": true, "$defs": true, "title": true, "description": true, "default": true, "format": true,
	"type": true, "properties": true, "required": true, "additionalProperties": true, "propertyNames": true,
	"items": true, "minItems": true, "maxItems": true, "minimum": true, "maximum": true, "exclusiveMinimum": true,
	"pattern": true, "maxLength": true, "enum": true, "const": true, "anyOf": true, "oneOf": true, "allOf": true, "minProperties": true, "maxProperties": true, "dependentRequired": true, "if": true, "then": true, "else": true, "not": true,
	"deprecated": true, "examples": true,
}

func (s *Set) check(v any, where string) error {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			switch k {
			case "properties", "$defs":
				for pk, pv := range e.(map[string]any) {
					if err := s.check(pv, where+"/"+k+"/"+pk); err != nil {
						return err
					}
				}
				continue
			case "enum", "const", "default", "examples", "required", "dependentRequired":
				continue
			}
			if !supported[k] {
				return fmt.Errorf("%s: unsupported keyword %q", where, k)
			}
			if err := s.check(e, where+"/"+k); err != nil {
				return err
			}
		}
	case []any:
		for i, e := range x {
			if err := s.check(e, fmt.Sprintf("%s/%d", where, i)); err != nil {
				return err
			}
		}
	}
	return nil
}

// Error is one validation failure.
type Error struct {
	Path string // JSON pointer of the offending instance
	Msg  string
}

func (e Error) Error() string { return e.Path + ": " + e.Msg }

// Validate checks instance (decoded with encoding/json into any) against the schema stored
// under a file name (such as "layout-pack.json") or $id. It returns every failure found (up to 20).
func (s *Set) Validate(name string, instance any) []Error {
	id := name
	if m, ok := s.byName[name]; ok {
		id = m
	}
	root, ok := s.byID[id]
	if !ok {
		return []Error{{"", "unknown schema " + name}}
	}
	v := &run{set: s, base: id}
	v.validate(root, id, instance, "")
	return v.errs
}

// ValidateJSON decodes raw and validates it.
func (s *Set) ValidateJSON(name string, raw []byte) []Error {
	var inst any
	if err := json.Unmarshal(raw, &inst); err != nil {
		return []Error{{"", "not JSON: " + err.Error()}}
	}
	return s.Validate(name, inst)
}

type run struct {
	set  *Set
	base string
	errs []Error
}

func (r *run) fail(path, format string, a ...any) {
	if len(r.errs) < 20 {
		r.errs = append(r.errs, Error{path, fmt.Sprintf(format, a...)})
	}
}

func (r *run) rx(p string) *regexp.Regexp {
	r.set.mu.Lock()
	defer r.set.mu.Unlock()
	if re, ok := r.set.res[p]; ok {
		return re
	}
	re, err := regexp.Compile(p)
	if err != nil {
		re = nil
	}
	r.set.res[p] = re
	return re
}

// resolve turns a $ref relative to the current document id into (document id, schema node).
func (r *run) resolve(cur, ref string) (string, any) {
	docID, frag := ref, ""
	if i := strings.IndexByte(ref, '#'); i >= 0 {
		docID, frag = ref[:i], ref[i+1:]
	}
	if docID == "" {
		docID = cur
	} else if !strings.Contains(docID, "://") {
		docID = path.Join(path.Dir(strings.TrimPrefix(cur, "https://")), docID)
		docID = "https://" + docID
	}
	doc := r.set.byID[docID]
	if doc == nil {
		return docID, nil
	}
	var node any = doc
	if frag != "" {
		for _, p := range strings.Split(strings.TrimPrefix(frag, "/"), "/") {
			m, ok := node.(map[string]any)
			if !ok {
				return docID, nil
			}
			node = m[p]
		}
	}
	return docID, node
}

func typeOf(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case float64:
		if x == math.Trunc(x) && !math.IsInf(x, 0) {
			return "integer"
		}
		return "number"
	case string:
		return "string"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	}
	return "?"
}

func typeMatches(want string, v any) bool {
	got := typeOf(v)
	return got == want || (want == "number" && got == "integer")
}

func jsonEq(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func (r *run) valid(sch any, doc string, inst any) bool {
	sub := &run{set: r.set, base: r.base}
	sub.validate(sch, doc, inst, "")
	return len(sub.errs) == 0
}

func (r *run) validate(sch any, doc string, inst any, p string) {
	m, ok := sch.(map[string]any)
	if !ok {
		if b, isBool := sch.(bool); isBool && !b {
			r.fail(p, "schema false")
		}
		return
	}
	if ref, ok := m["$ref"].(string); ok {
		d, n := r.resolve(doc, ref)
		if n == nil {
			r.fail(p, "unresolved $ref %s", ref)
			return
		}
		r.validate(n, d, inst, p)
		// siblings of $ref are allowed in 2020-12; fall through
	}
	if t, ok := m["type"]; ok {
		okT := false
		switch tt := t.(type) {
		case string:
			okT = typeMatches(tt, inst)
		case []any:
			for _, e := range tt {
				if s, _ := e.(string); typeMatches(s, inst) {
					okT = true
				}
			}
		}
		if !okT {
			r.fail(p, "type: want %v, got %s", t, typeOf(inst))
			return
		}
	}
	if c, ok := m["const"]; ok && !jsonEq(c, inst) {
		r.fail(p, "const: want %v", c)
	}
	if e, ok := m["enum"].([]any); ok {
		found := false
		for _, x := range e {
			if jsonEq(x, inst) {
				found = true
				break
			}
		}
		if !found {
			r.fail(p, "enum: %v not in %v", inst, e)
		}
	}
	switch x := inst.(type) {
	case float64:
		if v, ok := m["minimum"].(float64); ok && x < v {
			r.fail(p, "minimum %v: got %v", v, x)
		}
		if v, ok := m["maximum"].(float64); ok && x > v {
			r.fail(p, "maximum %v: got %v", v, x)
		}
		if v, ok := m["exclusiveMinimum"].(float64); ok && x <= v {
			r.fail(p, "exclusiveMinimum %v: got %v", v, x)
		}
	case string:
		if v, ok := m["maxLength"].(float64); ok && float64(len([]rune(x))) > v {
			r.fail(p, "maxLength %v", v)
		}
		if pat, ok := m["pattern"].(string); ok {
			re := r.rx(pat)
			if re == nil {
				r.fail(p, "bad pattern %q", pat)
			} else if !re.MatchString(x) {
				r.fail(p, "pattern %s: %q", pat, trunc(x))
			}
		}
	case []any:
		if v, ok := m["minItems"].(float64); ok && float64(len(x)) < v {
			r.fail(p, "minItems %v", v)
		}
		if v, ok := m["maxItems"].(float64); ok && float64(len(x)) > v {
			r.fail(p, "maxItems %v", v)
		}
		if it, ok := m["items"]; ok {
			for i, e := range x {
				r.validate(it, doc, e, fmt.Sprintf("%s/%d", p, i))
			}
		}
	case map[string]any:
		if req, ok := m["required"].([]any); ok {
			for _, k := range req {
				if _, has := x[k.(string)]; !has {
					r.fail(p, "required: %q missing", k)
				}
			}
		}
		if v, ok := m["minProperties"].(float64); ok && float64(len(x)) < v {
			r.fail(p, "minProperties %v", v)
		}
		if v, ok := m["maxProperties"].(float64); ok && float64(len(x)) > v {
			r.fail(p, "maxProperties %v", v)
		}
		if dr, ok := m["dependentRequired"].(map[string]any); ok {
			for trig, reqs := range dr {
				if _, has := x[trig]; has {
					for _, k := range reqs.([]any) {
						if _, ok := x[k.(string)]; !ok {
							r.fail(p, "dependentRequired: %q needs %q", trig, k)
						}
					}
				}
			}
		}
		props, _ := m["properties"].(map[string]any)
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			v := x[k]
			cp := p + "/" + k
			if ps, ok := props[k]; ok {
				r.validate(ps, doc, v, cp)
			} else if ap, ok := m["additionalProperties"]; ok {
				switch a := ap.(type) {
				case bool:
					if !a {
						r.fail(cp, "additional property not allowed")
					}
				default:
					r.validate(a, doc, v, cp)
				}
			}
			if pn, ok := m["propertyNames"]; ok {
				r.validate(pn, doc, k, cp+"#name")
			}
		}
	}
	if a, ok := m["anyOf"].([]any); ok {
		any1 := false
		for _, s := range a {
			if r.valid(s, doc, inst) {
				any1 = true
				break
			}
		}
		if !any1 {
			r.fail(p, "anyOf: no alternative matches")
		}
	}
	if a, ok := m["allOf"].([]any); ok {
		for _, s := range a {
			r.validate(s, doc, inst, p)
		}
	}
	if a, ok := m["oneOf"].([]any); ok {
		n := 0
		for _, s := range a {
			if r.valid(s, doc, inst) {
				n++
			}
		}
		if n != 1 {
			r.fail(p, "oneOf: %d alternatives match", n)
		}
	}
	if ifs, ok := m["if"]; ok {
		if r.valid(ifs, doc, inst) {
			if th, ok := m["then"]; ok {
				r.validate(th, doc, inst, p)
			}
		} else if el, ok := m["else"]; ok {
			r.validate(el, doc, inst, p)
		}
	}
	if n, ok := m["not"]; ok {
		if r.valid(n, doc, inst) {
			r.fail(p, "not: the instance matches a forbidden schema")
		}
	}
}

func trunc(s string) string {
	if len(s) > 60 {
		return s[:60] + "..."
	}
	return s
}
