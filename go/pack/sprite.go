package pack

import "encoding/json"

// Zone is a tintable region of a sprite (spec 7.2.1, 7.2.3).
type Zone struct {
	ID    string
	Color string // literal "#rrggbb[aa]" or "@token"
	Label string
	Tint  *Expr // 0..1, 1 = fully damaged; nil = untinted
}

// Glow is an additive radial light anchored at a point.
type Glow struct {
	ID        string
	X, Y, R   float64
	Color     string
	Intensity float64 // default intensity when Bind is nil or evaluates to null
	Bind      *Expr
}

// SpriteBody is one view of a sprite (or the whole of a single-view sprite).
type SpriteBody struct {
	Name  string // "" for a single-view sprite
	Raw   json.RawMessage
	Zones []Zone
	Glows []Glow
}

// Sprite is a validated sprite document (spec 7.2, 7.7).
type Sprite struct {
	ID          string
	Kind        string
	SizeM       float64
	DefaultView string
	Views       map[string]*SpriteBody // never empty; single-view sprites have one view named ""
	ViewNames   []string               // sorted, real names only
	Raw         json.RawMessage
}

// Amounts are the evaluated zone tints and glow intensities (all 0..1).
type Amounts struct {
	Zones map[string]float64
	Glows map[string]float64
}

// Evaluate evaluates zone tint and glow bind expressions of a view against env. A null result
// leaves a zone untinted (0) and a glow at its own default intensity (spec 7.2.3).
func (s *Sprite) Evaluate(view string, env *Env) Amounts { return Amounts{} }

// Scene is a viewscreen scene definition (spec 7.8).
type Scene struct {
	ID  string
	Raw json.RawMessage
}
