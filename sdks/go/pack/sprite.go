package pack

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/itsnotyoutoday/cmcp/sdks/go/data"
	"github.com/itsnotyoutoday/cmcp/sdks/go/raster"
)

// Zone is a tintable region of a sprite (spec 7.2.1, 7.2.3).
type Zone struct {
	ID    string
	Color string // literal "#rrggbb[aa]" or "@token"
	Label string
	Tint  *Expr // 0..1, 1 = fully damaged; nil = untinted. Reads the OWN ship's data: own-ship art only.
	// ContactTint is the expression for contact art: it may read only $contact.* (for example
	// $contact.integrity.<zone_id>, 0..1 when known). nil: contacts are drawn untinted there.
	ContactTint *Expr
}

// Glow is an additive radial light anchored at a point.
type Glow struct {
	ID        string
	X, Y, R   float64
	Color     string
	Intensity float64 // own default intensity (0 means 1, as in the rasteriser)
	Bind      *Expr   // own ship only
	// ContactBind is the contact-art expression ($contact.* only); nil: the glow stays at its own intensity.
	ContactBind *Expr
}

// SpriteBody is one view of a sprite (or the whole of a single-view sprite).
type SpriteBody struct {
	Name  string // "" for a single-view sprite
	Raw   json.RawMessage
	Zones []Zone
	Glows []Glow
	tree  map[string]any
}

// Sprite is a validated sprite document (spec 7.2, 7.7).
type Sprite struct {
	ID          string
	Kind        string
	SizeM       float64
	DefaultView string
	Views       map[string]*SpriteBody // never empty for vector sprites; single-view sprites have one view named ""
	ViewNames   []string               // sorted real view names ("" excluded)
	Raw         json.RawMessage
	Raster      *RasterTier // the raster tier (7.9), if present
	ANSI        []string    // plain text tier rows, if present
	Model       string      // parametric tier
	Params      map[string]any
}

// Amounts are the evaluated zone tints and glow intensities (all 0..1).
type Amounts struct {
	Zones map[string]float64
	Glows map[string]float64
}

// Params converts the amounts to rasteriser render parameters.
func (a Amounts) Params() *raster.Params { return &raster.Params{Zones: a.Zones, Glows: a.Glows} }

// Scene is a viewscreen scene definition (spec 7.8).
type Scene struct {
	ID  string
	Raw json.RawMessage
}

func parseSprite(id string, rawSp json.RawMessage, tk Tokens) (*Sprite, error) {
	if len(rawSp) > MaxSpriteBytes {
		return nil, fmt.Errorf("sprite is %d bytes (max %d)", len(rawSp), MaxSpriteBytes)
	}
	tree, err := data.Decode(rawSp)
	if err != nil {
		return nil, err
	}
	m := tree.(map[string]any)
	sp := &Sprite{ID: id, Raw: rawSp, Kind: str(m["kind"]), SizeM: num(m["size_m"]), DefaultView: str(m["view"]), Views: map[string]*SpriteBody{}}
	if r, ok := m["raster"]; ok {
		rt, err := parseRasterTier(r)
		if err != nil {
			return nil, err
		}
		sp.Raster = rt
	}
	if a, ok := m["ansi"].([]any); ok {
		if len(a) > 64 {
			return nil, fmt.Errorf("ansi art has %d rows (max 64)", len(a))
		}
		for _, r := range a {
			sp.ANSI = append(sp.ANSI, str(r))
		}
	}
	sp.Model = str(m["model"])
	sp.Params, _ = m["params"].(map[string]any)
	if views, ok := m["views"].(map[string]any); ok {
		for name, v := range views {
			vm := v.(map[string]any)
			b, err := parseBody(name, vm, tk)
			if err != nil {
				return nil, fmt.Errorf("view %q: %v", name, err)
			}
			sp.Views[name] = b
			sp.ViewNames = append(sp.ViewNames, name)
		}
		sort.Strings(sp.ViewNames)
		// zone and glow ids must be the same in every view (spec 7.7)
		var first *SpriteBody
		for _, n := range sp.ViewNames {
			b := sp.Views[n]
			if first == nil {
				first = b
				continue
			}
			if !sameIDs(first, b) {
				return nil, fmt.Errorf("zone/glow ids of view %q differ from view %q", n, first.Name)
			}
		}
		if sp.DefaultView == "" || sp.Views[sp.DefaultView] == nil {
			if sp.Views["side"] != nil {
				sp.DefaultView = "side"
			} else if len(sp.ViewNames) > 0 {
				sp.DefaultView = sp.ViewNames[0]
			}
		}
	} else if _, ok := m["layers"]; ok {
		b, err := parseBody("", m, tk)
		if err != nil {
			return nil, err
		}
		sp.Views[""] = b
		sp.DefaultView = ""
	}
	return sp, nil
}

func sameIDs(a, b *SpriteBody) bool {
	ids := func(s *SpriteBody) string {
		var l []string
		for _, z := range s.Zones {
			l = append(l, "z:"+z.ID)
		}
		for _, g := range s.Glows {
			l = append(l, "g:"+g.ID)
		}
		sort.Strings(l)
		return fmt.Sprint(l)
	}
	return ids(a) == ids(b)
}

func parseBody(name string, m map[string]any, tk Tokens) (*SpriteBody, error) {
	raw, _ := json.Marshal(m)
	b := &SpriteBody{Name: name, Raw: raw, tree: m}
	// tokens must resolve, then the rasteriser's own limits and grammar apply to the substituted document
	sub, ok := tk.substitute(m)
	if !ok {
		return nil, fmt.Errorf("unresolvable token")
	}
	subRaw, _ := json.Marshal(sub)
	if _, err := raster.ParseJSON(subRaw, nil); err != nil {
		return nil, err
	}
	if zs, ok := m["zones"].([]any); ok {
		for _, z := range zs {
			zm := z.(map[string]any)
			zone := Zone{ID: str(zm["id"]), Color: str(zm["color"]), Label: str(zm["label"])}
			if t := str(zm["contact_tint"]); t != "" {
				e, err := ParseExpr(t)
				if err != nil {
					return nil, fmt.Errorf("zone %s contact_tint: %v", zone.ID, err)
				}
				zone.ContactTint = e
			}
			if t := str(zm["tint"]); t != "" {
				e, err := ParseExpr(t)
				if err != nil {
					return nil, fmt.Errorf("zone %s tint: %v", zone.ID, err)
				}
				zone.Tint = e
			}
			b.Zones = append(b.Zones, zone)
		}
	}
	if gs, ok := m["glows"].([]any); ok {
		for _, g := range gs {
			gm := g.(map[string]any)
			glow := Glow{ID: str(gm["id"]), X: num(gm["x"]), Y: num(gm["y"]), R: num(gm["r"]), Color: str(gm["color"]), Intensity: num(gm["intensity"])}
			if t := str(gm["contact_bind"]); t != "" {
				e, err := ParseExpr(t)
				if err != nil {
					return nil, fmt.Errorf("glow %s contact_bind: %v", glow.ID, err)
				}
				glow.ContactBind = e
			}
			if t := str(gm["bind"]); t != "" {
				e, err := ParseExpr(t)
				if err != nil {
					return nil, fmt.Errorf("glow %s bind: %v", glow.ID, err)
				}
				glow.Bind = e
			}
			b.Glows = append(b.Glows, glow)
		}
	}
	return b, nil
}

// Body returns the named view (or the default view when name is "" or unknown).
func (s *Sprite) Body(view string) *SpriteBody {
	if b, ok := s.Views[view]; ok {
		return b
	}
	return s.Views[s.DefaultView]
}

func clamp01(f float64) float64 {
	if f < 0 {
		return 0
	}
	if f > 1 {
		return 1
	}
	return f
}

// EvaluateContact evaluates the contact_tint and contact_bind expressions of a view for one contact
// (its Space.Contacts entry). Own-ship tint/bind are NOT evaluated and every @ reference reads
// null (spec 7.2.3): never call Evaluate for another ship's art, it would show the own ship's damage.
func (s *Sprite) EvaluateContact(view string, contact any) Amounts {
	a := Amounts{Zones: map[string]float64{}, Glows: map[string]float64{}}
	b := s.Body(view)
	if b == nil {
		return a
	}
	env := &Env{Contact: contact}
	for _, z := range b.Zones {
		v := 0.0
		if z.ContactTint != nil {
			if f, ok := z.ContactTint.Eval(env).(float64); ok {
				v = clamp01(f)
			}
		}
		a.Zones[z.ID] = v
	}
	for _, g := range b.Glows {
		v := g.Intensity
		if v == 0 {
			v = 1
		}
		if g.ContactBind != nil {
			if f, ok := g.ContactBind.Eval(env).(float64); ok {
				v = f
			}
		}
		a.Glows[g.ID] = clamp01(v)
	}
	return a
}

// Evaluate evaluates zone tint and glow bind expressions of a view against env. OWN SHIP ONLY (the
// schematic widget); for contact art use EvaluateContact. A null result
// leaves a zone untinted (0) and a glow at its own default intensity (spec 7.2.3). Results are
// clamped to 0..1.
func (s *Sprite) Evaluate(view string, env *Env) Amounts {
	a := Amounts{Zones: map[string]float64{}, Glows: map[string]float64{}}
	b := s.Body(view)
	if b == nil {
		return a
	}
	for _, z := range b.Zones {
		v := 0.0
		if z.Tint != nil {
			if f, ok := z.Tint.Eval(env).(float64); ok {
				v = clamp01(f)
			}
		}
		a.Zones[z.ID] = v
	}
	for _, g := range b.Glows {
		v := g.Intensity
		if v == 0 {
			v = 1
		}
		if g.Bind != nil {
			if f, ok := g.Bind.Eval(env).(float64); ok {
				v = f
			}
		}
		a.Glows[g.ID] = clamp01(v)
	}
	return a
}

// Resolve returns the rasteriser sprite of a view with every @token replaced by its colour
// (spec 7.2.3: the client resolves tokens before handing the sprite to the rasteriser). Treat the
// result as immutable; cache it per (sprite, view, token values).
func (s *Sprite) Resolve(view string, tk Tokens) (*raster.Sprite, error) {
	b := s.Body(view)
	if b == nil {
		return nil, fmt.Errorf("sprite %q has no vector view", s.ID)
	}
	sub, ok := tk.substitute(b.tree)
	if !ok {
		return nil, fmt.Errorf("sprite %q: unresolvable token", s.ID)
	}
	raw, _ := json.Marshal(sub)
	return raster.ParseJSON(raw, nil)
}

// ParseSprite validates a standalone sprite document (a file such as sprites/marauder.json)
// against the schema, the rasteriser limits and the CMCP rules, with the given token resolver.
func ParseSprite(id string, raw []byte, tk Tokens) (*Sprite, error) {
	if errs := schemaValidate("sprite.json", raw); len(errs) > 0 {
		return nil, fmt.Errorf("%w: schema: %v", ErrInvalid, errs[0])
	}
	sp, err := parseSprite(id, raw, tk)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	return sp, nil
}
