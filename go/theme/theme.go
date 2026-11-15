// Package theme is the shared implementation of theme packs (spec chapter 19): parsing and
// validation (the theme-pack schema plus the limits of 19.10), theme selection and fallback (6.6),
// the closed template language of 19.5, palette recolour on alert changes (19.6), slot resolution
// (19.7) and the cell content area (19.8). Rendering is the clients' job; this package says what a
// valid theme is and what it resolves to, once, for both renderer classes.
package theme

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"

	"github.com/itsnotyoutoday/cmcp/data"
	"github.com/itsnotyoutoday/cmcp/pack"
	"github.com/itsnotyoutoday/cmcp/schema"
	"github.com/itsnotyoutoday/cmcp/textport"
)

// Limits of 19.10.
const (
	MaxFileBytes = 256 << 10
	MaxShapes    = 256
	MaxPoints    = 512
	MaxPathBytes = 8192
	MaxTextChars = 256
	MaxExprChars = 512
)

// Roles are the eight palette roles every set defines (19.3).
var Roles = []string{"p", "s", "t", "q", "x", "r", "k", "bg"}

// Template variables ({name}) and $t locals (19.4, 19.5): closed sets.
var (
	Vars   = []string{"sd", "mode", "hull", "core", "lock", "alert", "ship", "class", "title"}
	Locals = []string{"sd", "mode", "hull", "core", "lock", "alert", "ship", "class", "title", "power"}
)

// Error kinds of Parse (the outcomes of conformance/themes.json: limits).
const (
	KindSchema = "schema" // rejected by theme-pack.json (or not JSON)
	KindLimits = "limits" // schema-valid but rejected by the client's checks
)

// Error is a rejected theme pack.
type Error struct {
	Kind     string
	Problems []string
}

func (e *Error) Error() string {
	if len(e.Problems) == 0 {
		return "theme: " + e.Kind
	}
	return fmt.Sprintf("theme: %s: %s", e.Kind, e.Problems[0])
}

// Pack is a validated theme pack. Doc is the full decoded document for the renderers (generic JSON,
// field names as in chapter 19); the typed fields are the parts the shared logic needs.
type Pack struct {
	Doc     map[string]any
	Raw     []byte
	ID      string
	Version string
	// Scene is the gpu scene size (default 1600 x 900).
	SceneW, SceneH float64
	// Pal maps a set name (normal, red, yellow) to role -> colour.
	Pal map[string]map[string]string
	// Port is the preferred textport (gpu scene units): layout and rectangles.
	PortLayout           textport.Layout
	PortRect, PortExpand textport.Rect
	// PortCompact is the theme's own small rectangle, used only for the player's compact setting.
	PortCompact textport.Rect
	// Log is the LOG toggle's place [x y w h] and its two labels (spec 6.13.1: prominent, in every theme).
	Log                  textport.Rect
	LogShrink, LogExpand string
	Content              textport.Rect
	// Slots are the generic slots and Arrange the per-screen arrangements (19.7).
	Slots   map[string]textport.Rect
	Arrange map[string]map[string]textport.Rect
	// Cell is the cell rendition's margin and nav column (19.8).
	Cell Cell
	// AlertMS is motion.alert_ms (default 800); Calm is motion.calm (default 0.4).
	AlertMS int
	Calm    float64
}

// Cell holds what the shared logic needs of the cell rendition.
type Cell struct {
	Top, Bottom, Left, Right int
	NavItems                 int
	NavWidth                 int
	NavMinCols               int
}

// HasSet reports whether the palette defines a set (for example "yellow").
func (p *Pack) HasSet(name string) bool { _, ok := p.Pal[name]; return ok }

func num(v any, def float64) float64 {
	if f, ok := v.(float64); ok {
		return f
	}
	return def
}

func rect(v any) (textport.Rect, bool) {
	a, ok := v.([]any)
	if !ok || len(a) != 4 {
		return textport.Rect{}, false
	}
	var r textport.Rect
	for i, e := range a {
		f, ok := e.(float64)
		if !ok {
			return r, false
		}
		r[i] = f
	}
	return r, true
}

var roleRef = regexp.MustCompile(`^@[a-z]+$`)

var shapeNeeds = map[string][]string{
	"rect": {"x", "y", "w", "h"}, "elbow": {"corner", "x", "y", "w", "h", "ro", "ri", "bar", "side"},
	"polygon": {"points"}, "polyline": {"points"}, "path": {"d"}, "circle": {"x", "y", "r"},
	"arc": {"x", "y", "r0", "r1", "a0", "a1"}, "line": {"x1", "y1", "x2", "y2"}, "text": {"x", "y", "text", "size"},
}

// Parse validates a theme pack: size, the theme-pack JSON Schema, then the limits and semantic
// rules of 19.10 (palette roles, per-shape required properties, expressions, templates, slot
// containment, the 6.13.1 floors in the gpu port rectangles and in the cell rendition at 80x24 and
// 120x40). It returns *Error with Kind schema or limits; no partial result.
func Parse(raw []byte) (*Pack, error) {
	if len(raw) > MaxFileBytes {
		return nil, &Error{KindLimits, []string{fmt.Sprintf("file is %d bytes (max %d)", len(raw), MaxFileBytes)}}
	}
	tree, err := data.Decode(raw)
	if err != nil {
		return nil, &Error{KindSchema, []string{"not JSON: " + err.Error()}}
	}
	doc, ok := tree.(map[string]any)
	if !ok {
		return nil, &Error{KindSchema, []string{"not an object"}}
	}
	if f, ok := doc["format"].(float64); ok && f > 1 {
		return nil, &Error{KindSchema, []string{"format newer than this client understands"}}
	}
	if errs := schema.Default().Validate("theme-pack.json", tree); len(errs) > 0 {
		var ps []string
		for _, e := range errs {
			ps = append(ps, e.Error())
		}
		return nil, &Error{KindSchema, ps}
	}
	p := &Pack{Doc: doc, Raw: append([]byte(nil), raw...), Pal: map[string]map[string]string{}, Slots: map[string]textport.Rect{}, Arrange: map[string]map[string]textport.Rect{}}
	p.ID, _ = doc["id"].(string)
	p.Version, _ = doc["version"].(string)
	p.SceneW, p.SceneH = 1600, 900
	if sc, ok := doc["scene"].(map[string]any); ok {
		p.SceneW, p.SceneH = num(sc["w"], 1600), num(sc["h"], 900)
	}
	if pal, ok := doc["pal"].(map[string]any); ok {
		for set, roles := range pal {
			m := map[string]string{}
			for r, c := range roles.(map[string]any) {
				m[r], _ = c.(string)
			}
			p.Pal[set] = m
		}
	}
	p.AlertMS, p.Calm = 800, 0.4
	if m, ok := doc["motion"].(map[string]any); ok {
		p.AlertMS = int(num(m["alert_ms"], 800))
		p.Calm = num(m["calm"], 0.4)
	}
	if port, ok := doc["port"].(map[string]any); ok {
		p.PortLayout = textport.Layout("stacked")
		if l, _ := port["layout"].(string); l != "" {
			p.PortLayout = textport.Layout(l)
		}
		p.PortRect, _ = rect(port["rect"])
		p.PortCompact, _ = rect(port["compact"])
		p.PortExpand, _ = rect(port["expanded"])
	}
	if lg, ok := doc["log"].(map[string]any); ok {
		p.Log = textport.Rect{num(lg["x"], 0), num(lg["y"], 0), num(lg["w"], 0), num(lg["h"], 0)}
		if lb, ok := lg["label"].(map[string]any); ok {
			p.LogShrink, _ = lb["shrink"].(string)
			p.LogExpand, _ = lb["expand"].(string)
		}
	}
	if c, ok := doc["content"].(map[string]any); ok {
		p.Content, _ = rect(c["rect"])
	}
	if sl, ok := doc["slots"].(map[string]any); ok {
		for k, v := range sl {
			p.Slots[k], _ = rect(v)
		}
	}
	if ar, ok := doc["arrange"].(map[string]any); ok {
		for scr, v := range ar {
			m := map[string]textport.Rect{}
			if s, ok := v.(map[string]any)["slots"].(map[string]any); ok {
				for k, r := range s {
					m[k], _ = rect(r)
				}
			}
			p.Arrange[scr] = m
		}
	}
	if cell, ok := doc["cell"].(map[string]any); ok {
		if m, ok := cell["margin"].(map[string]any); ok {
			p.Cell.Top, p.Cell.Bottom, p.Cell.Left, p.Cell.Right = int(num(m["top"], 0)), int(num(m["bottom"], 0)), int(num(m["left"], 0)), int(num(m["right"], 0))
		}
		if n, ok := cell["nav"].(map[string]any); ok {
			if items, ok := n["items"].([]any); ok {
				p.Cell.NavItems = len(items)
			}
			p.Cell.NavWidth, p.Cell.NavMinCols = int(num(n["width"], 0)), int(num(n["min_cols"], 100))
		}
	}
	if probs := p.problems(); len(probs) > 0 {
		return nil, &Error{KindLimits, probs}
	}
	return p, nil
}

func (p *Pack) problems() []string {
	var out []string
	add := func(f string, a ...any) { out = append(out, fmt.Sprintf(f, a...)) }
	roles := map[string]bool{}
	for r := range p.Pal["normal"] {
		roles[r] = true
	}
	for name, set := range p.Pal {
		if len(set) != len(roles) {
			add("palette %s defines different roles", name)
			continue
		}
		for r := range set {
			if !roles[r] {
				add("palette %s role %s not in normal", name, r)
			}
		}
	}
	// every @role anywhere (outside pal) names a defined role
	var scan func(v any, path string)
	scan = func(v any, path string) {
		switch x := v.(type) {
		case string:
			if roleRef.MatchString(x) && !roles[x[1:]] {
				add("%s: unknown palette role %s", path, x)
			}
		case []any:
			for i, e := range x {
				scan(e, fmt.Sprintf("%s/%d", path, i))
			}
		case map[string]any:
			for k, e := range x {
				if path == "" && k == "pal" {
					continue
				}
				scan(e, path+"/"+k)
			}
		}
	}
	scan(p.Doc, "")
	shapes, _ := p.Doc["frame"].([]any)
	if len(shapes) > MaxShapes {
		add("%d shapes (max %d)", len(shapes), MaxShapes)
	}
	seen := map[string]bool{}
	for i, s := range shapes {
		sh, _ := s.(map[string]any)
		typ, _ := sh["type"].(string)
		id, _ := sh["id"].(string)
		where := fmt.Sprintf("frame/%d(%s)", i, typ)
		for _, k := range shapeNeeds[typ] {
			if _, ok := sh[k]; !ok {
				add("%s: missing %s", where, k)
			}
		}
		if id != "" {
			if seen[id] {
				add("%s: duplicate id %s", where, id)
			}
			seen[id] = true
		}
		if pts, ok := sh["points"].([]any); ok && len(pts)/2 > MaxPoints {
			add("%s: %d points (max %d)", where, len(pts)/2, MaxPoints)
		}
		if d, ok := sh["d"].(string); ok && len(d) > MaxPathBytes {
			add("%s: path of %d bytes", where, len(d))
		}
		if b, ok := sh["bind"].(map[string]any); ok {
			for prop, ex := range b {
				if err := checkExpr(ex); err != nil {
					add("%s bind.%s: %v", where, prop, err)
				}
			}
		}
		if si, ok := sh["show_if"]; ok {
			if err := checkExpr(si); err != nil {
				add("%s show_if: %v", where, err)
			}
		}
		if typ == "text" {
			if err := checkTemplate(sh["text"]); err != nil {
				add("%s text: %v", where, err)
			}
		}
	}
	if st, ok := p.Doc["status"].([]any); ok {
		for i, s := range st {
			if err := checkTemplate(s.(map[string]any)["text"]); err != nil {
				add("status/%d: %v", i, err)
			}
		}
	}
	// 6.13.1 floors in the preferred gpu rectangles
	if !textport.OK(p.PortRect, p.SceneW, p.SceneH, p.PortLayout, textport.Balanced, false) {
		add("port.rect %v is below the textport floors", p.PortRect)
	}
	if p.PortExpand != (textport.Rect{}) && !textport.OK(p.PortExpand, p.SceneW, p.SceneH, p.PortLayout, textport.Expanded, false) {
		add("port.expanded %v is below the textport floors", p.PortExpand)
	}
	if !textport.OK(p.PortCompact, p.SceneW, p.SceneH, p.PortLayout, textport.Compact, false) {
		add("port.compact %v is below the textport floors", p.PortCompact)
	}
	ext := func(r textport.Rect) float64 {
		if p.PortLayout == textport.Side {
			return r[2]
		}
		return r[3]
	}
	if ext(p.PortCompact) > ext(p.PortRect) {
		add("port.compact is larger than port.rect")
	}
	// the LOG toggle exists, is prominent and stays clear of the expanded textport (6.13.1)
	if p.Log[2] < 80 || p.Log[3] < 28 {
		add("log toggle %vx%v is smaller than 80x28", p.Log[2], p.Log[3])
	}
	if p.Log[0] < 0 || p.Log[1] < 0 || p.Log[0]+p.Log[2] > p.SceneW || p.Log[1]+p.Log[3] > p.SceneH {
		add("log toggle leaves the scene")
	}
	if !strings.Contains(p.LogShrink, "LOG") || !strings.Contains(p.LogExpand, "LOG") {
		add("log labels must contain LOG")
	}
	if e, l := p.PortExpand, p.Log; e != (textport.Rect{}) && !(l[0]+l[2] <= e[0] || e[0]+e[2] <= l[0] || l[1]+l[3] <= e[1] || e[1]+e[3] <= l[1]) {
		add("log toggle is covered by the expanded textport")
	}
	cr := p.Content
	pr := p.PortRect
	if cr != (textport.Rect{}) && !(cr[1]+cr[3] <= pr[1] || cr[0]+cr[2] <= pr[0] || pr[0]+pr[2] <= cr[0]) {
		add("content.rect overlaps port.rect")
	}
	inside := func(name string, r textport.Rect) {
		if cr != (textport.Rect{}) && (r[0] < cr[0] || r[1] < cr[1] || r[0]+r[2] > cr[0]+cr[2] || r[1]+r[3] > cr[1]+cr[3]) {
			add("slot %s %v leaves content.rect", name, r)
		}
	}
	for k, r := range p.Slots {
		inside(k, r)
	}
	for scr, m := range p.Arrange {
		for k, r := range m {
			inside(scr+"/"+k, r)
		}
	}
	// the cell rendition leaves a legal textport at 80x24 and 120x40
	for _, sz := range [][2]int{{80, 24}, {120, 40}} {
		area := p.CellContentArea(sz[0], sz[1])
		for _, lay := range []textport.Layout{textport.Stacked, textport.Side} {
			for _, st := range []textport.State{textport.Compact, textport.Balanced, textport.Large, textport.Expanded} {
				aw, ah := float64(area[2]), float64(area[3])
				tp := textport.Compute(aw, ah, lay, st, 1, true).Textport
				minRows := 8.0
				if st == textport.Compact {
					minRows = textport.CellMinRows
				}
				if !textport.OK(tp, aw, ah, lay, st, true) || tp[2] < 20 || tp[3] < minRows {
					add("cell %dx%d %s %s: textport %v too small", sz[0], sz[1], lay, st, tp)
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

func checkExpr(v any) error {
	s, ok := v.(string)
	if !ok {
		return fmt.Errorf("not a string")
	}
	if len(s) > MaxExprChars {
		return fmt.Errorf("longer than %d", MaxExprChars)
	}
	_, err := pack.ParseExpr(s)
	return err
}

// CellContentArea is the rectangle [x, y, w, h] in cells left for the screen after the theme's
// decoration margins, the nav column (only when the terminal has min_cols columns or more) and the
// real input line (one row). The textport is computed inside it (textport.Compute).
func (p *Pack) CellContentArea(cols, rows int) [4]int {
	navw := 0
	if p.Cell.NavItems > 0 && cols >= p.Cell.NavMinCols {
		navw = p.Cell.NavWidth
	}
	x := p.Cell.Left + navw
	return [4]int{x, p.Cell.Top, cols - x - p.Cell.Right, rows - 1 - p.Cell.Top - p.Cell.Bottom}
}

// Select applies the precedence of 6.6: the player's explicit choice; then, only when "use the
// ship's theme" is on, the console's, the ship's, and the screen's suggestion; then the default.
func Select(choice string, useShipTheme bool, console, ship, suggest, def string) string {
	if choice != "" {
		return choice
	}
	if useShipTheme {
		for _, t := range []string{console, ship, suggest} {
			if t != "" {
				return t
			}
		}
	}
	return def
}

// Status of a theme pack as the client found it (19.10).
const (
	PackOK          = "ok"
	PackInvalid     = "invalid"     // hash, schema or limits
	PackUnavailable = "unavailable" // fetch failed
	PackRefused     = "refused"     // consent
)

// Source of the resolved theme.
const (
	SourcePack    = "pack"
	SourceBuiltin = "builtin"
	SourcePlain   = "plain"
)

// Resolve is the fallback chain of 19.10: the pack when it is usable; else the client's built-in
// theme of the same id; else "plain". It never fails. status maps theme id to a pack status (absent:
// no pack announced); builtin is the set of ids the client ships.
func Resolve(want string, status map[string]string, builtin map[string]bool) (id, source string) {
	if status[want] == PackOK {
		return want, SourcePack
	}
	if builtin[want] {
		return want, SourceBuiltin
	}
	return "plain", SourcePlain
}

// SlotOf classifies a widget into a slot (19.7); "" for widgets with none (the textport is never slotted).
func SlotOf(widget string) string { return slotOf[widget] }

var slotOf = map[string]string{
	"viewscreen": "picture", "portrait": "picture",
	"radar": "plot", "scope": "plot", "sector-map": "plot", "schematic": "plot", "pad-diagram": "plot",
	"bar": "data", "bar-list": "data", "list": "data", "table": "data", "gauge": "data", "graph": "data", "label": "data", "contact-picker": "data",
	"button": "controls", "toggle": "controls", "slider": "controls", "joystick": "controls", "helm-controls": "controls",
	"team-assigner": "controls", "group-picker": "controls", "lights": "controls", "log": "log",
}

// ResolveSlot says where the n-th widget of a kind goes on a screen (19.7), in order:
// arrange[screen].slots["<widget>#<n>"], slots["<slot>#<n>"], slots["<slot>"] when n is 0, else nil
// (the client flows it in the remaining content area).
func (p *Pack) ResolveSlot(screen, widget string, n int) *textport.Rect {
	if r, ok := p.Arrange[screen][fmt.Sprintf("%s#%d", widget, n)]; ok {
		return &r
	}
	cls := slotOf[widget]
	if cls == "" {
		return nil
	}
	if r, ok := p.Slots[fmt.Sprintf("%s#%d", cls, n)]; ok {
		return &r
	}
	if n == 0 {
		if r, ok := p.Slots[cls]; ok {
			return &r
		}
	}
	return nil
}

// Recolour says which palette set an alert shows and how long the ease takes (19.3, 19.6): the red
// set on red alert; the yellow set on yellow alert when the theme has one (hasYellow), else normal;
// otherwise normal. alertMS is motion.alert_ms (default 800); calm mode is 2.5x slower; reduced
// motion switches instantly (0).
func Recolour(alert string, hasYellow, calm, reduced bool, alertMS int) (set string, easeMS int) {
	set = "normal"
	switch {
	case alert == "red":
		set = "red"
	case alert == "yellow" && hasYellow:
		set = "yellow"
	}
	switch {
	case reduced:
		return set, 0
	case calm:
		return set, int(math.Round(float64(alertMS) * 2.5))
	}
	return set, alertMS
}

// Recolour is the method form using the theme's own alert_ms and yellow set.
func (p *Pack) Recolour(alert string, calm, reduced bool) (string, int) {
	return Recolour(alert, p.HasSet("yellow"), calm, reduced, p.AlertMS)
}
