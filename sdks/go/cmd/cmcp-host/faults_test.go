package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"time"
)

// policy for tests: the spec's rules with the clocks scaled down.
func (e *tenv) policy() fetchPolicy {
	p := fetchPolicy{Idle: 150 * time.Millisecond, Total: 3 * time.Second, Backoffs: []time.Duration{10 * time.Millisecond, 10 * time.Millisecond}, MaxRedirects: 2, CA: e.ca, AllowHTTP: e.r.Scheme == "http"}
	p.ExpectHost = strings.TrimPrefix(strings.TrimPrefix(e.url, "https://"), "http://")
	return p
}

func (e *tenv) fetch(pol fetchPolicy, ref PackRef) fetchResult {
	return pol.fetch(context.Background(), e.url+e.base+"/blob/"+ref.SHA256, ref.SHA256, ref.Size)
}

func stdRef(t *testing.T, e *tenv) PackRef {
	p, _ := e.index()
	for _, r := range p {
		if r.ID == "fspace-std" {
			return r
		}
	}
	t.Fatal("no fspace-std")
	return PackRef{}
}

func faultCases(t *testing.T) []struct {
	Name, Fault string
	ClientMust  []string `json:"client_must"`
} {
	b, err := os.ReadFile("../../../../conformance/faults.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Cases []struct {
			Name, Fault string
			ClientMust  []string `json:"client_must"`
		}
	}
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	return f.Cases
}

// Every case of conformance/faults.json is reproducible by a named mode, and every drop reason the
// reference checker reports maps to a case with the same client_must actions.
func TestEveryFaultsJSONCaseHasANamedMode(t *testing.T) {
	cases := faultCases(t)
	if len(cases) == 0 {
		t.Fatal("faults.json has no cases")
	}
	for _, c := range cases {
		f, err := parseFault(c.Name)
		if err != nil {
			t.Errorf("case %q has no preset: %v", c.Name, err)
			continue
		}
		if strings.ReplaceAll(f.Mode, "_", "-") != strings.ReplaceAll(c.Fault, "_", "-") {
			t.Errorf("case %q: preset mode %q but faults.json says fault %q", c.Name, f.Mode, c.Fault)
		}
		if _, err := parseFault(c.Fault); err != nil {
			t.Errorf("fault mode %q not accepted: %v", c.Fault, err)
		}
	}
	for reason, rc := range reasonCase {
		for _, c := range cases {
			if c.Name != rc.Case {
				continue
			}
			if strings.Join(c.ClientMust, ",") != strings.Join(rc.Must, ",") {
				t.Errorf("reason %s -> case %s: checker says %v, faults.json says %v", reason, c.Name, rc.Must, c.ClientMust)
			}
		}
	}
}

func TestFaultSlow(t *testing.T) {
	e := start(t, func(o *serveOpts) { o.Faults = []string{"slow:delay_ms=400,bps=100000"} })
	ref := stdRef(t, e)
	r := e.fetch(e.policy(), ref)
	if r.Outcome != "drop_download" || r.Reason != "timeout_idle" {
		t.Errorf("first byte after 400 ms with a 150 ms idle limit: %+v", r)
	}
	// throttled body: bytes arrive steadily, so idle never fires, but the total limit does
	e.ctl("PUT", "/faults?spec=slow:delay_ms=0,bps=20000")
	pol := e.policy()
	pol.Total = 400 * time.Millisecond
	r = e.fetch(pol, ref)
	if r.Reason != "timeout_total" {
		t.Errorf("throttled to 20 kB/s: %+v", r)
	}
	// and with generous limits it completes and verifies
	pol.Total = 10 * time.Second
	if r = e.fetch(pol, ref); r.Outcome != "ok" {
		t.Errorf("slow but within limits must succeed: %+v", r)
	}
}

func TestFaultTruncated(t *testing.T) {
	e := start(t, func(o *serveOpts) { o.Faults = []string{"truncated"} })
	r := e.fetch(e.policy(), stdRef(t, e))
	if r.Outcome != "drop_download" || r.Reason != "truncated" {
		t.Errorf("%+v", r)
	}
	// the wire evidence: Content-Length is the full size, the body is half
	conn, err := net.Dial("tcp", e.r.Addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n", e.blobPath(stdSHA))
	all, _ := io.ReadAll(conn)
	head, body, _ := strings.Cut(string(all), "\r\n\r\n")
	if !strings.Contains(head, fmt.Sprintf("Content-Length: %d", stdSize)) || int64(len(body)) != stdSize/2 {
		t.Errorf("want full Content-Length and half the body, got %d body bytes\n%s", len(body), head)
	}
	found := false
	for _, l := range e.logLines() {
		if l["aborted"] == true && hasNote(l, "fault truncated") {
			found = true
		}
	}
	if !found {
		t.Error("log should record the aborted truncated response")
	}
}

func TestFaultSizeMismatch(t *testing.T) {
	e := start(t, func(o *serveOpts) { o.Faults = []string{"size-mismatch:extra=100"} })
	ref := stdRef(t, e)
	r := e.fetch(e.policy(), ref)
	if r.Reason != "size_mismatch" {
		t.Errorf("%+v", r)
	}
	resp, body := e.do("GET", e.blobPath(stdSHA), nil)
	if int64(len(body)) != ref.Size+100 || resp.Header.Get("Content-Length") != fmt.Sprint(ref.Size+100) {
		t.Errorf("served %d bytes for announced %d", len(body), ref.Size)
	}
}

func TestFaultWrongHash(t *testing.T) {
	e := start(t, func(o *serveOpts) { o.Faults = []string{"wrong-hash"} })
	ref := stdRef(t, e)
	r := e.fetch(e.policy(), ref)
	if r.Reason != "hash_mismatch" || !strings.Contains(r.Detail, ref.SHA256) || !strings.Contains(r.Detail, "got") {
		t.Errorf("%+v", r)
	}
	resp, body := e.do("GET", e.blobPath(stdSHA), nil)
	if int64(len(body)) != ref.Size || sha256hex(body) == stdSHA || resp.Header.Get("ETag") != `"sha256-`+stdSHA+`"` {
		t.Errorf("must serve same-length different bytes under the announced ETag")
	}
}

func TestFaultWrongOriginAnnounceAndRedirect(t *testing.T) {
	e := start(t, func(o *serveOpts) { o.Faults = []string{"wrong-origin-announce"} })
	_, wb := e.do("GET", e.base+"/welcome.json", nil)
	var w struct {
		Assets map[string]string
		Packs  []PackRef
	}
	json.Unmarshal(wb, &w)
	if w.Assets["origin"] != "https://evil.example" || !strings.HasPrefix(w.Packs[0].URL, "https://evil.example/cmcp/v1/blob/") {
		t.Fatalf("welcome must announce the evil origin: %s", wb)
	}
	pol := e.policy()
	r := pol.fetch(context.Background(), w.Packs[0].URL, w.Packs[0].SHA256, w.Packs[0].Size)
	if r.Reason != "origin_refused" {
		t.Errorf("a client must refuse the foreign origin: %+v", r)
	}
	if n := countBlobRequests(e); n != 0 {
		t.Errorf("no fetch may be made, saw %d", n)
	}
	// announce only: blobs are still served normally from the real origin
	if resp, _ := e.do("GET", e.blobPath(stdSHA), nil); resp.StatusCode != 200 {
		t.Errorf("announce mode must not break blobs: %d", resp.StatusCode)
	}
	e.ctl("PUT", "/faults?spec=wrong-origin-redirect")
	resp, _ := e.do("GET", e.blobPath(stdSHA), nil)
	if resp.StatusCode != 302 || !strings.HasPrefix(resp.Header.Get("Location"), "https://evil.example/cmcp/v1/blob/"+stdSHA) {
		t.Errorf("redirect: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if r := e.fetch(e.policy(), stdRef(t, e)); r.Reason != "redirect_cross_origin" {
		t.Errorf("%+v", r)
	}
}

func countBlobRequests(e *tenv) int {
	n := 0
	for _, l := range e.logLines() {
		if l["route"] == "blob" {
			n++
		}
	}
	return n
}

func TestFaultSameOriginRedirectLimit(t *testing.T) {
	e := start(t, func(o *serveOpts) { o.Faults = []string{"redirect_same:hops=2"} })
	ref := stdRef(t, e)
	if r := e.fetch(e.policy(), ref); r.Outcome != "ok" {
		t.Errorf("2 same-origin redirects are allowed: %+v", r)
	}
	e.ctl("PUT", "/faults?spec=redirect_same:hops=3")
	if r := e.fetch(e.policy(), ref); r.Reason != "too_many_redirects" {
		t.Errorf("3 redirects exceed the limit: %+v", r)
	}
}

func TestFaultHTTP5xxAndRetries(t *testing.T) {
	e := start(t, func(o *serveOpts) { o.Faults = []string{"http-500"} })
	ref := stdRef(t, e)
	resp, _ := e.do("GET", e.blobPath(stdSHA), nil)
	if resp.StatusCode != 500 || resp.Header.Get("Retry-After") != "1" {
		t.Errorf("first answer: %d Retry-After %q", resp.StatusCode, resp.Header.Get("Retry-After"))
	}
	if resp, _ = e.do("GET", e.blobPath(stdSHA), nil); resp.StatusCode != 503 {
		t.Errorf("second answer must be 503, got %d", resp.StatusCode)
	}
	e.ctl("PUT", "/faults?spec=http-500") // reset the sequence
	e.ctl("DELETE", "/log")
	r := e.fetch(e.policy(), ref)
	if r.Reason != "http_5xx" || r.Attempts != 3 {
		t.Errorf("client gives up after 1+2 attempts: %+v", r)
	}
	var codes []int
	for _, l := range e.logLines() {
		if l["route"] == "blob" {
			codes = append(codes, int(l["status"].(float64)))
		}
	}
	if fmt.Sprint(codes) != "[500 503 503]" {
		t.Errorf("status sequence %v", codes)
	}
	e.ctl("PUT", "/faults?spec=http-500:recover=true")
	r = e.fetch(e.policy(), ref)
	if r.Outcome != "ok" || r.Attempts != 3 {
		t.Errorf("recovering server: %+v", r)
	}
}

func TestFaultNotFoundNoRetry(t *testing.T) {
	e := start(t, func(o *serveOpts) { o.Faults = []string{"not-found"} })
	r := e.fetch(e.policy(), stdRef(t, e))
	if r.Reason != "not_found" || r.Attempts != 1 {
		t.Errorf("%+v", r)
	}
}

func TestFaultExpiredURL(t *testing.T) {
	e := start(t, func(o *serveOpts) { o.Faults = []string{"expired-url"} })
	r := e.fetch(e.policy(), stdRef(t, e))
	if r.Reason != "forbidden" || r.Attempts != 1 {
		t.Errorf("%+v", r)
	}
}

func TestFaultTooLarge(t *testing.T) {
	e := start(t, func(o *serveOpts) { o.Faults = []string{"too-large"} })
	packs, sounds := e.index()
	var big, bigS *PackRef
	for i := range packs {
		if packs[i].ID == "fault-too-large" {
			big = &packs[i]
		}
	}
	for i := range sounds {
		if sounds[i].ID == "fault-too-large-sounds" {
			bigS = &sounds[i]
		}
	}
	if big == nil || bigS == nil {
		t.Fatalf("the too_large fault must announce its entries: %+v %+v", packs, sounds)
	}
	if big.Size != maxLayoutPack+1 {
		t.Errorf("layout announces %d, want %d", big.Size, maxLayoutPack+1)
	}
	e.ctl("DELETE", "/log")
	pol := e.policy()
	pol.MaxSize = maxLayoutPack
	if r := pol.fetch(context.Background(), e.url+e.base+"/blob/"+big.SHA256, big.SHA256, big.Size); r.Reason != "too_large" {
		t.Errorf("%+v", r)
	}
	if n := countBlobRequests(e); n != 0 {
		t.Errorf("a client refuses before downloading; the checker made %d requests", n)
	}
	// the bytes are really that big and really hash right (the fault is the announcement, not a lie)
	resp, body := e.do("GET", e.blobPath(big.SHA256), nil)
	if resp.StatusCode != 200 || int64(len(body)) != big.Size || sha256hex(body) != big.SHA256 {
		t.Errorf("synthetic blob inconsistent: %d %d", resp.StatusCode, len(body))
	}
	_, mb := e.do("GET", e.blobPath(bigS.SHA256), nil)
	var m struct {
		Files map[string]struct {
			SHA256 string
			Size   int64
		}
	}
	json.Unmarshal(mb, &m)
	f := m.Files["big.wav"]
	if f.Size != maxSoundFile+1 {
		t.Errorf("sound file announces %d", f.Size)
	}
	if r, _ := e.do("HEAD", e.blobPath(f.SHA256), nil); r.StatusCode != 200 || r.Header.Get("Content-Length") != fmt.Sprint(maxSoundFile+1) {
		t.Errorf("oversize sound blob: %d %s", r.StatusCode, r.Header.Get("Content-Length"))
	}
	// without the fault the synthetic blobs do not exist
	e.ctl("DELETE", "/faults")
	if r, _ := e.do("GET", e.blobPath(big.SHA256), nil); r.StatusCode != 404 {
		t.Errorf("synthetic blob must vanish with the fault: %d", r.StatusCode)
	}
	if nl, nt := expectedPacks(t); len(e.indexPacks()) != nl+nt {
		t.Errorf("index must be clean again: %d entries", len(e.indexPacks()))
	}
}

func TestFaultBadPackAndBadRecipe(t *testing.T) {
	e := start(t, func(o *serveOpts) { o.Faults = []string{"bad-pack-json", "bad-sound-recipe"} })
	sc, _ := loadSchemas(schemasDir)
	packs, sounds := e.index()
	check := func(ref PackRef, schema string) {
		r := e.fetch(e.policy(), ref)
		if r.Outcome != "ok" {
			t.Fatalf("%s: the hash is right, the fetch must succeed: %+v", ref.ID, r)
		}
		var doc any
		if err := json.Unmarshal(r.Data, &doc); err != nil {
			t.Fatalf("%s: must be JSON: %v", ref.ID, err)
		}
		if errs := sc.Validate(schema, doc); len(errs) == 0 {
			t.Errorf("%s must fail %s", ref.ID, schema)
		}
	}
	found := 0
	for _, p := range packs {
		if p.ID == "fault-bad-pack" {
			check(p, "layout-pack.json")
			found++
		}
	}
	for _, p := range sounds {
		if p.ID == "fault-bad-recipe" {
			check(p, "sound-pack.json")
			found++
			_, b := e.do("GET", e.blobPath(p.SHA256), nil)
			var m struct {
				Recipes map[string]struct {
					Duration float64
					Voices   []any
				}
			}
			json.Unmarshal(b, &m)
			if m.Recipes["huge"].Duration != 60 || len(m.Recipes["huge"].Voices) != 50 {
				t.Errorf("recipe must have 50 voices and 60 s: %+v", m.Recipes["huge"])
			}
		}
	}
	if found != 2 {
		t.Errorf("found %d of 2 synthetic entries", found)
	}
}

func TestFaultInvalidTLS(t *testing.T) {
	e := start(t, func(o *serveOpts) { o.Mode = "static"; o.Faults = []string{"invalid-tls"} })
	r := e.fetch(e.policy(), PackRef{SHA256: stdSHA, Size: stdSize})
	if r.Outcome != "drop_download" || r.Reason != "tls" {
		t.Errorf("%+v", r)
	}
	// the control endpoint is plain HTTP, so the test can switch the fault off and the real cert returns
	e.ctl("DELETE", "/faults")
	if r := e.fetch(e.policy(), PackRef{SHA256: stdSHA, Size: stdSize}); r.Outcome != "ok" {
		t.Errorf("real certificate: %+v", r)
	}
	// pinning: the pin of the real certificate passes, any other fails
	pol := e.policy()
	pol.CA = nil
	pol.PinCert = e.r.TLS.PinCert
	if r := e.fetch(pol, PackRef{SHA256: stdSHA, Size: stdSize}); r.Outcome != "ok" {
		t.Errorf("pinned: %+v", r)
	}
	pol.PinCert = strings.Repeat("0", 64)
	if r := e.fetch(pol, PackRef{SHA256: stdSHA, Size: stdSize}); r.Reason != "tls" {
		t.Errorf("wrong pin: %+v", r)
	}
}

func TestFaultMatchCountProb(t *testing.T) {
	e := start(t, func(o *serveOpts) {
		o.Faults = []string{"not-found:count=2@" + stdSHA[:8]}
	})
	var codes []int
	for i := 0; i < 4; i++ {
		r, _ := e.do("GET", e.blobPath(stdSHA), nil)
		codes = append(codes, r.StatusCode)
	}
	if fmt.Sprint(codes) != "[404 404 200 200]" {
		t.Errorf("count=2: %v", codes)
	}
	_, sounds := e.index()
	if r, _ := e.do("GET", e.blobPath(sounds[0].SHA256), nil); r.StatusCode != 200 {
		t.Errorf("match is per path: %d", r.StatusCode)
	}
	e.ctl("PUT", "/faults?spec=not-found:prob=0.5")
	n404 := 0
	for i := 0; i < 200; i++ {
		if r, _ := e.do("HEAD", e.blobPath(stdSHA), nil); r.StatusCode == 404 {
			n404++
		}
	}
	if n404 < 50 || n404 > 150 {
		t.Errorf("prob=0.5 gave %d/200", n404)
	}
	// same seed => same sequence
	seq := func() string {
		fs := newFaultSet(42)
		f, _ := parseFault("not-found:prob=0.5")
		fs.Add(f)
		var b strings.Builder
		for i := 0; i < 40; i++ {
			if fs.Plan("/x", stdSHA, "", "/cmcp/v1").NotFound != nil {
				b.WriteByte('1')
			} else {
				b.WriteByte('0')
			}
		}
		return b.String()
	}
	if seq() != seq() {
		t.Error("random faults must be reproducible with a seed")
	}
}

func TestControlEndpoint(t *testing.T) {
	e := start(t)
	if string(e.ctl("GET", "/faults")) != "[]\n" {
		t.Error("no faults to start with")
	}
	e.ctl("POST", "/faults?spec=slow:delay_ms=1&spec=wrong-hash")
	var fs []Fault
	json.Unmarshal(e.ctl("GET", "/faults"), &fs)
	if len(fs) != 2 || fs[0].Mode != "slow" || fs[1].Mode != "wrong_hash" {
		t.Errorf("%+v", fs)
	}
	e.ctl("DELETE", "/faults")
	var st map[string]any
	json.Unmarshal(e.ctl("POST", "/rescan"), &st)
	if st["blobs"].(float64) < 60 {
		t.Errorf("state %v", st["blobs"])
	}
	if !strings.Contains(string(e.ctl("GET", "/log?n=5")), "faults_cleared") {
		t.Error("control actions are logged")
	}
}

func TestRefusesNonLoopback(t *testing.T) {
	o := serveOpts{Config: Config{Root: sampleRoot, Base: "/cmcp/v1"}, Mode: "http", Listen: "0.0.0.0:0", Seed: 1}
	if _, err := startServe(context.Background(), o, io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "loopback") {
		t.Errorf("0.0.0.0 must be refused: %v", err)
	}
	o.Listen = ":0"
	if _, err := startServe(context.Background(), o, io.Discard, io.Discard); err == nil {
		t.Error(":0 must be refused")
	}
	o.Listen, o.Control = "127.0.0.1:0", "0.0.0.0:0"
	if _, err := startServe(context.Background(), o, io.Discard, io.Discard); err == nil {
		t.Error("non-loopback control must be refused")
	}
}

// ---- inline peer -----------------------------------------------------------------------------

type inlineConn struct {
	c    net.Conn
	msgs chan frame
}
type frame struct {
	name    string
	payload map[string]any
}

func dialInline(t *testing.T, addr string) *inlineConn {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	ic := &inlineConn{c: c, msgs: make(chan frame, 256)}
	go func() {
		readFrames(bufio.NewReader(c), 1<<20, func(name string, p []byte) {
			var m map[string]any
			json.Unmarshal(p, &m)
			ic.msgs <- frame{name, m}
		})
		close(ic.msgs)
	}()
	t.Cleanup(func() { c.Close() })
	return ic
}

func (ic *inlineConn) get(id, sha string) {
	ic.c.Write(encodeFrame("Cobra.Pack.Get", map[string]any{"id": id, "version": "1.0.0", "sha256": sha}))
}

// collect reads Pack.Data frames until quiet for `quiet`, or until all parts arrived.
func (ic *inlineConn) collect(quiet time.Duration) (parts map[int][]byte, total int, fail string) {
	parts = map[int][]byte{}
	for {
		select {
		case f, ok := <-ic.msgs:
			if !ok {
				return
			}
			switch f.name {
			case "Cobra.Pack.Data":
				raw, _ := base64.StdEncoding.DecodeString(f.payload["data"].(string))
				parts[int(f.payload["part"].(float64))] = raw
				total = int(f.payload["parts"].(float64))
				if len(parts) == total {
					return
				}
			case "Cobra.Pack.Fail":
				return nil, 0, f.payload["err"].(string)
			}
		case <-time.After(quiet):
			return
		}
	}
}

func TestInlinePeerHappyPath(t *testing.T) {
	e := start(t, func(o *serveOpts) { o.InlineListen = "127.0.0.1:0" })
	ic := dialInline(t, e.r.Inline)
	ic.get("fspace-std", stdSHA)
	parts, total, fail := ic.collect(2 * time.Second)
	if fail != "" || total != int((stdSize+12287)/12288) || len(parts) != total {
		t.Fatalf("total %d parts %d fail %q", total, len(parts), fail)
	}
	var all []byte
	for i := 1; i <= total; i++ {
		if i < total && len(parts[i]) != 12288 {
			t.Errorf("part %d is %d bytes; at most (and normally exactly) 12288", i, len(parts[i]))
		}
		all = append(all, parts[i]...)
	}
	if sha256hex(all) != stdSHA || int64(len(all)) != stdSize {
		t.Error("reassembled pack does not match")
	}
	// errors
	ic.get("nope", strings.Repeat("1", 64))
	if _, _, f := ic.collect(time.Second); f != "not_found" {
		t.Errorf("unknown: %q", f)
	}
	_, sounds := e.index()
	_ = sounds
	var wav string
	b, _ := os.ReadFile(sampleRoot + "/sounds/sound-pack.json")
	var m struct {
		Files map[string]struct {
			SHA256 string
			Size   int64
		}
	}
	json.Unmarshal(b, &m)
	for _, f := range m.Files {
		if f.Size > maxInlinePack {
			wav = f.SHA256
		}
	}
	ic.get("big", wav)
	if _, _, f := ic.collect(time.Second); f != "too_large" {
		t.Errorf("over 128 KiB: %q", f)
	}
	// indexes announce inline:true for packs <= 128 KiB only
	for _, p := range e.indexPacks() {
		small := p.Size <= maxInlinePack
		if small != (p.Inline != nil && *p.Inline) {
			t.Errorf("%s (%d bytes): inline flag must be set exactly for packs <= 128 KiB", p.ID, p.Size)
		}
	}
}

func TestInlineFaults(t *testing.T) {
	e := start(t, func(o *serveOpts) {
		o.InlineListen = "127.0.0.1:0"
		o.Faults = []string{"inline-missing-part:pace_ms=0"}
	})
	ic := dialInline(t, e.r.Inline)
	ic.get("fspace-std", stdSHA)
	parts, total, _ := ic.collect(400 * time.Millisecond)
	if _, has2 := parts[2]; has2 || len(parts) != total-1 || total < 3 {
		t.Errorf("part 2 of %d must be missing: have %d parts", total, len(parts))
	}
	if _, ok := parts[1]; !ok {
		t.Error("part 1 is sent")
	}
	if _, ok := parts[3]; !ok {
		t.Error("part 3 is sent")
	}
	ic.c.Write(encodeFrame("Cobra.Pack.Cancel", map[string]any{"id": "fspace-std", "sha256": stdSHA}))

	e.ctl("PUT", "/faults?spec=inline-hash-mismatch:pace_ms=0")
	ic2 := dialInline(t, e.r.Inline)
	ic2.get("fspace-std", stdSHA)
	parts, total, _ = ic2.collect(2 * time.Second)
	if len(parts) != total || total == 0 {
		t.Fatalf("all parts must arrive: %d/%d", len(parts), total)
	}
	var all []byte
	for i := 1; i <= total; i++ {
		all = append(all, parts[i]...)
	}
	if int64(len(all)) != stdSize || sha256hex(all) == stdSHA {
		t.Errorf("reassembled bytes must differ in content but not size (len %d)", len(all))
	}
}

func TestInlineBusy(t *testing.T) {
	e := start(t, func(o *serveOpts) { o.InlineListen = "127.0.0.1:0" })
	ic := dialInline(t, e.r.Inline)
	ic.get("fspace-std", stdSHA)
	time.Sleep(60 * time.Millisecond)
	ic.get("fspace-std", stdSHA)
	deadline := time.After(2 * time.Second)
	for {
		select {
		case f := <-ic.msgs:
			if f.name == "Cobra.Pack.Fail" && f.payload["err"] == "busy" {
				return
			}
		case <-deadline:
			t.Fatal("second concurrent transfer must get busy")
		}
	}
}

func TestEncodeDecodeFrame(t *testing.T) {
	fr := encodeFrame("Cobra.Pack.Data", map[string]any{"a": "b"})
	if fr[0] != iac || fr[1] != sb || fr[2] != gmcp || fr[len(fr)-2] != iac || fr[len(fr)-1] != se {
		t.Fatalf("framing %x", fr)
	}
	var gotName, gotPayload string
	readFrames(strings.NewReader(string(fr)), 1<<20, func(n string, p []byte) { gotName, gotPayload = n, string(p) })
	if gotName != "Cobra.Pack.Data" || gotPayload != `{"a":"b"}` {
		t.Errorf("%q %q", gotName, gotPayload)
	}
	// IAC doubling
	fr = []byte{iac, sb, gmcp}
	fr = append(fr, []byte("X.Y ")...)
	fr = append(fr, iac, iac, iac, se)
	var p []byte
	readFrames(strings.NewReader(string(fr)), 100, func(n string, pp []byte) { p = pp })
	if len(p) != 1 || p[0] != 0xff {
		t.Errorf("doubling: %x", p)
	}
}

var _ = sha256.Sum256
var _ = hex.EncodeToString

// conformance/faults.json http-origin-refused: Welcome announces a plain http:// non-loopback origin.
func TestFaultHTTPOriginRefused(t *testing.T) {
	e := start(t, func(o *serveOpts) { o.Faults = []string{"http-origin-refused"} })
	_, wb := e.do("GET", e.base+"/welcome.json", nil)
	var w struct {
		Assets map[string]string
		Packs  []PackRef
	}
	json.Unmarshal(wb, &w)
	if w.Assets["origin"] != "http://assets.example" || !strings.HasPrefix(w.Packs[0].URL, "http://assets.example/cmcp/v1/blob/") {
		t.Fatalf("welcome: %s", wb)
	}
	// the host itself is a plain-http loopback origin; a client refuses the announced one even with the dev flag
	pol := e.policy()
	for _, allow := range []bool{false, true} {
		pol.AllowHTTP = allow
		r := pol.fetch(context.Background(), w.Packs[0].URL, w.Packs[0].SHA256, w.Packs[0].Size)
		if r.Reason != "http_refused" {
			t.Errorf("allow-http=%v: %+v", allow, r)
		}
	}
	if n := countBlobRequests(e); n != 0 {
		t.Errorf("no fetch may be made, saw %d", n)
	}
	// origin=self announces the real loopback origin (for the loopback-with-flag vectors)
	e.ctl("PUT", "/faults?spec=http-origin-refused:origin=self")
	_, wb = e.do("GET", e.base+"/welcome.json", nil)
	json.Unmarshal(wb, &w)
	if w.Assets["origin"] != e.url {
		t.Errorf("self origin %q want %q", w.Assets["origin"], e.url)
	}
	pol.AllowHTTP = true
	if r := pol.fetch(context.Background(), w.Packs[0].URL, w.Packs[0].SHA256, w.Packs[0].Size); r.Outcome != "ok" {
		t.Errorf("loopback http with the dev flag: %+v", r)
	}
	pol.AllowHTTP = false
	if r := pol.fetch(context.Background(), w.Packs[0].URL, w.Packs[0].SHA256, w.Packs[0].Size); r.Reason != "http_refused" {
		t.Errorf("loopback http without the flag: %+v", r)
	}
}
