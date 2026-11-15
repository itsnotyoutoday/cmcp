// Package svgconv converts a drawing in the SVG subset of CMCP spec 7.10 into
// a CMCP sprite (schemas/sprite.json, spec 7.2).
//
// The converter is deterministic (stable key order, numbers rounded to 3
// decimals), bounded (every limit of spec 7.2.2 plus input-side limits, so a
// hostile file costs bounded time and memory), and never drops a feature
// silently: unsupported features produce Warnings, malformed or over-limit
// input produces an *Error.
package svgconv

import "fmt"

// Kind classifies an Error; the command maps it to an exit code.
type Kind int

const (
	// KindSyntax is input that is not well-formed XML/SVG or has bad values.
	KindSyntax Kind = iota + 1
	// KindUnsupported is a valid SVG construct outside the accepted subset that
	// cannot be dropped with a warning (spec 7.10: "anything else is an error").
	KindUnsupported
	// KindLimit is input or output over a limit.
	KindLimit
	// KindMarker is an invalid CMCP marker (zone/glow/view) or an inconsistency
	// between views.
	KindMarker
)

func (k Kind) String() string {
	switch k {
	case KindSyntax:
		return "syntax"
	case KindUnsupported:
		return "unsupported"
	case KindLimit:
		return "limit"
	case KindMarker:
		return "marker"
	}
	return "error"
}

// Error is a conversion failure. Line is 1-based, 0 when unknown.
type Error struct {
	Kind Kind
	Line int
	Msg  string
}

func (e *Error) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("line %d: %s", e.Line, e.Msg)
	}
	return e.Msg
}

func errf(k Kind, line int, format string, a ...any) *Error {
	return &Error{Kind: k, Line: line, Msg: fmt.Sprintf(format, a...)}
}

// Warning is a feature that was dropped or approximated.
type Warning struct {
	Line int
	Msg  string
}

func (w Warning) String() string {
	if w.Line > 0 {
		return fmt.Sprintf("line %d: %s", w.Line, w.Msg)
	}
	return w.Msg
}
