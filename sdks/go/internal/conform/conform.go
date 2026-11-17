// Package conform runs the conformance vectors of ../../conformance against the Go core.
// Run returns one Case per vector so that cmd/cmcp-conform can print a table and go test can
// fail on any failure.
package conform

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Case is the result of one vector.
type Case struct {
	File   string
	Name   string
	Pass   bool
	Detail string
}

// Runner executes the vectors of one file.
type Runner func(root string, raw []byte, rep *Report)

// Report collects results.
type Report struct {
	file  string
	Cases []Case
}

// Pass records a passing vector.
func (r *Report) Pass(name string) {
	r.Cases = append(r.Cases, Case{File: r.file, Name: name, Pass: true})
}

// Fail records a failing vector.
func (r *Report) Fail(name, format string, a ...any) {
	r.Cases = append(r.Cases, Case{File: r.file, Name: name, Detail: fmt.Sprintf(format, a...)})
}

// Check passes when ok, otherwise fails with the detail.
func (r *Report) Check(name string, ok bool, format string, a ...any) {
	if ok {
		r.Pass(name)
	} else {
		r.Fail(name, format, a...)
	}
}

var runners = map[string]Runner{}

func register(file string, r Runner) { runners[file] = r }

// Files lists the runner-backed vector files.
func Files() []string {
	var out []string
	for k := range runners {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Run executes every conformance/*.json under root (the cmcp repository root). A vector file with
// no runner is reported as a failed case "no runner" so a new file can never be silently skipped.
func Run(root string) []Case {
	files, _ := filepath.Glob(filepath.Join(root, "conformance", "*.json"))
	sort.Strings(files)
	var all []Case
	for _, f := range files {
		name := filepath.Base(f)
		rep := &Report{file: name}
		raw, err := os.ReadFile(f)
		if err != nil {
			rep.Fail("read", "%v", err)
			all = append(all, rep.Cases...)
			continue
		}
		run, ok := runners[name]
		if !ok {
			rep.Fail("no runner", "conformance/%s has no runner in internal/conform", name)
		} else {
			func() {
				defer func() {
					if x := recover(); x != nil {
						rep.Fail("panic", "%v", x)
					}
				}()
				run(root, raw, rep)
			}()
		}
		all = append(all, rep.Cases...)
	}
	return all
}

// Summary groups cases by file: name, passed, total.
type Summary struct {
	File          string
	Passed, Total int
}

// Summarize counts per file.
func Summarize(cases []Case) []Summary {
	idx := map[string]*Summary{}
	var order []string
	for _, c := range cases {
		s := idx[c.File]
		if s == nil {
			s = &Summary{File: c.File}
			idx[c.File] = s
			order = append(order, c.File)
		}
		s.Total++
		if c.Pass {
			s.Passed++
		}
	}
	out := make([]Summary, 0, len(order))
	for _, f := range order {
		out = append(out, *idx[f])
	}
	return out
}

// Table renders the summary as the pass/fail table, followed by the failures.
func Table(cases []Case) string {
	var b strings.Builder
	sum := Summarize(cases)
	fmt.Fprintf(&b, "%-26s %7s %7s  %s\n", "vector file", "passed", "total", "result")
	tp, tt := 0, 0
	for _, s := range sum {
		res := "PASS"
		if s.Passed != s.Total {
			res = "FAIL"
		}
		fmt.Fprintf(&b, "%-26s %7d %7d  %s\n", s.File, s.Passed, s.Total, res)
		tp += s.Passed
		tt += s.Total
	}
	res := "PASS"
	if tp != tt {
		res = "FAIL"
	}
	fmt.Fprintf(&b, "%-26s %7d %7d  %s\n", "TOTAL", tp, tt, res)
	for _, c := range cases {
		if !c.Pass {
			fmt.Fprintf(&b, "  FAIL %s: %s: %s\n", c.File, c.Name, c.Detail)
		}
	}
	return b.String()
}

// OK reports whether every case passed.
func OK(cases []Case) bool {
	for _, c := range cases {
		if !c.Pass {
			return false
		}
	}
	return len(cases) > 0
}

// orderedCompact re-emits raw JSON compactly, keys in their given order, UTF-8 unescaped
// (the canonical form of the byte-exact frame vectors).
func orderedCompact(raw json.RawMessage) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var out bytes.Buffer
	var walk func() error
	str := func(s string) {
		var b bytes.Buffer
		e := json.NewEncoder(&b)
		e.SetEscapeHTML(false)
		_ = e.Encode(s)
		out.Write(bytes.TrimRight(b.Bytes(), "\n"))
	}
	walk = func() error {
		t, err := dec.Token()
		if err != nil {
			return err
		}
		switch v := t.(type) {
		case json.Delim:
			if v == '{' {
				out.WriteByte('{')
				first := true
				for dec.More() {
					if !first {
						out.WriteByte(',')
					}
					first = false
					k, _ := dec.Token()
					str(k.(string))
					out.WriteByte(':')
					if err := walk(); err != nil {
						return err
					}
				}
				_, _ = dec.Token()
				out.WriteByte('}')
			} else {
				out.WriteByte('[')
				first := true
				for dec.More() {
					if !first {
						out.WriteByte(',')
					}
					first = false
					if err := walk(); err != nil {
						return err
					}
				}
				_, _ = dec.Token()
				out.WriteByte(']')
			}
		case string:
			str(v)
		case json.Number:
			out.WriteString(v.String())
		case bool:
			if v {
				out.WriteString("true")
			} else {
				out.WriteString("false")
			}
		case nil:
			out.WriteString("null")
		}
		return nil
	}
	if err := walk(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
