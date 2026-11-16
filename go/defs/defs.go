// Package defs parses, verifies and compares the CMCP 2 definition document (spec 20.3): the game's scopes, packages,
// context types, verbs and layout packs, identified like a pack by id, semver version and the sha256 of its bytes.
//
// A definition describes and carries no code. Parse refuses a document whose bytes do not hash to the announced sha256,
// that is not valid JSON of the right shape, or whose format is higher than this build knows; the caller then behaves as a
// text client (20.3.4) and never crashes.
package defs

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// MaxFormat is the highest definition format this build understands.
const MaxFormat = 1

// MaxSize is the largest definition a client accepts (bytes).
const MaxSize = 1 << 20

// Refusal reasons of Parse, the suffixes of the conformance action reject_defs:<reason>.
const (
	ReasonHash   = "hash"
	ReasonJSON   = "json"
	ReasonFormat = "format"
)

// Error is a refused definition; Reason is hash, json or format.
type Error struct {
	Reason string
	Detail string
}

func (e *Error) Error() string { return "definition refused (" + e.Reason + "): " + e.Detail }

// Owner says how a scope's owner is announced: {"id":"id","epoch":true} (Cobra.Scope announces it) or {"fixed":"<id>"} (never changes).
type Owner struct {
	ID    string `json:"id,omitempty"`
	Epoch bool   `json:"epoch,omitempty"`
	Fixed string `json:"fixed,omitempty"`
}

// Scope is one named owner of lifetimes.
type Scope struct {
	Owner Owner  `json:"owner"`
	Title string `json:"title,omitempty"`
	// NotAvailable is the hint of a verb refused because the scope has no owner ("You are not aboard a ship"); the title is the fallback.
	NotAvailable string `json:"not_available,omitempty"`
}

// Package is a data package of the game.
type Package struct {
	Scope  string `json:"scope"`
	Always bool   `json:"always,omitempty"`
	Schema string `json:"schema,omitempty"`
}

// ContextType is a type of context the game defines.
type ContextType struct {
	Scope    string   `json:"scope"`
	Priority *int     `json:"priority,omitempty"`
	Layout   string   `json:"layout,omitempty"` // a layout id, std.<name>, or by:<field>
	Layouts  []string `json:"layouts,omitempty"`
	Ambient  *bool    `json:"ambient,omitempty"`
	Readonly bool     `json:"readonly,omitempty"`
	Titled   bool     `json:"titled,omitempty"`
	TTLS     float64  `json:"ttl_s,omitempty"`
	Theme    string   `json:"theme,omitempty"`
	Fallback string   `json:"fallback,omitempty"`
	// Level is the default level of a context of this type (1 text, 2 widgets, 3 full; 0 absent), spec 20.14.9.
	Level int `json:"level,omitempty"`
	// Presentation (20.14.1): ordered preference list of surfaces; Dock, Resizable, Size and Title are hints.
	Presentation []string       `json:"presentation,omitempty"`
	Dock         string         `json:"dock,omitempty"`
	Resizable    bool           `json:"resizable,omitempty"`
	Size         map[string]any `json:"size,omitempty"`
	Title        string         `json:"title,omitempty"`
}

// DefaultPriority is the priority of a context of this type that names none.
func (t ContextType) DefaultPriority() int {
	if t.Priority != nil {
		return *t.Priority
	}
	return 50
}

// Ambient reports whether the alert hue, pulse, ambience and hit shake apply to a context of this type (spec 20.6).
// An absent flag counts as false (spec 20.6): a type opts in with ambient:true.
func (t ContextType) AmbientOn() bool { return t.Ambient != nil && *t.Ambient }

// Surfaces returns the presentation preference list with `screen` appended when missing (20.14.1).
func (t ContextType) Surfaces() []string {
	out := append([]string(nil), t.Presentation...)
	for _, s := range out {
		if s == "screen" {
			return out
		}
	}
	return append(out, "screen")
}

// LayoutPack names a layout pack the game uses.
type LayoutPack struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

// Doc is a parsed, verified definition.
type Doc struct {
	Format       int                    `json:"format"`
	ID           string                 `json:"id"`
	Version      string                 `json:"version"`
	Title        string                 `json:"title,omitempty"`
	Scopes       map[string]Scope       `json:"scopes"`
	Packages     map[string]Package     `json:"packages"`
	ContextTypes map[string]ContextType `json:"context_types"`
	Verbs        json.RawMessage        `json:"verbs,omitempty"`
	Layouts      []LayoutPack           `json:"layouts,omitempty"`
	Extends      []string               `json:"extends,omitempty"`

	// SHA256 is the hash of the bytes this document was parsed from.
	SHA256 string `json:"-"`
	// Size is the length of those bytes.
	Size int `json:"-"`
}

// Hash returns the lowercase hex sha256 of raw.
func Hash(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// Parse verifies raw against sha256 (empty: not checked) and decodes it. It returns *Error with Reason hash, json or format.
// The checks run in that order, as in the reference model.
func Parse(raw []byte, sha string) (*Doc, error) {
	if len(raw) > MaxSize {
		return nil, &Error{ReasonJSON, "document too large"}
	}
	got := Hash(raw)
	if sha != "" && !strings.EqualFold(got, sha) {
		return nil, &Error{ReasonHash, "sha256 mismatch"}
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		return nil, &Error{ReasonJSON, err.Error()}
	}
	if _, ok := top["id"]; !ok {
		return nil, &Error{ReasonJSON, "id missing"}
	}
	if _, ok := top["context_types"]; !ok {
		return nil, &Error{ReasonJSON, "context_types missing"}
	}
	format := 1
	if f, ok := top["format"]; ok {
		var n float64
		if json.Unmarshal(f, &n) != nil {
			return nil, &Error{ReasonJSON, "format is not a number"}
		}
		format = int(n)
	}
	if format > MaxFormat {
		return nil, &Error{ReasonFormat, "format " + strconv.Itoa(format) + " is newer than this client knows"}
	}
	var d Doc
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&d); err != nil {
		return nil, &Error{ReasonJSON, err.Error()}
	}
	if d.ID == "" {
		return nil, &Error{ReasonJSON, "id empty"}
	}
	d.Format = format
	if d.Scopes == nil {
		d.Scopes = map[string]Scope{}
	}
	if d.Packages == nil {
		d.Packages = map[string]Package{}
	}
	d.SHA256, d.Size = got, len(raw)
	return &d, nil
}

// IsError reports whether err is a refused definition and returns it.
func IsError(err error) (*Error, bool) {
	var e *Error
	if errors.As(err, &e) {
		return e, true
	}
	return nil, false
}

// SemverMajor returns the major number of a semver string (0 when unparsable).
func SemverMajor(v string) int {
	n, _ := strconv.Atoi(strings.SplitN(v, ".", 2)[0])
	return n
}

// Diff classifies new against old by semver: major, minor or patch (equal versions are patch).
func Diff(old, new *Doc) string {
	a, b := semver(old.Version), semver(new.Version)
	switch {
	case a[0] != b[0]:
		return "major"
	case a[1] != b[1]:
		return "minor"
	}
	return "patch"
}

func semver(v string) [3]int {
	var out [3]int
	core := strings.SplitN(strings.SplitN(v, "-", 2)[0], ".", 3)
	for i := 0; i < 3 && i < len(core); i++ {
		out[i], _ = strconv.Atoi(core[i])
	}
	return out
}

// ScopeOfPackage returns the scope a package belongs to ("" when the definition does not declare it).
func (d *Doc) ScopeOfPackage(pkg string) string { return d.Packages[pkg].Scope }

// HasPackage reports whether the definition declares pkg.
func (d *Doc) HasPackage(pkg string) bool { _, ok := d.Packages[pkg]; return ok }

// PackagesOfScope lists the packages of a scope, sorted.
func (d *Doc) PackagesOfScope(scope string) []string {
	var out []string
	for n, p := range d.Packages {
		if p.Scope == scope {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// AlwaysPackages lists the packages of a scope that are implicitly subscribed while it has an owner, sorted.
func (d *Doc) AlwaysPackages(scope string) []string {
	var out []string
	for n, p := range d.Packages {
		if p.Scope == scope && p.Always {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// NotAvailableHint is the hint of a verb refused because scope has no owner.
func (d *Doc) NotAvailableHint(scope string) string {
	s, ok := d.Scopes[scope]
	if !ok {
		return ""
	}
	if s.NotAvailable != "" {
		return s.NotAvailable
	}
	if s.Title != "" {
		return "You are not " + s.Title
	}
	return ""
}

// Ident returns the {id, version, sha256} of the document.
func (d *Doc) String() string {
	return fmt.Sprintf("%s %s (%s)", d.ID, d.Version, d.SHA256[:min(12, len(d.SHA256))])
}
