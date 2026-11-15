package svgconv

import (
	"regexp"
	"strings"
)

// presentation attributes that the style machinery reads (all may also come
// from the style="..." attribute, which wins).
var presentationAttrs = []string{
	"fill", "fill-opacity", "fill-rule", "stroke", "stroke-width", "stroke-linecap",
	"stroke-linejoin", "stroke-miterlimit", "stroke-opacity", "stroke-dasharray",
	"opacity", "clip-path", "clip-rule", "display", "visibility", "color",
	"stop-color", "stop-opacity", "filter", "mask", "marker-start", "marker-mid",
	"marker-end", "mix-blend-mode", "paint-order",
}

var cssComment = regexp.MustCompile(`(?s)/\*.*?\*/`)

// parseStyle reads inline CSS declarations. Selectors and at-rules are not
// supported (style sheets are dropped with a warning elsewhere).
func parseStyle(s string) map[string]string {
	out := map[string]string{}
	s = cssComment.ReplaceAllString(s, "")
	depth := 0
	start := 0
	flush := func(end int) {
		decl := s[start:end]
		if i := strings.IndexByte(decl, ':'); i > 0 {
			k := strings.ToLower(strings.TrimSpace(decl[:i]))
			vv := strings.TrimSpace(decl[i+1:])
			if strings.HasSuffix(strings.ToLower(vv), "!important") {
				vv = strings.TrimSpace(vv[:len(vv)-len("!important")])
			}
			if k != "" {
				out[k] = vv
			}
		}
	}
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ';':
			if depth == 0 {
				flush(i)
				start = i + 1
			}
		}
	}
	flush(len(s))
	return out
}

// props merges presentation attributes with the style attribute.
func props(n *Node) map[string]string {
	p := map[string]string{}
	for _, k := range presentationAttrs {
		if v, ok := n.Attr[k]; ok {
			p[k] = strings.TrimSpace(v)
		}
	}
	if st, ok := n.Attr["style"]; ok {
		for k, v := range parseStyle(st) {
			p[k] = v
		}
	}
	return p
}

// style is the inherited paint state.
type style struct {
	fill, stroke         string // raw paint values
	dataFill, dataStroke string // CMCP token overrides
	fillOp, strokeOp     float64
	fillRule, clipRule   string
	strokeW              float64
	cap, join            string
	miter                float64
	color                string
	zone                 *zoneInfo
}

func rootStyle() *style {
	return &style{fill: "black", stroke: "none", fillOp: 1, strokeOp: 1, fillRule: "nonzero", clipRule: "nonzero",
		strokeW: 1, cap: "butt", join: "miter", miter: 4, color: "black"}
}

type zoneInfo struct {
	id, color, tint, label string
	line                   int
}

var zoneIDRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
var viewNameRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// marker returns the CMCP marker named key on n: data-<key>="x", or an id or
// inkscape:label of the form "<key>:x".
func marker(n *Node, key string) (string, bool) {
	if v, ok := n.Attr["data-"+key]; ok {
		return strings.TrimSpace(v), true
	}
	for _, a := range []string{"id", "inkscape:label"} {
		if v, ok := n.Attr[a]; ok && strings.HasPrefix(v, key+":") {
			return strings.TrimSpace(v[len(key)+1:]), true
		}
	}
	return "", false
}

func (c *conv) checkUnsupported(n *Node, p map[string]string) {
	if v := p["stroke-dasharray"]; v != "" && v != "none" {
		c.warn(n.Line, "stroke-dasharray is not supported: <%s> is drawn with a solid stroke", n.Name)
	}
	if v := p["filter"]; v != "" && v != "none" {
		c.warn(n.Line, "filter/blur is not supported and was dropped from <%s>", n.Name)
	}
	if v := p["mask"]; v != "" && v != "none" {
		c.warn(n.Line, "mask is not supported and was dropped from <%s>", n.Name)
	}
	for _, k := range []string{"marker-start", "marker-mid", "marker-end"} {
		if v := p[k]; v != "" && v != "none" {
			c.warn(n.Line, "%s is not supported and was dropped from <%s>", k, n.Name)
		}
	}
	if v := p["mix-blend-mode"]; v != "" && v != "normal" {
		c.warn(n.Line, "mix-blend-mode %q is not supported and was dropped from <%s>", v, n.Name)
	}
	if v := p["paint-order"]; v != "" && v != "normal" && v != "fill stroke markers" {
		c.warn(n.Line, "paint-order %q is not supported (fill is drawn before stroke)", v)
	}
	if _, ok := n.Attr["class"]; ok {
		c.warn(n.Line, "class=%q ignored: style sheets and classes are not supported (use attributes or style=\"\")", n.Attr["class"])
	}
}

// derive computes the child style from the parent style and an element's properties.
func (c *conv) derive(n *Node, parent *style, p map[string]string) (*style, error) {
	s := *parent
	bad := func(prop, v string) error {
		return errf(KindSyntax, n.Line, "bad %s value %q on <%s>", prop, v, n.Name)
	}
	if v, ok := p["fill"]; ok && v != "inherit" {
		s.fill, s.dataFill = v, ""
	}
	if v, ok := n.Attr["data-fill"]; ok {
		s.dataFill = strings.TrimSpace(v)
	}
	if v, ok := p["stroke"]; ok && v != "inherit" {
		s.stroke, s.dataStroke = v, ""
	}
	if v, ok := n.Attr["data-stroke"]; ok {
		s.dataStroke = strings.TrimSpace(v)
	}
	if v, ok := p["color"]; ok && v != "inherit" {
		s.color = v
	}
	unit := func(prop string, dst *float64) error {
		if v, ok := p[prop]; ok && v != "inherit" {
			f, ok := parseUnit(v)
			if !ok {
				return bad(prop, v)
			}
			*dst = clamp01(f)
		}
		return nil
	}
	if err := unit("fill-opacity", &s.fillOp); err != nil {
		return nil, err
	}
	if err := unit("stroke-opacity", &s.strokeOp); err != nil {
		return nil, err
	}
	if v, ok := p["fill-rule"]; ok && v != "inherit" {
		if v != "nonzero" && v != "evenodd" {
			return nil, bad("fill-rule", v)
		}
		s.fillRule = v
	}
	if v, ok := p["clip-rule"]; ok && v != "inherit" {
		if v != "nonzero" && v != "evenodd" {
			return nil, bad("clip-rule", v)
		}
		s.clipRule = v
	}
	if v, ok := p["stroke-width"]; ok && v != "inherit" {
		f, ok := parseLength(v)
		if !ok || f < 0 {
			return nil, bad("stroke-width", v)
		}
		s.strokeW = f
	}
	if v, ok := p["stroke-linecap"]; ok && v != "inherit" {
		if v != "butt" && v != "round" && v != "square" {
			return nil, bad("stroke-linecap", v)
		}
		s.cap = v
	}
	if v, ok := p["stroke-linejoin"]; ok && v != "inherit" {
		switch v {
		case "miter", "round", "bevel":
			s.join = v
		case "miter-clip", "arcs":
			c.warn(n.Line, "stroke-linejoin %q is not supported: using miter", v)
			s.join = "miter"
		default:
			return nil, bad("stroke-linejoin", v)
		}
	}
	if v, ok := p["stroke-miterlimit"]; ok && v != "inherit" {
		f, ok := parseNumber(v)
		if !ok || f < 1 {
			return nil, bad("stroke-miterlimit", v)
		}
		s.miter = f
	}
	// CMCP zone marker
	if id, ok := marker(n, "zone"); ok {
		if !zoneIDRe.MatchString(id) {
			return nil, errf(KindMarker, n.Line, "zone id %q is invalid (use %s)", id, zoneIDRe.String())
		}
		z := &zoneInfo{id: id, line: n.Line}
		z.color = strings.TrimSpace(n.Attr["data-zone-color"])
		z.tint = strings.TrimSpace(n.Attr["data-tint"])
		z.label = strings.TrimSpace(n.Attr["data-label"])
		if z.color != "" {
			if _, isTok := tokenOrColor(z.color); !isTok && !isHexColor(z.color) {
				col, ok := parseColor(z.color)
				if !ok {
					return nil, errf(KindMarker, n.Line, "zone %q: bad data-zone-color %q", id, z.color)
				}
				z.color = col.String()
			}
		}
		if len(z.tint) > 512 {
			return nil, errf(KindLimit, n.Line, "zone %q: data-tint longer than 512 characters", id)
		}
		s.zone = z
	}
	return &s, nil
}

func tokenOrColor(s string) (string, bool) { return s, isToken(s) }

var hexColorRe = regexp.MustCompile(`^#([0-9a-fA-F]{3,4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)

func isHexColor(s string) bool { return hexColorRe.MatchString(s) }
