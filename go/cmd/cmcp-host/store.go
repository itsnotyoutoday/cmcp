package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Limits from spec 8.4 / 10.
const (
	maxLayoutPack    = 1 << 20
	maxSoundFile     = 2 << 20
	maxSoundPack     = 16 << 20
	maxInlinePack    = 128 << 10
	maxThemeGPU      = 256 << 10
	maxThemeCell     = 64 << 10
	maxThemeCombined = 320 << 10
	maxThemeInline   = 64 << 10
	kindTheme        = "theme"
	maxIngestFile    = 64 << 20
	kindLayout       = "layout"
	kindSounds       = "sounds"
	kindArt          = "art"
	ctJSON           = "application/json"
	ctOGG            = "audio/ogg"
	ctWAV            = "audio/wav"
	ctOctet          = "application/octet-stream"
	immutableCache   = "public, max-age=31536000, immutable"
)

type Sig struct {
	Alg string `json:"alg"`
	Key string `json:"key"`
	Sig string `json:"sig"`
}

// PackRef is the schemas/common.json#/$defs/packref shape.
type PackRef struct {
	ID      string         `json:"id"`
	Kind    string         `json:"kind"`
	Version string         `json:"version"`
	SHA256  string         `json:"sha256,omitempty"`
	Size    int64          `json:"size,omitempty"`
	Inline  *bool          `json:"inline,omitempty"`
	URL     string         `json:"url,omitempty"`
	Sig     *Sig           `json:"sig,omitempty"`
	Needs   map[string]any `json:"needs,omitempty"`
	// Renditions: kind theme only (spec 19.1), one self-contained file per render class.
	Renditions map[string]*Rendition `json:"renditions,omitempty"`
}

type Rendition struct {
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
	Inline *bool  `json:"inline,omitempty"`
	URL    string `json:"url,omitempty"`
	Sig    *Sig   `json:"sig,omitempty"`
}

type Blob struct {
	SHA     string
	Size    int64
	Rel     string
	Abs     string
	Data    []byte // synthetic blobs live in memory
	CType   string
	ModTime time.Time
	Owners  []string // pack ids that are, or list, this blob
	Invalid bool     // a manifest that failed validation: not published
}

type Issue struct {
	Level string `json:"level"` // error | warn
	Rel   string `json:"rel,omitempty"`
	Msg   string `json:"msg"`
}

type synth struct {
	Mode  string
	Blob  *Blob
	Ref   PackRef
	Sound bool
}

type Store struct {
	Root     string
	RootReal string
	Blobs    map[string]*Blob
	Packs    []PackRef // layout and art
	Sounds   []PackRef
	Issues   []Issue
	Synth    []synth
	Gen      int64
	Made     time.Time
	TreeSig  string
	themes   map[string]*PackRef
}

type scanOpts struct {
	Root         string
	Schemas      *schemaSet
	ServeInvalid bool
}

func contentType(rel string, data []byte) string {
	switch strings.ToLower(path.Ext(rel)) {
	case ".json":
		return ctJSON
	case ".ogg", ".oga":
		return ctOGG
	case ".wav":
		return ctWAV
	case ".mp3":
		return "audio/mpeg"
	}
	return ctOctet
}

func sha256hex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// treeSig is a cheap fingerprint of names, sizes and mtimes, used by --watch.
func treeSig(root string) string {
	h := sha256.New()
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if fi, e := d.Info(); e == nil {
			fmt.Fprintf(h, "%s|%d|%d\n", p, fi.Size(), fi.ModTime().UnixNano())
		}
		return nil
	})
	return hex.EncodeToString(h.Sum(nil))
}

func scan(o scanOpts) (*Store, error) {
	abs, err := filepath.Abs(o.Root)
	if err != nil {
		return nil, err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, err
	}
	if fi, err := os.Stat(real); err != nil || !fi.IsDir() {
		return nil, fmt.Errorf("content root %s is not a directory", o.Root)
	}
	st := &Store{Root: abs, RootReal: real, Blobs: map[string]*Blob{}, Made: time.Now(), TreeSig: treeSig(real)}
	byRel := map[string]*Blob{}
	var rels []string
	err = filepath.WalkDir(real, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			st.warn(p, "unreadable: %v", err)
			return nil
		}
		name := d.Name()
		if p != real && strings.HasPrefix(name, ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(real, p)
		rel = filepath.ToSlash(rel)
		if d.Type()&fs.ModeSymlink != 0 {
			st.warn(rel, "symlink skipped (the host never follows symlinks)")
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if strings.HasSuffix(name, ".sig") {
			return nil // signature sidecar
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		if fi.Size() > maxIngestFile {
			st.warn(rel, "larger than %d bytes, skipped", maxIngestFile)
			return nil
		}
		if fi.Size() == 0 {
			st.warn(rel, "empty file skipped")
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			st.warn(rel, "unreadable: %v", err)
			return nil
		}
		sum := sha256hex(data)
		b := byRel[rel]
		if ex, ok := st.Blobs[sum]; ok {
			byRel[rel] = ex
			rels = append(rels, rel)
			return nil
		}
		b = &Blob{SHA: sum, Size: int64(len(data)), Rel: rel, Abs: p, CType: contentType(rel, data), ModTime: fi.ModTime()}
		st.Blobs[sum] = b
		byRel[rel] = b
		rels = append(rels, rel)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(rels)
	if o.Schemas == nil {
		st.warn("", "schemas directory not found: manifests are classified but not schema-validated")
	}
	for _, rel := range rels {
		b := byRel[rel]
		if b.Rel != rel || !strings.EqualFold(path.Ext(rel), ".json") {
			continue
		}
		st.classify(o, b, byRel)
	}
	for _, r := range st.themes {
		st.Packs = append(st.Packs, *r)
	}
	sort.Slice(st.Packs, func(i, j int) bool { return refLess(st.Packs[i], st.Packs[j]) })
	sort.Slice(st.Sounds, func(i, j int) bool { return refLess(st.Sounds[i], st.Sounds[j]) })
	st.buildSynth()
	return st, nil
}

func refLess(a, b PackRef) bool {
	if a.ID != b.ID {
		return a.ID < b.ID
	}
	if a.Version != b.Version {
		return a.Version < b.Version
	}
	return a.SHA256 < b.SHA256
}

func (st *Store) warn(rel, f string, a ...any) {
	st.Issues = append(st.Issues, Issue{"warn", rel, fmt.Sprintf(f, a...)})
}
func (st *Store) errf(rel, f string, a ...any) {
	st.Issues = append(st.Issues, Issue{"error", rel, fmt.Sprintf(f, a...)})
}

func (st *Store) classify(o scanOpts, b *Blob, byRel map[string]*Blob) {
	data, err := os.ReadFile(b.Abs)
	if err != nil {
		return
	}
	var doc map[string]any
	if json.Unmarshal(data, &doc) != nil || doc == nil {
		return
	}
	if f, _ := doc["format"].(float64); f != 1 {
		return
	}
	if k, _ := doc["kind"].(string); k == kindTheme {
		st.classifyTheme(o, b, doc)
		return
	}
	var kind, schema string
	switch {
	case doc["files"] != nil && doc["events"] != nil:
		kind, schema = kindSounds, "sound-pack.json"
	case doc["screens"] != nil:
		kind, schema = kindLayout, "layout-pack.json"
	default:
		return // sprites, recipes, era maps...: published as plain blobs
	}
	id, _ := doc["id"].(string)
	ver, _ := doc["version"].(string)
	b.Owners = appendUniq(b.Owners, id)
	bad := false
	if o.Schemas != nil {
		for _, m := range o.Schemas.Validate(schema, doc) {
			st.errf(b.Rel, "%s: %s", schema, m)
			bad = true
		}
	}
	if kind == kindLayout && b.Size > maxLayoutPack {
		st.errf(b.Rel, "layout pack is %d bytes, over the 1 MiB cap", b.Size)
		bad = true
	}
	if kind == kindSounds {
		if files, ok := doc["files"].(map[string]any); ok {
			var total int64
			dir := path.Dir(b.Rel)
			for name, v := range files {
				fm, _ := v.(map[string]any)
				want, _ := fm["sha256"].(string)
				size, _ := fm["size"].(float64)
				total += int64(size)
				fb := st.Blobs[want]
				if fb == nil {
					st.errf(b.Rel, "file %q: no blob with sha256 %s in the content root", name, short(want))
					bad = true
					continue
				}
				if int64(size) != fb.Size {
					st.errf(b.Rel, "file %q: manifest size %d but blob is %d bytes", name, int64(size), fb.Size)
					bad = true
				}
				if fb.Size > maxSoundFile {
					st.errf(b.Rel, "file %q is %d bytes, over the 2 MiB cap", name, fb.Size)
					bad = true
				}
				// By name next to the manifest: must exist inside the root and agree with the hash.
				if nb := byRel[path.Join(dir, name)]; nb != nil && nb.SHA != want {
					st.errf(b.Rel, "file %q on disk has sha256 %s, manifest says %s", name, short(nb.SHA), short(want))
					bad = true
				} else if nb == nil {
					st.warn(b.Rel, "file %q not found by name next to the manifest (matched by hash instead)", name)
				}
				fb.Owners = appendUniq(fb.Owners, id)
			}
			if total > maxSoundPack {
				st.errf(b.Rel, "files add up to %d bytes, over the 16 MiB sound pack cap", total)
				bad = true
			}
		}
	}
	ref := PackRef{ID: id, Kind: kind, Version: ver, SHA256: b.SHA, Size: b.Size}
	if n, ok := doc["needs"].(map[string]any); ok {
		if pr, ok := n["proto"].(float64); ok {
			ref.Needs = map[string]any{"proto": int(pr)}
		}
	}
	if sd, err := os.ReadFile(b.Abs + ".sig"); err == nil {
		var sg Sig
		if json.Unmarshal(sd, &sg) == nil {
			if e := verifySig(sg, b.SHA); e != nil {
				st.errf(b.Rel, "signature sidecar rejected: %v", e)
			} else {
				ref.Sig = &sg
			}
		} else {
			st.errf(b.Rel, "signature sidecar is not JSON")
		}
	}
	if bad {
		b.Invalid = true
		return
	}
	if kind == kindSounds {
		st.Sounds = append(st.Sounds, ref)
	} else {
		st.Packs = append(st.Packs, ref)
	}
}

// classifyTheme groups the files of one theme version: the combined file (no "rendition" member) and the
// per-class renditions ("rendition": "gpu" | "cell"), into one packref (spec 8.1, 19.1).
func (st *Store) classifyTheme(o scanOpts, b *Blob, doc map[string]any) {
	id, _ := doc["id"].(string)
	ver, _ := doc["version"].(string)
	rend, _ := doc["rendition"].(string)
	b.Owners = appendUniq(b.Owners, id)
	bad := false
	if o.Schemas != nil {
		for _, m := range o.Schemas.Validate("theme-pack.json", doc) {
			st.errf(b.Rel, "theme-pack.json: %s", m)
			bad = true
		}
	}
	limit := int64(maxThemeCombined)
	switch rend {
	case "":
	case "gpu":
		limit = maxThemeGPU
	case "cell":
		limit = maxThemeCell
	default:
		st.errf(b.Rel, "rendition %q is neither gpu nor cell", rend)
		bad = true
	}
	if b.Size > limit {
		st.errf(b.Rel, "theme file is %d bytes, over the %d byte cap for its kind", b.Size, limit)
		bad = true
	}
	if bad {
		b.Invalid = true
		return
	}
	key := id + "@" + ver
	if st.themes == nil {
		st.themes = map[string]*PackRef{}
	}
	ref := st.themes[key]
	if ref == nil {
		ref = &PackRef{ID: id, Kind: kindTheme, Version: ver}
		if n, ok := doc["needs"].(map[string]any); ok {
			if pr, ok := n["proto"].(float64); ok {
				ref.Needs = map[string]any{"proto": int(pr)}
			}
		}
		st.themes[key] = ref
	}
	var sg *Sig
	if sd, err := os.ReadFile(b.Abs + ".sig"); err == nil {
		var s Sig
		if json.Unmarshal(sd, &s) != nil {
			st.errf(b.Rel, "signature sidecar is not JSON")
		} else if e := verifySig(s, b.SHA); e != nil {
			st.errf(b.Rel, "signature sidecar rejected: %v", e)
		} else {
			sg = &s
		}
	}
	if rend == "" {
		ref.SHA256, ref.Size, ref.Sig = b.SHA, b.Size, sg
	} else {
		if ref.Renditions == nil {
			ref.Renditions = map[string]*Rendition{}
		}
		ref.Renditions[rend] = &Rendition{SHA256: b.SHA, Size: b.Size, Sig: sg}
	}
}

func appendUniq(s []string, v string) []string {
	for _, e := range s {
		if e == v {
			return s
		}
	}
	return append(s, v)
}

func short(h string) string {
	if len(h) > 12 {
		return h[:12] + "…"
	}
	return h
}

// verifySig checks sig over the 32 raw bytes of the pack's SHA-256 digest (spec 8.8).
func verifySig(sg Sig, shaHex string) error {
	if sg.Alg != "ed25519" {
		return fmt.Errorf("alg %q is not ed25519", sg.Alg)
	}
	key, err := base64.StdEncoding.DecodeString(sg.Key)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return fmt.Errorf("key is not a base64 ed25519 public key")
	}
	sig, err := base64.StdEncoding.DecodeString(sg.Sig)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return fmt.Errorf("sig is not a base64 ed25519 signature")
	}
	dig, err := hex.DecodeString(shaHex)
	if err != nil || len(dig) != 32 {
		return fmt.Errorf("bad digest")
	}
	if !ed25519.Verify(key, dig, sig) {
		return fmt.Errorf("signature does not verify")
	}
	return nil
}

// Lookup returns the blob for sha. A manifest that failed validation is hidden unless serveInvalid;
// synthetic fault blobs are visible only while their mode is active.
func (st *Store) Lookup(sha string, serveInvalid bool, active func(string) bool) *Blob {
	if b, ok := st.Blobs[sha]; ok && (!b.Invalid || serveInvalid) {
		return b
	}
	for _, s := range st.Synth {
		if s.Blob.SHA == sha && active(s.Mode) {
			return s.Blob
		}
	}
	return nil
}

type indexView struct {
	Origin string
	Base   string
	Game   string
	Inline bool
	Active func(string) bool
}

func (v indexView) decorate(r PackRef) PackRef {
	limit := int64(maxInlinePack)
	if r.Kind == kindTheme {
		limit = maxThemeInline // spec 8.2: each theme file at most 64 KiB inline
	}
	url := func(sha string) string { return v.Origin + normBase(v.Base) + "/blob/" + sha }
	if r.SHA256 != "" {
		if v.Origin != "" {
			r.URL = url(r.SHA256)
		}
		if v.Inline && r.Size <= limit {
			t := true
			r.Inline = &t
		}
	}
	if r.Renditions != nil {
		m := map[string]*Rendition{}
		for k, x := range r.Renditions {
			c := *x
			if v.Origin != "" {
				c.URL = url(c.SHA256)
			}
			if v.Inline && c.Size <= limit {
				t := true
				c.Inline = &t
			}
			m[k] = &c
		}
		r.Renditions = m
	}
	return r
}

func (st *Store) refs(v indexView) (packs, sounds []PackRef) {
	packs, sounds = []PackRef{}, []PackRef{}
	for _, r := range st.Packs {
		packs = append(packs, v.decorate(r))
	}
	for _, r := range st.Sounds {
		sounds = append(sounds, v.decorate(r))
	}
	for _, s := range st.Synth {
		if s.Ref.ID == "" || !v.Active(s.Mode) {
			continue
		}
		if s.Sound {
			sounds = append(sounds, v.decorate(s.Ref))
		} else {
			packs = append(packs, v.decorate(s.Ref))
		}
	}
	return
}

// IndexJSON is B/index.json (schemas/cmcp-index.json).
func (st *Store) IndexJSON(v indexView) []byte {
	packs, sounds := st.refs(v)
	doc := map[string]any{"format": 1, "generated": st.Made.UnixMilli(), "packs": packs, "sounds": sounds}
	if v.Game != "" {
		doc["game"] = v.Game
	}
	b, _ := json.MarshalIndent(doc, "", " ")
	return append(b, '\n')
}

// WelcomeJSON is B/welcome.json: the assets and packs members of a Cobra.Welcome, ready to merge.
func (st *Store) WelcomeJSON(v indexView) []byte {
	packs, sounds := st.refs(v)
	all := append(append([]PackRef{}, packs...), sounds...)
	doc := map[string]any{"assets": map[string]any{"origin": v.Origin, "base": normBase(v.Base)}, "packs": all}
	b, _ := json.MarshalIndent(doc, "", " ")
	return append(b, '\n')
}

func jsonCompact(v any) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.Encode(v)
	return bytes.TrimRight(buf.Bytes(), "\n")
}

// buildSynth creates the in-memory blobs that the fault modes bad_pack, bad_recipe and too_large announce.
func (st *Store) buildSynth() {
	add := func(mode string, doc []byte, id, kind string, sound bool) *Blob {
		sum := sha256hex(doc)
		b := &Blob{SHA: sum, Size: int64(len(doc)), Data: doc, CType: ctJSON, Rel: "(synthetic " + mode + ")", Owners: []string{id}}
		st.Synth = append(st.Synth, synth{Mode: mode, Blob: b, Ref: PackRef{ID: id, Kind: kind, Version: "1.0.0", SHA256: sum, Size: b.Size}, Sound: sound})
		return b
	}
	// bad_pack: right hash, not a valid layout pack.
	add("bad_pack", jsonCompact(map[string]any{"format": 1, "id": "fault-bad-pack", "version": "1.0.0", "screens": "not an object"}), "fault-bad-pack", kindLayout, false)
	// bad_recipe: a sound pack whose one recipe has 50 voices and lasts 60 s (over the spec/10 limits).
	voices := make([]any, 50)
	for i := range voices {
		voices[i] = map[string]any{"type": "osc", "wave": "sine", "freq": map[string]any{"start": 220 + i*10}, "amp": map[string]any{"peak": 0.01}}
	}
	add("bad_recipe", jsonCompact(map[string]any{"format": 1, "id": "fault-bad-recipe", "version": "1.0.0",
		"files":   map[string]any{},
		"recipes": map[string]any{"huge": map[string]any{"format": 1, "id": "huge", "duration": 60, "voices": voices}},
		"events":  map[string]any{"boom": []any{map[string]any{"recipe": "huge"}}}}), "fault-bad-recipe", kindSounds, true)
	// too_large: a layout pack one byte over 1 MiB, and a sound pack naming a file one byte over 2 MiB.
	head := jsonCompact(map[string]any{"format": 1, "id": "fault-too-large", "version": "1.0.0", "screens": map[string]any{}})
	big := append(append([]byte{}, head...), bytes.Repeat([]byte(" "), maxLayoutPack+1-len(head))...)
	add("too_large", big, "fault-too-large", kindLayout, false)
	wav := bytes.Repeat([]byte{0}, maxSoundFile+1)
	wsum := sha256hex(wav)
	st.Synth = append(st.Synth, synth{Mode: "too_large", Blob: &Blob{SHA: wsum, Size: int64(len(wav)), Data: wav, CType: ctWAV, Rel: "(synthetic too_large wav)", Owners: []string{"fault-too-large-sounds"}}})
	add("too_large", jsonCompact(map[string]any{"format": 1, "id": "fault-too-large-sounds", "version": "1.0.0",
		"files":  map[string]any{"big.wav": map[string]any{"sha256": wsum, "size": len(wav), "format": "wav", "duration_ms": 1000, "source": "generated", "author": "cmcp-host", "license": "CC0-1.0"}},
		"events": map[string]any{"big": []any{map[string]any{"sample": "big.wav"}}}}), "fault-too-large-sounds", kindSounds, true)
}
