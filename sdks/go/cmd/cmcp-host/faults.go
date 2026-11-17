package main

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Fault modes (spec 8.6 item 5).
const (
	mSlow         = "slow"
	mTruncated    = "truncated"
	mSizeMismatch = "size_mismatch"
	mWrongHash    = "wrong_hash"
	mWrongOrigin  = "wrong_origin"
	mExpiredURL   = "expired_url"
	mHTTP5xx      = "http_5xx"
	mHTTP404      = "http_404"
	mTooLarge     = "too_large"
	mInvalidTLS   = "invalid_tls"
	mBadPack      = "bad_pack"
	mBadRecipe    = "bad_recipe"
	mInlineChunks = "inline_chunks"
	mInlineHash   = "inline_hash"
	mHTTPOrigin   = "http_origin"   // Welcome announces a plain http:// origin (conformance/origin.json)
	mRedirectSame = "redirect_same" // extra: N same-origin redirects, to test the "at most 2" rule
)

var faultModes = []string{mSlow, mTruncated, mSizeMismatch, mWrongHash, mWrongOrigin, mExpiredURL, mHTTP5xx, mHTTP404,
	mTooLarge, mInvalidTLS, mHTTPOrigin, mBadPack, mBadRecipe, mInlineChunks, mInlineHash, mRedirectSame}

// presets maps each case name of conformance/faults.json to a mode with the parameters the case describes.
// The mode names themselves are accepted too, with the same defaults.
var presets = map[string]Fault{
	"slow":                  {Mode: mSlow, Params: P{"delay_ms": 8000, "bps": 100}},
	"truncated":             {Mode: mTruncated, Params: P{"pct": 50}},
	"size-mismatch":         {Mode: mSizeMismatch, Params: P{"extra": 4096}},
	"wrong-hash":            {Mode: mWrongHash},
	"wrong-origin-announce": {Mode: mWrongOrigin, Params: P{"how": "announce", "origin": "https://evil.example"}},
	"wrong-origin-redirect": {Mode: mWrongOrigin, Params: P{"how": "redirect", "origin": "https://evil.example"}},
	"http-origin-refused":   {Mode: mHTTPOrigin, Params: P{"origin": "http://assets.example"}},
	"expired-url":           {Mode: mExpiredURL},
	"http-500":              {Mode: mHTTP5xx, Params: P{"status": "500,503", "retry_after": 1}},
	"not-found":             {Mode: mHTTP404},
	"too-large":             {Mode: mTooLarge},
	"invalid-tls":           {Mode: mInvalidTLS},
	"bad-pack-json":         {Mode: mBadPack},
	"bad-sound-recipe":      {Mode: mBadRecipe},
	"inline-missing-part":   {Mode: mInlineChunks, Params: P{"drop": 2}},
	"inline-hash-mismatch":  {Mode: mInlineHash},
}

// P is a parameter bag.
type P map[string]any

// Fault is one injected misbehaviour. Match is a substring of the request path ("" = every blob),
// Prob a probability in (0,1] (0 = always), Count the number of times it fires (0 = unlimited).
type Fault struct {
	Mode   string  `json:"mode"`
	Name   string  `json:"name,omitempty"`
	Match  string  `json:"match,omitempty"`
	Prob   float64 `json:"prob,omitempty"`
	Count  int     `json:"count,omitempty"`
	Params P       `json:"params,omitempty"`
}

func (f Fault) num(k string, def float64) float64 {
	switch v := f.Params[k].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case string:
		if x, err := strconv.ParseFloat(v, 64); err == nil {
			return x
		}
	}
	return def
}

func (f Fault) str(k, def string) string {
	if v, ok := f.Params[k]; ok {
		return fmt.Sprint(v)
	}
	return def
}

// parseFault reads "name[:k=v,k=v][@match]", name being a preset or a mode.
func parseFault(spec string) (Fault, error) {
	match := ""
	if i := strings.Index(spec, "@"); i >= 0 {
		spec, match = spec[:i], spec[i+1:]
	}
	name, kv, _ := strings.Cut(spec, ":")
	f, ok := presets[name]
	if !ok {
		n := strings.ReplaceAll(name, "-", "_")
		found := false
		for _, m := range faultModes {
			if m == n {
				found = true
			}
		}
		if !found {
			return Fault{}, fmt.Errorf("unknown fault %q (presets: %s; modes: %s)", name, strings.Join(presetNames(), ", "), strings.Join(faultModes, ", "))
		}
		f = Fault{Mode: n}
		switch n {
		case mSlow:
			f.Params = P{"delay_ms": 8000, "bps": 100}
		case mTruncated:
			f.Params = P{"pct": 50}
		case mSizeMismatch:
			f.Params = P{"extra": 4096}
		case mHTTP5xx:
			f.Params = P{"status": "500,503", "retry_after": 1}
		case mWrongOrigin:
			f.Params = P{"how": "both", "origin": "https://evil.example"}
		case mHTTPOrigin:
			f.Params = P{"origin": "http://assets.example"}
		case mInlineChunks:
			f.Params = P{"drop": 2}
		case mRedirectSame:
			f.Params = P{"hops": 3}
		}
	}
	f.Name = name
	f.Match = match
	np := P{}
	for k, v := range f.Params {
		np[k] = v
	}
	f.Params = np
	if kv != "" {
		for _, pair := range strings.Split(kv, ",") {
			k, v, ok := strings.Cut(pair, "=")
			if !ok {
				return Fault{}, fmt.Errorf("fault %q: parameter %q is not k=v", name, pair)
			}
			switch k {
			case "prob":
				f.Prob, _ = strconv.ParseFloat(v, 64)
			case "count":
				f.Count, _ = strconv.Atoi(v)
			case "match":
				f.Match = v
			default:
				if x, err := strconv.ParseFloat(v, 64); err == nil {
					f.Params[k] = x
				} else {
					f.Params[k] = v
				}
			}
		}
	}
	return f, nil
}

func presetNames() []string {
	var n []string
	for k := range presets {
		n = append(n, k)
	}
	sort.Strings(n)
	return n
}

// FaultSet is the live list of faults; it is replaceable at run time through the control listener.
type FaultSet struct {
	mu   sync.Mutex
	list []*liveFault
	rng  *rand.Rand
}

type liveFault struct {
	Fault
	fired int
	seq   map[string]int
}

func newFaultSet(seed int64) *FaultSet { return &FaultSet{rng: rand.New(rand.NewSource(seed))} }

func (s *FaultSet) Set(fs []Fault) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = nil
	for _, f := range fs {
		s.list = append(s.list, &liveFault{Fault: f, seq: map[string]int{}})
	}
}

func (s *FaultSet) Add(f Fault) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = append(s.list, &liveFault{Fault: f, seq: map[string]int{}})
}

func (s *FaultSet) List() []Fault {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Fault{}
	for _, f := range s.list {
		out = append(out, f.Fault)
	}
	return out
}

// Active reports whether any fault of the mode is configured, regardless of match, probability or count.
func (s *FaultSet) Active(mode string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range s.list {
		if f.Mode == mode {
			return true
		}
	}
	return false
}

// First returns the first fault of a mode without consuming it.
func (s *FaultSet) First(mode string) (Fault, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range s.list {
		if f.Mode == mode {
			return f.Fault, true
		}
	}
	return Fault{}, false
}

// Plan is what will go wrong for one blob request.
type Plan struct {
	NotFound     *Fault
	Status       int // http_5xx: the status to answer
	Fail5xx      *Fault
	Expired      *Fault
	RedirectTo   string
	RedirectSame *Fault
	WrongHash    *Fault
	Extra        int // size_mismatch: bytes appended
	Truncate     *Fault
	Slow         *Fault
	Applied      []string
}

// Plan matches the faults against a request path and consumes their counters.
func (s *FaultSet) Plan(reqPath, sha, origin, base string) Plan {
	s.mu.Lock()
	defer s.mu.Unlock()
	var p Plan
	for _, lf := range s.list {
		if lf.Match != "" && !strings.Contains(reqPath, lf.Match) {
			continue
		}
		if lf.Count > 0 && lf.fired >= lf.Count {
			continue
		}
		if lf.Prob > 0 && lf.Prob < 1 && s.rng.Float64() >= lf.Prob {
			continue
		}
		f := lf.Fault
		taken := true
		switch f.Mode {
		case mHTTP404:
			if p.NotFound == nil {
				p.NotFound = &f
			}
		case mHTTP5xx:
			if p.Fail5xx == nil {
				codes := []int{}
				for _, c := range strings.Split(f.str("status", "500"), ",") {
					if n, err := strconv.Atoi(strings.TrimSpace(c)); err == nil {
						codes = append(codes, n)
					}
				}
				if len(codes) == 0 {
					codes = []int{500}
				}
				i := lf.seq[sha]
				lf.seq[sha]++
				if i >= len(codes) {
					if f.str("recover", "") == "true" {
						taken = false
						break
					}
					i = len(codes) - 1
				}
				p.Status = codes[i]
				p.Fail5xx = &f
			}
		case mExpiredURL:
			if p.Expired == nil {
				p.Expired = &f
			}
		case mWrongOrigin:
			how := f.str("how", "both")
			if (how == "redirect" || how == "both") && p.RedirectTo == "" {
				p.RedirectTo = strings.TrimSuffix(f.str("origin", "https://evil.example"), "/") + normBase(base) + "/blob/" + sha
				pf := f
				_ = pf
			} else {
				taken = false
			}
		case mRedirectSame:
			if p.RedirectSame == nil {
				p.RedirectSame = &f
			}
		case mWrongHash:
			if p.WrongHash == nil {
				p.WrongHash = &f
			}
		case mSizeMismatch:
			if p.Extra == 0 {
				p.Extra = int(f.num("extra", 4096))
				if p.Extra < 1 {
					p.Extra = 1
				}
			}
		case mTruncated:
			if p.Truncate == nil {
				p.Truncate = &f
			}
		case mSlow:
			if p.Slow == nil {
				p.Slow = &f
			}
		default:
			taken = false
		}
		if taken {
			lf.fired++
			name := f.Name
			if name == "" {
				name = f.Mode
			}
			p.Applied = append(p.Applied, name)
		}
	}
	return p
}

func loadFaultFile(path string) ([]Fault, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var fs []Fault
	if err := json.Unmarshal(b, &fs); err != nil {
		return nil, err
	}
	for i, f := range fs {
		name := f.Name
		if name == "" {
			name = f.Mode
		}
		pf, err := parseFault(name)
		if err != nil {
			return nil, err
		}
		pf.Match, pf.Prob, pf.Count = f.Match, f.Prob, f.Count
		for k, v := range f.Params {
			pf.Params[k] = v
		}
		fs[i] = pf
	}
	return fs, nil
}
