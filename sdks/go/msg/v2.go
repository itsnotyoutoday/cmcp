package msg

// CMCP protocol 2 messages (spec chapter 20). They sit beside the v1 types: nothing here changes what a v1
// peer sends or accepts. A v2 session decodes with DecodeV2, which knows the v2 shape of Cobra.Context (no
// ship, a type) and the package set of the definition.

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"

	"github.com/itsnotyoutoday/cmcp/sdks/go/frame"
)

// Package names of protocol 2.
const (
	PkgScope    = "Cobra.Scope"
	PkgLayout   = "Cobra.Layout"
	PkgDefs     = "Cobra.Defs" // announcement of a changed definition (spec 20.3.2)
	PkgDefsGet  = "Cobra.Defs.Get"
	PkgDefsRef  = "Cobra.Defs.Ref"
	PkgDefsData = "Cobra.Defs.Data"
	PkgDefsHave = "Cobra.Defs.Have"
	PkgDefsFail = "Cobra.Defs.Fail"
)

// Proto2 is the protocol version this file describes.
const Proto2 = 2

// Gate returns the Core.Supports.Set entry that declares protocol n ("Cobra 2").
func Gate(n int) string { return fmt.Sprintf("Cobra %d", n) }

// DefIdent is {id, version, sha256}: a definition the client holds (Hello.defs) or asks for (Cobra.Defs.Get).
type DefIdent struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

// DefRef is the announcement of a definition: {id, version, sha256, size} (Cobra.Server.def, Cobra.Welcome.def, Cobra.Defs.def).
type DefRef struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
	Size    int    `json:"size,omitempty"`
}

// Ident drops the size.
func (r DefRef) Ident() DefIdent { return DefIdent{r.ID, r.Version, r.SHA256} }

// DefsGet is Cobra.Defs.Get (client to server, spec 20.3.1).
type DefsGet = DefIdent

// DefsHave is Cobra.Defs.Have: the client verified and applied the definition; the stream may start.
type DefsHave = DefIdent

// DefsRef is Cobra.Defs.Ref: where the definition is (an https URL on the connection's announced assets route, 20.3.7).
type DefsRef struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
	Size    int    `json:"size"`
	URL     string `json:"url"`
}

// DefsData is one chunk of an inline definition (Cobra.Defs.Data), as Cobra.Pack.Data.
type DefsData struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
	Size    int    `json:"size,omitempty"`
	Part    int    `json:"part"`
	Parts   int    `json:"parts"`
	Data    string `json:"data"` // base64
}

// DefsFail is Cobra.Defs.Fail: the server cannot serve the requested definition.
type DefsFail struct {
	ID     string `json:"id"`
	SHA256 string `json:"sha256"`
	Err    string `json:"err"`
	Text   string `json:"text,omitempty"`
}

// DefsAnnounce is Cobra.Defs (server to client): the definition changed while connected (spec 20.3.2). Diff is minor, patch or major.
type DefsAnnounce struct {
	Def  DefRef `json:"def"`
	Diff string `json:"diff,omitempty"`
}

// ScopeOwner is the owner of a scope (Cobra.Scope.owner). Epoch is 1 when absent. Name and Theme are descriptive; Extra is not kept.
type ScopeOwner struct {
	ID     string `json:"id"`
	Epoch  int    `json:"epoch,omitempty"`
	Name   string `json:"name,omitempty"`
	Theme  string `json:"theme,omitempty"`
	Class  string `json:"class,omitempty"`
	Empire string `json:"empire,omitempty"`
	AI     bool   `json:"ai,omitempty"`
	// Packs and Pack are the layout packs of this owner (a ship's own pack), as in v1 Console.ship.
	Pack  *PackIdent `json:"pack,omitempty"`
	Packs []PackRef  `json:"packs,omitempty"`
}

// EpochOrOne returns the epoch, 1 when absent.
func (o ScopeOwner) EpochOrOne() int {
	if o.Epoch < 1 {
		return 1
	}
	return o.Epoch
}

// Scope is Cobra.Scope: the only message that changes who owns a scope. Owner nil (JSON null) means nobody.
type Scope struct {
	Rev   int         `json:"rev"`
	Scope string      `json:"scope"`
	Owner *ScopeOwner `json:"owner"`
}

// Layout is Cobra.Layout: a live context changes what it draws without being re-pushed (spec 20.5).
type Layout struct {
	Rev    int    `json:"rev,omitempty"`
	Key    string `json:"key"`
	Ctx    int64  `json:"ctx"`
	Layout string `json:"layout"`
}

// ContextEntryV2 is one context of the v2 stack: a type of the definition instead of a kind, a layout instead of a screen, no ship.
type ContextEntryV2 struct {
	Key    string `json:"key"`
	Ctx    int64  `json:"ctx"`
	Type   string `json:"type"`
	Scope  string `json:"scope,omitempty"`
	ID     string `json:"id,omitempty"`
	Name   string `json:"name,omitempty"`
	Title  string `json:"title,omitempty"`
	Layout string `json:"layout,omitempty"`
	// Layouts are the layouts the player may switch THIS context to (a local view change); overrides the type's layouts.
	Layouts []string `json:"layouts,omitempty"`
	// Level is the MOST a client may draw for this context: 1 text, 2 widgets, 3 full console look (spec 20.14.9). Absent: the type's, else 3.
	Level     int             `json:"level,omitempty"`
	Priority  *int            `json:"priority,omitempty"`
	Subscribe []SubSpec       `json:"subscribe,omitempty"`
	Commands  []string        `json:"commands,omitempty"`
	Data      json.RawMessage `json:"data,omitempty"` // $ctx.data of the layout (20.4.2)
	Readonly  bool            `json:"readonly,omitempty"`
	MannedBy  string          `json:"manned_by,omitempty"`
	TTLS      float64         `json:"ttl_s,omitempty"`
	Theme     string          `json:"theme,omitempty"`
	Ambient   *bool           `json:"ambient,omitempty"`
}

// ContextV2 is Cobra.Context of protocol 2 (spec 20.4.2): no ship; scope is implied by the type.
type ContextV2 struct {
	Rev     int              `json:"rev"`
	Op      string           `json:"op"` // push pop clear set
	Reason  string           `json:"reason,omitempty"`
	Context *ContextEntryV2  `json:"context,omitempty"`
	Key     string           `json:"key,omitempty"`
	Ctx     int64            `json:"ctx,omitempty"`
	Stack   []ContextEntryV2 `json:"stack,omitempty"`
	Scope   string           `json:"scope,omitempty"` // a clear limited to one scope
}

// DataV2 is the envelope of every data package of a definition (spec 20.4.1 rule 6): scope, owner and epoch replace v1's ship and epoch.
type DataV2 struct {
	Seq   int64           `json:"seq"`
	Scope string          `json:"scope,omitempty"`
	Owner string          `json:"owner"`
	Epoch int             `json:"epoch,omitempty"` // absent: 1
	Full  bool            `json:"full"`
	D     json.RawMessage `json:"d"`
	T     int64           `json:"t,omitempty"`
	Tick  int64           `json:"tick,omitempty"`
}

// ContextCloseV2 is Cobra.Context.Close in protocol 2: the type replaces the kind.
type ContextCloseV2 struct {
	ID     uint32 `json:"id"`
	Key    string `json:"key"`
	Ctx    int64  `json:"ctx"`
	Type   string `json:"type,omitempty"`
	Reason string `json:"reason,omitempty"` // user (default) | client
}

// WelcomeV2 is what a v2 server sends as Cobra.Welcome: no packages, consoles or ship (spec 20.8).
type WelcomeV2 struct {
	Proto    int            `json:"proto"`
	Session  string         `json:"session"`
	Server   *WelcomeServer `json:"server,omitempty"`
	Commands []CommandSpec  `json:"commands"`
	// CommandsParts: see Welcome.
	CommandsParts int       `json:"commands_parts,omitempty"`
	Limits        *Limits   `json:"limits,omitempty"`
	Features      []string  `json:"features,omitempty"`
	Assets        *Assets   `json:"assets,omitempty"`
	Packs         []PackRef `json:"packs,omitempty"`
	Def           *DefRef   `json:"def,omitempty"`
}

var reCtxType = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$`)
var reScopeName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

// ValidScopeName checks a scope name of a definition.
func ValidScopeName(s string) bool { return reScopeName.MatchString(s) }

// ValidContextType checks the grammar of a context type name ("ship.room").
func ValidContextType(s string) bool { return len(s) <= 48 && reCtxType.MatchString(s) }

// IsV2Package reports whether pkg is a package that only exists in protocol 2 (or has a v2-only shape).
func IsV2Package(pkg string) bool {
	switch pkg {
	case PkgScope, PkgLayout, PkgDefs, PkgDefsGet, PkgDefsRef, PkgDefsData, PkgDefsHave, PkgDefsFail:
		return true
	}
	return false
}

// DecodeV2 is Decode for a protocol 2 connection. data lists the data packages the definition declares (nil: none); a package named
// there decodes to *DataV2. Cobra.Context decodes to *ContextV2 and Cobra.Context.Close to *ContextCloseV2; the other shared messages
// (Hello, Server, Welcome, Bye, ...) decode as in v1. Cobra.Console is unknown in v2 and returns (nil, nil): ignored.
func DecodeV2(pkg string, raw json.RawMessage, data func(pkg string) bool) (any, error) {
	var v any
	switch pkg {
	case PkgConsole:
		return nil, nil
	case PkgScope:
		v = new(Scope)
	case PkgLayout:
		v = new(Layout)
	case PkgDefs:
		v = new(DefsAnnounce)
	case PkgDefsGet:
		v = new(DefsGet)
	case PkgDefsRef:
		v = new(DefsRef)
	case PkgDefsData:
		v = new(DefsData)
	case PkgDefsHave:
		v = new(DefsHave)
	case PkgDefsFail:
		v = new(DefsFail)
	case PkgContext:
		v = new(ContextV2)
	case PkgContextClose:
		v = new(ContextCloseV2)
	default:
		if data != nil && data(pkg) {
			v = new(DataV2)
		} else {
			return Decode(pkg, raw)
		}
	}
	if len(raw) == 0 {
		return nil, &DecodeError{pkg, errors.New("missing payload")}
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return nil, &DecodeError{pkg, err}
	}
	if err := ValidateV2(v); err != nil {
		return nil, &DecodeError{pkg, err}
	}
	return v, nil
}

func validDefIdent(id, version, sha string) error {
	if !reID.MatchString(id) || !reSemver.MatchString(version) || !reSHA.MatchString(sha) {
		return errors.New("definition identity invalid")
	}
	return nil
}

func validContextEntryV2(e *ContextEntryV2) error {
	if len(e.Key) > 64 || !reCtxKey.MatchString(e.Key) || e.Ctx < 1 || !ValidContextType(e.Type) {
		return fmt.Errorf("context entry %q malformed", e.Key)
	}
	if e.ID != "" && !reID.MatchString(e.ID) {
		return fmt.Errorf("context entry %q: bad id", e.Key)
	}
	if e.Scope != "" && !ValidScopeName(e.Scope) {
		return fmt.Errorf("context entry %q: bad scope", e.Key)
	}
	if e.Layout != "" && len(e.Layout) > 96 {
		return fmt.Errorf("context entry %q: layout too long", e.Key)
	}
	if e.Priority != nil && (*e.Priority < 0 || *e.Priority > 200) {
		return errors.New("priority out of range")
	}
	if e.TTLS < 0 || e.TTLS > 86400 {
		return errors.New("ttl_s out of range")
	}
	if e.Level < 0 || e.Level > 3 {
		return errors.New("level out of range")
	}
	if len(e.Data) > 0 && string(e.Data) != "null" && e.Data[0] != '{' {
		return errors.New("data: must be an object")
	}
	for _, s := range e.Subscribe {
		if !frame.ValidPackage(s.Pkg) {
			return fmt.Errorf("subscribe pkg %q", s.Pkg)
		}
	}
	return nil
}

// ValidateV2 checks the required fields of the v2-only messages.
func ValidateV2(v any) error {
	switch m := v.(type) {
	case *Scope:
		if m.Rev < 1 || !ValidScopeName(m.Scope) {
			return errors.New("rev and scope required")
		}
		if m.Owner != nil && (m.Owner.ID == "" || !reID.MatchString(m.Owner.ID) || m.Owner.Epoch < 0) {
			return errors.New("owner: id required")
		}
		return nil
	case *Layout:
		return need(m.Key != "" && m.Ctx >= 1 && m.Layout != "" && len(m.Layout) <= 96, "key, ctx and layout required")
	case *DefsAnnounce:
		if err := validDefIdent(m.Def.ID, m.Def.Version, m.Def.SHA256); err != nil {
			return err
		}
		switch m.Diff {
		case "", "major", "minor", "patch":
			return nil
		}
		return fmt.Errorf("diff %q", m.Diff)
	case *DefsGet:
		return validDefIdent(m.ID, m.Version, m.SHA256)
	case *DefsRef:
		if err := validDefIdent(m.ID, m.Version, m.SHA256); err != nil {
			return err
		}
		return need(m.URL != "" && m.Size >= 1, "size and url required")
	case *DefsData:
		if err := validDefIdent(m.ID, m.Version, m.SHA256); err != nil {
			return err
		}
		return need(m.Part >= 1 && m.Parts >= 1 && m.Parts <= 64 && m.Part <= m.Parts, "part/parts invalid")
	case *DefsFail:
		return need(reID.MatchString(m.ID) && reSHA.MatchString(m.SHA256) && m.Err != "", "defs fail invalid")
	case *ContextV2:
		if m.Rev < 1 {
			return errors.New("rev: must be >= 1")
		}
		switch m.Op {
		case "push":
			if m.Context == nil {
				return errors.New("push needs a context")
			}
			return validContextEntryV2(m.Context)
		case "pop":
			return need(m.Key != "" && m.Ctx >= 1, "pop needs key and ctx")
		case "clear":
			return need(m.Scope == "" || ValidScopeName(m.Scope), "scope invalid")
		case "set":
			if m.Stack == nil {
				return errors.New("set needs a stack")
			}
			if len(m.Stack) > 16 {
				return errors.New("stack over 16 entries")
			}
			for i := range m.Stack {
				if err := validContextEntryV2(&m.Stack[i]); err != nil {
					return err
				}
			}
			return nil
		}
		return fmt.Errorf("op %q", m.Op)
	case *ContextCloseV2:
		if m.ID < 1 || m.Key == "" || m.Ctx < 1 {
			return errors.New("id, key and ctx required")
		}
		switch m.Reason {
		case "", "user", "client":
			return nil
		}
		return fmt.Errorf("reason %q", m.Reason)
	case *DataV2:
		if m.Seq < 1 || m.Owner == "" || m.Epoch < 0 {
			return errors.New("seq and owner required")
		}
		if len(m.D) == 0 || m.D[0] != '{' {
			return errors.New("d: must be an object")
		}
		return nil
	}
	return Validate(v)
}
