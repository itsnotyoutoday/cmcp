// Command cmcp-host is the development / production-like file host for CMCP packs and sounds (spec/08 8.4 to 8.6).
//
//	cmcp-host [serve] --root DIR [--mode static|http|fcgi] ...     serve a content root
//	cmcp-host keygen|sign|verify                                   Ed25519 pack signing helpers
//	cmcp-host verify-client --origin https://127.0.0.1:4443 ...     print what a conforming client must see
//	cmcp-host tls [--state DIR]                                    create/print the local CA, certificate and pins
//	cmcp-host index --root DIR                                     scan, validate and print index.json
//	cmcp-host snippets [--write DIR]                               nginx and Caddy snippets
//
// It binds to loopback only unless --allow-nonloopback is given. Run `cmcp-host help` for the flags.
package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/fcgi"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

const usage = `cmcp-host: development host for CMCP packs and sounds (spec/08)

  serve (default)   --root DIR            content root (packs, sound packs, audio)         [required]
                    --mode static|http|fcgi   static = HTTPS (default), http = plain HTTP on loopback, fcgi = FastCGI app
                    --listen ADDR         static 127.0.0.1:4443, http 127.0.0.1:4480, fcgi 127.0.0.1:9000 (or unix:/path.sock)
                    --base /cmcp/v1       URL base path B           --origin https://host:port  (default: from the request)
                    --game NAME           name for index.json       --watch   rescan when the root changes
                    --tls auto|off|files  (static) auto = generate and persist a local CA + cert; files = --tls-cert/--tls-key
                    --state DIR           where the CA/certs live   --hosts a,b   extra certificate names
                    --fault SPEC          repeatable: name[:k=v,...][@path-substring]; see "faults" below
                    --fault-file F        JSON array of faults      --seed N      random seed for prob=
                    --control ADDR        loopback HTTP control endpoint (faults, log, rescan, state)
                    --inline-listen ADDR  loopback TCP peer answering Cobra.Pack.Get (inline faults)
                    --dynamic [--sign-key K|@file] [--sign-ttl 5m] [--require-sign] [--entitlements F] [--overlays F]
                    --strict              refuse to start if a manifest fails validation
                    --serve-invalid       publish manifests that failed validation too
                    --schemas DIR         schemas directory (default: found automatically)
                    --log FILE|-          JSON request log (default stdout)    --allow-nonloopback
  keygen [-out F]   make an Ed25519 signing key       sign -key F PACK...   write PACK.sig       verify [-pin KEY] PACK...
  verify-client     reference checker (see verify-client -h)    tls   print CA path and SHA-256 pins
  publish-bundle    build a static public folder (Cloudflare Pages, R2/S3, nginx, Caddy); serve-bundle previews it over local TLS
  index             print the generated index.json     snippets   print nginx and Caddy configuration

faults (conformance/faults.json case names, or the mode names):
  slow  truncated  size-mismatch  wrong-hash  wrong-origin-announce  wrong-origin-redirect  expired-url  http-500
  not-found  too-large  invalid-tls  bad-pack-json  bad-sound-recipe  inline-missing-part  inline-hash-mismatch
  modes: slow truncated size_mismatch wrong_hash wrong_origin expired_url http_5xx http_404 too_large invalid_tls
         bad_pack bad_recipe inline_chunks inline_hash redirect_same
  examples: --fault slow:delay_ms=300,bps=2000   --fault wrong-hash@/blob/ab12   --fault http-500:status=500,503,recover=true
`

func run(args []string, stdout, stderr io.Writer) int {
	cmd := "serve"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	var err error
	switch cmd {
	case "serve":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		err = cmdServe(ctx, args, stdout, stderr)
	case "keygen":
		err = cmdKeygen(args, stdout)
	case "sign":
		err = cmdSign(args, stdout)
	case "verify":
		err = cmdVerify(args, stdout)
	case "publish-bundle":
		err = cmdPublishBundle(args, stdout)
	case "serve-bundle":
		err = cmdServeBundle(args, stdout)
	case "verify-client":
		err = cmdVerifyClient(args, stdout)
	case "tls":
		err = cmdTLS(args, stdout)
	case "index":
		err = cmdIndex(args, stdout, stderr)
	case "snippets":
		err = cmdSnippets(args, stdout)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n%s", cmd, usage)
		return 2
	}
	if err != nil {
		if err.Error() != "flag: help requested" {
			fmt.Fprintln(stderr, "cmcp-host:", err)
		}
		return 1
	}
	return 0
}

func isLoopbackAddr(a string) bool {
	h, _, err := net.SplitHostPort(a)
	if err != nil {
		return false
	}
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func cmdTLS(args []string, out io.Writer) error {
	fs := newFlagSet("tls")
	state := fs.String("state", defaultStateDir(), "state directory")
	hosts := fs.String("hosts", "", "extra certificate names, comma separated")
	if err := fs.Parse(args); err != nil {
		return err
	}
	t, err := ensureTLS(*state, splitList(*hosts))
	if err != nil {
		return err
	}
	fmt.Fprint(out, t.Describe())
	return nil
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func cmdIndex(args []string, out, errw io.Writer) error {
	fs := newFlagSet("index")
	root := fs.String("root", "", "content root")
	origin := fs.String("origin", "", "origin for url members")
	base := fs.String("base", "/cmcp/v1", "base path")
	game := fs.String("game", "", "game name")
	schemas := fs.String("schemas", "", "schemas directory")
	strict := fs.Bool("strict", false, "exit 1 on validation errors")
	welcome := fs.Bool("welcome", false, "print the Welcome-shaped document instead")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *root == "" {
		return fmt.Errorf("--root is required")
	}
	s, err := newServer(Config{Root: *root, Base: *base, Origin: *origin, Game: *game, SchemasDir: *schemas}, newFaultSet(1), newLogger(nil))
	if err != nil {
		return err
	}
	st := s.store()
	nerr := 0
	for _, is := range st.Issues {
		fmt.Fprintf(errw, "%s: %s: %s\n", is.Level, is.Rel, is.Msg)
		if is.Level == "error" {
			nerr++
		}
	}
	v := indexView{Origin: strings.TrimSuffix(*origin, "/"), Base: *base, Game: *game, Active: func(string) bool { return false }}
	if *welcome {
		out.Write(st.WelcomeJSON(v))
	} else {
		out.Write(st.IndexJSON(v))
	}
	if *strict && nerr > 0 {
		return fmt.Errorf("%d validation error(s)", nerr)
	}
	return nil
}

type httpLogWriter struct{ l *logger }

func (w httpLogWriter) Write(p []byte) (int, error) {
	w.l.event("http_server", map[string]any{"msg": strings.TrimSpace(string(p))})
	return len(p), nil
}

// running is a started server; tests use it directly.
type running struct {
	Addr    string // data listener (host:port, or the unix socket path)
	Control string
	Inline  string
	Scheme  string // https, http, fcgi
	TLS     *tlsState
	Server  *Server
	Faults  *FaultSet
	Log     *logger
	done    chan struct{}
	cancel  context.CancelFunc
}

func (r *running) Stop() { r.cancel(); <-r.done }
func (r *running) Wait() { <-r.done }

type serveOpts struct {
	Config
	Mode, Listen, TLSMode, TLSCert, TLSKey, State, Hosts string
	Watch, Strict, AllowNonLoopback                      bool
	Control, InlineListen, LogPath, FaultFile            string
	Faults                                               []string
	Seed                                                 int64
	SignKeyArg, EntitlementsFile, OverlaysFile           string
	WatchEvery                                           time.Duration
}

func cmdServe(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	o := serveOpts{}
	fs := newFlagSet("serve")
	fs.StringVar(&o.Root, "root", "", "")
	fs.StringVar(&o.Mode, "mode", "static", "")
	fs.StringVar(&o.Listen, "listen", "", "")
	fs.StringVar(&o.Base, "base", "/cmcp/v1", "")
	fs.StringVar(&o.Origin, "origin", "", "")
	fs.StringVar(&o.Game, "game", "", "")
	fs.BoolVar(&o.Watch, "watch", false, "")
	fs.StringVar(&o.TLSMode, "tls", "auto", "")
	fs.StringVar(&o.TLSCert, "tls-cert", "", "")
	fs.StringVar(&o.TLSKey, "tls-key", "", "")
	fs.StringVar(&o.State, "state", defaultStateDir(), "")
	fs.StringVar(&o.Hosts, "hosts", "", "")
	var faults multiFlag
	fs.Var(&faults, "fault", "")
	fs.StringVar(&o.FaultFile, "fault-file", "", "")
	fs.Int64Var(&o.Seed, "seed", time.Now().UnixNano(), "")
	fs.StringVar(&o.Control, "control", "", "")
	fs.StringVar(&o.InlineListen, "inline-listen", "", "")
	fs.BoolVar(&o.Dynamic, "dynamic", false, "")
	fs.StringVar(&o.SignKeyArg, "sign-key", "", "")
	fs.DurationVar(&o.SignTTL, "sign-ttl", 5*time.Minute, "")
	fs.BoolVar(&o.RequireSign, "require-sign", false, "")
	fs.StringVar(&o.EntitlementsFile, "entitlements", "", "")
	fs.StringVar(&o.OverlaysFile, "overlays", "", "")
	fs.BoolVar(&o.Strict, "strict", false, "")
	fs.BoolVar(&o.ServeInvalid, "serve-invalid", false, "")
	fs.StringVar(&o.SchemasDir, "schemas", "", "")
	fs.StringVar(&o.LogPath, "log", "-", "")
	fs.BoolVar(&o.AllowNonLoopback, "allow-nonloopback", false, "")
	if err := fs.Parse(args); err != nil {
		fmt.Fprint(stderr, usage)
		return err
	}
	o.Faults = faults
	if o.Root == "" {
		fmt.Fprint(stderr, usage)
		return fmt.Errorf("--root is required")
	}
	var lw io.Writer = stdout
	if o.LogPath != "-" {
		f, err := os.OpenFile(o.LogPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
		if err != nil {
			return err
		}
		defer f.Close()
		lw = f
	}
	r, err := startServe(ctx, o, lw, stderr)
	if err != nil {
		return err
	}
	r.Wait()
	return nil
}

func startServe(ctx context.Context, o serveOpts, logw, banner io.Writer) (*running, error) {
	if err := validBase(normBaseOrSlash(o.Base)); err != nil {
		return nil, err
	}
	if o.Dynamic {
		if o.SignKeyArg != "" {
			k := []byte(o.SignKeyArg)
			if strings.HasPrefix(o.SignKeyArg, "@") {
				b, err := os.ReadFile(o.SignKeyArg[1:])
				if err != nil {
					return nil, err
				}
				k = []byte(strings.TrimSpace(string(b)))
			}
			if len(k) < 16 {
				return nil, fmt.Errorf("--sign-key must be at least 16 bytes")
			}
			o.SignKey = k
		}
		if o.EntitlementsFile != "" {
			var e entitlementFile
			if err := loadJSONFile(o.EntitlementsFile, &e); err != nil {
				return nil, fmt.Errorf("--entitlements: %w", err)
			}
			o.Entitle = &e
		}
		if o.OverlaysFile != "" {
			var ov overlayFile
			if err := loadJSONFile(o.OverlaysFile, &ov); err != nil {
				return nil, fmt.Errorf("--overlays: %w", err)
			}
			o.Overlays = &ov
		}
		if o.RequireSign && len(o.SignKey) == 0 {
			return nil, fmt.Errorf("--require-sign needs --sign-key")
		}
	} else if o.SignKeyArg != "" || o.RequireSign || o.EntitlementsFile != "" || o.OverlaysFile != "" {
		return nil, fmt.Errorf("--sign-key, --require-sign, --entitlements and --overlays need --dynamic (dynamic endpoints are off by default)")
	}
	mode := o.Mode
	if mode == "static" && o.TLSMode == "off" {
		mode = "http"
	}
	switch mode {
	case "static", "http", "fcgi":
	default:
		return nil, fmt.Errorf("--mode must be static, http or fcgi")
	}
	listen := o.Listen
	if listen == "" {
		listen = map[string]string{"static": "127.0.0.1:4443", "http": "127.0.0.1:4480", "fcgi": "127.0.0.1:9000"}[mode]
	}
	unix := strings.HasPrefix(listen, "unix:")
	if !unix && !o.AllowNonLoopback && !isLoopbackAddr(listen) {
		return nil, fmt.Errorf("--listen %s is not a loopback address; refusing (use --allow-nonloopback to override)", listen)
	}
	if unix && mode != "fcgi" {
		return nil, fmt.Errorf("unix sockets are only for --mode fcgi")
	}
	faults := newFaultSet(o.Seed)
	var fl []Fault
	for _, sp := range o.Faults {
		f, err := parseFault(sp)
		if err != nil {
			return nil, err
		}
		fl = append(fl, f)
	}
	if o.FaultFile != "" {
		ff, err := loadFaultFile(o.FaultFile)
		if err != nil {
			return nil, err
		}
		fl = append(fl, ff...)
	}
	faults.Set(fl)
	lg := newLogger(logw)
	o.Config.Inline = o.InlineListen != ""
	srv, err := newServer(o.Config, faults, lg)
	if err != nil {
		return nil, err
	}
	st := srv.store()
	nerr := 0
	for _, is := range st.Issues {
		lg.event("scan_"+is.Level, map[string]any{"rel": is.Rel, "msg": is.Msg})
		fmt.Fprintf(banner, "scan %s: %s: %s\n", is.Level, is.Rel, is.Msg)
		if is.Level == "error" {
			nerr++
		}
	}
	if o.Strict && nerr > 0 {
		return nil, fmt.Errorf("--strict: %d validation error(s)", nerr)
	}
	ctx, cancel := context.WithCancel(ctx)
	r := &running{Server: srv, Faults: faults, Log: lg, cancel: cancel, done: make(chan struct{}), Scheme: map[string]string{"static": "https", "http": "http", "fcgi": "fcgi"}[mode]}
	var ln net.Listener
	var tlsCfg *tls.Config
	if mode == "static" {
		switch o.TLSMode {
		case "auto":
			t, err := ensureTLS(o.State, splitList(o.Hosts))
			if err != nil {
				cancel()
				return nil, err
			}
			r.TLS = t
			tlsCfg = t.serverConfig(faults)
			fmt.Fprint(banner, t.Describe())
		case "files":
			c, err := tls.LoadX509KeyPair(o.TLSCert, o.TLSKey)
			if err != nil {
				cancel()
				return nil, err
			}
			tlsCfg = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{c}, NextProtos: []string{"h2", "http/1.1"}}
		default:
			cancel()
			return nil, fmt.Errorf("--tls must be auto, off or files")
		}
	}
	var err2 error
	if unix {
		p := strings.TrimPrefix(listen, "unix:")
		os.Remove(p)
		ln, err2 = net.Listen("unix", p)
		if err2 == nil {
			os.Chmod(p, 0o660)
		}
		r.Addr = p
	} else {
		ln, err2 = net.Listen("tcp", listen)
		if err2 == nil {
			r.Addr = ln.Addr().String()
		}
	}
	if err2 != nil {
		cancel()
		return nil, err2
	}
	var servers []*http.Server
	switch mode {
	case "fcgi":
		go func() { fcgi.Serve(ln, srv) }()
		go func() { <-ctx.Done(); ln.Close() }()
	default:
		hs := &http.Server{Handler: srv, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second, ErrorLog: log.New(httpLogWriter{lg}, "", 0)}
		servers = append(servers, hs)
		if tlsCfg != nil {
			hs.TLSConfig = tlsCfg
			go hs.ServeTLS(ln, "", "")
		} else {
			go hs.Serve(ln)
		}
	}
	if o.Control != "" {
		if !isLoopbackAddr(o.Control) {
			cancel()
			return nil, fmt.Errorf("--control must be a loopback address")
		}
		cl, err := net.Listen("tcp", o.Control)
		if err != nil {
			cancel()
			return nil, err
		}
		r.Control = cl.Addr().String()
		cs := &http.Server{Handler: srv.controlHandler(r.TLS), ReadHeaderTimeout: 10 * time.Second}
		servers = append(servers, cs)
		go cs.Serve(cl)
	}
	if o.InlineListen != "" {
		if !isLoopbackAddr(o.InlineListen) {
			cancel()
			return nil, fmt.Errorf("--inline-listen must be a loopback address")
		}
		il, err := net.Listen("tcp", o.InlineListen)
		if err != nil {
			cancel()
			return nil, err
		}
		r.Inline = il.Addr().String()
		go (&inlinePeer{s: srv, paceMS: 50}).serve(ctx, il)
	}
	if o.Watch {
		every := o.WatchEvery
		if every == 0 {
			every = time.Second
		}
		go srv.watch(ctx, every)
	}
	origin := o.Origin
	if origin == "" {
		origin = r.Scheme + "://" + r.Addr
	}
	fmt.Fprintf(banner, "listening: %s %s  index %s%s/index.json  (%d blobs, %d packs, %d sound packs)\n", mode, r.Addr, origin, normBase(o.Base), len(st.Blobs), len(st.Packs), len(st.Sounds))
	if r.Control != "" {
		fmt.Fprintf(banner, "control:   http://%s  (GET/PUT/POST/DELETE /faults, GET /log, POST /rescan, GET /state)\n", r.Control)
	}
	if r.Inline != "" {
		fmt.Fprintf(banner, "inline:    tcp %s  (GMCP Cobra.Pack.Get -> Cobra.Pack.Data)\n", r.Inline)
	}
	if o.Dynamic {
		fmt.Fprintf(banner, "dynamic:   ON (sign=%v require-sign=%v entitlements=%v assemble=%v)\n", len(o.SignKey) > 0, o.RequireSign, o.Entitle != nil, o.Overlays != nil)
	}
	for _, f := range faults.List() {
		fmt.Fprintf(banner, "fault:     %s match=%q params=%v\n", f.Mode, f.Match, f.Params)
	}
	lg.event("listening", map[string]any{"mode": mode, "addr": r.Addr, "control": r.Control, "inline": r.Inline, "root": st.Root})
	go func() {
		<-ctx.Done()
		sctx, c := context.WithTimeout(context.Background(), 3*time.Second)
		defer c()
		for _, s := range servers {
			s.Shutdown(sctx)
		}
		if unix {
			os.Remove(r.Addr)
		}
		close(r.done)
	}()
	return r, nil
}

func absOrSelf(p string) string {
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}
