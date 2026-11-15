// Package cellglyph is the glyph library of the cell renditions of theme packs (spec 19.8): corner
// patterns and their mirrors, edge tiles, radar character sets, the status pill glyphs and the
// sub-cell quadrant elbows. Both clients draw the same characters; the library is data
// (glyphs.json, a copy of the library part of conformance/cell-glyphs.json, kept in sync by a test).
package cellglyph

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

//go:embed glyphs.json
var libJSON []byte

// Radar is a radar character set.
type Radar struct {
	Shape     string            `json:"shape"`
	Rings     int               `json:"rings"`
	RingChars string            `json:"ring_chars"`
	Axis      string            `json:"axis"`
	Sweep     string            `json:"sweep"`
	Contacts  map[string]string `json:"contacts"` // F friend, H hostile, N neutral, U unknown
}

// Pill is the status pill glyph set; ASCII is the fallback for terminals without the characters.
type Pill struct {
	Left  string `json:"left"`
	Right string `json:"right"`
	Fill  string `json:"fill"`
	Empty string `json:"empty"`
	Parts string `json:"parts"`
	ASCII struct {
		Left  string `json:"left"`
		Right string `json:"right"`
		Fill  string `json:"fill"`
		Empty string `json:"empty"`
		Parts string `json:"parts"`
	} `json:"ascii"`
}

// Library is the whole glyph library.
type Library struct {
	Quadrants string                       `json:"quadrants"`
	Corners   map[string][]string          `json:"corners"` // style -> top-left pattern rows
	MirrorH   map[string]string            `json:"mirror_h"`
	MirrorV   map[string]string            `json:"mirror_v"`
	Edges     map[string]map[string]string `json:"edges"` // pattern -> top|bottom tile
	Radars    map[string]Radar             `json:"radars"`
	Pill      Pill                         `json:"pill"`
}

var (
	once sync.Once
	lib  *Library
)

// Lib returns the library.
func Lib() *Library {
	once.Do(func() {
		lib = &Library{}
		if err := json.Unmarshal(libJSON, lib); err != nil {
			panic("cellglyph: " + err.Error())
		}
	})
	return lib
}

// CornerStyles, EdgePatterns and RadarKinds list the names the schema allows.
func (l *Library) HasCorner(style string) bool { _, ok := l.Corners[style]; return ok }

// HasEdge reports whether an edge pattern exists.
func (l *Library) HasEdge(p string) bool { _, ok := l.Edges[p]; return ok }

// HasRadar reports whether a radar kind exists.
func (l *Library) HasRadar(k string) bool { _, ok := l.Radars[k]; return ok }

func mirror(m map[string]string, c string) string {
	if r, ok := m[c]; ok {
		return r
	}
	return c
}

func runes(s string) []string {
	var out []string
	for _, r := range s {
		out = append(out, string(r))
	}
	return out
}

// CornerPattern returns the rows of a corner style for corner tl, tr, bl or br, mirrored from the
// top-left pattern with the glyph mirror maps.
func (l *Library) CornerPattern(style, corner string) ([]string, error) {
	rows, ok := l.Corners[style]
	if !ok {
		return nil, fmt.Errorf("cellglyph: unknown corner style %q", style)
	}
	out := append([]string(nil), rows...)
	if corner == "tr" || corner == "br" {
		for i, r := range out {
			cs := runes(r)
			var b strings.Builder
			for j := len(cs) - 1; j >= 0; j-- {
				b.WriteString(mirror(l.MirrorH, cs[j]))
			}
			out[i] = b.String()
		}
	}
	if corner == "bl" || corner == "br" {
		rev := make([]string, len(out))
		for i, r := range out {
			var b strings.Builder
			for _, c := range runes(r) {
				b.WriteString(mirror(l.MirrorV, c))
			}
			rev[len(out)-1-i] = b.String()
		}
		out = rev
	}
	return out, nil
}

// EdgeRow returns one row of an edge pattern: the tile for edge (top or bottom) repeated and cut to
// width cells.
func (l *Library) EdgeRow(pattern, edge string, width int) (string, error) {
	t, ok := l.Edges[pattern]
	if !ok {
		return "", fmt.Errorf("cellglyph: unknown edge pattern %q", pattern)
	}
	tile := runes(t[edge])
	if len(tile) == 0 || width <= 0 {
		return "", nil
	}
	var b strings.Builder
	for i := 0; i < width; i++ {
		b.WriteString(tile[i%len(tile)])
	}
	return b.String(), nil
}

func insideRoundRect(x, y, x0, y0, x1, y1, rx, ry float64) bool {
	if !(x0 <= x && x < x1 && y0 <= y && y < y1) {
		return false
	}
	if rx > 0 && ry > 0 && x < x0+rx && y < y0+ry {
		dx, dy := (x0+rx-x)/rx, (y0+ry-y)/ry
		return dx*dx+dy*dy <= 1.0
	}
	return true
}

// ElbowGrid draws a large smooth LCARS elbow in sub-cell resolution with the quadrant glyphs: each
// cell is 2x2 sub-pixels; radii are in ROWS (a radius spans r rows and 2r columns). For corner tl the
// filled area is the w x h rectangle with its outer corner rounded by ro, minus the empty rectangle that
// starts `side` columns from the left and `bar` rows from the top, whose own corner is rounded by ri; the
// other corners mirror the sample coordinates. A sub-pixel is filled when its centre lies in the filled
// area. It returns h strings of w glyphs.
func (l *Library) ElbowGrid(corner string, w, h, bar, side, ro, ri int) []string {
	q := runes(l.Quadrants)
	sw, sh := 2*w, 2*h
	ox, oy := float64(4*ro), float64(2*ro)
	ix, iy := float64(4*ri), float64(2*ri)
	sx, sy := float64(2*side), float64(2*bar)
	rows := make([]string, h)
	for cy := 0; cy < h; cy++ {
		var line strings.Builder
		for cx := 0; cx < w; cx++ {
			mask := 0
			for k, d := range [][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
				i, j := 2*cx+d[0], 2*cy+d[1]
				x, y := i, j
				if corner == "tr" || corner == "br" {
					x = sw - 1 - i
				}
				if corner == "bl" || corner == "br" {
					y = sh - 1 - j
				}
				px, py := float64(x)+0.5, float64(y)+0.5
				full := insideRoundRect(px, py, 0, 0, float64(sw), float64(sh), ox, oy)
				empty := insideRoundRect(px, py, sx, sy, float64(sw), float64(sh), ix, iy)
				if full && !empty {
					mask |= 1 << k
				}
			}
			line.WriteString(q[mask])
		}
		rows[cy] = line.String()
	}
	return rows
}
