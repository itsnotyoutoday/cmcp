package pack

// Caps says which widgets a client implements (to apply `fallback` chains, spec 6.5).
type Caps struct {
	// Has reports whether the widget is implemented. nil: every widget of the core set and nothing optional.
	Has func(widget string) bool
}

// BoundNode is a Node evaluated against the current data: what a renderer draws.
type BoundNode struct {
	Node     *Node
	Widget   string         // after fallback; "" when no usable widget (children are still laid out)
	Visible  bool           // show_if evaluated to true (or absent)
	Props    map[string]any // literal props overlaid with evaluated bindings; JSON-like values
	Layout   Layout
	Children []*BoundNode
	// Enabled is false when the node's primary action is a cmd the current console may not send
	// (spec 6.9: shown disabled). Set by BindFor with a session UI; Bind leaves it true.
	Enabled bool
}

// Bind evaluates the screen tree against env. It never fails: expression errors cannot occur at
// run time (they were rejected at load); missing data evaluates to null.
func (s *Screen) Bind(env *Env, caps Caps) *BoundNode { return nil }

// BindNode evaluates one node (and its subtree).
func (n *Node) BindNode(env *Env, caps Caps) *BoundNode { return nil }
