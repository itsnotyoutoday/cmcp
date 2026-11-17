package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Config struct {
	Root         string
	Base         string
	Origin       string // "" = derive from the request
	Game         string
	ServeInvalid bool
	Inline       bool // mark packs <= 128 KiB inline:true (an inline peer is running)
	Dynamic      bool
	SignKey      []byte
	SignTTL      time.Duration
	RequireSign  bool
	Entitle      *entitlementFile
	Overlays     *overlayFile
	SchemasDir   string
}

type Server struct {
	cfg     Config
	schemas *schemaSet
	faults  *FaultSet
	log     *logger
	cur     atomic.Pointer[Store]
	gen     atomic.Int64
	scanMu  sync.Mutex

	mu        sync.Mutex
	assembled map[string]*Blob
}

func newServer(cfg Config, faults *FaultSet, lg *logger) (*Server, error) {
	if err := validBase(normBaseOrSlash(cfg.Base)); err != nil {
		return nil, err
	}
	if cfg.SignTTL == 0 {
		cfg.SignTTL = 5 * time.Minute
	}
	s := &Server{cfg: cfg, faults: faults, log: lg, assembled: map[string]*Blob{}}
	if d := findSchemasDir(cfg.SchemasDir); d != "" {
		sc, err := loadSchemas(d)
		if err != nil {
			return nil, err
		}
		s.schemas = sc
	}
	if err := s.rescan(); err != nil {
		return nil, err
	}
	return s, nil
}

func normBaseOrSlash(b string) string {
	if b == "" {
		return "/"
	}
	return b
}

func (s *Server) store() *Store { return s.cur.Load() }

func (s *Server) rescan() error {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	st, err := scan(scanOpts{Root: s.cfg.Root, Schemas: s.schemas, ServeInvalid: s.cfg.ServeInvalid})
	if err != nil {
		return err
	}
	st.Gen = s.gen.Add(1)
	s.cur.Store(st)
	return nil
}

// watch polls the tree every interval and rescans on change (stdlib has no file notifications).
func (s *Server) watch(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if treeSig(s.store().RootReal) != s.store().TreeSig {
				if err := s.rescan(); err != nil {
					s.log.event("rescan_failed", map[string]any{"err": err.Error()})
				} else {
					st := s.store()
					s.log.event("rescanned", map[string]any{"gen": st.Gen, "blobs": len(st.Blobs), "packs": len(st.Packs), "sounds": len(st.Sounds)})
				}
			}
		}
	}
}

func (s *Server) lookup(sha string) *Blob {
	if b := s.store().Lookup(sha, s.cfg.ServeInvalid, s.faults.Active); b != nil {
		return b
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.assembled[sha]
}

func readBlob(b *Blob) ([]byte, error) {
	if b.Data != nil {
		return b.Data, nil
	}
	data, err := os.ReadFile(b.Abs)
	if err != nil {
		return nil, err
	}
	if sha256hex(data) != b.SHA {
		return nil, fmt.Errorf("%s changed on disk", b.Rel)
	}
	return data, nil
}

// ---- logging ---------------------------------------------------------------------------------

type reqInfo struct {
	TS        string   `json:"ts"`
	Method    string   `json:"method"`
	Path      string   `json:"path"`
	Query     string   `json:"query,omitempty"`
	Status    int      `json:"status"`
	Bytes     int64    `json:"bytes"`
	MS        float64  `json:"ms"`
	Remote    string   `json:"remote,omitempty"`
	Route     string   `json:"route,omitempty"`
	SHA       string   `json:"sha256,omitempty"`
	Range     string   `json:"range,omitempty"`
	INM       string   `json:"if_none_match,omitempty"`
	Faults    []string `json:"faults,omitempty"`
	Decisions []string `json:"decisions,omitempty"`
	Aborted   bool     `json:"aborted,omitempty"`
	Proto     string   `json:"proto,omitempty"`
	start     time.Time
}

func (ri *reqInfo) note(s string) { ri.Decisions = append(ri.Decisions, s) }

type respWriter struct {
	http.ResponseWriter
	ri    *reqInfo
	wrote bool
}

func (w *respWriter) WriteHeader(c int) {
	if !w.wrote {
		w.wrote = true
		w.ri.Status = c
	}
	w.ResponseWriter.WriteHeader(c)
}

func (w *respWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(200)
	}
	n, err := w.ResponseWriter.Write(b)
	w.ri.Bytes += int64(n)
	return n, err
}

func (w *respWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *respWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

type logger struct {
	mu   sync.Mutex
	w    io.Writer
	ring [][]byte
}

func newLogger(w io.Writer) *logger { return &logger{w: w} }

func (l *logger) line(b []byte) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.w != nil {
		l.w.Write(append(append([]byte{}, b...), '\n'))
	}
	l.ring = append(l.ring, b)
	if len(l.ring) > 1000 {
		l.ring = l.ring[len(l.ring)-1000:]
	}
}

func (l *logger) event(name string, kv map[string]any) {
	m := map[string]any{"ts": time.Now().UTC().Format(time.RFC3339Nano), "event": name}
	for k, v := range kv {
		m[k] = v
	}
	b, _ := json.Marshal(m)
	l.line(b)
}

func (l *logger) recent(n int) [][]byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	if n <= 0 || n > len(l.ring) {
		n = len(l.ring)
	}
	return append([][]byte{}, l.ring[len(l.ring)-n:]...)
}

func (l *logger) clear() { l.mu.Lock(); l.ring = nil; l.mu.Unlock() }

// ---- request handling ------------------------------------------------------------------------

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ri := &reqInfo{start: time.Now(), TS: time.Now().UTC().Format(time.RFC3339Nano), Method: r.Method, Path: r.URL.Path,
		Query: scrubQuery(r.URL.RawQuery), Remote: r.RemoteAddr, Range: r.Header.Get("Range"), INM: r.Header.Get("If-None-Match"), Proto: r.Proto}
	rw := &respWriter{ResponseWriter: w, ri: ri}
	defer func() {
		rec := recover()
		if rec != nil {
			ri.Aborted = true
		}
		if ri.Status == 0 {
			ri.Status = 200
		}
		ri.MS = float64(time.Since(ri.start).Microseconds()) / 1000
		b, _ := json.Marshal(ri)
		s.log.line(b)
		if rec != nil {
			panic(rec)
		}
	}()
	rw.Header().Set("Server", "cmcp-host")
	rw.Header().Set("X-Content-Type-Options", "nosniff")
	s.dispatch(rw, r, ri)
}

// scrubQuery keeps the log useful without leaking signatures.
func scrubQuery(q string) string {
	if q == "" {
		return ""
	}
	v, err := url.ParseQuery(q)
	if err != nil {
		return "(unparsable)"
	}
	if v.Get("sig") != "" {
		v.Set("sig", "…")
	}
	return v.Encode()
}

func (s *Server) origin(r *http.Request) string {
	if f, ok := s.faults.First(mHTTPOrigin); ok {
		// origin=self announces this host's own plain-http origin (for the developer-flag vectors)
		if o := f.str("origin", "http://assets.example"); o != "self" {
			return strings.TrimSuffix(o, "/")
		}
		return "http://" + r.Host
	}
	if f, ok := s.faults.First(mWrongOrigin); ok {
		if h := f.str("how", "both"); h == "announce" || h == "both" {
			return strings.TrimSuffix(f.str("origin", "https://evil.example"), "/")
		}
	}
	if s.cfg.Origin != "" {
		return strings.TrimSuffix(s.cfg.Origin, "/")
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func (s *Server) dispatch(w *respWriter, r *http.Request, ri *reqInfo) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		s.errJSON(w, ri, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	rt, ok := parseRoute(s.cfg.Base, r.URL.Path)
	if !ok {
		ri.note("not_a_route")
		s.errJSON(w, ri, http.StatusNotFound, "not_found")
		return
	}
	ri.Route, ri.SHA = rt.Kind, rt.SHA
	switch rt.Kind {
	case rBlob:
		s.handleBlob(w, r, ri, rt)
	case rIndex, rWelcome:
		s.handleDoc(w, r, ri, rt)
	case rEntitlements, rSign, rAssemble:
		if !s.cfg.Dynamic {
			ri.note("dynamic_disabled")
			s.errJSON(w, ri, http.StatusNotFound, "not_found")
			return
		}
		origin := s.origin(r)
		switch rt.Kind {
		case rEntitlements:
			s.handleEntitlements(w, r, ri, origin)
		case rSign:
			s.handleSign(w, r, ri, rt, origin)
		default:
			s.handleAssemble(w, r, ri, origin)
		}
	}
}

func (s *Server) view(r *http.Request) indexView {
	return indexView{Origin: s.origin(r), Base: s.cfg.Base, Game: s.cfg.Game, Inline: s.cfg.Inline, Active: s.faults.Active}
}

func (s *Server) handleDoc(w *respWriter, r *http.Request, ri *reqInfo, rt route) {
	st := s.store()
	var body []byte
	if rt.Kind == rIndex {
		body = st.IndexJSON(s.view(r))
	} else {
		body = st.WelcomeJSON(s.view(r))
	}
	h := w.Header()
	h.Set("Content-Type", ctJSON)
	h.Set("ETag", `"sha256-`+sha256hex(body)+`"`)
	h.Set("Cache-Control", "no-cache")
	ri.note("generated " + rt.Kind)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
}

func (s *Server) handleBlob(w *respWriter, r *http.Request, ri *reqInfo, rt route) {
	if code, why := s.checkSig(r, rt.SHA); code != 0 {
		ri.note("signature:" + why)
		s.errJSON(w, ri, code, why)
		return
	}
	origin := s.origin(r)
	plan := s.faults.Plan(r.URL.Path, rt.SHA, origin, s.cfg.Base)
	ri.Faults = plan.Applied
	switch {
	case plan.NotFound != nil:
		ri.note("fault http_404")
		s.errJSON(w, ri, 404, "not_found")
		return
	case plan.Fail5xx != nil:
		ri.note("fault http_5xx " + strconv.Itoa(plan.Status))
		w.Header().Set("Retry-After", strconv.Itoa(int(plan.Fail5xx.num("retry_after", 1))))
		s.errJSON(w, ri, plan.Status, "server_error")
		return
	case plan.Expired != nil:
		if plan.Expired.str("needs_exp", "") != "true" || r.URL.Query().Get("exp") != "" {
			ri.note("fault expired_url")
			s.errJSON(w, ri, 403, "expired")
			return
		}
	}
	if plan.RedirectTo != "" {
		ri.note("fault wrong_origin redirect " + plan.RedirectTo)
		w.Header().Set("Location", plan.RedirectTo)
		w.WriteHeader(http.StatusFound)
		return
	}
	if f := plan.RedirectSame; f != nil {
		hop, _ := strconv.Atoi(r.URL.Query().Get("hop"))
		if hop < int(f.num("hops", 3)) {
			ri.note(fmt.Sprintf("fault redirect_same hop %d", hop+1))
			w.Header().Set("Location", r.URL.Path+"?hop="+strconv.Itoa(hop+1))
			w.WriteHeader(http.StatusFound)
			return
		}
	}
	b := s.lookup(rt.SHA)
	if b == nil {
		ri.note("unknown_blob")
		s.errJSON(w, ri, 404, "not_found")
		return
	}
	h := w.Header()
	h.Set("Content-Type", b.CType)
	h.Set("ETag", `"sha256-`+b.SHA+`"`)
	h.Set("Cache-Control", immutableCache)
	bodyFault := plan.WrongHash != nil || plan.Extra > 0 || plan.Truncate != nil || plan.Slow != nil
	if bodyFault {
		s.serveFaulty(w, r, ri, b, plan)
		return
	}
	if b.Data != nil {
		ri.note("served from memory")
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(b.Data))
		return
	}
	f, err := os.Open(b.Abs)
	if err == nil {
		fi, e2 := f.Stat()
		if e2 != nil || fi.Size() != b.Size || !fi.ModTime().Equal(b.ModTime) {
			f.Close()
			err = fmt.Errorf("stale")
		}
	}
	if err != nil {
		ri.note("file changed on disk: rescanning")
		if e := s.rescan(); e == nil {
			if nb := s.lookup(rt.SHA); nb != nil && nb.Data == nil {
				if f, err = os.Open(nb.Abs); err == nil {
					defer f.Close()
					http.ServeContent(w, r, "", time.Time{}, f)
					return
				}
			}
		}
		h.Del("ETag")
		h.Del("Cache-Control")
		s.errJSON(w, ri, 404, "not_found")
		return
	}
	defer f.Close()
	ri.note("static")
	http.ServeContent(w, r, "", time.Time{}, f)
}

func (s *Server) serveFaulty(w *respWriter, r *http.Request, ri *reqInfo, b *Blob, plan Plan) {
	data, err := readBlob(b)
	if err != nil {
		s.errJSON(w, ri, 500, "internal")
		return
	}
	out := append([]byte{}, data...)
	if plan.WrongHash != nil {
		i := len(out) / 2
		if at := int(plan.WrongHash.num("at", -1)); at >= 0 && at < len(out) {
			i = at
		}
		out[i] ^= 0xff
		ri.note(fmt.Sprintf("fault wrong_hash: byte %d flipped, same length", i))
	}
	if plan.Extra > 0 {
		out = append(out, bytes.Repeat([]byte("x"), plan.Extra)...)
		ri.note(fmt.Sprintf("fault size_mismatch: %d bytes more than announced %d", plan.Extra, b.Size))
	}
	declared := len(out)
	sendN := len(out)
	if plan.Truncate != nil {
		pct := plan.Truncate.num("pct", 50)
		sendN = int(float64(len(out)) * pct / 100)
		if sendN >= len(out) {
			sendN = len(out) - 1
		}
		ri.note(fmt.Sprintf("fault truncated: %d of %d bytes, Content-Length says %d", sendN, len(out), declared))
	}
	h := w.Header()
	h.Set("Content-Length", strconv.Itoa(declared))
	if r.Method == http.MethodHead {
		w.WriteHeader(200)
		return
	}
	bps := 0.0
	if plan.Slow != nil {
		d := time.Duration(plan.Slow.num("delay_ms", 8000)) * time.Millisecond
		bps = plan.Slow.num("bps", 100)
		ri.note(fmt.Sprintf("fault slow: first byte after %v then %.0f B/s", d, bps))
		if !sleepCtx(r.Context(), d) {
			ri.note("client went away during the delay")
			return
		}
	}
	w.WriteHeader(200)
	body := out[:sendN]
	if bps > 0 {
		step := int(bps / 10)
		if step < 1 {
			step = 1
		}
		for len(body) > 0 {
			n := step
			if n > len(body) {
				n = len(body)
			}
			if _, err := w.Write(body[:n]); err != nil {
				return
			}
			w.Flush()
			body = body[n:]
			if len(body) > 0 && !sleepCtx(r.Context(), 100*time.Millisecond) {
				ri.note("client went away while throttled")
				return
			}
		}
	} else {
		w.Write(body)
	}
	if plan.Truncate != nil {
		w.Flush()
		panic(http.ErrAbortHandler) // closes the connection with the body short of Content-Length
	}
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return true
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// ---- control listener (loopback only) --------------------------------------------------------

// controlHandler: GET/PUT/POST/DELETE /faults, GET/DELETE /log, POST /rescan, GET /state.
func (s *Server) controlHandler(tls *tlsState) http.Handler {
	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, code int, v any) {
		b, _ := json.MarshalIndent(v, "", " ")
		w.Header().Set("Content-Type", ctJSON)
		w.WriteHeader(code)
		w.Write(append(b, '\n'))
	}
	mux.HandleFunc("/faults", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			reply(w, 200, s.faults.List())
		case http.MethodDelete:
			s.faults.Set(nil)
			s.log.event("faults_cleared", nil)
			reply(w, 200, []Fault{})
		case http.MethodPut, http.MethodPost:
			var fs []Fault
			for _, sp := range r.URL.Query()["spec"] {
				f, err := parseFault(sp)
				if err != nil {
					reply(w, 400, map[string]any{"err": err.Error()})
					return
				}
				fs = append(fs, f)
			}
			if body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20)); len(bytes.TrimSpace(body)) > 0 {
				var arr []Fault
				if err := json.Unmarshal(body, &arr); err != nil {
					var one Fault
					if err2 := json.Unmarshal(body, &one); err2 != nil {
						reply(w, 400, map[string]any{"err": "body must be a fault or an array of faults"})
						return
					}
					arr = []Fault{one}
				}
				for _, f := range arr {
					name := f.Name
					if name == "" {
						name = f.Mode
					}
					pf, err := parseFault(name)
					if err != nil {
						reply(w, 400, map[string]any{"err": err.Error()})
						return
					}
					pf.Match, pf.Prob, pf.Count = f.Match, f.Prob, f.Count
					for k, v := range f.Params {
						pf.Params[k] = v
					}
					fs = append(fs, pf)
				}
			}
			if r.Method == http.MethodPut {
				s.faults.Set(fs)
			} else {
				for _, f := range fs {
					s.faults.Add(f)
				}
			}
			s.log.event("faults_set", map[string]any{"faults": s.faults.List()})
			reply(w, 200, s.faults.List())
		default:
			reply(w, 405, map[string]any{"err": "method_not_allowed"})
		}
	})
	mux.HandleFunc("/log", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			s.log.clear()
			reply(w, 200, map[string]any{"ok": true})
			return
		}
		n, _ := strconv.Atoi(r.URL.Query().Get("n"))
		w.Header().Set("Content-Type", "application/x-ndjson")
		for _, l := range s.log.recent(n) {
			w.Write(append(l, '\n'))
		}
	})
	mux.HandleFunc("/rescan", func(w http.ResponseWriter, r *http.Request) {
		if err := s.rescan(); err != nil {
			reply(w, 500, map[string]any{"err": err.Error()})
			return
		}
		reply(w, 200, s.state(tls))
	})
	mux.HandleFunc("/state", func(w http.ResponseWriter, r *http.Request) { reply(w, 200, s.state(tls)) })
	return mux
}

func (s *Server) state(tls *tlsState) map[string]any {
	st := s.store()
	m := map[string]any{"root": st.Root, "gen": st.Gen, "blobs": len(st.Blobs), "packs": st.Packs, "sounds": st.Sounds, "issues": st.Issues, "faults": s.faults.List()}
	if tls != nil {
		m["tls"] = map[string]any{"ca": tls.CAPath, "cert": tls.CertPath, "pin_cert_sha256": tls.PinCert, "pin_spki_sha256_b64": tls.PinSPKI}
	}
	return m
}
