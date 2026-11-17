package session

import (
	"encoding/json"
	"strings"

	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
)

// Player is what the server knows about the commanding player (spec 4.3).
type Player struct {
	Ready    bool     // CMCP is READY on this connection
	Epoch    int      // epoch of the player's ship
	Aboard   bool     // the player is aboard a ship (the zero Player of a server without ships is "aboard")
	AI       bool     // the ship is under AI control
	Held     []string // consoles and contexts held: "operations", "room:cargo", "away:alpha", "event:x", "dock:y"
	Readonly bool     // the held console is read-only because someone else took it
}

// Verdict is the outcome of validating a command: OK, or an error code with hints.
type Verdict struct {
	OK      bool
	Err     string
	Hint    string
	HintCmd string
}

func deny(code, hint, hintCmd string) Verdict {
	return Verdict{Err: code, Hint: hint, HintCmd: hintCmd}
}

// holds reports whether the player holds something the permission token allows (spec 4.2):
// a console id, `*` (any manned console), or a context `room:<id>`, `away:<id|*>`, `event:<id>`, `dock:<id>`.
func holds(token string, held []string) bool {
	for _, h := range held {
		switch {
		case token == "*":
			if !strings.Contains(h, ":") {
				return true
			}
		case token == h:
			return true
		case strings.HasSuffix(token, ":*") && strings.HasPrefix(h, strings.TrimSuffix(token, "*")):
			return true
		}
	}
	return false
}

// Authorize validates one Cobra.Cmd payload in the exact order of spec 4.3, steps 1 to 8:
// ready; well-formed; epoch; verb known; ship not on AI; the player holds a console or context
// that may use the verb (console_taken when it is read-only); permitted (flags and roles, nil
// allows); arguments valid. Rate limits (9) and execution (10) belong to the caller. A verb whose
// consoles list is empty ("anywhere": console.man, ship.board, ship.ai) needs no console and is not
// blocked by AI mode. The hint_cmd of a not_available answer is "man <console>" for the first plain
// console of the verb.
func Authorize(cat map[string]msg.CommandSpec, p Player, raw json.RawMessage, permitted func(cmd string) bool, known CIDSet) (Verdict, *msg.Cmd) {
	if !p.Ready { // 1
		return deny(msg.ErrNotReady, "", ""), nil
	}
	v, err := msg.Decode(msg.PkgCmd, raw) // 2
	if err != nil {
		return deny(msg.ErrBadRequest, "", ""), nil
	}
	c := v.(*msg.Cmd)
	if c.Epoch != 0 && c.Epoch != p.Epoch { // 3
		return deny(msg.ErrStaleShip, "", ""), c
	}
	spec, ok := cat[c.Cmd] // 4
	if !ok {
		return deny(msg.ErrUnknownCmd, "", ""), c
	}
	anywhere := len(spec.Consoles) == 0
	if !p.Aboard || (p.AI && !anywhere) { // 5
		hc := ""
		if p.AI {
			hc = "ai off"
		}
		return deny(msg.ErrShipOnAI, "", hc), c
	}
	if !anywhere { // 6
		allowed, any := false, false
		for _, tok := range spec.Consoles {
			if holds(tok, p.Held) {
				allowed = true
				if !strings.Contains(tok, ":") && tok != "*" {
					any = true
				}
			}
		}
		if allowed && p.Readonly {
			// a read-only console (someone else took it) does not let its holder act; rooms and away
			// teams are not consoles and are unaffected
			plain := false
			for _, h := range p.Held {
				if !strings.Contains(h, ":") {
					for _, tok := range spec.Consoles {
						if tok == h || tok == "*" {
							plain = true
						}
					}
				}
			}
			if plain {
				return deny(msg.ErrConsoleTaken, "", ""), c
			}
		}
		_ = any
		if !allowed {
			hc := ""
			for _, tok := range spec.Consoles {
				if !strings.Contains(tok, ":") && tok != "*" {
					hc = "man " + tok
					break
				}
			}
			return deny(msg.ErrNotAvailable, "That function is not available from this console.", hc), c
		}
	}
	if permitted != nil && !permitted(c.Cmd) { // 7
		return deny(msg.ErrNotPermitted, "", ""), c
	}
	if _, err := ValidateArgs(spec, c.Args, known); err != nil { // 8
		hint := ""
		if ae, ok := err.(*ArgError); ok {
			hint = ae.Arg
		}
		return deny(msg.ErrBadArgs, hint, ""), c
	}
	return Verdict{OK: true}, c
}
