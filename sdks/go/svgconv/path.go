package svgconv

import (
	"fmt"
	"math"
	"strings"
)

// bbox is an axis-aligned box in a shape's own coordinates.
type bbox struct {
	x0, y0, x1, y1 float64
	ok             bool
}

func (b *bbox) add(x, y float64) {
	if !b.ok {
		*b = bbox{x, y, x, y, true}
		return
	}
	b.x0, b.y0 = math.Min(b.x0, x), math.Min(b.y0, y)
	b.x1, b.y1 = math.Max(b.x1, x), math.Max(b.y1, y)
}

func (b bbox) w() float64 { return b.x1 - b.x0 }
func (b bbox) h() float64 { return b.y1 - b.y0 }

var argCount = map[byte]int{'M': 2, 'L': 2, 'H': 1, 'V': 1, 'C': 6, 'S': 4, 'Q': 4, 'T': 2, 'A': 7, 'Z': 0}

// normalizePath parses SVG path data (compact number forms, implicit command
// repetition, arc flags without separators) and rewrites it with absolute
// commands, explicit repetition and numbers rounded to 3 decimals. It returns
// the new data, the number of segments (arcs counted as 4), and the bounding
// box (curves sampled).
func normalizePath(d string, maxSeg int, maxCoord float64) (string, int, bbox, error) {
	var out strings.Builder
	var bb bbox
	segs := 0
	n := len(d)
	i := 0
	var cx, cy, sx, sy float64 // current and subpath start
	var cmd byte
	first := true
	var lastCmd byte
	var lcx, lcy float64 // last control point for S/T bbox purposes
	emit := func(c byte, args ...float64) {
		if out.Len() > 0 {
			out.WriteByte(' ')
		}
		out.WriteByte(c)
		for _, a := range args {
			out.WriteByte(' ')
			out.WriteString(fmtNum(a))
		}
	}
	for {
		i = skipWSComma(d, i)
		if i >= n {
			break
		}
		c := d[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			if _, ok := argCount[c&^0x20]; !ok {
				return "", 0, bb, fmt.Errorf("unknown path command %q at offset %d", c, i)
			}
			cmd = c
			i++
			if first && cmd != 'M' && cmd != 'm' {
				return "", 0, bb, fmt.Errorf("path data must start with M")
			}
			first = false
			if cmd == 'Z' || cmd == 'z' {
				emit('Z')
				segs++
				cx, cy = sx, sy
				lastCmd = 'Z'
				continue
			}
		} else if cmd == 0 || cmd == 'Z' || cmd == 'z' {
			return "", 0, bb, fmt.Errorf("unexpected data at offset %d", i)
		}
		up := cmd &^ 0x20
		rel := cmd >= 'a'
		need := argCount[up]
		args := make([]float64, 0, 7)
		for len(args) < need {
			i = skipWSComma(d, i)
			if up == 'A' && (len(args) == 3 || len(args) == 4) {
				if i >= n || (d[i] != '0' && d[i] != '1') {
					return "", 0, bb, fmt.Errorf("bad arc flag at offset %d", i)
				}
				args = append(args, float64(d[i]-'0'))
				i++
				continue
			}
			v, nx, ok := scanNumber(d, i)
			if !ok {
				return "", 0, bb, fmt.Errorf("bad number at offset %d", i)
			}
			args = append(args, v)
			i = nx
		}
		segs++
		if up == 'A' {
			segs += 3
		}
		if segs > maxSeg {
			return "", 0, bb, &limitErr{fmt.Sprintf("path has more than %d segments", maxSeg)}
		}
		// absolute-ise
		ox, oy := cx, cy
		abs := func(k int) { // args[k], args[k+1] are a point
			if rel {
				args[k] += ox
				args[k+1] += oy
			}
		}
		switch up {
		case 'M':
			abs(0)
			emit('M', args[0], args[1])
			cx, cy, sx, sy = args[0], args[1], args[0], args[1]
			bb.add(cx, cy)
			if cmd == 'M' {
				cmd = 'L'
			} else {
				cmd = 'l'
			}
		case 'L':
			abs(0)
			emit('L', args[0], args[1])
			cx, cy = args[0], args[1]
			bb.add(cx, cy)
		case 'H':
			if rel {
				args[0] += ox
			}
			emit('H', args[0])
			cx = args[0]
			bb.add(cx, cy)
		case 'V':
			if rel {
				args[0] += oy
			}
			emit('V', args[0])
			cy = args[0]
			bb.add(cx, cy)
		case 'C':
			abs(0)
			abs(2)
			abs(4)
			emit('C', args...)
			cubicBox(&bb, cx, cy, args[0], args[1], args[2], args[3], args[4], args[5])
			lcx, lcy = args[2], args[3]
			cx, cy = args[4], args[5]
		case 'S':
			abs(0)
			abs(2)
			emit('S', args...)
			x1, y1 := cx, cy
			if lastCmd == 'C' || lastCmd == 'S' {
				x1, y1 = 2*cx-lcx, 2*cy-lcy
			}
			cubicBox(&bb, cx, cy, x1, y1, args[0], args[1], args[2], args[3])
			lcx, lcy = args[0], args[1]
			cx, cy = args[2], args[3]
		case 'Q':
			abs(0)
			abs(2)
			emit('Q', args...)
			quadBox(&bb, cx, cy, args[0], args[1], args[2], args[3])
			lcx, lcy = args[0], args[1]
			cx, cy = args[2], args[3]
		case 'T':
			abs(0)
			emit('T', args...)
			x1, y1 := cx, cy
			if lastCmd == 'Q' || lastCmd == 'T' {
				x1, y1 = 2*cx-lcx, 2*cy-lcy
			}
			quadBox(&bb, cx, cy, x1, y1, args[0], args[1])
			lcx, lcy = x1, y1
			cx, cy = args[0], args[1]
		case 'A':
			abs(5)
			rx, ry := math.Abs(args[0]), math.Abs(args[1])
			emit('A', rx, ry, args[2], args[3], args[4], args[5], args[6])
			arcBox(&bb, cx, cy, rx, ry, args[2], args[3] != 0, args[4] != 0, args[5], args[6])
			cx, cy = args[5], args[6]
		}
		lastCmd = up
		for _, a := range args {
			if !finite(a) {
				return "", 0, bb, fmt.Errorf("non-finite number in path")
			}
			if math.Abs(a) > maxCoord {
				return "", 0, bb, &limitErr{fmt.Sprintf("path coordinate %g exceeds %g", a, maxCoord)}
			}
		}
		if !finite(cx) || !finite(cy) {
			return "", 0, bb, fmt.Errorf("path coordinates overflow")
		}
	}
	if first {
		return "", 0, bb, fmt.Errorf("empty path data")
	}
	return out.String(), segs, bb, nil
}

// limitErr marks a limit failure inside normalizePath.
type limitErr struct{ s string }

func (e *limitErr) Error() string { return e.s }

func cubicBox(bb *bbox, x0, y0, x1, y1, x2, y2, x3, y3 float64) {
	const steps = 16
	for k := 1; k <= steps; k++ {
		t := float64(k) / steps
		u := 1 - t
		bb.add(u*u*u*x0+3*u*u*t*x1+3*u*t*t*x2+t*t*t*x3, u*u*u*y0+3*u*u*t*y1+3*u*t*t*y2+t*t*t*y3)
	}
}

func quadBox(bb *bbox, x0, y0, x1, y1, x2, y2 float64) {
	const steps = 12
	for k := 1; k <= steps; k++ {
		t := float64(k) / steps
		u := 1 - t
		bb.add(u*u*x0+2*u*t*x1+t*t*x2, u*u*y0+2*u*t*y1+t*t*y2)
	}
}

// arcBox samples an SVG elliptical arc (endpoint parameterisation) into bb.
func arcBox(bb *bbox, x1, y1, rx, ry, rotDeg float64, large, sweep bool, x2, y2 float64) {
	if x1 == x2 && y1 == y2 {
		return
	}
	if rx == 0 || ry == 0 {
		bb.add(x2, y2)
		return
	}
	phi := rotDeg * math.Pi / 180
	cp, sp := math.Cos(phi), math.Sin(phi)
	dx, dy := (x1-x2)/2, (y1-y2)/2
	x1p, y1p := cp*dx+sp*dy, -sp*dx+cp*dy
	lam := x1p*x1p/(rx*rx) + y1p*y1p/(ry*ry)
	if lam > 1 {
		s := math.Sqrt(lam)
		rx, ry = rx*s, ry*s
	}
	num := rx*rx*ry*ry - rx*rx*y1p*y1p - ry*ry*x1p*x1p
	den := rx*rx*y1p*y1p + ry*ry*x1p*x1p
	co := 0.0
	if den != 0 && num > 0 {
		co = math.Sqrt(num / den)
	}
	if large == sweep {
		co = -co
	}
	cxp, cyp := co*rx*y1p/ry, -co*ry*x1p/rx
	cx := cp*cxp - sp*cyp + (x1+x2)/2
	cy := sp*cxp + cp*cyp + (y1+y2)/2
	ang := func(ux, uy, vx, vy float64) float64 {
		return math.Atan2(ux*vy-uy*vx, ux*vx+uy*vy)
	}
	th1 := ang(1, 0, (x1p-cxp)/rx, (y1p-cyp)/ry)
	dth := ang((x1p-cxp)/rx, (y1p-cyp)/ry, (-x1p-cxp)/rx, (-y1p-cyp)/ry)
	if !sweep && dth > 0 {
		dth -= 2 * math.Pi
	} else if sweep && dth < 0 {
		dth += 2 * math.Pi
	}
	const steps = 32
	for k := 1; k <= steps; k++ {
		t := th1 + dth*float64(k)/steps
		ex, ey := rx*math.Cos(t), ry*math.Sin(t)
		bb.add(cp*ex-sp*ey+cx, sp*ex+cp*ey+cy)
	}
}
