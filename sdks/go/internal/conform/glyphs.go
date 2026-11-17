package conform

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/itsnotyoutoday/cmcp/sdks/go/cellglyph"
)

func init() { register("cell-glyphs.json", runGlyphs) }

func runGlyphs(root string, raw []byte, rep *Report) {
	var f struct {
		cellglyph.Library
		MirroredCorners []struct {
			Style, Corner string
			Rows          []string
		} `json:"mirrored_corners"`
		EdgeRows []struct {
			Style, Edge string
			Width       int
			Row         string
		} `json:"edge_rows"`
		Elbows []struct {
			Name                    string
			Corner                  string
			W, H, Bar, Side, Ro, Ri int
			Rows                    []string
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	rep.Check("library", reflect.DeepEqual(&f.Library, cellglyph.Lib()), "the embedded glyph library differs from conformance/cell-glyphs.json")
	lib := cellglyph.Lib()
	for _, m := range f.MirroredCorners {
		got, err := lib.CornerPattern(m.Style, m.Corner)
		rep.Check("corner:"+m.Style+"/"+m.Corner, err == nil && strings.Join(got, "|") == strings.Join(m.Rows, "|"), "got %q", got)
	}
	for _, e := range f.EdgeRows {
		got, err := lib.EdgeRow(e.Style, e.Edge, e.Width)
		rep.Check(fmt.Sprintf("edge:%s/%s/%d", e.Style, e.Edge, e.Width), err == nil && got == e.Row, "got %q want %q", got, e.Row)
	}
	for _, e := range f.Elbows {
		got := lib.ElbowGrid(e.Corner, e.W, e.H, e.Bar, e.Side, e.Ro, e.Ri)
		rep.Check("elbow:"+e.Name, strings.Join(got, "|") == strings.Join(e.Rows, "|"), "got %q", got)
	}
}
