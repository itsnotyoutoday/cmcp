package svgconv

import (
	"math"
	"strings"
)

// gradient converts a linearGradient/radialGradient into a sprite paint:
// objectBoundingBox units and gradientTransform are folded into user-space
// coordinates, href chains are followed, stop-opacity and the shape's
// fill-opacity become stop alpha. A one-stop gradient becomes its colour.
func (c *conv) gradient(g *Node, user *Node, opacity float64, bb bbox) (any, error) {
	// href chain
	chain := []*Node{g}
	seen := map[*Node]bool{g: true}
	for cur := g; len(chain) < 16; {
		href := firstNonEmpty(cur.Attr["href"], cur.Attr["xlink:href"])
		if !strings.HasPrefix(href, "#") {
			break
		}
		nx := c.ids[href[1:]]
		if nx == nil || seen[nx] || (nx.Name != "linearGradient" && nx.Name != "radialGradient") {
			break
		}
		seen[nx] = true
		chain = append(chain, nx)
		cur = nx
	}
	attr := func(name string) (string, bool) {
		for _, n := range chain {
			if v, ok := n.Attr[name]; ok {
				return strings.TrimSpace(v), true
			}
		}
		return "", false
	}
	var stopNodes []*Node
	for _, n := range chain {
		for _, ch := range n.Children {
			if ch.Name == "stop" {
				stopNodes = append(stopNodes, ch)
			}
		}
		if len(stopNodes) > 0 {
			break
		}
	}
	if len(stopNodes) == 0 {
		c.warn(g.Line, "gradient #%s has no stops: painted as none", g.Attr["id"])
		return nil, nil
	}
	if len(stopNodes) > c.lim.MaxStops {
		return nil, errf(KindLimit, g.Line, "gradient #%s has %d stops (max %d)", g.Attr["id"], len(stopNodes), c.lim.MaxStops)
	}
	var stops []any
	var colors []string
	last := 0.0
	for _, s := range stopNodes {
		sp := props(s)
		off := 0.0
		if v, ok := s.Attr["offset"]; ok {
			f, ok := parseUnit(v)
			if !ok {
				return nil, errf(KindSyntax, s.Line, "bad stop offset %q", v)
			}
			off = clamp01(f)
		}
		if off < last {
			off = last
		}
		last = off
		col := ""
		if tok := strings.TrimSpace(s.Attr["data-color"]); tok != "" {
			if !isToken(tok) {
				return nil, errf(KindMarker, s.Line, "bad stop token colour %q", tok)
			}
			col = tok
		} else {
			raw := firstNonEmpty(sp["stop-color"], "black")
			if strings.EqualFold(raw, "currentcolor") {
				raw = firstNonEmpty(sp["color"], "black")
			}
			cc, ok := parseColor(raw)
			if !ok {
				return nil, errf(KindSyntax, s.Line, "bad stop-color %q", short(raw))
			}
			a := 1.0
			if v, ok := sp["stop-opacity"]; ok {
				f, ok := parseUnit(v)
				if !ok {
					return nil, errf(KindSyntax, s.Line, "bad stop-opacity %q", v)
				}
				a = clamp01(f)
			}
			col = cc.withAlpha(a * opacity).String()
		}
		colors = append(colors, col)
		stops = append(stops, []any{Num(off), col})
	}
	if len(stops) == 1 {
		return colors[0], nil
	}
	spread, _ := attr("spreadMethod")
	switch spread {
	case "", "pad":
		spread = ""
	case "reflect", "repeat":
	default:
		return nil, errf(KindSyntax, g.Line, "bad spreadMethod %q", spread)
	}
	units, _ := attr("gradientUnits")
	bboxUnits := units != "userSpaceOnUse"
	if units != "" && units != "userSpaceOnUse" && units != "objectBoundingBox" {
		return nil, errf(KindSyntax, g.Line, "bad gradientUnits %q", units)
	}
	gt := ident
	if v, ok := attr("gradientTransform"); ok {
		m, msg := parseTransform(v)
		if msg != "" {
			return nil, errf(KindSyntax, g.Line, "gradientTransform: %s", msg)
		}
		gt = m
	}
	total := gt
	if bboxUnits {
		if !bb.ok || bb.w() <= 0 || bb.h() <= 0 {
			c.warn(user.Line, "gradient #%s uses objectBoundingBox units on a shape with a degenerate bounding box (a line?): painted as none", g.Attr["id"])
			return nil, nil
		}
		total = Mat{bb.w(), 0, 0, bb.h(), bb.x0, bb.y0}.Mul(gt)
	}
	// coordinate lookup: number or percentage
	coord := func(name, def string, axis byte) (float64, error) {
		v, ok := attr(name)
		if !ok {
			v = def
		}
		if strings.HasSuffix(v, "%") {
			f, ok := parseNumber(strings.TrimSuffix(v, "%"))
			if !ok {
				return 0, errf(KindSyntax, g.Line, "bad gradient %s=%q", name, v)
			}
			f /= 100
			if bboxUnits {
				return f, nil
			}
			switch axis {
			case 'x':
				return c.vb[0] + f*c.vb[2], nil
			case 'y':
				return c.vb[1] + f*c.vb[3], nil
			}
			return f * math.Sqrt((c.vb[2]*c.vb[2]+c.vb[3]*c.vb[3])/2), nil
		}
		f, ok := parseLength(v)
		if !ok {
			return 0, errf(KindSyntax, g.Line, "bad gradient %s=%q", name, v)
		}
		return f, nil
	}
	o := Obj{}
	if g.Name == "linearGradient" {
		x1, e1 := coord("x1", "0%", 'x')
		y1, e2 := coord("y1", "0%", 'y')
		x2, e3 := coord("x2", "100%", 'x')
		y2, e4 := coord("y2", "0%", 'y')
		for _, e := range []error{e1, e2, e3, e4} {
			if e != nil {
				return nil, e
			}
		}
		ax, ay := total.Apply(x1, y1)
		bx, by := total.Apply(x2, y2)
		o.Set("type", "linear")
		o.Set("x1", Num(ax))
		o.Set("y1", Num(ay))
		o.Set("x2", Num(bx))
		o.Set("y2", Num(by))
	} else {
		cx, e1 := coord("cx", "50%", 'x')
		cy, e2 := coord("cy", "50%", 'y')
		r, e3 := coord("r", "50%", 'r')
		for _, e := range []error{e1, e2, e3} {
			if e != nil {
				return nil, e
			}
		}
		if fx, ok := attr("fx"); ok {
			if fv, ok2 := parseNumber(strings.TrimSuffix(fx, "%")); ok2 {
				if fv != cx && !strings.HasSuffix(fx, "%") || strings.HasSuffix(fx, "%") && fv/100 != cx {
					c.warn(g.Line, "radial gradient #%s has a focal point (fx/fy): not supported, the centre is used", g.Attr["id"])
				}
			}
		}
		if r <= 0 {
			return colors[len(colors)-1], nil // SVG paints the last stop colour
		}
		hx, hy := math.Hypot(total[0], total[1]), math.Hypot(total[2], total[3])
		dot := total[0]*total[2] + total[1]*total[3]
		if math.Abs(hx-hy) > 0.25*math.Min(hx, hy) || math.Abs(dot) > 0.1*hx*hy {
			c.warn(user.Line, "radial gradient #%s is stretched or skewed (non-uniform scale): drawn as a circle of the mean radius", g.Attr["id"])
		}
		ax, ay := total.Apply(cx, cy)
		o.Set("type", "radial")
		o.Set("cx", Num(ax))
		o.Set("cy", Num(ay))
		o.Set("r", Num(r*total.ScaleFactor()))
	}
	o.Set("stops", stops)
	if spread != "" {
		o.Set("spread", spread)
	}
	return o, nil
}
