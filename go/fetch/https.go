package fetch

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/itsnotyoutoday/cmcp/go/msg"
)

// HTTPS limits (spec 8.4, 10.4).
const (
	IdleTimeout   = 10 * time.Second
	PackTotal     = 60 * time.Second
	SoundTotal    = 120 * time.Second
	MaxConcurrent = 4
	MaxRetries    = 2
	MaxRedirects  = 2
	MaxLayoutPack = 1 << 20
	MaxSoundFile  = 2 << 20
	MaxThemePack  = 256 << 10
	MaxSoundPack  = 16 << 20
	DefaultBase   = "/cmcp/v1"
)

var retryBackoff = []time.Duration{2 * time.Second, 8 * time.Second}

// What is being fetched; decides the size cap and the total timeout.
const (
	KindLayout = "layout"
	KindSounds = "sounds"
	KindArt    = "art"
	KindTheme  = "theme"  // a theme pack: at most 256 KiB, fetched only when selected (spec 19.1)
	KindSample = "sample" // one audio file of a sound pack
)

// Origin is where blobs are served: Welcome.assets.{origin,base}.
type Origin struct {
	Origin string // https://host[:port], no path
	Base   string // default /cmcp/v1
}

// Policy is the origin rule of spec 8.4 and 10.2: https only, the game host or an origin the
// player explicitly allowed.
type Policy struct {
	GameHost       string          // the host the player connected to (hostname, no port)
	AllowedOrigins map[string]bool // explicit per-game allowances, as "https://host[:port]"
	// DevTrustLoopbackTLS lets the client accept a self-signed certificate for loopback hosts
	// only (127.0.0.0/8, ::1, localhost). Nothing else is ever relaxed.
	DevTrustLoopbackTLS bool
	// DevAllowLoopbackHTTP (default false) lets CheckOrigin accept an http:// origin ONLY when its host
	// is loopback (127.0.0.0/8, ::1, localhost) and it equals Announced (the origin of this connection's
	// Welcome; "" disables the equality check only for the caller's own tests). Any other http://
	// origin is refused exactly as before. Hash, size, timeout, redirect and consent rules are unchanged.
	DevAllowLoopbackHTTP bool

	// DevForceThemeDownload (default false) is the developer flag dev_force_theme_download: a downloaded theme
	// pack is preferred over the embedded theme of the same id whatever the versions (theme.Registry.SetForce).
	DevForceThemeDownload bool
	// Announced is the assets origin of THIS connection's Cobra.Welcome; the loopback-http exception
	// applies only to exactly this origin.
	Announced string
	// Resolve returns the addresses of a host name (tests inject one; nil uses the system resolver).
	// A name is loopback only when every address is.
	Resolve func(host string) []string
}

// Refusal reasons of CheckOrigin (conformance/origin.json).
const (
	ReasonWrongHost           = "wrong_host"
	ReasonHTTPRefused         = "http_refused"
	ReasonHTTPNotLoopback     = "http_not_loopback"
	ReasonHTTPGameNotLoopback = "http_game_not_loopback"
	ReasonNotAnnounced        = "not_the_announced_origin"
)

func (p Policy) hostIsLoopback(host string) bool {
	if isLoopback(host) {
		return true
	}
	if net.ParseIP(host) != nil {
		return false
	}
	var addrs []string
	if p.Resolve != nil {
		addrs = p.Resolve(host)
	} else if ips, err := net.LookupHost(host); err == nil {
		addrs = ips
	}
	if len(addrs) == 0 {
		return false
	}
	for _, a := range addrs { // a name counts only when EVERY address is loopback
		if ip := net.ParseIP(a); ip == nil || !ip.IsLoopback() {
			return false
		}
	}
	return true
}

func refuse(reason, format string, a ...any) *Error {
	kind := KindHTTPOrigin
	if reason == ReasonWrongHost {
		kind = KindWrongOrigin
	}
	e := fail(kind, format, a...)
	e.Reason = reason
	return e
}

// CheckOrigin applies the origin rule of spec 8.4 and 10.2 to an announced origin and returns the
// parsed URL. https: the game host or an origin the player allowed. http: refused, unless the
// developer flag is on AND the origin host is loopback (every resolved address, for a name) AND the
// game connection's own host is loopback AND the origin is exactly Policy.Announced. The error's
// Reason says which rule refused.
func (p Policy) CheckOrigin(o Origin) (*url.URL, error) {
	u, err := url.Parse(o.Origin)
	if err != nil || u.Host == "" {
		return nil, fail(KindWrongOrigin, "unparseable origin %q", o.Origin)
	}
	if u.Path != "" && u.Path != "/" || u.RawQuery != "" || u.User != nil {
		return nil, fail(KindWrongOrigin, "origin %q must be scheme://host[:port]", o.Origin)
	}
	switch u.Scheme {
	case "https":
		if strings.EqualFold(u.Hostname(), p.GameHost) || p.AllowedOrigins[strings.ToLower(u.Scheme+"://"+u.Host)] {
			return u, nil
		}
		return nil, refuse(ReasonWrongHost, "origin %q is neither the game host nor allowed", o.Origin)
	case "http":
		switch {
		case !p.DevAllowLoopbackHTTP:
			return nil, refuse(ReasonHTTPRefused, "origin %q is not https", o.Origin)
		case !p.hostIsLoopback(u.Hostname()):
			return nil, refuse(ReasonHTTPNotLoopback, "origin %q is not a loopback host", o.Origin)
		case !p.hostIsLoopback(p.GameHost):
			return nil, refuse(ReasonHTTPGameNotLoopback, "the game host %q is not loopback", p.GameHost)
		case !strings.EqualFold(p.Announced, o.Origin) || p.Announced == "":
			return nil, refuse(ReasonNotAnnounced, "origin %q is not the one announced in this connection's Welcome", o.Origin)
		}
		return u, nil
	}
	return nil, refuse(ReasonHTTPRefused, "origin %q is not https", o.Origin)
}

// AllowRedirect reports whether a redirect Location may be followed from origin: the same scheme,
// host and port only (a scheme downgrade or another port is another origin).
func AllowRedirect(origin, location string) bool {
	o, err1 := url.Parse(origin)
	l, err2 := url.Parse(location)
	return err1 == nil && err2 == nil && l.Scheme == o.Scheme && strings.EqualFold(l.Host, o.Host)
}

// Fetcher downloads content-addressed blobs. Zero value is not usable; use NewFetcher.
type Fetcher struct {
	Policy Policy
	// Sleep is used for retry back-off (tests inject a fake). Default time.Sleep.
	Sleep func(time.Duration)
	// Idle, PackTotal, SoundTotal override the limits (tests); zero = spec values.
	Idle, PackTotal, SoundTotal time.Duration
	// Transport overrides the HTTP transport (tests); nil = a normal one with the TLS rules above.
	Transport http.RoundTripper

	sem chan struct{}
	mu  sync.Mutex
}

// NewFetcher returns a fetcher with at most 4 concurrent downloads.
func NewFetcher(p Policy) *Fetcher {
	return &Fetcher{Policy: p, Sleep: time.Sleep, sem: make(chan struct{}, MaxConcurrent)}
}

func capFor(kind string) (limit int, total time.Duration) {
	switch kind {
	case KindSample:
		return MaxSoundFile, SoundTotal
	case KindSounds:
		return MaxSoundPack, PackTotal
	case KindTheme:
		return MaxThemePack, PackTotal
	}
	return MaxLayoutPack, PackTotal
}

// BlobURL builds O B/blob/<sha256> (spec 8.4).
func BlobURL(u *url.URL, base, sha string) string {
	if base == "" {
		base = DefaultBase
	}
	return u.Scheme + "://" + u.Host + strings.TrimRight(base, "/") + "/blob/" + sha
}

func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (f *Fetcher) client(host string, origin *url.URL) *http.Client {
	var rt http.RoundTripper = f.Transport
	if rt == nil {
		tr := &http.Transport{Proxy: nil, TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: 0, MaxIdleConns: 4}
		if f.Policy.DevTrustLoopbackTLS && isLoopback(host) {
			tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12} // loopback dev only
		} else {
			tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
		}
		rt = tr
	}
	return &http.Client{
		Transport: rt,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > MaxRedirects {
				return redirectFail("more than %d redirects", MaxRedirects)
			}
			if !AllowRedirect(origin.Scheme+"://"+origin.Host, req.URL.String()) {
				return redirectFail("redirect to another origin %s", req.URL.Host)
			}
			return nil
		},
	}
}

// Blob describes what to fetch.
type Blob struct {
	Origin Origin
	SHA256 string
	Size   int    // announced size in bytes
	Kind   string // KindLayout, KindSounds, KindSample
	// URL is the announced url (msg.PackRef.URL). It is used only when it points at the same
	// origin and the content-addressed path (a signed form with ?exp=&sig= is allowed); otherwise
	// the URL is derived.
	URL string
	// Refresh, when set, is called once after a 403 on a signed URL to obtain a fresh one (spec 8.5).
	Refresh func() (string, error)
}

// BlobFor builds a Blob from a pack entry and the announced origin.
func BlobFor(o Origin, ref msg.PackRef) Blob {
	return Blob{Origin: o, SHA256: ref.SHA256, Size: ref.Size, Kind: ref.Kind, URL: ref.URL}
}

// Fetch downloads, size-checks and hash-verifies one blob. Redirects: same origin only, at most
// 2. Retries: 5xx twice with 2 s and 8 s back-off; never on 404. On success the returned bytes
// hash to b.SHA256 and are exactly b.Size long. On any failure the result is an *Error.
func (f *Fetcher) Fetch(ctx context.Context, b Blob) ([]byte, error) {
	origin, err := f.Policy.CheckOrigin(b.Origin)
	if err != nil {
		return nil, err
	}
	if !msg.ValidSHA256(b.SHA256) {
		return nil, fail(KindOther, "bad sha256")
	}
	limit, total := capFor(b.Kind)
	if f.PackTotal > 0 && b.Kind != KindSample {
		total = f.PackTotal
	}
	if f.SoundTotal > 0 && b.Kind == KindSample {
		total = f.SoundTotal
	}
	if b.Size < 1 || b.Size > limit {
		return nil, fail(KindTooLarge, "announced size %d exceeds the %d byte limit for %s", b.Size, limit, b.Kind)
	}
	target := BlobURL(origin, b.Origin.Base, b.SHA256)
	if b.URL != "" {
		if u, err := url.Parse(b.URL); err == nil && u.Scheme == origin.Scheme && strings.EqualFold(u.Host, origin.Host) &&
			u.Path == strings.TrimPrefix(target, origin.Scheme+"://"+origin.Host) {
			target = b.URL
		}
	}
	select {
	case f.sem <- struct{}{}:
		defer func() { <-f.sem }()
	case <-ctx.Done():
		return nil, fail(KindOther, "cancelled")
	}
	ctx, cancel := context.WithTimeout(ctx, total)
	defer cancel()
	cl := f.client(origin.Hostname(), origin)
	sleep := f.Sleep
	if sleep == nil {
		sleep = time.Sleep
	}
	refreshed := false
	attempt := 0
	for {
		body, err := f.once(ctx, cl, target, b, limit)
		if err == nil {
			return body, nil
		}
		var fe *Error
		if !errors.As(err, &fe) {
			fe = classify(ctx, err)
		}
		switch {
		case fe.Kind == KindHTTP5xx && attempt < MaxRetries:
			sleep(retryBackoff[attempt])
			attempt++
			continue
		case fe.Kind == KindExpired && !refreshed && b.Refresh != nil:
			refreshed = true
			if nu, rerr := b.Refresh(); rerr == nil && nu != "" {
				target = nu
				continue
			}
		}
		return nil, fe
	}
}

func classify(ctx context.Context, err error) *Error {
	var ce *tls.CertificateVerificationError
	var ua x509.UnknownAuthorityError
	var ci x509.CertificateInvalidError
	var hn x509.HostnameError
	switch {
	case errors.As(err, &ce), errors.As(err, &ua), errors.As(err, &ci), errors.As(err, &hn):
		return &Error{Kind: KindTLS, Err: err}
	case errors.Is(err, context.DeadlineExceeded), ctx.Err() != nil:
		return &Error{Kind: KindSlow, Err: err}
	case errors.Is(err, io.ErrUnexpectedEOF):
		return &Error{Kind: KindTruncated, Err: err}
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return &Error{Kind: KindSlow, Err: err}
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		var inner *Error
		if errors.As(ue.Err, &inner) {
			return inner
		}
	}
	if strings.Contains(err.Error(), "tls:") || strings.Contains(err.Error(), "certificate") {
		return &Error{Kind: KindTLS, Err: err}
	}
	return &Error{Kind: KindOther, Err: err}
}

func (f *Fetcher) once(ctx context.Context, cl *http.Client, target string, b Blob, limit int) ([]byte, error) {
	idle := f.Idle
	if idle <= 0 {
		idle = IdleTimeout
	}
	rctx, cancel := context.WithCancel(ctx)
	defer cancel()
	timer := time.AfterFunc(idle, cancel) // 10 s without receiving a byte
	defer timer.Stop()
	req, err := http.NewRequestWithContext(rctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, fail(KindOther, "bad url: %v", err)
	}
	req.Header.Set("Accept", "*/*")
	resp, err := cl.Do(req)
	if err != nil {
		if ctx.Err() == nil && rctx.Err() != nil {
			return nil, &Error{Kind: KindSlow, Detail: "no byte within the idle timeout", Err: err}
		}
		return nil, classify(ctx, err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, fail(KindNotFound, "404")
	case resp.StatusCode == http.StatusForbidden:
		return nil, fail(KindExpired, "403 (signed url expired?)")
	case resp.StatusCode >= 500:
		return nil, fail(KindHTTP5xx, "%d", resp.StatusCode)
	case resp.StatusCode != http.StatusOK:
		return nil, fail(KindOther, "status %d", resp.StatusCode)
	}
	if resp.ContentLength > int64(b.Size) {
		return nil, fail(KindSizeMismatch, "Content-Length %d exceeds the announced %d", resp.ContentLength, b.Size)
	}
	buf := make([]byte, 0, b.Size)
	chunk := make([]byte, 32<<10)
	for {
		timer.Reset(idle)
		n, rerr := resp.Body.Read(chunk)
		if n > 0 {
			if len(buf)+n > b.Size { // stop at size+1
				return nil, fail(KindSizeMismatch, "more than the announced %d bytes", b.Size)
			}
			buf = append(buf, chunk[:n]...)
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			if ctx.Err() == nil && rctx.Err() != nil {
				return nil, &Error{Kind: KindSlow, Detail: "stalled", Err: rerr}
			}
			if errors.Is(rerr, io.ErrUnexpectedEOF) {
				return nil, &Error{Kind: KindTruncated, Err: rerr}
			}
			return nil, classify(ctx, rerr)
		}
	}
	if len(buf) != b.Size {
		if resp.ContentLength >= 0 && int64(len(buf)) < resp.ContentLength {
			return nil, fail(KindTruncated, "got %d of %d bytes", len(buf), resp.ContentLength)
		}
		return nil, fail(KindSizeMismatch, "got %d bytes, announced %d", len(buf), b.Size)
	}
	sum := sha256.Sum256(buf)
	if hex.EncodeToString(sum[:]) != b.SHA256 {
		return nil, fail(KindWrongHash, "downloaded bytes do not hash to the announced sha256")
	}
	return buf, nil
}

// String implements fmt.Stringer for logs.
func (b Blob) String() string { return fmt.Sprintf("%s/%s", b.Origin.Origin, b.SHA256[:12]) }

func redirectFail(format string, a ...any) *Error {
	e := fail(KindWrongOrigin, format, a...)
	e.Redirect = true
	return e
}
