package pack

import (
	"encoding/json"
	"errors"
)

// ErrNotImplemented marks API that is declared but not built yet.
var ErrNotImplemented = errors.New("pack: not implemented")

// Needs is the pack's requirement block.
type Needs struct {
	Proto   int
	Widgets map[string]int // optional widgets and minimum versions
}

// SoundPackRef names the sound pack of a layout pack (spec 9.4).
type SoundPackRef struct {
	ID      string
	Version string
}

// Pack is a fully validated layout pack. Nothing in it is half-checked: every expression
// parses, every limit holds, every sprite and scene is valid.
type Pack struct {
	Format    int
	ID        string
	Version   string
	Title     string
	Needs     Needs
	Tokens    map[string]any // token name -> string colour or number
	Screens   map[string]*Screen
	ScreenIDs []string // sorted
	Sprites   map[string]*Sprite
	Scenes    map[string]*Scene
	SoundPack *SoundPackRef
	Sounds    json.RawMessage // inline sound map (spec 9.4), nil if absent
	Raw       []byte          // the exact bytes parsed
	SHA256    string          // hex SHA-256 of Raw
	Builtin   bool            // true for the embedded std.* pack
}

// Screen is one screen of a pack.
type Screen struct {
	ID           string
	Pack         *Pack
	Title        string
	Console      string
	SuggestTheme string
	Root         *Node
}

// Layout is a node's layout block (spec 6.3). Zero values mean "absent" unless a Has* flag says
// otherwise; sizes are abstract units (spec 6.3: 8x16 units per cell).
type Layout struct {
	Dir                                    string // row | col | grid | stack ("" = col)
	Gap, Pad, Weight, Size                 float64
	HasSize                                bool
	Cols, Rows, Col, Row, ColSpan, RowSpan int
	Align                                  string
}

// ActionKind is one of the four action forms (spec 6.9).
type ActionKind int

// Action kinds.
const (
	ActCmd   ActionKind = iota // send Cobra.Cmd
	ActSet                     // write screen UI state ($ui)
	ActSound                   // play a UI sound locally
	ActShow                    // switch screen within the console, client-local
)

// Value is a literal or an "=expr" expression (action args, set.to).
type Value struct {
	Lit  any
	Expr *Expr // non-nil: evaluate; Lit unused
}

// Action is one entry of a node's `on` map.
type Action struct {
	Kind   ActionKind
	Cmd    string           // ActCmd: verb
	Args   map[string]Value // ActCmd: arguments
	Key    string           // ActSet: "ui.cid"
	To     Value            // ActSet
	Sound  string           // ActSound: event id
	Params map[string]any   // ActSound
	Screen string           // ActShow: "<packid>/<screen>" or "std.<name>"
}

// Node is one widget instance of a screen tree.
type Node struct {
	ID       string
	Path     string // stable position key such as "0.2.1"; unique within a screen
	Widget   string
	Label    string
	Props    map[string]any   // literal props
	Bind     map[string]*Expr // prop -> compiled expression (overrides the literal of the same name)
	BindSrc  map[string]string
	On       map[string][]Action
	Layout   Layout
	Children []*Node
	Fallback []string
	ShowIf   *Expr
}

// Parse validates a pack file (JSON bytes) and returns it, or an error describing the first
// failure; no partial result is ever returned (spec 10.2 rule 3).
func Parse(raw []byte, opt Options) (*Pack, error) { return nil, ErrNotImplemented }

// Options tunes Parse.
type Options struct {
	// Commands, when non-nil, is the server's catalogue: `cmd` actions naming other verbs are an error.
	Commands map[string]struct{}
	// MaxBytes overrides the 1 MiB pack size limit (0 = default).
	MaxBytes int
	// Widgets are the optional widgets this client implements; a pack that `needs` an optional
	// widget the client lacks still loads (nodes use `fallback`), so this is informational.
	Widgets map[string]int
}

// Builtin returns a built-in screen by id ("std.operations", "std.sensors", ...) or nil.
func Builtin(id string) *Screen { return nil }

// BuiltinPack returns the embedded pack that holds the std.* screens.
func BuiltinPack() *Pack { return nil }
