package session

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/ambient"
	"github.com/itsnotyoutoday/cmcp/sdks/go/data"
	"github.com/itsnotyoutoday/cmcp/sdks/go/defs"
	"github.com/itsnotyoutoday/cmcp/sdks/go/fetch"
	"github.com/itsnotyoutoday/cmcp/sdks/go/frame"
	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
	"github.com/itsnotyoutoday/cmcp/sdks/go/notice"
	"github.com/itsnotyoutoday/cmcp/sdks/go/pulse"
)

// This file is the protocol 2 half of Client (spec chapter 20). A Client speaks v2 when Config.Protos is [2] (or the negotiated version
// is 2); [1] keeps the v1 behaviour byte for byte. In v2 the model is ModelV2, UI carries the scope table, the definition and the active
// context's type, layout and data, and there is no Cobra.Console.

// DefaultCmcpWait is how long a v2 client waits for Cobra.Server before it tells the player the game does not speak CMCP 2 (spec 20.2.2).
const DefaultCmcpWait = 3 * time.Second

// MaxDefParts bounds an inline definition.
const MaxDefParts = 64

// Notice texts of the negotiation outcomes (spec 20.2.2, 20.3.4), shared by gtf and SquatClient.
const (
	NoticeV1OnlyText     = "This game speaks CMCP 1 only: text mode"
	NoticeNewerClientTxt = "This game needs a newer client: text mode"
	NoticeBadDefText     = "The game's CMCP definition was refused: text mode"
)

// Extra note kinds of v2 (the values continue NoteKind).
const (
	// NoteDefFetch: the server answered Cobra.Defs.Get with a Ref; Note.Blob says what to fetch. The embedding app fetches it
	// (fetch.Fetcher, no consent prompt) and calls DefinitionAvailable with the bytes, or DefinitionFailed.
	NoteDefFetch NoteKind = iota + 100
	// NoteDefApplied: a definition was verified and applied (Note.Def), the app may cache Note.DefBytes (kind fetch.KindDef).
	NoteDefApplied
	// NoteDefRejected: a definition was refused (Note.Text = hash|json|format|fetch|server); the client is a text client.
	NoteDefRejected
	// NoteScope: a scope's owner changed (Note.Text = scope).
	NoteScope
)

type defInline struct {
	ref   msg.DefsData
	parts map[int][]byte
	got   int
}

func (c *Client) speaksV2() bool {
	for _, p := range c.cfg.protos() {
		if p == 2 {
			return true
		}
	}
	return false
}

func (c *Client) speaksV1() bool {
	for _, p := range c.cfg.protos() {
		if p == 1 {
			return true
		}
	}
	return false
}

// v2Only is a client that never announces Cobra 1.
func (c *Client) v2Only() bool { return c.speaksV2() && !c.speaksV1() }

// gate is the Core.Supports.Set list: "Cobra 2" for a v2 client, "Cobra 1" for a v1 client (spec 20.2.1).
func (c *Client) gate() []string {
	ps := append([]int(nil), c.cfg.protos()...)
	sort.Sort(sort.Reverse(sort.IntSlice(ps)))
	var out []string
	for _, p := range ps {
		out = append(out, msg.Gate(p))
	}
	return out
}

func (c *Client) cmcpWait() time.Duration {
	if c.cfg.CmcpWait > 0 {
		return c.cfg.CmcpWait
	}
	return DefaultCmcpWait
}

func (c *Client) warn(now time.Time, id, text string) {
	c.notices.Post(now, notice.Notice{ID: id, Kind: notice.Warning, Text: text, TTL: 12 * time.Second})
}

// tickWait posts the visible notice for a silent server once cmcp_wait passed (spec 20.2.2). A late Cobra.Server is still honoured.
func (c *Client) tickWait(now time.Time) {
	if !c.v2Only() || c.state != StateDeclared || c.waitNoticed || c.declaredAt.IsZero() {
		return
	}
	if now.Sub(c.declaredAt) >= c.cmcpWait() {
		c.waitNoticed = true
		c.warn(now, "cmcp-version", NoticeV1OnlyText)
		c.note(Note{Kind: NoteLog, Text: "no Cobra.Server after cmcp_wait: staying a text client"})
		c.dirty()
	}
}

// ---- definition: ask, fetch, verify, apply, acknowledge (spec 20.3.1) ---------------------------------------------------------

// HoldDefinition tells the client about a definition the app has cached (bytes verified by the app's cache): it is listed in Cobra.Hello.defs
// and applied without a transfer when the server announces it. Call it before the connection starts or at any time; a bad document is refused.
func (c *Client) HoldDefinition(raw []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	doc, err := defs.Parse(raw, "")
	if err != nil {
		return err
	}
	c.m2.cached[doc.SHA256] = doc
	c.dirty()
	return nil
}

// SetDefCache replaces the list of cached definitions announced in Hello.defs (at most 16) when the app keeps only identities.
// An announced hash listed here but not loaded through HoldDefinition is acknowledged but needs DefinitionAvailable.
func (c *Client) SetDefCache(now time.Time, entries []msg.DefIdent) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.defCache = append([]msg.DefIdent(nil), entries...)
	if c.state == StateReady || c.state == StateHelloSent {
		c.send(msg.PkgHello, c.hello())
	}
	c.dirty()
}

func (c *Client) heldDefs() []msg.DefIdent {
	var out []msg.DefIdent
	seen := map[string]bool{}
	for _, d := range c.m2.cached {
		out = append(out, msg.DefIdent{ID: d.ID, Version: d.Version, SHA256: d.SHA256})
		seen[d.SHA256] = true
	}
	for _, d := range c.defCache {
		if !seen[d.SHA256] {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SHA256 < out[j].SHA256 })
	if len(out) > 16 {
		out = out[len(out)-16:]
	}
	return out
}

// onDefRef reacts to an announced definition (Server.def, Welcome.def, Cobra.Defs).
func (c *Client) onDefRef(now time.Time, ref msg.DefRef) {
	if c.m2.def != nil && c.m2.def.SHA256 == ref.SHA256 {
		return
	}
	c.defWant = &ref
	if doc := c.m2.cached[ref.SHA256]; doc != nil {
		// held: apply without a transfer; the server already knows (Hello.defs) unless this is a live change
		acts := c.m2.ApplyDefinition(doc)
		c.afterDefs(now, acts, doc, nil, !c.helloListed(ref.SHA256))
		return
	}
	if c.defAsked[ref.SHA256] {
		return
	}
	c.defAsked[ref.SHA256] = true
	c.send(msg.PkgDefsGet, msg.DefsGet(ref.Ident()))
	c.dirty()
}

func (c *Client) helloListed(sha string) bool {
	for _, d := range c.helloDefs {
		if d.SHA256 == sha {
			return true
		}
	}
	return false
}

// DefinitionAvailable hands the client the definition bytes it asked for (fetched from a Cobra.Defs.Ref url, or read from the app's cache).
// The bytes are verified against the announced sha256, parsed, applied and acknowledged with Cobra.Defs.Have. On a hash mismatch, bad
// JSON or a too-new format the client becomes a text client with a notice and an error is returned; the connection stays.
func (c *Client) DefinitionAvailable(now time.Time, raw []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastNow = now
	sha := defs.Hash(raw)
	want := sha
	if c.defWant != nil {
		want = c.defWant.SHA256
	}
	return c.applyDefBytes(now, raw, want)
}

// DefinitionFailed reports that the definition could not be fetched (network, origin refused, size): the client stays a text client.
func (c *Client) DefinitionFailed(now time.Time, reason string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastNow = now
	c.m2.textClient, c.m2.textWhy = true, "fetch"
	c.warn(now, "cmcp-defs", NoticeBadDefText+" ("+reason+")")
	c.note(Note{Kind: NoteDefRejected, Text: "fetch"})
	c.dirty()
}

func (c *Client) applyDefBytes(now time.Time, raw []byte, wantSHA string) error {
	acts, err := c.m2.OnDefs(raw, wantSHA)
	if err != nil {
		e, _ := defs.IsError(err)
		why := defs.ReasonJSON
		if e != nil {
			why = e.Reason
		}
		txt := NoticeBadDefText
		if why == defs.ReasonFormat {
			txt = NoticeNewerClientTxt
		}
		c.warn(now, "cmcp-defs", txt)
		c.note(Note{Kind: NoteDefRejected, Text: why})
		c.logf("cmcp: definition refused: %v", err)
		c.dirty()
		return err
	}
	c.afterDefs(now, acts, c.m2.def, raw, true)
	return nil
}

func (c *Client) afterDefs(now time.Time, acts []string, doc *defs.Doc, raw []byte, sendHave bool) {
	c.defAsked[doc.SHA256] = true
	c.defWant = nil
	c.applyActions2(now, acts)
	if sendHave {
		c.send(msg.PkgDefsHave, msg.DefsHave{ID: doc.ID, Version: doc.Version, SHA256: doc.SHA256})
	}
	ref := msg.DefRef{ID: doc.ID, Version: doc.Version, SHA256: doc.SHA256, Size: doc.Size}
	c.note(Note{Kind: NoteDefApplied, Def: &ref, DefBytes: raw})
	c.refreshWanted()
	c.note(Note{Kind: NoteConsole})
	c.dirty()
}

func (c *Client) onDefsRef(now time.Time, r *msg.DefsRef) {
	if c.defWant == nil || c.defWant.SHA256 != r.SHA256 {
		return
	}
	var assets *msg.Assets
	if c.welcome != nil {
		assets = c.welcome.Assets
	}
	b, err := fetch.DefinitionBlob(assets, *r)
	if err != nil {
		c.logf("cmcp: %v", err)
		c.warn(now, "cmcp-defs", NoticeBadDefText+" (url not on an announced route)")
		c.m2.textClient, c.m2.textWhy = true, "fetch"
		c.note(Note{Kind: NoteDefRejected, Text: "fetch"})
		c.dirty()
		return
	}
	c.note(Note{Kind: NoteDefFetch, Blob: &b})
	c.dirty()
}

func (c *Client) onDefsData(now time.Time, d *msg.DefsData) {
	if c.defWant == nil || c.defWant.SHA256 != d.SHA256 || d.Parts > MaxDefParts {
		return
	}
	in := c.defInl
	if in == nil || in.ref.SHA256 != d.SHA256 || in.ref.Parts != d.Parts {
		in = &defInline{ref: *d, parts: map[int][]byte{}}
		c.defInl = in
	}
	if _, dup := in.parts[d.Part]; dup {
		return
	}
	b, err := base64.StdEncoding.DecodeString(d.Data)
	if err != nil {
		c.defInl = nil
		c.DefinitionFailedLocked(now, "bad base64")
		return
	}
	in.parts[d.Part] = b
	in.got += len(b)
	if in.got > defs.MaxSize {
		c.defInl = nil
		c.DefinitionFailedLocked(now, "too large")
		return
	}
	if len(in.parts) < d.Parts {
		return
	}
	var all []byte
	for i := 1; i <= d.Parts; i++ {
		p, ok := in.parts[i]
		if !ok {
			c.defInl = nil
			c.DefinitionFailedLocked(now, "missing part")
			return
		}
		all = append(all, p...)
	}
	c.defInl = nil
	_ = c.applyDefBytes(now, all, d.SHA256)
}

// DefinitionFailedLocked is DefinitionFailed for callers that hold c.mu.
func (c *Client) DefinitionFailedLocked(now time.Time, reason string) {
	c.m2.textClient, c.m2.textWhy = true, "fetch"
	c.warn(now, "cmcp-defs", NoticeBadDefText+" ("+reason+")")
	c.note(Note{Kind: NoteDefRejected, Text: "fetch"})
	c.dirty()
}

func (c *Client) onDefsFail(now time.Time, f *msg.DefsFail) {
	c.DefinitionFailedLocked(now, "server: "+f.Err)
}

func (c *Client) onDefsAnnounce(now time.Time, a *msg.DefsAnnounce) {
	c.onDefRef(now, a.Def)
}

// ---- v2 dispatch -----------------------------------------------------------------------------------------------------------------

func (c *Client) dataPred() func(string) bool {
	return func(p string) bool { return c.m2.def != nil && c.m2.def.HasPackage(p) }
}

func (c *Client) isCMCP2(pkg string) bool {
	return strings.HasPrefix(pkg, "Cobra.") || strings.HasPrefix(pkg, "Sound.") || pkg == msg.PkgScanReport || c.dataPred()(pkg)
}

func (c *Client) syncSurfaces() {
	var sf []string
	if c.cfg.Render != nil {
		sf = c.cfg.Render.Surfaces
	}
	if c.cfg.Surfaces != nil {
		sf = c.cfg.Surfaces
	}
	c.m2.SetSurfaces(sf, c.cfg.Remembered)
}

func (c *Client) onReady2(now time.Time, pkg string, v any) {
	c.syncSurfaces()
	switch m := v.(type) {
	case *msg.Scope:
		acts := c.m2.OnScope(m)
		c.applyActions2(now, acts)
		if len(acts) > 0 && !strings.HasPrefix(acts[0], "ignore_") {
			c.note(Note{Kind: NoteScope, Text: m.Scope})
			c.wantOwnerPack(m)
		}
		c.finish2()
	case *msg.ContextV2:
		before := c.m2.ActiveLayout()
		acts := c.m2.OnContext(m, now)
		c.applyActions2(now, acts)
		_ = before
		c.finish2()
	case *msg.Layout:
		c.applyActions2(now, c.m2.OnLayout(m))
		c.finish2()
	case *msg.DataV2:
		c.onData2(now, pkg, m)
	case *msg.DefsRef:
		c.onDefsRef(now, m)
	case *msg.DefsData:
		c.onDefsData(now, m)
	case *msg.DefsFail:
		c.onDefsFail(now, m)
	case *msg.DefsAnnounce:
		c.onDefsAnnounce(now, m)
	case *msg.Subscribed:
		c.m2.SetGranted(m.Subs)
		c.applyActions2(now, nil)
		c.note(Note{Kind: NoteConsole})
		c.dirty()
	default:
		c.onReadyShared(now, pkg, v)
	}
}

func (c *Client) finish2() {
	c.refreshWanted()
	c.note(Note{Kind: NoteConsole})
	c.dirty()
}

func (c *Client) wantOwnerPack(m *msg.Scope) {
	if m.Owner == nil {
		return
	}
	for _, p := range m.Owner.Packs {
		if m.Owner.Pack != nil && p.SHA256 == m.Owner.Pack.SHA256 {
			c.maybeWant(p)
		}
	}
}

// scopeAmbient: the scope whose always packages carry the alert (the ship scope of a space game).
func (c *Client) scopeHasAlert(scope string) bool {
	return c.m2.def != nil && len(c.m2.def.AlwaysPackages(scope)) > 0
}

// applyActions2 turns model actions into client-side effects: a reset of a status-bearing scope clears what was tied to its old owner.
func (c *Client) applyActions2(now time.Time, acts []string) {
	for _, a := range acts {
		switch {
		case strings.HasPrefix(a, ActResetScope):
			sc := strings.TrimPrefix(a, ActResetScope)
			c.generation++
			if c.scopeHasAlert(sc) {
				c.events, c.alert, c.scans = nil, "", nil
				c.alertSince, c.fx.cur, c.fx.shownLook, c.shownPulse = time.Time{}, nil, ambient.Look{}, pulse.Steady
				for id, p := range c.pend {
					c.note(Note{Kind: NoteReply, Result: &CmdResult{ID: id, Cmd: p.cmd, Err: "stale"}})
					delete(c.pend, id)
				}
				c.wanted = map[string]bool{}
				if c.audioOn() {
					c.out.Sounds = append(c.out.Sounds, SoundRequest{Kind: SoundStopAll, FadeMS: 300})
				}
			}
			c.note(Note{Kind: NoteReset, Text: sc})
		case strings.HasPrefix(a, ActDefsMajorReset):
			c.generation++
			c.note(Note{Kind: NoteReset})
		}
	}
	for _, p := range c.m2.TakeDropped() {
		c.note(Note{Kind: NoteData, Pkg: p})
	}
}

func (c *Client) onData2(now time.Time, pkg string, m *msg.DataV2) {
	acts, rs := c.m2.OnData(pkg, m, now)
	for _, a := range acts {
		if a == ActApplyFull || a == ActApplyDelta {
			c.note(Note{Kind: NoteData, Pkg: pkg})
			if sc := c.m2.def.ScopeOfPackage(pkg); c.scopeHasAlert(sc) {
				if al := alertOf(c.m2.Store().Doc(pkg)); al != "" && al != c.alert {
					c.alert, c.alertSince = al, now
				}
			}
			c.dirty()
		}
	}
	if rs != nil {
		c.send(msg.PkgResync, *rs)
	}
}

// ---- UI --------------------------------------------------------------------------------------------------------------------------

// ScopeView is one scope of the definition with its current owner (nil: nobody).
type ScopeView struct {
	Name  string
	Title string
	Owner *msg.ScopeOwner
}

// StackEntryV2 is one context of the v2 stack as the UI sees it.
type StackEntryV2 struct {
	msg.ContextEntryV2
	Priority int       // effective priority
	Expires  time.Time // zero: no ttl
	Active   bool      // the top entry: it alone decides the layout and the offered commands
	// EffectiveLayout is the layout in force: Cobra.Layout override, else the context's, else the type's default.
	EffectiveLayout string
	Ambient         bool // the type (or the context) opts into alert/ambience/shake
	Surface         string
	arrival         int64
}

func (c *Client) layoutRef(a *ctxItem2) string {
	if c.m2.local != "" {
		return c.m2.local
	}
	if l := c.m2.over[a.e.Key]; l != "" {
		return l
	}
	return a.layout
}

func (c *Client) surfaceFor(it *ctxItem2) string {
	var surfaces []string
	if c.cfg.Render != nil {
		surfaces = c.cfg.Render.Surfaces
	}
	if len(c.cfg.Surfaces) > 0 {
		surfaces = c.cfg.Surfaces
	}
	return ChooseSurface(it.typ.Presentation, surfaces, c.remembered(it.e.Type))
}

// buildUI2 fills the v2 fields of a UI snapshot. Caller holds c.mu.
func (c *Client) buildUI2(u *UI) {
	c.syncSurfaces()
	m := c.m2
	u.V2 = true
	u.TextClient, u.TextReason = m.textClient, m.textWhy
	if m.def != nil {
		u.Definition = m.def
		u.Def = &msg.DefRef{ID: m.def.ID, Version: m.def.Version, SHA256: m.def.SHA256, Size: m.def.Size}
		u.Scopes = map[string]ScopeView{}
		for n, s := range m.def.Scopes {
			u.Scopes[n] = ScopeView{Name: n, Title: s.Title, Owner: m.Owner(n)}
		}
	}
	act := m.active()
	var items []*ctxItem2
	items = append(items, m.stack...)
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].prio != items[j].prio {
			return items[i].prio < items[j].prio
		}
		if items[i].e.Ctx != items[j].e.Ctx {
			return items[i].e.Ctx < items[j].e.Ctx
		}
		return items[i].arrival < items[j].arrival
	})
	for _, it := range items {
		amb := it.typ.AmbientOn()
		if it.e.Ambient != nil {
			amb = *it.e.Ambient
		}
		u.Stack2 = append(u.Stack2, StackEntryV2{ContextEntryV2: it.e, Priority: it.prio, Expires: it.deadline, Active: it == act,
			EffectiveLayout: c.layoutRef(it), Ambient: amb, Surface: c.surfaceFor(it), arrival: it.arrival})
	}
	u.Ambience = m.AmbientActive()
	u.CtxLevel, u.EffectiveLevel = 3, EffectiveLevel(0, c.cfg.LevelCap)
	u.Surfaces = ChooseSurfaces(c.m2.surfaces)
	u.Panes = map[string][]PaneView{}
	for _, it := range m.stack {
		sf := m.surfaceOf(it)
		if sf == SurfaceScreen {
			continue
		}
		pv := PaneView{Surface: sf, Key: it.e.Key, Ctx: it.e.Ctx, Type: it.e.Type, Scope: it.scope, ID: it.e.ID, Name: it.e.Name,
			Title: it.e.Title, Layout: c.layoutRef(it), Priority: it.prio, Readonly: it.e.Readonly, Commands: append([]string(nil), it.e.Commands...),
			Level: EffectiveLevel(it.e.Level, 0), Layouts: allowedLayouts(it), Dock: it.typ.Dock, Resizable: it.typ.Resizable, Size: it.typ.Size, OmitTextport: true, arrival: it.arrival}
		if pv.Title == "" {
			pv.Title = it.typ.Title
		}
		if pv.Title == "" {
			pv.Title = it.e.Name
		}
		if len(it.e.Data) > 0 {
			if v, err := data.Decode(it.e.Data); err == nil {
				pv.Data, _ = v.(map[string]any)
			}
		}
		u.Panes[sf] = append(u.Panes[sf], pv)
	}
	if act != nil {
		lay := c.layoutRef(act)
		u.CtxType, u.CtxScope, u.CtxLayout = act.e.Type, act.scope, lay
		u.CtxLevel = EffectiveLevel(act.e.Level, 0)
		u.EffectiveLevel = EffectiveLevel(act.e.Level, c.cfg.LevelCap)
		u.CtxKey, u.CtxID = act.e.Key, act.e.ID
		u.CtxAmbient = act.typ.AmbientOn()
		if act.e.Ambient != nil {
			u.CtxAmbient = *act.e.Ambient
		}
		u.CtxSurface = c.surfaceFor(act)
		if len(act.e.Data) > 0 {
			if v, err := data.Decode(act.e.Data); err == nil {
				if mp, ok := v.(map[string]any); ok {
					u.CtxData = mp
				}
			}
		}
		if strings.HasPrefix(lay, "by:") {
			// spec 20.3: by:id = the context's id; by:console / by:room = the part of the key after the colon (the id when the key has none)
			u.LayoutBy = strings.TrimPrefix(lay, "by:")
			u.LayoutByValue = act.e.ID
			if u.LayoutBy != "id" {
				if i := strings.IndexByte(act.e.Key, ':'); i >= 0 {
					u.LayoutByValue = act.e.Key[i+1:]
				}
			}
			u.LayoutFallback = "std." + u.LayoutByValue
		}
		ref := ScreenRef{ID: lay, Resolved: lay}
		if i := strings.IndexByte(lay, '/'); i > 0 {
			ref.PackID = lay[:i]
			if !c.avail[ref.PackID] {
				ref.Fallback = true
				ref.Resolved = act.typ.Fallback
				if ref.Resolved == "" {
					ref.Resolved = "std.frame"
				}
			}
		}
		u.Screen = ref
		u.Title, u.ConsoleTheme = act.e.Title, act.e.Theme
		u.Readonly = act.e.Readonly
		if u.Title == "" {
			u.Title = act.e.Name
		}
		if !u.Readonly && c.catalogComplete {
			if act.e.Commands != nil {
				u.Commands = append([]string(nil), act.e.Commands...)
			} else {
				u.Commands = append([]string(nil), c.catalogOrder...)
			}
		}
		u.Layouts = allowedLayouts(act)
	}
	if o := m.Owner("ship"); o != nil {
		u.ShipTheme = o.Theme
	}
	u.Docs = m.Store().Docs()
	for _, p := range m.Store().Packages() {
		if info, ok := m.Store().Info(p); ok && info.HaveLast {
			u.Seqs[p] = info.Last
		}
	}
	u.LocalScreen, u.Pinned = m.local, m.pinned
	u.DefLayouts = c.defLayouts()
	u.Subs = c.subs2()
	u.aboard = m.HasOwner("ship")
	u.Ambient = c.fx.shownLook
	u.Screens = c.screenOptions2(u.Screen.ID)
}

func (c *Client) subs2() []Sub {
	var out []Sub
	seen := map[string]bool{}
	for _, it := range c.m2.stack {
		for _, sp := range it.e.Subscribe {
			if !seen[sp.Pkg] {
				out = append(out, Sub{Pkg: sp.Pkg, RateMS: sp.RateMS, Source: "context", OK: true})
				seen[sp.Pkg] = true
			}
		}
	}
	var ex []string
	for p := range c.m2.explicit {
		ex = append(ex, p)
	}
	sort.Strings(ex)
	for _, p := range ex {
		if !seen[p] {
			s := c.m2.explicit[p]
			sub := Sub{Pkg: p, RateMS: s.RateMS, Source: "client", OK: true}
			if g, ok := c.m2.granted[p]; ok {
				sub.OK, sub.Err = g.OK, g.Err
			}
			out = append(out, sub)
			seen[p] = true
		}
	}
	if c.m2.def != nil {
		for _, p := range sortedKeys(c.m2.def.Packages) {
			if spec := c.m2.def.Packages[p]; spec.Always && c.m2.HasOwner(spec.Scope) && !seen[p] {
				out = append(out, Sub{Pkg: p, Source: "always", OK: true})
			}
		}
	}
	return out
}

// screenOptions2 is the screen menu of a v2 context: the layouts its type allows (20.5), the context's own layout first.
func (c *Client) screenOptions2(shown string) []ScreenOption {
	a := c.m2.active()
	if a == nil {
		return nil
	}
	seen := map[string]bool{}
	var out []ScreenOption
	add := func(id string) {
		if id == "" || seen[id] || strings.HasPrefix(id, "by:") {
			return
		}
		seen[id] = true
		title := id
		needs := []string(nil)
		if c.cfg.ScreenCatalog != nil {
			for _, i := range c.cfg.ScreenCatalog() {
				if i.ID == id {
					if i.Title != "" {
						title = i.Title
					}
					needs = i.Needs
				}
			}
		}
		out = append(out, ScreenOption{ID: id, Title: title, Needs: needs, State: StateViewable, Available: true, Active: id == shown})
	}
	for _, l := range allowedLayouts(a) {
		add(l)
	}
	return out
}

// CtxLocal2 builds the $ctx local of a v2 UI (see UI.CtxLocal).
func (u *UI) ctxLocal2() map[string]any {
	for i := len(u.Stack2) - 1; i >= 0; i-- {
		if !u.Stack2[i].Active {
			continue
		}
		e := u.Stack2[i]
		m := map[string]any{"key": e.Key, "type": e.Type, "scope": e.Scope, "id": e.ID, "layout": e.EffectiveLayout}
		if e.Name != "" {
			m["name"] = e.Name
		}
		if e.Title != "" {
			m["title"] = e.Title
		}
		if u.CtxData != nil {
			m["data"] = u.CtxData
		} else {
			m["data"] = map[string]any{}
		}
		return m
	}
	return nil
}

// ---- commands, close, subscriptions ----------------------------------------------------------------------------------------------

func (c *Client) command2Gate(spec msg.CommandSpec, name string) error {
	if !c.catalogComplete {
		return ErrNotAllowed
	}
	if c.m2.CanSend(name) {
		return nil
	}
	if len(spec.Consoles) > 0 && !c.m2.HasOwner("ship") {
		return ErrNotAboard
	}
	return ErrNotAllowed
}

func (c *Client) epoch2() int {
	if sc := c.m2.ActiveScope(); sc != "" {
		if o := c.m2.owners[sc]; o != nil {
			return o.EpochOrOne()
		}
	}
	return 0
}

func (c *Client) store() *data.Store {
	if c.v2 {
		return c.m2.Store()
	}
	return c.m.Store()
}

func (c *Client) refs() map[string]int {
	if c.v2 {
		return c.m2.Refcounts()
	}
	return c.m.Refcounts()
}

// ambientOn replaces v1's Aboard test for the alert hue, pulse, ambience and shake.
func (c *Client) ambientOn() bool {
	if c.v2 {
		return c.m2.AmbientActive()
	}
	return c.m.Aboard()
}

func (c *Client) closeContext2(now time.Time, reason string) (uint32, error) {
	e := c.m2.ActiveEntry()
	if e == nil {
		return 0, ErrNoActiveContext
	}
	return c.closeEntry2(now, e.Key, e.Ctx, e.Type, reason)
}

// refreshWanted2 announces the layout packs needed now: the active layout's pack, the scope owner's own pack, and (PrefetchAll) every pack.
func (c *Client) refreshWanted2() {
	if c.welcome == nil {
		return
	}
	if c.cfg.PrefetchAll {
		for i := range c.welcome.Packs {
			if c.welcome.Packs[i].Kind != "theme" {
				c.maybeWant(c.welcome.Packs[i])
			}
		}
		for _, p := range c.defLayouts() {
			if !c.inWelcome(p.ID) {
				c.maybeWant(p)
			}
		}
		return
	}
	need := map[string]bool{}
	if a := c.m2.active(); a != nil {
		if i := strings.IndexByte(c.layoutRef(a), '/'); i > 0 {
			need[c.layoutRef(a)[:i]] = true
		}
	}
	for _, p := range c.welcome.Packs {
		if p.Kind == "theme" {
			continue
		}
		if need[p.ID] && p.Kind != "sounds" || (c.audioOn() && p.Kind == "sounds") {
			c.maybeWant(p)
		}
	}
	for _, p := range c.defLayouts() {
		if need[p.ID] && !c.inWelcome(p.ID) {
			c.maybeWant(p)
		}
	}
}

func (c *Client) inWelcome(id string) bool {
	for _, p := range c.welcome.Packs {
		if p.ID == id {
			return true
		}
	}
	return false
}

// ErrNoDefinition is returned by v2 user actions before the definition is applied.
var ErrNoDefinition = errors.New("session: no definition applied (text client)")

func (c *Client) defJSON() string {
	b, _ := json.Marshal(c.m2.def)
	return string(b)
}

var _ = fmt.Sprint
var _ = frame.ClampMax

func (c *Client) remembered(typ string) string {
	if c.cfg.Remembered != nil {
		return c.cfg.Remembered(typ)
	}
	return ""
}

// showScreen2 switches the local view to a layout the active type allows (the screen menu, spec 20.5); the game's own layout clears it.
// Caller holds c.mu.
func (c *Client) showScreen2(id string) error {
	a := c.m2.active()
	if a == nil {
		return ErrNoSuchScreen
	}
	found := false
	for _, o := range c.screenOptions2("") {
		if o.ID == id {
			found = true
		}
	}
	if !found {
		return ErrNoSuchScreen
	}
	if id == a.layout && c.m2.over[a.e.Key] == "" {
		c.m2.local = ""
	} else {
		c.m2.local = id
	}
	c.note(Note{Kind: NoteConsole, Text: "screen:" + id})
	c.dirty()
	return nil
}

// DefinitionLayouts returns the layout packs the applied definition lists, as pack references (id, version, sha256; kind "layout"; no size
// or url: the definition does not carry them). Fetch them from the announced assets origin and routes like Welcome.packs entries:
// fetch.BlobFor accepts a reference with no size (hash verified, at most the layout limit). Empty before a definition is applied.
func (c *Client) DefinitionLayouts() []msg.PackRef {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.defLayouts()
}

func (c *Client) defLayouts() []msg.PackRef {
	if c.m2.def == nil {
		return nil
	}
	var out []msg.PackRef
	for _, l := range c.m2.def.Layouts {
		out = append(out, msg.PackRef{ID: l.ID, Kind: "layout", Version: l.Version, SHA256: l.SHA256})
	}
	return out
}

// PaneView is a context the game asked to present on a surface other than the main screen (panel, dock, float), exposed in addition to the
// active context (spec 20.14.1a). The core reports what the game asked for; Dock, Size, Resizable and Title are hints a client may ignore.
type PaneView struct {
	Surface  string // the surface chosen for this client
	Key      string
	Ctx      int64
	Type     string
	Scope    string
	ID, Name string
	Title    string   // the context's title, else the type's, else the name
	Level    int      // the most a client may draw for this pane (1..3)
	Layouts  []string // the layouts the player may switch this pane to (see allowed layouts)
	Layout   string   // effective layout (Cobra.Layout override, else the context's, else the type's default)
	Data     map[string]any
	Priority int
	Readonly bool
	Commands []string
	// Hints from the type's presentation (20.14.1).
	Dock      string
	Resizable bool
	Size      map[string]any
	// OmitTextport: a layout presented off the main screen must not draw a second main text pane; skip its `textport` nodes (the pack is not edited).
	OmitTextport bool
	arrival      int64
}

// ChooseSurfaces returns the surfaces a client supports with `screen` always included (nil announces screen only).
func ChooseSurfaces(s []string) []string {
	out := []string{SurfaceScreen}
	for _, x := range s {
		if x != SurfaceScreen && x != SurfaceWindow {
			out = append(out, x)
		}
	}
	return out
}

// OmitTextport reports whether a layout shown on this surface must skip its textport nodes (everything but the main screen).
func OmitTextport(surface string) bool { return surface != SurfaceScreen }

// allowedLayouts are the layouts the player may switch a context to: the context's own `layouts` when it sent them, else its type's
// `layouts` from the definition, else just its own layout. The context's current layout is listed first when the list lacks it.
func allowedLayouts(it *ctxItem2) []string {
	src := it.e.Layouts
	if src == nil {
		src = it.typ.Layouts
	}
	if len(src) == 0 {
		if it.layout == "" || strings.HasPrefix(it.layout, "by:") {
			return nil
		}
		return []string{it.layout}
	}
	return append([]string(nil), src...)
}

// CloseContextKey sends Cobra.Context.Close for ANY context on the stack, whatever its surface (a pane's close button, spec 20.14.5), using
// the ctx serial the client holds for that key. Throttle, answer and notice handling are those of CloseContext; ErrNoSuchContext when the
// key is not on the stack. The game decides what closing means.
func (c *Client) CloseContextKey(now time.Time, key, reason string) (uint32, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.v2 {
		return 0, ErrNoSuchContext
	}
	_, it := c.m2.find(key)
	if it == nil {
		return 0, ErrNoSuchContext
	}
	return c.closeEntry2(now, it.e.Key, it.e.Ctx, it.e.Type, reason)
}

// ErrNoSuchContext: CloseContextKey named a key that is not on the stack.
var ErrNoSuchContext = errors.New("session: no such context on the stack")

func (c *Client) closeEntry2(now time.Time, key string, ctx int64, typ, reason string) (uint32, error) {
	id := c.nextID
	acts := c.closing.Request(now, id, key, ctx)
	if len(acts) == 1 && acts[0] == "rate_limited" {
		return 0, ErrCloseThrottled
	}
	c.nextID++
	if c.nextID == 0 {
		c.nextID = 1
	}
	if reason == "" {
		reason = CloseUser
	}
	c.send(msg.PkgContextClose, msg.ContextCloseV2{ID: id, Key: key, Ctx: ctx, Type: typ, Reason: reason})
	c.dirty()
	return id, nil
}
