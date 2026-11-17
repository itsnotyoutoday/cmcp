package main

import (
	"encoding/json"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeJSON(t *testing.T, dir, name string, v any) string {
	p := filepath.Join(dir, name)
	b, _ := json.Marshal(v)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDynamicOffByDefault(t *testing.T) {
	e := start(t)
	for _, p := range []string{"/entitlements", "/sign/" + stdSHA, "/assemble?base=fspace-std&ship=x"} {
		r, _ := e.do("GET", e.base+p, nil)
		if r.StatusCode != 404 {
			t.Errorf("%s: %d (dynamic endpoints are off by default)", p, r.StatusCode)
		}
	}
	// a signed-looking URL means nothing when dynamic is off: the blob is served
	if r, _ := e.do("GET", e.blobPath(stdSHA)+"?exp=1&sig=x", nil); r.StatusCode != 200 {
		t.Errorf("%d", r.StatusCode)
	}
	if _, err := startServe(t.Context(), serveOpts{Config: Config{Root: sampleRoot, Base: "/cmcp/v1"}, Mode: "http", Listen: "127.0.0.1:0", SignKeyArg: "0123456789abcdef0123"}, io.Discard, io.Discard); err == nil {
		t.Error("--sign-key without --dynamic must be refused")
	}
}

func TestDynamicSignedURLs(t *testing.T) {
	dir := t.TempDir()
	ent := writeJSON(t, dir, "ent.json", entitlementFile{Tokens: map[string]entitlement{
		"alice-token": {Player: "alice", Packs: []string{"fspace-std"}},
		"bob-token":   {Player: "bob", Packs: []string{"*"}},
	}})
	e := start(t, func(o *serveOpts) {
		o.Dynamic, o.SignKeyArg, o.EntitlementsFile, o.Origin = true, "a-test-signing-key-0123456789", ent, "https://game.example:4443"
	})
	auth := func(tok string) map[string]string { return map[string]string{"Authorization": "Bearer " + tok} }
	// authentication
	if r, _ := e.do("GET", e.base+"/entitlements", nil); r.StatusCode != 401 || r.Header.Get("WWW-Authenticate") == "" {
		t.Errorf("no token: %d", r.StatusCode)
	}
	if r, _ := e.do("GET", e.base+"/entitlements", auth("wrong")); r.StatusCode != 401 {
		t.Errorf("bad token: %d", r.StatusCode)
	}
	// entitlements are per player
	nl, nt := expectedPacks(t)
	var al, bo struct {
		Player string
		Packs  []PackRef
		Sounds []PackRef
	}
	r, b := e.do("GET", e.base+"/entitlements", auth("alice-token"))
	if r.StatusCode != 200 || r.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("entitlements: %d %q", r.StatusCode, r.Header.Get("Cache-Control"))
	}
	json.Unmarshal(b, &al)
	_, b = e.do("GET", e.base+"/entitlements", auth("bob-token"))
	json.Unmarshal(b, &bo)
	if al.Player != "alice" || len(al.Packs) != 1 || len(al.Sounds) != 0 || len(bo.Packs) != nl+nt || len(bo.Sounds) != 1 {
		t.Fatalf("alice %+v bob %+v", al, bo)
	}
	u, err := url.Parse(al.Packs[0].URL)
	if err != nil || u.Host != "game.example:4443" || u.Path != "/cmcp/v1/blob/"+stdSHA || u.Query().Get("exp") == "" || u.Query().Get("sig") == "" {
		t.Fatalf("signed url %q", al.Packs[0].URL)
	}
	// the signed URL works, and is served exactly like the plain blob (same headers, same bytes)
	path := u.Path + "?" + u.RawQuery
	r, body := e.do("GET", path, nil)
	if r.StatusCode != 200 || sha256hex(body) != stdSHA || r.Header.Get("Cache-Control") != immutableCache || r.Header.Get("ETag") != `"sha256-`+stdSHA+`"` {
		t.Errorf("signed GET: %d %v", r.StatusCode, r.Header)
	}
	// sign endpoint: entitled vs not entitled
	_, sounds := e.index()
	if r, _ := e.do("GET", e.base+"/sign/"+sounds[0].SHA256, auth("alice-token")); r.StatusCode != 403 {
		t.Errorf("alice is not entitled to sounds: %d", r.StatusCode)
	}
	r, b = e.do("GET", e.base+"/sign/"+sounds[0].SHA256, auth("bob-token"))
	var sg struct {
		SHA256 string
		Exp    int64
		URL    string
	}
	json.Unmarshal(b, &sg)
	if r.StatusCode != 200 || sg.SHA256 != sounds[0].SHA256 || sg.Exp < time.Now().Unix() || !strings.Contains(sg.URL, "?exp=") {
		t.Fatalf("sign: %d %s", r.StatusCode, b)
	}
	if r, _ := e.do("GET", e.base+"/sign/"+strings.Repeat("e", 64), auth("bob-token")); r.StatusCode != 404 {
		t.Errorf("sign of unknown blob: %d", r.StatusCode)
	}
	// tampering
	bad := strings.Replace(path, "sig=", "sig=A", 1)
	if r, _ := e.do("GET", bad, nil); r.StatusCode != 403 {
		t.Errorf("bad signature: %d", r.StatusCode)
	}
	other := e.base + "/blob/" + sounds[0].SHA256 + "?" + u.RawQuery
	if r, _ := e.do("GET", other, nil); r.StatusCode != 403 {
		t.Errorf("signature for another blob: %d", r.StatusCode)
	}
	// signature is not logged in clear
	for _, l := range e.logLines() {
		if q, _ := l["query"].(string); strings.Contains(q, "sig=") && !strings.Contains(q, "sig=%E2%80%A6") {
			t.Errorf("signature leaked into the log: %v", q)
		}
	}
	// the plain URL still works when --require-sign is off
	if r, _ := e.do("GET", e.blobPath(stdSHA), nil); r.StatusCode != 200 {
		t.Errorf("unsigned: %d", r.StatusCode)
	}
}

func TestDynamicExpiredAndRequireSign(t *testing.T) {
	e := start(t, func(o *serveOpts) {
		o.Dynamic, o.SignKeyArg, o.RequireSign, o.SignTTL = true, "a-test-signing-key-0123456789", true, -time.Minute
	})
	if r, _ := e.do("GET", e.blobPath(stdSHA), nil); r.StatusCode != 403 {
		t.Errorf("--require-sign: unsigned must be 403, got %d", r.StatusCode)
	}
	_, b := e.do("GET", e.base+"/sign/"+stdSHA, nil)
	var sg struct{ URL string }
	json.Unmarshal(b, &sg)
	u, _ := url.Parse(sg.URL)
	r, body := e.do("GET", u.Path+"?"+u.RawQuery, nil)
	if r.StatusCode != 403 || !strings.Contains(string(body), "expired") {
		t.Errorf("expired URL: %d %s", r.StatusCode, body)
	}
	// the checker classifies it as the expired-url case
	pol := e.policy()
	if res := pol.fetch(t.Context(), e.url+u.Path+"?"+u.RawQuery, stdSHA, stdSize); res.Reason != "forbidden" {
		t.Errorf("%+v", res)
	}
	// a fresh one (positive ttl) works
	e2 := start(t, func(o *serveOpts) {
		o.Dynamic, o.SignKeyArg, o.RequireSign = true, "a-test-signing-key-0123456789", true
	})
	_, b = e2.do("GET", e2.base+"/sign/"+stdSHA, nil)
	json.Unmarshal(b, &sg)
	u, _ = url.Parse(sg.URL)
	if r, body := e2.do("GET", u.Path+"?"+u.RawQuery, nil); r.StatusCode != 200 || sha256hex(body) != stdSHA {
		t.Errorf("fresh signed url: %d", r.StatusCode)
	}
	// exp can't be extended without the key
	q := u.Query()
	q.Set("exp", "99999999999")
	if r, _ := e2.do("GET", u.Path+"?"+q.Encode(), nil); r.StatusCode != 403 {
		t.Errorf("forged exp: %d", r.StatusCode)
	}
}

func TestDynamicAssembleOnDemand(t *testing.T) {
	dir := t.TempDir()
	ov := writeJSON(t, dir, "ov.json", overlayFile{Ships: map[string]map[string]any{"marauder": {"color.accent": "#ff0000"}}})
	e := start(t, func(o *serveOpts) { o.Dynamic, o.OverlaysFile = true, ov })
	r, b := e.do("GET", e.base+"/assemble?base=fspace-std&ship=marauder", nil)
	var ref PackRef
	json.Unmarshal(b, &ref)
	if r.StatusCode != 200 || ref.ID != "fspace-std-marauder" || ref.Kind != "layout" || ref.Version == "" {
		t.Fatalf("assemble: %d %s", r.StatusCode, b)
	}
	// the result honours the 8.4 contract: O B/blob/<sha256>, right bytes, right headers
	u, _ := url.Parse(ref.URL)
	if u.Path != "/cmcp/v1/blob/"+ref.SHA256 {
		t.Errorf("url %q", ref.URL)
	}
	r, body := e.do("GET", u.Path, nil)
	if r.StatusCode != 200 || sha256hex(body) != ref.SHA256 || int64(len(body)) != ref.Size || r.Header.Get("Cache-Control") != immutableCache {
		t.Errorf("assembled blob: %d", r.StatusCode)
	}
	var doc map[string]any
	json.Unmarshal(body, &doc)
	if doc["id"] != "fspace-std-marauder" || doc["tokens"].(map[string]any)["color.accent"] != "#ff0000" || doc["tokens"].(map[string]any)["color.bg"] != "#06080c" {
		t.Errorf("overlay not applied: %v", doc["tokens"])
	}
	sc, _ := loadSchemas(schemasDir)
	if errs := sc.Validate("layout-pack.json", doc); len(errs) > 0 {
		t.Errorf("assembled pack invalid: %v", errs)
	}
	// determinism: same request, same hash
	_, b2 := e.do("GET", e.base+"/assemble?base=fspace-std&ship=marauder", nil)
	var ref2 PackRef
	json.Unmarshal(b2, &ref2)
	if ref2.SHA256 != ref.SHA256 {
		t.Error("assembly must be deterministic")
	}
	for p, code := range map[string]int{"base=fspace-std&ship=nope": 404, "base=nope&ship=marauder": 404, "base=../x&ship=marauder": 400, "base=fspace-std&ship=Bad Ship": 400, "ship=marauder": 400} {
		if r, _ := e.do("GET", e.base+"/assemble?"+strings.ReplaceAll(p, " ", "%20"), nil); r.StatusCode != code {
			t.Errorf("%s: %d want %d", p, r.StatusCode, code)
		}
	}
}
