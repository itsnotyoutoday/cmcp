package theme

import "sync"

// Registry is the client-side theme state (19.10): which announced theme packs were downloaded and verified
// (with their version and the render classes they serve), the ids and versions the client embeds, and the
// developer flag dev_force_theme_download. Resolve applies the version-override rule: a downloaded pack
// replaces the embedded theme of the same id only with a higher semver version (the flag prefers any usable
// pack); a pack without the part for the client's class is skipped and the built-in used. Safe for
// concurrent use.
type Registry struct {
	mu      sync.Mutex
	class   string
	builtin map[string]string
	packs   map[string]PackState
	force   bool
}

// NewRegistry returns a registry for a client of render class cls ("gpu" or "cell") that embeds the themes
// of BuiltinVersions (override with SetBuiltin for tests or a client with its own set).
func NewRegistry(cls string) *Registry {
	return &Registry{class: cls, builtin: BuiltinVersions(), packs: map[string]PackState{}}
}

// SetBuiltin replaces the embedded id -> version map.
func (r *Registry) SetBuiltin(b map[string]string) {
	r.mu.Lock()
	r.builtin = b
	r.mu.Unlock()
}

// SetForce sets dev_force_theme_download.
func (r *Registry) SetForce(on bool) {
	r.mu.Lock()
	r.force = on
	r.mu.Unlock()
}

// NoteVerified records a downloaded theme file that passed VerifyThemeFile and Parse; parts are the render
// classes it serves. A second file for the same id (the other rendition) merges its parts.
func (r *Registry) NoteVerified(id, version string, parts []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	st := r.packs[id]
	if st.Status != PackOK || st.Version != version {
		st = PackState{Status: PackOK, Version: version}
	}
	for _, p := range parts {
		if !hasClass(st.Parts, p) {
			st.Parts = append(st.Parts, p)
		}
	}
	r.packs[id] = st
}

// NoteFailed records a download or verification failure (the built-in or plain theme is used).
func (r *Registry) NoteFailed(id string) {
	r.mu.Lock()
	delete(r.packs, id)
	r.mu.Unlock()
}

// Resolve returns the theme to use for the wanted id and where it comes from (SourcePack, SourceBuiltin,
// SourcePlain).
func (r *Registry) Resolve(want string) (string, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return Resolve(want, r.class, r.packs, r.builtin, r.force)
}
