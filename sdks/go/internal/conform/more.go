package conform

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/audio"
	"github.com/itsnotyoutoday/cmcp/sdks/go/fetch"
	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
	"github.com/itsnotyoutoday/cmcp/sdks/go/pack"
	"github.com/itsnotyoutoday/cmcp/sdks/go/raster"
)

func init() {
	register("raster.json", runRaster)
	register("views.json", runViews)
	register("recipe-params.json", runRecipeParams)
	register("sound-resolution.json", runSoundResolution)
	register("sprite-parity.json", runSpriteParity)
	register("faults.json", runFaults)
}

func readRel(root, rel string) []byte {
	b, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		panic(err)
	}
	return b
}

func runRaster(root string, raw []byte, rep *Report) {
	var f struct {
		Vectors []struct {
			Name    string
			W, H    int
			Palette []string
			Rle     string
			Pixels  []float64
			Cells   [][][3]*string
			Error   any
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	for _, v := range f.Vectors {
		px, err := pack.DecodeRLE(v.W, v.H, v.Palette, v.Rle)
		if v.Error != nil {
			rep.Check(v.Name, err != nil, "expected a decoding error")
			continue
		}
		if err != nil {
			rep.Fail(v.Name, "%v", err)
			continue
		}
		ok := len(px) == len(v.Pixels)
		for i := 0; ok && i < len(px); i++ {
			ok = float64(px[i]) == v.Pixels[i]
		}
		sv := func(p *string) string {
			if p == nil {
				return ""
			}
			return *p
		}
		for r, row := range pack.HalfBlocks(v.W, v.H, v.Palette, px) {
			for c, cell := range row {
				w := v.Cells[r][c]
				if cell.Glyph != sv(w[0]) || cell.FG != sv(w[1]) || cell.BG != sv(w[2]) {
					ok = false
				}
			}
		}
		rep.Check(v.Name, ok, "pixels or cells differ")
	}
}

func runViews(root string, raw []byte, rep *Report) {
	var gen map[string]json.RawMessage
	if err := json.Unmarshal(raw, &gen); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	g := map[string][]map[string]any{}
	for k, v := range gen {
		var l []map[string]any
		if json.Unmarshal(v, &l) == nil {
			g[k] = l
		}
	}
	f := func(m map[string]any, k string, def float64) float64 {
		if v, ok := m[k].(float64); ok {
			return v
		}
		return def
	}
	strs := func(v any) []string {
		var out []string
		for _, x := range v.([]any) {
			out = append(out, x.(string))
		}
		return out
	}
	for _, v := range g["select"] {
		view, mirror := pack.SelectView(strs(v["available"]), f(v, "az", 0), f(v, "el", 0))
		e := v["expect"].([]any)
		rep.Check("select:"+v["name"].(string), view == e[0].(string) && mirror == e[1].(bool), "got %s %v want %v", view, mirror, e)
	}
	for _, v := range g["blend"] {
		got := pack.BlendViews(strs(v["available"]), f(v, "az", 0))
		e := v["expect"].([]any)
		ok := len(got) == len(e)
		for i := 0; ok && i < len(e); i++ {
			ev := e[i].([]any)
			ok = got[i].View == ev[0].(string) && math.Abs(got[i].Weight-ev[1].(float64)) < 1e-6
		}
		rep.Check("blend:"+v["name"].(string), ok, "got %v want %v", got, e)
	}
	for _, v := range g["apparent_fraction"] {
		got := pack.ApparentFraction(f(v, "size_m", 0), f(v, "distance_m", 1), f(v, "fov_deg", 60))
		rep.Check("size:"+v["name"].(string), math.Abs(got-f(v, "expect", 0)) < 1e-6, "got %v", got)
	}
	for _, v := range g["project"] {
		x, y, vis := pack.Project(f(v, "rel_az", 0), f(v, "rel_mark", 0), f(v, "fov_deg", 60), f(v, "aspect", 0.5625))
		ok := vis == v["visible"].(bool) && (!vis || (math.Abs(x-f(v, "x", 0)) < 1e-4 && math.Abs(y-f(v, "y", 0)) < 1e-4))
		rep.Check("project:"+v["name"].(string), ok, "got %v %v %v", x, y, vis)
	}
}

func runRecipeParams(root string, raw []byte, rep *Report) {
	var f struct {
		Vectors []struct {
			Name   string
			Value  json.RawMessage
			Params map[string]any
			Expect float64
		}
		RecipeCases []struct {
			Name   string
			Recipe string
			Voice  int
			Path   []string
			Params map[string]any
			Expect float64
		} `json:"recipe_cases"`
		VaryCases []struct {
			Name   string
			Seed   uint32
			Vary   audio.Vary
			Expect struct {
				P float64 `json:"pitch_cents"`
				T float64 `json:"time_pct"`
				G float64 `json:"gain_db"`
			}
		} `json:"vary_cases"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	for _, v := range f.Vectors {
		var val audio.Value
		if err := json.Unmarshal(v.Value, &val); err != nil {
			rep.Fail(v.Name, "%v", err)
			continue
		}
		got := val.Resolve(v.Params)
		rep.Check(v.Name, math.Abs(got-v.Expect) < 1e-9, "got %v want %v", got, v.Expect)
	}
	for _, c := range f.RecipeCases {
		var doc map[string]any
		_ = json.Unmarshal(readRel(root, "examples/recipes/"+c.Recipe+".json"), &doc)
		node := doc["voices"].([]any)[c.Voice]
		for _, p := range c.Path {
			node = node.(map[string]any)[p]
		}
		b, _ := json.Marshal(node)
		var val audio.Value
		if err := json.Unmarshal(b, &val); err != nil {
			rep.Fail(c.Name, "%v", err)
			continue
		}
		got := val.Resolve(c.Params)
		rep.Check(c.Name, math.Abs(got-c.Expect) < 1e-9, "got %v want %v", got, c.Expect)
	}
	for _, c := range f.VaryCases {
		got := audio.DrawVary(c.Vary, c.Seed)
		rep.Check(c.Name, math.Abs(got.PitchCents-c.Expect.P) < 1e-6 && math.Abs(got.TimePct-c.Expect.T) < 1e-6 && math.Abs(got.GainDB-c.Expect.G) < 1e-6, "got %+v", got)
	}
}

func runSoundResolution(root string, raw []byte, rep *Report) {
	var f struct {
		Vectors []struct {
			Name       string
			Event      string
			Era, Pack  string
			LocalFiles []string `json:"local_files"`
			Params     map[string]any
			Caps       audio.Caps
			Expect     []json.RawMessage
		}
		EraSelection []struct {
			Name        string
			PlayerEra   string `json:"player_era"`
			ThemeMode   string `json:"theme_mode"`
			ShipTheme   string `json:"ship_theme"`
			PlayerTheme string `json:"player_theme"`
			Expect      string
		} `json:"era_selection"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	for _, v := range f.Vectors {
		var era *audio.EraMap
		if v.Era != "" {
			era, _ = audio.ParseEraMap(readRel(root, "examples/era-maps/"+v.Era+".json"))
		}
		var pk *audio.Pack
		if v.Pack != "" {
			var err error
			if pk, err = audio.ParsePack(readRel(root, "examples/packs/"+v.Pack+"/sound-pack.json")); err != nil {
				rep.Fail(v.Name, "%v", err)
				continue
			}
		}
		local := map[string]bool{}
		for _, l := range v.LocalFiles {
			local[l] = true
		}
		got := audio.Resolve(v.Event, v.Params, era, local, pk, v.Caps)
		var kind string
		_ = json.Unmarshal(v.Expect[0], &kind)
		ok := string(got.Kind) == kind
		switch got.Kind {
		case audio.Local, audio.FromPack, audio.Recipe:
			var name string
			_ = json.Unmarshal(v.Expect[1], &name)
			ok = ok && got.Name == name
		case audio.Staged:
			var st [][]string
			_ = json.Unmarshal(v.Expect[1], &st)
			ok = ok && len(st) == len(got.Stages)
			for i := 0; ok && i < len(st); i++ {
				ok = string(got.Stages[i].Kind) == st[i][0] && got.Stages[i].Name == st[i][1]
			}
		}
		rep.Check(v.Name, ok, "got %+v want %s", got, v.Expect)
	}
	idx, _ := audio.ParseEraIndex(readRel(root, "examples/era-maps/index.json"))
	for _, v := range f.EraSelection {
		got := audio.SelectEra(v.PlayerEra, v.ThemeMode, v.ShipTheme, v.PlayerTheme, *idx)
		rep.Check("era:"+v.Name, got == v.Expect, "got %s want %s", got, v.Expect)
	}
}

func runSpriteParity(root string, raw []byte, rep *Report) {
	var f struct {
		Sprite string
		Tokens map[string]string
		Views  []struct {
			View            string
			W, H            int
			Coverage        float64
			Bbox            [4]int
			TintRedShiftMin float64 `json:"tint_red_shift_min"`
			GlowBrightenMin float64 `json:"glow_brighten_min"`
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	pk := map[string]any{}
	for k, v := range f.Tokens {
		pk[k] = v
	}
	tk := pack.Tokens{Pack: pk}
	sp, err := pack.ParseSprite("parity", readRel(root, f.Sprite), tk)
	if err != nil {
		rep.Fail("parse sprite", "%v", err)
		return
	}
	for _, v := range f.Views {
		name := "view " + v.View
		rs, err := sp.Resolve(v.View, tk)
		if err != nil {
			rep.Fail(name, "%v", err)
			continue
		}
		zOff, zOn, gOff, gOn := map[string]float64{}, map[string]float64{}, map[string]float64{}, map[string]float64{}
		for _, z := range rs.Zones {
			zOff[z.ID], zOn[z.ID] = 0, 1
		}
		for _, g := range rs.Glows {
			gOff[g.ID], gOn[g.ID] = 0, 1
		}
		base, e1 := rs.Render(v.W, v.H, &raster.Params{Zones: zOff, Glows: gOff}, nil)
		tint, e2 := rs.Render(v.W, v.H, &raster.Params{Zones: zOn, Glows: gOff}, nil)
		glow, e3 := rs.Render(v.W, v.H, &raster.Params{Zones: zOff, Glows: gOn}, nil)
		if e1 != nil || e2 != nil || e3 != nil {
			rep.Fail(name, "render: %v %v %v", e1, e2, e3)
			continue
		}
		w, h := v.W, v.H
		cov, bb := 0, [4]int{w, h, -1, -1}
		var shift, bright float64
		n := 0
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				i := y*w + x
				if base.Pix[i*4+3] >= 128 {
					cov++
					n++
					if x < bb[0] {
						bb[0] = x
					}
					if y < bb[1] {
						bb[1] = y
					}
					if x > bb[2] {
						bb[2] = x
					}
					if y > bb[3] {
						bb[3] = y
					}
					shift += (float64(tint.Pix[i*4]) - float64(tint.Pix[i*4+1])) - (float64(base.Pix[i*4]) - float64(base.Pix[i*4+1]))
				}
				bright += float64(int(glow.Pix[i*4])+int(glow.Pix[i*4+1])+int(glow.Pix[i*4+2])) - float64(int(base.Pix[i*4])+int(base.Pix[i*4+1])+int(base.Pix[i*4+2]))
			}
		}
		coverage := float64(cov) / float64(w*h)
		if n > 0 {
			shift /= float64(n)
		}
		bright /= float64(w * h)
		ok := math.Abs(coverage-v.Coverage) <= 0.03 && shift >= v.TintRedShiftMin && bright >= v.GlowBrightenMin
		for i := 0; i < 4; i++ {
			if abs(bb[i]-v.Bbox[i]) > 6 {
				ok = false
			}
		}
		rep.Check(name, ok, "coverage %.4f (want %.4f±0.03) bbox %v (want %v±6) tint shift %.1f (>= %v) glow %.2f (>= %v)",
			coverage, v.Coverage, bb, v.Bbox, shift, v.TintRedShiftMin, bright, v.GlowBrightenMin)
	}
}

func abs(i int) int {
	if i < 0 {
		return -i
	}
	return i
}

// ---------------------------------------------------------------------------- faults.json

func sum(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func runFaults(root string, raw []byte, rep *Report) {
	var f struct {
		Cases []struct {
			Name       string
			Fault      string
			ClientMust []string `json:"client_must"`
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	good := []byte(strings.Repeat("good-pack-bytes-", 500))
	good2 := []byte(strings.Repeat("other-bytes-", 1000))
	goodHash := sum(good)

	handler := func(fault string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch fault {
			case "slow":
				time.Sleep(600 * time.Millisecond)
				w.Write(good)
			case "truncated":
				w.Header().Set("Content-Length", fmt.Sprint(len(good)))
				w.Write(good[:len(good)/2])
				c, _, _ := w.(http.Hijacker).Hijack()
				c.Close()
			case "size_mismatch":
				w.Write(append(append([]byte(nil), good...), "extra"...))
			case "wrong_hash":
				w.Write(good2[:len(good)])
			case "wrong_origin_redirect":
				http.Redirect(w, r, "https://other.invalid/blob", http.StatusFound)
			case "expired_url":
				w.WriteHeader(http.StatusForbidden)
			case "http_5xx":
				w.WriteHeader(http.StatusInternalServerError)
			case "http_404":
				http.NotFound(w, r)
			default:
				w.Write(good)
			}
		})
	}
	for _, c := range f.Cases {
		name := c.Name
		var got fetch.Kind
		var err error
		switch c.Fault {
		case "wrong_origin":
			p := fetch.Policy{GameHost: "game.example"}
			if strings.Contains(name, "announce") {
				_, err = p.CheckOrigin(fetch.Origin{Origin: "https://evil.example"})
			} else {
				got, err = fetchFault(handler("wrong_origin_redirect"), true, good, goodHash, 0)
			}
		case "http_origin":
			_, err = fetch.Policy{GameHost: "assets.example"}.CheckOrigin(fetch.Origin{Origin: "http://assets.example"})
		case "too_large":
			srv := httptest.NewTLSServer(handler(""))
			u, _ := url.Parse(srv.URL)
			fx := fetch.NewFetcher(fetch.Policy{GameHost: u.Hostname(), DevTrustLoopbackTLS: true})
			_, err = fx.Fetch(context.Background(), fetch.Blob{Origin: fetch.Origin{Origin: srv.URL}, SHA256: goodHash, Size: fetch.MaxLayoutPack + 1, Kind: fetch.KindLayout})
			srv.Close()
		case "invalid_tls":
			srv := httptest.NewTLSServer(handler(""))
			u, _ := url.Parse(srv.URL)
			fx := fetch.NewFetcher(fetch.Policy{GameHost: u.Hostname()}) // no dev trust: self-signed must fail
			_, err = fx.Fetch(context.Background(), fetch.Blob{Origin: fetch.Origin{Origin: srv.URL}, SHA256: goodHash, Size: len(good), Kind: fetch.KindLayout})
			srv.Close()
		case "bad_pack":
			var b []byte
			b = []byte(`{"format":1,"id":"x"}`)
			_, perr := pack.Parse(b, pack.Options{})
			if perr != nil {
				err = &fetch.Error{Kind: fetch.KindBadPack, Err: perr}
			}
		case "bad_recipe":
			big := `{"format":1,"id":"x","duration":60,"voices":[` + strings.Repeat(`{"type":"osc","wave":"sine","freq":{"start":440},"amp":{"peak":0.1}},`, 49) + `{"type":"osc","wave":"sine","freq":{"start":440},"amp":{"peak":0.1}}]}`
			if _, rerr := audio.ParseRecipe([]byte(big)); rerr != nil {
				err = &fetch.Error{Kind: fetch.KindBadRecipe, Err: rerr}
			}
		case "inline_chunks", "inline_hash":
			err = inlineFault(c.Fault, good)
		default:
			got, err = fetchFault(handler(c.Fault), false, good, goodHash, 0)
		}
		_ = got
		fe, ok := err.(*fetch.Error)
		if !ok {
			rep.Fail(name, "expected a fetch error of kind %s, got %v", c.Fault, err)
			continue
		}
		want := normalizeKind(c.Fault)
		must := fe.ClientMust()
		sort.Strings(must)
		wm := append([]string(nil), c.ClientMust...)
		sort.Strings(wm)
		rep.Check(name, string(fe.Kind) == want && strings.Join(must, ",") == strings.Join(wm, ","),
			"kind %s want %s; client must %v want %v", fe.Kind, want, must, wm)
	}
}

func normalizeKind(f string) string {
	if f == "wrong_origin_redirect" {
		return "wrong_origin"
	}
	return f
}

func fetchFault(h http.Handler, redirect bool, good []byte, goodHash string, _ int) (fetch.Kind, error) {
	srv := httptest.NewTLSServer(h)
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	fx := fetch.NewFetcher(fetch.Policy{GameHost: u.Hostname(), DevTrustLoopbackTLS: true})
	fx.Sleep = func(time.Duration) {}
	fx.Idle = 150 * time.Millisecond
	_, err := fx.Fetch(context.Background(), fetch.Blob{Origin: fetch.Origin{Origin: srv.URL}, SHA256: goodHash, Size: len(good), Kind: fetch.KindLayout})
	return "", err
}

func inlineFault(fault string, data []byte) error {
	ref := msg.PackRef{ID: "p", Kind: "layout", Version: "1.0.0", SHA256: sum(data), Size: len(data), Inline: true}
	chunks, _ := fetch.ChunkPlan(data, 3000)
	now := time.Unix(0, 0)
	in, _ := fetch.NewInline(ref, now, 0)
	mk := func(i int, c []byte) *msg.PackData {
		return &msg.PackData{ID: "p", Version: "1.0.0", SHA256: ref.SHA256, Part: i, Parts: len(chunks), Data: base64.StdEncoding.EncodeToString(c)}
	}
	if fault == "inline_chunks" {
		// parts 1 and 3 of 3 only: the 30 s part timeout must expire the transfer
		in2, _ := fetch.NewInline(ref, now, 0)
		in2.Add(now, &msg.PackData{ID: "p", Version: "1.0.0", SHA256: ref.SHA256, Part: 1, Parts: 3, Data: base64.StdEncoding.EncodeToString(chunks[0])})
		in2.Add(now, &msg.PackData{ID: "p", Version: "1.0.0", SHA256: ref.SHA256, Part: 3, Parts: 3, Data: base64.StdEncoding.EncodeToString(chunks[2])})
		if in2.Expired(now.Add(31 * time.Second)) {
			return &fetch.Error{Kind: fetch.KindInlineParts, Detail: "part 2 never arrived"}
		}
		return nil
	}
	var err error
	for i, c := range chunks {
		if i == 1 {
			c = append([]byte(nil), c...)
			c[0] ^= 1
		}
		_, err = in.Add(now, mk(i+1, c))
	}
	return err
}
