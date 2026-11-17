package svgconv

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/itsnotyoutoday/cmcp/sdks/go/raster"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// theme tokens used when a test renders the output (the reference theme).
var testTokens = map[string]string{
	"color.bg": "#06080c", "color.panel": "#0e1218", "color.text": "#e8e0d0", "color.dim": "#7a8a9a",
	"color.accent": "#ff9900", "color.accent2": "#33ccff", "color.ok": "#66dd88", "color.warn": "#ffcc33", "color.alert": "#ff3030",
}

var tokRe = regexp.MustCompile(`"@([a-z][a-z0-9_.]*)"`)

func resolve(js []byte) []byte {
	return tokRe.ReplaceAllFunc(js, func(m []byte) []byte {
		if v, ok := testTokens[string(m[2:len(m)-1])]; ok {
			return []byte(`"` + v + `"`)
		}
		return []byte(`"#ff00ff"`)
	})
}

// mustRender asserts the contract of the whole tool: whatever the converter
// emits, the real rasteriser accepts and renders.
func mustRender(t testing.TB, res *Result) {
	t.Helper()
	if !json.Valid(res.JSON) {
		t.Fatalf("output is not valid JSON")
	}
	for _, b := range res.Bodies() {
		spr, err := raster.ParseJSON(resolve(b.JSON), nil)
		if err != nil {
			t.Fatalf("rasteriser rejects view %q: %v", b.Name, err)
		}
		vw, vh := b.ViewBox[2]*2, b.ViewBox[3]*2
		f := math.Min(1, math.Min(4000/math.Max(vw, vh), math.Sqrt(float64(1<<20)/(vw*vh))))
		w, h := int(vw*f), int(vh*f)
		z := map[string]float64{}
		for _, id := range b.Zones {
			z[id] = 1
		}
		if _, err := spr.Render(max(w, 1), max(h, 1), &raster.Params{Zones: z}, nil); err != nil {
			t.Fatalf("render view %q: %v", b.Name, err)
		}
	}
}

func warnText(ws []Warning) string {
	var b strings.Builder
	for _, w := range ws {
		b.WriteString(w.String() + "\n")
	}
	return b.String()
}

func golden(t *testing.T, path string, got []byte) {
	t.Helper()
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./svgconv -update)", err)
	}
	if !bytes.Equal(want, got) {
		t.Errorf("%s differs from the converter output (run go test ./svgconv -update and review the diff):\n--- want\n%s\n--- got\n%s", path, want, got)
	}
}

func TestGolden(t *testing.T) {
	files, _ := filepath.Glob("testdata/*.svg")
	if len(files) < 6 {
		t.Fatalf("expected at least 6 golden inputs, found %d", len(files))
	}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".svg")
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			res, err := Convert(data, Options{})
			if err != nil {
				t.Fatal(err)
			}
			golden(t, "testdata/"+name+".golden.json", res.JSON)
			golden(t, "testdata/"+name+".golden.warnings", []byte(warnText(res.Warnings)))
			mustRender(t, res)
			// deterministic: a second run is byte-identical
			res2, _ := Convert(data, Options{})
			if !bytes.Equal(res.JSON, res2.JSON) {
				t.Error("two conversions of the same file differ")
			}
		})
	}
}

// The reference ships shipped in examples/ are exactly what the converter produces now.
func TestReferenceShips(t *testing.T) {
	for _, c := range []struct{ svg, json string }{
		{"../../../examples/art/svg/halcyon-cruiser.svg", "../../../examples/packs/fspace-art/sprites/halcyon.json"},
		{"../../../examples/art/svg/reaver-warbird.svg", "../../../examples/packs/fspace-art/sprites/reaver.json"},
	} {
		data, err := os.ReadFile(c.svg)
		if err != nil {
			t.Fatal(err)
		}
		res, err := Convert(data, Options{})
		if err != nil {
			t.Fatalf("%s: %v", c.svg, err)
		}
		if len(res.Warnings) != 0 {
			t.Errorf("%s: reference art must convert without warnings, got:\n%s", c.svg, warnText(res.Warnings))
		}
		want, err := os.ReadFile(c.json)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(want, res.JSON) {
			t.Errorf("%s is stale: re-run svg2sprite on %s", c.json, c.svg)
		}
		mustRender(t, res)
	}
}

func svg(body string) []byte {
	return []byte(`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" xmlns:inkscape="http://www.inkscape.org/namespaces/inkscape" viewBox="0 0 100 100" data-size-m="10"><g id="L">` + body + `</g></svg>`)
}

func TestErrors(t *testing.T) {
	cases := []struct {
		name string
		in   string
		kind Kind
		sub  string
		line int
	}{
		{"no viewBox", `<svg xmlns="http://www.w3.org/2000/svg"><g/></svg>`, KindSyntax, "viewBox", 1},
		{"zero viewBox", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 0 5"><g/></svg>`, KindSyntax, "viewBox", 1},
		{"not svg", `<html/>`, KindSyntax, "not <svg>", 1},
		{"malformed", `<svg viewBox="0 0 1 1"><g></svg>`, KindSyntax, "malformed", 0},
		{"empty", ``, KindSyntax, "", 0},
		{"unknown element", "<svg viewBox='0 0 9 9'>\n<g>\n<blink/>\n</g></svg>", KindUnsupported, "<blink>", 3},
		{"nested svg", string(svg(`<svg/>`)), KindUnsupported, "nested", 1},
		{"bad colour", string(svg(`<rect width="5" height="5" fill="chartreusey"/>`)), KindSyntax, "bad colour", 1},
		{"bad path start", string(svg(`<path d="L 1 1"/>`)), KindSyntax, "must start with M", 1},
		{"bad path number", string(svg(`<path d="M 1 1 L 2"/>`)), KindSyntax, "bad number", 1},
		{"bad arc flag", string(svg(`<path d="M0 0 A1 1 0 2 0 5 5"/>`)), KindSyntax, "arc flag", 1},
		{"unknown path command", string(svg(`<path d="M0 0 X 1 1"/>`)), KindSyntax, "unknown path command", 1},
		{"bad transform", string(svg(`<rect width="5" height="5" transform="wobble(3)"/>`)), KindSyntax, "unknown transform", 1},
		{"NaN attribute", string(svg(`<rect width="NaN" height="5"/>`)), KindSyntax, "bad width", 1},
		{"Inf attribute", string(svg(`<rect width="Infinity" height="5"/>`)), KindSyntax, "bad width", 1},
		{"overflow attribute", string(svg(`<rect width="1e999" height="5"/>`)), KindSyntax, "bad width", 1},
		{"relative unit", string(svg(`<rect width="5em" height="5"/>`)), KindSyntax, "bad width", 1},
		{"coordinate limit", string(svg(`<rect x="2000000" width="5" height="5"/>`)), KindLimit, "exceeds", 0},
		{"bad zone id", string(svg(`<rect width="5" height="5" data-zone="Bad-Id"/>`)), KindMarker, "zone id", 1},
		{"glow not circle", string(svg(`<rect width="5" height="5" data-glow="x"/>`)), KindMarker, "<circle>", 1},
		{"glow twice", string(svg(`<circle data-glow="x" r="2" fill="red"/><circle data-glow="x" r="2" fill="red"/>`)), KindMarker, "twice", 1},
		{"glow no fill", string(svg(`<circle data-glow="x" r="2" fill="none"/>`)), KindMarker, "fill colour", 1},
		{"bad token", string(svg(`<rect width="5" height="5" data-fill="@Bad Token"/>`)), KindMarker, "token", 1},
		{"bad view name", `<svg viewBox="0 0 9 9"><g data-view="Side"><rect width="1" height="1"/></g></svg>`, KindMarker, "view name", 1},
		{"zone mismatch", `<svg viewBox="0 0 9 9" data-size-m="1"><g data-view="a"><rect width="1" height="1" data-zone="z1"/></g><g data-view="b"><rect width="1" height="1" data-zone="z2"/></g></svg>`, KindMarker, "zone ids differ", 0},
		{"glow mismatch", `<svg viewBox="0 0 9 9" data-size-m="1"><g data-view="a"><rect width="1" height="1"/><circle data-glow="g" r="1" fill="red"/></g><g data-view="b"><rect width="1" height="1"/></g></svg>`, KindMarker, "glow ids differ", 0},
		{"clip units", `<svg viewBox="0 0 9 9"><defs><clipPath id="c" clipPathUnits="objectBoundingBox"><rect width="1" height="1"/></clipPath></defs><g><rect width="5" height="5" clip-path="url(#c)"/></g></svg>`, KindUnsupported, "clipPathUnits", 1},
		{"clip target", string(svg(`<rect width="5" height="5" clip-path="url(#nope)"/>`)), KindSyntax, "not a <clipPath>", 1},
		{"use missing", string(svg(`<use xlink:href="#nope"/>`)), KindSyntax, "does not exist", 1},
		{"use recursion", string(svg(`<g id="a"><use xlink:href="#a"/></g>`)), KindUnsupported, "recursively", 1},
		{"bad gradient ref", string(svg(`<rect width="5" height="5" fill="url(#zz)"/>`)), KindSyntax, "not a gradient", 1},
		{"bad stroke-width", string(svg(`<rect width="5" height="5" stroke="red" stroke-width="-2"/>`)), KindSyntax, "stroke-width", 1},
		{"bad preserveAspectRatio", `<svg viewBox="0 0 9 9" preserveAspectRatio="foo"><g/></svg>`, KindSyntax, "preserveAspectRatio", 1},
		{"bad data-size-m", `<svg viewBox="0 0 9 9" data-size-m="-3"><g/></svg>`, KindMarker, "data-size-m", 1},
		{"bad kind", `<svg viewBox="0 0 9 9" data-kind="dreadnought"><g/></svg>`, KindMarker, "kind", 1},
		{"bad id", `<svg viewBox="0 0 9 9" data-id="a b"><g/></svg>`, KindMarker, "sprite id", 0},
		{"entity undefined", `<svg viewBox="0 0 9 9" data-x="&bogus;"><g/></svg>`, KindSyntax, "malformed", 1},
		{"encoding", `<?xml version="1.0" encoding="UTF-16"?><svg viewBox="0 0 9 9"/>`, KindSyntax, "", 0},
		{"no content", `<svg viewBox="0 0 9 9" data-size-m="1"><g/></svg>`, KindMarker, "no drawable content", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err := Convert([]byte(c.in), Options{})
			if err == nil {
				t.Fatalf("expected an error, got a sprite:\n%s", res.JSON)
			}
			var e *Error
			if !errors.As(err, &e) {
				t.Fatalf("not an *Error: %v", err)
			}
			if e.Kind != c.kind {
				t.Errorf("kind %v, want %v (%v)", e.Kind, c.kind, err)
			}
			if !strings.Contains(e.Msg, c.sub) {
				t.Errorf("message %q lacks %q", e.Msg, c.sub)
			}
			if c.line > 0 && e.Line != c.line {
				t.Errorf("line %d, want %d (%v)", e.Line, c.line, err)
			}
		})
	}
}

func TestWarnings(t *testing.T) {
	cases := []struct{ name, in, sub string }{
		{"dash", `<path d="M0 0 L9 9" stroke="red" stroke-dasharray="2 1"/>`, "stroke-dasharray"},
		{"filter", `<rect width="5" height="5" filter="url(#b)"/>`, "filter"},
		{"filter css", `<rect width="5" height="5" style="filter:blur(2px)"/>`, "filter"},
		{"mask", `<rect width="5" height="5" mask="url(#m)"/>`, "mask"},
		{"text", `<text x="1" y="2">hi</text><rect width="5" height="5"/>`, "text is not supported"},
		{"tspan", `<text><tspan>a</tspan></text><rect width="5" height="5"/>`, "text is not supported"},
		{"image", `<image href="x.png"/><rect width="5" height="5"/>`, "<image> is not supported"},
		{"pattern", `<pattern id="p"/><rect width="5" height="5"/>`, "<pattern>"},
		{"symbol", `<symbol id="s"/><rect width="5" height="5"/>`, "<symbol>"},
		{"marker", `<path d="M0 0 L9 9" stroke="red" marker-end="url(#a)"/>`, "marker-end"},
		{"style sheet", `<style>.a{fill:red}</style><rect width="5" height="5"/>`, "<style>"},
		{"class", `<rect class="a" width="5" height="5"/>`, "class="},
		{"external use", `<use xlink:href="other.svg#x"/><rect width="5" height="5"/>`, "external"},
		{"script", `<script>alert(1)</script><rect width="5" height="5"/>`, "<script>"},
		{"blend", `<rect width="5" height="5" style="mix-blend-mode:multiply"/>`, "mix-blend-mode"},
		{"odd points", `<polygon points="0,0 5,5 9,0 7"/>`, "odd number"},
		{"pattern fill", `<pattern id="p"/><rect width="5" height="5" fill="url(#p)"/><rect width="5" height="5"/>`, "pattern fill"},
		{"token alpha", `<rect width="5" height="5" data-fill="@color.ok" fill-opacity="0.5"/>`, "token colour"},
		{"foreign", `<foo:bar xmlns:foo="urn:x"/><rect width="5" height="5"/>`, "foreign-namespace"},
		{"clip rule", `<rect width="5" height="5" clip-path="inset(2px)"/>`, "clip-path"},
		{"focal", `<defs><radialGradient id="r" fx="10%"><stop offset="0" stop-color="red"/><stop offset="1" stop-color="blue"/></radialGradient></defs><circle r="5" cx="5" cy="5" fill="url(#r)"/>`, "focal"},
		{"singular", `<rect width="5" height="5" transform="scale(0)"/><rect width="5" height="5"/>`, "singular"},
		{"empty clip", `<defs><clipPath id="c"><text>x</text></clipPath></defs><rect width="5" height="5" clip-path="url(#c)"/><rect width="5" height="5"/>`, "clipped away"},
		{"dup id", `<rect id="a" width="5" height="5"/><rect id="a" width="5" height="5"/>`, "duplicate id"},
		{"outside view", ``, ""},
	}
	for _, c := range cases {
		if c.sub == "" {
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			res, err := Convert(svg(c.in), Options{})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(warnText(res.Warnings), c.sub) {
				t.Errorf("no warning containing %q; got:\n%s", c.sub, warnText(res.Warnings))
			}
			mustRender(t, res)
		})
	}
}

func TestWarningsNoSizeM(t *testing.T) {
	res, err := Convert([]byte(`<svg viewBox="0 0 9 9"><g><rect width="1" height="1"/></g></svg>`), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(warnText(res.Warnings), "size_m") {
		t.Errorf("a ship without data-size-m must warn: %q", warnText(res.Warnings))
	}
}

func TestViewSelection(t *testing.T) {
	data, _ := os.ReadFile("testdata/views.svg")
	res, err := Convert(data, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(res.Views, ",") != "side,top" {
		t.Errorf("views = %v", res.Views)
	}
	res, err = Convert(data, Options{View: "side"})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	json.Unmarshal(res.JSON, &m)
	if _, has := m["views"]; has || m["viewBox"] == nil {
		t.Errorf("--view must give a single-view sprite: %s", res.JSON)
	}
	res, err = Convert(data, Options{Views: []string{"top", "side"}, DefaultView: "side"})
	if err != nil {
		t.Fatal(err)
	}
	json.Unmarshal(res.JSON, &m)
	if m["view"] != "side" {
		t.Errorf("default view = %v", m["view"])
	}
	if _, err := Convert(data, Options{View: "rear"}); err == nil || !strings.Contains(err.Error(), "side, top") {
		t.Errorf("unknown view should list the defined ones: %v", err)
	}
	if _, err := Convert(data, Options{Views: []string{"top"}, DefaultView: "side"}); err == nil {
		t.Error("default view outside the emitted set must fail")
	}
}

func TestOptionsOverride(t *testing.T) {
	res, err := Convert(svg(`<rect width="5" height="5"/>`), Options{ID: "x1", Kind: "station", SizeM: 77})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	json.Unmarshal(res.JSON, &m)
	if m["id"] != "x1" || m["kind"] != "station" || m["size_m"] != 77.0 {
		t.Errorf("overrides ignored: %s", res.JSON)
	}
}

func TestNormalizePath(t *testing.T) {
	cases := []struct{ in, out string }{
		{"M0 0 10 10", "M 0 0 L 10 10"},
		{"m1 1 1 1 1 1", "M 1 1 L 2 2 L 3 3"},
		{"M5 5h5v5h-5z", "M 5 5 H 10 V 10 H 5 Z"},
		{"M1.5.5L-.5-.25", "M 1.5 0.5 L -0.5 -0.25"},
		{"M0 0a5 5 0 1010 0", "M 0 0 A 5 5 0 1 0 10 0"},
		{"M0 0A5 5 0 11 10 0", "M 0 0 A 5 5 0 1 1 10 0"},
		{"M10 10 z l5 0", "M 10 10 Z L 15 10"},
		{"M0 0 C1 1 2 2 3 3 s1 1 2 2", "M 0 0 C 1 1 2 2 3 3 S 4 4 5 5"},
		{"M0.0004 0.0005 L 1.23456 2.00049", "M 0 0.001 L 1.235 2"},
		{"M-0 0", "M 0 0"},
	}
	for _, c := range cases {
		got, _, _, err := normalizePath(c.in, 100, 1e6)
		if err != nil || got != c.out {
			t.Errorf("normalizePath(%q) = %q, %v; want %q", c.in, got, err, c.out)
		}
	}
	for _, bad := range []string{"", "   ", "M", "M 1", "M1 1 L", "m", "M0 0 A1 1 0 5 0 1 1", "M0 0 Z 5 5", "M 1e999 0"} {
		if _, _, _, err := normalizePath(bad, 100, 1e6); err == nil {
			t.Errorf("normalizePath(%q) should fail", bad)
		}
	}
	if _, _, _, err := normalizePath(strings.Repeat("L1 1 ", 200), 100, 1e6); err == nil {
		t.Error("segment limit not enforced")
	}
}

func TestPathBBox(t *testing.T) {
	_, _, bb, err := normalizePath("M0 0 A10 10 0 0 1 20 0", 100, 1e6)
	if err != nil {
		t.Fatal(err)
	}
	if bb.y1-bb.y0 < 9.9 || bb.y1-bb.y0 > 10.1 || bb.x1 < 19.9 {
		t.Errorf("half circle bbox wrong: %+v", bb)
	}
	_, _, bb, _ = normalizePath("M0 0 C0 10 10 10 10 0", 100, 1e6)
	if bb.y1 < 7 || bb.y1 > 8 {
		t.Errorf("cubic bbox wrong: %+v", bb)
	}
}

func TestTransformFormat(t *testing.T) {
	cases := []struct{ in, out string }{
		{"", ""},
		{"translate(3 4)", "translate(3 4)"},
		{"scale(2)", "scale(2)"},
		{"scale(2 3)", "scale(2 3)"},
		{"rotate(30)", "rotate(30)"},
		{"translate(1 1) rotate(90)", "translate(1 1) rotate(90)"},
		{"rotate(90) scale(2)", "rotate(90) scale(2)"},
		{"skewX(45)", "matrix(1 0 1 1 0 0)"},
		{"matrix(1 0 0 1 5 5)", "translate(5 5)"},
		{"scale(1,-1)", "scale(1 -1)"},
		{"rotate(180)", "scale(-1)"},
		{"scale(2) translate(1 0) scale(0.5)", "translate(2 0)"},
	}
	for _, c := range cases {
		m, msg := parseTransform(c.in)
		if msg != "" {
			t.Errorf("%q: %s", c.in, msg)
			continue
		}
		if got := formatTransform(m); got != c.out {
			t.Errorf("%q -> %q, want %q", c.in, got, c.out)
		}
	}
	for _, bad := range []string{"foo", "translate(", "translate(1 2 3)", "rotate(1 2)", "matrix(1 2 3)", "scale()", "translate(a)", "translate 5", "skewX(1 2)"} {
		if _, msg := parseTransform(bad); msg == "" {
			t.Errorf("%q should be rejected", bad)
		}
	}
	// round trip: applying the formatted transform equals the original matrix
	for _, in := range []string{"translate(3 4) rotate(33 5 5) scale(1.5)", "rotate(10) scale(2 3)", "skewY(20) translate(5 5)"} {
		m, _ := parseTransform(in)
		m2, msg := parseTransform(formatTransform(m))
		if msg != "" {
			t.Fatal(msg)
		}
		for i := range m {
			if d := m[i] - m2[i]; d > 1e-5 || d < -1e-5 {
				t.Errorf("%q: matrix differs at %d: %v vs %v", in, i, m, m2)
			}
		}
	}
}

func TestColors(t *testing.T) {
	ok := map[string]string{
		"#fff": "#ffffff", "#FFF": "#ffffff", "#f008": "#ff000088", "#336699": "#336699", "#33669980": "#33669980",
		"red": "#ff0000", "Navy": "#000080", "rgb(255, 0, 0)": "#ff0000", "rgb(100%,0%,50%)": "#ff0080",
		"rgba(0,0,0,0.5)": "#00000080", "rgb(0 0 0 / 50%)": "#00000080", "rebeccapurple": "#663399", "transparent": "#00000000",
		"rgb(300,-5,0)": "#ff0000",
	}
	for in, want := range ok {
		c, good := parseColor(in)
		if !good || c.String() != want {
			t.Errorf("parseColor(%q) = %v %v, want %s", in, c, good, want)
		}
	}
	for _, bad := range []string{"", "#", "#12", "#12345", "#ggg", "chartreusey", "rgb(1,2)", "rgb(a,b,c)", "hsl(0,0%,0%)", "url(#x)"} {
		if _, good := parseColor(bad); good {
			t.Errorf("parseColor(%q) should fail", bad)
		}
	}
	if len(namedColors) != 148 {
		t.Errorf("named colour table has %d entries, want 148 (147 CSS names plus rebeccapurple counted once)", len(namedColors))
	}
}

func TestNumbers(t *testing.T) {
	for in, want := range map[string]float64{"1": 1, "-1.5": -1.5, ".5": 0.5, "1e2": 100, "1E-2": 0.01, "+3": 3, "5.": 5} {
		if v, n, ok := scanNumber(in, 0); !ok || v != want || n != len(in) {
			t.Errorf("scanNumber(%q) = %v %d %v", in, v, n, ok)
		}
	}
	for _, in := range []string{"", "e5", "-", ".", "+.", "NaN", "Inf", "1e999999", "abc"} {
		if _, _, ok := scanNumber(in, 0); ok {
			t.Errorf("scanNumber(%q) should fail", in)
		}
	}
	if _, ok := parseNumber("0x10"); ok {
		t.Error("hex numbers must be rejected")
	}
	if v, ok := parseLength("2.54cm"); !ok || v < 95.9 || v > 96.1 {
		t.Errorf("2.54cm = %v", v)
	}
	if _, ok := parseLength("5%"); ok {
		t.Error("percent length must be rejected")
	}
	if got := fmtNum(1.0005); got != "1.001" && got != "1" && got != "1.0005" {
		t.Errorf("fmtNum = %q", got)
	}
	for in, want := range map[float64]string{0: "0", -0.0001: "0", 1.5: "1.5", 2.0004: "2", 123456.7894: "123456.789", -3: "-3"} {
		if got := fmtNum(in); got != want {
			t.Errorf("fmtNum(%v) = %q want %q", in, got, want)
		}
	}
}

func TestStyleParsing(t *testing.T) {
	m := parseStyle("fill:#f00; stroke : url(#a;b) ; /* c */ opacity:.5 !important;;bad;font-family:'A;B'")
	if m["fill"] != "#f00" || m["stroke"] != "url(#a;b)" || m["opacity"] != ".5" {
		t.Errorf("parseStyle: %v", m)
	}
}

func TestStylePrecedenceAndInheritance(t *testing.T) {
	res, err := Convert(svg(`<g fill="#00f" stroke="#fff" stroke-width="2"><rect width="5" height="5" fill="#f00" style="fill:#0f0"/><rect width="5" height="5"/><rect width="5" height="5" style="fill:none;stroke:none"/></g>`), Options{})
	if err != nil {
		t.Fatal(err)
	}
	s := string(MarshalCompact(res.Sprite))
	for _, want := range []string{`"fill":"#00ff00"`, `"fill":"#0000ff"`, `"width":2`} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %s in %s", want, s)
		}
	}
	if strings.Count(s, `"type":"rect"`) != 2 {
		t.Errorf("the shape with no paint must be dropped: %s", s)
	}
}

func TestEntitiesOneLevel(t *testing.T) {
	in := `<!DOCTYPE svg [<!ENTITY ns "http://www.w3.org/2000/svg"><!ENTITY c "#f00">]><svg xmlns="&ns;" viewBox="0 0 9 9" data-size-m="1"><g><rect width="3" height="3" fill="&c;"/></g></svg>`
	res, err := Convert([]byte(in), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(res.JSON), "#ff0000") {
		t.Errorf("entity not honoured: %s", res.JSON)
	}
	if !strings.Contains(warnText(res.Warnings), "DOCTYPE") {
		t.Error("a DOCTYPE must be mentioned")
	}
}

func TestMarshalStable(t *testing.T) {
	o := Obj{}
	o.Set("b", Num(1.23456))
	o.Set("a", []any{Num(1), Num(2), "x\"<>"})
	o.Set("n", nil)
	got := string(MarshalCompact(o))
	if got != `{"b":1.235,"a":[1,2,"x\"<>"],"n":null}` {
		t.Errorf("compact = %s", got)
	}
	big := make([]any, 200)
	for i := range big {
		big[i] = Num(float64(i) + 0.5)
	}
	var v any
	if err := json.Unmarshal(Marshal(Obj{{"pts", big}}), &v); err != nil {
		t.Errorf("pretty output is not JSON: %v", err)
	}
}

func TestLayersLooseShapes(t *testing.T) {
	in := `<svg viewBox="0 0 9 9" data-size-m="1"><rect width="3" height="3"/><g id="a"><rect width="2" height="2"/></g><circle r="2"/><g id="empty"/></svg>`
	res, err := Convert([]byte(in), Options{})
	if err != nil {
		t.Fatal(err)
	}
	s := string(MarshalCompact(res.Sprite))
	if strings.Count(s, `"shapes"`) != 3 || !strings.Contains(s, `"id":"a"`) {
		t.Errorf("loose shapes must become implicit layers in order: %s", s)
	}
	mustRender(t, res)
}

func TestOpacityRules(t *testing.T) {
	res, err := Convert(svg(`<rect width="5" height="5" fill="red" opacity="0.5"/><rect width="5" height="5" fill="red" stroke="blue" opacity="0.5"/><rect width="5" height="5" fill="red" opacity="0"/><rect width="5" height="5" fill="red" opacity="0.0004"/><rect width="5" height="5" fill="red" data-zone="z" opacity="0"/>`), Options{})
	if err != nil {
		t.Fatal(err)
	}
	s := string(MarshalCompact(res.Sprite))
	if !strings.Contains(s, `"opacity":0.5,`) && !strings.Contains(s, `"opacity":0.5}`) {
		t.Errorf("simple opacity expected: %s", s)
	}
	if !strings.Contains(s, `"type":"group","opacity":0.5,"children":[{"type":"rect"`) {
		t.Errorf("fill+stroke with opacity must wrap in a group (SVG compositing): %s", s)
	}
	if strings.Contains(s, `"opacity":0,`) || strings.Contains(s, `"opacity":0}`) {
		t.Errorf("opacity 0 must never be emitted (the rasteriser reads 0 as 1): %s", s)
	}
	if !strings.Contains(s, `"opacity":0.001`) {
		t.Errorf("tiny opacity must clamp to 0.001: %s", s)
	}
	if !strings.Contains(s, `"fill":"none","zone":"z"`) {
		t.Errorf("an invisible zone region must survive: %s", s)
	}
	mustRender(t, res)
}

func TestZeroMeansOneWorkarounds(t *testing.T) {
	// the rasteriser reads opacity 0, stroke width 0 and glow intensity 0 as "1"; none may be emitted
	res, err := Convert(svg(`<g opacity="0"><rect width="9" height="9"/></g><rect width="3" height="3" fill="#fff" stroke="red" stroke-width="0"/><circle data-glow="g" r="2" fill="#fa0" data-intensity="0"/>`), Options{})
	if err != nil {
		t.Fatal(err)
	}
	s := string(MarshalCompact(res.Sprite))
	for _, bad := range []string{`"opacity":0,`, `"opacity":0}`, `"width":0,`, `"width":0}`, `"intensity":0,`, `"intensity":0}`} {
		if strings.Contains(s, bad) {
			t.Errorf("%s emitted: %s", bad, s)
		}
	}
	if strings.Contains(s, `"stroke"`) {
		t.Errorf("stroke-width 0 must drop the stroke: %s", s)
	}
	if !strings.Contains(warnText(res.Warnings), "intensity 0") {
		t.Errorf("intensity 0 must warn: %s", warnText(res.Warnings))
	}
	mustRender(t, res)
}
