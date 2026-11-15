package pack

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
