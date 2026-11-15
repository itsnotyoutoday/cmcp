package svgconv

import (
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Options control a conversion.
type Options struct {
	ID          string   // sprite id (default: root data-id, root id, FallbackID, else "sprite")
	FallbackID  string   // used when neither ID nor the root names the sprite (the CLI passes the file name)
	Kind        string   // ship (default), station, planet, icon, backdrop
	View        string   // convert only this view into a single-view sprite
	Views       []string // keep only these views (multi-view output), in this order
	DefaultView string   // the sprite's default view
	SizeM       float64  // size_m override (0 = from data-size-m)
	Limits      *Limits  // nil = DefaultLimits
}

// Result is a finished conversion.
type Result struct {
	Sprite   Obj       // the ordered output tree
	JSON     []byte    // Marshal(Sprite)
	Warnings []Warning // dropped or approximated features
	Notes    []string  // informational (hidden elements, empty layers...)
	Views    []string  // every view the file defines (document order)
}

type body struct {
	name    string
	layers  []any
	zones   []*zoneInfo
	zoneIdx map[string]*zoneInfo
	glows   []Obj
	glowIDs map[string]bool
	vb      [4]float64
	vbSet   bool
	shapes  int
}

type conv struct {
	opt      Options
	lim      Limits
	warns    []Warning
	notes    []string
	seen     map[string]bool
	ids      map[string]*Node
	ops      int
	vb       [4]float64
	bd       *body
	useStack map[*Node]bool
}

func (c *conv) warn(line int, format string, a ...any) {
	msg := fmt.Sprintf(format, a...)
	key := fmt.Sprintf("%d|%s", line, msg)
	if c.seen[key] {
		return
	}
	if len(c.warns) < 500 {
		c.seen[key] = true
		c.warns = append(c.warns, Warning{line, msg})
	} else if len(c.warns) == 500 {
		c.warns = append(c.warns, Warning{0, "further warnings suppressed"})
	}
}

func (c *conv) note(line int, format string, a ...any) {
	if len(c.notes) < 500 {
		c.notes = append(c.notes, fmt.Sprintf("line %d: ", line)+fmt.Sprintf(format, a...))
	}
}

var spriteIDRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
var preserveRe = regexp.MustCompile(`^(none|x(Min|Mid|Max)Y(Min|Mid|Max)( (meet|slice))?)$`)

// Convert turns SVG bytes into a sprite.
func Convert(data []byte, opts Options) (res *Result, err error) {
	lim := DefaultLimits()
	if opts.Limits != nil {
		lim = *opts.Limits
	}
	c := &conv{opt: opts, lim: lim, seen: map[string]bool{}, ids: map[string]*Node{}, useStack: map[*Node]bool{}}
	defer func() {
		if r := recover(); r != nil { // belt and braces: a bug must not take a host down
			res, err = nil, errf(KindSyntax, 0, "internal error: %v", r)
		}
	}()
	if len(data) > lim.MaxInputBytes {
		return nil, errf(KindLimit, 0, "input is %d bytes (max %d)", len(data), lim.MaxInputBytes)
	}
	root, perr := parseXML(data, lim, c.warn)
	if perr != nil {
		if e, ok := perr.(*Error); ok {
			return nil, e
		}
		return nil, errf(KindSyntax, 0, "%v", perr)
	}
	if root.Name != "svg" {
		return nil, errf(KindSyntax, root.Line, "root element is <%s>, not <svg>", root.Name)
	}
	vbs, ok := root.Attr["viewBox"]
	if !ok {
		return nil, errf(KindSyntax, root.Line, "<svg> needs a viewBox (Inkscape: Document Properties > Scale > viewBox)")
	}
	vb, ok := c.parseViewBox(vbs)
	if !ok {
		return nil, errf(KindSyntax, root.Line, "bad viewBox %q (need x y w h with w,h > 0)", vbs)
	}
	c.vb = vb
	var index func(n *Node)
	index = func(n *Node) {
		if id := n.Attr["id"]; id != "" {
			if _, dup := c.ids[id]; dup {
				c.warn(n.Line, "duplicate id %q (the first definition is used for references)", id)
			} else {
				c.ids[id] = n
			}
		}
		for _, ch := range n.Children {
			index(ch)
		}
	}
	index(root)

	rp := props(root)
	c.checkUnsupported(root, rp)
	st0, derr := c.derive(root, rootStyle(), rp)
	if derr != nil {
		return nil, derr
	}
	st0.zone = nil

	// sprite-level fields
	pa := "xMidYMid meet"
	if v, ok := root.Attr["preserveAspectRatio"]; ok {
		v = strings.Join(strings.Fields(v), " ")
		if !preserveRe.MatchString(v) {
			return nil, errf(KindSyntax, root.Line, "bad preserveAspectRatio %q", v)
		}
		pa = v
	}
	id := opts.ID
	if id == "" {
		fb := ""
		if spriteIDRe.MatchString(opts.FallbackID) {
			fb = opts.FallbackID
		}
		id = firstNonEmpty(root.Attr["data-id"], root.Attr["id"], fb, "sprite")
	}
	if !spriteIDRe.MatchString(id) {
		return nil, errf(KindMarker, 0, "sprite id %q is invalid (use %s)", id, spriteIDRe.String())
	}
	kind := firstNonEmpty(opts.Kind, root.Attr["data-kind"], "ship")
	switch kind {
	case "ship", "station", "planet", "icon", "backdrop":
	default:
		return nil, errf(KindMarker, root.Line, "kind %q is not one of ship, station, planet, icon, backdrop", kind)
	}
	sizeM := opts.SizeM
	if sizeM == 0 {
		if v, ok := root.Attr["data-size-m"]; ok {
			f, ok := parseNumber(v)
			if !ok || f <= 0 {
				return nil, errf(KindMarker, root.Line, "bad data-size-m %q (need a number > 0)", v)
			}
			sizeM = f
		}
	}
	if sizeM < 0 {
		return nil, errf(KindMarker, 0, "size_m must be > 0")
	}

	// top level: layers, grouped into views
	bodies := map[string]*body{}
	var order []string
	getBody := func(name string) *body {
		if b, ok := bodies[name]; ok {
			return b
		}
		b := &body{name: name, zoneIdx: map[string]*zoneInfo{}, glowIDs: map[string]bool{}, vb: vb}
		bodies[name] = b
		order = append(order, name)
		return b
	}
	var loose []*Node
	layerN := 0
	flushLoose := func(view string, parentT Mat, st *style) error {
		if len(loose) == 0 {
			return nil
		}
		nodes := loose
		loose = nil
		c.bd = getBody(view)
		layerN++
		var kids []any
		for _, ch := range nodes {
			k, err := c.element(ch, st, parentT, 0)
			if err != nil {
				return err
			}
			kids = append(kids, k...)
		}
		if len(kids) > 0 {
			o := Obj{}
			o.Set("id", fmt.Sprintf("base%d", layerN))
			if !parentT.isIdentity() {
				o.Set("transform", formatTransform(parentT))
			}
			o.Set("shapes", kids)
			c.bd.layers = append(c.bd.layers, o)
		}
		return nil
	}
	type pending struct {
		n    *Node
		view string
	}
	var tops []pending
	hasViews := false
	for _, ch := range root.Children {
		if ch.Name == "g" {
			v, isView := marker(ch, "view")
			if !isView {
				if lv, ok := ch.Attr["inkscape:label"]; ok && strings.HasPrefix(lv, "view:") {
					v, isView = strings.TrimSpace(lv[5:]), true
				}
			}
			if isView {
				if !viewNameRe.MatchString(v) {
					return nil, errf(KindMarker, ch.Line, "view name %q is invalid (use %s)", v, viewNameRe.String())
				}
				hasViews = true
			}
			tops = append(tops, pending{ch, v})
		} else {
			tops = append(tops, pending{ch, "\x00loose"})
		}
	}
	// documents with views: loose and unnamed top-level content belongs to no view
	var viewNames []string
	for _, t := range tops {
		if t.view != "" && t.view != "\x00loose" {
			if _, ok := bodies[t.view]; !ok {
				viewNames = append(viewNames, t.view)
			}
			getBody(t.view)
		}
	}
	for _, t := range tops {
		switch {
		case t.view == "\x00loose":
			if hasViews {
				if drawable(t.n.Name) {
					c.warn(t.n.Line, "<%s> is outside every view and was ignored (put it inside a data-view group)", t.n.Name)
				}
				continue
			}
			loose = append(loose, t.n)
		case t.view == "" && hasViews:
			c.warn(t.n.Line, "layer %q has no data-view and was ignored (this file defines views)", layerName(t.n))
		case t.view == "":
			if err := flushLoose("", ident, st0); err != nil {
				return nil, err
			}
			c.bd = getBody("")
			if err := c.makeLayer(t.n, st0, ident); err != nil {
				return nil, err
			}
		default:
			c.bd = getBody(t.view)
			if err := c.viewGroup(t.n, st0); err != nil {
				return nil, err
			}
		}
	}
	if !hasViews {
		if err := flushLoose("", ident, st0); err != nil {
			return nil, err
		}
	}
	if !hasViews {
		order = []string{""}
		getBody("")
	}
	_ = layerN

	res = &Result{Warnings: nil, Views: viewNames}

	// choose the bodies to emit
	var emit []string
	if hasViews {
		switch {
		case opts.View != "":
			if _, ok := bodies[opts.View]; !ok {
				return nil, errf(KindMarker, 0, "view %q not found; the file defines: %s", opts.View, strings.Join(viewNames, ", "))
			}
			emit = []string{opts.View}
		case len(opts.Views) > 0:
			for _, v := range opts.Views {
				if _, ok := bodies[v]; !ok {
					return nil, errf(KindMarker, 0, "view %q not found; the file defines: %s", v, strings.Join(viewNames, ", "))
				}
				emit = append(emit, v)
			}
		default:
			emit = viewNames
		}
	} else {
		if opts.View != "" || len(opts.Views) > 0 {
			c.warn(0, "--view/--views given but the file defines no data-view groups: converting the whole drawing")
		}
		emit = []string{""}
	}

	// consistency across views
	if len(emit) > 1 {
		ref := bodies[emit[0]]
		for _, v := range emit[1:] {
			b := bodies[v]
			if d := diffSets(zoneIDs(ref), zoneIDs(b)); d != "" {
				return nil, errf(KindMarker, 0, "zone ids differ between views %q and %q: %s", emit[0], v, d)
			}
			if d := diffSets(glowIDs(ref), glowIDs(b)); d != "" {
				return nil, errf(KindMarker, 0, "glow ids differ between views %q and %q: %s", emit[0], v, d)
			}
		}
	}

	out := Obj{}
	out.Set("format", 1)
	out.Set("id", id)
	out.Set("kind", kind)
	if sizeM > 0 {
		out.Set("size_m", Num(sizeM))
	} else if kind == "ship" || kind == "station" {
		c.warn(0, "no size_m: set data-size-m on the <svg> root (real width of the viewBox in metres) so the ship has an apparent size on a viewscreen")
	}
	if len(emit) == 1 && (opts.View != "" || !hasViews) {
		b := bodies[emit[0]]
		if err := c.bodyOut(&out, b, pa, true); err != nil {
			return nil, err
		}
	} else {
		def := firstNonEmpty(opts.DefaultView, root.Attr["data-default-view"], emit[0])
		found := false
		for _, v := range emit {
			if v == def {
				found = true
			}
		}
		if !found {
			return nil, errf(KindMarker, 0, "default view %q is not among the emitted views (%s)", def, strings.Join(emit, ", "))
		}
		out.Set("view", def)
		views := Obj{}
		for _, v := range emit {
			var vo Obj
			if err := c.bodyOut(&vo, bodies[v], pa, false); err != nil {
				return nil, err
			}
			views.Set(v, vo)
		}
		out.Set("views", views)
	}
	if err := c.finalChecks(out); err != nil {
		return nil, err
	}
	res.Sprite = out
	res.JSON = Marshal(out)
	if len(res.JSON) > lim.MaxJSONBytes {
		return nil, errf(KindLimit, 0, "output is %d bytes (max %d)", len(res.JSON), lim.MaxJSONBytes)
	}
	if len(res.JSON) > 256<<10 {
		c.warn(0, "output is %d bytes: over the 256 KiB limit for a sprite inside a pack (simplify the drawing)", len(res.JSON))
	}
	res.Warnings = c.warns
	res.Notes = c.notes
	return res, nil
}

func drawable(name string) bool {
	switch name {
	case "path", "rect", "circle", "ellipse", "line", "polyline", "polygon", "use", "g":
		return true
	}
	return false
}

func layerName(n *Node) string {
	return firstNonEmpty(n.Attr["inkscape:label"], n.Attr["id"], "<g>")
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func zoneIDs(b *body) []string {
	var o []string
	for _, z := range b.zones {
		o = append(o, z.id)
	}
	return o
}
func glowIDs(b *body) []string {
	var o []string
	for _, g := range b.glows {
		v, _ := g.Get("id")
		o = append(o, v.(string))
	}
	return o
}

func diffSets(a, b []string) string {
	sa, sb := map[string]bool{}, map[string]bool{}
	for _, x := range a {
		sa[x] = true
	}
	for _, x := range b {
		sb[x] = true
	}
	var miss, extra []string
	for x := range sa {
		if !sb[x] {
			miss = append(miss, x)
		}
	}
	for x := range sb {
		if !sa[x] {
			extra = append(extra, x)
		}
	}
	sort.Strings(miss)
	sort.Strings(extra)
	var parts []string
	if len(miss) > 0 {
		parts = append(parts, "missing in the second: "+strings.Join(miss, ","))
	}
	if len(extra) > 0 {
		parts = append(parts, "only in the second: "+strings.Join(extra, ","))
	}
	return strings.Join(parts, "; ")
}

func (c *conv) parseViewBox(s string) ([4]float64, bool) {
	f, ok := parseNumberList(s)
	if !ok || len(f) != 4 || f[2] <= 0 || f[3] <= 0 {
		return [4]float64{}, false
	}
	for _, v := range f {
		if math.Abs(v) > c.lim.MaxCoord {
			return [4]float64{}, false
		}
	}
	return [4]float64{f[0], f[1], f[2], f[3]}, true
}

// bodyOut writes a body's fields into o (top level when top is true).
func (c *conv) bodyOut(o *Obj, b *body, pa string, top bool) error {
	_ = top
	if len(b.layers) == 0 {
		return errf(KindMarker, 0, "view %q has no drawable content", b.name)
	}
	if len(b.layers) > c.lim.MaxLayers {
		return errf(KindLimit, 0, "%d layers (max %d)", len(b.layers), c.lim.MaxLayers)
	}
	if len(b.zones)+len(b.glows) > c.lim.MaxZones {
		return errf(KindLimit, 0, "%d zones+glows (max %d)", len(b.zones)+len(b.glows), c.lim.MaxZones)
	}
	o.Set("viewBox", []any{Num(b.vb[0]), Num(b.vb[1]), Num(b.vb[2]), Num(b.vb[3])})
	o.Set("preserveAspect", pa)
	o.Set("layers", b.layers)
	if len(b.zones) > 0 {
		var zs []any
		for _, z := range b.zones {
			zo := Obj{}
			zo.Set("id", z.id)
			if z.color != "" {
				zo.Set("color", z.color)
			}
			if z.tint != "" {
				zo.Set("tint", z.tint)
			}
			if z.label != "" {
				zo.Set("label", z.label)
			}
			zs = append(zs, zo)
		}
		o.Set("zones", zs)
	}
	if len(b.glows) > 0 {
		var gs []any
		for _, g := range b.glows {
			gs = append(gs, g)
		}
		o.Set("glows", gs)
	}
	return nil
}

func (c *conv) tick(line int) error {
	c.ops++
	if c.ops > c.lim.MaxOps {
		return errf(KindLimit, line, "conversion work budget exceeded (%d element visits): too much <use> expansion or too many elements", c.lim.MaxOps)
	}
	return nil
}

func (c *conv) addShape(line int) error {
	c.bd.shapes++
	if c.bd.shapes > c.lim.MaxShapes {
		return errf(KindLimit, line, "more than %d shapes in one sprite view", c.lim.MaxShapes)
	}
	return nil
}

func idName(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-', r == '.':
			b.WriteRune(r)
		case r == ' ':
			b.WriteByte('_')
		}
	}
	return b.String()
}

var _ = filepath.Base

// Body is one renderable sprite body (a view, or the whole single-view sprite).
type Body struct {
	Name    string // "" for a single-view sprite
	JSON    []byte // compact JSON the rasteriser accepts
	ViewBox [4]float64
	Zones   []string
	Glows   []string
}

// Bodies lists the renderable bodies of the result.
func (r *Result) Bodies() []Body {
	mk := func(name string, o Obj) Body {
		b := Body{Name: name, JSON: MarshalCompact(o)}
		if v, ok := o.Get("viewBox"); ok {
			for i, n := range v.([]any) {
				b.ViewBox[i] = float64(n.(Num))
			}
		}
		if v, ok := o.Get("zones"); ok {
			for _, z := range v.([]any) {
				id, _ := z.(Obj).Get("id")
				b.Zones = append(b.Zones, id.(string))
			}
		}
		if v, ok := o.Get("glows"); ok {
			for _, z := range v.([]any) {
				id, _ := z.(Obj).Get("id")
				b.Glows = append(b.Glows, id.(string))
			}
		}
		return b
	}
	if v, ok := r.Sprite.Get("views"); ok {
		var out []Body
		for _, e := range v.(Obj) {
			out = append(out, mk(e.K, e.V.(Obj)))
		}
		return out
	}
	return []Body{mk("", r.Sprite)}
}
