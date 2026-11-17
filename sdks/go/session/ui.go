package session

import (
	"github.com/itsnotyoutoday/cmcp/sdks/go/ambient"
	"github.com/itsnotyoutoday/cmcp/sdks/go/defs"
	"github.com/itsnotyoutoday/cmcp/sdks/go/fetch"
	"github.com/itsnotyoutoday/cmcp/sdks/go/notice"
	"github.com/itsnotyoutoday/cmcp/sdks/go/pulse"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
)

// State is the client-side connection state (spec 1.6).
type State string

// Client states, named as in conformance/handshake.json.
const (
	StateOff       State = "off"
	StateDeclared  State = "declared"
	StateHelloSent State = "hello_sent"
	StateReady     State = "ready"
	StateClosed    State = "closed"
)

// ScreenRef is the screen to show.
type ScreenRef struct {
	// ID is what the server named: "std.operations" or "<packid>/<screen>"; "" = no console screen.
	ID string
	// Resolved is what to draw right now. It equals ID unless ID names a pack screen whose pack is
	// not available yet, in which case it is the built-in screen of the same console ("std.<console>",
	// spec 16.6) until PackAvailable says otherwise.
	Resolved string
	// PackID is the pack part of ID ("" for built-in screens), and PackWanted the pack entry the
	// server announced for it (id, version, sha256) when known.
	PackID     string
	PackWanted *msg.PackIdent
	// Fallback is true when Resolved != ID because the pack is missing.
	Fallback bool
}

// Sub is one entry of the active subscription set.
type Sub struct {
	Pkg    string
	RateMS int
	Source string // "console" | "client" | "always"
	OK     bool
	Err    string
}

// CmdResult is the outcome of a command, delivered through NoteReply / NoteCmdTimeout.
type CmdResult struct {
	ID       uint32
	Cmd      string
	OK       bool
	Err      string // error code, or "no_answer" after the 10 s timeout, or "stale" if dropped by a ship change
	Hint     string
	HintCmd  string
	Result   map[string]any
	TimedOut bool
}

// SoundKind says what a SoundRequest asks.
type SoundKind int

// Sound request kinds.
const (
	SoundPlay    SoundKind = iota
	SoundStop              // by key, event or all
	SoundStopAll           // generated on ship change, with a short fade (spec 16.3)
)

// SoundRequest is a Sound.Play / Sound.Stop that passed the client's rules (audio on, rate cap).
// Resolution to a file or recipe is the audio package's job.
type SoundRequest struct {
	Kind   SoundKind
	Play   *msg.SoundPlay
	Stop   *msg.SoundStop
	FadeMS int
}

// StackEntry is one context of the stack as the UI sees it.
type StackEntry struct {
	msg.ContextEntry
	Priority int       // effective priority (explicit or by kind)
	Expires  time.Time // zero: no ttl
	Active   bool      // the top entry: it alone decides Screen and Commands
	arrival  int64
}

// UI is the model the clients render. It is an immutable snapshot: maps and slices are never
// modified after UI() returned them (documents are shared persistent structures, see package data).
type UI struct {
	// Rev increases by one on every change of anything below.
	Rev uint64
	// Generation increases on every ship reset (spec 16.3). A client clears its screen-local
	// UI state ($ui, selections, consent prompts for the old ship's packs) when it changes.
	Generation int

	State   State
	Proto   int
	Server  *msg.Server
	Welcome *msg.Welcome

	Ship       msg.ShipInfo
	HaveShip   bool
	Console    *msg.ConsoleRef // nil: no console manned
	ConsoleRev int
	Reason     string
	Readonly   bool // show but offer no commands (AI, taken)
	AI         bool
	Title      string
	// Theme suggestions, to be applied only if the player's "use the ship's theme" setting is on (spec 6.6).
	ShipTheme, ConsoleTheme string

	// Stack is the context stack ordered by priority ascending: the LAST entry is the active one
	// (spec 3.3). Console and the effective fields below derive from it: Screen, Commands, Readonly,
	// Title and ConsoleTheme come from the active entry; Subs is the union of the held packages.
	Stack []StackEntry

	Screen ScreenRef
	// Screens is the screen menu: what the player may switch the locally displayed screen to, with
	// the unavailable ones dimmed (Available false, Reason, HintCmd "man <console>"). LocalScreen is the
	// override in effect ("" = the context's own screen) and Pinned says it survives console changes.
	Screens     []ScreenOption
	LocalScreen string
	Pinned      bool
	Commands    []string // verbs allowed now (empty when Readonly)
	// CatalogueComplete is false while parts of a multi-part command catalogue are missing
	// (Welcome.commands_parts); no command is offered until it is complete (spec 4.8).
	CatalogueComplete bool

	// Catalogue is Welcome.commands by name; clients build buttons from it, never hard-coding verbs.
	Catalogue map[string]msg.CommandSpec

	Subs []Sub
	// Docs are the merged state documents by package name ("Space.Power" -> map[string]any).
	Docs map[string]any
	// Seqs is the last applied seq per package.
	Seqs map[string]int64

	// Alert is Space.Ship.Status.alert ("green", "yellow", "red") when known.
	Alert string

	// Events are the most recent Cobra.Event messages (newest last, at most 32).
	Events []msg.Event
	// Sounds are requests not yet taken by Drain.
	Sounds []SoundRequest
	// Scans holds the latest Space.Scan.Report per mode and contact (key "passive/17", see ScanKey); cleared on a ship hop.
	Scans map[string]msg.ScanReport

	// Notice is the one-line notice to show (pack downloads, accepted packs, warnings); nil when none. It follows
	// the last Tick/Notify time; Client.Notice(now) is exact.
	Notice *notice.Notice

	aboard bool

	// Pulse is the red-alert pulse as of the last Tick (see SetPulse). For a cell client Tick marks the UI dirty on
	// every phase flip; a gpu client calls Client.Pulse(now) per frame.
	Pulse pulse.State

	// Ambient is the ship-wide alert ambience as of the last Tick (see SetAmbient): the frame edge, roles and hue to
	// show on EVERY screen aboard (the active context may opt out with ambient false).
	Ambient ambient.Look
	// Pending counts commands sent and not yet answered.
	Pending int

	// ---- protocol 2 (spec chapter 20); all zero for a v1 session. ----

	// V2 is true for a protocol 2 session. In v2 Ship, HaveShip, Console, ConsoleRev and Stack are empty.
	V2 bool
	// Def is the applied definition (id, version, sha256, size); nil before one was applied. Definition is the parsed document.
	Def        *msg.DefRef
	Definition *defs.Doc
	// TextClient: the definition was refused (TextReason hash, json, format or fetch); show no contexts, a notice is posted.
	TextClient bool
	TextReason string
	// Scopes are the scopes of the definition with their current owners (nil Owner: nobody). HasOwner("ship") replaces Aboard.
	Scopes map[string]ScopeView
	// Stack2 is the v2 context stack ordered by priority ascending (the last entry is the active one).
	Stack2 []StackEntryV2
	// The active context: its type, scope, key, id, effective layout (Cobra.Layout override, else the context's, else the type's default;
	// a "by:<field>" default is reported in LayoutBy/LayoutByValue), its data ($ctx.data), whether its type is ambient (alert hue, pulse,
	// ambience and shake apply only then and only while its scope has an owner: Ambience) and the surface chosen by ChooseSurface.
	CtxType, CtxScope, CtxKey, CtxID, CtxLayout, CtxSurface string
	LayoutBy, LayoutByValue, LayoutFallback                 string
	CtxData                                                 map[string]any
	CtxAmbient                                              bool
	Ambience                                                bool
	// Layouts are the alternative layouts the active type allows (Cobra.Layout or the screen menu may switch to them).
	Layouts []string
	// DefLayouts are the layout packs the definition lists (see Client.DefinitionLayouts).
	DefLayouts []msg.PackRef
	// Surfaces are the surfaces this client supports (screen always). Panes lists, per surface other than screen, the contexts the game asked
	// to present there IN ADDITION to the active context, in push order (spec 20.14.1a). A client that falls back to screen lets them
	// compete for the main screen by priority.
	Surfaces []string
	Panes    map[string][]PaneView
	// CtxLevel is the active context's declared level (its own, else its type's, else 3); EffectiveLevel is the lower of that and
	// Config.LevelCap (spec 20.14.9). How a client draws at a level is its own choice.
	CtxLevel, EffectiveLevel int
}

// HasOwner reports whether a scope currently has an owner (v2). For v1 only "ship" is meaningful and equals Aboard.
func (u *UI) HasOwner(scope string) bool {
	if u == nil {
		return false
	}
	if !u.V2 {
		return scope == "ship" && u.aboard
	}
	s, ok := u.Scopes[scope]
	return ok && s.Owner != nil
}

// Owner returns the owner of a scope (nil: nobody or unknown).
func (u *UI) Owner(scope string) *msg.ScopeOwner {
	if u == nil {
		return nil
	}
	return u.Scopes[scope].Owner
}

// CanSend reports whether a verb may be sent now (spec 3.1 rules 4 and 5, 4.3).
func (u *UI) CanSend(cmd string) bool {
	if u == nil || u.State != StateReady || u.Readonly || (!u.V2 && u.Console == nil) {
		return false
	}
	for _, c := range u.Commands {
		if c == cmd {
			return true
		}
	}
	return false
}

// Doc returns the merged document of a package, or nil.
func (u *UI) Doc(pkg string) any { return u.Docs[pkg] }

// NoteKind classifies a notification.
type NoteKind int

// Notification kinds.
const (
	NoteState      NoteKind = iota // connection state changed
	NoteReady                      // Welcome received
	NoteReset                      // ship/epoch changed: everything discarded
	NoteConsole                    // console state, screen, commands or subscriptions changed
	NoteData                       // Pkg's document changed
	NoteEvent                      // Cobra.Event arrived (Event set)
	NoteScanReport                 // Space.Scan.Report arrived (Scan set)
	NoteReply                      // a command was answered (Result set)
	NoteCmdTimeout                 // a command got no answer for 10 s (Result set)
	NotePackWanted                 // the server announced a pack the client lacks (PackRef set)
	NoteBye                        // CMCP ended (Text = reason)
	NoteError                      // Cobra.Error received (Text = code)
	NoteLog                        // diagnostics (Text)
)

// Note is one UI notification.
type Note struct {
	Kind    NoteKind
	Pkg     string
	Text    string
	Event   *msg.Event
	Scan    *msg.ScanReport
	Result  *CmdResult
	PackRef *msg.PackRef
	// v2: Blob for NoteDefFetch; Def and DefBytes for NoteDefApplied (DefBytes is nil when the definition came from the app's own cache).
	Blob     *fetch.Blob
	Def      *msg.DefRef
	DefBytes []byte
}

// Out is one frame to send to the game: a package name and a JSON-encodable payload.
type Out struct {
	Package string
	Payload any // nil = no payload
}

// Output is everything produced since the last Drain.
type Output struct {
	Frames []Out
	Notes  []Note
	Sounds []SoundRequest
}

// Empty reports whether there is nothing to do.
func (o Output) Empty() bool { return len(o.Frames) == 0 && len(o.Notes) == 0 && len(o.Sounds) == 0 }

// CtxLocal is the value of the expression local $ctx: a read-only view of the active context (spec 6.8), for example
// `$ctx.name` on the generic ship room. Nil when there is no active context. Pass it as pack.Env.Ctx.
func (u *UI) CtxLocal() map[string]any {
	if u == nil {
		return nil
	}
	if u.V2 {
		return u.ctxLocal2()
	}
	for i := len(u.Stack) - 1; i >= 0; i-- {
		if !u.Stack[i].Active {
			continue
		}
		e := u.Stack[i].ContextEntry
		m := map[string]any{"key": e.Key, "kind": e.Kind, "id": e.ID, "screen": e.Screen}
		if e.Name != "" {
			m["name"] = e.Name
		}
		if e.Title != "" {
			m["title"] = e.Title
		}
		return m
	}
	return nil
}

// NotAboardHint is the hint of a verb refused because the player is on no ship (spec 3.1.1).
const NotAboardHint = "You are not aboard a ship"

// Aboard is true only while the most recent Cobra.Console or Cobra.Context names a real ship (id not "none"). A
// retained ship, ship id or Space.Ship.Status is never proof of being aboard: the ship-room frame, the alert
// ambience, the hit shake and the alert sound depend on this and nothing else.
func (u *UI) Aboard() bool { return u != nil && u.aboard }
