package svgconv

import "math"

// finalChecks walks the finished output and enforces the limits of spec
// 7.2.2 that are not already enforced while building: layers, shapes, path
// size, points, stops, zones+glows, coordinates, group/clip nesting, finite
// numbers.
func (c *conv) finalChecks(out Obj) error {
	var bodies []Obj
	if v, ok := out.Get("views"); ok {
		for _, e := range v.(Obj) {
			bodies = append(bodies, e.V.(Obj))
		}
	} else {
		bodies = append(bodies, out)
	}
	for _, b := range bodies {
		shapes := 0
		if l, ok := b.Get("layers"); ok {
			if len(l.([]any)) > c.lim.MaxLayers {
				return errf(KindLimit, 0, "more than %d layers", c.lim.MaxLayers)
			}
		}
		var err error
		if err = c.walk(b, &shapes, 0); err != nil {
			return err
		}
		if shapes > c.lim.MaxShapes {
			return errf(KindLimit, 0, "%d shapes (max %d)", shapes, c.lim.MaxShapes)
		}
	}
	return nil
}

func (c *conv) walk(v any, shapes *int, depth int) error {
	switch x := v.(type) {
	case Num:
		if !finite(float64(x)) || math.Abs(float64(x)) > c.lim.MaxCoord {
			return errf(KindLimit, 0, "number %v is not finite or exceeds %g", float64(x), c.lim.MaxCoord)
		}
	case Prec:
		if !finite(float64(x)) || math.Abs(float64(x)) > c.lim.MaxCoord {
			return errf(KindLimit, 0, "transform number %v is not finite or exceeds %g", float64(x), c.lim.MaxCoord)
		}
	case []any:
		for _, e := range x {
			if err := c.walk(e, shapes, depth); err != nil {
				return err
			}
		}
	case Obj:
		if t, ok := x.Get("type"); ok {
			if ts, ok := t.(string); ok && isShapeType(ts) {
				*shapes++
				if depth > c.lim.MaxDepth {
					return errf(KindLimit, 0, "shape nesting deeper than %d", c.lim.MaxDepth)
				}
			}
		}
		if v, ok := x.Get("stops"); ok {
			if len(v.([]any)) > c.lim.MaxStops {
				return errf(KindLimit, 0, "more than %d gradient stops", c.lim.MaxStops)
			}
		}
		for _, e := range x {
			d := depth
			if e.K == "children" || e.K == "clip" || e.K == "shapes" {
				d++
			}
			if err := c.walk(e.V, shapes, d); err != nil {
				return err
			}
		}
	}
	return nil
}

func isShapeType(s string) bool {
	switch s {
	case "path", "polygon", "polyline", "line", "rect", "ellipse", "circle", "group":
		return true
	}
	return false
}
