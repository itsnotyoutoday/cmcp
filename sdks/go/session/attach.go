package session

import (
	"sort"

	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
)

// AttachData is one package of a replay: the cached full document and its seq.
type AttachData struct {
	Seq int64 `json:"seq"`
	D   any   `json:"d"`
}

// Attach is the replay a late peer needs (the `cmcp.attach` message of spec 2.7.1): everything a
// squatter has cached for the game connection, synthesised from the Client's state without asking
// the game. After it the peer is in sync and receives live frames.
type Attach struct {
	Welcome *msg.Welcome          `json:"welcome"`
	Rev     int                   `json:"rev"`
	Ship    msg.ShipInfo          `json:"ship"`
	Stack   []msg.ContextEntry    `json:"stack"` // as in Cobra.Context op set, in push order
	Data    map[string]AttachData `json:"data"`
}

// Attach builds the replay for a peer that subscribes to the packages for which want returns true
// (nil: all cached packages). The Welcome carries the complete catalogue in one piece
// (commands_parts reset) because the peer's own `max` is not the game's. It returns nil before READY.
func (c *Client) Attach(want func(pkg string) bool) *Attach {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state != StateReady || c.welcome == nil {
		return nil
	}
	w := *c.welcome
	w.Commands = make([]msg.CommandSpec, 0, len(c.catalogOrder))
	for _, n := range c.catalogOrder {
		w.Commands = append(w.Commands, c.catalog[n])
	}
	w.CommandsParts = 0
	a := &Attach{Welcome: &w, Rev: c.m.rev, Ship: c.m.shipInfo, Data: map[string]AttachData{}}
	for _, it := range c.m.stack {
		a.Stack = append(a.Stack, it.e)
	}
	for _, p := range c.m.Store().Packages() {
		info, ok := c.m.Store().Info(p)
		if !ok || !info.HaveLast || (want != nil && !want(p)) {
			continue
		}
		a.Data[p] = AttachData{Seq: info.Last, D: info.Doc}
	}
	return a
}

// PeerCaps is the capability announcement of one squatter peer (`cmcp.caps`: the content of a
// Cobra.Hello without proto and client).
type PeerCaps struct {
	Peer    msg.Peer
	Render  *msg.Render
	Widgets map[string]int
	Themes  []string
	Audio   *msg.Audio
	Packs   *msg.HelloPacks
	Context bool
	Input   *msg.Input
}

// CombineCaps computes the upstream Hello of a squatter from its peers' capabilities (spec 2.7):
// widgets and audio are the union, render is present if any peer has a renderer (gpu beats cell),
// packs.cache is the union of at most 16 entries, and Peers lists every peer. The squatter itself
// implements the context stack, so Context is always true. base supplies proto, client and max.
func CombineCaps(base msg.Hello, peers []PeerCaps) msg.Hello {
	h := base
	h.Context = true
	h.Render, h.Widgets, h.Audio, h.Packs, h.Themes, h.Peers, h.Input = nil, nil, &msg.Audio{Play: false}, nil, nil, nil, nil
	themes := map[string]bool{}
	formats := map[string]bool{}
	pf := map[int]bool{}
	cache := map[string]msg.CacheEntry{}
	for _, p := range peers {
		h.Peers = append(h.Peers, p.Peer)
		if p.Input != nil {
			if h.Input == nil {
				h.Input = &msg.Input{Keyboard: true}
			}
			h.Input.Mouse = h.Input.Mouse || p.Input.Mouse
			h.Input.Gamepad = h.Input.Gamepad || p.Input.Gamepad
			h.Input.Touch = h.Input.Touch || p.Input.Touch
			h.Input.DragDrop = h.Input.DragDrop || p.Input.DragDrop
		}
		if p.Render != nil {
			if h.Render == nil || (p.Render.Kind == "gpu" && h.Render.Kind != "gpu") {
				r := *p.Render
				h.Render = &r
			}
		}
		for w, v := range p.Widgets {
			if h.Widgets == nil {
				h.Widgets = map[string]int{}
			}
			if v > h.Widgets[w] {
				h.Widgets[w] = v
			}
		}
		for _, t := range p.Themes {
			themes[t] = true
		}
		if p.Audio != nil {
			if p.Audio.Play {
				h.Audio.Play = true
			}
			h.Audio.Recipes = h.Audio.Recipes || p.Audio.Recipes
			for _, f := range p.Audio.Formats {
				formats[f] = true
			}
		}
		if p.Packs != nil {
			if h.Packs == nil {
				h.Packs = &msg.HelloPacks{}
			}
			h.Packs.Inline = h.Packs.Inline || p.Packs.Inline
			h.Packs.HTTPS = h.Packs.HTTPS || p.Packs.HTTPS
			for _, f := range p.Packs.Formats {
				pf[f] = true
			}
			for _, e := range p.Packs.Cache {
				cache[e.SHA256] = e
			}
		}
	}
	for t := range themes {
		h.Themes = append(h.Themes, t)
	}
	sort.Strings(h.Themes)
	for f := range formats {
		h.Audio.Formats = append(h.Audio.Formats, f)
	}
	sort.Strings(h.Audio.Formats)
	if h.Packs != nil {
		for f := range pf {
			h.Packs.Formats = append(h.Packs.Formats, f)
		}
		sort.Ints(h.Packs.Formats)
		var shas []string
		for s := range cache {
			shas = append(shas, s)
		}
		sort.Strings(shas)
		for _, s := range shas {
			if len(h.Packs.Cache) < 16 {
				h.Packs.Cache = append(h.Packs.Cache, cache[s])
			}
		}
	}
	return h
}
