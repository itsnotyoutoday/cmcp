// Package theme is the shared implementation of theme packs (spec chapter 19): parsing and
// validation (the theme-pack schema plus the limits of 19.10), theme selection and fallback (6.6),
// the closed template language of 19.5, palette recolour on alert changes (19.6), slot resolution
// (19.7) and the cell content area (19.8). Rendering is the clients' job; this package says what a
// valid theme is and what it resolves to, once, for both renderer classes.
package theme

import (
	"fmt"
	"github.com/itsnotyoutoday/cmcp/sdks/go/ambient"
	"github.com/itsnotyoutoday/cmcp/sdks/go/shake"
	"math"
	"regexp"
	"sort"
	"strings"

	"github.com/itsnotyoutoday/cmcp/sdks/go/data"
	"github.com/itsnotyoutoday/cmcp/sdks/go/pack"
	"github.com/itsnotyoutoday/cmcp/sdks/go/schema"
	"github.com/itsnotyoutoday/cmcp/sdks/go/textport"
)

// Limits of 19.10, per file form.
const (
	MaxGPUBytes      = 256 << 10
	MaxCellBytes     = 64 << 10
	MaxCombinedBytes = 320 << 10
	MaxInlineBytes   = 64 << 10 // a theme file of at most this size may travel inline
	MaxShapes        = 256
	MaxPoints        = 512
	MaxPathBytes     = 8192
	MaxTextChars     = 256
	MaxExprChars     = 512
)

// MaxFileBytes is the largest theme file of any form (the combined file).
const MaxFileBytes = MaxCombinedBytes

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

// File forms (19.1): the combined file, the gpu rendition and the cell rendition.
const (
	FormCombined = "combined"
	FormGPU      = "gpu"
	FormCell     = "cell"
)

// Render classes.
const (
	ClassGPU  = "gpu"
	ClassCell = "cell"
)

// Port is the gpu textport authoring of one layout (side or stacked).
type Port struct {
	Compact, Rect, Expanded textport.Rect
	Content                 textport.Rect
}

// Pack is a validated theme pack in one of its file forms. Doc is the full decoded document for the
// renderers (generic JSON, field names as in chapter 19); the typed fields are what the shared logic needs.
type Pack struct {
	Doc     map[string]any
	Raw     []byte
	ID      string
	Version string
	// Form is the file form (combined, gpu, cell) and Parts the render classes it can serve: gpu when it has
	// a `port`, cell when it has a `cell` part.
	Form  string
	Parts []string
	// SceneW and SceneH are the gpu scene size (default 1600 x 900); Mono is type.mono (default 16).
	SceneW, SceneH, Mono float64
	// Pal maps a set name (normal, red, yellow) to role -> colour.
	Pal map[string]map[string]string
	// Side is the side layout authoring (port, content); Stacked the stacked one. MaxCols is port.max_cols
	// (default 80) and SideText the side the text sits on ("left" by default).
	Side, Stacked Port
	MaxCols       int
	SideText      string
	// Slots and Arrange are the side layout's generic slots and per-screen arrangements (19.7); the stacked
	// block has its own.
	Slots          map[string]textport.Rect
	Arrange        map[string]map[string]textport.Rect
	StackedSlots   map[string]textport.Rect
	StackedArrange map[string]map[string]textport.Rect
	// Log is the LOG toggle's place [x y w h] and labels; AlertControl the alert control's place and label
	// template (6.13.1, 6.15).
	Log                  textport.Rect
	LogShrink, LogExpand string
	AlertControl         textport.Rect
	AlertLabel           string
	// Cell is the typed cell rendition (nil when the file has no cell part).
	Cell *Cell
	// AlertRecolour is the theme's alert_recolour (full|edge|off, default full); AlertPulse its alert_pulse
	// tuning with defaults (red alert pulses by default).
	AlertRecolour string
	AlertPulse    Pulse
	// AlertAmbient is alert_ambient (ship-wide ambience, 6.17.1) and HitShake hit_shake (6.18), defaults applied.
	AlertAmbient Ambient
	HitShake     HitShake
	// AlertMS is motion.alert_ms (default 800); Calm is motion.calm (default 0.4).
	AlertMS int
	Calm    float64

	// Compatibility accessors for the side layout's rectangles.
	PortRect, PortCompact, PortExpand, Content textport.Rect
}

// HasSet reports whether the palette defines a set (for example "yellow").
func (p *Pack) HasSet(name string) bool { _, ok := p.Pal[name]; return ok }

// Serves reports whether the pack carries the part for a render class.
func (p *Pack) Serves(class string) bool {
	for _, c := range p.Parts {
		if c == class {
			return true
		}
	}
	return false
}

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

func rectMap(v any) map[string]textport.Rect {
	out := map[string]textport.Rect{}
	if m, ok := v.(map[string]any); ok {
		for k, r := range m {
			out[k], _ = rect(r)
		}
	}
	return out
}

func arrangeMap(v any) map[string]map[string]textport.Rect {
	out := map[string]map[string]textport.Rect{}
	if m, ok := v.(map[string]any); ok {
		for scr, e := range m {
			if em, ok := e.(map[string]any); ok {
				out[scr] = rectMap(em["slots"])
			}
		}
	}
	return out
}

var roleRef = regexp.MustCompile(`^@[a-z]+$`)

var shapeNeeds = map[string][]string{
	"rect": {"x", "y", "w", "h"}, "elbow": {"corner", "x", "y", "w", "h", "ro", "ri", "bar", "side"},
	"polygon": {"points"}, "polyline": {"points"}, "path": {"d"}, "circle": {"x", "y", "r"},
	"arc": {"x", "y", "r0", "r1", "a0", "a1"}, "line": {"x1", "y1", "x2", "y2"}, "text": {"x", "y", "text", "size"},
}

// Parse validates a theme pack file of any form: the size limit of its form (gpu rendition 256 KiB,
// cell rendition 64 KiB, combined 320 KiB), the theme-pack JSON Schema, then the limits and semantic
// rules of 19.10 (parts, palette roles, per-shape required properties, expressions, templates, port
// floors and the max_cols cap in both layouts, the LOG toggle and alert control, slot containment, the
// cell vocabulary and the cell rendition at 80x24 and 120x40). It returns *Error with Kind schema or
// limits; no partial result.
func Parse(raw []byte) (*Pack, error) {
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
	form := FormCombined
	if r, ok := doc["rendition"].(string); ok && (r == FormGPU || r == FormCell) {
		form = r
	}
	limit := map[string]int{FormGPU: MaxGPUBytes, FormCell: MaxCellBytes, FormCombined: MaxCombinedBytes}[form]
	if len(raw) > limit {
		return nil, &Error{KindLimits, []string{fmt.Sprintf("%s file is %d bytes (max %d)", form, len(raw), limit)}}
	}
	if errs := schema.Default().Validate("theme-pack.json", tree); len(errs) > 0 {
		var ps []string
		for _, e := range errs {
			ps = append(ps, e.Error())
		}
		return nil, &Error{KindSchema, ps}
	}
	p := &Pack{Doc: doc, Raw: append([]byte(nil), raw...), Form: form, Pal: map[string]map[string]string{},
		Slots: map[string]textport.Rect{}, Arrange: map[string]map[string]textport.Rect{}, MaxCols: textport.MaxColsDefault, SideText: "left", Mono: textport.MonoDefaultPx}
	p.ID, _ = doc["id"].(string)
	p.Version, _ = doc["version"].(string)
	p.SceneW, p.SceneH = 1600, 900
	if sc, ok := doc["scene"].(map[string]any); ok {
		p.SceneW, p.SceneH = num(sc["w"], 1600), num(sc["h"], 900)
	}
	if t, ok := doc["type"].(map[string]any); ok {
		p.Mono = num(t["mono"], textport.MonoDefaultPx)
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
	p.AlertRecolour = RecolourFull
	if m, _ := doc["alert_recolour"].(string); m != "" {
		p.AlertRecolour = m
	}
	p.AlertPulse = DefaultPulse()
	if raw, ok := doc["alert_pulse"]; ok {
		pp, err := parsePulse(raw)
		if err != nil {
			return nil, &Error{KindSchema, []string{err.Error()}}
		}
		p.AlertPulse = pp
	}
	var perr error
	if p.AlertAmbient, perr = parseInto(ambient.Default(), doc["alert_ambient"]); perr != nil {
		return nil, &Error{KindSchema, []string{perr.Error()}}
	}
	if p.HitShake, perr = parseInto(shake.Default(), doc["hit_shake"]); perr != nil {
		return nil, &Error{KindSchema, []string{perr.Error()}}
	}
	p.AlertMS, p.Calm = 800, 0.4
	if m, ok := doc["motion"].(map[string]any); ok {
		p.AlertMS = int(num(m["alert_ms"], 800))
		p.Calm = num(m["calm"], 0.4)
	}
	if port, ok := doc["port"].(map[string]any); ok {
		p.Parts = append(p.Parts, ClassGPU)
		p.Side.Rect, _ = rect(port["rect"])
		p.Side.Compact, _ = rect(port["compact"])
		p.Side.Expanded, _ = rect(port["expanded"])
		p.MaxCols = int(num(port["max_cols"], textport.MaxColsDefault))
		if sd, _ := port["side"].(string); sd != "" {
			p.SideText = sd
		}
		p.PortRect, p.PortCompact, p.PortExpand = p.Side.Rect, p.Side.Compact, p.Side.Expanded
	}
	if c, ok := doc["content"].(map[string]any); ok {
		p.Side.Content, _ = rect(c["rect"])
		p.Content = p.Side.Content
	}
	p.Slots = rectMap(doc["slots"])
	p.Arrange = arrangeMap(doc["arrange"])
	if st, ok := doc["stacked"].(map[string]any); ok {
		if sp, ok := st["port"].(map[string]any); ok {
			p.Stacked.Rect, _ = rect(sp["rect"])
			p.Stacked.Compact, _ = rect(sp["compact"])
			p.Stacked.Expanded, _ = rect(sp["expanded"])
		}
		if c, ok := st["content"].(map[string]any); ok {
			p.Stacked.Content, _ = rect(c["rect"])
		}
		p.StackedSlots = rectMap(st["slots"])
		p.StackedArrange = arrangeMap(st["arrange"])
	}
	if lg, ok := doc["log"].(map[string]any); ok {
		p.Log = textport.Rect{num(lg["x"], 0), num(lg["y"], 0), num(lg["w"], 0), num(lg["h"], 0)}
		if lb, ok := lg["label"].(map[string]any); ok {
			p.LogShrink, _ = lb["shrink"].(string)
			p.LogExpand, _ = lb["expand"].(string)
		}
	}
	if al, ok := doc["alert_control"].(map[string]any); ok {
		p.AlertControl = textport.Rect{num(al["x"], 0), num(al["y"], 0), num(al["w"], 0), num(al["h"], 0)}
		p.AlertLabel, _ = al["label"].(string)
	}
	if c, ok := doc["cell"]; ok {
		p.Parts = append(p.Parts, ClassCell)
		cell, err := parseCell(c)
		if err != nil {
			return nil, &Error{KindSchema, []string{"cell: " + err.Error()}}
		}
		p.Cell = cell
	}
	if probs := p.problems(); len(probs) > 0 {
		return nil, &Error{KindLimits, probs}
	}
	return p, nil
}

func (p *Pack) problems() []string {
	var out []string
	add := func(f string, a ...any) { out = append(out, fmt.Sprintf(f, a...)) }
	if p.Form == FormCell && (p.Doc["port"] != nil || p.Doc["frame"] != nil) {
		add("cell rendition carries gpu parts")
	}
	if p.Form == FormGPU && p.Doc["cell"] != nil {
		add("gpu rendition carries the cell part")
	}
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
	if p.Serves(ClassGPU) {
		out = append(out, p.gpuProblems()...)
	}
	if p.Cell != nil {
		out = append(out, p.cellProblems()...)
	}
	sort.Strings(out)
	return out
}

func overlap(a, b textport.Rect) bool {
	return !(a[0]+a[2] <= b[0] || b[0]+b[2] <= a[0] || a[1]+a[3] <= b[1] || b[1]+b[3] <= a[1])
}

func (p *Pack) gpuProblems() []string {
	var out []string
	add := func(f string, a ...any) { out = append(out, fmt.Sprintf(f, a...)) }
	W, H := p.SceneW, p.SceneH
	cap := textport.CapUnits(false, p.MaxCols, 1.0, p.Mono)
	for _, c := range []struct {
		name  string
		r     textport.Rect
		state textport.State
	}{{"compact", p.Side.Compact, textport.Compact}, {"rect", p.Side.Rect, textport.Balanced}, {"expanded", p.Side.Expanded, textport.Expanded}} {
		if !textport.OKOpts(c.r, W, H, textport.Side, c.state, textport.Opts{Cap: cap}) {
			add("port.%s %v is below the floors or wider than the max_cols cap", c.name, c.r)
		}
	}
	if p.Side.Compact[2] > p.Side.Rect[2] {
		add("port.compact is wider than port.rect")
	}
	for _, c := range []struct {
		name  string
		r     textport.Rect
		state textport.State
	}{{"compact", p.Stacked.Compact, textport.Compact}, {"rect", p.Stacked.Rect, textport.Balanced}, {"expanded", p.Stacked.Expanded, textport.Expanded}} {
		if !textport.OK(c.r, W, H, textport.Stacked, c.state, false) {
			add("stacked.port.%s %v is below the floors", c.name, c.r)
		}
	}
	if p.Stacked.Compact[3] > p.Stacked.Rect[3] {
		add("stacked.port.compact is larger than stacked.port.rect")
	}
	for _, ctl := range []struct {
		name string
		r    textport.Rect
	}{{"log toggle", p.Log}, {"alert control", p.AlertControl}} {
		r := ctl.r
		if r[2] < 80 || r[3] < 28 || r[0] < 0 || r[1] < 0 || r[0]+r[2] > W || r[1]+r[3] > H {
			add("%s %v is not prominent (at least 80x28, inside the scene)", ctl.name, r)
		}
		for _, port := range []textport.Rect{p.Side.Expanded, p.Side.Rect, p.Stacked.Expanded, p.Stacked.Rect} {
			if port != (textport.Rect{}) && overlap(r, port) {
				add("%s overlaps a textport rectangle", ctl.name)
				break
			}
		}
	}
	if !strings.Contains(p.LogShrink, "LOG") || !strings.Contains(p.LogExpand, "LOG") {
		add("log labels must contain LOG")
	}
	if overlap(p.Log, p.AlertControl) {
		add("log toggle and alert control overlap")
	}
	return out
}

// AuthoringProblems are the extra rules the repository's validator applies to reference and test themes
// (not to a client accepting a theme): the content rectangle must not overlap the balanced textport, and every
// slot and arranged rectangle must lie inside its layout's content rectangle.
func (p *Pack) AuthoringProblems() []string {
	var out []string
	add := func(f string, a ...any) { out = append(out, fmt.Sprintf(f, a...)) }
	if !p.Serves(ClassGPU) {
		return nil
	}
	if p.Side.Content != (textport.Rect{}) && overlap(p.Side.Content, p.Side.Rect) {
		add("content.rect overlaps port.rect")
	}
	if p.Stacked.Content != (textport.Rect{}) && overlap(p.Stacked.Content, p.Stacked.Rect) {
		add("stacked.content.rect overlaps stacked.port.rect")
	}
	inside := func(layout, name string, content, r textport.Rect) {
		if content != (textport.Rect{}) && (r[0] < content[0] || r[1] < content[1] || r[0]+r[2] > content[0]+content[2] || r[1]+r[3] > content[1]+content[3]) {
			add("%s slot %s %v leaves its content rect", layout, name, r)
		}
	}
	for k, r := range p.Slots {
		inside("side", k, p.Side.Content, r)
	}
	for scr, m := range p.Arrange {
		for k, r := range m {
			inside("side", scr+"/"+k, p.Side.Content, r)
		}
	}
	for k, r := range p.StackedSlots {
		inside("stacked", k, p.Stacked.Content, r)
	}
	for scr, m := range p.StackedArrange {
		for k, r := range m {
			inside("stacked", scr+"/"+k, p.Stacked.Content, r)
		}
	}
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
// real input line (one row). The textport is computed inside it (textport.ComputeOpts). A pack without a
// cell part leaves the whole terminal minus the input line.
func (p *Pack) CellContentArea(cols, rows int) [4]int {
	if p.Cell == nil {
		return [4]int{0, 0, cols, rows - 1}
	}
	return p.Cell.ContentArea(cols, rows)
}

// Select applies the precedence of 6.6 / 19.9. theme_mode "ship" (the default) takes the first
// suggestion the client can use, in the order console theme, ship theme, the screen's suggest_theme and
// the layout pack's theme hint ("can use" = it is in available: built in or an announced theme pack); if
// none is usable, the player's own theme, then "tng", then "plain". "fixed" takes the player's own theme,
// then "tng", then "plain", and ignores every suggestion. "plain" is always usable.
func Select(mode, player, console, ship, suggest, packHint string, available map[string]bool) string {
	usable := func(t string) bool { return t != "" && (t == "plain" || available[t]) }
	if mode != "fixed" {
		for _, t := range []string{console, ship, suggest, packHint} {
			if usable(t) {
				return t
			}
		}
	}
	for _, t := range []string{player, "tng"} {
		if usable(t) {
			return t
		}
	}
	return "plain"
}

// Status of a theme pack as the client found it (19.10).
const (
	PackOK          = "ok"
	PackInvalid     = "invalid"     // hash, size, schema, limits, wrong rendition
	PackUnavailable = "unavailable" // fetch failed
	PackRefused     = "refused"     // consent
)

// Source of the resolved theme.
const (
	SourcePack    = "pack"
	SourceBuiltin = "builtin"
	SourcePlain   = "plain"
)

// PackState is what the client knows of an announced theme pack.
type PackState struct {
	Status  string
	Version string
	Parts   []string // render classes the verified pack can serve
}

// Resolve is the fallback chain of 19.10 for a client of render class cls: a verified pack of the wanted id
// that carries the part for cls overrides the embedded copy ONLY if its version is higher (semver
// precedence; same or lower keeps the built-in); force (the developer flag dev_force_theme_download) prefers
// any usable pack of the id regardless of version; a pack without the part is not selectable; otherwise the
// client's built-in theme of the same id; otherwise "plain". It never fails. builtin maps the ids the client
// embeds to their version.
func Resolve(want, cls string, packs map[string]PackState, builtin map[string]string, force bool) (id, source string) {
	if p, ok := packs[want]; ok && p.Status == PackOK && hasClass(p.Parts, cls) {
		if bv, isBuiltin := builtin[want]; isBuiltin && !force && SemverCmp(p.Version, bv) <= 0 {
			return want, SourceBuiltin
		}
		return want, SourcePack
	}
	if _, ok := builtin[want]; ok {
		return want, SourceBuiltin
	}
	return "plain", SourcePlain
}

func hasClass(parts []string, c string) bool {
	for _, p := range parts {
		if p == c {
			return true
		}
	}
	return false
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
