package pack

import (
	"sort"
	"strings"

	"github.com/itsnotyoutoday/cmcp/sdks/go/focus"
)

// Caps says which widgets a client implements (to apply `fallback` chains, spec 6.5).
type Caps struct {
	// Has reports whether the widget is implemented. nil: every widget of the core set and nothing else.
	Has func(widget string) bool
	// Class is the renderer class, "cell" or "gpu": its layout hints are applied (hidden nodes are
	// omitted, order and the hint's values override the base layout, spec 6.13). "" applies none.
	Class string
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
	// Order is this node's layout hint order for the class (nil: none). Children are already sorted by it.
	Order *int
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
	if h := n.hint(caps.Class); h != nil {
		b.Layout = h.apply(n.Layout)
		b.Order = h.Order
		if h.Hidden {
			b.Visible = false
			return b
		}
	}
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
	sortByOrder(b.Children)
	return b
}

func (n *Node) hint(class string) *LayoutHint {
	switch class {
	case "cell":
		return n.Layout.Cell
	case "gpu":
		return n.Layout.GPU
	}
	return nil
}

// sortByOrder arranges siblings by their class order hint (lower first); a sibling without a hint
// keeps its own position as its key, so hints and plain nodes interleave predictably.
func sortByOrder(c []*BoundNode) {
	any := false
	for _, x := range c {
		if x.Order != nil {
			any = true
		}
	}
	if !any {
		return
	}
	key := func(i int) int {
		if c[i].Order != nil {
			return *c[i].Order
		}
		return i
	}
	keys := make([]int, len(c))
	for i := range c {
		keys[i] = key(i)
	}
	idx := make([]int, len(c))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool { return keys[idx[a]] < keys[idx[b]] })
	out := make([]*BoundNode, len(c))
	for i, j := range idx {
		out[i] = c[j]
	}
	copy(c, out)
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

// focusKind maps a widget to its keyboard behaviour (spec 6.12): buttons and toggles are pressed,
// sliders adjusted, every other widget with events is a list-like panel.
func focusKind(widget string) (focus.Kind, bool) {
	switch widget {
	case "button", "toggle":
		return focus.Button, true
	case "slider":
		return focus.Slider, true
	}
	if d, ok := catalog[widget]; ok && len(d.Events) > 0 {
		return focus.List, true
	}
	return "", false
}

// Focusables returns the controls of the tree the keyboard can reach, in focus order (tree order
// with the class order hints already applied): visible, enabled widgets that have events.
// textport and widgets without events are skipped.
func (b *BoundNode) Focusables() []*BoundNode {
	var out []*BoundNode
	b.Walk(func(x *BoundNode) {
		if x.Widget == "" || !x.Enabled {
			return
		}
		if _, ok := focusKind(x.Widget); ok && len(x.Node.On) > 0 {
			out = append(out, x)
		}
	})
	return out
}

// FocusPlan builds the inputs of the focus package for a bound screen: the panels (id = Node.Path),
// the automatic mnemonics (the `key` prop first, then the first free letter of the text, 6.12.1)
// and the nodes in the same order. reserved are letters the client keeps for itself.
func (b *BoundNode) FocusPlan(reserved []string) ([]focus.Panel, map[string]string, []*BoundNode) {
	nodes := b.Focusables()
	panels := make([]focus.Panel, 0, len(nodes))
	var controls []focus.Control
	for _, n := range nodes {
		k, _ := focusKind(n.Widget)
		hold := 0
		if h, ok := n.Props["hold_ms"].(float64); ok {
			hold = int(h)
		}
		panels = append(panels, focus.Panel{ID: n.Node.Path, Kind: k, HoldMS: hold})
		if k == focus.Button {
			text, _ := n.Props["text"].(string)
			key, _ := n.Props["key"].(string)
			controls = append(controls, focus.Control{ID: n.Node.Path, Text: text, Key: strings.ToLower(key)})
		}
	}
	return panels, focus.AssignMnemonics(controls, reserved), nodes
}
