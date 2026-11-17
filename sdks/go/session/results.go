package session

import "github.com/itsnotyoutoday/cmcp/sdks/go/msg"

// Text policy values of Cobra.Reply.text (spec 4.3.1).
const (
	TextPrinted    = "printed"
	TextSuppressed = "suppressed"
)

// TextPolicy says whether the server prints a verb's typed text output: Cobra.Cmd.text "none" suppresses it
// ONLY for a read-only verb that has a result_doc (the result then arrives as a data document); for any other
// verb the field is ignored and the text (and a mutating verb's echo) is kept.
func TextPolicy(spec msg.CommandSpec, text string) string {
	if text == "none" && spec.ResultDoc != nil && !spec.Mutating {
		return TextSuppressed
	}
	return TextPrinted
}

// Route is what a server sends for a successful verb: the typed text (or not) and the result document.
type Route struct {
	Text string
	Docs []msg.ResultDoc
}

// ResultRoute computes the route for a verb and a Cobra.Cmd.text value.
func ResultRoute(spec msg.CommandSpec, text string) Route {
	r := Route{Text: TextPolicy(spec, text)}
	if spec.ResultDoc != nil {
		r.Docs = []msg.ResultDoc{*spec.ResultDoc}
	}
	return r
}
