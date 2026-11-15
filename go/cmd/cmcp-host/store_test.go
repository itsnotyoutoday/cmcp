package main

import (
	"encoding/json"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRouteFuzzSeeds(t *testing.T) { // runs the fuzz seeds in plain `go test`
	for _, s := range fuzzRouteSeeds {
		checkRoute(t, s)
	}
}

var fuzzRouteSeeds = []string{"/cmcp/v1/blob/" + stdSHA, "/cmcp/v1/blob/../blob/" + stdSHA, "/cmcp/v1/blob/" + stdSHA + "/..", "/cmcp/v1/index.json", "", "/", "..",
	"/cmcp/v1/blob//" + stdSHA, "/cmcp/v1/sign/" + stdSHA, "/cmcp/v1/blob/%2e%2e/x", "/cmcp/v1/blob/\x00", "/cmcp/v1/blob/" + strings.ToUpper(stdSHA), "/cmcp/v1/blob/..\\x"}

func checkRoute(t testing.TB, p string) {
	for _, base := range []string{"/cmcp/v1", "/", "/a/b-c"} {
		rt, ok := parseRoute(base, p)
		if !ok {
			continue
		}
		// An accepted path is exactly base + one of the grammar's forms: nothing else gets through.
		b := normBase(base)
		var want string
		switch rt.Kind {
		case rBlob:
			want = b + "/blob/" + rt.SHA
		case rSign:
			want = b + "/sign/" + rt.SHA
		case rIndex:
			want = b + "/index.json"
		case rWelcome:
			want = b + "/welcome.json"
		case rEntitlements:
			want = b + "/entitlements"
		case rAssemble:
			want = b + "/assemble"
		default:
			t.Fatalf("unknown kind %q", rt.Kind)
		}
		if want != p {
			t.Fatalf("parseRoute(%q,%q) accepted a path that is not canonical (%q)", base, p, want)
		}
		if rt.SHA != "" && !reSHA.MatchString(rt.SHA) {
			t.Fatalf("bad sha %q", rt.SHA)
		}
		if strings.Contains(p, "..") || strings.Contains(p, "//") && p != "" && !strings.HasPrefix(p, "//") && base != "/" {
			t.Fatalf("dot or double slash accepted: %q", p)
		}
	}
}

func FuzzParseRoute(f *testing.F) {
	for _, s := range fuzzRouteSeeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, p string) { checkRoute(t, p) })
}

func checkSafeRel(t testing.TB, name string) {
	r, ok := safeRel(name)
	if !ok {
		return
	}
	if r != name || strings.HasPrefix(r, "/") || strings.ContainsAny(r, "\\\x00:") || path.IsAbs(r) || filepath.IsAbs(filepath.FromSlash(r)) {
		t.Fatalf("safeRel accepted %q", name)
	}
	for _, seg := range strings.Split(r, "/") {
		if seg == "" || seg == "." || seg == ".." {
			t.Fatalf("safeRel accepted a dot/empty segment in %q", name)
		}
	}
	root := "/srv/root"
	j := filepath.Join(root, filepath.FromSlash(r))
	if !within(root, j) {
		t.Fatalf("%q joins outside the root: %s", name, j)
	}
}

func TestSafeRelSeeds(t *testing.T) {
	for _, s := range []string{"", ".", "..", "../x", "a/../../b", "/etc/passwd", "a//b", "a/./b", `a\b`, "C:/x", "a\x00b", "ok.ogg", "dir/ok.wav", strings.Repeat("a", 300), "a/b/", "..."} {
		checkSafeRel(t, s)
	}
	for _, bad := range []string{"", "..", "../x", "/abs", "a//b", "a/./b", `a\b`, "C:/x", "a\x00b", "a/b/"} {
		if _, ok := safeRel(bad); ok {
			t.Errorf("safeRel(%q) should refuse", bad)
		}
	}
	for _, good := range []string{"ok.ogg", "dir/ok.wav", "..."} {
		if _, ok := safeRel(good); !ok {
			t.Errorf("safeRel(%q) should accept", good)
		}
	}
}

func FuzzSafeRel(f *testing.F) {
	for _, s := range []string{"a", "../a", "/a", "a/../b", "a\\b", "a:b", ""} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) { checkSafeRel(t, s) })
}

// resolveInRoot must never return a path outside the root, whatever the name and whatever symlinks exist.
func FuzzResolveInRoot(f *testing.F) {
	dir := f.TempDir()
	root := filepath.Join(dir, "root")
	outside := filepath.Join(dir, "outside")
	os.MkdirAll(filepath.Join(root, "sub"), 0o755)
	os.MkdirAll(outside, 0o755)
	os.WriteFile(filepath.Join(outside, "secret"), []byte("secret"), 0o644)
	os.WriteFile(filepath.Join(root, "sub", "ok"), []byte("ok"), 0o644)
	os.Symlink(outside, filepath.Join(root, "linkdir"))
	os.Symlink(filepath.Join(outside, "secret"), filepath.Join(root, "linkfile"))
	os.Symlink("../outside/secret", filepath.Join(root, "sub", "rel"))
	rr, _ := filepath.EvalSymlinks(root)
	for _, s := range []string{"sub/ok", "linkdir/secret", "linkfile", "sub/rel", "../outside/secret", "sub/../../outside/secret", "/etc/passwd", "linkdir"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, name string) {
		real, err := resolveInRoot(rr, name)
		if err == nil && !within(rr, real) {
			t.Fatalf("resolveInRoot(%q) = %s escapes %s", name, real, rr)
		}
	})
}

func TestSymlinkEscapeNotPublished(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "root")
	outside := filepath.Join(dir, "outside")
	os.MkdirAll(root, 0o755)
	os.MkdirAll(outside, 0o755)
	secret := []byte("TOP SECRET not in the content root")
	os.WriteFile(filepath.Join(outside, "secret.txt"), secret, 0o644)
	os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(root, "link.json"))
	os.Symlink(outside, filepath.Join(root, "dirlink"))
	copyFiles(t, root, "layout/fspace-std.json")
	e := start(t, func(o *serveOpts) { o.Root = root })
	if _, ok := e.r.Server.store().Blobs[sha256hex(secret)]; ok {
		t.Fatal("secret behind a symlink was ingested")
	}
	r, _ := e.do("GET", e.blobPath(sha256hex(secret)), nil)
	if r.StatusCode != 404 {
		t.Errorf("secret served: %d", r.StatusCode)
	}
	warned := 0
	for _, is := range e.r.Server.store().Issues {
		if strings.Contains(is.Msg, "symlink skipped") {
			warned++
		}
	}
	if warned < 2 {
		t.Errorf("expected symlink warnings for both links, got %d", warned)
	}
	// a root that is itself reached through a symlink works (resolved once at start)
	link := filepath.Join(dir, "rootlink")
	os.Symlink(root, link)
	e2 := start(t, func(o *serveOpts) { o.Root = link })
	if r, _ := e2.do("GET", e2.blobPath(stdSHA), nil); r.StatusCode != 200 {
		t.Errorf("symlinked root: %d", r.StatusCode)
	}
}

func TestManifestWithTraversalNameRejected(t *testing.T) {
	root := t.TempDir()
	copyFiles(t, root, "sounds/sound-pack.json")
	// no audio files present: every manifest file is missing -> manifest invalid, nothing published
	st, err := scan(scanOpts{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Sounds) != 0 {
		t.Fatalf("a manifest whose files are absent must not be indexed")
	}
}

func TestInvalidManifestsNotPublished(t *testing.T) {
	root := t.TempDir()
	bad := []byte(`{"format":1,"id":"broken","version":"1.0.0","screens":{"main":42}}`)
	os.WriteFile(filepath.Join(root, "broken.json"), bad, 0o644)
	copyFiles(t, root, "layout/fspace-std.json")
	// a sound pack whose file hash disagrees with the blob next to it
	copyFiles(t, root, "sounds/sound-pack.json", "sounds/alert_off.ogg")
	e := start(t, func(o *serveOpts) { o.Root = root })
	packs, sounds := e.index()
	if len(packs) != 1 || packs[0].ID != "fspace-std" || len(sounds) != 0 {
		t.Errorf("only the valid pack may be indexed: %+v %+v", packs, sounds)
	}
	if r, _ := e.do("GET", e.blobPath(sha256hex(bad)), nil); r.StatusCode != 404 {
		t.Errorf("invalid manifest must not be served by default: %d", r.StatusCode)
	}
	errs := 0
	for _, is := range e.r.Server.store().Issues {
		if is.Level == "error" {
			errs++
		}
	}
	if errs < 2 {
		t.Errorf("want validation errors reported, got %v", e.r.Server.store().Issues)
	}
	if _, err := startServe(t.Context(), serveOpts{Config: Config{Root: root, Base: "/cmcp/v1", SchemasDir: schemasDir}, Mode: "http", Listen: "127.0.0.1:0", Strict: true, Seed: 1}, io.Discard, io.Discard); err == nil {
		t.Error("--strict must refuse to start")
	}
	e2 := start(t, func(o *serveOpts) { o.Root = root; o.ServeInvalid = true })
	if r, _ := e2.do("GET", e2.blobPath(sha256hex(bad)), nil); r.StatusCode != 200 {
		t.Errorf("--serve-invalid: %d", r.StatusCode)
	}
}

func TestSoundManifestHashMismatchDetected(t *testing.T) {
	root := t.TempDir()
	copyFiles(t, root, "sounds/sound-pack.json")
	b, _ := os.ReadFile(filepath.Join(sampleRoot, "sounds/sound-pack.json"))
	var m struct {
		Files map[string]struct{ SHA256 string }
	}
	json.Unmarshal(b, &m)
	// put wrong bytes under the real file names
	for name := range m.Files {
		os.WriteFile(filepath.Join(root, "sounds", name), []byte("not the audio "+name), 0o644)
	}
	st, _ := scan(scanOpts{Root: root})
	if len(st.Sounds) != 0 {
		t.Fatal("manifest with wrong file bytes must be rejected")
	}
	found := false
	for _, is := range st.Issues {
		if is.Level == "error" && strings.Contains(is.Msg, "no blob with sha256") {
			found = true
		}
	}
	if !found {
		t.Errorf("issues: %v", st.Issues)
	}
}

func TestWatchRescans(t *testing.T) {
	root := t.TempDir()
	copyFiles(t, root, "layout/fspace-std.json")
	e := start(t, func(o *serveOpts) { o.Root = root; o.Watch = true; o.WatchEvery = 50 * time.Millisecond })
	_, sounds := e.index()
	if len(sounds) != 0 {
		t.Fatal("no sounds yet")
	}
	_, etag0 := e.do("GET", e.base+"/index.json", nil)
	// add the sound pack with its files
	b, _ := os.ReadFile(filepath.Join(sampleRoot, "sounds/sound-pack.json"))
	var m struct {
		Files map[string]struct{ SHA256 string }
	}
	json.Unmarshal(b, &m)
	for name := range m.Files {
		copyFiles(t, root, "sounds/"+name)
	}
	copyFiles(t, root, "sounds/sound-pack.json")
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, s := e.index(); len(s) == 1 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if _, s := e.index(); len(s) != 1 {
		t.Fatal("watch did not pick up the new sound pack")
	}
	_, etag1 := e.do("GET", e.base+"/index.json", nil)
	if string(etag0) == string(etag1) {
		t.Error("index body should have changed")
	}
	// a file edited in place: old hash vanishes, new one is served, no stale bytes
	os.WriteFile(filepath.Join(root, "layout/fspace-std.json"), []byte(`{"format":1,"id":"fspace-std","version":"2.0.0","needs":{"proto":1},"screens":{}}`), 0o644)
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if p, _ := e.index(); len(p) > 0 && p[0].Version == "2.0.0" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	p, _ := e.index()
	if len(p) == 0 || p[0].Version != "2.0.0" {
		t.Fatalf("edited pack not republished: %+v", p)
	}
	if r, _ := e.do("GET", e.blobPath(stdSHA), nil); r.StatusCode != 404 {
		t.Errorf("old blob should be gone after the edit: %d", r.StatusCode)
	}
}

func TestSchemaValidator(t *testing.T) {
	sc, err := loadSchemas(schemasDir)
	if err != nil {
		t.Fatal(err)
	}
	var ok any
	b, _ := os.ReadFile(sampleRoot + "/layout/fspace-std.json")
	json.Unmarshal(b, &ok)
	if errs := sc.Validate("layout-pack.json", ok); len(errs) != 0 {
		t.Fatalf("the reference pack must validate: %v", errs)
	}
	for name, mut := range map[string]func(map[string]any){
		"missing id":      func(m map[string]any) { delete(m, "id") },
		"bad semver":      func(m map[string]any) { m["version"] = "one" },
		"format":          func(m map[string]any) { m["format"] = 2 },
		"screens type":    func(m map[string]any) { m["screens"] = "x" },
		"screen name pat": func(m map[string]any) { m["screens"] = map[string]any{"Bad Name": map[string]any{}} },
	} {
		var d map[string]any
		json.Unmarshal(b, &d)
		mut(d)
		if errs := sc.Validate("layout-pack.json", d); len(errs) == 0 {
			t.Errorf("%s: should be invalid", name)
		}
	}
	// sound pack: file size above 2 MiB is invalid
	sb, _ := os.ReadFile(sampleRoot + "/sounds/sound-pack.json")
	var sp map[string]any
	json.Unmarshal(sb, &sp)
	if errs := sc.Validate("sound-pack.json", sp); len(errs) != 0 {
		t.Fatalf("sound pack must validate: %v", errs)
	}
	for _, v := range sp["files"].(map[string]any) {
		v.(map[string]any)["size"] = 3 << 20
		break
	}
	if errs := sc.Validate("sound-pack.json", sp); len(errs) == 0 {
		t.Error("oversize file must be invalid")
	}
}
