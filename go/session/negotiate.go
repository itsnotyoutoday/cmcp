package session

import (
	"sort"
	"strconv"
	"strings"
)

// NegotiateOutcome is what one connection ends up with (spec 20.2.2).
type NegotiateOutcome string

// Outcomes of Negotiate.
const (
	OutcomeV1   NegotiateOutcome = "v1"
	OutcomeV2   NegotiateOutcome = "v2"
	OutcomeText NegotiateOutcome = "text"
)

// NoticeServerV1Only is the detail "notice" value for a v2 client that met a v1-only server.
const NoticeServerV1Only = "server_v1_only"

// Negotiate is the decision table of spec 20.2: clientSupports is the Core.Supports.Set list ("Cobra 2"), serverServes the versions the server
// speaks, answersPrefix says the server is an old v1 implementation that matches only the package prefix `Cobra`. The details use the
// vector vocabulary: serves, cmcp, server_sends, client_sends, notice, after, upgrade_line.
func Negotiate(clientSupports []string, serverServes []int, answersPrefix bool) (NegotiateOutcome, map[string]any) {
	set := map[int]bool{}
	for _, x := range clientSupports {
		parts := strings.SplitN(x, " ", 2)
		if parts[0] != "Cobra" {
			continue
		}
		n := 1
		if len(parts) == 2 {
			n, _ = strconv.Atoi(parts[1])
		}
		set[n] = true
	}
	if len(set) == 0 {
		return OutcomeText, map[string]any{"cmcp": "not offered"}
	}
	var asked []int
	for n := range set {
		asked = append(asked, n)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(asked)))
	serves := func(v int) bool {
		for _, s := range serverServes {
			if s == v {
				return true
			}
		}
		return false
	}
	for _, n := range asked {
		if serves(n) {
			return NegotiateOutcome("v" + strconv.Itoa(n)), map[string]any{"serves": n}
		}
	}
	if answersPrefix && serves(1) && !set[1] {
		return OutcomeText, map[string]any{"server_sends": "Cobra.Server", "client_sends": "Cobra.Bye:no_common_version", "notice": NoticeServerV1Only}
	}
	if len(serverServes) == 1 && serverServes[0] == 2 && len(asked) == 1 && asked[0] == 1 {
		return OutcomeText, map[string]any{"server_sends": nil, "upgrade_line": true}
	}
	return OutcomeText, map[string]any{"server_sends": nil, "notice": NoticeServerV1Only, "after": "cmcp_wait"}
}

// Surfaces of spec 20.14.1.
const (
	SurfaceScreen = "screen"
	SurfacePanel  = "panel"
	SurfaceDock   = "dock"
	SurfaceFloat  = "float"
	SurfaceWindow = "window" // reserved: never chosen
)

// ChooseSurface is the presentation chooser of spec 20.14: the remembered player choice wins when the client supports it; otherwise the
// first entry of the game's list (with `screen` appended) that the client supports; `window` is reserved and never chosen.
func ChooseSurface(prefs, supported []string, remembered string) string {
	sup := map[string]bool{SurfaceScreen: true}
	for _, s := range supported {
		sup[s] = true
	}
	if remembered != "" && sup[remembered] {
		return remembered
	}
	for _, p := range append(append([]string(nil), prefs...), SurfaceScreen) {
		if sup[p] && p != SurfaceWindow {
			return p
		}
	}
	return SurfaceScreen
}

// EffectiveLevel is spec 20.14.9: the server's level is the MOST a client may draw (1 text, 2 widgets, 3 full console look), the client or
// player may cap lower, and the effective level is the lower of the two. An absent (0) context level or cap counts as 3; values clamp to 1..3.
// The core says how far a client may go, never how it draws at a level.
func EffectiveLevel(contextLevel, clientCap int) int {
	clamp := func(n int) int {
		switch {
		case n == 0 || n > 3:
			return 3
		case n < 0:
			return 1
		}
		return n
	}
	a, b := clamp(contextLevel), clamp(clientCap)
	if b < a {
		return b
	}
	return a
}
