package pack

import "strings"

// NormKey normalises a class, empire or system name for lookups (spec 7.8): lower case, every run
// of characters outside a-z0-9 becomes one underscore, edge underscores dropped.
func NormKey(s string) string {
	var b strings.Builder
	pendingUnderscore := false
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if pendingUnderscore && b.Len() > 0 {
				b.WriteByte('_')
			}
			pendingUnderscore = false
			b.WriteRune(r)
		} else {
			pendingUnderscore = true
		}
	}
	return b.String()
}

// ArtKeyChain returns the keys tried, in order, for a contact's art in a scene's `contacts.art`
// map: <empire>.<class>, <class>, <empire>.default, <type>, default. Keys that need a missing
// part (no empire, no class, no type) are skipped.
func ArtKeyChain(empire, class, typ string) []string {
	e, c, t := NormKey(empire), NormKey(class), NormKey(typ)
	var out []string
	if e != "" && c != "" {
		out = append(out, e+"."+c)
	}
	if c != "" {
		out = append(out, c)
	}
	if e != "" {
		out = append(out, e+".default")
	}
	if t != "" {
		out = append(out, t)
	}
	return append(out, "default")
}

// LookupArt returns the sprite id for a contact: the first key of ArtKeyChain present in art,
// else fallback (the scene's `default`, "marker" when it draws a plain mark). art keys are
// normalised before comparison.
func LookupArt(art map[string]string, empire, class, typ, fallback string) string {
	norm := make(map[string]string, len(art))
	for k, v := range art {
		norm[normArtKey(k)] = v
	}
	for _, k := range ArtKeyChain(empire, class, typ) {
		if v, ok := norm[k]; ok {
			return v
		}
	}
	return fallback
}

// normArtKey normalises each dot-separated part of an art map key.
func normArtKey(k string) string {
	parts := strings.Split(k, ".")
	for i, p := range parts {
		parts[i] = NormKey(p)
	}
	return strings.Join(parts, ".")
}

// ZoneMatches reports whether a sprite zone id matches a Space.Damage.Stat system name: their
// normalised forms are equal ("port_nacelle" and "Port_Nacelle").
func ZoneMatches(zone, system string) bool { return NormKey(zone) == NormKey(system) }
