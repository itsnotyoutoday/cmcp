package svgconv

import (
	"math"
	"regexp"
	"strings"
)

func (c *conv) lenAttr(n *Node, name string, def float64) (float64, error) {
	v, ok := n.Attr[name]
	if !ok {
		return def, nil
	}
	f, ok := parseLength(v)
	if !ok {
		return 0, errf(KindSyntax, n.Line, "bad %s=%q on <%s> (numbers and absolute units only)", name, v, n.Name)
	}
	return f, nil
}

// geometry fills o with the shape's own fields and returns its bounding box.
// skip is true for a shape that renders nothing (zero size).
func (c *conv) geometry(n *Node, o *Obj) (bb bbox, skip bool, err error) {
	num := func(name string) float64 {
		if err != nil {
			return 0
		}
		var v float64
		v, err = c.lenAttr(n, name, 0)
		return v
	}
	switch n.Name {
	case "path":
		d, ok := n.Attr["d"]
		if !ok || strings.TrimSpace(d) == "" {
			c.note(n.Line, "<path> without data skipped")
			return bb, true, nil
		}
		if len(d) > 4*c.lim.MaxPathBytes {
			return bb, false, errf(KindLimit, n.Line, "path data is %d bytes (max %d after normalising)", len(d), c.lim.MaxPathBytes)
		}
		nd, _, b, perr := normalizePath(d, c.lim.MaxSegments, c.lim.MaxCoord)
		if perr != nil {
			if le, ok := perr.(*limitErr); ok {
				return bb, false, errf(KindLimit, n.Line, "%s", le.s)
			}
			return bb, false, errf(KindSyntax, n.Line, "<path>: %v", perr)
		}
		if len(nd) > c.lim.MaxPathBytes {
			return bb, false, errf(KindLimit, n.Line, "path data is %d bytes (max %d)", len(nd), c.lim.MaxPathBytes)
		}
		o.Set("type", "path")
		o.Set("d", nd)
		return b, false, nil
	case "rect":
		x, y, w, h := num("x"), num("y"), num("width"), num("height")
		rx, ry := num("rx"), num("ry")
		if err != nil {
			return
		}
		if w <= 0 || h <= 0 {
			c.note(n.Line, "<rect> with zero or negative size skipped")
			return bb, true, nil
		}
		_, hasRX := n.Attr["rx"]
		_, hasRY := n.Attr["ry"]
		switch {
		case hasRX && !hasRY:
			ry = rx
		case hasRY && !hasRX:
			rx = ry
		}
		rx, ry = math.Max(0, math.Min(rx, w/2)), math.Max(0, math.Min(ry, h/2))
		o.Set("type", "rect")
		o.Set("x", Num(x))
		o.Set("y", Num(y))
		o.Set("w", Num(w))
		o.Set("h", Num(h))
		if rx > 0 && ry > 0 {
			o.Set("rx", Num(rx))
			o.Set("ry", Num(ry))
		}
		bb.add(x, y)
		bb.add(x+w, y+h)
		return
	case "circle":
		cx, cy, r := num("cx"), num("cy"), num("r")
		if err != nil {
			return
		}
		if r <= 0 {
			c.note(n.Line, "<circle> with zero radius skipped")
			return bb, true, nil
		}
		o.Set("type", "circle")
		o.Set("cx", Num(cx))
		o.Set("cy", Num(cy))
		o.Set("r", Num(r))
		bb.add(cx-r, cy-r)
		bb.add(cx+r, cy+r)
		return
	case "ellipse":
		cx, cy, rx, ry := num("cx"), num("cy"), num("rx"), num("ry")
		if err != nil {
			return
		}
		if rx <= 0 || ry <= 0 {
			c.note(n.Line, "<ellipse> with zero radius skipped")
			return bb, true, nil
		}
		o.Set("type", "ellipse")
		o.Set("cx", Num(cx))
		o.Set("cy", Num(cy))
		o.Set("rx", Num(rx))
		o.Set("ry", Num(ry))
		bb.add(cx-rx, cy-ry)
		bb.add(cx+rx, cy+ry)
		return
	case "line":
		x1, y1, x2, y2 := num("x1"), num("y1"), num("x2"), num("y2")
		if err != nil {
			return
		}
		o.Set("type", "line")
		o.Set("x1", Num(x1))
		o.Set("y1", Num(y1))
		o.Set("x2", Num(x2))
		o.Set("y2", Num(y2))
		bb.add(x1, y1)
		bb.add(x2, y2)
		return
	case "polygon", "polyline":
		pts, ok := parseNumberList(n.Attr["points"])
		if !ok {
			return bb, false, errf(KindSyntax, n.Line, "bad points=%q on <%s>", short(n.Attr["points"]), n.Name)
		}
		if len(pts)%2 == 1 {
			c.warn(n.Line, "<%s> has an odd number of coordinates: the last one was dropped", n.Name)
			pts = pts[:len(pts)-1]
		}
		if len(pts) < 4 {
			c.note(n.Line, "<%s> with fewer than 2 points skipped", n.Name)
			return bb, true, nil
		}
		if len(pts)/2 > c.lim.MaxPoints {
			return bb, false, errf(KindLimit, n.Line, "<%s> has %d points (max %d)", n.Name, len(pts)/2, c.lim.MaxPoints)
		}
		arr := make([]any, len(pts))
		for i, v := range pts {
			arr[i] = Num(v)
			if i%2 == 0 {
				bb.add(v, pts[i+1])
			}
		}
		o.Set("type", n.Name)
		o.Set("points", arr)
		return
	}
	return bb, true, nil
}

func short(s string) string {
	if len(s) > 40 {
		return s[:40] + "..."
	}
	return s
}

var urlRe = regexp.MustCompile(`^url\(\s*['"]?#([^'")\s]+)['"]?\s*\)\s*(.*)$`)

// paint resolves a fill or stroke value. It returns nil for "no paint".
func (c *conv) paint(n *Node, raw, dataTok string, opacity float64, color string, bb bbox) (any, error) {
	if dataTok != "" {
		if !isToken(dataTok) {
			return nil, errf(KindMarker, n.Line, "bad token colour %q (expected @name such as @color.panel)", dataTok)
		}
		if opacity < 1 {
			c.warn(n.Line, "fill-opacity/stroke-opacity cannot be applied to the token colour %s and was ignored", dataTok)
		}
		return dataTok, nil
	}
	raw = strings.TrimSpace(raw)
	switch {
	case raw == "" || raw == "none":
		return nil, nil
	case strings.EqualFold(raw, "currentcolor"):
		raw = color
		if strings.EqualFold(raw, "currentcolor") {
			raw = "black"
		}
	}
	if isToken(raw) {
		if opacity < 1 {
			c.warn(n.Line, "fill-opacity/stroke-opacity cannot be applied to the token colour %s and was ignored", raw)
		}
		return raw, nil
	}
	if strings.HasPrefix(strings.ToLower(raw), "url(") {
		m := urlRe.FindStringSubmatch(raw)
		if m == nil {
			return nil, errf(KindSyntax, n.Line, "bad paint %q", short(raw))
		}
		g := c.ids[m[1]]
		fallback := strings.TrimSpace(m[2])
		if g == nil || (g.Name != "linearGradient" && g.Name != "radialGradient") {
			if g != nil && (g.Name == "pattern") {
				c.warn(n.Line, "pattern fill %q is not supported", "#"+m[1])
				if fallback == "" {
					return nil, nil
				}
			} else if fallback == "" {
				return nil, errf(KindSyntax, n.Line, "paint refers to #%s, which is not a gradient in this file", m[1])
			}
			return c.paint(n, fallback, "", opacity, color, bb)
		}
		return c.gradient(g, n, opacity, bb)
	}
	col, ok := parseColor(raw)
	if !ok {
		return nil, errf(KindSyntax, n.Line, "bad colour %q on <%s>", short(raw), n.Name)
	}
	col = col.withAlpha(opacity)
	if col.a == 0 {
		return nil, nil
	}
	return col.String(), nil
}

// leaf converts a drawable primitive.
func (c *conv) leaf(n *Node, st *style, ctm Mat, depth int) ([]any, error) {
	p := props(n)
	if c.hidden(n, p) {
		return nil, nil
	}
	if gid, isGlow := marker(n, "glow"); isGlow && (n.Name == "circle" || n.Name == "ellipse") {
		return nil, c.glow(n, gid, p, st, ctm)
	} else if isGlow {
		return nil, errf(KindMarker, n.Line, "a glow anchor must be a <circle> (found <%s>)", n.Name)
	}
	c.checkUnsupported(n, p)
	cs, err := c.derive(n, st, p)
	if err != nil {
		return nil, err
	}
	T, err := c.localTransform(n)
	if err != nil {
		return nil, err
	}
	if T.Det() == 0 {
		c.warn(n.Line, "<%s> has a singular transform: not rendered", n.Name)
		return nil, nil
	}
	op, err := c.opacityOf(n, p)
	if err != nil {
		return nil, err
	}
	o := Obj{}
	bb, skip, err := c.geometry(n, &o)
	if err != nil {
		return nil, err
	}
	if skip {
		return nil, nil
	}
	if depth+1 > c.lim.MaxDepth {
		return nil, errf(KindLimit, n.Line, "group nesting deeper than %d", c.lim.MaxDepth-1)
	}
	clip, clipAll, err := c.clipFor(n, p, cs, depth+1)
	if err != nil {
		return nil, err
	}
	if clipAll {
		return nil, nil
	}
	var fill any
	if n.Name != "line" {
		fill, err = c.paint(n, cs.fill, cs.dataFill, cs.fillOp, cs.color, bb)
		if err != nil {
			return nil, err
		}
	}
	var strokeObj Obj
	if cs.strokeW > 0 {
		sp, err := c.paint(n, cs.stroke, cs.dataStroke, cs.strokeOp, cs.color, bb)
		if err != nil {
			return nil, err
		}
		if sp != nil {
			strokeObj.Set("paint", sp)
			w := math.Round(cs.strokeW*1000) / 1000
			if w == 0 {
				w = 0.001
			}
			strokeObj.Set("width", Num(w))
			if cs.cap != "butt" {
				strokeObj.Set("cap", cs.cap)
			}
			if cs.join != "miter" {
				strokeObj.Set("join", cs.join)
			}
			if cs.join == "miter" && cs.miter != 4 {
				strokeObj.Set("miterLimit", Num(cs.miter))
			}
		}
	}
	zoneID := ""
	if cs.zone != nil {
		zoneID = cs.zone.id
	}
	if fill == nil && strokeObj == nil && zoneID == "" {
		return nil, nil // draws nothing
	}
	if op == 0 {
		fill, strokeObj = nil, nil // invisible; only a zone region remains
		if zoneID == "" {
			return nil, nil
		}
	}
	if fill == nil {
		o.Set("fill", "none")
	} else {
		o.Set("fill", fill)
	}
	if cs.fillRule == "evenodd" && n.Name != "line" {
		o.Set("fillRule", "evenodd")
	}
	if strokeObj != nil {
		o.Set("stroke", strokeObj)
	}
	wrap := op < 1 && op > 0 && fill != nil && strokeObj != nil
	if op < 1 && op > 0 && !wrap {
		o.Set("opacity", opNum(op))
	}
	if s := formatTransform(T); s != "" {
		o.Set("transform", s)
	}
	if clip != nil {
		o.Set("clip", clip)
	}
	if zoneID != "" {
		o.Set("zone", zoneID)
		c.registerZone(cs.zone)
	}
	if err := c.addShape(n.Line); err != nil {
		return nil, err
	}
	if wrap {
		if depth+2 > c.lim.MaxDepth {
			return nil, errf(KindLimit, n.Line, "group nesting deeper than %d", c.lim.MaxDepth-1)
		}
		if err := c.addShape(n.Line); err != nil {
			return nil, err
		}
		g := Obj{}
		g.Set("type", "group")
		g.Set("opacity", opNum(op))
		g.Set("children", []any{o})
		return []any{g}, nil
	}
	return []any{o}, nil
}

func (c *conv) registerZone(z *zoneInfo) {
	cur, ok := c.bd.zoneIdx[z.id]
	if !ok {
		cp := *z
		c.bd.zoneIdx[z.id] = &cp
		c.bd.zones = append(c.bd.zones, &cp)
		return
	}
	merge := func(dst *string, src, what string) {
		switch {
		case src == "":
		case *dst == "":
			*dst = src
		case *dst != src:
			c.warn(z.line, "zone %q: conflicting %s (%q vs %q): the first is kept", z.id, what, *dst, src)
		}
	}
	merge(&cur.color, z.color, "data-zone-color")
	merge(&cur.tint, z.tint, "data-tint")
	merge(&cur.label, z.label, "data-label")
}

// glow converts a marked circle into a glow anchor of the current body.
func (c *conv) glow(n *Node, gid string, p map[string]string, st *style, ctm Mat) error {
	if !zoneIDRe.MatchString(gid) {
		return errf(KindMarker, n.Line, "glow id %q is invalid (use %s)", gid, zoneIDRe.String())
	}
	if c.bd.glowIDs[gid] {
		return errf(KindMarker, n.Line, "glow id %q defined twice in the same view", gid)
	}
	cs, err := c.derive(n, st, p)
	if err != nil {
		return err
	}
	T, err := c.localTransform(n)
	if err != nil {
		return err
	}
	M := ctm.Mul(T)
	var cx, cy, r float64
	if cx, err = c.lenAttr(n, "cx", 0); err != nil {
		return err
	}
	if cy, err = c.lenAttr(n, "cy", 0); err != nil {
		return err
	}
	if n.Name == "circle" {
		r, err = c.lenAttr(n, "r", 0)
	} else {
		var rx, ry float64
		if rx, err = c.lenAttr(n, "rx", 0); err == nil {
			ry, err = c.lenAttr(n, "ry", 0)
		}
		if rx != ry {
			c.warn(n.Line, "glow %q is an ellipse: its mean radius is used", gid)
		}
		r = (rx + ry) / 2
	}
	if err != nil {
		return err
	}
	if r <= 0 {
		return errf(KindMarker, n.Line, "glow %q needs a radius > 0", gid)
	}
	x, y := M.Apply(cx, cy)
	hx, hy := math.Hypot(M[0], M[1]), math.Hypot(M[2], M[3])
	if math.Abs(hx-hy) > 1e-3*math.Max(hx, hy) {
		c.warn(n.Line, "glow %q is under a non-uniform scale: radius approximated", gid)
	}
	rr := r * M.ScaleFactor()
	var gbb bbox
	gbb.add(cx-r, cy-r)
	gbb.add(cx+r, cy+r)
	col, err := c.glowColor(n, cs, gbb)
	if err != nil {
		return err
	}
	g := Obj{}
	g.Set("id", gid)
	g.Set("x", Num(x))
	g.Set("y", Num(y))
	g.Set("r", Num(rr))
	g.Set("color", col)
	if v, ok := n.Attr["data-intensity"]; ok {
		f, ok := parseNumber(v)
		if !ok || f < 0 || f > 1 {
			return errf(KindMarker, n.Line, "glow %q: data-intensity %q must be 0..1", gid, v)
		}
		if f < 0.001 {
			c.warn(n.Line, "glow %q: intensity 0 is written as 0.001 (the rasteriser reads 0 as the default 1); drive it with data-bind instead", gid)
			f = 0.001
		}
		g.Set("intensity", Num(f))
	}
	if v := strings.TrimSpace(n.Attr["data-bind"]); v != "" {
		if len(v) > 512 {
			return errf(KindLimit, n.Line, "glow %q: data-bind longer than 512 characters", gid)
		}
		g.Set("bind", v)
	}
	c.bd.glowIDs[gid] = true
	c.bd.glows = append(c.bd.glows, g)
	return nil
}

func (c *conv) glowColor(n *Node, cs *style, bb bbox) (string, error) {
	pv, err := c.paint(n, cs.fill, cs.dataFill, cs.fillOp, cs.color, bb)
	if err != nil {
		return "", err
	}
	switch v := pv.(type) {
	case string:
		return v, nil
	case Obj:
		// a radial/linear gradient: use its first stop colour
		if sv, ok := v.Get("stops"); ok {
			if st, ok := sv.([]any); ok && len(st) > 0 {
				if pair, ok := st[0].([]any); ok && len(pair) == 2 {
					if s, ok := pair[1].(string); ok {
						c.warn(n.Line, "glow colour taken from the first stop of a gradient")
						return s, nil
					}
				}
			}
		}
	}
	return "", errf(KindMarker, n.Line, "glow needs a visible fill colour (or data-fill=\"@token\")")
}
