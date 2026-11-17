package fetch

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
)

// DefaultCacheBytes is the cache cap (spec 8.7).
const DefaultCacheBytes = 256 << 20

// Meta is the metadata stored with a cached blob.
type Meta struct {
	ID      string    `json:"id"`
	Version string    `json:"version"`
	Kind    string    `json:"kind"`
	SHA256  string    `json:"sha256"`
	Size    int       `json:"size"`
	Fetched time.Time `json:"fetched"`
	Used    time.Time `json:"used"`
	Host    string    `json:"host"`
}

type ckey struct{ host, sha string }

// Cache is the content-addressed pack cache of spec 8.7: key (game host, sha256), so different
// games never share entries; 256 MiB cap with least-recently-used eviction of packs not currently
// referenced; hashes re-checked on load from disk. With an empty directory it is memory only.
type Cache struct {
	dir    string
	max    int64
	mu     sync.Mutex
	idx    map[ckey]*Meta
	mem    map[ckey][]byte // only when dir == ""
	pinned func(host, sha string) bool
	now    func() time.Time
}

// OpenCache opens (creating) a cache in dir; dir "" gives a memory-only cache (tests, headless).
func OpenCache(dir string, maxBytes int64) (*Cache, error) {
	if maxBytes <= 0 {
		maxBytes = DefaultCacheBytes
	}
	c := &Cache{dir: dir, max: maxBytes, idx: map[ckey]*Meta{}, mem: map[ckey][]byte{}, now: time.Now}
	if dir == "" {
		return c, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	hosts, _ := os.ReadDir(dir)
	for _, h := range hosts {
		if !h.IsDir() {
			continue
		}
		files, _ := os.ReadDir(filepath.Join(dir, h.Name()))
		for _, f := range files {
			if !strings.HasSuffix(f.Name(), ".json") {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(dir, h.Name(), f.Name()))
			if err != nil {
				continue
			}
			var m Meta
			if json.Unmarshal(raw, &m) != nil || !msg.ValidSHA256(m.SHA256) || hostDir(m.Host) != h.Name() {
				continue
			}
			c.idx[ckey{m.Host, m.SHA256}] = &m
		}
	}
	return c, nil
}

// SetPinned installs the predicate for packs that must never be evicted (the current ship's).
func (c *Cache) SetPinned(f func(host, sha string) bool) {
	c.mu.Lock()
	c.pinned = f
	c.mu.Unlock()
}

func hostDir(host string) string { return hex.EncodeToString([]byte(strings.ToLower(host))) }

func (c *Cache) path(host, sha, ext string) string {
	return filepath.Join(c.dir, hostDir(host), sha+ext)
}

// Put stores verified bytes. It refuses bytes whose SHA-256 differs from meta.SHA256 (the
// cache never holds unverified content) and then evicts down to the cap.
func (c *Cache) Put(host string, m Meta, raw []byte) error {
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != m.SHA256 {
		return errors.New("fetch: cache refuses bytes that do not match their sha256")
	}
	host = strings.ToLower(host)
	m.Host, m.Size = host, len(raw)
	now := c.now()
	m.Fetched, m.Used = now, now
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dir == "" {
		c.mem[ckey{host, m.SHA256}] = append([]byte(nil), raw...)
	} else {
		if err := os.MkdirAll(filepath.Join(c.dir, hostDir(host)), 0o700); err != nil {
			return err
		}
		if err := atomicWrite(c.path(host, m.SHA256, ".bin"), raw); err != nil {
			return err
		}
		mj, _ := json.Marshal(m)
		if err := atomicWrite(c.path(host, m.SHA256, ".json"), mj); err != nil {
			return err
		}
	}
	c.idx[ckey{host, m.SHA256}] = &m
	c.evictLocked()
	return nil
}

func atomicWrite(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Get returns the cached bytes. They are re-hashed on every load from disk; a mismatch removes
// the entry and reports a miss (a corrupted copy on disk is re-fetched, spec E6).
func (c *Cache) Get(host, sha string) ([]byte, Meta, bool) {
	host = strings.ToLower(host)
	c.mu.Lock()
	defer c.mu.Unlock()
	k := ckey{host, sha}
	m := c.idx[k]
	if m == nil {
		return nil, Meta{}, false
	}
	var raw []byte
	if c.dir == "" {
		raw = c.mem[k]
	} else {
		var err error
		raw, err = os.ReadFile(c.path(host, sha, ".bin"))
		if err != nil {
			c.dropLocked(k)
			return nil, Meta{}, false
		}
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != sha {
		c.dropLocked(k)
		return nil, Meta{}, false
	}
	m.Used = c.now()
	return raw, *m, true
}

// Has reports whether an entry exists (without re-hashing).
func (c *Cache) Has(host, sha string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.idx[ckey{strings.ToLower(host), sha}] != nil
}

func (c *Cache) dropLocked(k ckey) {
	delete(c.idx, k)
	delete(c.mem, k)
	if c.dir != "" {
		os.Remove(c.path(k.host, k.sha, ".bin"))
		os.Remove(c.path(k.host, k.sha, ".json"))
	}
}

// Remove deletes an entry.
func (c *Cache) Remove(host, sha string) {
	c.mu.Lock()
	c.dropLocked(ckey{strings.ToLower(host), sha})
	c.mu.Unlock()
}

// Size returns the total bytes cached.
func (c *Cache) Size() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sizeLocked()
}

func (c *Cache) sizeLocked() int64 {
	var n int64
	for _, m := range c.idx {
		n += int64(m.Size)
	}
	return n
}

func (c *Cache) evictLocked() {
	if c.sizeLocked() <= c.max {
		return
	}
	type e struct {
		k ckey
		m *Meta
	}
	var all []e
	for k, m := range c.idx {
		if c.pinned != nil && c.pinned(k.host, k.sha) {
			continue
		}
		all = append(all, e{k, m})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].m.Used.Before(all[j].m.Used) })
	for _, x := range all {
		if c.sizeLocked() <= c.max {
			break
		}
		c.dropLocked(x.k)
	}
}

// KindDefinition is the Meta.Kind of a cached CMCP 2 definition document (spec 20.10). It is data, not code: no consent prompt. An
// older build that reads this kind sees an ordinary entry it does not use (it has no pack of that id).
const KindDefinition = "definition"

// RecentDefs returns up to n (max 16) cached definitions of a host, newest first, for Hello.defs.
func (c *Cache) RecentDefs(host string, n int) []msg.DefIdent {
	if n <= 0 || n > 16 {
		n = 16
	}
	host = strings.ToLower(host)
	c.mu.Lock()
	defer c.mu.Unlock()
	var ms []*Meta
	for k, m := range c.idx {
		if k.host == host && m.Kind == KindDefinition && m.ID != "" && msg.ValidSemver(m.Version) {
			ms = append(ms, m)
		}
	}
	sort.Slice(ms, func(i, j int) bool { return ms[i].Used.After(ms[j].Used) })
	var out []msg.DefIdent
	for i, m := range ms {
		if i >= n {
			break
		}
		out = append(out, msg.DefIdent{ID: m.ID, Version: m.Version, SHA256: m.SHA256})
	}
	return out
}

// Recent returns up to n (max 16) entries of a host, newest first, for Hello.packs.cache (definitions are listed by RecentDefs).
func (c *Cache) Recent(host string, n int) []msg.CacheEntry {
	if n <= 0 || n > 16 {
		n = 16
	}
	host = strings.ToLower(host)
	c.mu.Lock()
	defer c.mu.Unlock()
	var ms []*Meta
	for k, m := range c.idx {
		if k.host == host && m.Kind != KindDefinition && m.ID != "" && msg.ValidSemver(m.Version) {
			ms = append(ms, m)
		}
	}
	sort.Slice(ms, func(i, j int) bool { return ms[i].Used.After(ms[j].Used) })
	var out []msg.CacheEntry
	for i, m := range ms {
		if i >= n {
			break
		}
		out = append(out, msg.CacheEntry{ID: m.ID, Version: m.Version, SHA256: m.SHA256})
	}
	return out
}

// Latest returns the newest cached entry of a pack id for a host (used when offline or after a
// failed fetch: "use the cached version of the pack with that id, even if older than announced").
func (c *Cache) Latest(host, id string) (Meta, bool) {
	host = strings.ToLower(host)
	c.mu.Lock()
	defer c.mu.Unlock()
	var best *Meta
	for k, m := range c.idx {
		if k.host == host && m.Kind != KindDefinition && m.ID == id && (best == nil || m.Fetched.After(best.Fetched)) {
			best = m
		}
	}
	if best == nil {
		return Meta{}, false
	}
	return *best, true
}
