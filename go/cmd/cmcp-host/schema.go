package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

// schemaSet is a small JSON Schema (2020-12 subset) validator, stdlib only. It supports exactly the
// keywords the CMCP schemas use: type, properties, required, additionalProperties, propertyNames, items,
// minItems/maxItems, enum, const, pattern, minimum/maximum/exclusiveMinimum, minLength/maxLength,
// oneOf/anyOf/allOf, $ref ($id + JSON pointer fragments, $defs). Unknown keywords are ignored.
type schemaSet struct {
	docs map[string]any // $id (and file name) -> parsed document
	mu   sync.Mutex
	res  map[string]*regexp.Regexp
}

func loadSchemas(dir string) (*schemaSet, error) {
	ents, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil || len(ents) == 0 {
		return nil, fmt.Errorf("no schemas in %s", dir)
	}
	s := &schemaSet{docs: map[string]any{}, res: map[string]*regexp.Regexp{}}
	for _, p := range ents {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		var doc any
		if err := json.Unmarshal(b, &doc); err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		m, ok := doc.(map[string]any)
		if !ok {
			continue
		}
		if id, _ := m["$id"].(string); id != "" {
			s.docs[id] = doc
		}
		s.docs[filepath.Base(p)] = doc
	}
	return s, nil
}

// findSchemasDir looks for the repository's schemas directory (it holds layout-pack.json).
func findSchemasDir(hint string) string {
	var cands []string
	if hint != "" {
		cands = append(cands, hint)
	}
	if e := os.Getenv("CMCP_SCHEMAS"); e != "" {
		cands = append(cands, e)
	}
	starts := []string{}
	if wd, err := os.Getwd(); err == nil {
		starts = append(starts, wd)
	}
	if ex, err := os.Executable(); err == nil {
		starts = append(starts, filepath.Dir(ex))
	}
	for _, st := range starts {
		d := st
		for i := 0; i < 8; i++ {
			cands = append(cands, filepath.Join(d, "schemas"))
			d = filepath.Dir(d)
		}
	}
	for _, c := range cands {
		if _, err := os.Stat(filepath.Join(c, "layout-pack.json")); err == nil {
			return c
		}
	}
	return ""
}

// Validate checks instance against the schema document named name (e.g. "layout-pack.json").
// It returns up to 20 messages.
func (s *schemaSet) Validate(name string, inst any) []string {
	doc, ok := s.docs[name]
	if !ok {
		return []string{"unknown schema " + name}
	}
	v := &validator{s: s, root: doc}
	v.check(doc, inst, "$")
	if len(v.errs) > 20 {
		return v.errs[:20]
	}
	return v.errs
}

type validator struct {
	s     *schemaSet
	root  any
	errs  []string
	depth int
}

func (v *validator) fail(path, f string, a ...any) {
	if len(v.errs) < 50 {
		v.errs = append(v.errs, path+": "+fmt.Sprintf(f, a...))
	}
}

func (s *schemaSet) re(p string) *regexp.Regexp {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.res[p]; ok {
		return r
	}
	r, err := regexp.Compile(p)
	if err != nil {
		r = nil
	}
	s.res[p] = r
	return r
}

func (v *validator) resolve(ref string) (any, any, bool) {
	uri, frag, _ := strings.Cut(ref, "#")
	doc := v.root
	if uri != "" {
		d, ok := v.s.docs[uri]
		if !ok {
			d, ok = v.s.docs[uri[strings.LastIndex(uri, "/")+1:]]
		}
		if !ok {
			return nil, nil, false
		}
		doc = d
	}
	cur := doc
	if frag != "" {
		for _, part := range strings.Split(strings.TrimPrefix(frag, "/"), "/") {
			part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
			m, ok := cur.(map[string]any)
			if !ok {
				return nil, nil, false
			}
			cur, ok = m[part]
			if !ok {
				return nil, nil, false
			}
		}
	}
	return cur, doc, true
}

func typeOK(t string, x any) bool {
	switch t {
	case "object":
		_, ok := x.(map[string]any)
		return ok
	case "array":
		_, ok := x.([]any)
		return ok
	case "string":
		_, ok := x.(string)
		return ok
	case "boolean":
		_, ok := x.(bool)
		return ok
	case "null":
		return x == nil
	case "number":
		_, ok := x.(float64)
		return ok
	case "integer":
		f, ok := x.(float64)
		return ok && f == float64(int64(f))
	}
	return false
}

func (v *validator) check(sch any, x any, path string) {
	if b, ok := sch.(bool); ok {
		if !b {
			v.fail(path, "not allowed")
		}
		return
	}
	m, ok := sch.(map[string]any)
	if !ok {
		return
	}
	v.depth++
	defer func() { v.depth-- }()
	if v.depth > 64 {
		v.fail(path, "schema nesting too deep")
		return
	}
	if ref, ok := m["$ref"].(string); ok {
		target, doc, ok := v.resolve(ref)
		if !ok {
			v.fail(path, "unresolvable $ref %s", ref)
		} else {
			old := v.root
			v.root = doc
			v.check(target, x, path)
			v.root = old
		}
	}
	if t, ok := m["type"]; ok {
		okT := false
		switch tt := t.(type) {
		case string:
			okT = typeOK(tt, x)
		case []any:
			for _, e := range tt {
				if s, _ := e.(string); typeOK(s, x) {
					okT = true
				}
			}
		}
		if !okT {
			v.fail(path, "expected type %v", t)
			return
		}
	}
	if c, ok := m["const"]; ok && !jsonEq(c, x) {
		v.fail(path, "must equal %v", c)
	}
	if e, ok := m["enum"].([]any); ok {
		found := false
		for _, c := range e {
			if jsonEq(c, x) {
				found = true
			}
		}
		if !found {
			v.fail(path, "value %v not in enum", x)
		}
	}
	switch xv := x.(type) {
	case string:
		if p, ok := m["pattern"].(string); ok {
			if r := v.s.re(p); r != nil && !r.MatchString(xv) {
				v.fail(path, "does not match pattern %s", p)
			}
		}
		n := len([]rune(xv))
		if l, ok := m["minLength"].(float64); ok && float64(n) < l {
			v.fail(path, "shorter than %v", l)
		}
		if l, ok := m["maxLength"].(float64); ok && float64(n) > l {
			v.fail(path, "longer than %v", l)
		}
	case float64:
		if l, ok := m["minimum"].(float64); ok && xv < l {
			v.fail(path, "below minimum %v", l)
		}
		if l, ok := m["maximum"].(float64); ok && xv > l {
			v.fail(path, "above maximum %v", l)
		}
		if l, ok := m["exclusiveMinimum"].(float64); ok && xv <= l {
			v.fail(path, "not above %v", l)
		}
	case []any:
		if l, ok := m["minItems"].(float64); ok && float64(len(xv)) < l {
			v.fail(path, "fewer than %v items", l)
		}
		if l, ok := m["maxItems"].(float64); ok && float64(len(xv)) > l {
			v.fail(path, "more than %v items", l)
		}
		if it, ok := m["items"]; ok {
			for i, e := range xv {
				v.check(it, e, fmt.Sprintf("%s[%d]", path, i))
			}
		}
	case map[string]any:
		props, _ := m["properties"].(map[string]any)
		if req, ok := m["required"].([]any); ok {
			for _, r := range req {
				if k, _ := r.(string); k != "" {
					if _, has := xv[k]; !has {
						v.fail(path, "missing required %q", k)
					}
				}
			}
		}
		for k, val := range xv {
			if pn, ok := m["propertyNames"]; ok {
				v.check(pn, k, path+"{"+k+"}")
			}
			if ps, ok := props[k]; ok {
				v.check(ps, val, path+"."+k)
			} else if ap, ok := m["additionalProperties"]; ok {
				v.check(ap, val, path+"."+k)
			}
		}
	}
	if subs, ok := m["allOf"].([]any); ok {
		for _, s := range subs {
			v.check(s, x, path)
		}
	}
	if subs, ok := m["anyOf"].([]any); ok {
		any1 := false
		for _, s := range subs {
			if v.sub(s, x, path) {
				any1 = true
				break
			}
		}
		if !any1 {
			v.fail(path, "matches none of anyOf")
		}
	}
	if subs, ok := m["oneOf"].([]any); ok {
		n := 0
		for _, s := range subs {
			if v.sub(s, x, path) {
				n++
			}
		}
		if n != 1 {
			v.fail(path, "matches %d of oneOf (want 1)", n)
		}
	}
}

// sub reports whether x validates against s without recording errors.
func (v *validator) sub(s, x any, path string) bool {
	save := v.errs
	v.errs = nil
	v.check(s, x, path)
	ok := len(v.errs) == 0
	v.errs = save
	return ok
}

func jsonEq(a, b any) bool {
	ab, _ := json.Marshal(a)
	bb, _ := json.Marshal(b)
	return string(ab) == string(bb)
}
