package theme

import (
	"embed"
	"sort"
	"strings"
	"sync"
)

//go:embed builtin/*.json
var builtinFS embed.FS

var (
	builtinOnce sync.Once
	builtins    map[string]*Pack
)

func loadBuiltins() {
	builtinOnce.Do(func() {
		builtins = map[string]*Pack{}
		ents, _ := builtinFS.ReadDir("builtin")
		for _, e := range ents {
			raw, _ := builtinFS.ReadFile("builtin/" + e.Name())
			p, err := Parse(raw)
			if err != nil {
				panic("theme: embedded " + e.Name() + " invalid: " + err.Error())
			}
			builtins[p.ID] = p
		}
	})
}

// Builtin returns an embedded reference theme ("tng", "soft", "ops", "klingon", "romulan", "tos",
// "ferengi") or nil. "plain" has no pack: the client draws it itself.
func Builtin(id string) *Pack { loadBuiltins(); return builtins[strings.ToLower(id)] }

// BuiltinIDs lists the embedded theme ids, sorted.
func BuiltinIDs() []string {
	loadBuiltins()
	out := make([]string, 0, len(builtins))
	for k := range builtins {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// BuiltinSet returns the set of built-in ids plus "plain", for Resolve.
func BuiltinSet() map[string]bool {
	m := map[string]bool{"plain": true}
	for _, id := range BuiltinIDs() {
		m[id] = true
	}
	return m
}

// BuiltinVersions maps every built-in theme id (and "plain") to its version, for Resolve.
func BuiltinVersions() map[string]string {
	loadBuiltins()
	m := map[string]string{"plain": "1.0.0"}
	for id, p := range builtins {
		m[id] = p.Version
	}
	return m
}
