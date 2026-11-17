package session

import (
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/ambient"
	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
	"github.com/itsnotyoutoday/cmcp/sdks/go/shake"
)

// AmbientConfig configures the ship-wide alert ambience (spec 6.17.1): the theme's alert_ambient tuning, the
// player's alert_ambient setting (theme|on|off), the effective recolour mode, the theme's red edge colour and the
// yellow set's role r ("" when the theme has no yellow set).
type AmbientConfig struct {
	Tuning       ambient.Tuning
	Player       string
	RecolourMode string
	ThemeEdge    string
	YellowR      string
}

// ShakeConfig configures the hit shake (spec 6.18).
type ShakeConfig struct {
	Class   string // "cell" or "gpu"
	Tuning  shake.Tuning
	Player  string
	Calm    bool
	Reduced bool
}

type activeShake struct {
	start    time.Time
	strength float64
	layer    string
	facing   string
}

type fxState struct {
	amb       *AmbientConfig
	shk       *ShakeConfig
	shownLook ambient.Look
	cur       *activeShake
	limiter   shake.Limiter
	lastStep  int
}

// SetAmbient sets the ambience configuration (call when the theme or settings change); nil turns it off.
func (c *Client) SetAmbient(cfg *AmbientConfig) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.fx.amb = cfg
	c.fx.shownLook = ambient.Look{}
	c.dirty()
}

// SetShake sets the hit-shake configuration; nil turns it off.
func (c *Client) SetShake(cfg *ShakeConfig) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.fx.shk, c.fx.cur = cfg, nil
	c.dirty()
}

func (c *Client) ambientAt(now time.Time) ambient.Look {
	cfg := c.fx.amb
	if cfg == nil || !c.ambientOn() {
		return ambient.Look{}
	}
	if e := c.m.ActiveEntry(); e != nil && e.Ambient != nil && !*e.Ambient {
		return ambient.Look{}
	}
	level := 1.0
	if c.pulseCfg != nil {
		level = c.pulseAt(now).Level
	}
	return ambient.LookFor(c.alert, cfg.Tuning, cfg.Player, cfg.RecolourMode, cfg.ThemeEdge, cfg.YellowR, level)
}

// Ambient is the ambience at now: draw it on every screen aboard. The hue amount follows the pulse level, so a gpu
// client calls it per frame; a cell client reads UI.Ambient, which Tick refreshes.
func (c *Client) Ambient(now time.Time) ambient.Look {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ambientAt(now)
}

func sameLook(a, b ambient.Look) bool {
	return a.Edge == b.Edge && (a.Hue == nil) == (b.Hue == nil) && (a.Hue == nil || a.Hue.Colour == b.Hue.Colour)
}

func ms(t time.Time) float64 { return float64(t.UnixNano()) / 1e6 }

// onHit starts a shake for a `hit` event on the player's own ship (data.cid "self"), subject to the limiter.
func (c *Client) onHit(now time.Time, ev *msg.Event) {
	cfg := c.fx.shk
	if cfg == nil || !c.ambientOn() || ev.Type != "hit" || !shake.Enabled(cfg.Player, cfg.Tuning) {
		return
	}
	if cid, _ := ev.Data["cid"].(string); cid != "self" {
		return
	}
	st := shake.Strength(ev.Data, 0)
	if !c.fx.limiter.Admit(shake.Hit{T: ms(now), Strength: st}) {
		return
	}
	facing, _ := ev.Data["facing"].(string)
	c.fx.cur = &activeShake{start: now, strength: st, layer: shake.Layer(ev.Data), facing: facing}
	c.fx.lastStep = -1
}

// ShakeState is the shake at an instant. For a gpu client Offset is the scene-pixel offset of the frame and
// widgets (never the textport or the input line); for a cell client Step is the one-cell offset and Index the step
// number. Active is false at rest.
type ShakeState struct {
	Active bool
	Offset [2]float64
	Step   [2]int
	Index  int
}

// Shake returns the current shake: a gpu host calls it per frame; a cell host calls it when UI.Rev changes.
func (c *Client) Shake(now time.Time) ShakeState {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.shakeAt(now)
}

func (c *Client) shakeAt(now time.Time) ShakeState {
	cfg, cur := c.fx.shk, c.fx.cur
	if cfg == nil || cur == nil || !c.ambientOn() {
		return ShakeState{Index: -1}
	}
	t := ms(now) - ms(cur.start)
	if cfg.Class == "cell" {
		steps := shake.CellSteps(cur.strength, cur.layer, cur.facing, cfg.Calm, cfg.Reduced)
		i := int(t / shake.CellStepMS)
		if t < 0 || i >= len(steps) {
			return ShakeState{Index: -1}
		}
		return ShakeState{Active: true, Step: steps[i], Index: i}
	}
	if cfg.Reduced {
		return ShakeState{Index: -1}
	}
	if p := shake.ParamsFor(cur.strength, cur.layer, cfg.Tuning.Scale, cfg.Calm); t < 0 || t >= float64(p.DurMS) {
		return ShakeState{Index: -1}
	}
	return ShakeState{Active: true, Offset: shake.Offset(t, cur.strength, cur.layer, cur.facing, cfg.Tuning.Scale, cfg.Calm, cfg.Reduced), Index: 0}
}

// tickFx refreshes the stored ambience and reports whether a cell renderer must repaint: the ambience changed, or
// the cell shake moved to another step (or ended).
func (c *Client) tickFx(now time.Time) bool {
	changed := false
	if look := c.ambientAt(now); !sameLook(look, c.fx.shownLook) {
		changed = true
		c.fx.shownLook = look
	} else {
		c.fx.shownLook = look
	}
	if c.fx.shk != nil && c.fx.shk.Class == "cell" && c.fx.cur != nil {
		st := c.shakeAt(now)
		if st.Index != c.fx.lastStep {
			c.fx.lastStep = st.Index
			changed = true
		}
		if !st.Active {
			c.fx.cur = nil
		}
	}
	return changed
}

// Aboard says whether the player is aboard a real ship (see UI.Aboard).
func (c *Client) Aboard() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.v2 {
		return c.m2.HasOwner("ship")
	}
	return c.m.Aboard()
}
