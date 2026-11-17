package pack

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/itsnotyoutoday/cmcp/sdks/go/data"
	"github.com/itsnotyoutoday/cmcp/sdks/go/schema"
)

// Limits of packs (spec 7.12, 10.3).
const (
	MaxPackBytes    = 1 << 20
	MaxSpriteBytes  = 256 << 10
	MaxNodes        = 512
	MaxNodeDepth    = 32
	MaxActions      = 4
	MaxSceneEffects = 16
)

// ErrInvalid wraps every Parse failure.
var ErrInvalid = errors.New("pack: invalid")

func bad(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// Needs is the pack's requirement block.
type Needs struct {
	Proto   int
	Widgets map[string]int // optional widgets and minimum versions
}

// MaxProto is the highest protocol version this build speaks; a pack whose needs.proto is above it is refused.
const MaxProto = 2

// Works reports whether the pack loads on a client speaking protocol version proto. needs.proto is "the lowest protocol the pack works
// with" and is read as AT LEAST (spec 20.3.6): a pack with needs.proto 1 loads in a v1 and a v2 client; needs.proto 2 only in v2.
func (n Needs) Works(proto int) bool { return n.Proto <= proto }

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
	// Theme is the theme pack this layout pack was designed for (spec 19.9): a hint with the same
	// standing as suggest_theme, subject to the player's "use the ship's theme" setting. It forces nothing.
	Theme   *ThemeRef
	Sounds  json.RawMessage // inline sound map (spec 9.4), nil if absent
	Raw     []byte          // the exact bytes parsed
	SHA256  string          // hex SHA-256 of Raw
	Builtin bool            // true for the embedded std.* pack
}

// ThemeRef is a layout pack's reference to a theme pack.
type ThemeRef struct {
	ID      string
	Version string // optional
}

// Tokens returns a resolver for this pack under the given theme tokens (may be nil).
func (p *Pack) Resolver(theme map[string]any) Tokens { return Tokens{Theme: theme, Pack: p.Tokens} }

// Screen is one screen of a pack.
type Screen struct {
	ID           string
	Pack         *Pack
	Title        string
	Console      string
	SuggestTheme string
	Root         *Node
	NodeCount    int
	// Raw is the screen's JSON (used to compute the packages it reads, ScreenNeeds).
	Raw []byte
}

// Options tunes Parse.
type Options struct {
	// Commands, when non-nil, is the server's catalogue: `cmd` actions naming other verbs are an error.
	Commands map[string]struct{}
	// MaxBytes overrides the 1 MiB pack size limit (0 = default).
	MaxBytes int
}

type widgetDef struct {
	Props  map[string]struct{ Required bool }
	Events []string
	Core   bool
}

var (
	catOnce sync.Once
	catalog map[string]widgetDef
)

// Widgets returns the widget names of the embedded vocabulary (schemas/widgets.catalogue.json).
func Widgets() []string {
	loadCatalog()
	out := make([]string, 0, len(catalog))
	for k := range catalog {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// IsCoreWidget reports whether the embedded vocabulary marks a widget core (spec 2.3.1).
func IsCoreWidget(name string) bool { loadCatalog(); return catalog[name].Core }

func loadCatalog() {
	catOnce.Do(func() {
		raw, err := schema.File("widgets.catalogue.json")
		if err != nil {
			panic(err)
		}
		var f struct {
			Widgets map[string]struct {
				Props  map[string]struct{ Required bool }
				Events []string
				Core   bool
			}
		}
		if err := json.Unmarshal(raw, &f); err != nil {
			panic(err)
		}
		catalog = map[string]widgetDef{}
		for k, w := range f.Widgets {
			catalog[k] = widgetDef{Props: w.Props, Events: w.Events, Core: w.Core}
		}
	})
}

// Parse validates a pack file (JSON bytes) and returns it, or an error describing the first
// failure; no partial result is ever returned (spec 10.2 rule 3). Steps: size, JSON (depth,
// finite numbers), the layout-pack JSON Schema (which embeds the sprite, sound-map and scene
// schemas), then everything the schema cannot say: expressions, widget vocabulary, one textport
// per screen, node limits, sprites against the rasteriser limits, zone/glow ids across views,
// scene and sprite references, tokens.
func Parse(raw []byte, opt Options) (*Pack, error) {
	loadCatalog()
	max := opt.MaxBytes
	if max <= 0 {
		max = MaxPackBytes
	}
	if len(raw) > max {
		return nil, bad("pack is %d bytes (max %d)", len(raw), max)
	}
	if !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) {
		return nil, bad("not a JSON object")
	}
	tree, err := data.Decode(raw)
	if err != nil {
		return nil, bad("JSON: %v", err)
	}
	root, _ := tree.(map[string]any)
	if f, ok := root["format"].(float64); ok && f > 1 {
		return nil, bad("pack format %v is newer than this client understands", f)
	}
	if errs := schema.Default().Validate("layout-pack.json", tree); len(errs) > 0 {
		return nil, bad("schema: %v", errs[0])
	}
	var shell struct {
		Sprites map[string]json.RawMessage `json:"sprites"`
		Scenes  map[string]json.RawMessage `json:"scenes"`
		Sounds  json.RawMessage            `json:"sounds"`
	}
	if err := json.Unmarshal(raw, &shell); err != nil {
		return nil, bad("JSON: %v", err)
	}
	sum := sha256.Sum256(raw)
	p := &Pack{
		Format: 1, ID: str(root["id"]), Version: str(root["version"]), Title: str(root["title"]),
		Raw: append([]byte(nil), raw...), SHA256: hex.EncodeToString(sum[:]),
		Tokens: map[string]any{}, Screens: map[string]*Screen{}, Sprites: map[string]*Sprite{}, Scenes: map[string]*Scene{},
	}
	if needs, ok := root["needs"].(map[string]any); ok {
		p.Needs.Proto = int(num(needs["proto"]))
		if p.Needs.Proto > MaxProto {
			return nil, bad("needs.proto %d: this client speaks up to %d", p.Needs.Proto, MaxProto)
		}
		if w, ok := needs["widgets"].(map[string]any); ok {
			p.Needs.Widgets = map[string]int{}
			for k, v := range w {
				p.Needs.Widgets[k] = int(num(v))
			}
		}
	}
	if t, ok := root["tokens"].(map[string]any); ok {
		for k, v := range t {
			p.Tokens[k] = v
		}
	}
	if th, ok := root["theme"].(map[string]any); ok {
		p.Theme = &ThemeRef{ID: str(th["id"]), Version: str(th["version"])}
	}
	if sp, ok := root["sound_pack"].(map[string]any); ok {
		p.SoundPack = &SoundPackRef{ID: str(sp["id"]), Version: str(sp["version"])}
	}
	if len(shell.Sounds) > 0 {
		p.Sounds = shell.Sounds
	}
	tk := p.Resolver(nil)
	// sprites first: screens and scenes refer to them
	for id, rawSp := range shell.Sprites {
		sp, err := parseSprite(id, rawSp, tk)
		if err != nil {
			return nil, bad("sprite %q: %v", id, err)
		}
		p.Sprites[id] = sp
	}
	for id, rawSc := range shell.Scenes {
		var sc map[string]any
		_ = json.Unmarshal(rawSc, &sc)
		if err := checkScene(id, sc, p, tk); err != nil {
			return nil, err
		}
		p.Scenes[id] = &Scene{ID: id, Raw: rawSc}
	}
	screens, _ := root["screens"].(map[string]any)
	for id, sv := range screens {
		sm, _ := sv.(map[string]any)
		scr := &Screen{ID: id, Pack: p, Title: str(sm["title"]), Console: str(sm["console"]), SuggestTheme: str(sm["suggest_theme"])}
		b := &builder{pack: p, opt: opt, scr: scr}
		n, err := b.node(sm["root"].(map[string]any), 0, "0")
		if err != nil {
			return nil, bad("screen %q: %v", id, err)
		}
		scr.Root = n
		scr.NodeCount = b.nodes
		scr.Raw, _ = json.Marshal(sm)
		// at most one: a layout presented off the main screen has none (spec 20.14.1a); the client adds its own textport when it shows
		// such a layout as the main screen
		if b.textports > 1 {
			return nil, bad("screen %q has %d textport nodes, at most 1 allowed", id, b.textports)
		}
		p.Screens[id] = scr
		p.ScreenIDs = append(p.ScreenIDs, id)
	}
	sort.Strings(p.ScreenIDs)
	return p, nil
}

func str(v any) string  { s, _ := v.(string); return s }
func num(v any) float64 { f, _ := v.(float64); return f }

type builder struct {
	pack      *Pack
	opt       Options
	scr       *Screen
	nodes     int
	textports int
}

func (b *builder) node(m map[string]any, depth int, path string) (*Node, error) {
	b.nodes++
	if b.nodes > MaxNodes {
		return nil, bad("more than %d nodes", MaxNodes)
	}
	if depth > MaxNodeDepth {
		return nil, bad("nesting deeper than %d", MaxNodeDepth)
	}
	n := &Node{ID: str(m["id"]), Path: path, Widget: str(m["widget"]), Label: str(m["label"])}
	def, known := catalog[n.Widget]
	if !known {
		// a widget from a later edition is acceptable only with a usable fallback (spec 6.5)
		okFB := false
		if fb, ok := m["fallback"].([]any); ok {
			for _, f := range fb {
				if _, k := catalog[str(f)]; k {
					okFB = true
				}
			}
		}
		if !okFB {
			return nil, bad("unknown widget %q", n.Widget)
		}
	}
	if n.Widget == "textport" {
		b.textports++
	}
	if fb, ok := m["fallback"].([]any); ok {
		for _, f := range fb {
			n.Fallback = append(n.Fallback, str(f))
		}
	}
	if props, ok := m["props"].(map[string]any); ok {
		n.Props = props
	}
	if bs, ok := m["bind"].(map[string]any); ok {
		n.Bind = map[string]*Expr{}
		n.BindSrc = map[string]string{}
		for k, v := range bs {
			e, err := ParseExpr(str(v))
			if err != nil {
				return nil, bad("%s.bind.%s: %v", n.Widget, k, err)
			}
			n.Bind[k], n.BindSrc[k] = e, str(v)
		}
	}
	if s := str(m["show_if"]); s != "" {
		e, err := ParseExpr(s)
		if err != nil {
			return nil, bad("%s.show_if: %v", n.Widget, err)
		}
		n.ShowIf = e
	}
	if known {
		for pn, pd := range def.Props {
			if !pd.Required || n.Widget == "label" {
				continue
			}
			_, lit := n.Props[pn]
			_, bnd := n.Bind[pn]
			if !lit && !bnd {
				return nil, bad("widget %s is missing required prop %s", n.Widget, pn)
			}
		}
	}
	if known && n.Widget == "viewscreen" {
		if sc, ok := n.Props["scene"].(string); ok {
			if _, ok := b.pack.Scenes[sc]; !ok {
				return nil, bad("viewscreen names scene %q that the pack does not define", sc)
			}
		}
	}
	if known && n.Widget == "schematic" {
		if sp, ok := n.Props["sprite"].(string); ok {
			if _, ok := b.pack.Sprites[sp]; !ok {
				return nil, bad("schematic names sprite %q that the pack does not carry", sp)
			}
		}
	}
	if on, ok := m["on"].(map[string]any); ok {
		n.On = map[string][]Action{}
		for ev, av := range on {
			if known && !hasEvent(def, ev) && !fallbackHasEvent(n.Fallback, ev) {
				return nil, bad("widget %s has no event %q", n.Widget, ev)
			}
			var list []any
			if arr, ok := av.([]any); ok {
				list = arr
			} else {
				list = []any{av}
			}
			if len(list) > MaxActions {
				return nil, bad("more than %d actions on %s", MaxActions, ev)
			}
			for _, a := range list {
				act, err := b.action(a.(map[string]any))
				if err != nil {
					return nil, err
				}
				n.On[ev] = append(n.On[ev], act)
			}
		}
	}
	if l, ok := m["layout"].(map[string]any); ok {
		n.Layout = Layout{Dir: str(l["dir"]), Gap: num(l["gap"]), Pad: num(l["pad"]), Weight: num(l["weight"]), Size: num(l["size"]),
			Cols: int(num(l["cols"])), Rows: int(num(l["rows"])), Col: int(num(l["col"])), Row: int(num(l["row"])),
			ColSpan: int(num(l["colspan"])), RowSpan: int(num(l["rowspan"])), Align: str(l["align"])}
		_, n.Layout.HasSize = l["size"]
		n.Layout.Cell = parseHint(l["cell"])
		n.Layout.GPU = parseHint(l["gpu"])
	}
	if ch, ok := m["children"].([]any); ok {
		for i, c := range ch {
			cn, err := b.node(c.(map[string]any), depth+1, fmt.Sprintf("%s.%d", path, i))
			if err != nil {
				return nil, err
			}
			n.Children = append(n.Children, cn)
		}
	}
	return n, nil
}

func hasEvent(d widgetDef, ev string) bool {
	for _, e := range d.Events {
		if e == ev {
			return true
		}
	}
	return false
}

func (b *builder) value(v any) (Value, error) {
	if s, ok := v.(string); ok && strings.HasPrefix(s, "=") {
		e, err := ParseExpr(s[1:])
		if err != nil {
			return Value{}, bad("%v", err)
		}
		return Value{Expr: e}, nil
	}
	return Value{Lit: v}, nil
}

func (b *builder) action(m map[string]any) (Action, error) {
	switch {
	case m["cmd"] != nil:
		a := Action{Kind: ActCmd, Cmd: str(m["cmd"]), Args: map[string]Value{}, Text: str(m["text"])}
		if b.opt.Commands != nil {
			if _, ok := b.opt.Commands[a.Cmd]; !ok {
				return a, bad("action uses command %s that is not in the command catalogue", a.Cmd)
			}
		}
		if args, ok := m["args"].(map[string]any); ok {
			for k, v := range args {
				val, err := b.value(v)
				if err != nil {
					return a, err
				}
				a.Args[k] = val
			}
		}
		return a, nil
	case m["set"] != nil:
		v, err := b.value(m["to"])
		return Action{Kind: ActSet, Key: str(m["set"]), To: v}, err
	case m["sound"] != nil:
		p, _ := m["params"].(map[string]any)
		return Action{Kind: ActSound, Sound: str(m["sound"]), Params: p}, nil
	case m["show"] != nil:
		return Action{Kind: ActShow, Screen: str(m["show"])}, nil
	}
	return Action{}, bad("empty action")
}

func checkScene(id string, sc map[string]any, p *Pack, tk Tokens) error {
	if contacts, ok := sc["contacts"].(map[string]any); ok {
		if art, ok := contacts["art"].(map[string]any); ok {
			for t, a := range art {
				if _, ok := p.Sprites[str(a)]; !ok {
					return bad("scene %q contact art %q names sprite %q that the pack does not carry", id, t, str(a))
				}
			}
		}
	}
	if fx, ok := sc["effects"].(map[string]any); ok {
		if len(fx) > MaxSceneEffects {
			return bad("scene %q has more than %d effects", id, MaxSceneEffects)
		}
		for k, e := range fx {
			if c := str(e.(map[string]any)["color"]); c != "" {
				if _, ok := tk.Color(c); !ok {
					return bad("scene %q effect %q: unknown token %s", id, k, c)
				}
			}
		}
	}
	if bd, ok := sc["backdrop"].(map[string]any); ok {
		if c := str(bd["color"]); c != "" {
			if _, ok := tk.Color(c); !ok {
				return bad("scene %q backdrop: unknown token %s", id, c)
			}
		}
	}
	return nil
}

// fallbackHasEvent reports whether any fallback widget of a node declares ev: a node may carry the
// events of the widget that replaces it (a joystick node mapping helm-controls events, spec 6.5).
func fallbackHasEvent(fallback []string, ev string) bool {
	for _, f := range fallback {
		if d, ok := catalog[f]; ok && hasEvent(d, ev) {
			return true
		}
	}
	return false
}

func parseHint(v any) *LayoutHint {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	h := &LayoutHint{}
	f := func(k string) *float64 {
		if x, ok := m[k].(float64); ok {
			return &x
		}
		return nil
	}
	i := func(k string) *int {
		if x, ok := m[k].(float64); ok {
			n := int(x)
			return &n
		}
		return nil
	}
	if d, ok := m["dir"].(string); ok {
		h.Dir = &d
	}
	if a, ok := m["align"].(string); ok {
		h.Align = &a
	}
	h.Gap, h.Pad, h.Weight, h.Size = f("gap"), f("pad"), f("weight"), f("size")
	h.Cols, h.Rows, h.Col, h.Row, h.ColSpan, h.RowSpan = i("cols"), i("rows"), i("col"), i("row"), i("colspan"), i("rowspan")
	h.Hidden, _ = m["hidden"].(bool)
	h.Order = i("order")
	return h
}
