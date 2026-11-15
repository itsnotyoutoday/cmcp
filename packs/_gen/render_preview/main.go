// render_preview: renders every sprite view of a CMCP layout pack to PNG frames (pristine, glows, each damage zone, all zones)
// with the cmcp/go/raster rasteriser. @token colours are resolved from the pack's tokens first (spec 7.2.3).
// usage: render_preview <pack.json> <outdir> [pxPerUnit]
package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"

	"github.com/itsnotyoutoday/cmcp/raster"
)

type frame struct {
	Sprite string `json:"sprite"`
	View   string `json:"view"`
	State  string `json:"state"`
	File   string `json:"file"`
	W, H   int
}

func hex(s string) color.RGBA {
	var r, g, b uint8
	fmt.Sscanf(s, "#%02x%02x%02x", &r, &g, &b)
	return color.RGBA{r, g, b, 255}
}

func main() {
	pb, _ := os.ReadFile(os.Args[1])
	out := os.Args[2]
	ppu := 3.0
	if len(os.Args) > 3 {
		ppu, _ = strconv.ParseFloat(os.Args[3], 64)
	}
	os.MkdirAll(out, 0o755)
	var pack struct {
		Tokens  map[string]any             `json:"tokens"`
		Sprites map[string]json.RawMessage `json:"sprites"`
	}
	if err := json.Unmarshal(pb, &pack); err != nil {
		panic(err)
	}
	re := regexp.MustCompile(`"@([a-z][a-z0-9_.]*)"`)
	var bad []string
	resolve := func(js []byte) []byte {
		return re.ReplaceAllFunc(js, func(m []byte) []byte {
			if v, ok := pack.Tokens[string(m[2:len(m)-1])].(string); ok {
				return []byte(`"` + v + `"`)
			}
			bad = append(bad, string(m))
			return m
		})
	}
	bgs, _ := pack.Tokens["color.panel"].(string)
	bg := hex(bgs)
	var frames []frame
	names := []string{}
	for k := range pack.Sprites {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, name := range names {
		var sp map[string]any
		json.Unmarshal(pack.Sprites[name], &sp)
		bodies := map[string]any{}
		if v, ok := sp["views"].(map[string]any); ok {
			for k, x := range v {
				bodies[k] = x
			}
		}
		if _, ok := sp["layers"]; ok {
			bodies["_"] = sp
		}
		vn := []string{}
		for k := range bodies {
			vn = append(vn, k)
		}
		sort.Strings(vn)
		for _, view := range vn {
			bm := bodies[view].(map[string]any)
			js, _ := json.Marshal(bm)
			js = resolve(js)
			spr, err := raster.ParseJSON(js, nil)
			if err != nil {
				fmt.Fprintf(os.Stderr, "ERR %s/%s: %v\n", name, view, err)
				os.Exit(1)
			}
			vb := []float64{0, 0, 100, 100}
			if a, ok := bm["viewBox"].([]any); ok {
				for i := range vb {
					vb[i] = a[i].(float64)
				}
			}
			w, h := int(vb[2]*ppu), int(vb[3]*ppu)
			zones := []string{}
			for _, z := range spr.Zones {
				zones = append(zones, z.ID)
			}
			glows := map[string]float64{}
			for _, g := range spr.Glows {
				glows[g.ID] = 1
			}
			states := []struct {
				n string
				z map[string]float64
				g map[string]float64
			}{{"base", nil, map[string]float64{}}}
			for _, g := range spr.Glows {
				glows[g.ID] = 0
			}
			states[0].g = map[string]float64{}
			for k := range glows {
				states[0].g[k] = 0
			}
			on := map[string]float64{}
			for k := range glows {
				on[k] = 1
			}
			states = append(states, struct {
				n string
				z map[string]float64
				g map[string]float64
			}{"glow", nil, on})
			all := map[string]float64{}
			for _, z := range zones {
				all[z] = 1
			}
			states = append(states, struct {
				n string
				z map[string]float64
				g map[string]float64
			}{"alldmg", all, states[0].g})
			for _, z := range zones {
				states = append(states, struct {
					n string
					z map[string]float64
					g map[string]float64
				}{"z:" + z, map[string]float64{z: 1}, states[0].g})
			}
			for _, st := range states {
				buf, err := spr.Render(w, h, &raster.Params{Zones: st.z, Glows: st.g}, nil)
				if err != nil {
					fmt.Fprintf(os.Stderr, "ERR render %s/%s/%s: %v\n", name, view, st.n, err)
					os.Exit(1)
				}
				img := image.NewRGBA(image.Rect(0, 0, w, h))
				draw.Draw(img, img.Bounds(), &image.Uniform{bg}, image.Point{}, draw.Src)
				draw.Draw(img, img.Bounds(), buf.Image(), image.Point{}, draw.Over)
				fn := fmt.Sprintf("%s__%s__%s.png", name, view, regexp.MustCompile(`[^a-z0-9_]`).ReplaceAllString(st.n, "_"))
				f, _ := os.Create(filepath.Join(out, fn))
				png.Encode(f, img)
				f.Close()
				frames = append(frames, frame{name, view, st.n, fn, w, h})
			}
		}
	}
	if len(bad) > 0 {
		fmt.Fprintln(os.Stderr, "unresolved tokens:", bad)
		os.Exit(1)
	}
	mb, _ := json.MarshalIndent(frames, "", " ")
	os.WriteFile(filepath.Join(out, "manifest.json"), mb, 0o644)
	fmt.Println(len(frames), "frames")
}
