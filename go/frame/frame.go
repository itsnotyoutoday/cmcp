// Package frame implements the GMCP subnegotiation carrier of CMCP (spec 1.4).
//
// A frame is IAC SB 201 <body> IAC SE where body = package-name [SP json].
// Every 0xFF in the body is doubled on the wire. The decoder never looks for a
// bare 0xF0 (it is a UTF-8 lead byte); it looks for the pair IAC SE.
package frame

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"unicode/utf8"
)

// Telnet bytes used by the carrier.
const (
	IAC  = 255
	SB   = 250
	SE   = 240
	WILL = 251
	WONT = 252
	DO   = 253
	DONT = 254
	GMCP = 201
)

// Size and shape limits (spec 1.4.1, 10.3).
const (
	PackageMax   = 64
	DefaultMax   = 16384
	MinMax       = 4096
	HardMax      = 1048576
	MaxJSONDepth = 32
	MaxJSONStr   = 64 * 1024
)

// Error codes (the names used by conformance/frames.json and malformed.json).
const (
	ErrTooLarge   = "too_large"
	ErrBadUTF8    = "bad_utf8"
	ErrBadPackage = "bad_package"
	ErrBadJSON    = "bad_json"
	ErrTruncated  = "truncated"
	ErrBadSubneg  = "bad_subneg"
)

var pkgRE = regexp.MustCompile(`^[A-Z][a-z0-9]*(\.[A-Z][a-z0-9]*)*$`)

// ValidPackage reports whether name is a legal CMCP/GMCP package name (spec 1.4 rule 1).
func ValidPackage(name string) bool {
	return len(name) <= PackageMax && pkgRE.MatchString(name)
}

// Frame is one decoded GMCP message. Payload is nil when the body had no JSON.
type Frame struct {
	Package string
	Payload json.RawMessage
}

// HasPayload reports whether a JSON payload was present.
func (f Frame) HasPayload() bool { return f.Payload != nil }

// Error is a frame-level failure. No reply is ever sent for these (spec 1.7).
type Error struct {
	Code    string // one of the Err* constants
	Package string // the package name when it was readable (for debug logs)
}

func (e *Error) Error() string {
	if e.Package != "" {
		return fmt.Sprintf("frame: %s (%s)", e.Code, e.Package)
	}
	return "frame: " + e.Code
}

// Result is one item produced by a Decoder: a Frame or an Error.
type Result struct {
	Frame Frame
	Err   *Error
}

// OK reports whether the result is a frame.
func (r Result) OK() bool { return r.Err == nil }

// EncodeBody builds the un-doubled body for a package and an optional JSON value.
// payload may be nil (no payload), json.RawMessage, []byte (raw JSON) or any value
// that json.Marshal accepts. JSON is compact and UTF-8 is not escaped to \uXXXX.
func EncodeBody(pkg string, payload any) ([]byte, error) {
	if !ValidPackage(pkg) {
		return nil, fmt.Errorf("frame: bad package name %q", pkg)
	}
	body := make([]byte, 0, len(pkg)+64)
	body = append(body, pkg...)
	if payload == nil {
		return body, nil
	}
	var raw []byte
	switch p := payload.(type) {
	case json.RawMessage:
		raw = p
	case []byte:
		raw = p
	default:
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(p); err != nil {
			return nil, err
		}
		raw = bytes.TrimRight(buf.Bytes(), "\n")
	}
	if len(raw) == 0 {
		return body, nil
	}
	body = append(body, ' ')
	body = append(body, raw...)
	return body, nil
}

// Wrap doubles IAC bytes in body and surrounds it with IAC SB 201 ... IAC SE.
func Wrap(body []byte) []byte {
	out := make([]byte, 0, len(body)+8)
	out = append(out, IAC, SB, GMCP)
	for _, b := range body {
		if b == IAC {
			out = append(out, IAC, IAC)
		} else {
			out = append(out, b)
		}
	}
	return append(out, IAC, SE)
}

// Encode returns the complete wire bytes of one frame.
func Encode(pkg string, payload any) ([]byte, error) {
	body, err := EncodeBody(pkg, payload)
	if err != nil {
		return nil, err
	}
	return Wrap(body), nil
}

// ErrOversize is returned by EncodeLimited when a body would exceed the peer's limit.
var ErrOversize = errors.New("frame: body exceeds the peer's limit")

// EncodeLimited is Encode plus the sender-side check of spec 1.4.1: a sender MUST NOT send a larger body.
func EncodeLimited(pkg string, payload any, max int) ([]byte, error) {
	body, err := EncodeBody(pkg, payload)
	if err != nil {
		return nil, err
	}
	if max <= 0 {
		max = DefaultMax
	}
	if len(body) > max {
		return nil, ErrOversize
	}
	return Wrap(body), nil
}

// ClampMax applies the allowed range 4096..1 048 576 to a announced limit; 0 means the default.
func ClampMax(n int) int {
	switch {
	case n == 0:
		return DefaultMax
	case n < MinMax:
		return MinMax
	case n > HardMax:
		return HardMax
	}
	return n
}

// DecodeBody decodes an already un-doubled body (what the telnet layer hands over).
func DecodeBody(body []byte, max int) (Frame, *Error) {
	if max <= 0 {
		max = DefaultMax
	}
	if len(body) > max {
		return Frame{}, &Error{Code: ErrTooLarge}
	}
	if !utf8.Valid(body) {
		return Frame{}, &Error{Code: ErrBadUTF8}
	}
	name := body
	var rest []byte
	if i := bytes.IndexByte(body, ' '); i >= 0 {
		name, rest = body[:i], body[i+1:]
	}
	if !ValidPackage(string(name)) {
		n := string(name)
		if len(n) > 80 {
			n = n[:80]
		}
		return Frame{}, &Error{Code: ErrBadPackage, Package: n}
	}
	pkg := string(name)
	if len(bytes.TrimSpace(rest)) == 0 {
		return Frame{Package: pkg}, nil
	}
	if !checkJSONLimits(rest) || !json.Valid(rest) {
		return Frame{}, &Error{Code: ErrBadJSON, Package: pkg}
	}
	return Frame{Package: pkg, Payload: json.RawMessage(append([]byte(nil), bytes.TrimSpace(rest)...))}, nil
}

// checkJSONLimits enforces depth <= 32 and string length <= 64 KiB (spec 10.3) with one byte scan.
func checkJSONLimits(b []byte) bool {
	depth, strLen := 0, 0
	inStr, esc := false, false
	for _, c := range b {
		if inStr {
			strLen++
			if esc {
				esc = false
			} else if c == '\\' {
				esc = true
			} else if c == '"' {
				inStr = false
			}
			if strLen > MaxJSONStr {
				return false
			}
			continue
		}
		switch c {
		case '"':
			inStr, strLen = true, 0
		case '[', '{':
			depth++
			if depth > MaxJSONDepth {
				return false
			}
		case ']', '}':
			depth--
		}
	}
	return true
}

// Decoder is a streaming parser for the telnet byte stream. It extracts IAC SB 201 ... IAC SE
// subnegotiations and ignores everything else (text, other options, NOP). It is not safe for
// concurrent use.
type Decoder struct {
	max      int
	st       int
	body     []byte
	oversize bool
}

const (
	stIdle = iota
	stIAC  // saw IAC outside a subnegotiation
	stSB   // saw IAC SB
	stBody // inside our subnegotiation
	stBodyIAC
	stOther // inside a subnegotiation of another option: wait for IAC SE
	stOtherIAC
)

// NewDecoder returns a decoder with the given body limit (0 = default 16384).
func NewDecoder(max int) *Decoder {
	if max <= 0 {
		max = DefaultMax
	}
	return &Decoder{max: max}
}

// SetMax changes the body limit (for example after the peer's Hello arrived).
func (d *Decoder) SetMax(max int) {
	if max <= 0 {
		max = DefaultMax
	}
	d.max = max
}

// Max returns the current body limit.
func (d *Decoder) Max() int { return d.max }

// Feed consumes bytes and returns the frames and errors completed by them, in order.
func (d *Decoder) Feed(p []byte) []Result {
	var out []Result
	for _, b := range p {
		switch d.st {
		case stIdle:
			if b == IAC {
				d.st = stIAC
			}
		case stIAC:
			switch b {
			case SB:
				d.st = stSB
			case IAC: // doubled 0xFF in ordinary data
				d.st = stIdle
			case WILL, WONT, DO, DONT: // the option byte follows; it cannot start a frame
				d.st = stIdle
			default:
				d.st = stIdle
			}
		case stSB:
			if b == GMCP {
				d.st = stBody
				d.body = d.body[:0]
				d.oversize = false
			} else {
				d.st = stOther
			}
		case stBody:
			if b == IAC {
				d.st = stBodyIAC
			} else {
				d.add(b)
			}
		case stBodyIAC:
			switch b {
			case IAC:
				d.add(IAC)
				d.st = stBody
			case SE:
				out = append(out, d.finish())
				d.st = stIdle
			default:
				// protocol error: drop the frame, resume scanning after the bad pair (vector iac-inside-subneg)
				out = append(out, Result{Err: &Error{Code: ErrBadSubneg}})
				d.reset()
			}
		case stOther:
			if b == IAC {
				d.st = stOtherIAC
			}
		case stOtherIAC:
			if b == SE {
				d.st = stIdle
			} else {
				d.st = stOther
			}
		}
	}
	return out
}

func (d *Decoder) add(b byte) {
	if d.oversize {
		return
	}
	if len(d.body) >= d.max {
		d.oversize = true
		d.body = d.body[:0]
		return
	}
	d.body = append(d.body, b)
}

func (d *Decoder) reset() {
	d.st = stIdle
	d.body = d.body[:0]
	d.oversize = false
}

func (d *Decoder) finish() Result {
	defer d.reset()
	if d.oversize {
		return Result{Err: &Error{Code: ErrTooLarge}}
	}
	f, err := DecodeBody(d.body, d.max)
	if err != nil {
		return Result{Err: err}
	}
	return Result{Frame: f}
}

// Pending reports whether a subnegotiation is open (bytes consumed but IAC SE not yet seen).
func (d *Decoder) Pending() bool { return d.st == stBody || d.st == stBodyIAC }

// Flush ends the stream: an open subnegotiation is reported as truncated and discarded.
func (d *Decoder) Flush() []Result {
	var out []Result
	if d.Pending() {
		out = append(out, Result{Err: &Error{Code: ErrTruncated}})
	}
	d.reset()
	return out
}

// Split decodes a complete byte stream (used by tests, tools and the conformance runner).
func Split(stream []byte, max int) []Result {
	d := NewDecoder(max)
	out := d.Feed(stream)
	return append(out, d.Flush()...)
}
