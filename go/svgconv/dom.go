package svgconv

import (
	"bytes"
	"encoding/xml"
	"io"
	"regexp"
	"strings"
)

// Node is one element of the parsed SVG tree.
type Node struct {
	Name     string // local name for SVG elements, "ns:local" for others
	Attr     map[string]string
	Line     int
	Children []*Node
	Parent   *Node
}

const (
	nsSVG      = "http://www.w3.org/2000/svg"
	nsXLink    = "http://www.w3.org/1999/xlink"
	nsInkscape = "http://www.inkscape.org/namespaces/inkscape"
	nsSodipodi = "http://sodipodi.sourceforge.net/DTD/sodipodi-0.dtd"
	nsXML      = "http://www.w3.org/XML/1998/namespace"
)

func elemName(n xml.Name) string {
	switch n.Space {
	case "", nsSVG:
		return n.Local
	case nsInkscape:
		return "inkscape:" + n.Local
	case nsSodipodi:
		return "sodipodi:" + n.Local
	}
	return "ns:" + n.Local
}

func attrName(n xml.Name) string {
	switch n.Space {
	case "":
		return n.Local
	case nsSVG:
		return n.Local
	case nsXLink:
		return "xlink:" + n.Local
	case nsInkscape:
		return "inkscape:" + n.Local
	case nsSodipodi:
		return "sodipodi:" + n.Local
	case nsXML, "xml":
		return "xml:" + n.Local
	case "xmlns":
		return "xmlns:" + n.Local
	}
	return "ns:" + n.Local
}

var entityDecl = regexp.MustCompile(`<!ENTITY\s+([A-Za-z_][A-Za-z0-9_.-]{0,63})\s+(?:"([^"]{0,512})"|'([^']{0,512})')\s*>`)

// parseXML builds the element tree, enforcing the input-side limits. The
// standard decoder never expands entities defined in a DTD recursively; the
// handful of simple internal entities that legacy exporters use for namespace
// URIs are honoured literally (one level, bounded).
func parseXML(data []byte, lim Limits, warn func(int, string, ...any)) (*Node, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = true
	d.CharsetReader = func(charset string, in io.Reader) (io.Reader, error) {
		c := strings.ToLower(charset)
		if c == "utf-8" || c == "utf8" || c == "us-ascii" || c == "ascii" {
			return in, nil
		}
		return nil, errf(KindSyntax, 0, "unsupported XML encoding %q (use UTF-8)", charset)
	}
	d.Entity = map[string]string{}
	var root, cur *Node
	elems := 0
	declaredEntities := 0
	// line numbers are computed incrementally: offsets only grow, so the whole
	// file is scanned once (a per-element rescan would be quadratic)
	lastOff, lastLine := 0, 1
	line := func(off int64) int {
		o := min(int(off), len(data))
		if o > lastOff {
			lastLine += bytes.Count(data[lastOff:o], []byte{'\n'})
			lastOff = o
		}
		return lastLine
	}
	for {
		off := d.InputOffset()
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			if e, ok := err.(*Error); ok {
				return nil, e
			}
			l, _ := d.InputPos()
			return nil, errf(KindSyntax, l, "malformed XML: %v", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			elems++
			if elems > lim.MaxElements {
				return nil, errf(KindLimit, line(off), "more than %d elements", lim.MaxElements)
			}
			if len(t.Attr) > lim.MaxAttrs {
				return nil, errf(KindLimit, line(off), "element <%s> has more than %d attributes", t.Name.Local, lim.MaxAttrs)
			}
			n := &Node{Name: elemName(t.Name), Attr: make(map[string]string, len(t.Attr)), Line: line(off), Parent: cur}
			for _, a := range t.Attr {
				n.Attr[attrName(a.Name)] = a.Value
			}
			if cur == nil {
				if root != nil {
					return nil, errf(KindSyntax, n.Line, "more than one root element")
				}
				root = n
			} else {
				cur.Children = append(cur.Children, n)
			}
			cur = n
			depth := 0
			for p := cur; p != nil; p = p.Parent {
				depth++
			}
			if depth > lim.MaxXMLDepth {
				return nil, errf(KindLimit, n.Line, "element nesting deeper than %d", lim.MaxXMLDepth)
			}
		case xml.EndElement:
			if cur != nil {
				cur = cur.Parent
			}
		case xml.Directive:
			s := string(t)
			if strings.HasPrefix(strings.ToUpper(s), "DOCTYPE") {
				for _, m := range entityDecl.FindAllStringSubmatch("<!"+s+">", -1) {
					declaredEntities++
					if declaredEntities > 64 {
						return nil, errf(KindLimit, line(off), "more than 64 entity declarations")
					}
					v := m[2]
					if v == "" {
						v = m[3]
					}
					if strings.Contains(v, "&") {
						warn(line(off), "entity %q refers to other entities; kept literally (no recursive expansion)", m[1])
					}
					d.Entity[m[1]] = v
				}
				warn(line(off), "DOCTYPE ignored (only simple one-level internal entities are honoured)")
			}
		}
	}
	if root == nil {
		return nil, errf(KindSyntax, 0, "empty document")
	}
	if cur != nil {
		return nil, errf(KindSyntax, 0, "unexpected end of document")
	}
	return root, nil
}
