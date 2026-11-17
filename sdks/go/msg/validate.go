package msg

import (
	"errors"
	"fmt"
	"regexp"

	"github.com/itsnotyoutoday/cmcp/sdks/go/frame"
)

var (
	reID      = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	reIdent   = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	reSHA     = regexp.MustCompile(`^[0-9a-f]{64}$`)
	reSemver  = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$`)
	reCmdName = regexp.MustCompile(`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`)
	reScreen  = regexp.MustCompile(`^([a-z][a-z0-9_-]{0,31}/)?[a-z][a-z0-9_.-]{0,47}$`)
)

// ValidCmdName checks the verb grammar of spec 4.1.
func ValidCmdName(s string) bool { return len(s) <= 48 && reCmdName.MatchString(s) }

// ValidScreenID checks "std.<name>" or "<packid>/<screen>".
func ValidScreenID(s string) bool { return reScreen.MatchString(s) }

// ValidPackID and friends are shared with other packages.
func ValidPackID(s string) bool { return reID.MatchString(s) }
func ValidSHA256(s string) bool { return reSHA.MatchString(s) }
func ValidSemver(s string) bool { return reSemver.MatchString(s) }
func ValidIdent(s string) bool  { return reIdent.MatchString(s) }

func need(ok bool, format string, a ...any) error {
	if ok {
		return nil
	}
	return fmt.Errorf(format, a...)
}

// Validate checks the required fields and ranges that the JSON Schemas of schemas/ require
// of a decoded message (types were already checked by encoding/json). It is deliberately the
// same rules, written once in Go; a test compares it with the schemas for every example.
func Validate(v any) error {
	switch m := v.(type) {
	case *Server:
		// Liberal receive: a missing max means the default (spec 1.4.1); the schema requires it of senders.
		return need(len(m.Proto) > 0, "proto: need at least one version")
	case *Hello:
		if m.Proto == 0 {
			return errors.New("proto: required")
		}
		if m.Client.Name == "" || m.Client.Version == "" || m.Client.Kind == "" {
			return errors.New("client: name, version, kind required")
		}
		switch m.Client.Kind {
		case "gui", "tty", "squatter", "headless":
		default:
			return fmt.Errorf("client.kind %q", m.Client.Kind)
		}
		if m.Max != 0 && (m.Max < frame.MinMax || m.Max > frame.HardMax) {
			return errors.New("max: out of range")
		}
		if m.Render != nil && m.Render.Kind != "cell" && m.Render.Kind != "gpu" {
			return fmt.Errorf("render.kind %q", m.Render.Kind)
		}
		return nil
	case *Welcome:
		if m.Proto == 0 || m.Session == "" {
			return errors.New("proto and session required")
		}
		if !reID.MatchString(m.Session) {
			return errors.New("session: bad id")
		}
		if (m.Packages == nil && m.Proto < 2) || m.Commands == nil {
			return errors.New("packages and commands required")
		}
		for _, c := range m.Commands {
			if !ValidCmdName(c.Name) || c.Args == nil {
				return fmt.Errorf("command %q malformed", c.Name)
			}
		}
		for _, p := range m.Packs {
			if err := validPackRef(p); err != nil {
				return err
			}
		}
		return nil
	case *Bye:
		return need(m.Reason != "", "reason: required")
	case *Error:
		return need(m.Code != "", "code: required")
	case *Console:
		if m.Rev < 1 {
			return errors.New("rev: must be >= 1")
		}
		if m.Ship.ID == "" || !reID.MatchString(m.Ship.ID) || m.Ship.Epoch < 1 {
			return errors.New("ship: id and epoch required")
		}
		if m.Screen != "" && !ValidScreenID(m.Screen) {
			return fmt.Errorf("screen %q", m.Screen)
		}
		for _, s := range m.Subscribe {
			if !frame.ValidPackage(s.Pkg) {
				return fmt.Errorf("subscribe pkg %q", s.Pkg)
			}
		}
		return nil
	case *Commands:
		return need(m.Part >= 2 && m.Parts >= m.Part && m.Parts <= 16, "part/parts invalid")
	case *ContextClose:
		if m.ID < 1 || m.Key == "" || m.Ctx < 1 {
			return errors.New("id, key and ctx required")
		}
		switch m.Kind {
		case "", "console", "room", "away", "dock", "event":
		default:
			return fmt.Errorf("kind %q", m.Kind)
		}
		switch m.Reason {
		case "", "user", "client":
		default:
			return fmt.Errorf("reason %q", m.Reason)
		}
		return nil
	case *Context:
		if m.Rev < 1 || m.Ship.ID == "" || m.Ship.Epoch < 1 {
			return errors.New("rev and ship required")
		}
		switch m.Op {
		case "push":
			if m.Context == nil {
				return errors.New("push needs a context")
			}
			return validContextEntry(m.Context)
		case "pop":
			return need(m.Key != "" && m.Ctx >= 1, "pop needs key and ctx")
		case "clear":
			return nil
		case "set":
			if m.Stack == nil {
				return errors.New("set needs a stack")
			}
			if len(m.Stack) > 16 {
				return errors.New("stack over 16 entries")
			}
			for i := range m.Stack {
				if err := validContextEntry(&m.Stack[i]); err != nil {
					return err
				}
			}
			return nil
		}
		return fmt.Errorf("op %q", m.Op)
	case *Subscribe:
		if len(m.Subs) == 0 {
			return errors.New("subs: need at least one")
		}
		for _, s := range m.Subs {
			if !frame.ValidPackage(s.Pkg) {
				return fmt.Errorf("pkg %q", s.Pkg)
			}
			if s.RateMS != 0 && (s.RateMS < 100 || s.RateMS > 60000) {
				return errors.New("rate_ms out of range")
			}
		}
		return nil
	case *Unsubscribe:
		return need(len(m.Pkgs) > 0, "pkgs: need at least one")
	case *Resync:
		return need(frame.ValidPackage(m.Pkg) && m.Have >= 0, "pkg/have invalid")
	case *Cmd:
		if m.ID == 0 {
			return errors.New("id: required (1..4294967295)")
		}
		if m.Text != "" && m.Text != "auto" && m.Text != "none" {
			return fmt.Errorf("text %q", m.Text)
		}
		return need(ValidCmdName(m.Cmd), "cmd %q invalid", m.Cmd)
	case *Reply:
		return need(m.ID != 0, "id: required")
	case *Event:
		return need(m.Type != "", "type: required")
	case *PackGet:
		return need(reID.MatchString(m.ID) && reSemver.MatchString(m.Version) && reSHA.MatchString(m.SHA256), "pack identity invalid")
	case *PackData:
		if !reID.MatchString(m.ID) || !reSHA.MatchString(m.SHA256) {
			return errors.New("pack identity invalid")
		}
		return need(m.Part >= 1 && m.Parts >= 1 && m.Parts <= 64, "part/parts invalid")
	case *PackCancel:
		return need(reID.MatchString(m.ID) && reSHA.MatchString(m.SHA256), "pack identity invalid")
	case *PackFail:
		return need(reID.MatchString(m.ID) && reSHA.MatchString(m.SHA256) && m.Err != "", "pack fail invalid")
	case *SoundPlay:
		if m.Event == "" && m.Sound == "" {
			return errors.New("event or sound required")
		}
		if m.Event != "" && !reIdent.MatchString(m.Event) {
			return errors.New("event: bad ident")
		}
		if len(m.Key) > 32 {
			return errors.New("key too long")
		}
		if m.Volume != nil && (*m.Volume < 0 || *m.Volume > 1) {
			return errors.New("volume out of range")
		}
		if m.Pan != nil && (*m.Pan < -1 || *m.Pan > 1) {
			return errors.New("pan out of range")
		}
		if m.Priority != nil && (*m.Priority < 0 || *m.Priority > 9) {
			return errors.New("priority out of range")
		}
		if m.FadeMS < 0 || m.FadeMS > 10000 {
			return errors.New("fade_ms out of range")
		}
		return nil
	case *SoundStop:
		if m.FadeMS < 0 || m.FadeMS > 10000 {
			return errors.New("fade_ms out of range")
		}
		return nil
	case *Data:
		if m.Seq < 1 || m.Ship == "" || m.Epoch < 1 {
			return errors.New("seq, ship, epoch required")
		}
		if len(m.D) == 0 || m.D[0] != '{' {
			return errors.New("d: must be an object")
		}
		return nil
	case *ScanReport:
		return need(m.Kind != "", "kind: required")
	}
	return nil
}

func validPackRef(p PackRef) error {
	if !reID.MatchString(p.ID) || !reSemver.MatchString(p.Version) {
		return fmt.Errorf("pack entry %q invalid", p.ID)
	}
	switch p.Kind {
	case "layout", "sounds", "art", "theme":
	default:
		return fmt.Errorf("pack entry %q: kind %q", p.ID, p.Kind)
	}
	if p.Kind == "theme" && p.Renditions != nil {
		n := 0
		for _, r := range []*Rendition{p.Renditions.GPU, p.Renditions.Cell} {
			if r == nil {
				continue
			}
			n++
			if !reSHA.MatchString(r.SHA256) || r.Size < 1 || (!r.Inline && r.URL == "") {
				return fmt.Errorf("pack entry %q: bad rendition", p.ID)
			}
		}
		if n == 0 {
			return fmt.Errorf("pack entry %q: empty renditions", p.ID)
		}
		return nil
	}
	if !reSHA.MatchString(p.SHA256) || p.Size < 1 {
		return fmt.Errorf("pack entry %q invalid", p.ID)
	}
	if !p.Inline && p.URL == "" {
		return fmt.Errorf("pack entry %q: neither inline nor url", p.ID)
	}
	return nil
}

// ValidatePackRef validates a pack entry (used by session and fetch).
func ValidatePackRef(p PackRef) error { return validPackRef(p) }

var reCtxKey = regexp.MustCompile(`^[a-z][a-z0-9_]*(:[A-Za-z0-9_.-]{1,48})?$`)

func validContextEntry(e *ContextEntry) error {
	if len(e.Key) > 64 || !reCtxKey.MatchString(e.Key) || e.Ctx < 1 || e.ID == "" || !reID.MatchString(e.ID) {
		return fmt.Errorf("context entry %q malformed", e.Key)
	}
	switch e.Kind {
	case "console", "room", "away", "dock", "event":
	default:
		return fmt.Errorf("context kind %q", e.Kind)
	}
	if !ValidScreenID(e.Screen) {
		return fmt.Errorf("context screen %q", e.Screen)
	}
	if e.Priority != nil && (*e.Priority < 0 || *e.Priority > 200) {
		return errors.New("priority out of range")
	}
	if e.TTLS < 0 || e.TTLS > 86400 {
		return errors.New("ttl_s out of range")
	}
	for _, s := range e.Subscribe {
		if !frame.ValidPackage(s.Pkg) {
			return fmt.Errorf("subscribe pkg %q", s.Pkg)
		}
	}
	return nil
}
