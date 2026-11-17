package session

import (
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/pulse"
)

// PulseConfig is what the client needs to compute the red-alert pulse (spec 19.3, 6.17): the render class, the
// theme's alert_pulse tuning (theme.Pack.AlertPulse), the player's alert_pulse setting (theme|on|off), calm and
// reduced motion, and the effective recolour mode (theme.EffectiveRecolour).
type PulseConfig struct {
	Class   string // "cell" or "gpu"
	Tuning  pulse.Tuning
	Player  string
	Calm    bool
	Reduced bool
	Mode    string
}

// SetPulse sets (or replaces) the pulse configuration; call it when the theme, the settings or the motion
// preferences change. nil turns the pulse off.
func (c *Client) SetPulse(cfg *PulseConfig) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pulseCfg = cfg
	c.shownPulse = pulse.Steady
	c.dirty()
}

// Pulse is the pulse at now: the time since the current alert level started drives it, and it restarts at every
// level change (Space.Ship.Status.alert). A gpu client calls it per frame; use pulse.Colour with the level.
func (c *Client) Pulse(now time.Time) pulse.State {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.pulseAt(now)
}

func (c *Client) pulseAt(now time.Time) pulse.State {
	cfg := c.pulseCfg
	if cfg == nil || c.alertSince.IsZero() || !c.ambientOn() {
		return pulse.Steady
	}
	t := float64(now.Sub(c.alertSince) / time.Millisecond)
	return pulse.Compute(c.alert, t, cfg.Class, cfg.Tuning, cfg.Player, cfg.Calm, cfg.Reduced, cfg.Mode)
}

// tickPulse refreshes the stored pulse and reports whether it changed in a way a cell renderer must repaint (the
// phase or activity flipped). A gpu pulse changes every frame and is not tracked here.
func (c *Client) tickPulse(now time.Time) bool {
	if c.pulseCfg == nil {
		return false
	}
	st := c.pulseAt(now)
	changed := st.Active != c.shownPulse.Active || st.Phase != c.shownPulse.Phase
	if c.pulseCfg.Class != "cell" {
		changed = st.Active != c.shownPulse.Active
	}
	c.shownPulse = st
	return changed
}
