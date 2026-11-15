package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// This file is NOT the client fetcher (workstream L's `fetch`). It is a small reference checker that
// performs the requests of spec 8.4 with the client rules of 8.4 (origin, redirects, limits, retries, hash)
// and prints what a conforming client must see, so the server end can be proven (and each fault observed).

type fetchPolicy struct {
	ExpectHost   string // host[:port] the player connected to
	Idle, Total  time.Duration
	Backoffs     []time.Duration // retry delays on 5xx (spec: 2 s, 8 s)
	MaxRedirects int
	MaxSize      int64 // per-kind cap; 0 = none
	AllowHTTP    bool  // dev only, loopback
	CA           *x509.CertPool
	PinCert      string // hex sha256 of the server certificate DER (pin mode)
}

type fetchResult struct {
	Outcome  string // ok | drop_download
	Reason   string // timeout_idle timeout_total truncated size_mismatch hash_mismatch origin_refused redirect_cross_origin too_many_redirects forbidden http_5xx not_found too_large tls http_status error
	Status   int
	Attempts int
	Detail   string
	Data     []byte
	Header   http.Header
}

// reasonCase maps a drop reason to the conformance case (conformance/faults.json) a client is judged by.
var reasonCase = map[string]struct {
	Case string
	Must []string
}{
	"timeout_idle":          {"slow", []string{"drop_download", "keep_cached", "keep_playing", "fallback_builtin"}},
	"timeout_total":         {"slow", []string{"drop_download", "keep_cached", "keep_playing", "fallback_builtin"}},
	"truncated":             {"truncated", []string{"drop_download", "keep_cached", "keep_playing"}},
	"size_mismatch":         {"size-mismatch", []string{"drop_download", "keep_cached", "keep_playing"}},
	"hash_mismatch":         {"wrong-hash", []string{"drop_download", "keep_cached", "keep_playing", "no_consent_prompt"}},
	"http_refused":          {"http-origin-refused", []string{"drop_download", "keep_playing", "fallback_builtin"}},
	"origin_refused":        {"wrong-origin-announce", []string{"drop_download", "keep_playing", "fallback_builtin"}},
	"redirect_cross_origin": {"wrong-origin-redirect", []string{"drop_download", "keep_cached", "keep_playing"}},
	"too_many_redirects":    {"(redirect rule 8.4.2)", []string{"drop_download", "keep_cached", "keep_playing"}},
	"forbidden":             {"expired-url", []string{"drop_download", "keep_cached", "keep_playing", "log_only"}},
	"http_5xx":              {"http-500", []string{"drop_download", "keep_cached", "keep_playing"}},
	"not_found":             {"not-found", []string{"drop_download", "keep_cached", "keep_playing"}},
	"too_large":             {"too-large", []string{"drop_download", "keep_cached", "keep_playing"}},
	"tls":                   {"invalid-tls", []string{"drop_download", "keep_playing", "fallback_builtin"}},
	"schema":                {"bad-pack-json", []string{"drop_download", "keep_cached", "keep_playing", "no_consent_prompt"}},
}

type redirectErr struct{ reason, detail string }

func (e *redirectErr) Error() string { return e.reason + ": " + e.detail }

func (p fetchPolicy) client() *http.Client {
	cfg := &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: p.CA}
	if p.PinCert != "" {
		cfg.InsecureSkipVerify = true
		cfg.VerifyPeerCertificate = func(raw [][]byte, _ [][]*x509.Certificate) error {
			if len(raw) == 0 {
				return errors.New("no certificate")
			}
			h := sha256.Sum256(raw[0])
			if hex.EncodeToString(h[:]) != strings.ToLower(p.PinCert) {
				return errors.New("pin mismatch: server certificate is not the pinned one")
			}
			return nil
		}
	}
	tr := &http.Transport{TLSClientConfig: cfg, DisableKeepAlives: true, ForceAttemptHTTP2: true}
	return &http.Client{Transport: tr, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Host != p.ExpectHost || (req.URL.Scheme != "https" && !p.AllowHTTP) {
			return &redirectErr{"redirect_cross_origin", req.URL.String()}
		}
		if len(via) > p.MaxRedirects {
			return &redirectErr{"too_many_redirects", fmt.Sprintf("more than %d redirects", p.MaxRedirects)}
		}
		return nil
	}}
}

type idleReader struct {
	r     io.Reader
	timer *time.Timer
	idle  time.Duration
}

func (i *idleReader) Read(b []byte) (int, error) {
	n, err := i.r.Read(b)
	if n > 0 {
		i.timer.Reset(i.idle)
	}
	return n, err
}

func (p fetchPolicy) fetch(ctx context.Context, rawurl, wantSHA string, size int64) fetchResult {
	u, err := url.Parse(rawurl)
	if err == nil && u.Scheme == "http" && !(p.AllowHTTP && isLoopbackHost(u.Hostname())) {
		return fetchResult{Outcome: "drop_download", Reason: "http_refused", Detail: "plain http:// is refused for " + u.Hostname()}
	}
	if err != nil || (u.Scheme != "https" && !(p.AllowHTTP && u.Scheme == "http")) || u.Host != p.ExpectHost {
		return fetchResult{Outcome: "drop_download", Reason: "origin_refused", Detail: rawurl}
	}
	if p.MaxSize > 0 && size > p.MaxSize {
		return fetchResult{Outcome: "drop_download", Reason: "too_large", Detail: fmt.Sprintf("announced %d > cap %d: refused before downloading", size, p.MaxSize)}
	}
	var res fetchResult
	for attempt := 0; ; attempt++ {
		res = p.once(ctx, rawurl, wantSHA, size)
		res.Attempts = attempt + 1
		if res.Reason != "http_5xx" || attempt >= len(p.Backoffs) {
			return res
		}
		select {
		case <-time.After(p.Backoffs[attempt]):
		case <-ctx.Done():
			return res
		}
	}
}

func (p fetchPolicy) once(parent context.Context, rawurl, wantSHA string, size int64) fetchResult {
	drop := func(reason, f string, a ...any) fetchResult {
		return fetchResult{Outcome: "drop_download", Reason: reason, Detail: fmt.Sprintf(f, a...)}
	}
	total, cancelTotal := context.WithTimeout(parent, p.Total)
	defer cancelTotal()
	ctx, cancel := context.WithCancel(total)
	defer cancel()
	timer := time.AfterFunc(p.Idle, cancel)
	defer timer.Stop()
	req, _ := http.NewRequestWithContext(ctx, "GET", rawurl, nil)
	resp, err := p.client().Do(req)
	classify := func(err error) fetchResult {
		var re *redirectErr
		var cv *tls.CertificateVerificationError
		var ua x509.UnknownAuthorityError
		switch {
		case errors.As(err, &re):
			return drop(re.reason, "%s", re.detail)
		case total.Err() != nil:
			return drop("timeout_total", "total time limit exceeded")
		case ctx.Err() != nil:
			return drop("timeout_idle", "no byte received for %v", p.Idle)
		case errors.As(err, &cv), errors.As(err, &ua), strings.Contains(err.Error(), "pin mismatch"), strings.Contains(err.Error(), "tls:"), strings.Contains(err.Error(), "x509:"):
			return drop("tls", "%v", err)
		case errors.Is(err, io.ErrUnexpectedEOF), strings.Contains(err.Error(), "unexpected EOF"), strings.Contains(err.Error(), "stream error"), strings.Contains(err.Error(), "connection reset"):
			return drop("truncated", "%v", err)
		}
		return drop("error", "%v", err)
	}
	if err != nil {
		return classify(err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == 404:
		return fetchResult{Outcome: "drop_download", Reason: "not_found", Status: 404, Detail: "404: not retried"}
	case resp.StatusCode == 403:
		return fetchResult{Outcome: "drop_download", Reason: "forbidden", Status: 403, Detail: "403 (expired or bad signature)"}
	case resp.StatusCode >= 500:
		return fetchResult{Outcome: "drop_download", Reason: "http_5xx", Status: resp.StatusCode, Detail: fmt.Sprintf("%d, Retry-After %q", resp.StatusCode, resp.Header.Get("Retry-After"))}
	case resp.StatusCode != 200:
		return fetchResult{Outcome: "drop_download", Reason: "http_status", Status: resp.StatusCode, Detail: resp.Status}
	}
	timer.Reset(p.Idle)
	limit := p.MaxSize + 1
	if size > 0 {
		limit = size + 1
	}
	data, err := io.ReadAll(io.LimitReader(&idleReader{r: resp.Body, timer: timer, idle: p.Idle}, limit))
	if err != nil {
		return classify(err)
	}
	if size > 0 && int64(len(data)) > size {
		return fetchResult{Outcome: "drop_download", Reason: "size_mismatch", Status: 200, Detail: fmt.Sprintf("more than the announced %d bytes (stopped at %d)", size, len(data))}
	}
	if size > 0 && int64(len(data)) < size {
		return fetchResult{Outcome: "drop_download", Reason: "truncated", Status: 200, Detail: fmt.Sprintf("%d of %d bytes", len(data), size)}
	}
	if got := sha256hex(data); got != wantSHA {
		return fetchResult{Outcome: "drop_download", Reason: "hash_mismatch", Status: 200, Detail: fmt.Sprintf("url %s expected %s got %s", rawurl, wantSHA, got)}
	}
	return fetchResult{Outcome: "ok", Status: 200, Data: data, Header: resp.Header}
}

// ---- the command -----------------------------------------------------------------------------

type vcOut struct {
	fails, drops, passes int
	asJSON               bool
	w                    io.Writer
}

func (o *vcOut) check(name string, ok bool, f string, a ...any) {
	st := "PASS"
	if ok {
		o.passes++
	} else {
		st = "FAIL"
		o.fails++
	}
	o.line(map[string]any{"result": st, "check": name, "detail": fmt.Sprintf(f, a...)})
}

func (o *vcOut) line(m map[string]any) {
	if o.asJSON {
		b, _ := json.Marshal(m)
		fmt.Fprintln(o.w, string(b))
		return
	}
	if t, ok := m["text"]; ok {
		fmt.Fprintf(o.w, "%v\n", t)
		return
	}
	if r, ok := m["result"]; ok {
		fmt.Fprintf(o.w, "%-5s %-44s %v\n", r, m["check"], m["detail"])
		return
	}
}

func parseDurs(s string) []time.Duration {
	var out []time.Duration
	for _, p := range strings.Split(s, ",") {
		if d, err := time.ParseDuration(strings.TrimSpace(p)); err == nil {
			out = append(out, d)
		}
	}
	return out
}

func cmdVerifyClient(args []string, w io.Writer) error {
	fs := flag.NewFlagSet("verify-client", flag.ContinueOnError)
	origin := fs.String("origin", "https://127.0.0.1:4443", "origin O the player connected to")
	base := fs.String("base", "/cmcp/v1", "base path B")
	ca := fs.String("ca", "", "PEM file to trust (the CA that cmcp-host prints)")
	pin := fs.String("pin", "", "pin the server certificate by SHA-256 of its DER (hex) instead of a CA")
	idle := fs.Duration("idle", 10*time.Second, "no-byte timeout (spec: 10 s)")
	total := fs.Duration("total", 60*time.Second, "total time for a pack (spec: 60 s; sound files get 2x)")
	backoffs := fs.String("backoffs", "2s,8s", "retry delays on 5xx (spec: 2 s then 8 s)")
	schemas := fs.String("schemas", "", "schemas directory (default: found automatically)")
	asJSON := fs.Bool("json", false, "one JSON object per line")
	allowHTTP := fs.Bool("allow-http", false, "dev only: accept an http:// loopback origin")
	expectDrop := fs.Bool("expect-drop", false, "dropped downloads are expected (fault testing): do not fail on them")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ou, err := url.Parse(*origin)
	if err != nil || ou.Host == "" {
		return fmt.Errorf("bad -origin")
	}
	pol := fetchPolicy{ExpectHost: ou.Host, Idle: *idle, Total: *total, Backoffs: parseDurs(*backoffs), MaxRedirects: 2, AllowHTTP: *allowHTTP, PinCert: *pin}
	if *ca != "" {
		pem, err := os.ReadFile(*ca)
		if err != nil {
			return err
		}
		pol.CA = x509.NewCertPool()
		if !pol.CA.AppendCertsFromPEM(pem) {
			return fmt.Errorf("%s has no certificate", *ca)
		}
	}
	var sc *schemaSet
	if d := findSchemasDir(*schemas); d != "" {
		sc, _ = loadSchemas(d)
	}
	o := &vcOut{asJSON: *asJSON, w: w}
	B := normBase(*base)
	cli := pol.client()
	cli.CheckRedirect = nil
	ctx := context.Background()
	get := func(method, u string, hdr map[string]string) (*http.Response, []byte, error) {
		req, _ := http.NewRequestWithContext(ctx, method, u, nil)
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		resp, err := cli.Do(req)
		if err != nil {
			return nil, nil, err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		return resp, b, err
	}
	// index
	iu := *origin + B + "/index.json"
	resp, body, err := get("GET", iu, nil)
	if err != nil {
		o.check("index.json reachable", false, "%v", err)
		return fmt.Errorf("cannot reach %s", iu)
	}
	o.check("index.json status", resp.StatusCode == 200, "%d", resp.StatusCode)
	o.check("index.json headers", resp.Header.Get("Cache-Control") == "no-cache" && resp.Header.Get("ETag") != "" && resp.Header.Get("Content-Type") == ctJSON,
		"Cache-Control=%q ETag=%q Content-Type=%q", resp.Header.Get("Cache-Control"), resp.Header.Get("ETag"), resp.Header.Get("Content-Type"))
	if r2, _, err := get("GET", iu, map[string]string{"If-None-Match": resp.Header.Get("ETag")}); err == nil {
		o.check("index.json If-None-Match -> 304", r2.StatusCode == 304, "%d", r2.StatusCode)
	}
	var idx struct {
		Packs  []PackRef `json:"packs"`
		Sounds []PackRef `json:"sounds"`
	}
	var idxAny any
	if json.Unmarshal(body, &idx) != nil || json.Unmarshal(body, &idxAny) != nil {
		o.check("index.json parses", false, "not JSON")
		return fmt.Errorf("bad index")
	}
	if sc != nil {
		errs := sc.Validate("cmcp-index.json", idxAny)
		o.check("index.json schema", len(errs) == 0, "%s", strings.Join(errs, "; "))
	}
	extras := 0
	fetchOne := func(r PackRef, d time.Duration, wantSchema string) []byte {
		bu := *origin + B + "/blob/" + r.SHA256
		if r.URL != "" && r.URL != bu {
			o.check("entry url == O B/blob/<sha256>", false, "%s announces %s", r.ID, r.URL)
		}
		pp := pol
		pp.Total = d
		pp.MaxSize = maxSoundFile
		switch r.Kind {
		case kindLayout:
			pp.MaxSize = maxLayoutPack
		case kindTheme:
			pp.MaxSize = maxThemeCombined
		case "theme-gpu":
			pp.MaxSize = maxThemeGPU
		case "theme-cell":
			pp.MaxSize = maxThemeCell
		}
		fr := pp.fetch(ctx, bu, r.SHA256, r.Size)
		if fr.Outcome != "ok" {
			o.drops++
			rc := reasonCase[fr.Reason]
			o.line(map[string]any{"result": "DROP", "check": r.ID + " " + short(r.SHA256), "reason": fr.Reason, "attempts": fr.Attempts,
				"detail": fr.Detail, "case": rc.Case, "client_must": rc.Must,
				"text": fmt.Sprintf("DROP  %-44s %s: %s (attempts %d) -> conformance case %q: client must %v", r.ID+" "+short(r.SHA256), fr.Reason, fr.Detail, fr.Attempts, rc.Case, rc.Must)})
			return nil
		}
		h := fr.Header
		wantCT := ctJSON
		if wantSchema == "" {
			wantCT = ""
		}
		o.check(r.ID+" "+short(r.SHA256)+" GET", true, "200, %d bytes, sha256 verified, attempts %d", len(fr.Data), fr.Attempts)
		o.check("  headers", h.Get("ETag") == `"sha256-`+r.SHA256+`"` && h.Get("Cache-Control") == immutableCache && h.Get("Content-Length") == fmt.Sprint(r.Size) && (wantCT == "" || h.Get("Content-Type") == wantCT),
			"ETag=%s Cache-Control=%q Content-Type=%s Content-Length=%s", h.Get("ETag"), h.Get("Cache-Control"), h.Get("Content-Type"), h.Get("Content-Length"))
		if extras < 6 || wantSchema != "" {
			extras++
			if hr, hb, err := get("HEAD", bu, nil); err == nil {
				o.check("  HEAD", hr.StatusCode == 200 && len(hb) == 0 && hr.Header.Get("ETag") == h.Get("ETag") && hr.Header.Get("Content-Length") == h.Get("Content-Length"), "%d, body %d bytes", hr.StatusCode, len(hb))
			}
			if cr, _, err := get("GET", bu, map[string]string{"If-None-Match": h.Get("ETag")}); err == nil {
				o.check("  If-None-Match -> 304", cr.StatusCode == 304 && cr.Header.Get("ETag") == h.Get("ETag"), "%d", cr.StatusCode)
			}
			if r.Size > 16 {
				rr, rb, err := get("GET", bu, map[string]string{"Range": "bytes=0-15"})
				if err == nil {
					o.check("  Range bytes=0-15 -> 206", rr.StatusCode == 206 && string(rb) == string(fr.Data[:16]) && rr.Header.Get("Content-Range") == fmt.Sprintf("bytes 0-15/%d", r.Size),
						"%d Content-Range=%q %d bytes", rr.StatusCode, rr.Header.Get("Content-Range"), len(rb))
				}
				rr, _, err = get("GET", bu, map[string]string{"Range": fmt.Sprintf("bytes=%d-", r.Size+10)})
				if err == nil {
					o.check("  Range past end -> 416", rr.StatusCode == 416, "%d", rr.StatusCode)
				}
			}
		}
		if wantSchema != "" && sc != nil {
			var doc any
			if json.Unmarshal(fr.Data, &doc) != nil {
				o.check("  parse", false, "not JSON")
			} else {
				errs := sc.Validate(wantSchema, doc)
				o.check("  validate "+wantSchema, len(errs) == 0, "%s", strings.Join(errs, "; "))
			}
		}
		return fr.Data
	}
	for _, r := range idx.Packs {
		if r.Kind != kindTheme {
			fetchOne(r, *total, "layout-pack.json")
			continue
		}
		// a theme: the combined file if announced, and each rendition on its own (a client fetches only its class)
		if r.SHA256 != "" {
			fetchOne(r, *total, "theme-pack.json")
		}
		for class, rd := range r.Renditions {
			fetchOne(PackRef{ID: r.ID + "." + class, Kind: "theme-" + class, SHA256: rd.SHA256, Size: rd.Size, URL: rd.URL}, *total, "theme-pack.json")
		}
	}
	for _, r := range idx.Sounds {
		data := fetchOne(r, *total, "sound-pack.json")
		if data == nil {
			continue
		}
		var m struct {
			Files map[string]struct {
				SHA256 string `json:"sha256"`
				Size   int64  `json:"size"`
			} `json:"files"`
		}
		json.Unmarshal(data, &m)
		for name, f := range m.Files {
			fetchOne(PackRef{ID: r.ID + "/" + name, Kind: kindSounds, SHA256: f.SHA256, Size: f.Size}, *total*2, "")
		}
	}
	o.line(map[string]any{"text": fmt.Sprintf("\nsummary: %d passed, %d failed, %d downloads dropped", o.passes, o.fails, o.drops), "summary": true, "passed": o.passes, "failed": o.fails, "dropped": o.drops})
	if o.fails > 0 || (o.drops > 0 && !*expectDrop) {
		return fmt.Errorf("verify-client: %d failed, %d dropped", o.fails, o.drops)
	}
	return nil
}

func isLoopbackHost(h string) bool {
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}
