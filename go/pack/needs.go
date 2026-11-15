package pack

import (
	"sort"

	"github.com/itsnotyoutoday/cmcp/session"
)

// Packages returns the data packages the expression reads (@Package: references), sorted.
func (e *Expr) Packages() []string {
	set := map[string]bool{}
	var walk func(n *enode)
	walk = func(n *enode) {
		if n == nil {
			return
		}
		if n.k == nRef {
			set[n.pkg] = true
		}
		walk(n.a)
		walk(n.b)
		walk(n.c)
		for _, a := range n.args {
			walk(a)
		}
	}
	walk(e.root)
	return sortedKeys(set)
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// ScreenNeeds returns the data packages a screen reads: every @Package: reference in its bindings,
// show_if conditions and action arguments, and in the zone/glow expressions of the sprites its
// schematic widgets draw. Space.Ship.Status is always on and is not listed.
func ScreenNeeds(s *Screen) []string {
	set := map[string]bool{}
	add := func(e *Expr) {
		if e != nil {
			for _, p := range e.Packages() {
				set[p] = true
			}
		}
	}
	var walk func(n *Node)
	walk = func(n *Node) {
		add(n.ShowIf)
		for _, e := range n.Bind {
			add(e)
		}
		for _, acts := range n.On {
			for _, a := range acts {
				for _, v := range a.Args {
					add(v.Expr)
				}
				add(a.To.Expr)
			}
		}
		if sp, ok := n.Props["sprite"].(string); ok && s.Pack != nil {
			if spr := s.Pack.Sprites[sp]; spr != nil {
				for _, b := range spr.Views {
					for _, z := range b.Zones {
						add(z.Tint)
					}
					for _, g := range b.Glows {
						add(g.Bind)
					}
				}
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(s.Root)
	delete(set, "Space.Ship.Status")
	return sortedKeys(set)
}

// CatalogFor lists the screens of a pack as session.ScreenInfo (ids "<prefix><screen>"): for the
// built-in pack the prefix is "std.", for a layout pack "<packid>/".
func CatalogFor(p *Pack, prefix string) []session.ScreenInfo {
	var out []session.ScreenInfo
	for _, id := range p.ScreenIDs {
		s := p.Screens[id]
		out = append(out, session.ScreenInfo{ID: prefix + id, Title: s.Title, Console: s.Console, Needs: ScreenNeeds(s)})
	}
	return out
}

// SessionCatalog is the screen catalogue of the built-in std.* screens, for session.Config.ScreenCatalog.
func SessionCatalog() []session.ScreenInfo { return CatalogFor(BuiltinPack(), "std.") }
