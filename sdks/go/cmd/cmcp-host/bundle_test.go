package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsnotyoutoday/cmcp/sdks/go/fetch"
	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
)

const repoDir = "../../../.."

func testKey(t *testing.T) string {
	k := filepath.Join(t.TempDir(), "k.key")
	if err := cmdKeygen([]string{"-out", k}, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	return k
}

func buildTest(t *testing.T, origin string) (bundleOpts, *bundleResult) {
	t.Helper()
	o := bundleOpts{Repo: repoDir, Out: filepath.Join(t.TempDir(), "public"), Origin: origin, Base: "/cmcp/v1", Game: "g", KeyPath: testKey(t), Schemas: schemasDir, State: t.TempDir()}
	o.Deploy = filepath.Join(filepath.Dir(o.Out), "deploy")
	res, err := buildBundle(o)
	if err != nil {
		t.Fatal(err)
	}
	return o, res
}

func TestBundleBuildsAndVerifies(t *testing.T) {
	o, res := buildTest(t, "https://packs.example.org")
	if probs := verifyBundle(o.Out, o.Origin, o.Base, res.Key); len(probs) > 0 {
		t.Fatalf("%v", probs)
	}
	// every URL uses the configured origin and nothing else
	idx, _ := os.ReadFile(filepath.Join(o.Out, "cmcp/v1/index.json"))
	if !strings.Contains(string(idx), "https://packs.example.org/cmcp/v1/blob/") || strings.Contains(string(idx), "127.0.0.1") || strings.Contains(string(idx), "pages.dev") {
		t.Error("index must use only the configured origin")
	}
	// the signatures verify with the core's own verifier (go/fetch)
	var doc struct{ Packs, Sounds []PackRef }
	json.Unmarshal(idx, &doc)
	signed := 0
	check := func(sha string, s *Sig) {
		if s == nil {
			t.Errorf("%s unsigned", short(sha))
			return
		}
		if err := fetch.VerifySignature(sha, msg.Signature{Alg: s.Alg, Key: s.Key, Sig: s.Sig}); err != nil {
			t.Errorf("%s: %v", short(sha), err)
		}
		signed++
	}
	for _, p := range append(doc.Packs, doc.Sounds...) {
		if p.SHA256 != "" {
			check(p.SHA256, p.Sig)
		}
		for _, r := range p.Renditions {
			check(r.SHA256, r.Sig)
		}
	}
	if signed < 30 {
		t.Errorf("only %d signatures", signed)
	}
	// allowed files only; the public folder holds no deploy files and no keys
	filepath.WalkDir(o.Out, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && (strings.HasSuffix(p, ".key") || strings.HasSuffix(p, ".sh") || strings.Contains(p, "bundle-manifest")) {
			t.Errorf("%s must not be in the public folder", p)
		}
		return nil
	})
	// headers: immutable blobs, short index, CORS, <= 100 rules
	h, _ := os.ReadFile(filepath.Join(o.Out, "_headers"))
	hs := string(h)
	for _, want := range []string{"/cmcp/v1/blob/*\n  Cache-Control: public, max-age=31536000, immutable", "/cmcp/v1/index.json\n  Cache-Control: no-cache", "Access-Control-Allow-Origin: *"} {
		if !strings.Contains(hs, want) {
			t.Errorf("_headers lacks %q", want)
		}
	}
	rules := 0
	for _, l := range strings.Split(hs, "\n") {
		if strings.HasPrefix(l, "/") {
			rules++
		}
	}
	if rules > pagesMaxRules {
		t.Errorf("%d rules, Pages allows %d", rules, pagesMaxRules)
	}
	// licences: CC0 only
	lb, _ := os.ReadFile(filepath.Join(o.Out, "cmcp/v1/licenses.json"))
	var lic struct{ Sounds []map[string]any }
	json.Unmarshal(lb, &lic)
	if len(lic.Sounds) < 60 {
		t.Errorf("licence manifest lists %d sounds", len(lic.Sounds))
	}
	for _, s := range lic.Sounds {
		if s["license"] != "CC0-1.0" || s["source"] != "generated" {
			t.Errorf("%v", s)
		}
	}
	// tampering is caught
	var blob string
	for _, f := range res.Files {
		if strings.Contains(f.Path, "/blob/") {
			blob = filepath.Join(o.Out, f.Path)
			break
		}
	}
	os.WriteFile(blob, []byte("tampered"), 0o644)
	if probs := verifyBundle(o.Out, o.Origin, o.Base, res.Key); len(probs) == 0 {
		t.Error("a tampered blob must be detected")
	}
	// refuses to overwrite without --force; deploy configs written
	if _, err := buildBundle(o); err == nil {
		t.Error("non-empty output must need --force")
	}
	for _, f := range []string{"cors-r2.json", "cors-s3.json", "nginx-cmcp.conf", "Caddyfile", "upload-s3-compatible.sh", "bundle-manifest.json"} {
		if _, err := os.Stat(filepath.Join(o.Deploy, f)); err != nil {
			t.Error(err)
		}
	}
	up, _ := os.ReadFile(filepath.Join(o.Deploy, "upload-s3-compatible.sh"))
	if !strings.Contains(string(up), `APPLY:-0`) || !strings.Contains(string(up), "immutable") {
		t.Error("upload script must be a dry run by default and carry cache headers")
	}
}

func TestBundleLocalTLSVerifyClient(t *testing.T) {
	o, _ := buildTest(t, "https://packs.example.org")
	var out strings.Builder
	if err := verifyBundleLocalTLS(o, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "0 failed, 0 downloads dropped") {
		t.Errorf("%s", out.String())
	}
}

func TestBundleOriginAndKeyRules(t *testing.T) {
	for _, bad := range []string{"http://packs.example.org", "https://packs.example.org/x", "packs.example.org", "https://"} {
		o := bundleOpts{Repo: repoDir, Out: filepath.Join(t.TempDir(), "p"), Origin: bad, Base: "/cmcp/v1", Schemas: schemasDir}
		if _, err := buildBundle(o); err == nil {
			t.Errorf("origin %q must be refused", bad)
		}
	}
	if err := refuseInRepo(filepath.Join(repoDir, "signing.key")); err == nil {
		t.Error("a key inside the repository must be refused")
	}
	if err := cmdKeygen([]string{"-out", filepath.Join(repoDir, "dist-test.key")}, &strings.Builder{}); err == nil {
		t.Error("keygen must refuse a path in the repository")
		os.Remove(filepath.Join(repoDir, "dist-test.key"))
	}
}

// Allowed source roots: symlinks, files outside the roots, trek_sounds and non-CC0 sounds are all refused.
func TestBundleSourceRoots(t *testing.T) {
	repo := t.TempDir()
	mk := func(rel, body string) string {
		p := filepath.Join(repo, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(body), 0o644)
		return p
	}
	mk("examples/packs/fspace-std/pack.json", "{}")
	mk("assets/sounds/a.ogg", "x")
	mk("assets/sounds/sound-pack.json", `{"license":"CC0-1.0","files":{"a.ogg":{"license":"CC0-1.0","source":"generated"}}}`)
	if _, err := bundleSources(repo); err != nil {
		t.Fatalf("clean fixture: %v", err)
	}
	// non-CC0 sound
	mk("assets/sounds/sound-pack.json", `{"license":"CC0-1.0","files":{"a.ogg":{"license":"CC-BY-4.0","source":"generated"}}}`)
	if _, err := bundleSources(repo); err == nil {
		t.Error("CC-BY sound must be refused")
	}
	mk("assets/sounds/sound-pack.json", `{"license":"CC0-1.0","files":{"a.ogg":{"license":"CC0-1.0","source":"https://example.org/a.ogg"}}}`)
	if _, err := bundleSources(repo); err == nil {
		t.Error("a non-generated source must be refused")
	}
	// symlink to a trek_sounds-like folder outside the repo
	outside := filepath.Join(t.TempDir(), "trek_sounds")
	os.MkdirAll(outside, 0o755)
	os.WriteFile(filepath.Join(outside, "b.ogg"), []byte("y"), 0o644)
	os.Symlink(filepath.Join(outside, "b.ogg"), filepath.Join(repo, "assets/sounds/b.ogg"))
	mk("assets/sounds/sound-pack.json", `{"license":"CC0-1.0","files":{"b.ogg":{"license":"CC0-1.0","source":"generated"}}}`)
	if _, err := bundleSources(repo); err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Errorf("symlink to trek_sounds must be refused: %v", err)
	}
	// a path with trek_sounds in it, even a regular file, is refused
	real := mustReal(repo)
	if err := checkSource(real, "assets/sounds", filepath.Join(repo, "assets/sounds", "trek_sounds_x.ogg")); err == nil {
		t.Error("trek_sounds paths must be refused")
	}
	// outside the allowed root
	mk("secret/s.json", "{}")
	if err := checkSource(real, "assets/sounds", filepath.Join(repo, "secret/s.json")); err == nil {
		t.Error("files outside the allowed root must be refused")
	}
	// the real repo passes and contains only the allowed roots
	srcs, err := bundleSources(repoDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range srcs {
		abs := mustReal(s.Src)
		ok := false
		for _, r := range []string{"examples/packs/fspace-std", "packs", "examples/themes", "assets/sounds"} {
			if within(mustReal(filepath.Join(repoDir, r)), abs) {
				ok = true
			}
		}
		if !ok || strings.Contains(strings.ToLower(abs), "trek_sounds") {
			t.Errorf("%s is outside the allowed roots", abs)
		}
	}
}
