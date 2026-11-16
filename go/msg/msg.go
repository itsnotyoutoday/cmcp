// Package msg defines the typed CMCP messages (spec chapters 2-5, 8, 9).
//
// Design decision (documented in doc.go of this package and in the report): the types are
// HAND-WRITTEN, not generated. There are ~25 small messages, the schemas use open
// additionalProperties (spec 11.1) so a generator would add nothing for unknown fields, and
// readable structs matter more to the two clients than generated ones. Drift is prevented
// by tests: every message under examples/messages and every message the session package
// produces is validated against schemas/ with a stdlib-only JSON-Schema subset validator
// (internal/jsonschema), and every example is round-tripped through these types.
package msg

import (
	"encoding/json"
	"fmt"
)

// Package names.
const (
	PkgServer       = "Cobra.Server"
	PkgHello        = "Cobra.Hello"
	PkgWelcome      = "Cobra.Welcome"
	PkgBye          = "Cobra.Bye"
	PkgError        = "Cobra.Error"
	PkgConsole      = "Cobra.Console"
	PkgSubscribe    = "Cobra.Subscribe"
	PkgSubscribed   = "Cobra.Subscribed"
	PkgUnsubscribe  = "Cobra.Unsubscribe"
	PkgResync       = "Cobra.Resync"
	PkgCommands     = "Cobra.Commands"
	PkgContext      = "Cobra.Context"
	PkgContextClose = "Cobra.Context.Close"
	PkgCmd          = "Cobra.Cmd"
	PkgReply        = "Cobra.Reply"
	PkgEvent        = "Cobra.Event"
	PkgPackGet      = "Cobra.Pack.Get"
	PkgPackData     = "Cobra.Pack.Data"
	PkgPackCancel   = "Cobra.Pack.Cancel"
	PkgPackFail     = "Cobra.Pack.Fail"
	PkgSoundPlay    = "Sound.Play"
	PkgSoundStop    = "Sound.Stop"

	PkgCoreHello          = "Core.Hello"
	PkgCoreSupportsSet    = "Core.Supports.Set"
	PkgCoreSupportsAdd    = "Core.Supports.Add"
	PkgCoreSupportsRemove = "Core.Supports.Remove"

	// Data packages (spec 5).
	PkgShipStatus  = "Space.Ship.Status"
	PkgDamageStat  = "Space.Damage.Stat"
	PkgDamageTeams = "Space.Damage.Teams"
	PkgPower       = "Space.Power"
	PkgPowerGroup  = "Space.Power.Group"
	PkgOpsStat     = "Space.Ops.Stat"
	PkgTractor     = "Space.Tractor"
	PkgContacts    = "Space.Contacts"
	PkgNav         = "Space.Nav"
	PkgWeapons     = "Space.Weapons"
	PkgShields     = "Space.Shields"
	PkgFuel        = "Space.Fuel"
	PkgComms       = "Space.Comms"
	PkgScanReport  = "Space.Scan.Report"
)

// CorePackages are the data packages every renderer-bearing client implements (spec 2.3.1).
var CorePackages = []string{PkgShipStatus, PkgDamageStat, PkgDamageTeams, PkgPower, PkgPowerGroup, PkgOpsStat,
	PkgTractor, PkgContacts, PkgNav, PkgWeapons, PkgShields, PkgScanReport}

// Error codes (spec 4.4, schemas/common.json errcode).
const (
	ErrBadRequest         = "bad_request"
	ErrUnknownCmd         = "unknown_cmd"
	ErrNotAvailable       = "not_available"
	ErrBadArgs            = "bad_args"
	ErrNotPermitted       = "not_permitted"
	ErrNotReady           = "not_ready"
	ErrRateLimited        = "rate_limited"
	ErrTooLarge           = "too_large"
	ErrNoSuchPackage      = "no_such_package"
	ErrNotSubscribable    = "not_subscribable"
	ErrTooManySubs        = "too_many_subs"
	ErrBusy               = "busy"
	ErrConflict           = "conflict"
	ErrNotConnected       = "not_connected"
	ErrUnsupportedVersion = "unsupported_version"
	ErrNotFound           = "not_found"
	ErrShipOnAI           = "ship_on_ai"
	ErrConsoleTaken       = "console_taken"
	ErrStaleShip          = "stale_ship"
	ErrInternal           = "internal"
)

// Bye reasons (spec 2.6).
const (
	ByeNoCommonVersion = "no_common_version"
	ByeClientRequest   = "client_request"
	ByeServerShutdown  = "server_shutdown"
	ByeProtocolError   = "protocol_error"
	ByeDisabled        = "disabled"
)

// Server is Cobra.Server, the offer (spec 2.2).
type Server struct {
	Proto  []int  `json:"proto"`
	Server string `json:"server"`
	Game   string `json:"game,omitempty"`
	Build  string `json:"build,omitempty"`
	Max    int    `json:"max"`
	// Def (CMCP 2, spec 20.3.1) announces the definition document {id, version, sha256, size}; never the document.
	Def *DefRef `json:"def,omitempty"`
}

// ClientInfo identifies the client in Hello.
type ClientInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Kind    string `json:"kind"` // gui | tty | squatter | headless
}

// Render announces the renderer class: "cell" (gtf) or "gpu" (SquatClient).
type Render struct {
	Kind string `json:"kind"`
	FPS  int    `json:"fps,omitempty"`
	// Surfaces (CMCP 2, spec 20.14.2) lists the presentation surfaces the client can show: screen, panel, dock, float.
	// Absent means ["screen"].
	Surfaces []string `json:"surfaces,omitempty"`
}

// Audio is the audio capability of a client.
type Audio struct {
	Play    bool     `json:"play"`
	Formats []string `json:"formats,omitempty"`
	Recipes bool     `json:"recipes,omitempty"`
	Voices  int      `json:"voices,omitempty"`
}

// CacheEntry names a pack the client holds (Hello.packs.cache, at most 16).
type CacheEntry struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

// HelloPacks states which pack mechanisms the client supports.
type HelloPacks struct {
	Formats []int        `json:"formats,omitempty"`
	Inline  bool         `json:"inline,omitempty"`
	HTTPS   bool         `json:"https,omitempty"`
	Cache   []CacheEntry `json:"cache,omitempty"`
}

// Peer is one attached UI client of a squatter (spec 2.7).
type Peer struct {
	ID      string         `json:"id"`
	Kind    string         `json:"kind,omitempty"`
	Role    string         `json:"role,omitempty"` // viewer | operator | admin
	Widgets map[string]int `json:"widgets,omitempty"`
}

// Input says which input devices the client has, for presentation hints only (spec 6.12).
// Keyboard is always true; Mouse only when pointer reporting is enabled AND verified.
type Input struct {
	Mouse    bool `json:"mouse,omitempty"`
	Keyboard bool `json:"keyboard"`
	Gamepad  bool `json:"gamepad,omitempty"`
	Touch    bool `json:"touch,omitempty"`
	DragDrop bool `json:"drag_drop,omitempty"`
}

// Hello is Cobra.Hello (spec 2.3).
type Hello struct {
	Proto   int            `json:"proto"`
	Client  ClientInfo     `json:"client"`
	Max     int            `json:"max,omitempty"`
	Render  *Render        `json:"render,omitempty"`
	Widgets map[string]int `json:"widgets,omitempty"`
	Themes  []string       `json:"themes,omitempty"`
	Theme   string         `json:"theme,omitempty"`
	Audio   *Audio         `json:"audio,omitempty"`
	Packs   *HelloPacks    `json:"packs,omitempty"`
	// Context: the client implements the context stack (Cobra.Context, spec 3.3). Without it the server
	// sends only Cobra.Console.
	Context bool            `json:"context,omitempty"`
	Input   *Input          `json:"input,omitempty"`
	Voice   json.RawMessage `json:"voice,omitempty"` // reserved (spec 17); ignored by v1
	Peers   []Peer          `json:"peers,omitempty"`
	// Defs (CMCP 2, spec 20.3.1) lists the definition documents the client holds (any games and versions).
	Defs []DefIdent `json:"defs,omitempty"`
}

// ArgSpec describes one command argument (spec 4.2).
type ArgSpec struct {
	Type     string   `json:"type"` // int number string text id bool enum cid pos list
	Min      *float64 `json:"min,omitempty"`
	Max      *float64 `json:"max,omitempty"`
	MaxLen   int      `json:"maxlen,omitempty"`
	Values   []string `json:"values,omitempty"`
	Pattern  string   `json:"pattern,omitempty"`
	Required *bool    `json:"required,omitempty"` // default true
	Doc      string   `json:"doc,omitempty"`
	Items    *ArgSpec `json:"items,omitempty"`    // list: element spec
	MaxItems int      `json:"maxitems,omitempty"` // list: at most this many elements
}

// IsRequired applies the default (true).
func (a ArgSpec) IsRequired() bool { return a.Required == nil || *a.Required }

// CommandSpec is one entry of Welcome.commands.
type CommandSpec struct {
	Name      string             `json:"name"`
	Consoles  []string           `json:"consoles"`
	Mutating  bool               `json:"mutating"`
	Class     string             `json:"class,omitempty"` // action (default) | continuous
	Text      string             `json:"text"`
	TextAlt   []string           `json:"text_alt,omitempty"`   // other typed forms of the same verb (spec 4.2)
	ResultDoc *ResultDoc         `json:"result_doc,omitempty"` // a read-only verb's result delivered as a document (4.3.1)
	Args      map[string]ArgSpec `json:"args"`
	RatePerS  float64            `json:"rate_per_s,omitempty"`
	Status    string             `json:"status,omitempty"`
	Doc       string             `json:"doc,omitempty"`
}

// ResultDoc names the data document a READ-ONLY verb delivers its result in (spec 4.3.1): Pkg, plus Mode or
// Kind to say which; Key "cid" says the documents are keyed by contact id.
type ResultDoc struct {
	Pkg  string `json:"pkg"`
	Mode string `json:"mode,omitempty"`
	Kind string `json:"kind,omitempty"`
	Key  string `json:"key,omitempty"`
}

// Continuous reports class == "continuous".
func (c CommandSpec) Continuous() bool { return c.Class == "continuous" }

// ConsoleDesc is one entry of Welcome.consoles.
type ConsoleDesc struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Screens []string `json:"screens,omitempty"`
}

// Limits are the server's announced limits (spec 2.4).
type Limits struct {
	MaxSubs       int     `json:"max_subs,omitempty"`
	CmdRatePerS   float64 `json:"cmd_rate_per_s,omitempty"`
	MaxMsg        int     `json:"max_msg,omitempty"`
	MaxResyncPerS float64 `json:"max_resync_per_s,omitempty"`
}

// Assets says where packs and sound files are served over HTTPS (spec 8.4).
type Assets struct {
	Origin string `json:"origin"`
	Base   string `json:"base,omitempty"`
	Token  string `json:"token,omitempty"`
	// Routes (CMCP 2, spec 20.3.7) maps a kind (definition, sounds, ...) to its own "<origin><base>" URL prefix.
	Routes map[string]string `json:"routes,omitempty"`
}

// Signature is an Ed25519 signature over the 32 raw bytes of a pack's SHA-256 (spec 8.8).
type Signature struct {
	Alg string `json:"alg"`
	Key string `json:"key"` // base64 public key
	Sig string `json:"sig"` // base64
}

// PackRef is a pack entry (spec 8.1).
type PackRef struct {
	ID      string     `json:"id"`
	Kind    string     `json:"kind"` // layout | sounds | art
	Version string     `json:"version"`
	SHA256  string     `json:"sha256,omitempty"`
	Size    int        `json:"size,omitempty"`
	Inline  bool       `json:"inline,omitempty"`
	URL     string     `json:"url,omitempty"`
	Sig     *Signature `json:"sig,omitempty"`
	Needs   *Needs     `json:"needs,omitempty"`
	// Renditions (kind theme, spec 19.1): one hashed file per render class; when present the top-level
	// sha256/size are ignored and a class without a rendition is not offered.
	Renditions *Renditions `json:"renditions,omitempty"`
}

// Rendition is one theme file of a packref.
type Rendition struct {
	SHA256 string     `json:"sha256"`
	Size   int        `json:"size"`
	Inline bool       `json:"inline,omitempty"`
	URL    string     `json:"url,omitempty"`
	Sig    *Signature `json:"sig,omitempty"`
}

// Renditions holds the gpu and cell files of a theme announcement.
type Renditions struct {
	GPU  *Rendition `json:"gpu,omitempty"`
	Cell *Rendition `json:"cell,omitempty"`
}

// Needs is the pack requirement block on a pack entry.
type Needs struct {
	Proto int `json:"proto,omitempty"`
}

// WelcomeServer and WelcomeShip are the descriptive fields of Welcome.
type WelcomeServer struct {
	Name  string `json:"name,omitempty"`
	Build string `json:"build,omitempty"`
}

// WelcomeShip is descriptive only.
type WelcomeShip struct {
	ID    string `json:"id,omitempty"`
	Name  string `json:"name,omitempty"`
	Class string `json:"class,omitempty"`
}

// Welcome is Cobra.Welcome (spec 2.4).
type Welcome struct {
	Proto    int            `json:"proto"`
	Session  string         `json:"session"`
	Server   *WelcomeServer `json:"server,omitempty"`
	Ship     *WelcomeShip   `json:"ship,omitempty"`
	Packages []string       `json:"packages"`
	Commands []CommandSpec  `json:"commands"`
	// CommandsParts: the catalogue is split over this many messages; Welcome carries part 1 and
	// Cobra.Commands parts 2..n (absent or 1: complete here).
	CommandsParts int           `json:"commands_parts,omitempty"`
	Consoles      []ConsoleDesc `json:"consoles,omitempty"`
	Limits        *Limits       `json:"limits,omitempty"`
	Assets        *Assets       `json:"assets,omitempty"`
	Packs         []PackRef     `json:"packs,omitempty"`
	Features      []string      `json:"features,omitempty"`
	// Def (CMCP 2) repeats the definition reference of Cobra.Server.
	Def *DefRef `json:"def,omitempty"`
}

// Command returns the spec for a verb, or nil.
func (w *Welcome) Command(name string) *CommandSpec {
	for i := range w.Commands {
		if w.Commands[i].Name == name {
			return &w.Commands[i]
		}
	}
	return nil
}

// Bye is Cobra.Bye.
type Bye struct {
	Reason string `json:"reason"`
	Text   string `json:"text,omitempty"`
}

// Error is Cobra.Error (not a Go error; see APIError).
type Error struct {
	Code string `json:"code"`
	Text string `json:"text,omitempty"`
	Ref  string `json:"ref,omitempty"`
}

// PackIdent is {id, version, sha256} as used by Console.ship.pack.
type PackIdent struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

// ShipInfo is Console.ship (spec 3.1, 16).
type ShipInfo struct {
	ID     string     `json:"id"`
	Name   string     `json:"name,omitempty"`
	Class  string     `json:"class,omitempty"`
	Empire string     `json:"empire,omitempty"`
	Epoch  int        `json:"epoch"`
	AI     bool       `json:"ai,omitempty"`
	Theme  string     `json:"theme,omitempty"`
	Pack   *PackIdent `json:"pack,omitempty"`
	Packs  []PackRef  `json:"packs,omitempty"`
}

// ConsoleRef is the console a player mans (Console.console), nil when none.
type ConsoleRef struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	MannedBy string `json:"manned_by,omitempty"`
}

// SubSpec is one subscription request or implicit entry.
type SubSpec struct {
	Pkg    string          `json:"pkg"`
	RateMS int             `json:"rate_ms,omitempty"`
	Args   json.RawMessage `json:"args,omitempty"`
}

// Console is Cobra.Console (spec 3.1).
type Console struct {
	Rev       int         `json:"rev"`
	Ship      ShipInfo    `json:"ship"`
	Console   *ConsoleRef `json:"console"` // always present on the wire; null = none
	Readonly  bool        `json:"readonly,omitempty"`
	Reason    string      `json:"reason,omitempty"`
	Screen    string      `json:"screen,omitempty"`
	Title     string      `json:"title,omitempty"`
	Theme     string      `json:"theme,omitempty"`
	Subscribe []SubSpec   `json:"subscribe,omitempty"`
	Commands  []string    `json:"commands,omitempty"`
}

// Subscribe is Cobra.Subscribe.
type Subscribe struct {
	Subs []SubSpec `json:"subs"`
}

// SubStatus is one entry of Cobra.Subscribed.
type SubStatus struct {
	Pkg    string `json:"pkg"`
	OK     bool   `json:"ok"`
	Err    string `json:"err,omitempty"`
	RateMS int    `json:"rate_ms,omitempty"`
	Source string `json:"source,omitempty"` // console | client
}

// Subscribed is Cobra.Subscribed: the complete active set.
type Subscribed struct {
	Subs []SubStatus `json:"subs"`
}

// Unsubscribe is Cobra.Unsubscribe.
type Unsubscribe struct {
	Pkgs []string `json:"pkgs"`
}

// Resync is Cobra.Resync.
type Resync struct {
	Pkg  string `json:"pkg"`
	Have int64  `json:"have"`
}

// Cmd is Cobra.Cmd (spec 4.1).
type Cmd struct {
	ID    uint32         `json:"id"`
	Cmd   string         `json:"cmd"`
	Args  map[string]any `json:"args,omitempty"`
	Epoch int            `json:"epoch,omitempty"`
	// Text is "auto" (default) or "none": for a read-only verb with a result_doc, none asks the server to
	// deliver the result as a data document without printing the typed text (4.3.1); ignored otherwise.
	Text string `json:"text,omitempty"`
}

// Reply is Cobra.Reply.
type Reply struct {
	ID      uint32         `json:"id"`
	OK      bool           `json:"ok"`
	Err     string         `json:"err,omitempty"`
	Hint    string         `json:"hint,omitempty"`
	HintCmd string         `json:"hint_cmd,omitempty"`
	Result  map[string]any `json:"result,omitempty"`
	// Text says what the server did with the verb's typed text output: "printed" or "suppressed" (4.3.1).
	Text string `json:"text,omitempty"`
}

// Event is Cobra.Event (spec 3.2.5): a one-off happening, no seq.
type Event struct {
	Type  string         `json:"type"`
	Level string         `json:"level,omitempty"`
	Text  string         `json:"text,omitempty"`
	Data  map[string]any `json:"data,omitempty"`
	T     int64          `json:"t,omitempty"`
}

// PackGet is Cobra.Pack.Get.
type PackGet struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

// PackData is one chunk of an inline transfer (Cobra.Pack.Data).
type PackData struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
	Part    int    `json:"part"`
	Parts   int    `json:"parts"`
	Data    string `json:"data"` // base64
}

// PackCancel is Cobra.Pack.Cancel.
type PackCancel struct {
	ID     string `json:"id"`
	SHA256 string `json:"sha256"`
}

// PackFail is Cobra.Pack.Fail.
type PackFail struct {
	ID     string `json:"id"`
	SHA256 string `json:"sha256"`
	Err    string `json:"err"`
	Text   string `json:"text,omitempty"`
}

// SoundPlay is Sound.Play (spec 9.3). Params values are numbers, strings or booleans.
type SoundPlay struct {
	Key      string         `json:"key,omitempty"`
	Event    string         `json:"event,omitempty"`
	Sound    string         `json:"sound,omitempty"`
	Pack     string         `json:"pack,omitempty"`
	Params   map[string]any `json:"params,omitempty"`
	Volume   *float64       `json:"volume,omitempty"`
	Loop     bool           `json:"loop,omitempty"`
	Pan      *float64       `json:"pan,omitempty"`
	Priority *int           `json:"priority,omitempty"`
	FadeMS   int            `json:"fade_ms,omitempty"`
}

// SoundStop is Sound.Stop.
type SoundStop struct {
	Key    string `json:"key,omitempty"`
	Event  string `json:"event,omitempty"`
	All    bool   `json:"all,omitempty"`
	FadeMS int    `json:"fade_ms,omitempty"`
}

// Data is the envelope of every Space.* data package (spec 3.2.1). D stays raw so the
// data package can decode it once with its own number handling.
type Data struct {
	Seq   int64           `json:"seq"`
	Ship  string          `json:"ship"`
	Epoch int             `json:"epoch"`
	Full  bool            `json:"full"`
	D     json.RawMessage `json:"d"`
	T     int64           `json:"t,omitempty"`
	Tick  int64           `json:"tick,omitempty"`
}

// ScanReport is Space.Scan.Report (event; no seq).
type ScanReport struct {
	Ship          string         `json:"ship,omitempty"`
	Epoch         int            `json:"epoch,omitempty"`
	CID           *int           `json:"cid,omitempty"`
	Kind          string         `json:"kind"`
	TransponderID string         `json:"transponder_id,omitempty"`
	Position      map[string]any `json:"position,omitempty"`
	Fields        map[string]any `json:"fields"`
	Text          []string       `json:"text,omitempty"`
	T             int64          `json:"t,omitempty"`
}

// DataNamespaces are the namespaces whose packages carry the data envelope (spec 3.2.1):
// Space (chapter 5) and the role-game packages of chapter 18.
var DataNamespaces = []string{"Space.", "Ship.", "Crew.", "Comms.", "Mission."}

// IsData reports whether pkg is a package carrying the data envelope {seq, ship, epoch, full, d}.
// Space.Scan.Report is an event with its own shape and is not one.
func IsData(pkg string) bool {
	if pkg == PkgScanReport {
		return false
	}
	for _, ns := range DataNamespaces {
		if len(pkg) > len(ns) && pkg[:len(ns)] == ns {
			return true
		}
	}
	return false
}

// Commands is Cobra.Commands: parts 2..n of a catalogue that does not fit one body (spec 4.8).
type Commands struct {
	Part     int           `json:"part"`
	Parts    int           `json:"parts"`
	Commands []CommandSpec `json:"commands"`
}

// ContextEntry is one entry of the context stack (spec 3.3, schemas/cobra.context.json).
type ContextEntry struct {
	Key       string    `json:"key"`  // identity within the stack: "console", "room:transporter", "away:alpha", "event:boarding"
	Ctx       int64     `json:"ctx"`  // instance serial, increasing per push on this connection
	Kind      string    `json:"kind"` // console room away dock event
	ID        string    `json:"id"`
	Name      string    `json:"name,omitempty"`
	Screen    string    `json:"screen"`
	Title     string    `json:"title,omitempty"`
	Priority  *int      `json:"priority,omitempty"` // default by kind: console 100, event 80, away 60, room 50, dock 40
	Subscribe []SubSpec `json:"subscribe,omitempty"`
	Commands  []string  `json:"commands,omitempty"`
	Readonly  bool      `json:"readonly,omitempty"`
	MannedBy  string    `json:"manned_by,omitempty"`
	TTLS      float64   `json:"ttl_s,omitempty"` // the client removes the context by itself after this many seconds
	Theme     string    `json:"theme,omitempty"`
	// Ambient false: the client does not show the ship-wide alert ambience (6.17.1) on this context's screen.
	Ambient *bool `json:"ambient,omitempty"`
}

// DefaultPriority returns the priority of an entry: explicit, else by kind.
func (e ContextEntry) DefaultPriority() int {
	if e.Priority != nil {
		return *e.Priority
	}
	switch e.Kind {
	case "console":
		return 100
	case "event":
		return 80
	case "away":
		return 60
	case "room":
		return 50
	case "dock":
		return 40
	}
	return 50
}

// ContextShip is the ship reference of a Cobra.Context message.
type ContextShip struct {
	ID    string `json:"id"`
	Epoch int    `json:"epoch"`
}

// Context is Cobra.Context: the context stack changed.
type Context struct {
	Rev     int            `json:"rev"`
	Ship    ContextShip    `json:"ship"`
	Op      string         `json:"op"` // push pop clear set
	Reason  string         `json:"reason,omitempty"`
	Context *ContextEntry  `json:"context,omitempty"`
	Key     string         `json:"key,omitempty"`
	Ctx     int64          `json:"ctx,omitempty"`
	Stack   []ContextEntry `json:"stack,omitempty"`
}

// DecodeError describes a message that decoded as JSON but has the wrong shape.
type DecodeError struct {
	Package string
	Err     error
}

func (e *DecodeError) Error() string { return fmt.Sprintf("msg: %s: %v", e.Package, e.Err) }
func (e *DecodeError) Unwrap() error { return e.Err }

// Decode turns a package name and raw JSON into its typed message. The result is a pointer to
// one of the struct types above (for example *Hello); Space.* data packages (except
// Space.Scan.Report) decode to *Data. An unknown package returns (nil, nil): unknown
// packages are ignored (spec 11.1). Required-field and range checks beyond JSON types are
// done by Validate.
func Decode(pkg string, raw json.RawMessage) (any, error) {
	var v any
	switch {
	case IsData(pkg):
		v = new(Data)
	default:
		switch pkg {
		case PkgServer:
			v = new(Server)
		case PkgHello:
			v = new(Hello)
		case PkgWelcome:
			v = new(Welcome)
		case PkgBye:
			v = new(Bye)
		case PkgError:
			v = new(Error)
		case PkgConsole:
			v = new(Console)
		case PkgContext:
			v = new(Context)
		case PkgContextClose:
			v = new(ContextClose)
		case PkgCommands:
			v = new(Commands)
		case PkgSubscribe:
			v = new(Subscribe)
		case PkgSubscribed:
			v = new(Subscribed)
		case PkgUnsubscribe:
			v = new(Unsubscribe)
		case PkgResync:
			v = new(Resync)
		case PkgCmd:
			v = new(Cmd)
		case PkgReply:
			v = new(Reply)
		case PkgEvent:
			v = new(Event)
		case PkgPackGet:
			v = new(PackGet)
		case PkgPackData:
			v = new(PackData)
		case PkgPackCancel:
			v = new(PackCancel)
		case PkgPackFail:
			v = new(PackFail)
		case PkgSoundPlay:
			v = new(SoundPlay)
		case PkgSoundStop:
			v = new(SoundStop)
		case PkgScanReport:
			v = new(ScanReport)
		default:
			return nil, nil
		}
	}
	if len(raw) == 0 {
		return nil, &DecodeError{pkg, fmt.Errorf("missing payload")}
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return nil, &DecodeError{pkg, err}
	}
	if err := Validate(v); err != nil {
		return nil, &DecodeError{pkg, err}
	}
	return v, nil
}

// ForClass is the 19.1 rendition rule for a client of render class cls ("gpu" or "cell"): with `renditions`
// only the matching rendition is used and a class without one yields false; without `renditions` the combined
// file is fetched. The result is a copy whose sha256/size/inline/url describe the one file to fetch.
func (p PackRef) ForClass(cls string) (PackRef, bool) {
	if p.Renditions == nil {
		return p, p.SHA256 != ""
	}
	var e *Rendition
	switch cls {
	case "gpu":
		e = p.Renditions.GPU
	case "cell":
		e = p.Renditions.Cell
	}
	if e == nil {
		return PackRef{}, false
	}
	q := p
	q.Renditions = nil
	q.SHA256, q.Size, q.Inline, q.URL = e.SHA256, e.Size, e.Inline, e.URL
	return q, true
}

// ContextClose is Cobra.Context.Close (client to server, spec 3.3.4): the player closed the screen of the active
// context; the game decides what that means and answers with a Cobra.Reply carrying ID.
type ContextClose struct {
	ID     uint32 `json:"id"`
	Key    string `json:"key"`
	Ctx    int64  `json:"ctx"`
	Kind   string `json:"kind,omitempty"`   // console room away dock event
	Reason string `json:"reason,omitempty"` // user (default) | client
}
