package session

import "sync"

// IDMap is the command-id rewriting table of a squatter (spec 2.7): the squatter assigns
// upstream ids so two peers can never collide, and routes each reply back to the right peer
// with the peer's own id restored.
type IDMap struct {
	mu   sync.Mutex
	next uint32
	m    map[uint32]peerRef
}

type peerRef struct {
	peer string
	id   uint32
}

// NewIDMap returns an empty map; upstream ids start at 1 and skip 0 on wrap.
func NewIDMap() *IDMap { return &IDMap{next: 1, m: map[uint32]peerRef{}} }

// Upstream assigns an upstream id to (peer, peerID).
func (x *IDMap) Upstream(peer string, peerID uint32) uint32 {
	x.mu.Lock()
	defer x.mu.Unlock()
	for {
		id := x.next
		x.next++
		if x.next == 0 {
			x.next = 1
		}
		if _, used := x.m[id]; !used {
			x.m[id] = peerRef{peer, peerID}
			return id
		}
	}
}

// Resolve consumes the mapping of an upstream id (a reply arrived).
func (x *IDMap) Resolve(upstream uint32) (peer string, peerID uint32, ok bool) {
	x.mu.Lock()
	defer x.mu.Unlock()
	r, ok := x.m[upstream]
	if ok {
		delete(x.m, upstream)
	}
	return r.peer, r.id, ok
}

// Forget drops every pending mapping of a detached peer.
func (x *IDMap) Forget(peer string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	for k, v := range x.m {
		if v.peer == peer {
			delete(x.m, k)
		}
	}
}

// Len returns the number of outstanding mappings.
func (x *IDMap) Len() int {
	x.mu.Lock()
	defer x.mu.Unlock()
	return len(x.m)
}
