package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const root = `xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"`

func write(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func exec(args ...string) (int, string, string) {
	var o, e bytes.Buffer
	c := run(args, &o, &e)
	return c, o.String(), e.String()
}

const good = `<svg ` + root + ` viewBox="0 0 100 50" data-size-m="20" data-id="t1">
<g id="hull"><rect x="10" y="10" width="80" height="30" fill="#889" data-zone="hull" data-tint="1 - @Space.Damage.Stat:hull.cur / @Space.Damage.Stat:hull.max"/>
<circle id="glow:lamp" cx="20" cy="25" r="8" fill="#fa0"/></g></svg>`

func TestExitCodes(t *testing.T) {
	d := t.TempDir()
	g := write(t, d, "good.svg", good)
	cases := []struct {
		name string
		args []string
		code int
		out  string // substring of stdout
		err  string // substring of stderr
	}{
		{"ok", []string{g}, 0, `"id": "t1"`, ""},
		{"opacity zero group skipped", []string{write(t, d, "o0.svg", `<svg viewBox="0 0 9 9" data-size-m="1"><g><g opacity="0"><rect width="5" height="5"/></g><rect width="2" height="2"/></g></svg>`), "-compact"}, 0, `"id":"o0"`, ""},
		{"flags after file", []string{g, "-compact"}, 0, `"zone":"hull"`, ""},
		{"no args", nil, 1, "", "exactly one input"},
		{"two files", []string{g, g}, 1, "", "exactly one input"},
		{"missing file", []string{filepath.Join(d, "nope.svg")}, 1, "", "no such file"},
		{"bad flag", []string{"-nope", g}, 1, "", "flag provided but not defined"},
		{"invalid svg", []string{write(t, d, "bad.svg", `<svg viewBox="0 0 1 1"><blink/></svg>`)}, 2, "", "bad.svg:1: error: unsupported element <blink>"},
		{"not xml", []string{write(t, d, "x.svg", `hello`)}, 2, "", "error"},
		{"limit", []string{"-max-input", "50", g}, 3, "", "input is"},
		{"strict with warnings", []string{"-strict", write(t, d, "w.svg", `<svg viewBox="0 0 9 9" data-size-m="1"><g><rect width="5" height="5"/><text>x</text></g></svg>`)}, 5, "", "--strict"},
		{"warning without strict", []string{write(t, d, "w2.svg", `<svg viewBox="0 0 9 9" data-size-m="1"><g><rect width="5" height="5"/><text>x</text></g></svg>`)}, 0, `"rect"`, "warning: text is not supported"},
		{"quiet", []string{"-q", write(t, d, "w3.svg", `<svg viewBox="0 0 9 9" data-size-m="1"><g><rect width="5" height="5"/><text>x</text></g></svg>`)}, 0, "", ""},
		{"check ok", []string{"-check", g}, 0, "", "check: ok"},
		{"check glow outside", []string{"-check", write(t, d, "go.svg", `<svg viewBox="0 0 100 50" data-size-m="1"><g><rect x="1" y="1" width="30" height="30" fill="#fff"/><circle data-glow="far" cx="900" cy="900" r="3" fill="#fa0"/></g></svg>`)}, 4, "", "glow far adds no light"},
		{"check zone invisible", []string{"-check", write(t, d, "zi.svg", `<svg viewBox="0 0 100 50" data-size-m="1"><g><rect x="1" y="1" width="30" height="30" fill="#fff"/><rect x="60" y="1" width="9" height="9" fill="none" data-zone="void"/></g></svg>`)}, 4, "", "zone void tints no pixels"},
		{"check unknown token", []string{"-check", write(t, d, "tk.svg", `<svg viewBox="0 0 100 50" data-size-m="1"><g><rect x="1" y="1" width="30" height="30" data-fill="@color.nope"/></g></svg>`)}, 4, "", "unresolvable token"},
		{"check empty frame", []string{"-check", write(t, d, "em.svg", `<svg viewBox="0 0 100 50" data-size-m="1"><g><rect x="500" y="500" width="30" height="30" fill="#fff"/></g></svg>`)}, 4, "", "coverage 0"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, out, errs := exec(c.args...)
			if code != c.code {
				t.Fatalf("exit %d, want %d\nstdout: %s\nstderr: %s", code, c.code, out, errs)
			}
			if !strings.Contains(out, c.out) {
				t.Errorf("stdout lacks %q: %s", c.out, out)
			}
			if !strings.Contains(errs, c.err) {
				t.Errorf("stderr lacks %q: %s", c.err, errs)
			}
		})
	}
}

func TestOutputFileAndPNG(t *testing.T) {
	d := t.TempDir()
	g := write(t, d, "good.svg", good)
	out := filepath.Join(d, "sub", "x.json")
	os.MkdirAll(filepath.Dir(out), 0o755)
	code, stdout, errs := exec("-o", out, "-png", filepath.Join(d, "png"), "-scale", "2", g)
	if code != 0 || stdout != "" {
		t.Fatalf("exit %d stdout %q stderr %s", code, stdout, errs)
	}
	b, err := os.ReadFile(out)
	if err != nil || !json.Valid(b) {
		t.Fatalf("output file: %v %s", err, b)
	}
	for _, name := range []string{"good.png", "good-damaged.png"} {
		fi, err := os.Stat(filepath.Join(d, "png", name))
		if err != nil || fi.Size() < 100 {
			t.Errorf("%s missing or empty: %v", name, err)
		}
	}
}

const views = `<svg ` + root + ` viewBox="0 0 200 50" data-size-m="20" data-id="vv">
<g data-view="side" data-viewbox="0 0 100 50"><rect x="5" y="5" width="80" height="30" fill="#889"/></g>
<g data-view="top" data-viewbox="100 0 100 50"><rect x="105" y="5" width="80" height="30" fill="#889"/></g></svg>`

func TestViews(t *testing.T) {
	d := t.TempDir()
	v := write(t, d, "v.svg", views)
	code, out, errs := exec("-list-views", v)
	if code != 0 || out != "side\ntop\n" {
		t.Fatalf("list-views: %d %q %s", code, out, errs)
	}
	code, out, _ = exec("-views", "top,side", "-default-view", "top", v)
	var m map[string]any
	json.Unmarshal([]byte(out), &m)
	if code != 0 || m["view"] != "top" || len(m["views"].(map[string]any)) != 2 {
		t.Fatalf("views: %d %s", code, out)
	}
	code, out, _ = exec("-view", "side", v)
	m = map[string]any{}
	json.Unmarshal([]byte(out), &m)
	if code != 0 || m["views"] != nil || m["viewBox"] == nil {
		t.Fatalf("view: %d %s", code, out)
	}
	if code, _, errs := exec("-view", "rear", v); code != 2 || !strings.Contains(errs, "side, top") {
		t.Fatalf("unknown view: %d %s", code, errs)
	}
	if code, _, errs := exec("-check", v); code != 0 {
		t.Fatalf("check views: %d %s", code, errs)
	}
}

func TestStdin(t *testing.T) {
	r, w, _ := os.Pipe()
	w.WriteString(good)
	w.Close()
	old := os.Stdin
	os.Stdin = r
	defer func() { os.Stdin = old }()
	if code, out, errs := exec("-"); code != 0 || !strings.Contains(out, `"t1"`) {
		t.Fatalf("stdin: %d %s %s", code, out, errs)
	}
}
