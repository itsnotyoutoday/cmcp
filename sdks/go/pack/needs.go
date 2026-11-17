package pack

import (
	"regexp"
	"sort"

	"github.com/itsnotyoutoday/cmcp/sdks/go/session"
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

var refRE = regexp.MustCompile(`@([A-Z][a-z0-9]*(?:\.[A-Z][a-z0-9]*)+):`)

// ScreenNeeds returns the data packages a screen reads: every `@Package:path` reference anywhere in the
// screen's JSON (bindings, show_if, action arguments; conformance/screens.json computes the same set).
// Space.Ship.Status is always on and is not listed. Sprite expressions of schematic widgets are not scanned.
func ScreenNeeds(s *Screen) []string {
	set := map[string]bool{}
	for _, m := range refRE.FindAllSubmatch(s.Raw, -1) {
		set[string(m[1])] = true
	}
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

// builtinOrder is the catalogue order of the 15 built-in screens (spec 2.3.1); transporter, cargo and away are
// context-only.
var builtinOrder = []string{"operations", "power", "damage", "sensors", "tactical", "helm", "command", "engineering",
	"communications", "medical", "security", "shiproom", "transporter", "cargo", "away"}

var contextOnly = map[string]bool{"shiproom": true, "transporter": true, "cargo": true, "away": true}

// SessionCatalog is the screen catalogue of the built-in std.* screens in catalogue order, for
// session.Config.ScreenCatalog.
func SessionCatalog() []session.ScreenInfo {
	var out []session.ScreenInfo
	bp := BuiltinPack()
	for _, id := range builtinOrder {
		if s := bp.Screens[id]; s != nil {
			out = append(out, session.ScreenInfo{ID: "std." + id, Title: s.Title, Console: s.Console, Needs: ScreenNeeds(s), ContextOnly: contextOnly[id]})
		}
	}
	return out
}
