package pack

import (
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// RasterTier is the small-icon tier of spec 7.9: a palette and run-length bytes.
type RasterTier struct {
	W, H    int
	Palette []string
	Pixels  []uint8 // palette indexes, row-major from the top left, len W*H
}

var colRE = regexp.MustCompile(`^#[0-9a-fA-F]{6}([0-9a-fA-F]{2})?$`)

// DecodeRLE decodes base64 run-length data: pairs (count 1..255, palette index) summing to w*h.
func DecodeRLE(w, h int, palette []string, b64 string) ([]uint8, error) {
	if w < 1 || h < 1 || w > 256 || h > 256 {
		return nil, errors.New("raster size out of range (1..256)")
	}
	if len(palette) < 1 || len(palette) > 64 {
		return nil, errors.New("palette must have 1..64 colours")
	}
	for _, c := range palette {
		if !colRE.MatchString(c) {
			return nil, fmt.Errorf("bad palette colour %q", c)
		}
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, err
	}
	if len(raw)%2 != 0 {
		return nil, errors.New("odd rle length")
	}
	out := make([]uint8, 0, w*h)
	for i := 0; i < len(raw); i += 2 {
		cnt, idx := int(raw[i]), int(raw[i+1])
		if cnt == 0 {
			return nil, errors.New("zero run")
		}
		if idx >= len(palette) {
			return nil, errors.New("palette index out of range")
		}
		if len(out)+cnt > w*h {
			return nil, errors.New("too many pixels")
		}
		for k := 0; k < cnt; k++ {
			out = append(out, uint8(idx))
		}
	}
	if len(out) != w*h {
		return nil, errors.New("too few pixels")
	}
	return out, nil
}

func parseRasterTier(v any) (*RasterTier, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("raster: not an object")
	}
	t := &RasterTier{W: int(num(m["w"])), H: int(num(m["h"]))}
	if pal, ok := m["palette"].([]any); ok {
		for _, c := range pal {
			t.Palette = append(t.Palette, str(c))
		}
	}
	px, err := DecodeRLE(t.W, t.H, t.Palette, str(m["rle"]))
	if err != nil {
		return nil, fmt.Errorf("raster: %v", err)
	}
	t.Pixels = px
	return t, nil
}

// HalfCell is one terminal cell of the reference half-block mapping (spec 7.3). Colours are
// "#rrggbb" or "" for the terminal default.
type HalfCell struct {
	Glyph  string
	FG, BG string
}

// HalfBlocks maps pixels to cells exactly as spec 7.3 specifies: cell (c, r) covers pixels
// (c, 2r) top and (c, 2r+1) bottom; an odd height pads a transparent row.
func HalfBlocks(w, h int, palette []string, px []uint8) [][]HalfCell {
	col := func(i uint8) string {
		c := strings.ToLower(palette[i])
		if len(c) == 9 && c[7:] == "00" {
			return ""
		}
		return c[:7]
	}
	var rows [][]HalfCell
	for r := 0; r < (h+1)/2; r++ {
		line := make([]HalfCell, w)
		for c := 0; c < w; c++ {
			top := col(px[(2*r)*w+c])
			bot := ""
			if 2*r+1 < h {
				bot = col(px[(2*r+1)*w+c])
			}
			switch {
			case top != "" && bot != "":
				if top == bot {
					line[c] = HalfCell{" ", "", top}
				} else {
					line[c] = HalfCell{"▀", top, bot}
				}
			case top != "":
				line[c] = HalfCell{"▀", top, ""}
			case bot != "":
				line[c] = HalfCell{"▄", bot, ""}
			default:
				line[c] = HalfCell{" ", "", ""}
			}
		}
		rows = append(rows, line)
	}
	return rows
}
