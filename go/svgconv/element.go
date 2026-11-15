package svgconv

import (
	"math"
	"strings"
)

// element converts one element (and its subtree) into output shapes.
func (c *conv) element(n *Node, st *style, ctm Mat, depth int) ([]any, error) {
	if err := c.tick(n.Line); err != nil {
		return nil, err
	}
	switch n.Name {
	case "g":
		return c.group(n, st, ctm, depth)
	case "use":
		return c.use(n, st, ctm, depth)
	case "path", "rect", "circle", "ellipse", "line", "polyline", "polygon":
		return c.leaf(n, st, ctm, depth)
	case "defs", "metadata", "title", "desc", "linearGradient", "radialGradient", "clipPath", "sodipodi:namedview":
		return nil, nil
	case "text", "tspan", "flowRoot", "flowPara", "flowRegion", "textPath":
		c.warn(n.Line, "text is not supported: <%s> dropped (convert text to paths in the editor)", n.Name)
	case "pattern", "mask", "image", "marker", "symbol", "filter", "switch", "foreignObject", "animate", "animateTransform", "animateMotion", "set", "script":
		c.warn(n.Line, "<%s> is not supported and was dropped", n.Name)
	case "style":
		c.warn(n.Line, "<style> sheets are not supported and were dropped (use attributes or style=\"\")")
	case "svg":
		return nil, errf(KindUnsupported, n.Line, "nested <svg> is not supported")
	default:
		if strings.HasPrefix(n.Name, "inkscape:") || strings.HasPrefix(n.Name, "sodipodi:") {
			return nil, nil
		}
		if strings.HasPrefix(n.Name, "ns:") {
			c.warn(n.Line, "foreign-namespace element <%s> ignored", strings.TrimPrefix(n.Name, "ns:"))
			return nil, nil
		}
		return nil, errf(KindUnsupported, n.Line, "unsupported element <%s> (accepted: svg g path rect circle ellipse line polyline polygon defs linearGradient radialGradient clipPath use)", n.Name)
	}
	return nil, nil
}

func (c *conv) hidden(n *Node, p map[string]string) bool {
	if p["display"] == "none" || p["visibility"] == "hidden" || p["visibility"] == "collapse" {
		c.note(n.Line, "<%s %s> is hidden (display:none) and was skipped", n.Name, strings.TrimSpace(n.Attr["id"]))
		return true
	}
	return false
}

func (c *conv) localTransform(n *Node) (Mat, error) {
	s, ok := n.Attr["transform"]
	if !ok {
		return ident, nil
	}
	m, msg := parseTransform(s)
	if msg != "" {
		return ident, errf(KindSyntax, n.Line, "<%s>: %s", n.Name, msg)
	}
	return m, nil
}

func (c *conv) opacityOf(n *Node, p map[string]string) (float64, error) {
	v, ok := p["opacity"]
	if !ok || v == "inherit" {
		return 1, nil
	}
	f, ok := parseUnit(v)
	if !ok {
		return 1, errf(KindSyntax, n.Line, "bad opacity %q on <%s>", v, n.Name)
	}
	return clamp01(f), nil
}

func opNum(o float64) Num {
	r := math.Round(o*1000) / 1000
	if r == 0 && o > 0 {
		r = 0.001
	}
	return Num(r)
}

// group converts <g>. Plain groups are flattened; a group that carries a
// transform, an opacity below 1 or a clip becomes a group shape.
func (c *conv) group(n *Node, st *style, ctm Mat, depth int) ([]any, error) {
	p := props(n)
	if c.hidden(n, p) {
		return nil, nil
	}
	c.checkUnsupported(n, p)
	cs, err := c.derive(n, st, p)
	if err != nil {
		return nil, err
	}
	return c.groupLike(n, p, cs, ctm, depth, ident, func(cs *style, ctm Mat, d int) ([]any, error) {
		var out []any
		for _, ch := range n.Children {
			k, err := c.element(ch, cs, ctm, d)
			if err != nil {
				return nil, err
			}
			out = append(out, k...)
		}
		return out, nil
	})
}

// groupLike applies transform/opacity/clip of n around the children produced by fill.
func (c *conv) groupLike(n *Node, p map[string]string, cs *style, ctm Mat, depth int, extra Mat,
	fill func(cs *style, ctm Mat, depth int) ([]any, error)) ([]any, error) {
	T, err := c.localTransform(n)
	if err != nil {
		return nil, err
	}
	T = T.Mul(extra)
	if !T.finite() {
		return nil, errf(KindSyntax, n.Line, "transform overflows")
	}
	if T.Det() == 0 {
		c.warn(n.Line, "<%s> has a singular transform (not invertible): its content is not rendered", n.Name)
		return nil, nil
	}
	op, err := c.opacityOf(n, p)
	if err != nil {
		return nil, err
	}
	if op == 0 {
		c.note(n.Line, "<%s> has opacity 0 and was skipped (the rasteriser reads opacity 0 as 1)", n.Name)
		return nil, nil
	}
	need := !T.isIdentity() || op < 1 || (p["clip-path"] != "" && p["clip-path"] != "none")
	d2 := depth
	if need {
		d2++
		if d2 > c.lim.MaxDepth {
			return nil, errf(KindLimit, n.Line, "group nesting deeper than %d", c.lim.MaxDepth-1)
		}
	}
	ctm2 := ctm.Mul(T)
	// the clip is expressed in the group's own space (after its transform)
	clip, clipAll, err := c.clipFor(n, p, cs, d2)
	if err != nil {
		return nil, err
	}
	if clipAll {
		return nil, nil
	}
	kids, err := fill(cs, ctm2, d2)
	if err != nil {
		return nil, err
	}
	if len(kids) == 0 {
		return nil, nil
	}
	if !need {
		return kids, nil
	}
	if err := c.addShape(n.Line); err != nil {
		return nil, err
	}
	o := Obj{}
	o.Set("type", "group")
	if op < 1 {
		o.Set("opacity", opNum(op))
	}
	if s := formatTransform(T); s != "" {
		o.Set("transform", s)
	}
	if clip != nil {
		o.Set("clip", clip)
	}
	o.Set("children", kids)
	return []any{o}, nil
}

func (c *conv) use(n *Node, st *style, ctm Mat, depth int) ([]any, error) {
	p := props(n)
	if c.hidden(n, p) {
		return nil, nil
	}
	href := firstNonEmpty(n.Attr["href"], n.Attr["xlink:href"])
	if !strings.HasPrefix(href, "#") {
		c.warn(n.Line, "<use> with external reference %q dropped", href)
		return nil, nil
	}
	target := c.ids[href[1:]]
	if target == nil {
		return nil, errf(KindSyntax, n.Line, "<use> refers to #%s, which does not exist", href[1:])
	}
	if c.useStack[target] {
		return nil, errf(KindUnsupported, n.Line, "<use> refers to #%s recursively", href[1:])
	}
	c.useStack[target] = true
	defer delete(c.useStack, target)
	c.checkUnsupported(n, p)
	cs, err := c.derive(n, st, p)
	if err != nil {
		return nil, err
	}
	var tx, ty float64
	if v, ok := n.Attr["x"]; ok {
		if tx, ok = parseLength(v); !ok {
			return nil, errf(KindSyntax, n.Line, "bad x %q on <use>", v)
		}
	}
	if v, ok := n.Attr["y"]; ok {
		if ty, ok = parseLength(v); !ok {
			return nil, errf(KindSyntax, n.Line, "bad y %q on <use>", v)
		}
	}
	return c.groupLike(n, p, cs, ctm, depth, Mat{1, 0, 0, 1, tx, ty}, func(cs *style, ctm Mat, d int) ([]any, error) {
		return c.element(target, cs, ctm, d)
	})
}

// makeLayer converts a top-level <g> into a layer of the current body.
func (c *conv) makeLayer(g *Node, st *style, parentT Mat) error {
	if err := c.tick(g.Line); err != nil {
		return err
	}
	p := props(g)
	if c.hidden(g, p) {
		return nil
	}
	c.checkUnsupported(g, p)
	cs, err := c.derive(g, st, p)
	if err != nil {
		return err
	}
	T, err := c.localTransform(g)
	if err != nil {
		return err
	}
	lt := parentT.Mul(T)
	if lt.Det() == 0 || !lt.finite() {
		c.warn(g.Line, "layer %q has a singular or overflowing transform and was skipped", layerName(g))
		return nil
	}
	op, err := c.opacityOf(g, p)
	if err != nil {
		return err
	}
	if op == 0 {
		c.note(g.Line, "layer %q has opacity 0 and was skipped (the rasteriser reads opacity 0 as 1)", layerName(g))
		return nil
	}
	clip, clipAll, err := c.clipFor(g, p, cs, 0)
	if err != nil {
		return err
	}
	if clipAll {
		return nil
	}
	var kids []any
	for _, ch := range g.Children {
		k, err := c.element(ch, cs, lt, 0)
		if err != nil {
			return err
		}
		kids = append(kids, k...)
	}
	if len(kids) == 0 {
		c.note(g.Line, "layer %q is empty (or holds only markers) and was skipped", layerName(g))
		return nil
	}
	o := Obj{}
	lid := idName(firstNonEmpty(g.Attr["id"], g.Attr["inkscape:label"]))
	if lid == "" {
		lid = "layer"
	}
	o.Set("id", lid)
	if op < 1 {
		o.Set("opacity", opNum(op))
	}
	if s := formatTransform(lt); s != "" {
		o.Set("transform", s)
	}
	if clip != nil {
		o.Set("clip", clip)
	}
	o.Set("shapes", kids)
	c.bd.layers = append(c.bd.layers, o)
	return nil
}

// viewGroup adds a data-view group to the current body: its child groups are
// the layers (or, with none, the group is one layer).
func (c *conv) viewGroup(g *Node, st *style) error {
	p := props(g)
	if c.hidden(g, p) {
		return nil
	}
	if v, ok := g.Attr["data-viewbox"]; ok {
		vb, ok := c.parseViewBox(v)
		if !ok {
			return errf(KindMarker, g.Line, "bad data-viewbox %q (need x y w h with w,h > 0)", v)
		}
		if !c.bd.vbSet {
			c.bd.vb, c.bd.vbSet = vb, true
		}
	}
	hasG := false
	for _, ch := range g.Children {
		if ch.Name == "g" {
			hasG = true
		}
	}
	if !hasG {
		return c.makeLayer(g, st, ident)
	}
	c.checkUnsupported(g, p)
	cs, err := c.derive(g, st, p)
	if err != nil {
		return err
	}
	cs.zone = nil
	if z, _ := marker(g, "zone"); z != "" {
		return errf(KindMarker, g.Line, "data-zone on a view container is not supported (put it on the layer or the shapes)")
	}
	T, err := c.localTransform(g)
	if err != nil {
		return err
	}
	if op, _ := c.opacityOf(g, p); op < 1 {
		c.warn(g.Line, "opacity on view container %q ignored (set it on the layers)", layerName(g))
	}
	if v := p["clip-path"]; v != "" && v != "none" {
		c.warn(g.Line, "clip-path on view container %q ignored (set it on the layers)", layerName(g))
	}
	var loose []*Node
	flush := func() error {
		if len(loose) == 0 {
			return nil
		}
		var kids []any
		for _, ch := range loose {
			k, err := c.element(ch, cs, T, 0)
			if err != nil {
				return err
			}
			kids = append(kids, k...)
		}
		loose = nil
		if len(kids) > 0 {
			o := Obj{}
			o.Set("id", "base")
			if s := formatTransform(T); s != "" {
				o.Set("transform", s)
			}
			o.Set("shapes", kids)
			c.bd.layers = append(c.bd.layers, o)
		}
		return nil
	}
	for _, ch := range g.Children {
		if ch.Name == "g" {
			if err := flush(); err != nil {
				return err
			}
			if err := c.makeLayer(ch, cs, T); err != nil {
				return err
			}
		} else {
			loose = append(loose, ch)
		}
	}
	return flush()
}
