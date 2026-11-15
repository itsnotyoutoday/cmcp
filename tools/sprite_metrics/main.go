package main

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"rastercheck/raster"
)

// usage: rastercheck <sprite.json> <tokens.json> ; prints metrics per view as JSON
func main() {
	var sp map[string]any
	b, _ := os.ReadFile(os.Args[1])
	json.Unmarshal(b, &sp)
	tb, _ := os.ReadFile(os.Args[2])
	var tokens map[string]string
	json.Unmarshal(tb, &tokens)
	re := regexp.MustCompile(`"@([a-z][a-z0-9_.]*)"`)
	resolve := func(js []byte) []byte {
		return re.ReplaceAllFunc(js, func(m []byte) []byte {
			name := string(m[2 : len(m)-1])
			if v, ok := tokens[name]; ok {
				return []byte(`"` + v + `"`)
			}
			return m
		})
	}
	bodies := map[string]any{}
	if v, ok := sp["views"].(map[string]any); ok {
		for k, x := range v {
			bodies[k] = x
		}
	}
	if _, ok := sp["layers"]; ok {
		bodies["_default"] = sp
	}
	type M struct {
		View          string  `json:"view"`
		W, H          int
		Coverage      float64 `json:"coverage"`
		Bbox          [4]int  `json:"bbox"`
		TintRedShift  float64 `json:"tint_red_shift"`
		GlowBrighten  float64 `json:"glow_brighten"`
		Err           string  `json:"error,omitempty"`
	}
	var out []M
	for name, body := range bodies {
		js, _ := json.Marshal(body)
		js = resolve(js)
		spr, err := raster.ParseJSON(js, nil)
		if err != nil {
			out = append(out, M{View: name, Err: err.Error()})
			continue
		}
		bm := body.(map[string]any)
		vb := bm["viewBox"].([]any)
		w := int(vb[2].(float64)) * 2
		h := int(vb[3].(float64)) * 2
		zones := map[string]float64{}
		zoneOn := map[string]float64{}
		for _, z := range spr.Zones {
			zones[z.ID] = 0
			zoneOn[z.ID] = 1
		}
		glowsOff := map[string]float64{}
		glowsOn := map[string]float64{}
		for _, g := range spr.Glows {
			glowsOff[g.ID] = 0
			glowsOn[g.ID] = 1
		}
		base, err := spr.Render(w, h, &raster.Params{Zones: zones, Glows: glowsOff}, nil)
		if err != nil {
			out = append(out, M{View: name, Err: err.Error()})
			continue
		}
		tint, _ := spr.Render(w, h, &raster.Params{Zones: zoneOn, Glows: glowsOff}, nil)
		glow, _ := spr.Render(w, h, &raster.Params{Zones: zones, Glows: glowsOn}, nil)
		cov := 0
		bb := [4]int{w, h, -1, -1}
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				a := base.Pix[(y*w+x)*4+3]
				if a >= 128 {
					cov++
					if x < bb[0] { bb[0] = x }
					if y < bb[1] { bb[1] = y }
					if x > bb[2] { bb[2] = x }
					if y > bb[3] { bb[3] = y }
				}
			}
		}
		var shift, bright float64
		n := 0
		for i := 0; i < w*h; i++ {
			if base.Pix[i*4+3] >= 128 {
				n++
				shift += (float64(tint.Pix[i*4]) - float64(tint.Pix[i*4+1])) - (float64(base.Pix[i*4]) - float64(base.Pix[i*4+1]))
			}
			bright += float64(int(glow.Pix[i*4])+int(glow.Pix[i*4+1])+int(glow.Pix[i*4+2])) - float64(int(base.Pix[i*4])+int(base.Pix[i*4+1])+int(base.Pix[i*4+2]))
		}
		m := M{View: name, W: w, H: h, Coverage: float64(cov) / float64(w*h), Bbox: bb}
		if n > 0 { m.TintRedShift = shift / float64(n) }
		m.GlowBrighten = bright / float64(w*h)
		out = append(out, m)
	}
	j, _ := json.MarshalIndent(out, "", " ")
	fmt.Println(string(j))
}
