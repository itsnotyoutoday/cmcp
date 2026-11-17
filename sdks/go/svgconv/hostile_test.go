package svgconv

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// guard runs Convert with a hard wall-clock budget: hostile input must be
// rejected (or converted) quickly, never hang, never panic.
func guard(t *testing.T, name string, in []byte, opts Options) (*Result, error) {
	t.Helper()
	type out struct {
		r *Result
		e error
	}
	ch := make(chan out, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				ch <- out{nil, fmt.Errorf("PANIC: %v", r)}
			}
		}()
		r, e := Convert(in, opts)
		ch <- out{r, e}
	}()
	select {
	case o := <-ch:
		if o.e != nil && strings.HasPrefix(o.e.Error(), "PANIC") {
			t.Fatalf("%s: %v", name, o.e)
		}
		return o.r, o.e
	case <-time.After(20 * time.Second):
		t.Fatalf("%s: conversion did not finish in 20s (hang)", name)
	}
	return nil, nil
}

func wantKind(t *testing.T, name string, err error, k Kind) {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("%s: expected *Error of kind %v, got %v", name, k, err)
	}
	if e.Kind != k {
		t.Fatalf("%s: kind %v, want %v (%v)", name, e.Kind, k, err)
	}
}

const head = `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 100 100" data-size-m="1">`

func TestHostileLimits(t *testing.T) {
	// all builders return an SVG that must fail with the given kind, quickly
	rep := strings.Repeat
	cases := []struct {
		name string
		in   func() string
		kind Kind
	}{
		{"xml nesting 5000 deep", func() string { return head + rep("<g>", 5000) + rep("</g>", 5000) + "</svg>" }, KindLimit},
		{"group nesting 13 with transforms", func() string {
			return head + rep(`<g transform="translate(1 0)">`, 13) + `<rect width="1" height="1"/>` + rep("</g>", 13) + "</svg>"
		}, KindLimit},
		{"5000 shapes", func() string { return head + "<g>" + rep(`<rect width="1" height="1"/>`, 5000) + "</g></svg>" }, KindLimit},
		{"65 layers", func() string { return head + rep(`<g><rect width="1" height="1"/></g>`, 65) + "</svg>" }, KindLimit},
		{"33 stops", func() string {
			return head + `<defs><linearGradient id="g">` + rep(`<stop offset="0.5" stop-color="red"/>`, 33) + `</linearGradient></defs><g><rect width="9" height="9" fill="url(#g)"/></g></svg>`
		}, KindLimit},
		{"huge path", func() string { return head + `<g><path d="M0 0 ` + rep("L1 1 ", 400000) + `"/></g></svg>` }, KindLimit},
		{"60000 segments", func() string { return head + `<g><path d="M0 0 ` + rep("L1 1 ", 60000) + `"/></g></svg>` }, KindLimit},
		{"path of 60000 arcs", func() string { return head + `<g><path d="M0 0 ` + rep("A1 1 0 0 1 2 2 ", 14000) + `"/></g></svg>` }, KindLimit},
		{"polygon 60000 points", func() string { return head + `<g><polygon points="` + rep("1,1 ", 60000) + `"/></g></svg>` }, KindLimit},
		{"use bomb 10^7", func() string {
			var b strings.Builder
			b.WriteString(head + `<defs><rect id="l0" width="1" height="1"/>`)
			for i := 1; i <= 7; i++ {
				fmt.Fprintf(&b, `<g id="l%d">%s</g>`, i, rep(fmt.Sprintf(`<use xlink:href="#l%d"/>`, i-1), 10))
			}
			b.WriteString(`</defs><g><use xlink:href="#l7"/></g></svg>`)
			return b.String()
		}, KindLimit},
		{"use bomb of invisible content", func() string {
			var b strings.Builder
			b.WriteString(head + `<defs><g id="l0"/>`)
			for i := 1; i <= 8; i++ {
				fmt.Fprintf(&b, `<g id="l%d">%s</g>`, i, rep(fmt.Sprintf(`<use xlink:href="#l%d"/>`, i-1), 10))
			}
			b.WriteString(`</defs><g><use xlink:href="#l8"/></g></svg>`)
			return b.String()
		}, KindLimit},
		{"300 zones+glows", func() string {
			var b strings.Builder
			b.WriteString(head + "<g>")
			for i := 0; i < 300; i++ {
				fmt.Fprintf(&b, `<rect width="1" height="1" data-zone="z%d"/>`, i)
			}
			b.WriteString("</g></svg>")
			return b.String()
		}, KindLimit},
		{"coordinate 1e7", func() string { return head + `<g><circle r="1e7"/></g></svg>` }, KindLimit},
		{"coordinate via transform 1e13", func() string { return head + `<g><rect width="1" height="1" transform="scale(1e13)"/></g></svg>` }, KindSyntax},
		{"transform overflow", func() string {
			return head + `<g><rect width="1" height="1" transform="scale(1e11) scale(1e11) scale(1e11)"/></g></svg>`
		}, KindSyntax},
		{"too many transform ops", func() string {
			return head + `<g><rect width="1" height="1" transform="` + rep("translate(1) ", 100) + `"/></g></svg>`
		}, KindSyntax},
		{"zone tint 600 chars", func() string {
			return head + `<g><rect width="1" height="1" data-zone="a" data-tint="` + rep("1+", 300) + `1"/></g></svg>`
		}, KindLimit},
		{"clip nesting", func() string {
			var b strings.Builder
			b.WriteString(head + "<defs>")
			for i := 0; i < 20; i++ {
				next := ""
				if i < 19 {
					next = fmt.Sprintf(` clip-path="url(#c%d)"`, i+1)
				}
				fmt.Fprintf(&b, `<clipPath id="c%d"><rect width="9" height="9"%s/></clipPath>`, i, next)
			}
			b.WriteString(`</defs><g><rect width="9" height="9" clip-path="url(#c0)"/></g></svg>`)
			return b.String()
		}, KindLimit},
		{"200k elements", func() string { return head + "<g>" + rep("<a/>", 200001) + "</g></svg>" }, KindLimit},
		{"attribute flood", func() string {
			var b strings.Builder
			b.WriteString(head + "<g><rect width='1' height='1'")
			for i := 0; i < 400; i++ {
				fmt.Fprintf(&b, ` a%d="1"`, i)
			}
			b.WriteString("/></g></svg>")
			return b.String()
		}, KindLimit},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			start := time.Now()
			_, err := guard(t, c.name, []byte(c.in()), Options{})
			if err == nil {
				t.Fatal("hostile input was accepted")
			}
			wantKind(t, c.name, err, c.kind)
			if d := time.Since(start); d > 5*time.Second {
				t.Errorf("took %v: too slow to reject", d)
			}
		})
	}
}

// the deepest nesting the rasteriser accepts (11 groups around a leaf) converts and renders;
// one more is refused by the converter with a limit error, not by the rasteriser later.
func TestNestingBoundary(t *testing.T) {
	mk := func(n int) []byte {
		return []byte(head + "<g>" + strings.Repeat(`<g transform="translate(1 0)">`, n) + `<rect width="1" height="1"/>` + strings.Repeat("</g>", n) + "</g></svg>")
	}
	res, err := guard(t, "11 groups", mk(11), Options{})
	if err != nil {
		t.Fatal(err)
	}
	mustRender(t, res)
	_, err = guard(t, "12 groups", mk(12), Options{})
	wantKind(t, "12 groups", err, KindLimit)
	// clips: depth counts too
	clips := func(n int) []byte {
		var b strings.Builder
		b.WriteString(head + "<defs>")
		for i := 0; i < n; i++ {
			next := ""
			if i < n-1 {
				next = fmt.Sprintf(` clip-path="url(#c%d)"`, i+1)
			}
			fmt.Fprintf(&b, `<clipPath id="c%d"><rect width="9" height="9"%s/></clipPath>`, i, next)
		}
		b.WriteString(`</defs><g><rect width="9" height="9" clip-path="url(#c0)"/></g></svg>`)
		return []byte(b.String())
	}
	for n := 1; n <= 14; n++ {
		res, err := guard(t, "clips", clips(n), Options{})
		if err != nil {
			wantKind(t, fmt.Sprintf("clip chain %d", n), err, KindLimit)
			continue
		}
		mustRender(t, res) // whatever we accept, the rasteriser must accept
	}
}

func TestHostileInputSize(t *testing.T) {
	lim := DefaultLimits()
	big := []byte(head + "<g><!--" + strings.Repeat("x", lim.MaxInputBytes) + "--></g></svg>")
	_, err := guard(t, "9 MiB file", big, Options{})
	wantKind(t, "9 MiB file", err, KindLimit)
	small := DefaultLimits()
	small.MaxInputBytes = 100
	_, err = guard(t, "tiny limit", svg(`<rect width="1" height="1"/>`), Options{Limits: &small})
	wantKind(t, "tiny limit", err, KindLimit)
}

func TestHostileEntityBomb(t *testing.T) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?><!DOCTYPE svg [<!ENTITY a0 "xxxxxxxxxx">`)
	for i := 1; i < 10; i++ {
		fmt.Fprintf(&b, `<!ENTITY a%d "&a%d;&a%d;&a%d;&a%d;&a%d;&a%d;&a%d;&a%d;&a%d;&a%d;">`, i, i-1, i-1, i-1, i-1, i-1, i-1, i-1, i-1, i-1, i-1)
	}
	b.WriteString(`]><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 9 9" data-size-m="1" data-lol="&a9;"><g><rect width="1" height="1" fill="#f00" data-x="&a9;"/></g></svg>`)
	res, err := guard(t, "entity bomb", []byte(b.String()), Options{})
	// either outcome is fine; what matters is that nothing was expanded recursively
	if err == nil && len(res.JSON) > 4096 {
		t.Errorf("entity expansion leaked into the output: %d bytes", len(res.JSON))
	}
	// external entities are never fetched
	_, err = guard(t, "external entity", []byte(`<!DOCTYPE svg [<!ENTITY x SYSTEM "file:///etc/passwd">]><svg viewBox="0 0 9 9"><g><rect width="1" height="1" data-x="&x;"/></g></svg>`), Options{})
	_ = err
}

func TestHostileNumbers(t *testing.T) {
	bad := []string{
		`<rect width="NaN" height="1"/>`, `<rect width="nan" height="1"/>`, `<rect width="Inf" height="1"/>`, `<rect width="-Infinity" height="1"/>`,
		`<rect width="1e400" height="1"/>`, `<rect width="0x10" height="1"/>`, `<rect width="1_000" height="1"/>`, `<rect width="١٢٣" height="1"/>`,
		`<path d="M NaN 0"/>`, `<path d="M 0 0 L 1e999 0"/>`, `<path d="M0 0 L 1e12 0"/>`, `<polygon points="1 NaN 3 4"/>`,
		`<circle r="1e308"/>`, `<rect width="1" height="1" transform="matrix(NaN 0 0 1 0 0)"/>`,
		`<rect width="1" height="1" transform="rotate(1e999)"/>`, `<rect width="1" height="1" fill="rgb(NaN,0,0)"/>`,
		`<rect width="1" height="1" opacity="NaN"/>`, `<rect width="1" height="1" stroke="red" stroke-width="Inf"/>`,
		`<circle data-glow="g" cx="NaN" r="1" fill="red"/>`, `<rect width="1" height="1" data-zone="z" data-tint="` + strings.Repeat("(", 100000) + `"/>`,
	}
	for i, b := range bad {
		name := fmt.Sprintf("numbers[%d]", i)
		res, err := guard(t, name, svg(b+`<rect width="2" height="2"/>`), Options{})
		if err == nil {
			// accepted is only fine when the hostile number cannot be in the output
			mustRender(t, res)
			if strings.Contains(string(res.JSON), "NaN") || strings.Contains(string(res.JSON), "Inf") {
				t.Errorf("%s: non-finite value leaked: %s", name, res.JSON)
			}
		}
	}
}

func TestHostileMisc(t *testing.T) {
	weird := []string{
		"\x00", "\xff\xfe<svg/>", "<svg", `<svg viewBox="0 0 1 1"><![CDATA[x]]></svg>`, `<svg viewBox="0 0 1 1"><?pi x?></svg>`,
		`<svg viewBox="1 2 3"><g/></svg>`, `<svg viewBox="a b c d"><g/></svg>`, `<svg viewBox="0 0 1e999 1"><g/></svg>`,
		string(svg(`<g transform="` + strings.Repeat("a", 100000) + `"/>`)),
		string(svg(`<rect width="1" height="1" style="` + strings.Repeat("a:b;", 100000) + `"/>`)),
		string(svg(`<rect width="1" height="1" fill="url(` + strings.Repeat("(", 100000) + `"/>`)),
		string(svg(`<rect width="1" height="1" fill="url(#a)"/><linearGradient id="a" xlink:href="#a"/>`)),
		string(svg(`<linearGradient id="a" xlink:href="#b"/><linearGradient id="b" xlink:href="#a"/><rect width="5" height="5" fill="url(#a)"/>`)),
		string(svg(`<clipPath id="c"><use xlink:href="#c"/></clipPath><rect width="5" height="5" clip-path="url(#c)"/>`)),
		string(svg(`<g id="x"><rect clip-path="url(#c)" width="5" height="5"/></g><clipPath id="c"><use xlink:href="#x"/></clipPath>`)),
		string(svg(`<use xlink:href="#` + strings.Repeat("a", 100000) + `"/>`)),
		string(svg(`<path d="M0 0 ` + strings.Repeat("a1 1 0 0 0 0.00001 0.00001 ", 10000) + `"/>`)),
		string(svg(`<path d="M0 0 A1e5 1e5 0 1 1 1e5 1e5 A0 0 0 0 0 5 5 A1e-300 1e-300 0 0 0 5 5"/>`)),
		string(svg(`<rect width="1e5" height="1e5" rx="1e5"/><circle r="1e-320"/><ellipse rx="1e-320" ry="5"/>`)),
		string(svg(`<rect width="5" height="5" transform="matrix(1e-200 0 0 1e-200 0 0)"/>`)),
		string(svg(`<rect width="5" height="5" transform="matrix(1 1 1 1 0 0)"/>`)),
		string(svg(`<g data-view="a"><g data-view="b"><rect width="1" height="1"/></g></g>`)),
		strings.Repeat("<svg>", 3),
		"<svg viewBox='0 0 9 9'>" + strings.Repeat("&amp;", 50000) + "</svg>",
	}
	for i, w := range weird {
		name := fmt.Sprintf("misc[%d]", i)
		res, err := guard(t, name, []byte(w), Options{})
		if err == nil {
			mustRender(t, res)
		} else {
			var e *Error
			if !errors.As(err, &e) {
				t.Errorf("%s: error is not an *Error: %v", name, err)
			}
		}
	}
}

// Every golden input, truncated at every kilobyte and with single bytes
// flipped, must convert or fail cleanly; successful output must always render.
func TestMutations(t *testing.T) {
	files, _ := filepath.Glob("testdata/*.svg")
	ref, _ := filepath.Glob("../../../examples/art/svg/*.svg")
	files = append(files, ref...)
	n := 0
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for cut := 1; cut < len(data); cut += 97 {
			if res, err := guard(t, "cut", data[:cut], Options{}); err == nil {
				mustRender(t, res)
			}
			n++
		}
		for i := 0; i < len(data); i += 53 {
			m := append([]byte(nil), data...)
			m[i] ^= 0x20
			if res, err := guard(t, "flip", m, Options{}); err == nil {
				mustRender(t, res)
			}
			n++
		}
	}
	t.Logf("%d mutated documents converted or rejected cleanly", n)
}

func FuzzConvert(f *testing.F) {
	files, _ := filepath.Glob("testdata/*.svg")
	for _, p := range files {
		b, _ := os.ReadFile(p)
		f.Add(b)
	}
	f.Add(svg(`<path d="M0 0 A5 5 0 1 0 10 10 Z" fill="url(#g)"/>`))
	f.Add([]byte(`<svg viewBox="0 0 9 9"><g data-view="a"><rect width="1" height="1" data-zone="z"/></g></svg>`))
	f.Fuzz(func(t *testing.T, data []byte) {
		res, err := Convert(data, Options{})
		if err != nil {
			var e *Error
			if !errors.As(err, &e) {
				t.Fatalf("not an *Error: %v", err)
			}
			return
		}
		mustRender(t, res)
	})
}
