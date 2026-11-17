package main

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	sampleRoot = "../../../../hostroot-sample/root"
	schemasDir = "../../../../schemas"
)

type tenv struct {
	t    *testing.T
	r    *running
	base string
	url  string // http://127.0.0.1:port (plain) or https://...
	cli  *http.Client
	ca   *x509.CertPool
}

type optFn func(*serveOpts)

// start launches the real server in-process on a loopback port.
func start(t *testing.T, mut ...optFn) *tenv {
	t.Helper()
	o := serveOpts{Config: Config{Root: sampleRoot, Base: "/cmcp/v1", SchemasDir: schemasDir}, Mode: "http", Listen: "127.0.0.1:0",
		Control: "127.0.0.1:0", TLSMode: "auto", State: t.TempDir(), Seed: 1, LogPath: "-"}
	for _, m := range mut {
		m(&o)
	}
	ctx, cancel := context.WithCancel(context.Background())
	r, err := startServe(ctx, o, io.Discard, io.Discard)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Stop(); cancel() })
	e := &tenv{t: t, r: r, base: o.Base}
	tr := &http.Transport{DisableKeepAlives: true}
	switch r.Scheme {
	case "http":
		e.url = "http://" + r.Addr
	case "https":
		e.url = "https://" + r.Addr
		pem, _ := os.ReadFile(r.TLS.CAPath)
		e.ca = x509.NewCertPool()
		e.ca.AppendCertsFromPEM(pem)
		tr.TLSClientConfig = tlsClientConfig(e.ca)
	}
	e.cli = &http.Client{Transport: tr, Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return e
}

func (e *tenv) do(method, path string, hdr map[string]string) (*http.Response, []byte) {
	e.t.Helper()
	req, _ := http.NewRequest(method, e.url+path, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := e.cli.Do(req)
	if err != nil {
		e.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, b
}

func (e *tenv) blobPath(sha string) string { return e.base + "/blob/" + sha }

func (e *tenv) ctl(method, path string) []byte {
	e.t.Helper()
	req, _ := http.NewRequest(method, "http://"+e.r.Control+path, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		e.t.Fatalf("control %s %s: %d %s", method, path, resp.StatusCode, b)
	}
	return b
}

func (e *tenv) index() (packs, sounds []PackRef) {
	e.t.Helper()
	_, b := e.do("GET", e.base+"/index.json", nil)
	var idx struct{ Packs, Sounds []PackRef }
	if err := json.Unmarshal(b, &idx); err != nil {
		e.t.Fatal(err)
	}
	return idx.Packs, idx.Sounds
}

func (e *tenv) indexPacks() []PackRef { p, _ := e.index(); return p }

func (e *tenv) logLines() []map[string]any {
	var out []map[string]any
	for _, l := range e.r.Log.recent(0) {
		var m map[string]any
		if json.Unmarshal(l, &m) == nil {
			out = append(out, m)
		}
	}
	return out
}

// copyTree copies part of the sample root into a fresh temp dir.
func copyFiles(t *testing.T, dst string, rels ...string) {
	t.Helper()
	for _, rel := range rels {
		b, err := os.ReadFile(filepath.Join(sampleRoot, rel))
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dst, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func hasNote(m map[string]any, sub string) bool {
	ds, _ := m["decisions"].([]any)
	for _, d := range ds {
		if strings.Contains(d.(string), sub) {
			return true
		}
	}
	return false
}

// stdSHA and stdSize describe layout/fspace-std.json in the sample root. They come from the file itself and
// are cross-checked against examples/constants.json by TestSampleRootFresh, so a stale sample root fails
// with a clear message instead of a confusing 404.
var stdSHA, stdSize = func() (string, int64) {
	b, err := os.ReadFile(sampleRoot + "/layout/fspace-std.json")
	if err != nil {
		return "", 0 // no game content here: TestMain skips the package (the sample root belongs to a game repo)
	}
	return sha256hex(b), int64(len(b))
}()

const staleHint = "the sample root is stale: run `sh cmcp/hostroot-sample/build.sh` and commit hostroot-sample/ (or run the tests once with CMCP_REBUILD_SAMPLE=1)"

// expectedPacks is what the index must list: the std pack, the empire packs and the theme versions of the repo.
func expectedPacks(t testing.TB) (layouts, themes int) {
	empires, _ := filepath.Glob("../../../../packs/fspace-*/pack.json")
	seen := map[string]bool{}
	files, _ := filepath.Glob("../../../../examples/themes/*.json")
	for _, f := range files {
		b, _ := os.ReadFile(f)
		var d struct{ Kind, ID, Version string }
		if json.Unmarshal(b, &d) == nil && d.Kind == "theme" {
			seen[d.ID+"@"+d.Version] = true
		}
	}
	return 1 + len(empires), len(seen)
}
