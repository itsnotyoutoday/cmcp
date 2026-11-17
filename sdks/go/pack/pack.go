package pack

// Layout is a node's layout block (spec 6.3). Zero values mean "absent" unless a Has* flag says
// otherwise; sizes are abstract units (spec 6.3: 8x16 units per cell).
type Layout struct {
	Dir                                    string // row | col | grid | stack ("" = col)
	Gap, Pad, Weight, Size                 float64
	HasSize                                bool
	Cols, Rows, Col, Row, ColSpan, RowSpan int
	Align                                  string
	// Cell and GPU are per-class hints (spec 6.13): the same keys as the layout plus Hidden and Order.
	// A hint for the other class is ignored; Bind applies the hint of Caps.Class over the base values.
	Cell, GPU *LayoutHint
}

// LayoutHint is layout.cell or layout.gpu. Nil pointers mean "not set" (the base value applies).
type LayoutHint struct {
	Dir                                    *string
	Gap, Pad, Weight, Size                 *float64
	Cols, Rows, Col, Row, ColSpan, RowSpan *int
	Align                                  *string
	Hidden                                 bool // omit this node in this class
	Order                                  *int // position among siblings in this class; the cell renderer's default focus order
}

// apply overlays the hint on a layout (hints first, then base values: spec 6.13).
func (h *LayoutHint) apply(l Layout) Layout {
	if h == nil {
		return l
	}
	if h.Dir != nil {
		l.Dir = *h.Dir
	}
	if h.Gap != nil {
		l.Gap = *h.Gap
	}
	if h.Pad != nil {
		l.Pad = *h.Pad
	}
	if h.Weight != nil {
		l.Weight = *h.Weight
	}
	if h.Size != nil {
		l.Size, l.HasSize = *h.Size, true
	}
	if h.Cols != nil {
		l.Cols = *h.Cols
	}
	if h.Rows != nil {
		l.Rows = *h.Rows
	}
	if h.Col != nil {
		l.Col = *h.Col
	}
	if h.Row != nil {
		l.Row = *h.Row
	}
	if h.ColSpan != nil {
		l.ColSpan = *h.ColSpan
	}
	if h.RowSpan != nil {
		l.RowSpan = *h.RowSpan
	}
	if h.Align != nil {
		l.Align = *h.Align
	}
	return l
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
	Text   string           // ActCmd: "auto" | "none" (Cobra.Cmd.text, spec 4.3.1); "" = auto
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
