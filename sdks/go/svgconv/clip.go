package svgconv

import (
	"strings"
)

// clipFor converts the clip-path of n. clipAll is true when the clip is empty
// and the element is therefore invisible.
func (c *conv) clipFor(n *Node, p map[string]string, st *style, cdepth int) (Obj, bool, error) {
	v := p["clip-path"]
	if v == "" || v == "none" {
		return nil, false, nil
	}
	m := urlRe.FindStringSubmatch(v)
	if m == nil {
		c.warn(n.Line, "clip-path %q is not a url(#id) reference: ignored", short(v))
		return nil, false, nil
	}
	cp := c.ids[m[1]]
	if cp == nil || cp.Name != "clipPath" {
		return nil, false, errf(KindSyntax, n.Line, "clip-path refers to #%s, which is not a <clipPath> in this file", m[1])
	}
	return c.clipShape(cp, st, cdepth+1)
}

func (c *conv) clipShape(cp *Node, st *style, cdepth int) (Obj, bool, error) {
	if cdepth > c.lim.MaxDepth {
		return nil, false, errf(KindLimit, cp.Line, "clip nesting deeper than %d", c.lim.MaxDepth)
	}
	if err := c.tick(cp.Line); err != nil {
		return nil, false, err
	}
	if u := cp.Attr["clipPathUnits"]; u != "" && u != "userSpaceOnUse" {
		return nil, false, errf(KindUnsupported, cp.Line, "clipPathUnits=%q is not supported (use userSpaceOnUse, the Inkscape default)", u)
	}
	pp := props(cp)
	if v := pp["clip-path"]; v != "" && v != "none" {
		c.warn(cp.Line, "clip-path on <clipPath> (clip intersection) is not supported and was ignored")
	}
	cs, err := c.derive(cp, st, pp)
	if err != nil {
		return nil, false, err
	}
	var kids []any
	for _, ch := range cp.Children {
		k, err := c.clipChild(ch, cs, cdepth+1)
		if err != nil {
			return nil, false, err
		}
		kids = append(kids, k...)
	}
	if len(kids) == 0 {
		c.warn(cp.Line, "clipPath #%s has no usable shapes: elements using it are clipped away entirely", cp.Attr["id"])
		return nil, true, nil
	}
	T, err := c.localTransform(cp)
	if err != nil {
		return nil, false, err
	}
	if len(kids) == 1 && T.isIdentity() {
		return kids[0].(Obj), false, nil
	}
	if err := c.addShape(cp.Line); err != nil {
		return nil, false, err
	}
	g := Obj{}
	g.Set("type", "group")
	if s := formatTransform(T); s != "" {
		g.Set("transform", s)
	}
	g.Set("children", kids)
	return g, false, nil
}

// clipChild converts one child of a clipPath: geometry only, no paint.
func (c *conv) clipChild(ch *Node, st *style, cdepth int) ([]any, error) {
	if err := c.tick(ch.Line); err != nil {
		return nil, err
	}
	if cdepth > c.lim.MaxDepth {
		return nil, errf(KindLimit, ch.Line, "clip nesting deeper than %d", c.lim.MaxDepth)
	}
	switch ch.Name {
	case "path", "rect", "circle", "ellipse", "polygon", "polyline":
		p := props(ch)
		cs, err := c.derive(ch, st, p)
		if err != nil {
			return nil, err
		}
		var o Obj
		_, skip, err := c.geometry(ch, &o)
		if err != nil {
			return nil, err
		}
		if skip {
			return nil, nil
		}
		if cs.clipRule == "evenodd" {
			o.Set("fillRule", "evenodd")
		}
		T, err := c.localTransform(ch)
		if err != nil {
			return nil, err
		}
		if s := formatTransform(T); s != "" {
			o.Set("transform", s)
		}
		clip, all, err := c.clipFor(ch, p, cs, cdepth)
		if err != nil {
			return nil, err
		}
		if all {
			return nil, nil
		}
		if clip != nil {
			o.Set("clip", clip)
		}
		if err := c.addShape(ch.Line); err != nil {
			return nil, err
		}
		return []any{o}, nil
	case "g", "use":
		var inner []*Node
		var T Mat = ident
		if ch.Name == "use" {
			href := firstNonEmpty(ch.Attr["href"], ch.Attr["xlink:href"])
			t := c.ids[strings.TrimPrefix(href, "#")]
			if !strings.HasPrefix(href, "#") || t == nil {
				c.warn(ch.Line, "<use> inside clipPath with an unusable reference dropped")
				return nil, nil
			}
			if c.useStack[t] {
				return nil, errf(KindUnsupported, ch.Line, "<use> refers to #%s recursively", t.Attr["id"])
			}
			c.useStack[t] = true
			defer delete(c.useStack, t)
			inner = []*Node{t}
			tx, _ := c.lenAttr(ch, "x", 0)
			ty, _ := c.lenAttr(ch, "y", 0)
			T = Mat{1, 0, 0, 1, tx, ty}
		} else {
			inner = ch.Children
		}
		p := props(ch)
		cs, err := c.derive(ch, st, p)
		if err != nil {
			return nil, err
		}
		var kids []any
		for _, x := range inner {
			k, err := c.clipChild(x, cs, cdepth+1)
			if err != nil {
				return nil, err
			}
			kids = append(kids, k...)
		}
		if len(kids) == 0 {
			return nil, nil
		}
		lt, err := c.localTransform(ch)
		if err != nil {
			return nil, err
		}
		lt = lt.Mul(T)
		if len(kids) == 1 && lt.isIdentity() {
			return kids, nil
		}
		if err := c.addShape(ch.Line); err != nil {
			return nil, err
		}
		g := Obj{}
		g.Set("type", "group")
		if s := formatTransform(lt); s != "" {
			g.Set("transform", s)
		}
		g.Set("children", kids)
		return []any{g}, nil
	case "line":
		c.warn(ch.Line, "<line> inside clipPath has no area and was ignored")
	default:
		c.warn(ch.Line, "<%s> inside clipPath is not supported and was ignored", ch.Name)
	}
	return nil, nil
}
