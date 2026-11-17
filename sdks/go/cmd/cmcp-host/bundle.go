package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// publish-bundle builds a static folder for a public host (Cloudflare Pages, R2/S3 + CDN, GitHub Pages, nginx,
// Caddy) from the repository's real packs. It never contacts anything and never reads credentials.
//
// Sources are a closed list of repository roots (see bundleSources); anything else, any symlink, any path
// containing "trek_sounds", and any sound that is not generated CC0 is refused.

const (
	defaultBundleOrigin = "https://cmcp-packs.pages.dev"
	pagesMaxFiles       = 20000
	pagesMaxFileBytes   = 25 << 20
	pagesMaxRules       = 100
	maxSoundManifest    = 256 << 10
)

type bundleOpts struct {
	Repo, Out, Deploy, Origin, Base, Game, KeyPath, Schemas string
	Force, NoVerify                                         bool
	State                                                   string
}

type bundleFile struct {
	Path        string `json:"path"` // relative to the public folder
	SHA256      string `json:"sha256"`
	Size        int64  `json:"size"`
	ContentType string `json:"content_type"`
	Cache       string `json:"cache_control"`
}

type bundleResult struct {
	Files    []bundleFile
	Total    int64
	Key      string // public key, base64 ("" = unsigned)
	Store    *Store
	Warnings []string
}

var reOrigin = regexp.MustCompile(`^https://[A-Za-z0-9.-]+(:[0-9]+)?$`)

type srcFile struct{ Src, Dst string }

// checkSource enforces the allowed-roots rule: a regular file (never a symlink) whose real path lies inside
// the real path of an allowed root under the repository, and never anywhere near trek_sounds.
func checkSource(repoReal, root, p string) error {
	if strings.Contains(strings.ToLower(p), "trek_sounds") {
		return fmt.Errorf("refusing %s: trek_sounds is never published", p)
	}
	fi, err := os.Lstat(p)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("refusing %s: not a regular file (symlinks are never followed)", p)
	}
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		return err
	}
	rootReal, err := filepath.EvalSymlinks(filepath.Join(repoReal, filepath.FromSlash(root)))
	if err != nil {
		return err
	}
	if !within(rootReal, real) || strings.Contains(strings.ToLower(real), "trek_sounds") {
		return fmt.Errorf("refusing %s: outside the allowed source root %s", p, root)
	}
	return nil
}

// bundleSources lists what may be published: the std pack, the empire packs, the themes, the generated sounds.
func bundleSources(repo string) ([]srcFile, error) {
	repoReal, err := filepath.EvalSymlinks(repo)
	if err != nil {
		return nil, err
	}
	var out []srcFile
	add := func(root, src, dst string) error {
		if err := checkSource(repoReal, root, src); err != nil {
			return err
		}
		out = append(out, srcFile{src, dst})
		return nil
	}
	if err := add("examples/packs/fspace-std", filepath.Join(repo, "examples/packs/fspace-std/pack.json"), "layout/fspace-std.json"); err != nil {
		return nil, err
	}
	empires, _ := filepath.Glob(filepath.Join(repo, "packs/fspace-*/pack.json"))
	for _, p := range empires {
		if err := add("packs", p, "layout/"+filepath.Base(filepath.Dir(p))+".json"); err != nil {
			return nil, err
		}
	}
	themes, _ := filepath.Glob(filepath.Join(repo, "examples/themes/*.json"))
	for _, p := range themes {
		if n := filepath.Base(p); n == "index.json" || n == "hosting.json" {
			continue
		}
		if err := add("examples/themes", p, "themes/"+filepath.Base(p)); err != nil {
			return nil, err
		}
	}
	// sounds: the manifest, then exactly the files it lists
	sp := filepath.Join(repo, "assets/sounds/sound-pack.json")
	if err := add("assets/sounds", sp, "sounds/sound-pack.json"); err != nil {
		return nil, err
	}
	b, err := os.ReadFile(sp)
	if err != nil {
		return nil, err
	}
	var m struct {
		License string
		Files   map[string]struct{ Source, License, Format string }
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	if m.License != "CC0-1.0" {
		return nil, fmt.Errorf("sound pack license is %q, only CC0-1.0 may be published", m.License)
	}
	names := make([]string, 0, len(m.Files))
	for n := range m.Files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		f := m.Files[n]
		if f.License != "CC0-1.0" || f.Source != "generated" {
			return nil, fmt.Errorf("sound %s: license %q source %q; only generated CC0-1.0 sounds may be published", n, f.License, f.Source)
		}
		if _, ok := safeRel(n); !ok || strings.Contains(n, "/") || (!strings.HasSuffix(n, ".ogg") && !strings.HasSuffix(n, ".wav")) {
			return nil, fmt.Errorf("sound file name %q is not a plain .ogg/.wav name", n)
		}
		if err := add("assets/sounds", filepath.Join(repo, "assets/sounds", n), "sounds/"+n); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func repoRoot(hint string) (string, error) {
	if hint != "" {
		return filepath.Abs(hint)
	}
	if d := findSchemasDir(""); d != "" {
		return filepath.Abs(filepath.Dir(d))
	}
	return "", fmt.Errorf("repository root not found: pass --repo")
}

func cmdPublishBundle(args []string, out io.Writer) error {
	fs := newFlagSet("publish-bundle")
	var o bundleOpts
	fs.StringVar(&o.Repo, "repo", "", "repository root (default: found from the schemas directory)")
	fs.StringVar(&o.Out, "out", "", "public folder to write (default REPO/dist/public)")
	fs.StringVar(&o.Deploy, "deploy-dir", "", "folder for configs and upload scripts, NOT published (default REPO/dist/deploy)")
	fs.StringVar(&o.Origin, "origin", defaultBundleOrigin, "announced origin; every URL in the manifests uses it")
	fs.StringVar(&o.Base, "base", "/cmcp/v1", "base path")
	fs.StringVar(&o.Game, "game", "frontier-space (reference)", "game name in index.json")
	fs.StringVar(&o.KeyPath, "key", "", "Ed25519 key file made by `cmcp-host keygen` (outside any repository); empty = unsigned")
	fs.StringVar(&o.Schemas, "schemas", "", "schemas directory")
	fs.StringVar(&o.State, "state", defaultStateDir(), "TLS state directory for the local verification")
	fs.BoolVar(&o.Force, "force", false, "replace an existing non-empty output folder")
	fs.BoolVar(&o.NoVerify, "no-verify", false, "skip the local TLS verify-client run")
	if err := fs.Parse(args); err != nil {
		return err
	}
	repo, err := repoRoot(o.Repo)
	if err != nil {
		return err
	}
	o.Repo = repo
	if o.Out == "" {
		o.Out = filepath.Join(repo, "dist", "public")
	}
	if o.Deploy == "" {
		o.Deploy = filepath.Join(filepath.Dir(o.Out), "deploy")
	}
	res, err := buildBundle(o)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "bundle: %s\n  origin %s  base %s  %d files  %d bytes\n  deploy files (not published): %s\n", o.Out, o.Origin, o.Base, len(res.Files), res.Total, o.Deploy)
	if res.Key == "" {
		fmt.Fprintln(out, "  WARNING: unsigned bundle (no --key)")
	} else {
		fmt.Fprintf(out, "  signed with public key %s\n", res.Key)
	}
	if probs := verifyBundle(o.Out, o.Origin, o.Base, res.Key); len(probs) > 0 {
		for _, p := range probs {
			fmt.Fprintln(out, "  PROBLEM:", p)
		}
		return fmt.Errorf("bundle verification found %d problem(s)", len(probs))
	}
	fmt.Fprintln(out, "  static verification: every file matches its hash, caps, origin, signatures and licences")
	if !o.NoVerify {
		var vo strings.Builder
		if err := verifyBundleLocalTLS(o, &vo); err != nil {
			fmt.Fprint(out, vo.String())
			return err
		}
		fmt.Fprint(out, vo.String())
	}
	return nil
}

func ctypeOf(rel string) string { return contentType(rel, nil) }

// buildBundle writes the public folder and the deploy folder. It returns what it wrote.
func buildBundle(o bundleOpts) (*bundleResult, error) {
	if !reOrigin.MatchString(o.Origin) {
		return nil, fmt.Errorf("--origin %q must be https://host[:port] with no path", o.Origin)
	}
	if err := validBase(normBaseOrSlash(o.Base)); err != nil {
		return nil, err
	}
	B := normBase(o.Base)
	if d := findSchemasDir(o.Schemas); d == "" {
		return nil, fmt.Errorf("schemas directory not found (needed to validate packs): pass --schemas")
	} else {
		o.Schemas = d
	}
	sc, err := loadSchemas(o.Schemas)
	if err != nil {
		return nil, err
	}
	var priv []byte
	var res bundleResult
	if o.KeyPath != "" {
		if err := refuseInRepo(o.KeyPath); err != nil {
			return nil, err
		}
		if outAbs, _ := filepath.Abs(o.Out); strings.HasPrefix(mustAbs(o.KeyPath), outAbs+string(filepath.Separator)) {
			return nil, fmt.Errorf("the key must not be inside the output folder")
		}
		pk, pub, err := loadKey(o.KeyPath)
		if err != nil {
			return nil, err
		}
		priv = pk
		res.Key = base64.StdEncoding.EncodeToString(pub)
	}
	srcs, err := bundleSources(o.Repo)
	if err != nil {
		return nil, err
	}
	stage, err := os.MkdirTemp("", "cmcp-bundle-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stage)
	for _, s := range srcs {
		data, err := os.ReadFile(s.Src)
		if err != nil {
			return nil, err
		}
		dst := filepath.Join(stage, filepath.FromSlash(s.Dst))
		os.MkdirAll(filepath.Dir(dst), 0o755)
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return nil, err
		}
		if priv != nil && strings.HasSuffix(s.Dst, ".json") {
			sg, _ := signDigest(priv, sha256hex(data))
			sb, _ := json.MarshalIndent(sg, "", " ")
			os.WriteFile(dst+".sig", append(sb, '\n'), 0o644)
		}
	}
	st, err := scan(scanOpts{Root: stage, Schemas: sc})
	if err != nil {
		return nil, err
	}
	for _, is := range st.Issues {
		if is.Level == "error" {
			return nil, fmt.Errorf("validation: %s: %s", is.Rel, is.Msg)
		}
		res.Warnings = append(res.Warnings, is.Rel+": "+is.Msg)
	}
	if len(st.Packs) == 0 || len(st.Sounds) == 0 {
		return nil, fmt.Errorf("nothing to publish: %d packs, %d sound packs", len(st.Packs), len(st.Sounds))
	}
	res.Store = st
	// output folder
	baseDir := filepath.Join(o.Out, filepath.FromSlash(B))
	if ents, err := os.ReadDir(o.Out); err == nil && len(ents) > 0 && !o.Force {
		return nil, fmt.Errorf("%s is not empty: use --force to replace it", o.Out)
	}
	if ents, _ := os.ReadDir(o.Out); len(ents) > 0 {
		if _, err := os.Stat(filepath.Join(o.Out, "_headers")); err != nil {
			return nil, fmt.Errorf("%s is not empty and does not look like a bundle (no _headers): refusing to delete it", o.Out)
		}
	}
	os.RemoveAll(o.Out)
	if err := os.MkdirAll(filepath.Join(baseDir, "blob"), 0o755); err != nil {
		return nil, err
	}
	write := func(rel, ctype, cache string, data []byte) error {
		p := filepath.Join(o.Out, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			return err
		}
		res.Files = append(res.Files, bundleFile{Path: rel, SHA256: sha256hex(data), Size: int64(len(data)), ContentType: ctype, Cache: cache})
		res.Total += int64(len(data))
		return nil
	}
	shas := make([]string, 0, len(st.Blobs))
	for sha := range st.Blobs {
		shas = append(shas, sha)
	}
	sort.Strings(shas)
	for _, sha := range shas {
		b := st.Blobs[sha]
		data, err := readBlob(b)
		if err != nil {
			return nil, err
		}
		if err := write(B[1:]+"/blob/"+sha, b.CType, immutableCache, data); err != nil {
			return nil, err
		}
	}
	view := indexView{Origin: o.Origin, Base: B, Game: o.Game, Active: func(string) bool { return false }}
	idx := st.IndexJSON(view)
	write(B[1:]+"/index.json", ctJSON, "no-cache", idx)
	write(B[1:]+"/welcome.json", ctJSON, "no-cache", st.WelcomeJSON(view))
	if priv != nil {
		sg, _ := signDigest(priv, sha256hex(idx))
		sb, _ := json.MarshalIndent(sg, "", " ")
		write(B[1:]+"/index.json.sig", ctJSON, "no-cache", append(sb, '\n'))
		pub, _ := base64.StdEncoding.DecodeString(res.Key)
		kid := sha256.Sum256(pub)
		kb, _ := json.MarshalIndent(map[string]string{"alg": "ed25519", "key": res.Key, "key_id": hex.EncodeToString(kid[:8])}, "", " ")
		write(B[1:]+"/signing-key.json", ctJSON, "public, max-age=3600", append(kb, '\n'))
	}
	lic, err := licenseManifest(st, o)
	if err != nil {
		return nil, err
	}
	write(B[1:]+"/licenses.json", ctJSON, "public, max-age=3600", lic)
	lt, err := os.ReadFile(filepath.Join(o.Repo, "assets/sounds/LICENSE"))
	if err != nil {
		return nil, err
	}
	if err := checkSource(mustReal(o.Repo), "assets/sounds", filepath.Join(o.Repo, "assets/sounds/LICENSE")); err != nil {
		return nil, err
	}
	write(B[1:]+"/LICENSE-sounds.txt", "text/plain; charset=utf-8", "public, max-age=3600", lt)
	write(".nojekyll", "text/plain", "", nil)
	sort.Slice(res.Files, func(i, j int) bool { return res.Files[i].Path < res.Files[j].Path })
	hdr := pagesHeaders(B, res.Files)
	if err := os.WriteFile(filepath.Join(o.Out, "_headers"), []byte(hdr), 0o644); err != nil {
		return nil, err
	}
	if err := writeDeploy(o, B, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

func mustAbs(p string) string  { a, _ := filepath.Abs(p); return a }
func mustReal(p string) string { a, _ := filepath.EvalSymlinks(p); return a }

// licenseManifest lists each sound's source and licence (CC0-1.0 only) and each pack's declared licence.
func licenseManifest(st *Store, o bundleOpts) ([]byte, error) {
	type snd struct {
		Pack, File, SHA256, Source, Author, License string
		Size                                        int64
	}
	var sounds []map[string]any
	for _, sp := range st.Sounds {
		b := st.Blobs[sp.SHA256]
		data, err := readBlob(b)
		if err != nil {
			return nil, err
		}
		var m struct {
			License string
			Files   map[string]map[string]any
		}
		json.Unmarshal(data, &m)
		names := make([]string, 0, len(m.Files))
		for n := range m.Files {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			f := m.Files[n]
			if f["license"] != "CC0-1.0" {
				return nil, fmt.Errorf("sound %s has license %v: CC0-1.0 only", n, f["license"])
			}
			sounds = append(sounds, map[string]any{"pack": sp.ID, "file": n, "sha256": f["sha256"], "size": f["size"], "source": f["source"], "author": f["author"], "license": f["license"],
				"license_url": "https://creativecommons.org/publicdomain/zero/1.0/"})
		}
	}
	var packs []map[string]any
	for _, p := range st.Packs {
		packs = append(packs, map[string]any{"id": p.ID, "kind": p.Kind, "version": p.Version, "sha256": p.SHA256, "license": "not declared in the pack: the repository's own licence applies (owner to confirm before publishing)"})
	}
	doc := map[string]any{"format": 1, "origin": o.Origin, "policy": "Audio: generated by assets/tools/gen_sounds.py, CC0-1.0 only (public domain dedication); no third-party material.",
		"sounds": sounds, "packs": packs, "sound_license_text": "LICENSE-sounds.txt"}
	b, _ := json.MarshalIndent(doc, "", " ")
	return append(b, '\n'), nil
}

// ---- verification of a built folder -------------------------------------------------------

var reBlobName = regexp.MustCompile(`^[0-9a-f]{64}$`)

// verifyBundle checks a built public folder without a server: only allowed files exist, every blob is named by
// its hash, every referenced blob exists with the right size and under its cap, every URL uses the origin, every
// signature verifies (and uses pin when given), and every sound is CC0.
func verifyBundle(dir, origin, base, pin string) []string {
	var probs []string
	bad := func(f string, a ...any) { probs = append(probs, fmt.Sprintf(f, a...)) }
	B := normBase(base)
	fixed := map[string]bool{"_headers": true, ".nojekyll": true}
	for _, n := range []string{"index.json", "index.json.sig", "welcome.json", "licenses.json", "LICENSE-sounds.txt", "signing-key.json"} {
		fixed[B[1:]+"/"+n] = true
	}
	blobs := map[string]int64{}
	count := 0
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		count++
		fi, _ := os.Lstat(p)
		if !fi.Mode().IsRegular() {
			bad("%s is not a regular file", rel)
			return nil
		}
		if fi.Size() > pagesMaxFileBytes {
			bad("%s is %d bytes, over the Cloudflare Pages 25 MiB limit", rel, fi.Size())
		}
		if h, ok := strings.CutPrefix(rel, B[1:]+"/blob/"); ok {
			data, _ := os.ReadFile(p)
			if !reBlobName.MatchString(h) {
				bad("%s: blob name is not a 64-hex sha256", rel)
			} else if sha256hex(data) != h {
				bad("%s: content hashes to %s", rel, sha256hex(data))
			}
			blobs[h] = int64(len(data))
			return nil
		}
		if !fixed[rel] {
			bad("%s is not an allowed file of the bundle", rel)
		}
		return nil
	})
	if count > pagesMaxFiles {
		bad("%d files, over the Cloudflare Pages limit of %d", count, pagesMaxFiles)
	}
	read := func(rel string) []byte {
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(B[1:]+"/"+rel)))
		if err != nil {
			bad("missing %s", rel)
		}
		return b
	}
	prefix := origin + B + "/blob/"
	referenced := map[string]bool{}
	checkRef := func(label, sha string, size int64, url string, cap int64, sig *Sig) {
		referenced[sha] = true
		got, ok := blobs[sha]
		if !ok {
			bad("%s: blob %s missing", label, short(sha))
			return
		}
		if got != size {
			bad("%s: blob is %d bytes, announced %d", label, got, size)
		}
		if cap > 0 && size > cap {
			bad("%s: %d bytes, over the cap %d", label, size, cap)
		}
		if url != prefix+sha {
			bad("%s: url %q must be exactly %s<sha256>", label, url, prefix)
		}
		if sig != nil {
			if err := verifySig(*sig, sha); err != nil {
				bad("%s: %v", label, err)
			}
			if pin != "" && sig.Key != pin {
				bad("%s: signed by key %s, not the pinned one", label, sig.Key)
			}
		} else if pin != "" {
			bad("%s: unsigned but a key is pinned", label)
		}
	}
	idxB := read("index.json")
	var idx struct {
		Packs, Sounds []PackRef
	}
	if json.Unmarshal(idxB, &idx) != nil {
		bad("index.json is not JSON")
		return probs
	}
	for _, p := range idx.Packs {
		cap := int64(maxLayoutPack)
		if p.Kind == kindTheme {
			cap = maxThemeCombined
		}
		if p.SHA256 != "" {
			checkRef(p.ID, p.SHA256, p.Size, p.URL, cap, p.Sig)
		}
		for class, r := range p.Renditions {
			c := int64(maxThemeGPU)
			if class == "cell" {
				c = maxThemeCell
			}
			checkRef(p.ID+"."+class, r.SHA256, r.Size, r.URL, c, r.Sig)
		}
	}
	for _, p := range idx.Sounds {
		checkRef(p.ID, p.SHA256, p.Size, p.URL, maxSoundManifest, p.Sig)
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(B[1:]+"/blob/"+p.SHA256)))
		if err != nil {
			continue
		}
		var m struct {
			Files map[string]struct {
				SHA256, License string
				Size            int64
			}
		}
		json.Unmarshal(data, &m)
		var total int64
		for n, f := range m.Files {
			if f.License != "CC0-1.0" {
				bad("sound %s: license %q is not CC0-1.0", n, f.License)
			}
			referenced[f.SHA256] = true
			if got, ok := blobs[f.SHA256]; !ok || got != f.Size {
				bad("sound file %s missing or wrong size", n)
			}
			if f.Size > maxSoundFile {
				bad("sound file %s over 2 MiB", n)
			}
			total += f.Size
		}
		if total > maxSoundPack {
			bad("sound pack %s totals %d bytes, over 16 MiB", p.ID, total)
		}
	}
	for h := range blobs {
		if !referenced[h] {
			bad("blob %s is not referenced by the index", short(h))
		}
	}
	// welcome and index: the origin, nothing else
	var w struct {
		Assets map[string]string
		Packs  []PackRef
	}
	if json.Unmarshal(read("welcome.json"), &w) != nil || w.Assets["origin"] != origin || w.Assets["base"] != B {
		bad("welcome.json does not announce %s %s", origin, B)
	}
	for _, p := range w.Packs {
		if p.URL != "" && !strings.HasPrefix(p.URL, prefix) {
			bad("welcome.json: url %q is not under %s", p.URL, prefix)
		}
	}
	for _, f := range []string{"index.json", "welcome.json", "licenses.json"} {
		for _, m := range regexp.MustCompile(`https?://[A-Za-z0-9.:-]+`).FindAllString(string(read(f)), -1) {
			if m != origin && !strings.HasPrefix(m, "https://creativecommons.org") {
				bad("%s mentions foreign origin %s", f, m)
			}
		}
	}
	if sb, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(B[1:]+"/index.json.sig"))); err == nil {
		var sg Sig
		if json.Unmarshal(sb, &sg) != nil || verifySig(sg, sha256hex(idxB)) != nil {
			bad("index.json.sig does not verify")
		}
	} else if pin != "" {
		bad("index.json.sig missing")
	}
	return probs
}

// ---- static handler for the built folder (local verification and preview) --------------------

type bundleServer struct {
	dir, base string
	ctype     map[string]string // path -> content type
	cache     map[string]string
}

func loadBundleServer(dir, base string, files []bundleFile) *bundleServer {
	s := &bundleServer{dir: dir, base: normBase(base), ctype: map[string]string{}, cache: map[string]string{}}
	for _, f := range files {
		s.ctype["/"+f.Path] = f.ContentType
		s.cache["/"+f.Path] = f.Cache
	}
	return s
}

func (s *bundleServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	rt, fixed := parseRoute(s.base, r.URL.Path)
	rel := ""
	switch {
	case fixed && rt.Kind == rBlob:
		rel = s.base + "/blob/" + rt.SHA
	case r.URL.Path == s.base+"/index.json" || r.URL.Path == s.base+"/welcome.json" || r.URL.Path == s.base+"/index.json.sig" || r.URL.Path == s.base+"/licenses.json" || r.URL.Path == s.base+"/signing-key.json" || r.URL.Path == s.base+"/LICENSE-sounds.txt":
		rel = r.URL.Path
	default:
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", 405)
		return
	}
	f, err := os.Open(filepath.Join(s.dir, filepath.FromSlash(rel)))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	data, _ := io.ReadAll(f)
	f.Seek(0, 0)
	h := w.Header()
	h.Set("Content-Type", s.ctype[rel])
	h.Set("Cache-Control", s.cache[rel])
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("ETag", `"sha256-`+sha256hex(data)+`"`)
	http.ServeContent(w, r, "", time.Time{}, f)
}

func readBundleManifest(deploy string) ([]bundleFile, error) {
	b, err := os.ReadFile(filepath.Join(deploy, "bundle-manifest.json"))
	if err != nil {
		return nil, err
	}
	var m struct{ Files []bundleFile }
	return m.Files, json.Unmarshal(b, &m)
}

func cmdServeBundle(args []string, out io.Writer) error {
	fs := newFlagSet("serve-bundle")
	dir := fs.String("dir", "", "built public folder")
	deploy := fs.String("deploy-dir", "", "its deploy folder (default: sibling 'deploy')")
	base := fs.String("base", "/cmcp/v1", "base path")
	listen := fs.String("listen", "127.0.0.1:4443", "loopback address")
	state := fs.String("state", defaultStateDir(), "TLS state directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *dir == "" {
		return fmt.Errorf("--dir is required")
	}
	if *deploy == "" {
		*deploy = filepath.Join(filepath.Dir(*dir), "deploy")
	}
	if !isLoopbackAddr(*listen) {
		return fmt.Errorf("--listen must be loopback")
	}
	files, err := readBundleManifest(*deploy)
	if err != nil {
		return err
	}
	t, err := ensureTLS(*state, nil)
	if err != nil {
		return err
	}
	fmt.Fprint(out, t.Describe())
	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "serving %s at https://%s%s/ (the index announces its own origin; use verify-client -origin accordingly)\n", *dir, ln.Addr(), normBase(*base))
	hs := &http.Server{Handler: loadBundleServer(*dir, *base, files), TLSConfig: t.serverConfig(nil), ReadHeaderTimeout: 10 * time.Second}
	return hs.ServeTLS(ln, "", "")
}

// verifyBundleLocalTLS rebuilds the same bundle with a localhost origin, serves it over TLS and runs the
// reference checker against it, then proves the blobs are byte-identical to the real bundle's.
func verifyBundleLocalTLS(o bundleOpts, out *strings.Builder) error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer ln.Close()
	local := "https://" + ln.Addr().String()
	tmp, err := os.MkdirTemp("", "cmcp-bundle-local-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	lo := o
	lo.Origin, lo.Out, lo.Deploy, lo.Force = local, filepath.Join(tmp, "public"), filepath.Join(tmp, "deploy"), true
	res, err := buildBundle(lo)
	if err != nil {
		return err
	}
	if probs := verifyBundle(lo.Out, local, o.Base, res.Key); len(probs) > 0 {
		return fmt.Errorf("local bundle: %s", strings.Join(probs, "; "))
	}
	// same blobs as the real bundle
	real, _ := os.ReadDir(filepath.Join(o.Out, filepath.FromSlash(normBase(o.Base)), "blob"))
	loc, _ := os.ReadDir(filepath.Join(lo.Out, filepath.FromSlash(normBase(o.Base)), "blob"))
	if len(real) != len(loc) {
		return fmt.Errorf("blob sets differ between the real and the local build")
	}
	for i := range real {
		if real[i].Name() != loc[i].Name() {
			return fmt.Errorf("blob %s differs between the real and the local build", real[i].Name())
		}
	}
	t, err := ensureTLS(o.State, nil)
	if err != nil {
		return err
	}
	hs := newTLSServer(loadBundleServer(lo.Out, o.Base, res.Files), t)
	go hs.ServeTLS(ln, "", "")
	defer hs.Close()
	var vc strings.Builder
	err = cmdVerifyClient([]string{"-origin", local, "-base", o.Base, "-ca", t.CAPath, "-schemas", o.Schemas}, &vc)
	lines := strings.Split(strings.TrimSpace(vc.String()), "\n")
	summary := lines[len(lines)-1]
	fmt.Fprintf(out, "  verify-client over local TLS (%s, pin %s...): %s\n", local, t.PinCert[:16], summary)
	if err != nil {
		return fmt.Errorf("verify-client failed:\n%s", vc.String())
	}
	return nil
}

func newTLSServer(h http.Handler, t *tlsState) *http.Server {
	return &http.Server{Handler: h, TLSConfig: t.serverConfig(nil), ReadHeaderTimeout: 10 * time.Second}
}

// ---- deploy files -------------------------------------------------------------------------

// pagesHeaders makes the Cloudflare Pages / Netlify _headers file. Pages allows 100 rules per file, so the
// per-blob Content-Type rules are limited to what fits (JSON packs first, then wav, then ogg); the client
// verifies blobs by hash and ignores Content-Type, R2/S3/nginx/Caddy configs carry exact types for all.
func pagesHeaders(B string, files []bundleFile) string {
	var b strings.Builder
	rules := 0
	rule := func(p string, kv ...string) {
		fmt.Fprintf(&b, "%s\n", p)
		for i := 0; i < len(kv); i += 2 {
			fmt.Fprintf(&b, "  %s: %s\n", kv[i], kv[i+1])
		}
		b.WriteString("\n")
		rules++
	}
	b.WriteString("# cmcp-packs: Cloudflare Pages / Netlify headers (generated by cmcp-host publish-bundle).\n# Blobs are content-addressed and immutable; the index is revalidated every time; CORS allows GET from any origin; HTTPS only.\n\n")
	rule("/*", "Access-Control-Allow-Origin", "*", "Access-Control-Allow-Methods", "GET, HEAD, OPTIONS", "Access-Control-Expose-Headers", "ETag, Content-Length, Content-Range", "X-Content-Type-Options", "nosniff", "Strict-Transport-Security", "max-age=31536000; includeSubDomains")
	rule(B+"/blob/*", "Cache-Control", immutableCache)
	rule(B+"/index.json", "Cache-Control", "no-cache", "Content-Type", ctJSON)
	rule(B+"/index.json.sig", "Cache-Control", "no-cache", "Content-Type", ctJSON)
	rule(B+"/welcome.json", "Cache-Control", "no-cache", "Content-Type", ctJSON)
	rule(B+"/licenses.json", "Cache-Control", "public, max-age=3600", "Content-Type", ctJSON)
	rule(B+"/signing-key.json", "Cache-Control", "public, max-age=3600", "Content-Type", ctJSON)
	rule(B+"/LICENSE-sounds.txt", "Cache-Control", "public, max-age=3600", "Content-Type", "text/plain; charset=utf-8")
	var blobs []bundleFile
	for _, f := range files {
		if strings.Contains(f.Path, "/blob/") {
			blobs = append(blobs, f)
		}
	}
	order := map[string]int{ctJSON: 0, ctWAV: 1, ctOGG: 2}
	sort.SliceStable(blobs, func(i, j int) bool { return order[blobs[i].ContentType] < order[blobs[j].ContentType] })
	omitted := 0
	for _, f := range blobs {
		if rules >= pagesMaxRules {
			omitted++
			continue
		}
		rule("/"+f.Path, "Content-Type", f.ContentType)
	}
	if omitted > 0 {
		fmt.Fprintf(&b, "# %d blob(s) without an explicit Content-Type rule (Pages allows %d rules): served by extension-less guess; clients ignore Content-Type and verify the SHA-256.\n", omitted, pagesMaxRules)
	}
	return b.String()
}

func writeDeploy(o bundleOpts, B string, res *bundleResult) error {
	if err := os.MkdirAll(o.Deploy, 0o755); err != nil {
		return err
	}
	w := func(name, s string, mode os.FileMode) error {
		return os.WriteFile(filepath.Join(o.Deploy, name), []byte(s), mode)
	}
	mf, _ := json.MarshalIndent(map[string]any{"origin": o.Origin, "base": B, "total_bytes": res.Total, "files": res.Files}, "", " ")
	if err := w("bundle-manifest.json", string(mf)+"\n", 0o644); err != nil {
		return err
	}
	cors := `[{"AllowedOrigins":["*"],"AllowedMethods":["GET","HEAD"],"AllowedHeaders":["*"],"ExposeHeaders":["ETag","Content-Length","Content-Range"],"MaxAgeSeconds":86400}]` + "\n"
	if err := w("cors-r2.json", cors, 0o644); err != nil {
		return err
	}
	s3 := `{"CORSRules":[{"AllowedOrigins":["*"],"AllowedMethods":["GET","HEAD"],"AllowedHeaders":["*"],"ExposeHeaders":["ETag","Content-Length","Content-Range"],"MaxAgeSeconds":86400}]}` + "\n"
	if err := w("cors-s3.json", s3, 0o644); err != nil {
		return err
	}
	if err := w("upload-s3-compatible.sh", uploadScript(B, res.Files), 0o755); err != nil {
		return err
	}
	if err := w("nginx-cmcp.conf", nginxStatic(o.Origin, B, res.Files), 0o644); err != nil {
		return err
	}
	return w("Caddyfile", caddyStatic(o.Origin, B, res.Files), 0o644)
}

func hostOf(origin string) string { return strings.TrimPrefix(origin, "https://") }

func uploadScript(B string, files []bundleFile) string {
	var b strings.Builder
	b.WriteString(`#!/bin/sh
# Upload the bundle to an S3-compatible bucket (AWS S3 or Cloudflare R2). DRY RUN by default: prints the commands.
#   APPLY=1 BUCKET=my-bucket [ENDPOINT=https://<account>.r2.cloudflarestorage.com] sh upload-s3-compatible.sh
# Needs the aws CLI configured with YOUR credentials; this script never reads or stores any. Run it from the public folder.
set -eu
: "${BUCKET:?set BUCKET}"
EP=""; [ -n "${ENDPOINT:-}" ] && EP="--endpoint-url $ENDPOINT"
run() { if [ "${APPLY:-0}" = 1 ]; then "$@"; else echo "+ $*"; fi; }
`)
	for _, f := range files {
		if f.Path == ".nojekyll" || f.Path == "_headers" {
			continue
		}
		fmt.Fprintf(&b, "run aws s3 cp $EP --content-type %q --cache-control %q %q \"s3://$BUCKET/%s\"\n", f.ContentType, f.Cache, f.Path, f.Path)
	}
	return b.String()
}

func shaOf(p string) string { return path.Base(p) }

func nginxStatic(origin, B string, files []bundleFile) string {
	var b strings.Builder
	h := hostOf(origin)
	fmt.Fprintf(&b, `# nginx: static HTTPS host for the bundle. Copy the public folder to /var/www/cmcp-packs, adjust the certificate paths.
server {
    listen 80;
    server_name %[1]s;
    return 301 https://$host$request_uri;
}
server {
    listen 443 ssl;
    http2 on;
    server_name %[1]s;
    ssl_certificate     /etc/letsencrypt/live/%[1]s/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/%[1]s/privkey.pem;
    root /var/www/cmcp-packs;
    default_type application/octet-stream;
    add_header Strict-Transport-Security "max-age=31536000; includeSubDomains" always;
    add_header Access-Control-Allow-Origin "*" always;
    add_header Access-Control-Allow-Methods "GET, HEAD, OPTIONS" always;
    add_header Access-Control-Expose-Headers "ETag, Content-Length, Content-Range" always;
    add_header X-Content-Type-Options nosniff always;
    types { application/json json; audio/ogg ogg; audio/wav wav; audio/mpeg mp3; text/plain txt; }
    location = %[2]s/index.json      { add_header Cache-Control "no-cache" always; include cmcp-cors.inc; }
    location = %[2]s/index.json.sig  { add_header Cache-Control "no-cache" always; include cmcp-cors.inc; }
    location = %[2]s/welcome.json    { add_header Cache-Control "no-cache" always; include cmcp-cors.inc; }
    # exact content type per blob (blob names have no extension); add_header does not inherit into a location that has its own, so cmcp-cors.inc repeats the server-level ones
`, h, B)
	for _, f := range files {
		if strings.Contains(f.Path, "/blob/") {
			fmt.Fprintf(&b, "    location = /%s { default_type %s; add_header Cache-Control \"%s\" always; include cmcp-cors.inc; }\n", f.Path, strings.SplitN(f.ContentType, ";", 2)[0], immutableCache)
		}
	}
	b.WriteString("    location / { return 404; }\n}\n# cmcp-cors.inc:\n#   add_header Strict-Transport-Security \"max-age=31536000; includeSubDomains\" always;\n#   add_header Access-Control-Allow-Origin \"*\" always;\n#   add_header Access-Control-Expose-Headers \"ETag, Content-Length, Content-Range\" always;\n#   add_header X-Content-Type-Options nosniff always;\n")
	return b.String()
}

func caddyStatic(origin, B string, files []bundleFile) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Caddy v2: static HTTPS host for the bundle (automatic HTTPS and HTTP->HTTPS redirect).\n%s {\n\troot * /var/www/cmcp-packs\n", hostOf(origin))
	b.WriteString("\theader {\n\t\tAccess-Control-Allow-Origin \"*\"\n\t\tAccess-Control-Expose-Headers \"ETag, Content-Length, Content-Range\"\n\t\tX-Content-Type-Options nosniff\n\t\tStrict-Transport-Security \"max-age=31536000; includeSubDomains\"\n\t}\n")
	fmt.Fprintf(&b, "\theader %s/blob/* Cache-Control %q\n\theader %s/index.json Cache-Control no-cache\n\theader %s/index.json.sig Cache-Control no-cache\n\theader %s/welcome.json Cache-Control no-cache\n", B, immutableCache, B, B, B)
	byType := map[string][]string{}
	for _, f := range files {
		if strings.Contains(f.Path, "/blob/") {
			t := strings.SplitN(f.ContentType, ";", 2)[0]
			byType[t] = append(byType[t], "/"+f.Path)
		}
	}
	types := make([]string, 0, len(byType))
	for t := range byType {
		types = append(types, t)
	}
	sort.Strings(types)
	for i, t := range types {
		fmt.Fprintf(&b, "\t@t%d path %s\n\theader @t%d Content-Type %s\n", i, strings.Join(byType[t], " "), i, t)
	}
	b.WriteString("\tfile_server\n}\n")
	return b.String()
}

var _ = strconv.Itoa
var _ = flag.ContinueOnError
var _ = shaOf
