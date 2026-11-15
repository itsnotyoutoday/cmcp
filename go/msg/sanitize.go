package msg

import (
	"strings"
	"unicode"
)

// SanitizeText makes a server-supplied string safe to show (spec 10.3): control characters and
// ANSI escape sequences (CSI "ESC [ ... final", OSC "ESC ] ... BEL|ST", and other two-byte ESC
// sequences) are removed; ordinary text, spaces and tabs stay. It never interprets markup.
func SanitizeText(s string) string {
	if !needsSanitize(s) {
		return s
	}
	var b strings.Builder
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case r == 0x1b:
			if i+1 >= len(rs) {
				continue
			}
			switch rs[i+1] {
			case '[': // CSI: parameters 0x30-0x3F, intermediates 0x20-0x2F, final 0x40-0x7E
				i += 2
				for i < len(rs) && !(rs[i] >= 0x40 && rs[i] <= 0x7e) {
					i++
				}
			case ']', 'P', '^', '_', 'X': // OSC, DCS, PM, APC, SOS: until BEL or ST (ESC \)
				i += 2
				for i < len(rs) && rs[i] != 0x07 && !(rs[i] == 0x1b && i+1 < len(rs) && rs[i+1] == '\\') {
					i++
				}
				if i < len(rs) && rs[i] == 0x1b {
					i++
				}
			default:
				i++
			}
		case r == '\t':
			b.WriteRune(' ')
		case unicode.IsControl(r) || r == 0x2028 || r == 0x2029:
			// dropped (C0, DEL, C1, line separators)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func needsSanitize(s string) bool {
	for _, r := range s {
		if r < 0x20 || unicode.IsControl(r) || r == 0x2028 || r == 0x2029 {
			return true
		}
	}
	return false
}
