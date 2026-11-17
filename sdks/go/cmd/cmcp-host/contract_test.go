package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlobContract(t *testing.T) {
	e := start(t)
	resp, body := e.do("GET", e.blobPath(stdSHA), nil)
	if resp.StatusCode != 200 || sha256hex(body) != stdSHA {
		t.Fatalf("status %d, hash %s", resp.StatusCode, sha256hex(body))
	}
	h := resp.Header
	want := map[string]string{"Content-Type": "application/json", "ETag": `"sha256-` + stdSHA + `"`, "Cache-Control": "public, max-age=31536000, immutable",
		"Content-Length": fmt.Sprint(len(body)), "Accept-Ranges": "bytes"}
	for k, v := range want {
		if h.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, h.Get(k), v)
		}
	}
	// HEAD
	hr, hb := e.do("HEAD", e.blobPath(stdSHA), nil)
	if hr.StatusCode != 200 || len(hb) != 0 || hr.Header.Get("ETag") != want["ETag"] || hr.Header.Get("Content-Length") != want["Content-Length"] {
		t.Errorf("HEAD: %d %v", hr.StatusCode, hr.Header)
	}
	// If-None-Match: exact, list, wildcard, and a different tag
	for inm, code := range map[string]int{want["ETag"]: 304, `"nope", ` + want["ETag"]: 304, "*": 304, `"sha256-00"`: 200} {
		r, b := e.do("GET", e.blobPath(stdSHA), map[string]string{"If-None-Match": inm})
		if r.StatusCode != code || (code == 304 && len(b) != 0) {
			t.Errorf("If-None-Match %q: %d", inm, r.StatusCode)
		}
		if code == 304 && r.Header.Get("ETag") != want["ETag"] {
			t.Errorf("304 lacks ETag")
		}
	}
	// Range
	r, b := e.do("GET", e.blobPath(stdSHA), map[string]string{"Range": "bytes=10-19"})
	if r.StatusCode != 206 || string(b) != string(body[10:20]) || r.Header.Get("Content-Range") != fmt.Sprintf("bytes 10-19/%d", len(body)) {
		t.Errorf("range: %d %q %q", r.StatusCode, r.Header.Get("Content-Range"), b)
	}
	r, b = e.do("GET", e.blobPath(stdSHA), map[string]string{"Range": "bytes=-5"})
	if r.StatusCode != 206 || string(b) != string(body[len(body)-5:]) {
		t.Errorf("suffix range: %d %q", r.StatusCode, b)
	}
	r, _ = e.do("GET", e.blobPath(stdSHA), map[string]string{"Range": fmt.Sprintf("bytes=%d-", len(body))})
	if r.StatusCode != 416 {
		t.Errorf("unsatisfiable range: %d", r.StatusCode)
	}
	r, b = e.do("GET", e.blobPath(stdSHA), map[string]string{"Range": "bytes=0-9", "If-Range": `"sha256-other"`})
	if r.StatusCode != 200 || len(b) != len(body) {
		t.Errorf("If-Range mismatch must give the full body: %d", r.StatusCode)
	}
	r, b = e.do("GET", e.blobPath(stdSHA), map[string]string{"Range": "bytes=0-9", "If-Range": want["ETag"]})
	if r.StatusCode != 206 || len(b) != 10 {
		t.Errorf("If-Range match: %d", r.StatusCode)
	}
	r, hb = e.do("HEAD", e.blobPath(stdSHA), map[string]string{"Range": "bytes=0-9"})
	if r.StatusCode != 206 || len(hb) != 0 {
		t.Errorf("HEAD range: %d", r.StatusCode)
	}
}

func TestContentTypes(t *testing.T) {
	e := start(t)
	_, sounds := e.index()
	_, b := e.do("GET", e.blobPath(sounds[0].SHA256), nil)
	var m struct {
		Files map[string]struct {
			SHA256 string `json:"sha256"`
			Format string `json:"format"`
		}
	}
	json.Unmarshal(b, &m)
	seen := map[string]bool{}
	for name, f := range m.Files {
		r, _ := e.do("HEAD", e.blobPath(f.SHA256), nil)
		want := map[string]string{"ogg": "audio/ogg", "wav": "audio/wav"}[f.Format]
		if r.Header.Get("Content-Type") != want {
			t.Errorf("%s: Content-Type %q want %q", name, r.Header.Get("Content-Type"), want)
		}
		seen[f.Format] = true
	}
	if !seen["ogg"] || !seen["wav"] {
		t.Errorf("sample root should hold ogg and wav, saw %v", seen)
	}
}

func TestRouteGrammar(t *testing.T) {
	e := start(t)
	up := strings.ToUpper(stdSHA)
	for _, p := range []string{
		e.blobPath(up), e.blobPath(stdSHA[:63]), e.blobPath(stdSHA + "0"), e.blobPath(stdSHA) + "/", e.blobPath(stdSHA) + ".json",
		e.base + "/blob/../index.json", e.base + "/blob/%2e%2e/index.json", e.base + "/blob/..%2fblob/" + stdSHA, e.base + "//blob/" + stdSHA,
		e.base + "/blob/" + stdSHA + "%00", "/etc/passwd", "/", e.base, e.base + "/", "/cmcp/blob/" + stdSHA, e.base + "/blob/" + strings.Repeat("0", 64),
		e.base + "/../" + e.base[1:] + "/index.json", e.base + "/blob/%5c..%5c" + stdSHA, e.base + "/entitlements", e.base + "/sign/" + stdSHA, e.base + "/assemble",
	} {
		r, _ := e.do("GET", p, nil)
		if r.StatusCode != 404 {
			t.Errorf("GET %q: %d, want 404", p, r.StatusCode)
		}
	}
	r, _ := e.do("POST", e.blobPath(stdSHA), nil)
	if r.StatusCode != 405 || r.Header.Get("Allow") != "GET, HEAD" {
		t.Errorf("POST: %d %q", r.StatusCode, r.Header.Get("Allow"))
	}
}

func TestIndexAndWelcome(t *testing.T) {
	e := start(t, func(o *serveOpts) { o.Game = "sample"; o.Origin = "https://game.example:4443" })
	r, b := e.do("GET", e.base+"/index.json", nil)
	if r.Header.Get("Cache-Control") != "no-cache" || r.Header.Get("ETag") == "" || r.Header.Get("Content-Type") != ctJSON {
		t.Errorf("index headers: %v", r.Header)
	}
	var doc any
	json.Unmarshal(b, &doc)
	sc, _ := loadSchemas(schemasDir)
	if errs := sc.Validate("cmcp-index.json", doc); len(errs) > 0 {
		t.Errorf("index does not validate: %v", errs)
	}
	packs, sounds := e.index()
	nl, nt := expectedPacks(t)
	if len(packs) != nl+nt || len(sounds) != 1 {
		t.Fatalf("packs %d (want %d layouts + %d themes) sounds %d: %s", len(packs), nl, nt, len(sounds), staleHint)
	}
	var p PackRef
	for _, c := range packs {
		if c.ID == "fspace-std" {
			p = c
		}
	}
	if p.ID != "fspace-std" || p.Kind != "layout" || p.SHA256 != stdSHA || p.Size != stdSize || p.Version == "" {
		t.Errorf("pack ref %+v", p)
	}
	if p.URL != "https://game.example:4443/cmcp/v1/blob/"+stdSHA {
		t.Errorf("url %q must be exactly O B/blob/<sha256>", p.URL)
	}
	if sounds[0].Kind != "sounds" || sounds[0].ID != "cmcp-core-sounds" {
		t.Errorf("sound ref %+v", sounds[0])
	}
	if r2, _ := e.do("GET", e.base+"/index.json", map[string]string{"If-None-Match": r.Header.Get("ETag")}); r2.StatusCode != 304 {
		t.Errorf("index revalidation: %d", r2.StatusCode)
	}
	// welcome
	_, wb := e.do("GET", e.base+"/welcome.json", nil)
	var w struct {
		Assets map[string]string
		Packs  []PackRef
	}
	json.Unmarshal(wb, &w)
	if w.Assets["origin"] != "https://game.example:4443" || w.Assets["base"] != "/cmcp/v1" || len(w.Packs) != nl+nt+1 {
		t.Errorf("welcome: %s", wb)
	}
	// every announced size/hash is the truth
	for _, ref := range w.Packs {
		_, bb := e.do("GET", e.blobPath(ref.SHA256), nil)
		if int64(len(bb)) != ref.Size || sha256hex(bb) != ref.SHA256 {
			t.Errorf("%s: announced %d/%s, served %d/%s", ref.ID, ref.Size, ref.SHA256, len(bb), sha256hex(bb))
		}
	}
}

func TestIndexMatchesRepoConstants(t *testing.T) {
	b, err := os.ReadFile("../../../../examples/constants.json")
	if err != nil {
		t.Skip("no constants.json")
	}
	var c map[string]any
	json.Unmarshal(b, &c)
	e := start(t)
	packs, _ := e.index()
	for _, p := range packs {
		if p.ID == "fspace-std" && p.SHA256 != c["pack_sha256"] {
			t.Errorf("fspace-std hash %s != constants %v: %s", p.SHA256, c["pack_sha256"], staleHint)
		}
	}
}

func TestLogLines(t *testing.T) {
	e := start(t)
	e.do("GET", e.blobPath(stdSHA), map[string]string{"Range": "bytes=0-9"})
	e.do("GET", e.blobPath(strings.Repeat("a", 64)), nil)
	e.do("GET", "/nope", nil)
	ls := e.logLines()
	var got []map[string]any
	for _, l := range ls {
		if l["method"] != nil {
			got = append(got, l)
		}
	}
	if len(got) != 3 {
		t.Fatalf("want 3 request lines, got %d", len(got))
	}
	a := got[0]
	if a["status"].(float64) != 206 || a["bytes"].(float64) != 10 || a["route"] != "blob" || a["sha256"] != stdSHA || a["range"] != "bytes=0-9" || !hasNote(a, "static") {
		t.Errorf("line 1: %v", a)
	}
	if got[1]["status"].(float64) != 404 || !hasNote(got[1], "unknown_blob") {
		t.Errorf("line 2: %v", got[1])
	}
	if got[2]["status"].(float64) != 404 || !hasNote(got[2], "not_a_route") {
		t.Errorf("line 3: %v", got[2])
	}
	for _, l := range got {
		for _, k := range []string{"ts", "method", "path", "status", "bytes", "ms"} {
			if _, ok := l[k]; !ok {
				t.Errorf("log line misses %q: %v", k, l)
			}
		}
	}
}

// The sample root must match the current repository: the std pack, the four empire packs and the
// validated sound pack are byte-identical copies, and the std hash equals examples/constants.json.
func TestSampleRootFresh(t *testing.T) {
	repo := "../../../.."
	same := func(src, dst string) {
		a, err1 := os.ReadFile(filepath.Join(repo, src))
		b, err2 := os.ReadFile(filepath.Join(sampleRoot, dst))
		if err1 != nil || err2 != nil {
			t.Errorf("%s -> %s: %v %v. %s", src, dst, err1, err2, staleHint)
			return
		}
		if sha256hex(a) != sha256hex(b) {
			t.Errorf("%s changed since hostroot-sample was built. %s", src, staleHint)
		}
	}
	same("examples/packs/fspace-std/pack.json", "layout/fspace-std.json")
	same("assets/sounds/sound-pack.json", "sounds/sound-pack.json")
	all, _ := filepath.Glob(filepath.Join(repo, "packs/fspace-*/pack.json"))
	var empires []string
	for _, p := range all {
		same(strings.TrimPrefix(p, repo+"/"), "layout/"+filepath.Base(filepath.Dir(p))+".json")
		raw, _ := os.ReadFile(p)
		var pk struct {
			Needs struct {
				Proto int `json:"proto"`
			} `json:"needs"`
		}
		json.Unmarshal(raw, &pk)
		if pk.Needs.Proto >= 2 {
			continue // a small v2-only pack (the concourse): served as a normal layout pack, not an empire pack
		}
		empires = append(empires, p)
	}
	if len(empires) != 4 {
		t.Errorf("expected 4 empire packs under packs/, found %d", len(empires))
	}
	for _, p := range empires {
		if fi, _ := os.Stat(p); fi != nil && fi.Size() <= maxInlinePack {
			t.Errorf("%s is %d bytes: the sample should keep packs above the 128 KiB inline limit", p, fi.Size())
		}
	}
	themes, _ := filepath.Glob(filepath.Join(repo, "examples/themes/*.json"))
	nth := 0
	for _, f := range themes {
		if filepath.Base(f) == "index.json" {
			continue
		}
		same(strings.TrimPrefix(f, repo+"/"), "themes/"+filepath.Base(f))
		nth++
	}
	if nth < 30 {
		t.Errorf("expected the theme files (10 themes x combined/gpu/cell + hosting.json), found %d", nth)
	}
	var c map[string]any
	b, _ := os.ReadFile(filepath.Join(repo, "examples/constants.json"))
	json.Unmarshal(b, &c)
	if stdSHA != c["pack_sha256"] {
		t.Errorf("layout/fspace-std.json is %s but constants.json says %v. %s", stdSHA, c["pack_sha256"], staleHint)
	}
	// every file of assets/sounds must be present too
	ents, _ := filepath.Glob(filepath.Join(repo, "assets/sounds/*.[ow][ga][gv]"))
	for _, f := range ents {
		same(strings.TrimPrefix(f, repo+"/"), "sounds/"+filepath.Base(f))
	}
}

// The host accepts the current pack features: every pack in the sample root passes schema validation, the
// four empire packs are above the inline limit and are served over HTTP(S), none of them is flagged inline.
func TestSampleRootPacksValidateAndServe(t *testing.T) {
	e := start(t, func(o *serveOpts) { o.InlineListen = "127.0.0.1:0" })
	for _, is := range e.r.Server.store().Issues {
		if is.Level == "error" {
			t.Errorf("schema/scan error in the sample root: %s: %s", is.Rel, is.Msg)
		}
	}
	big := 0
	for _, p := range e.indexPacks() {
		_, b := e.do("GET", e.blobPath(p.SHA256), nil)
		if int64(len(b)) != p.Size || sha256hex(b) != p.SHA256 {
			t.Errorf("%s: served bytes do not match the announced size/hash", p.ID)
		}
		if p.Kind == kindLayout && p.Size > maxInlinePack {
			big++
			if p.Inline != nil && *p.Inline {
				t.Errorf("%s is over 128 KiB and must not be inline", p.ID)
			}
		}
	}

	if big != 4 {
		t.Errorf("want 4 packs over the inline limit, got %d", big)
	}
}

// Theme packs (spec 8.1, 19.1): one packref per theme version with renditions, each file valid against
// schemas/theme-pack.json, the numbers equal to the repo's own examples/themes/index.json, frontier inline-sized,
// frontier-grand's gpu rendition over HTTPS only; sha256 -> file names equal examples/themes/hosting.json.
func TestThemesIndexedAndServed(t *testing.T) {
	e := start(t, func(o *serveOpts) { o.InlineListen = "127.0.0.1:0"; o.Origin = "https://game.example:4443" })
	for _, is := range e.r.Server.store().Issues {
		if is.Level == "error" {
			t.Errorf("%s: %s", is.Rel, is.Msg)
		}
	}
	got := map[string]PackRef{}
	for _, p := range e.indexPacks() {
		if p.Kind == kindTheme {
			got[p.ID+"@"+p.Version] = p
		}
	}
	b, err := os.ReadFile("../../../../examples/themes/index.json")
	if err != nil {
		t.Skip("no examples/themes/index.json")
	}
	var ref struct{ Packs []PackRef }
	json.Unmarshal(b, &ref)
	if len(ref.Packs) == 0 {
		t.Fatal("empty reference index")
	}
	for _, rp := range ref.Packs {
		g, ok := got[rp.ID+"@"+rp.Version]
		if !ok {
			t.Errorf("theme %s %s missing from the host index. %s", rp.ID, rp.Version, staleHint)
			continue
		}
		if g.SHA256 != rp.SHA256 || g.Size != rp.Size || len(g.Renditions) != len(rp.Renditions) {
			t.Errorf("%s: combined %s/%d vs reference %s/%d", rp.ID, g.SHA256, g.Size, rp.SHA256, rp.Size)
		}
		for class, r := range rp.Renditions {
			h := g.Renditions[class]
			if h == nil || h.SHA256 != r.SHA256 || h.Size != r.Size {
				t.Errorf("%s %s rendition differs from the reference index", rp.ID, class)
				continue
			}
			wantInline := r.Size <= maxThemeInline
			if (h.Inline != nil && *h.Inline) != wantInline {
				t.Errorf("%s %s (%d bytes): inline flag %v", rp.ID, class, h.Size, h.Inline)
			}
			if h.URL != "https://game.example:4443/cmcp/v1/blob/"+h.SHA256 {
				t.Errorf("%s %s url %q", rp.ID, class, h.URL)
			}
			_, body := e.do("GET", e.blobPath(h.SHA256), nil)
			if int64(len(body)) != h.Size || sha256hex(body) != h.SHA256 {
				t.Errorf("%s %s: served bytes differ", rp.ID, class)
			}
		}
	}
	fg := got["frontier-grand@1.0.0"]
	if fg.Renditions["gpu"] == nil || fg.Renditions["gpu"].Inline != nil || fg.Renditions["gpu"].Size <= maxThemeInline {
		t.Errorf("frontier-grand gpu must be over 64 KiB and HTTPS only: %+v", fg.Renditions["gpu"])
	}
	if f := got["frontier@1.0.0"]; f.Inline == nil || !*f.Inline || f.Renditions["gpu"].Inline == nil {
		t.Errorf("frontier is inline-sized: %+v", f)
	}
	if got["klingon@1.0.1"].ID == "" {
		t.Error("klingon 1.0.1 missing")
	}
	// hosting.json: every sha256 -> file the repo lists is served, and is exactly that file
	hb, _ := os.ReadFile(sampleRoot + "/themes/hosting.json")
	var hj struct{ Files map[string]string }
	json.Unmarshal(hb, &hj)
	if len(hj.Files) < 30 {
		t.Errorf("hosting.json lists %d files", len(hj.Files))
	}
	for sha, name := range hj.Files {
		r, _ := e.do("HEAD", e.blobPath(sha), nil)
		if r.StatusCode != 200 {
			t.Errorf("hosting.json: %s (%s) not served: %d. %s", name, sha[:12], r.StatusCode, staleHint)
		}
	}
	// the index validates against the schema (renditions-only entries need no sha256)
	_, ib := e.do("GET", e.base+"/index.json", nil)
	var doc any
	json.Unmarshal(ib, &doc)
	sc, _ := loadSchemas(schemasDir)
	if errs := sc.Validate("cmcp-index.json", doc); len(errs) > 0 {
		t.Errorf("%v", errs)
	}
}

func TestThemeValidationAndCaps(t *testing.T) {
	root := t.TempDir()
	src, _ := os.ReadFile("../../../../examples/themes/frontier.cell.json")
	var d map[string]any
	json.Unmarshal(src, &d)
	write := func(name string, m map[string]any) []byte {
		b, _ := json.Marshal(m)
		os.WriteFile(filepath.Join(root, name), b, 0o644)
		return b
	}
	write("ok.cell.json", d)
	bad := map[string]any{}
	for k, v := range d {
		bad[k] = v
	}
	bad["id"] = "bad theme!"
	write("bad.cell.json", bad)
	big := map[string]any{}
	for k, v := range d {
		big[k] = v
	}
	big["id"] = "big"
	big["pad"] = strings.Repeat("x", maxThemeCell)
	write("big.cell.json", big)
	st, _ := scan(scanOpts{Root: root, Schemas: func() *schemaSet { s, _ := loadSchemas(schemasDir); return s }()})
	if len(st.Packs) != 1 || st.Packs[0].ID != "frontier" || st.Packs[0].Renditions["cell"] == nil {
		t.Fatalf("only the valid rendition is indexed: %+v", st.Packs)
	}
	var capErr, schemaErr bool
	for _, is := range st.Issues {
		capErr = capErr || strings.Contains(is.Msg, "cap for its kind")
		schemaErr = schemaErr || strings.Contains(is.Msg, "theme-pack.json")
	}
	if !capErr || !schemaErr {
		t.Errorf("cap %v schema %v: %v", capErr, schemaErr, st.Issues)
	}
}
