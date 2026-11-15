package main

import (
	"encoding/json"
	"fmt"
	"os"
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
	if len(packs) != 1 || len(sounds) != 1 {
		t.Fatalf("packs %d sounds %d", len(packs), len(sounds))
	}
	p := packs[0]
	if p.ID != "fspace-std" || p.Kind != "layout" || p.SHA256 != stdSHA || p.Size != 50274 || p.Version != "1.0.0" {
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
	if w.Assets["origin"] != "https://game.example:4443" || w.Assets["base"] != "/cmcp/v1" || len(w.Packs) != 2 {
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
	b, err := os.ReadFile("../../../examples/constants.json")
	if err != nil {
		t.Skip("no constants.json")
	}
	var c map[string]any
	json.Unmarshal(b, &c)
	e := start(t)
	packs, sounds := e.index()
	if packs[0].SHA256 != c["pack_sha256"] {
		t.Errorf("fspace-std hash %s != constants %v", packs[0].SHA256, c["pack_sha256"])
	}
	_ = sounds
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
