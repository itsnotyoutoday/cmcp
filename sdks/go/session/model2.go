package session

import (
	"sort"
	"strings"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/data"
	"github.com/itsnotyoutoday/cmcp/sdks/go/defs"
	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
)

// ModelV2 is the protocol 2 half of the client (spec 20.3 to 20.5): the definition, the scope table with its owners, the context stack
// of all scopes, the layout overrides and the data store. It is the Go form of ClientModelV2 in tools/cmcp_ref2.py; the vectors of
// conformance/v2 run against it directly. Client embeds one when it speaks protocol 2.
//
// One scope's owner change (Cobra.Scope) clears that scope's contexts, packages, subscriptions and local screen state atomically and never
// touches another scope. Not safe for concurrent use.
type ModelV2 struct {
	def        *defs.Doc
	cached     map[string]*defs.Doc // verified definitions by sha256
	textClient bool
	textWhy    string

	owners  map[string]*msg.ScopeOwner // declared scopes; nil value: nobody
	retired map[string]data.ScopeOwner
	stack   []*ctxItem2
	over    map[string]string // key -> layout set by Cobra.Layout
	rev     int
	arrival int64
	shown   string

	explicit   map[string]msg.SubSpec
	granted    map[string]msg.SubStatus
	local      string // the player's local screen choice (screen menu)
	pinned     bool
	screenHold map[string]bool
	screenSent map[string]bool
	dropped    []string // packages whose state was forgotten since TakeDropped
	reason     string

	surfaces   []string                    // what this client can present (Hello.render.surfaces); nil: screen only
	remembered func(ctxType string) string // the player's remembered surface per type (20.14.5)

	store *data.Store
}

type ctxItem2 struct {
	e        msg.ContextEntryV2
	scope    string
	typ      defs.ContextType
	layout   string // the entry's layout or the type's default
	prio     int
	arrival  int64
	deadline time.Time
}

// NewModelV2 returns an empty model with no definition. cached are definitions already held (by sha256), as from a local cache.
func NewModelV2(cached ...*defs.Doc) *ModelV2 {
	m := &ModelV2{cached: map[string]*defs.Doc{}, owners: map[string]*msg.ScopeOwner{}, retired: map[string]data.ScopeOwner{},
		over: map[string]string{}, explicit: map[string]msg.SubSpec{}, granted: map[string]msg.SubStatus{},
		screenHold: map[string]bool{}, screenSent: map[string]bool{}, store: data.NewStore("", 0)}
	for _, d := range cached {
		m.cached[d.SHA256] = d
	}
	return m
}

// Actions of the v2 vectors (the names are those documented at the top of tools/cmcp_ref2.py).
const (
	ActNeedDefs       = "need_defs"
	ActHaveDefs       = "have_defs"
	ActDefsApplied    = "defs_applied:"
	ActDefsMajorReset = "defs_major_reset:"
	ActRejectDefs     = "reject_defs:"
	ActSetOwner       = "set_owner:"
	ActClearOwner     = "clear_owner:"
	ActResetScope     = "reset_scope:"
	ActLayout         = "layout:"
	ActIgnoreNoDefs   = "ignore_no_defs"
	ActIgnoreOldRev   = "ignore_old_rev"
	ActIgnoreUnkScope = "ignore_unknown_scope"
	ActIgnoreRetOwner = "ignore_retired_owner"
	ActIgnoreUnkType  = "ignore_unknown_type"
	ActIgnoreScopeMis = "ignore_scope_mismatch"
	ActIgnoreNoOwner  = "ignore_no_owner"
	ActIgnoreUnkCtx   = "ignore_unknown_context"
	ActIgnoreUnkPkg   = "ignore_unknown_package"
	ActIgnoreStaleOwn = "ignore_stale_owner"
	ActIgnoreUnheld   = "ignore_unheld"
	ActApplyFull      = "apply_full"
	ActApplyDelta     = "apply_delta"
)

// Definition returns the applied definition (nil before one was applied).
func (m *ModelV2) Definition() *defs.Doc { return m.def }

// TextClient reports that the last definition was refused: the client shows no contexts and says so (spec 20.3.4).
func (m *ModelV2) TextClient() bool { return m.textClient }

// TextReason is why the definition was refused (hash, json, format), "" when it was not.
func (m *ModelV2) TextReason() string { return m.textWhy }

// Store exposes the data store.
func (m *ModelV2) Store() *data.Store { return m.store }

// Held reports whether a definition with this sha256 was already verified and applied (or supplied as cached).
func (m *ModelV2) Held(sha string) bool { _, ok := m.cached[sha]; return ok }

// TakeDropped returns and clears the packages whose state was forgotten since the last call (the client turns them into data notes).
func (m *ModelV2) TakeDropped() []string { d := m.dropped; m.dropped = nil; return d }

func (m *ModelV2) types() map[string]defs.ContextType {
	if m.def == nil {
		return nil
	}
	return m.def.ContextTypes
}

// OnServerDef is the announcement of Cobra.Server.def / Cobra.Welcome.def: have_defs when that hash is held, need_defs (a Cobra.Defs.Get follows).
func (m *ModelV2) OnServerDef(ref msg.DefRef) []string {
	if m.Held(ref.SHA256) {
		return []string{ActHaveDefs}
	}
	return []string{ActNeedDefs}
}

// OnDefs applies the verified-or-refused definition bytes (Cobra.Defs.Data reassembled, or the body fetched from the Ref url). A refusal
// returns the reject action and makes the model a text client; nothing else changes.
func (m *ModelV2) OnDefs(raw []byte, sha string) ([]string, error) {
	doc, err := defs.Parse(raw, sha)
	if err != nil {
		m.textClient = true
		if e, ok := defs.IsError(err); ok {
			m.textWhy = e.Reason
			return []string{ActRejectDefs + e.Reason}, err
		}
		m.textWhy = defs.ReasonJSON
		return []string{ActRejectDefs + defs.ReasonJSON}, err
	}
	return m.ApplyDefinition(doc), nil
}

// ApplyDefinition applies a parsed, verified definition: the first one declares the scopes (fixed owners are set); a later one with the
// same major version applies live; a major one drops the contexts of removed or re-scoped types and resets removed scopes (spec 20.3.2).
func (m *ModelV2) ApplyDefinition(doc *defs.Doc) []string {
	m.cached[doc.SHA256] = doc
	m.textClient, m.textWhy = false, ""
	old := m.def
	m.def = doc
	var acts []string
	declare := func() {
		for _, s := range sortedKeys(doc.Scopes) {
			if _, ok := m.owners[s]; !ok {
				m.owners[s] = nil
			}
			if f := doc.Scopes[s].Owner.Fixed; f != "" && m.owners[s] == nil {
				m.setOwner(s, &msg.ScopeOwner{ID: f, Epoch: 1})
				acts = append(acts, ActSetOwner+s+":"+f+":1")
			}
		}
	}
	if old == nil {
		declare()
		return append(acts, ActDefsApplied+doc.Version)
	}
	if defs.SemverMajor(doc.Version) == defs.SemverMajor(old.Version) {
		declare()
		return append(acts, ActDefsApplied+doc.Version)
	}
	// major
	var dropped []string
	var keep []*ctxItem2
	var gone []string
	for _, it := range m.stack {
		t, ok := doc.ContextTypes[it.e.Type]
		if !ok || t.Scope != it.scope || !hasScope(doc, it.scope) {
			dropped = append(dropped, it.e.Key)
			gone = append(gone, subPkgs2(it)...)
			continue
		}
		it.typ = t
		keep = append(keep, it)
	}
	m.stack = keep
	for s := range m.owners {
		if !hasScope(doc, s) {
			for _, p := range old.PackagesOfScope(s) {
				m.forget(p)
			}
			m.store.SetOwner(s, nil, nil)
			delete(m.owners, s)
		}
	}
	for _, p := range gone {
		m.dropIfOrphan(p)
	}
	m.pruneOverrides()
	declare()
	sort.Strings(dropped)
	d := strings.Join(dropped, ",")
	if d == "" {
		d = "-"
	}
	acts = append([]string{ActDefsMajorReset + d}, acts...)
	return m.withShow(acts)
}

func hasScope(d *defs.Doc, s string) bool { _, ok := d.Scopes[s]; return ok }

func sortedKeys[V any](mp map[string]V) []string {
	out := make([]string, 0, len(mp))
	for k := range mp {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func subPkgs2(its ...*ctxItem2) []string {
	var out []string
	for _, it := range its {
		for _, s := range it.e.Subscribe {
			out = append(out, s.Pkg)
		}
	}
	return out
}

// ---- owners ----------------------------------------------------------------------------------------------------------------------

// Owner returns the owner of a scope, nil when it has none or is not declared.
func (m *ModelV2) Owner(scope string) *msg.ScopeOwner {
	if o := m.owners[scope]; o != nil {
		c := *o
		return &c
	}
	return nil
}

// HasOwner reports whether the scope currently has an owner (HasOwner("ship") replaces v1 Aboard).
func (m *ModelV2) HasOwner(scope string) bool { return m.owners[scope] != nil }

// Owners returns a copy of the scope table (nil owner: nobody).
func (m *ModelV2) Owners() map[string]*msg.ScopeOwner {
	out := make(map[string]*msg.ScopeOwner, len(m.owners))
	for k, v := range m.owners {
		if v != nil {
			c := *v
			out[k] = &c
		} else {
			out[k] = nil
		}
	}
	return out
}

func (m *ModelV2) setOwner(scope string, o *msg.ScopeOwner) {
	m.owners[scope] = o
	var k *data.ScopeOwner
	if o != nil {
		k = &data.ScopeOwner{ID: o.ID, Epoch: o.EpochOrOne()}
	}
	m.store.SetOwner(scope, k, nil)
}

func (m *ModelV2) pkgsOfScope(scope string) []string {
	if m.def == nil {
		return nil
	}
	return m.def.PackagesOfScope(scope)
}

// resetScope atomically clears the contexts, packages (those the definition assigns to the scope), subscriptions and local/pinned state
// of one scope. It never touches another scope.
func (m *ModelV2) resetScope(scope string) {
	localLost := false
	if a := m.active(); a != nil && a.scope == scope {
		localLost = true
	}
	var keep []*ctxItem2
	for _, it := range m.stack {
		if it.scope != scope {
			keep = append(keep, it)
		}
	}
	m.stack = keep
	m.pruneOverrides()
	for _, p := range m.pkgsOfScope(scope) {
		delete(m.explicit, p)
		delete(m.granted, p)
		delete(m.screenHold, p)
		delete(m.screenSent, p)
		m.forget(p)
	}
	if localLost {
		m.local, m.pinned = "", false
	}
}

func (m *ModelV2) forget(p string) {
	if _, ok := m.store.Info(p); ok {
		m.store.Forget(p)
		m.dropped = append(m.dropped, p)
	}
}

func (m *ModelV2) pruneOverrides() {
	live := map[string]bool{}
	for _, it := range m.stack {
		live[it.e.Key] = true
	}
	for k := range m.over {
		if !live[k] {
			delete(m.over, k)
		}
	}
}

// OnScope applies a Cobra.Scope: the only message that changes ownership.
func (m *ModelV2) OnScope(c *msg.Scope) []string {
	if m.def == nil {
		return []string{ActIgnoreNoDefs}
	}
	if c.Rev <= m.rev {
		return []string{ActIgnoreOldRev}
	}
	sc := c.Scope
	if !hasScope(m.def, sc) {
		return []string{ActIgnoreUnkScope}
	}
	m.rev = c.Rev
	cur := m.owners[sc]
	if c.Owner != nil {
		nid, nep := c.Owner.ID, c.Owner.EpochOrOne()
		if r, ok := m.retired[sc]; ok && r.ID == nid && nep <= r.Epoch {
			return []string{ActIgnoreRetOwner}
		}
		if cur != nil && cur.ID == nid && cur.EpochOrOne() == nep {
			return nil
		}
	} else if cur == nil {
		return nil
	}
	if cur != nil {
		m.retired[sc] = data.ScopeOwner{ID: cur.ID, Epoch: cur.EpochOrOne()}
	}
	m.resetScope(sc)
	acts := []string{ActResetScope + sc}
	if c.Owner == nil {
		m.setOwner(sc, nil)
		acts = append(acts, ActClearOwner+sc)
	} else {
		o := *c.Owner
		o.Epoch = o.EpochOrOne()
		m.setOwner(sc, &o)
		acts = append(acts, ActSetOwner+sc+":"+o.ID+":"+itoa(o.Epoch))
	}
	m.rev = c.Rev
	return m.withShow(acts)
}

// ---- contexts --------------------------------------------------------------------------------------------------------------------

// SetSurfaces sets the presentation surfaces the client supports (nil: ["screen"]) and an optional per-type remembered choice.
func (m *ModelV2) SetSurfaces(surfaces []string, remembered func(ctxType string) string) {
	m.surfaces, m.remembered = append([]string(nil), surfaces...), remembered
}

// SurfaceOf is the surface a context is presented on: the first supported entry of its type's presentation list, a remembered choice
// first, falling back to screen (ChooseSurface, spec 20.14).
func (m *ModelV2) surfaceOf(it *ctxItem2) string {
	rem := ""
	if m.remembered != nil {
		rem = m.remembered(it.e.Type)
	}
	return ChooseSurface(it.typ.Presentation, m.surfaces, rem)
}

// Panes returns, per surface other than screen, the keys of the contexts presented there in addition to the main screen, in push order.
func (m *ModelV2) Panes() map[string][]string {
	out := map[string][]string{}
	for _, it := range m.stack {
		if s := m.surfaceOf(it); s != SurfaceScreen {
			out[s] = append(out[s], it.e.Key)
		}
	}
	return out
}

// active is the context that owns the main screen: the highest priority among the contexts presented as screen only (spec 20.14.1a rule 2).
func (m *ModelV2) active() *ctxItem2 {
	var best *ctxItem2
	for _, it := range m.stack {
		if m.surfaceOf(it) != SurfaceScreen {
			continue
		}
		if best == nil || it.prio > best.prio || (it.prio == best.prio && (it.e.Ctx > best.e.Ctx || (it.e.Ctx == best.e.Ctx && it.arrival > best.arrival))) {
			best = it
		}
	}
	return best
}

// Screen is the layout to show: the local screen choice, else a Cobra.Layout override, else the context's layout, else the type's default
// ("none" is returned as "" by ActiveLayout).
func (m *ModelV2) screen() string {
	a := m.active()
	if a == nil {
		return "none"
	}
	if m.local != "" {
		return m.local
	}
	if l := m.over[a.e.Key]; l != "" {
		return l
	}
	return a.layout
}

// ActiveLayout returns the layout id of the active context ("" when none).
func (m *ModelV2) ActiveLayout() string {
	if s := m.screen(); s != "none" {
		return s
	}
	return ""
}

func (m *ModelV2) withShow(acts []string) []string {
	s := m.screen()
	if s != m.shown {
		m.shown = s
		acts = append(acts, ActShow+s)
	}
	return acts
}

func (m *ModelV2) admit(c *msg.ContextEntryV2, now time.Time) (*ctxItem2, string) {
	t, ok := m.types()[c.Type]
	if !ok {
		return nil, ActIgnoreUnkType
	}
	if c.Scope != "" && c.Scope != t.Scope {
		return nil, ActIgnoreScopeMis
	}
	if m.owners[t.Scope] == nil {
		return nil, ActIgnoreNoOwner
	}
	e := *c
	e.Name, e.Title, e.MannedBy = msg.SanitizeText(e.Name), msg.SanitizeText(e.Title), msg.SanitizeText(e.MannedBy)
	e.Scope = t.Scope
	if e.Layout == "" {
		e.Layout = t.Layout
	}
	if e.Theme == "" {
		e.Theme = t.Theme
	}
	if e.TTLS == 0 {
		e.TTLS = t.TTLS
	}
	e.Readonly = e.Readonly || t.Readonly
	if e.Level == 0 {
		e.Level = t.Level
	}
	m.arrival++
	it := &ctxItem2{e: e, scope: t.Scope, typ: t, layout: e.Layout, prio: t.DefaultPriority(), arrival: m.arrival}
	if c.Priority != nil {
		it.prio = *c.Priority
	}
	if e.TTLS > 0 {
		it.deadline = now.Add(time.Duration(e.TTLS * float64(time.Second)))
	}
	return it, ""
}

func (m *ModelV2) find(key string) (int, *ctxItem2) {
	for i, it := range m.stack {
		if it.e.Key == key {
			return i, it
		}
	}
	return -1, nil
}

// OnContext applies a v2 Cobra.Context (push, pop, set, clear).
func (m *ModelV2) OnContext(c *msg.ContextV2, now time.Time) []string {
	if m.def == nil {
		return []string{ActIgnoreNoDefs}
	}
	if c.Rev <= m.rev {
		return []string{ActIgnoreOldRev}
	}
	var acts []string
	var orphans []string
	switch c.Op {
	case "push":
		e := c.Context
		i, same := m.find(e.Key)
		if same != nil && e.Ctx < same.e.Ctx {
			return []string{ActIgnoreStalePush}
		}
		if same != nil && e.Ctx == same.e.Ctx {
			m.rev = c.Rev
			return nil
		}
		it, why := m.admit(e, now)
		if it == nil {
			return []string{why}
		}
		m.rev = c.Rev
		if same != nil {
			orphans = subPkgs2(same)
			m.stack = append(m.stack[:i], m.stack[i+1:]...)
		}
		m.stack = append(m.stack, it)
		delete(m.over, e.Key)
		acts = append(acts, ActPush+e.Key)
	case "pop":
		i, cur := m.find(c.Key)
		if cur == nil || cur.e.Ctx != c.Ctx {
			return []string{ActIgnoreStalePop}
		}
		m.rev = c.Rev
		m.stack = append(m.stack[:i], m.stack[i+1:]...)
		delete(m.over, c.Key)
		orphans = subPkgs2(cur)
		acts = append(acts, ActPop+c.Key)
	case "set":
		m.rev = c.Rev
		orphans = subPkgs2(m.stack...)
		m.stack = nil
		var keys []string
		for i := range c.Stack {
			it, why := m.admit(&c.Stack[i], now)
			if it == nil {
				acts = append(acts, why)
				continue
			}
			m.stack = append(m.stack, it)
			keys = append(keys, it.e.Key)
		}
		m.pruneOverrides()
		acts = append(acts, "set_stack:"+strings.Join(keys, ","))
	case "clear":
		m.rev = c.Rev
		var keep []*ctxItem2
		for _, it := range m.stack {
			if c.Scope != "" && it.scope != c.Scope {
				keep = append(keep, it)
			} else {
				orphans = append(orphans, subPkgs2(it)...)
			}
		}
		m.stack = keep
		m.pruneOverrides()
		w := c.Scope
		if w == "" {
			w = "all"
		}
		acts = append(acts, ActClear+":"+w)
	}
	m.reason = c.Reason
	for _, p := range orphans {
		m.dropIfOrphan(p)
	}
	return m.withShow(acts)
}

// OnLayout applies a Cobra.Layout.
func (m *ModelV2) OnLayout(c *msg.Layout) []string {
	if m.def == nil {
		return []string{ActIgnoreNoDefs}
	}
	_, cur := m.find(c.Key)
	if cur == nil || cur.e.Ctx != c.Ctx {
		return []string{ActIgnoreUnkCtx}
	}
	m.over[c.Key] = c.Layout
	return m.withShow([]string{ActLayout + c.Key + ":" + c.Layout})
}

// OnTick expires contexts whose ttl_s is up.
func (m *ModelV2) OnTick(now time.Time) []string {
	var acts, orphans []string
	var keep []*ctxItem2
	for _, it := range m.stack {
		if !it.deadline.IsZero() && !now.Before(it.deadline) {
			acts = append(acts, ActExpire+it.e.Key)
			orphans = append(orphans, subPkgs2(it)...)
			continue
		}
		keep = append(keep, it)
	}
	if len(acts) == 0 {
		return nil
	}
	m.stack = keep
	m.pruneOverrides()
	for _, p := range orphans {
		m.dropIfOrphan(p)
	}
	return m.withShow(acts)
}

// ---- data and subscriptions ------------------------------------------------------------------------------------------------------

// Refcounts returns, per package, the holders: contexts listing it, explicit subscriptions, the local screen, and the scope's
// always packages while the scope has an owner.
func (m *ModelV2) Refcounts() map[string]int {
	r := map[string]int{}
	for _, it := range m.stack {
		seen := map[string]bool{}
		for _, s := range it.e.Subscribe {
			if !seen[s.Pkg] {
				seen[s.Pkg] = true
				r[s.Pkg]++
			}
		}
	}
	for p := range m.explicit {
		r[p]++
	}
	for p := range m.screenHold {
		r[p]++
	}
	if m.def != nil {
		for p, spec := range m.def.Packages {
			if spec.Always && m.owners[spec.Scope] != nil {
				r[p]++
			}
		}
	}
	return r
}

// Wanted reports whether a package of the definition is held.
func (m *ModelV2) Wanted(pkg string) bool { return m.Refcounts()[pkg] > 0 }

func (m *ModelV2) dropIfOrphan(p string) {
	if m.Refcounts()[p] == 0 {
		m.forget(p)
	}
}

// OnData applies one data envelope. It returns the vector actions and a Cobra.Resync to send, if any.
func (m *ModelV2) OnData(pkg string, d *msg.DataV2, now time.Time) ([]string, *msg.Resync) {
	if m.def == nil {
		return []string{ActIgnoreNoDefs}, nil
	}
	sc := m.def.ScopeOfPackage(pkg)
	if sc == "" {
		return []string{ActIgnoreUnkPkg}, nil
	}
	o := m.owners[sc]
	if o == nil {
		return []string{ActIgnoreNoOwner}, nil
	}
	if d.Owner != o.ID || maxInt(d.Epoch, 1) != o.EpochOrOne() {
		return []string{ActIgnoreStaleOwn}, nil
	}
	if !m.Wanted(pkg) {
		return []string{ActIgnoreUnheld}, nil
	}
	r := m.store.ApplyScoped(sc, pkg, d, now)
	var acts []string
	for _, a := range r.Actions {
		acts = append(acts, string(a))
	}
	return acts, r.Resync
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// AddExplicit records client subscriptions; each is one holder.
func (m *ModelV2) AddExplicit(subs []msg.SubSpec) {
	for _, s := range subs {
		m.explicit[s.Pkg] = s
	}
}

// RemoveExplicit records an unsubscribe.
func (m *ModelV2) RemoveExplicit(pkgs []string) {
	for _, p := range pkgs {
		delete(m.explicit, p)
		delete(m.granted, p)
		m.dropIfOrphan(p)
	}
}

// SetGranted records a Cobra.Subscribed; rejected requests stop being holders.
func (m *ModelV2) SetGranted(subs []msg.SubStatus) {
	m.granted = map[string]msg.SubStatus{}
	for _, s := range subs {
		m.granted[s.Pkg] = s
		if !s.OK {
			delete(m.explicit, s.Pkg)
			delete(m.screenHold, s.Pkg)
			delete(m.screenSent, s.Pkg)
			m.dropIfOrphan(s.Pkg)
		}
	}
}

// ---- views -----------------------------------------------------------------------------------------------------------------------

// StackKeys returns the context keys in push order.
func (m *ModelV2) StackKeys() []string {
	keys := make([]string, 0, len(m.stack))
	for _, it := range m.stack {
		keys = append(keys, it.e.Key)
	}
	return keys
}

// Snapshot returns the owners as "id@epoch" strings (nil owner: "") as the vectors check them.
func (m *ModelV2) ownerStrings() map[string]string {
	out := map[string]string{}
	for k, o := range m.owners {
		if o == nil {
			out[k] = ""
		} else {
			out[k] = o.ID + "@" + itoa(o.EpochOrOne())
		}
	}
	return out
}

// CanSend: commands come from the active context only; none when read-only or without a context; and only verbs it lists (all when it lists none).
func (m *ModelV2) CanSend(cmd string) bool {
	offers := func(it *ctxItem2) bool {
		if it.e.Readonly {
			return false
		}
		if it.e.Commands == nil {
			return true
		}
		for _, c := range it.e.Commands {
			if c == cmd {
				return true
			}
		}
		return false
	}
	if a := m.active(); a != nil && offers(a) {
		return true
	}
	for _, it := range m.stack { // a pane's own buttons send the verbs it lists
		if m.surfaceOf(it) != SurfaceScreen && it.e.Commands != nil && offers(it) {
			return true
		}
	}
	return false
}

// AmbientActive reports whether the alert hue, pulse, ambience and shake apply now: the active context's type is ambient (the context may
// say otherwise) and its scope has an owner (spec 20.6).
func (m *ModelV2) AmbientActive() bool {
	a := m.active()
	if a == nil || m.owners[a.scope] == nil {
		return false
	}
	if a.e.Ambient != nil {
		return *a.e.Ambient
	}
	return a.typ.AmbientOn()
}

// ActiveScope returns the scope of the active context ("" when none).
func (m *ModelV2) ActiveScope() string {
	if a := m.active(); a != nil {
		return a.scope
	}
	return ""
}

// ActiveEntry returns a copy of the active context entry (scope, layout and defaults filled in), or nil.
func (m *ModelV2) ActiveEntry() *msg.ContextEntryV2 {
	if a := m.active(); a != nil {
		e := a.e
		return &e
	}
	return nil
}

// Disconnect discards everything including the rev counter; cached definitions are kept.
func (m *ModelV2) Disconnect() {
	c := m.cached
	*m = *NewModelV2()
	m.cached = c
}
