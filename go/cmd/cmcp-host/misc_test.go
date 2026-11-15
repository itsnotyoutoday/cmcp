package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSigning(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "k.key")
	var out bytes.Buffer
	if err := cmdKeygen([]string{"-out", key}, &out); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(key); fi.Mode().Perm() != 0o600 {
		t.Errorf("key file mode %v", fi.Mode())
	}
	if err := cmdKeygen([]string{"-out", key}, &out); err == nil {
		t.Error("keygen must not overwrite")
	}
	root := filepath.Join(dir, "root")
	copyFiles(t, root, "layout/fspace-std.json")
	pack := filepath.Join(root, "layout/fspace-std.json")
	out.Reset()
	if err := cmdSign([]string{"-key", key, pack}, &out); err != nil {
		t.Fatal(err)
	}
	// independent check of the scheme: Ed25519 over the 32 raw digest bytes
	sb, _ := os.ReadFile(pack + ".sig")
	var sg Sig
	json.Unmarshal(sb, &sg)
	pub, _ := base64.StdEncoding.DecodeString(sg.Key)
	sig, _ := base64.StdEncoding.DecodeString(sg.Sig)
	data, _ := os.ReadFile(pack)
	var dig [32]byte
	copy(dig[:], mustHex(t, sha256hex(data)))
	if sg.Alg != "ed25519" || !ed25519.Verify(pub, dig[:], sig) {
		t.Fatal("signature is not Ed25519 over the raw 32-byte digest")
	}
	if ed25519.Verify(pub, []byte(sha256hex(data)), sig) {
		t.Fatal("must not sign the hex text")
	}
	out.Reset()
	if err := cmdVerify([]string{pack}, &out); err != nil || !strings.Contains(out.String(), "TOFU") {
		t.Errorf("verify: %v %s", err, out.String())
	}
	if err := cmdVerify([]string{"-pin", sg.Key, pack}, &out); err != nil {
		t.Errorf("pinned verify: %v", err)
	}
	if err := cmdVerify([]string{"-pin", base64.StdEncoding.EncodeToString(make([]byte, 32)), pack}, &out); err == nil {
		t.Error("another pinned key must fail")
	}
	// the host puts the signature into the index and into the entitlement-free welcome
	e := start(t, func(o *serveOpts) { o.Root = root })
	p, _ := e.index()
	if p[0].Sig == nil || *p[0].Sig != sg {
		t.Errorf("index sig %+v", p[0].Sig)
	}
	sc, _ := loadSchemas(schemasDir)
	_, ib := e.do("GET", e.base+"/index.json", nil)
	var doc any
	json.Unmarshal(ib, &doc)
	if errs := sc.Validate("cmcp-index.json", doc); len(errs) > 0 {
		t.Errorf("%v", errs)
	}
	// a tampered pack no longer verifies and its sidecar is rejected at ingest
	os.WriteFile(pack, append(append([]byte{}, data...), ' '), 0o644)
	if err := cmdVerify([]string{pack}, &out); err == nil {
		t.Error("tampered pack must fail verify")
	}
	st, _ := scan(scanOpts{Root: root, Schemas: sc})
	bad := false
	for _, is := range st.Issues {
		if strings.Contains(is.Msg, "signature sidecar rejected") {
			bad = true
		}
	}
	if !bad || st.Packs[0].Sig != nil {
		t.Errorf("tampered signature must be dropped with an error: %v", st.Issues)
	}
}

func mustHex(t *testing.T, s string) []byte {
	b := make([]byte, len(s)/2)
	for i := range b {
		fmt.Sscanf(s[2*i:2*i+2], "%02x", &b[i])
	}
	return b
}

func TestTLSPersistedAndPinned(t *testing.T) {
	dir := t.TempDir()
	a, err := ensureTLS(dir, []string{"game.example"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := ensureTLS(dir, []string{"game.example"})
	if err != nil {
		t.Fatal(err)
	}
	if a.PinCert != b.PinCert || a.PinCA != b.PinCA {
		t.Error("certificates must persist across runs")
	}
	c, _ := ensureTLS(dir, []string{"other.example"})
	if c.PinCA != a.PinCA || c.PinCert == a.PinCert {
		t.Error("new hosts: same CA, new leaf")
	}
	pem, _ := os.ReadFile(a.CAPath)
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(pem)
	leaf, _ := x509.ParseCertificate(a.CertDER)
	for _, h := range []string{"localhost", "127.0.0.1", "::1", "game.example"} {
		if _, err := leaf.Verify(x509.VerifyOptions{Roots: pool, DNSName: h}); err != nil {
			t.Errorf("leaf must verify for %s: %v", h, err)
		}
	}
	rogue, _ := x509.ParseCertificate(a.Rogue.Certificate[0])
	if _, err := rogue.Verify(x509.VerifyOptions{Roots: pool, DNSName: "localhost"}); err == nil {
		t.Error("rogue certificate must not verify against the CA")
	}
	if fi, _ := os.Stat(filepath.Join(dir, "ca.key")); fi.Mode().Perm() != 0o600 {
		t.Error("CA key must be 0600")
	}
	if len(a.PinCert) != 64 || a.PinSPKI == "" || !strings.Contains(a.Describe(), a.PinCert) || !strings.Contains(a.Describe(), a.CAPath) {
		t.Error("Describe must print the pin and the CA path")
	}
}

func TestTLSServerServesHTTP2AndHTTP1(t *testing.T) {
	e := start(t, func(o *serveOpts) { o.Mode = "static" })
	r, body := e.do("GET", e.blobPath(stdSHA), nil)
	if r.StatusCode != 200 || sha256hex(body) != stdSHA || r.ProtoMajor != 1 && r.ProtoMajor != 2 {
		t.Fatalf("%d %s", r.StatusCode, r.Proto)
	}
	// a client without the CA must fail
	cli := &http.Client{Timeout: 5 * time.Second}
	if _, err := cli.Get(e.url + e.blobPath(stdSHA)); err == nil {
		t.Error("untrusted client must fail")
	}
	// full reference-checker run over TLS
	var out bytes.Buffer
	err := cmdVerifyClient([]string{"-origin", e.url, "-base", "/cmcp/v1", "-ca", e.r.TLS.CAPath, "-schemas", schemasDir}, &out)
	if err != nil || !strings.Contains(out.String(), "0 failed, 0 downloads dropped") {
		t.Errorf("verify-client: %v\n%s", err, out.String())
	}
	// ... and by pin only
	out.Reset()
	if err := cmdVerifyClient([]string{"-origin", e.url, "-pin", e.r.TLS.PinCert, "-schemas", schemasDir}, &out); err != nil {
		t.Errorf("pin: %v\n%s", err, out.String())
	}
}

func TestVerifyClientReportsFaults(t *testing.T) {
	e := start(t, func(o *serveOpts) { o.Faults = []string{"wrong-hash"} })
	var out bytes.Buffer
	err := cmdVerifyClient([]string{"-origin", e.url, "-allow-http", "-schemas", schemasDir, "-expect-drop", "-idle", "1s"}, &out)
	if err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	s := out.String()
	if !strings.Contains(s, "hash_mismatch") || !strings.Contains(s, `conformance case "wrong-hash"`) || !strings.Contains(s, "no_consent_prompt") {
		t.Errorf("checker must name the case and what a client must do:\n%s", s)
	}
	out.Reset()
	if err := cmdVerifyClient([]string{"-origin", e.url, "-allow-http", "-json", "-expect-drop"}, &out); err != nil {
		t.Fatal(err)
	}
	sc := bufio.NewScanner(&out)
	for sc.Scan() {
		var m map[string]any
		if json.Unmarshal(sc.Bytes(), &m) != nil {
			t.Fatalf("not JSON: %s", sc.Text())
		}
	}
}

// ---- FastCGI ---------------------------------------------------------------------------------

func fcgiRecord(typ byte, id uint16, content []byte) []byte {
	h := []byte{1, typ, byte(id >> 8), byte(id), byte(len(content) >> 8), byte(len(content)), 0, 0}
	return append(h, content...)
}

func fcgiPair(k, v string) []byte {
	enc := func(n int) []byte {
		if n < 128 {
			return []byte{byte(n)}
		}
		b := make([]byte, 4)
		binary.BigEndian.PutUint32(b, uint32(n)|1<<31)
		return b
	}
	out := append(enc(len(k)), enc(len(v))...)
	return append(out, k...)
}

func fcgiGet(t *testing.T, addr, method, uri string, hdr map[string]string) (int, http.Header, []byte) {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	var req bytes.Buffer
	req.Write(fcgiRecord(1, 1, []byte{0, 1, 0, 0, 0, 0, 0, 0})) // BEGIN_REQUEST responder
	var params bytes.Buffer
	add := func(k, v string) { params.Write(fcgiPair(k, v)); params.WriteString(v) }
	add("REQUEST_METHOD", method)
	add("REQUEST_URI", uri)
	add("SERVER_PROTOCOL", "HTTP/1.1")
	add("HTTP_HOST", "localhost:8443")
	add("HTTPS", "on")
	add("REMOTE_ADDR", "127.0.0.1:1")
	for k, v := range hdr {
		add("HTTP_"+strings.ToUpper(strings.ReplaceAll(k, "-", "_")), v)
	}
	req.Write(fcgiRecord(4, 1, params.Bytes()))
	req.Write(fcgiRecord(4, 1, nil))
	req.Write(fcgiRecord(5, 1, nil))
	c.Write(req.Bytes())
	var stdout bytes.Buffer
	br := bufio.NewReader(c)
	for {
		h := make([]byte, 8)
		if _, err := io.ReadFull(br, h); err != nil {
			t.Fatalf("fcgi read: %v", err)
		}
		n := int(h[4])<<8 | int(h[5])
		body := make([]byte, n+int(h[6]))
		io.ReadFull(br, body)
		if h[1] == 6 {
			stdout.Write(body[:n])
		}
		if h[1] == 3 {
			break
		}
	}
	// CGI response: headers, blank line, body; "Status: 200 OK"
	head, body, _ := bytes.Cut(stdout.Bytes(), []byte("\r\n\r\n"))
	hd := http.Header{}
	status := 200
	for _, l := range strings.Split(string(head), "\r\n") {
		k, v, _ := strings.Cut(l, ": ")
		if k == "Status" {
			fmt.Sscanf(v, "%d", &status)
		} else {
			hd.Add(k, v)
		}
	}
	return status, hd, body
}

func TestFastCGIMode(t *testing.T) {
	e := start(t, func(o *serveOpts) { o.Mode = "fcgi"; o.Origin = "https://localhost:8443" })
	st, h, body := fcgiGet(t, e.r.Addr, "GET", "/cmcp/v1/blob/"+stdSHA, nil)
	if st != 200 || sha256hex(body) != stdSHA || h.Get("ETag") != `"sha256-`+stdSHA+`"` || h.Get("Cache-Control") != immutableCache || h.Get("Content-Type") != "application/json" {
		t.Fatalf("fcgi GET: %d %v (%d bytes)", st, h, len(body))
	}
	st, _, body = fcgiGet(t, e.r.Addr, "GET", "/cmcp/v1/blob/"+stdSHA, map[string]string{"If-None-Match": h.Get("ETag")})
	if st != 304 || len(body) != 0 {
		t.Errorf("fcgi 304: %d", st)
	}
	st, h2, body := fcgiGet(t, e.r.Addr, "GET", "/cmcp/v1/blob/"+stdSHA, map[string]string{"Range": "bytes=0-9"})
	if st != 206 || len(body) != 10 || h2.Get("Content-Range") != fmt.Sprintf("bytes 0-9/%d", stdSize) {
		t.Errorf("fcgi range: %d %v", st, h2)
	}
	st, _, body = fcgiGet(t, e.r.Addr, "GET", "/cmcp/v1/index.json", nil)
	if st != 200 || !strings.Contains(string(body), "https://localhost:8443/cmcp/v1/blob/"+stdSHA) {
		t.Errorf("fcgi index: %d %s", st, body)
	}
	st, _, _ = fcgiGet(t, e.r.Addr, "GET", "/cmcp/v1/blob/"+strings.Repeat("c", 64), nil)
	if st != 404 {
		t.Errorf("fcgi 404: %d", st)
	}
	// unix socket variant
	sock := filepath.Join(t.TempDir(), "h.sock")
	e2 := start(t, func(o *serveOpts) { o.Mode = "fcgi"; o.Listen = "unix:" + sock })
	c, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	if fi, _ := os.Stat(sock); fi.Mode().Perm() != 0o660 {
		t.Errorf("socket mode %v", fi.Mode().Perm())
	}
	_ = e2
}

func TestSnippets(t *testing.T) {
	var out bytes.Buffer
	if err := cmdSnippets([]string{"-state", "/s", "-fcgi", "unix:/run/cmcp.sock"}, &out); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	for _, want := range []string{"fastcgi_pass unix:/run/cmcp.sock", "include fastcgi_params", "fastcgi_buffering off", "/s/server.pem", "reverse_proxy unix//run/cmcp.sock", "transport fastcgi", "location /cmcp/v1/"} {
		if !strings.Contains(s, want) {
			t.Errorf("snippet lacks %q", want)
		}
	}
}

// The real binary, started as a process in each of the run modes.
func TestBinaryRunModes(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "cmcp-host")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	runIt := func(args ...string) (*exec.Cmd, *syncBuf, *syncBuf) {
		cmd := exec.Command(bin, append(args, "--root", sampleRoot, "--schemas", schemasDir, "--control", "127.0.0.1:0")...)
		so, se := &syncBuf{}, &syncBuf{}
		cmd.Stdout, cmd.Stderr = so, se
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
		return cmd, so, se
	}
	waitFor := func(b *syncBuf, sub string) string {
		for i := 0; i < 100; i++ {
			if s := b.String(); strings.Contains(s, sub) {
				return s
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("never saw %q in %s", sub, b.String())
		return ""
	}
	addrOf := func(s string) string {
		_, rest, _ := strings.Cut(s, "listening: ")
		f := strings.Fields(rest)
		return f[1]
	}
	// plain HTTP
	_, _, se := runIt("--mode", "http", "--listen", "127.0.0.1:0")
	addr := addrOf(waitFor(se, "listening: http"))
	resp, err := http.Get("http://" + addr + "/cmcp/v1/blob/" + stdSHA)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || sha256hex(b) != stdSHA {
		t.Errorf("http mode: %d", resp.StatusCode)
	}
	// HTTPS with generated certificate; pins printed; checker passes with the printed CA
	state := filepath.Join(dir, "state")
	_, _, se = runIt("--mode", "static", "--listen", "127.0.0.1:0", "--state", state)
	s := waitFor(se, "listening: static")
	if !strings.Contains(s, "tls: pin sha256 (certificate DER, hex)") || !strings.Contains(s, filepath.Join(state, "ca.pem")) {
		t.Errorf("banner lacks pin/CA path:\n%s", s)
	}
	addr = addrOf(s)
	vc := exec.Command(bin, "verify-client", "--origin", "https://"+addr, "--ca", filepath.Join(state, "ca.pem"), "--schemas", schemasDir)
	if out, err := vc.CombinedOutput(); err != nil || !strings.Contains(string(out), "0 failed, 0 downloads dropped") {
		t.Errorf("verify-client binary: %v\n%s", err, tail(out))
	}
	// the JSON request log goes to stdout
	_, so, _ := runIt("--mode", "http", "--listen", "127.0.0.1:0")
	waitFor(so, `"event":"listening"`)
	var la string
	for _, l := range strings.Split(so.String(), "\n") {
		var m map[string]any
		if json.Unmarshal([]byte(l), &m) == nil && m["addr"] != nil {
			la = m["addr"].(string)
		}
	}
	http.Get("http://" + la + "/cmcp/v1/index.json")
	waitFor(so, `"route":"index"`)
	// fcgi on a TCP port
	_, _, se = runIt("--mode", "fcgi", "--listen", "127.0.0.1:0")
	addr = addrOf(waitFor(se, "listening: fcgi"))
	if st, _, body := fcgiGet(t, addr, "GET", "/cmcp/v1/blob/"+stdSHA, nil); st != 200 || sha256hex(body) != stdSHA {
		t.Errorf("fcgi binary: %d", st)
	}
	// refuses to listen on all interfaces
	cmd := exec.Command(bin, "--root", sampleRoot, "--mode", "http", "--listen", "0.0.0.0:0")
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "loopback") {
		t.Errorf("must refuse 0.0.0.0: %v %s", err, out)
	}
	// help and unknown command
	if out, _ := exec.Command(bin, "help").CombinedOutput(); !strings.Contains(string(out), "slow:delay_ms") {
		t.Errorf("help text")
	}
	_ = context.Background
}

func tail(b []byte) string {
	if len(b) > 1500 {
		return string(b[len(b)-1500:])
	}
	return string(b)
}

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.b.Write(p) }
func (s *syncBuf) String() string              { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }
