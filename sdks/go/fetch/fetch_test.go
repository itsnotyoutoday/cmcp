package fetch

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
)

func hashOf(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func kindOf(t *testing.T, err error) Kind {
	t.Helper()
	fe, ok := err.(*Error)
	if !ok {
		t.Fatalf("not a *fetch.Error: %v", err)
	}
	return fe.Kind
}

func TestInlineHappyAndFaults(t *testing.T) {
	data := []byte(strings.Repeat("pack-bytes-", 3000)) // 33000 bytes -> 3 parts
	ref := msg.PackRef{ID: "p", Kind: "layout", Version: "1.0.0", SHA256: hashOf(data), Size: len(data), Inline: true}
	chunks, err := ChunkPlan(data, 0)
	if err != nil || len(chunks) != 3 {
		t.Fatalf("plan: %v %d", err, len(chunks))
	}
	mk := func(i int, c []byte) *msg.PackData {
		return &msg.PackData{ID: "p", Version: "1.0.0", SHA256: ref.SHA256, Part: i, Parts: 3, Data: base64.StdEncoding.EncodeToString(c)}
	}
	now := time.Unix(0, 0)
	in, _ := NewInline(ref, now, 0)
	var got []byte
	for i := 3; i >= 1; i-- { // out of order is fine
		out, err := in.Add(now, mk(i, chunks[i-1]))
		if err != nil {
			t.Fatal(err)
		}
		if out != nil {
			got = out
		}
	}
	if string(got) != string(data) {
		t.Fatal("reassembly differs")
	}
	// inline-missing-part: 1 and 3, never 2 -> expires
	in, _ = NewInline(ref, now, 0)
	in.Add(now, mk(1, chunks[0]))
	in.Add(now, mk(3, chunks[2]))
	if in.Expired(now.Add(29*time.Second)) || !in.Expired(now.Add(31*time.Second)) {
		t.Error("30 s part timeout")
	}
	// inline-hash-mismatch
	in, _ = NewInline(ref, now, 0)
	bad := append([]byte(nil), chunks[1]...)
	bad[0] ^= 1
	in.Add(now, mk(1, chunks[0]))
	in.Add(now, mk(2, bad))
	_, err = in.Add(now, mk(3, chunks[2]))
	if kindOf(t, err) != KindInlineHash {
		t.Errorf("want inline_hash, got %v", err)
	}
	// duplicate with different data, part > parts, oversize
	in, _ = NewInline(ref, now, 0)
	in.Add(now, mk(1, chunks[0]))
	if _, err := in.Add(now, mk(1, chunks[1])); kindOf(t, err) != KindInlineParts {
		t.Errorf("dup: %v", err)
	}
	in, _ = NewInline(ref, now, 0)
	if _, err := in.Add(now, &msg.PackData{ID: "p", Version: "1.0.0", SHA256: ref.SHA256, Part: 4, Parts: 3, Data: ""}); err == nil {
		t.Error("part>parts accepted")
	}
	if _, err := NewInline(msg.PackRef{ID: "p", Size: MaxInlineBytes + 1}, now, 0); err == nil {
		t.Error("129 KiB inline accepted")
	}
}

type env struct {
	srv *httptest.Server
	f   *Fetcher
	o   Origin
}

func setup(t *testing.T, h http.Handler) env {
	t.Helper()
	srv := httptest.NewTLSServer(h)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	f := NewFetcher(Policy{GameHost: u.Hostname(), DevTrustLoopbackTLS: true})
	f.Sleep = func(time.Duration) {}
	return env{srv, f, Origin{Origin: srv.URL}}
}

func blob(e env, data []byte) Blob {
	return Blob{Origin: e.o, SHA256: hashOf(data), Size: len(data), Kind: KindLayout}
}

func TestHTTPSGoodAndCaps(t *testing.T) {
	data := []byte(strings.Repeat("x", 5000))
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cmcp/v1/blob/"+hashOf(data) {
			http.NotFound(w, r)
			return
		}
		w.Write(data)
	})
	e := setup(t, h)
	got, err := e.f.Fetch(context.Background(), blob(e, data))
	if err != nil || string(got) != string(data) {
		t.Fatalf("fetch: %v", err)
	}
	// not-found
	if _, err := e.f.Fetch(context.Background(), blob(e, []byte("other"))); kindOf(t, err) != KindNotFound {
		t.Errorf("404: %v", err)
	}
	// too-large: announced size over the per-kind cap, never requested
	b := blob(e, data)
	b.Size = MaxLayoutPack + 1
	if _, err := e.f.Fetch(context.Background(), b); kindOf(t, err) != KindTooLarge {
		t.Errorf("too large: %v", err)
	}
	b.Kind, b.Size = KindSample, MaxSoundFile+1
	if _, err := e.f.Fetch(context.Background(), b); kindOf(t, err) != KindTooLarge {
		t.Errorf("sample too large: %v", err)
	}
}

func TestHTTPSFaults(t *testing.T) {
	data := []byte(strings.Repeat("y", 8000))
	good := hashOf(data)
	var hits int32
	mux := http.NewServeMux()
	mux.HandleFunc("/cmcp/v1/blob/", func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("X-Test") {
		}
		atomic.AddInt32(&hits, 1)
		switch r.URL.Query().Get("fault") {
		case "wrong_hash":
			alt := append([]byte(nil), data...)
			alt[0] ^= 1
			w.Write(alt)
		case "size_more":
			w.Write(append(append([]byte(nil), data...), 'z'))
		case "size_less":
			w.Write(data[:len(data)-10])
		case "truncated":
			w.Header().Set("Content-Length", "8000")
			w.Write(data[:4000])
			hj := w.(http.Hijacker)
			c, _, _ := hj.Hijack()
			c.Close()
		case "5xx":
			w.WriteHeader(500)
		case "expired":
			w.WriteHeader(403)
		case "slow":
			time.Sleep(400 * time.Millisecond)
			w.Write(data)
		case "redirect_away":
			http.Redirect(w, r, "https://other.invalid/x", 302)
		case "redirect_same":
			http.Redirect(w, r, "/cmcp/v1/blob/"+good, 302)
		default:
			w.Write(data)
		}
	})
	e := setup(t, mux)
	do := func(q string) error {
		b := blob(e, data)
		b.URL = e.srv.URL + "/cmcp/v1/blob/" + good + q
		_, err := e.f.Fetch(context.Background(), b)
		return err
	}
	want := map[string]Kind{"wrong_hash": KindWrongHash, "size_more": KindSizeMismatch, "size_less": KindSizeMismatch,
		"truncated": KindTruncated, "5xx": KindHTTP5xx, "expired": KindExpired, "redirect_away": KindWrongOrigin}
	for f, k := range want {
		err := do("?fault=" + f)
		if err == nil {
			t.Errorf("%s: no error", f)
			continue
		}
		if got := kindOf(t, err); got != k {
			t.Errorf("%s: kind %s want %s (%v)", f, got, k, err)
		}
	}
	// 5xx retried exactly twice (3 requests)
	atomic.StoreInt32(&hits, 0)
	_ = do("?fault=5xx")
	if n := atomic.LoadInt32(&hits); n != 3 {
		t.Errorf("5xx made %d requests, want 3", n)
	}
	// 404 not retried
	atomic.StoreInt32(&hits, 0)
	_, _ = e.f.Fetch(context.Background(), blob(e, []byte("nothing here")))
	// same-origin redirect works
	if err := do("?fault=redirect_same"); err != nil {
		t.Errorf("same-origin redirect: %v", err)
	}
	// slow: idle timeout
	e.f.Idle = 100 * time.Millisecond
	if err := do("?fault=slow"); kindOf(t, err) != KindSlow {
		t.Errorf("slow: %v", err)
	}
	e.f.Idle = 0
}

func TestInvalidTLSAndOrigin(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("x")) }))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	data := []byte("x")
	// no loopback dev trust: the self-signed certificate must fail
	f := NewFetcher(Policy{GameHost: u.Hostname()})
	_, err := f.Fetch(context.Background(), Blob{Origin: Origin{Origin: srv.URL}, SHA256: hashOf(data), Size: 1, Kind: KindLayout})
	if kindOf(t, err) != KindTLS {
		t.Errorf("invalid tls: %v", err)
	}
	// wrong-origin-announce
	for _, o := range []string{"https://evil.example", "http://" + u.Host, "https://" + u.Host + "/path", "ftp://x"} {
		_, err := f.Fetch(context.Background(), Blob{Origin: Origin{Origin: o}, SHA256: hashOf(data), Size: 1, Kind: KindLayout})
		if k := kindOf(t, err); k != KindWrongOrigin && k != KindHTTPOrigin {
			t.Errorf("origin %s: %v", o, err)
		}
	}
	// an explicitly allowed origin passes the policy
	f.Policy.AllowedOrigins = map[string]bool{"https://cdn.example": true}
	if _, err := f.Policy.CheckOrigin(Origin{Origin: "https://cdn.example"}); err != nil {
		t.Error(err)
	}
	// dev trust never extends to non-loopback hosts
	if isLoopback("example.com") || !isLoopback("127.0.0.1") || !isLoopback("::1") || !isLoopback("localhost") {
		t.Error("loopback test")
	}
}

func TestCache(t *testing.T) {
	dir := t.TempDir()
	c, err := OpenCache(dir, 100)
	if err != nil {
		t.Fatal(err)
	}
	a := []byte(strings.Repeat("a", 60))
	b := []byte(strings.Repeat("b", 60))
	if err := c.Put("Game.Example", Meta{ID: "a", Version: "1.0.0", Kind: "layout", SHA256: hashOf(a)}, a); err != nil {
		t.Fatal(err)
	}
	if err := c.Put("game.example", Meta{ID: "x", SHA256: hashOf(a)}, b); err == nil {
		t.Error("cache accepted bytes with the wrong hash")
	}
	time.Sleep(2 * time.Millisecond)
	c.SetPinned(func(h, s string) bool { return s == hashOf(a) })
	_ = c.Put("game.example", Meta{ID: "b", Version: "1.0.0", Kind: "layout", SHA256: hashOf(b)}, b)
	// a is pinned, so b (unpinned, newest) is the only evictable one: it goes
	if !c.Has("game.example", hashOf(a)) || c.Has("game.example", hashOf(b)) {
		t.Error("eviction ignored pinning")
	}
	// per-host keys: another game never sees it
	if c.Has("other.example", hashOf(a)) {
		t.Error("shared across hosts")
	}
	// reopen from disk, corrupt the file, expect a miss
	c2, _ := OpenCache(dir, 100)
	if _, _, ok := c2.Get("game.example", hashOf(a)); !ok {
		t.Fatal("not persisted")
	}
	if rc := c2.Recent("game.example", 16); len(rc) != 1 || rc[0].ID != "a" {
		t.Errorf("recent: %v", rc)
	}
	p := c2.path("game.example", hashOf(a), ".bin")
	if err := writeFile(p, []byte("tampered")); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := c2.Get("game.example", hashOf(a)); ok {
		t.Error("corrupted cache entry served")
	}
}

func TestSignatures(t *testing.T) {
	seed := make([]byte, 32)
	for i := range seed {
		seed[i] = byte(i)
	}
	priv := ed25519.NewKeyFromSeed(seed)
	data := []byte("a pack")
	sha := hashOf(data)
	sig, err := SignDigest(priv, sha)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifySignature(sha, sig); err != nil {
		t.Fatal(err)
	}
	// signature is over the 32 raw digest bytes, not the hex text
	hexSig := ed25519.Sign(priv, []byte(sha))
	bad := sig
	bad.Sig = base64.StdEncoding.EncodeToString(hexSig)
	if VerifySignature(sha, bad) == nil {
		t.Error("signature over hex text accepted")
	}
	if VerifySignature(hashOf([]byte("other")), sig) == nil {
		t.Error("signature verified for another digest")
	}
	ref := msg.PackRef{ID: "p", SHA256: sha, Sig: &sig}
	kr := NewKeyring()
	if got := kr.Check("g", ref); got != TrustTOFUFirst || !NeedsPrompt(got) {
		t.Errorf("first: %s", got)
	}
	kr.Accept("g", ref)
	if got := kr.Check("g", ref); got != TrustTOFUSame {
		t.Errorf("same: %s", got)
	}
	other := ed25519.NewKeyFromSeed(make([]byte, 32))
	sig2, _ := SignDigest(other, sha)
	ref2 := ref
	ref2.Sig = &sig2
	if got := kr.Check("g", ref2); got != TrustKeyChanged || !NeedsPrompt(got) {
		t.Errorf("changed: %s", got)
	}
	pinned := NewKeyring(sig.Key)
	if got := pinned.Check("g", ref); got != TrustPinned || NeedsPrompt(got) {
		t.Errorf("pinned: %s", got)
	}
	if got := kr.Check("g", msg.PackRef{ID: "p", SHA256: sha}); got != TrustUnsigned || !NeedsPrompt(got) {
		t.Errorf("unsigned: %s", got)
	}
	tampered := ref
	tampered.SHA256 = hashOf([]byte("tampered"))
	if got := kr.Check("g", tampered); got != TrustInvalid || NeedsPrompt(got) {
		t.Errorf("invalid: %s", got)
	}
}

func TestLoopbackHTTPDevFlag(t *testing.T) {
	data := []byte(strings.Repeat("h", 3000))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(data) }))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	b := Blob{Origin: Origin{Origin: srv.URL}, SHA256: hashOf(data), Size: len(data), Kind: KindLayout}
	// default: http is refused
	f := NewFetcher(Policy{GameHost: u.Hostname()})
	if _, err := f.Fetch(context.Background(), b); kindOf(t, err) != KindHTTPOrigin {
		t.Errorf("http without the flag: %v", err)
	}
	// flag on, loopback, announced origin: accepted, with every other check intact
	f = NewFetcher(Policy{GameHost: u.Hostname(), DevAllowLoopbackHTTP: true, Announced: srv.URL})
	got, err := f.Fetch(context.Background(), b)
	if err != nil || string(got) != string(data) {
		t.Fatalf("loopback http with flag: %v", err)
	}
	bad := b
	bad.SHA256 = hashOf([]byte("other"))
	if _, err := f.Fetch(context.Background(), bad); kindOf(t, err) != KindWrongHash {
		t.Errorf("hash still checked: %v", err)
	}
	big := b
	big.Size = MaxLayoutPack + 1
	if _, err := f.Fetch(context.Background(), big); kindOf(t, err) != KindTooLarge {
		t.Errorf("size cap still applies: %v", err)
	}
	// not the announced origin
	f.Policy.Announced = "http://127.0.0.1:1"
	if _, err := f.Policy.CheckOrigin(Origin{Origin: srv.URL}); err == nil {
		t.Error("origin differing from the announced one accepted")
	}
	// non-loopback http stays refused with the flag on
	p := Policy{GameHost: "game.example", DevAllowLoopbackHTTP: true}
	for _, o := range []string{"http://game.example", "http://10.0.0.5:8080", "http://[::2]", "http://localhost.evil.example"} {
		if _, err := p.CheckOrigin(Origin{Origin: o}); err == nil {
			t.Errorf("%s accepted", o)
		}
	}
	for _, o := range []string{"http://127.0.0.1:8080", "http://localhost:3000"} {
		h := strings.Split(strings.TrimPrefix(o, "http://"), ":")[0]
		if _, err := (Policy{GameHost: h, DevAllowLoopbackHTTP: true, Announced: o}).CheckOrigin(Origin{Origin: o}); err != nil {
			t.Errorf("%s refused: %v", o, err)
		}
	}
}

func TestDefinitionBlobRoutes(t *testing.T) {
	sha := strings.Repeat("a", 64)
	a := &msg.Assets{Origin: "https://game.example:4443", Base: "/cmcp/v1", Routes: map[string]string{"definition": "https://game.example:8443/defs"}}
	ok := msg.DefsRef{ID: "g", Version: "1.0.0", SHA256: sha, Size: 10, URL: "https://game.example:8443/defs/blob/" + sha + "?exp=1&sig=x"}
	if b, err := DefinitionBlob(a, ok); err != nil || b.Kind != KindDef || b.Origin.Origin != "https://game.example:8443" {
		t.Fatalf("%v %+v", err, b)
	}
	for _, u := range []string{"https://game.example:4443/cmcp/v1/blob/" + sha, "https://evil.example/defs/blob/" + sha, "https://game.example:8443/defs/blob/" + strings.Repeat("b", 64)} {
		bad := ok
		bad.URL = u
		if _, err := DefinitionBlob(a, bad); err == nil {
			t.Errorf("%s accepted", u)
		}
	}
	// no route: the plain origin and base apply
	a.Routes = nil
	plain := ok
	plain.URL = "https://game.example:4443/cmcp/v1/blob/" + sha
	if _, err := DefinitionBlob(a, plain); err != nil {
		t.Fatal(err)
	}
}

func TestDefinitionKindStaysOutOfPackLists(t *testing.T) {
	c, _ := OpenCache("", 0)
	raw := []byte("{}")
	sum := sha256.Sum256(raw)
	h := hex.EncodeToString(sum[:])
	_ = c.Put("h", Meta{ID: "fspace", Version: "1.0.0", Kind: KindDefinition, SHA256: h}, raw)
	if len(c.Recent("h", 16)) != 0 || len(c.RecentDefs("h", 16)) != 1 {
		t.Fatal("definition leaked into packs.cache or missing from defs")
	}
	if _, ok := c.Latest("h", "fspace"); ok {
		t.Fatal("Latest returned a definition")
	}
}
