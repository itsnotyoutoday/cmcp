package session

import "github.com/itsnotyoutoday/cmcp/sdks/go/msg"

// AlertLevels are the alert levels in cycle order (spec 6.15).
var AlertLevels = []string{"green", "yellow", "red"}

// AlertChoice is one entry of the chooser the alert control opens.
type AlertChoice struct {
	Level   string `json:"level"`
	Current bool   `json:"current"`
}

// AlertChoices is the chooser: GREEN / YELLOW / RED with the current level marked.
func AlertChoices(current string) []AlertChoice {
	out := make([]AlertChoice, len(AlertLevels))
	for i, l := range AlertLevels {
		out[i] = AlertChoice{Level: l, Current: l == current}
	}
	return out
}

// AlertNext is the level the key shortcut pre-selects: green > yellow > red > green (an unknown current
// level gives yellow). Enter confirms, Esc cancels.
func AlertNext(current string) string {
	for i, l := range AlertLevels {
		if l == current {
			return AlertLevels[(i+1)%len(AlertLevels)]
		}
	}
	return "yellow"
}

// AlertState is the alert control's state.
type AlertState struct {
	Enabled bool    `json:"enabled"`
	Hint    *string `json:"hint"` // "man tactical" or "ai off" when dim; nil otherwise
	Current string  `json:"current"`
}

// AlertControl computes the control's state (6.15): enabled when the manned console may send alert.set (the
// catalogue's consoles list), the ship is not on AI and the view is not read-only; otherwise it is shown dim
// with the hint (`man tactical`, or `ai off` on an AI ship).
func AlertControl(cat map[string]msg.CommandSpec, console, current string, ai, readonly bool) AlertState {
	st := AlertState{Current: current}
	if ai {
		h := "ai off"
		st.Hint = &h
		return st
	}
	if readonly {
		return st
	}
	state, hint := CommandState(cat, console, "alert.set")
	st.Enabled = state == "enabled"
	if hint != "" {
		st.Hint = &hint
	}
	return st
}

// AlertCommand is the command the control sends and the typed form it echoes ("alert red").
func AlertCommand(cat map[string]msg.CommandSpec, level string) (cmd string, args map[string]any, echo string) {
	spec := cat["alert.set"]
	return "alert.set", map[string]any{"level": level}, EchoText(spec, map[string]any{"level": level})
}
