package data

import (
	"sort"
	"time"

	"github.com/itsnotyoutoday/cmcp/go/msg"
)

func sortStrings(s []string) { sort.Strings(s) }

// Action is what a conforming client did with one data message (the names of
// conformance/seq.json and scenarios.json).
type Action string

// The actions of spec 3.2.2 and 16.1.
const (
	ApplyFull        Action = "apply_full"
	ApplyDelta       Action = "apply_delta"
	IgnoreOld        Action = "ignore_old"
	Drop             Action = "drop"
	SendResync       Action = "send_resync"
	DropStale        Action = "drop_stale"
	DropUnsubscribed Action = "drop_unsubscribed"
)

// Resync pacing (spec 3.2.2): at most one Resync per package per second while
// desynchronised, and another if no full snapshot arrived within three seconds.
const (
	ResyncMinInterval = time.Second
	ResyncRetryAfter  = 3 * time.Second
	MaxPackages       = 256 // distinct package names tracked per connection (spec 10.3)
)

// Package is the state of one package stream.
type Package struct {
	Doc       any   // current merged document (immutable)
	Last      int64 // last applied seq
	HaveLast  bool
	Desync    bool
	lastAsked time.Time
	Asked     bool // a resync was sent for the current desync
}

// Store holds every package of one connection and one ship epoch.
type Store struct {
	Ship  string
	Epoch int
	pkgs  map[string]*Package
}

// NewStore returns an empty store for a ship and epoch.
func NewStore(ship string, epoch int) *Store {
	return &Store{Ship: ship, Epoch: epoch, pkgs: map[string]*Package{}}
}

// Reset discards all state and switches to another ship/epoch (spec 16.3, reset_ship).
func (s *Store) Reset(ship string, epoch int) {
	s.Ship, s.Epoch = ship, epoch
	s.pkgs = map[string]*Package{}
}

// Forget discards one package (it left the active set, spec 3.1 rule 2).
func (s *Store) Forget(pkg string) { delete(s.pkgs, pkg) }

// Doc returns the current document of a package, or nil.
func (s *Store) Doc(pkg string) any {
	if p := s.pkgs[pkg]; p != nil && p.HaveLast {
		return p.Doc
	}
	return nil
}

// Info returns a copy of the stream state of pkg.
func (s *Store) Info(pkg string) (Package, bool) {
	p := s.pkgs[pkg]
	if p == nil {
		return Package{}, false
	}
	return *p, true
}

// Packages lists the package names that have state.
func (s *Store) Packages() []string {
	out := make([]string, 0, len(s.pkgs))
	for k := range s.pkgs {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Docs returns a snapshot map package -> document (documents are immutable; the map is fresh).
func (s *Store) Docs() map[string]any {
	out := make(map[string]any, len(s.pkgs))
	for k, p := range s.pkgs {
		if p.HaveLast {
			out[k] = p.Doc
		}
	}
	return out
}

// Result is the outcome of Apply.
type Result struct {
	Actions []Action
	Resync  *msg.Resync // non-nil: send this Cobra.Resync now
}

// Has reports whether a is among the actions.
func (r Result) Has(a Action) bool {
	for _, x := range r.Actions {
		if x == a {
			return true
		}
	}
	return false
}

// Apply feeds one decoded data envelope for pkg. The caller has already checked that the
// package is in the active subscription set (session does, spec 3.1). Stale ship/epoch
// messages are dropped here (spec 16.1) whatever their seq.
func (s *Store) Apply(pkg string, m *msg.Data, now time.Time) Result {
	if m.Ship != s.Ship || m.Epoch != s.Epoch {
		return Result{Actions: []Action{DropStale}}
	}
	p := s.pkgs[pkg]
	if p == nil {
		if len(s.pkgs) >= MaxPackages {
			return Result{Actions: []Action{Drop}}
		}
		p = &Package{}
		s.pkgs[pkg] = p
	}
	d, err := Decode(m.D)
	if err != nil {
		// unparseable body: treat like an unappliable delta
		return s.gap(pkg, p, now)
	}
	if m.Full {
		d = StripNulls(d)
		if OverKeyLimit(d) {
			d = Truncate(d)
		}
		p.Doc, p.Last, p.HaveLast, p.Desync, p.Asked = d, m.Seq, true, false, false
		return Result{Actions: []Action{ApplyFull}}
	}
	if p.Desync {
		return Result{Actions: []Action{Drop}}
	}
	if !p.HaveLast {
		return s.gap(pkg, p, now)
	}
	switch {
	case m.Seq == p.Last+1:
		nd := MergePatch(p.Doc, d)
		if OverKeyLimit(nd) {
			// cannot apply within the cap: resync instead of silently diverging
			return s.gap(pkg, p, now)
		}
		p.Doc, p.Last = nd, m.Seq
		return Result{Actions: []Action{ApplyDelta}}
	case m.Seq <= p.Last:
		return Result{Actions: []Action{IgnoreOld}}
	}
	return s.gap(pkg, p, now)
}

// gap marks the package desynchronised and asks for a snapshot.
func (s *Store) gap(pkg string, p *Package, now time.Time) Result {
	p.Desync = true
	have := int64(0)
	if p.HaveLast {
		have = p.Last
	}
	r := Result{Actions: []Action{Drop}}
	if !p.Asked || now.Sub(p.lastAsked) >= ResyncMinInterval {
		p.Asked, p.lastAsked = true, now
		r.Actions = append(r.Actions, SendResync)
		r.Resync = &msg.Resync{Pkg: pkg, Have: have}
	}
	return r
}

// Due returns the Cobra.Resync messages to (re)send at time now: packages still desynchronised
// whose last request is older than three seconds (spec 3.2.2).
func (s *Store) Due(now time.Time) []msg.Resync {
	var out []msg.Resync
	for _, name := range s.Packages() {
		p := s.pkgs[name]
		if !p.Desync || !p.Asked {
			continue
		}
		if now.Sub(p.lastAsked) >= ResyncRetryAfter {
			p.lastAsked = now
			have := int64(0)
			if p.HaveLast {
				have = p.Last
			}
			out = append(out, msg.Resync{Pkg: name, Have: have})
		}
	}
	return out
}
