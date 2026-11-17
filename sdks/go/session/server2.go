package session

import (
	"encoding/base64"
	"encoding/json"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/frame"
	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
)

// ServedDefinition is the definition document a v2 server serves (spec 20.3.1).
type ServedDefinition struct {
	Ref   msg.DefRef // id, version, sha256, size of Bytes
	Bytes []byte     // the exact bytes whose sha256 is Ref.SHA256
	URL   string     // when set, Cobra.Defs.Get is answered with a Ref to this url (on the announced assets route); else Cobra.Defs.Data
}

func serves(protos []int, n int) bool {
	for _, p := range protos {
		if p == n {
			return true
		}
	}
	return false
}

// announcedVersions parses the "Cobra <n>" entries of Core.Supports.Set ("Cobra" alone is 1).
func announcedVersions(payload json.RawMessage) []int {
	var names []string
	_ = json.Unmarshal(payload, &names)
	var out []int
	for _, n := range names {
		var v int
		switch {
		case n == "Cobra":
			v = 1
		case len(n) > 6 && n[:6] == "Cobra ":
			for _, ch := range n[6:] {
				if ch < '0' || ch > '9' {
					v = 0
					break
				}
				v = v*10 + int(ch-'0')
			}
		}
		if v > 0 {
			out = append(out, v)
		}
	}
	return out
}

// receiveV2 handles the v2-only client messages; it returns true when it consumed the frame.
func (s *Server) receiveV2(now time.Time, f frame.Frame) bool {
	switch f.Package {
	case msg.PkgDefsGet:
		v, err := msg.DecodeV2(f.Package, f.Payload, nil)
		if err != nil {
			s.send(msg.PkgError, msg.Error{Code: msg.ErrBadRequest})
			return true
		}
		g := v.(*msg.DefsGet)
		d := s.cfg.Definition
		if d == nil || g.SHA256 != d.Ref.SHA256 {
			s.send(msg.PkgDefsFail, msg.DefsFail{ID: g.ID, SHA256: g.SHA256, Err: "not_found"})
			return true
		}
		if d.URL != "" {
			s.send(msg.PkgDefsRef, msg.DefsRef{ID: d.Ref.ID, Version: d.Ref.Version, SHA256: d.Ref.SHA256, Size: len(d.Bytes), URL: d.URL})
			return true
		}
		chunk := 12288
		if m := frame.ClampMax(s.cfg.MaxBody); (m-1024)*3/4 < chunk {
			chunk = (m - 1024) * 3 / 4
		}
		n := (len(d.Bytes) + chunk - 1) / chunk
		for i := 0; i < n; i++ {
			e := (i + 1) * chunk
			if e > len(d.Bytes) {
				e = len(d.Bytes)
			}
			s.send(msg.PkgDefsData, msg.DefsData{ID: d.Ref.ID, Version: d.Ref.Version, SHA256: d.Ref.SHA256, Size: len(d.Bytes), Part: i + 1, Parts: n,
				Data: base64.StdEncoding.EncodeToString(d.Bytes[i*chunk : e])})
		}
		return true
	case msg.PkgDefsHave:
		if v, err := msg.DecodeV2(f.Package, f.Payload, nil); err == nil && s.cfg.Definition != nil && v.(*msg.DefsHave).SHA256 == s.cfg.Definition.Ref.SHA256 {
			s.defsReady = true
		}
		return true
	case msg.PkgContextClose:
		return true // the game decides what closing means; a backend hooks in through its own code
	}
	return false
}

// DefsReady reports that the client holds the definition (Hello.defs listed it, or Cobra.Defs.Have arrived): the stream may start (20.3.1 rule 5).
func (s *Server) DefsReady() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.v2 && s.defsReady
}

// IsV2 reports that this connection speaks protocol 2.
func (s *Server) IsV2() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.v2
}

func (s *Server) readyV2() bool { return s.v2 && s.state == SrvReady && s.defsReady }

// SetScope sends Cobra.Scope (rev is assigned here); owner nil means the scope has nobody. A change of owner restarts the data streams.
// It reports whether it was sent (the client must hold the definition first).
func (s *Server) SetScope(scope string, owner *msg.ScopeOwner) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.readyV2() {
		return false
	}
	if s.owners == nil {
		s.owners = map[string]msg.ScopeOwner{}
	}
	if owner == nil {
		delete(s.owners, scope)
	} else {
		o := *owner
		o.Epoch = o.EpochOrOne()
		s.owners[scope] = o
		owner = &o
	}
	s.seq = map[string]int64{}
	s.rev++
	s.send(msg.PkgScope, msg.Scope{Rev: s.rev, Scope: scope, Owner: owner})
	return true
}

// SendContext sends a v2 Cobra.Context (rev is assigned here) and, for a push or set, records the implicit subscriptions.
func (s *Server) SendContext(c msg.ContextV2) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.readyV2() {
		return false
	}
	s.rev++
	c.Rev = s.rev
	s.send(msg.PkgContext, c)
	return true
}

// SendLayout sends Cobra.Layout for a live context.
func (s *Server) SendLayout(key string, ctx int64, layout string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.readyV2() {
		return false
	}
	s.rev++
	s.send(msg.PkgLayout, msg.Layout{Rev: s.rev, Key: key, Ctx: ctx, Layout: layout})
	return true
}

// PushScoped sends one data message of pkg, which belongs to scope, to the scope's current owner. False when the scope has no owner.
func (s *Server) PushScoped(scope, pkg string, full bool, d any) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.owners[scope]
	if !s.readyV2() || !ok {
		return false
	}
	raw, err := json.Marshal(d)
	if err != nil {
		return false
	}
	s.seq[pkg]++
	s.send(pkg, msg.DataV2{Seq: s.seq[pkg], Scope: scope, Owner: o.ID, Epoch: o.EpochOrOne(), Full: full, D: raw})
	return true
}
