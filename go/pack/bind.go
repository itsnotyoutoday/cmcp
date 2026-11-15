package pack

// Caps says which widgets a client implements (to apply `fallback` chains, spec 6.5).
type Caps struct {
	// Has reports whether the widget is implemented. nil: every widget of the core set and nothing else.
	Has func(widget string) bool
}

func (c Caps) has(w string) bool {
	if c.Has != nil {
		return c.Has(w)
	}
	return IsCoreWidget(w)
}

// BoundNode is a Node evaluated against the current data: what a renderer draws.
type BoundNode struct {
	Node     *Node
	Widget   string         // after fallback; "" when no usable widget (children are still laid out)
	Visible  bool           // show_if evaluated to true (or absent)
	Props    map[string]any // literal props overlaid with evaluated bindings; JSON-like values
	Layout   Layout
	Children []*BoundNode
	// Enabled is false when the node's cmd actions name a verb Env.CanSend refuses (spec 6.9), or
	// its `enabled` prop evaluated to false.
	Enabled bool
	// Exhausted is set on the root when the evaluation budget ran out; keep the previous frame's
	// values and count it (spec 10.3).
	Exhausted bool
}

// Bind evaluates the screen tree against env with a fresh evaluation budget (spec 10.3: 4096
// node evaluations) unless env.Budget is already set. It never fails: expression errors cannot
// occur at run time (they were rejected at load); missing data evaluates to null.
func (s *Screen) Bind(env *Env, caps Caps) *BoundNode {
	if env.Budget == nil {
		env.Budget = NewBudget()
	}
	env.Exhausted = false
	root := s.Root.BindNode(env, caps)
	root.Exhausted = env.Exhausted
	return root
}

// BindNode evaluates one node (and its subtree).
func (n *Node) BindNode(env *Env, caps Caps) *BoundNode {
	b := &BoundNode{Node: n, Visible: true, Enabled: true, Layout: n.Layout}
	if n.ShowIf != nil && n.ShowIf.Eval(env) != true {
		b.Visible = false
		return b
	}
	b.Widget = n.Widget
	if !caps.has(n.Widget) {
		b.Widget = ""
		for _, f := range n.Fallback {
			if caps.has(f) {
				b.Widget = f
				break
			}
		}
	}
	b.Props = make(map[string]any, len(n.Props)+len(n.Bind))
	for k, v := range n.Props {
		b.Props[k] = v
	}
	for k, e := range n.Bind {
		b.Props[k] = e.Eval(env)
	}
	if v, ok := b.Props["enabled"].(bool); ok && !v {
		b.Enabled = false
	}
	if env.CanSend != nil {
		for _, acts := range n.On {
			for _, a := range acts {
				if a.Kind == ActCmd && !env.CanSend(a.Cmd) {
					b.Enabled = false
				}
			}
		}
	}
	for _, c := range n.Children {
		b.Children = append(b.Children, c.BindNode(env, caps))
	}
	return b
}

// Walk calls f for b and every visible descendant (depth first).
func (b *BoundNode) Walk(f func(*BoundNode)) {
	if b == nil || !b.Visible {
		return
	}
	f(b)
	for _, c := range b.Children {
		c.Walk(f)
	}
}

// Find returns the first bound node with the given node id, or nil.
func (b *BoundNode) Find(id string) *BoundNode {
	var out *BoundNode
	b.Walk(func(x *BoundNode) {
		if out == nil && x.Node.ID == id {
			out = x
		}
	})
	return out
}
