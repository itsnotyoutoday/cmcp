package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"

	"github.com/itsnotyoutoday/cmcp/sdks/go/raster"
	"github.com/itsnotyoutoday/cmcp/sdks/go/svgconv"
)

// defaultTokens is the reference theme of conformance/sprite-parity.json.
var defaultTokens = map[string]string{
	"color.bg": "#06080c", "color.panel": "#0e1218", "color.text": "#e8e0d0", "color.dim": "#7a8a9a",
	"color.accent": "#ff9900", "color.accent2": "#33ccff", "color.ok": "#66dd88", "color.warn": "#ffcc33", "color.alert": "#ff3030",
}

func loadTokens(path string) (map[string]string, error) {
	tk := map[string]string{}
	for k, v := range defaultTokens {
		tk[k] = v
	}
	if path == "" {
		return tk, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m map[string]string
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("%s: %v", path, err)
	}
	for k, v := range m {
		tk[k] = v
	}
	return tk, nil
}

var tokenInJSON = regexp.MustCompile(`"@([a-z][a-z0-9_.]*)"`)

// resolveTokens substitutes @token colours (the client step of spec 7.2.3).
func resolveTokens(js []byte, tk map[string]string) ([]byte, []string) {
	var missing []string
	out := tokenInJSON.ReplaceAllFunc(js, func(m []byte) []byte {
		name := string(m[2 : len(m)-1])
		if v, ok := tk[name]; ok {
			return []byte(`"` + v + `"`)
		}
		missing = append(missing, "@"+name)
		return []byte(`"#ff00ff"`)
	})
	sort.Strings(missing)
	uniq := missing[:0]
	for i, m := range missing {
		if i == 0 || m != missing[i-1] {
			uniq = append(uniq, m)
		}
	}
	return out, uniq
}

func pixelSize(vb [4]float64, scale float64) (int, int) {
	w, h := vb[2]*scale, vb[3]*scale
	// keep within the rasteriser's default target limits
	const maxDim, maxPix = 4096.0, float64(1 << 20)
	if f := math.Min(maxDim/math.Max(w, h), math.Sqrt(maxPix/(w*h))); f < 1 {
		w, h = w*f, h*f
	}
	return int(math.Max(1, math.Floor(w))), int(math.Max(1, math.Floor(h)))
}

type metrics struct {
	cov     float64
	bbox    [4]int
	w, h    int
	covered int
	bboxAsp [2]float64
}

func measure(b *raster.Buffer) metrics {
	m := metrics{w: b.W, h: b.H, bbox: [4]int{b.W, b.H, -1, -1}}
	for y := 0; y < b.H; y++ {
		for x := 0; x < b.W; x++ {
			if b.Pix[(y*b.W+x)*4+3] >= 128 {
				m.covered++
				m.bbox[0] = min(m.bbox[0], x)
				m.bbox[1] = min(m.bbox[1], y)
				m.bbox[2] = max(m.bbox[2], x)
				m.bbox[3] = max(m.bbox[3], y)
			}
		}
	}
	m.cov = float64(m.covered) / float64(b.W*b.H)
	return m
}

func diffPixels(a, b *raster.Buffer) int {
	n := 0
	for i := 0; i < a.W*a.H; i++ {
		if a.Pix[i*4] != b.Pix[i*4] || a.Pix[i*4+1] != b.Pix[i*4+1] || a.Pix[i*4+2] != b.Pix[i*4+2] {
			n++
		}
	}
	return n
}

func redShift(base, tint *raster.Buffer) float64 {
	var shift float64
	n := 0
	for i := 0; i < base.W*base.H; i++ {
		if base.Pix[i*4+3] >= 128 {
			n++
			shift += (float64(tint.Pix[i*4]) - float64(tint.Pix[i*4+1])) - (float64(base.Pix[i*4]) - float64(base.Pix[i*4+1]))
		}
	}
	if n == 0 {
		return 0
	}
	return shift / float64(n)
}

func brighten(base, glow *raster.Buffer) float64 {
	var s float64
	for i := 0; i < base.W*base.H; i++ {
		s += float64(int(glow.Pix[i*4])+int(glow.Pix[i*4+1])+int(glow.Pix[i*4+2])) - float64(int(base.Pix[i*4])+int(base.Pix[i*4+1])+int(base.Pix[i*4+2]))
	}
	return s / float64(base.W*base.H)
}

func onOff(ids []string, v float64) map[string]float64 {
	m := map[string]float64{}
	for _, id := range ids {
		m[id] = v
	}
	return m
}

// runCheck renders every body with the real rasteriser (default limits) and
// prints the metrics of tools/sprite_metrics plus per-zone and per-glow
// checks. It returns false when something is wrong.
func runCheck(res *svgconv.Result, tk map[string]string, w io.Writer) bool {
	return checkBodies(res.Bodies(), tk, w)
}

func checkBodies(bodies []svgconv.Body, tk map[string]string, w io.Writer) bool {
	ok := true
	problem := func(format string, a ...any) {
		ok = false
		fmt.Fprintf(w, "check: ERROR: "+format+"\n", a...)
	}
	warnf := func(format string, a ...any) { fmt.Fprintf(w, "check: warning: "+format+"\n", a...) }
	for _, b := range bodies {
		label := b.Name
		if label == "" {
			label = "(sprite)"
		}
		js, missing := resolveTokens(b.JSON, tk)
		if len(missing) > 0 {
			problem("view %s: unresolvable token colours %v (add them with --tokens)", label, missing)
		}
		spr, err := raster.ParseJSON(js, nil)
		if err != nil {
			problem("view %s: the rasteriser rejects the sprite: %v", label, err)
			continue
		}
		pw, ph := pixelSize(b.ViewBox, 2)
		zonesOff, zonesOn := onOff(b.Zones, 0), onOff(b.Zones, 1)
		glowsOff, glowsOn := onOff(b.Glows, 0), onOff(b.Glows, 1)
		base, err := spr.Render(pw, ph, &raster.Params{Zones: zonesOff, Glows: glowsOff}, nil)
		if err != nil {
			problem("view %s: render failed: %v", label, err)
			continue
		}
		m := measure(base)
		tint, e1 := spr.Render(pw, ph, &raster.Params{Zones: zonesOn, Glows: glowsOff}, nil)
		glow, e2 := spr.Render(pw, ph, &raster.Params{Zones: zonesOff, Glows: glowsOn}, nil)
		if e1 != nil || e2 != nil {
			problem("view %s: render with zones/glows failed: %v %v", label, e1, e2)
			continue
		}
		rs := redShift(base, tint)
		gb := brighten(base, glow)
		fmt.Fprintf(w, "check: view %s: %dx%d px, coverage %.4f, bbox [%d %d %d %d], tint_red_shift %.1f, glow_brighten %.2f, zones %d, glows %d\n",
			label, pw, ph, m.cov, m.bbox[0], m.bbox[1], m.bbox[2], m.bbox[3], rs, gb, len(b.Zones), len(b.Glows))
		if m.covered == 0 {
			problem("view %s: nothing is drawn inside the viewBox (coverage 0)", label)
			continue
		}
		if m.cov < 0.03 {
			warnf("view %s: the drawing covers only %.1f%% of the viewBox: crop the viewBox to the art", label, m.cov*100)
		}
		if m.bbox[0] <= 0 || m.bbox[1] <= 0 || m.bbox[2] >= pw-1 || m.bbox[3] >= ph-1 {
			warnf("view %s: the drawing touches the edge of the viewBox and may be cut off", label)
		}
		for _, z := range b.Zones {
			one := onOff(b.Zones, 0)
			one[z] = 1
			r, err := spr.Render(pw, ph, &raster.Params{Zones: one, Glows: glowsOff}, nil)
			if err != nil {
				problem("view %s zone %s: render failed: %v", label, z, err)
				continue
			}
			if n := diffPixels(base, r); n == 0 {
				problem("view %s: zone %s tints no pixels (its shapes are outside the drawing or fully transparent)", label, z)
			} else {
				fmt.Fprintf(w, "check:   zone %-18s tints %d px (%.1f%% of the drawing)\n", z, n, 100*float64(n)/float64(max(1, m.covered)))
			}
		}
		for _, g := range b.Glows {
			one := onOff(b.Glows, 0)
			one[g] = 1
			r, err := spr.Render(pw, ph, &raster.Params{Zones: zonesOff, Glows: one}, nil)
			if err != nil {
				problem("view %s glow %s: render failed: %v", label, g, err)
				continue
			}
			if n := diffPixels(base, r); n == 0 {
				problem("view %s: glow %s adds no light inside the viewBox (centre/radius/colour?)", label, g)
			} else {
				fmt.Fprintf(w, "check:   glow %-18s lights %d px\n", g, n)
			}
		}
	}
	if ok {
		fmt.Fprintln(w, "check: ok")
	}
	return ok
}

func parseBG(s string) color.RGBA {
	c, err := raster.ParseColor(s)
	if err != nil {
		return color.RGBA{14, 18, 24, 255}
	}
	return color.RGBA{c.R, c.G, c.B, 255}
}

// writePNGs renders each view (normal, and with every zone tinted) over bg.
func writePNGs(res *svgconv.Result, tk map[string]string, dir, base string, scale float64, bg string, w io.Writer) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	bgc := parseBG(bg)
	for _, b := range res.Bodies() {
		js, _ := resolveTokens(b.JSON, tk)
		spr, err := raster.ParseJSON(js, nil)
		if err != nil {
			return err
		}
		pw, ph := pixelSize(b.ViewBox, scale)
		states := []struct {
			suffix string
			z      float64
		}{{"", 0}}
		if len(b.Zones) > 0 {
			states = append(states, struct {
				suffix string
				z      float64
			}{"-damaged", 1})
		}
		for _, st := range states {
			buf, err := spr.Render(pw, ph, &raster.Params{Zones: onOff(b.Zones, st.z)}, nil)
			if err != nil {
				return err
			}
			img := image.NewRGBA(image.Rect(0, 0, pw, ph))
			for i := 0; i < pw*ph; i++ {
				a := int(buf.Pix[i*4+3])
				for k, bgv := range []uint8{bgc.R, bgc.G, bgc.B} {
					// premultiplied source over opaque background
					img.Pix[i*4+k] = uint8(min(255, int(buf.Pix[i*4+k])+int(bgv)*(255-a)/255))
				}
				img.Pix[i*4+3] = 255
			}
			name := base
			if b.Name != "" {
				name += "-" + b.Name
			}
			p := filepath.Join(dir, name+st.suffix+".png")
			f, err := os.Create(p)
			if err != nil {
				return err
			}
			err = png.Encode(f, img)
			f.Close()
			if err != nil {
				return err
			}
			fmt.Fprintf(w, "png: %s (%dx%d)\n", p, pw, ph)
		}
	}
	return nil
}
