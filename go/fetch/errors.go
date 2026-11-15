// Package fetch delivers packs (spec 8): inline chunk reassembly with hashing, an
// origin-pinned HTTPS fetcher with the limits of 8.4, the content-addressed cache keyed
// (game host, sha256) of 8.7, and Ed25519 signature checks of 8.8.
//
// Every failure is an *Error with a Kind; a failure never changes the cache and never needs a
// consent prompt: callers drop the download, keep the previous good pack (or the built-in
// screens), and carry on (spec 8.6, conformance/faults.json).
package fetch

import "fmt"

// Kind classifies a delivery failure (the `fault` names of conformance/faults.json).
type Kind string

// Failure kinds.
const (
	KindSlow         Kind = "slow"          // idle or total timeout
	KindTruncated    Kind = "truncated"     // connection closed early / Content-Length not reached
	KindSizeMismatch Kind = "size_mismatch" // more (or fewer) bytes than announced
	KindWrongHash    Kind = "wrong_hash"
	KindWrongOrigin  Kind = "wrong_origin" // announce or redirect to another origin, or not https
	KindHTTPOrigin   Kind = "http_origin"  // a plain http:// origin that is not an allowed loopback
	KindExpired      Kind = "expired_url"  // 403 on a signed URL
	KindHTTP5xx      Kind = "http_5xx"
	KindNotFound     Kind = "http_404"
	KindTooLarge     Kind = "too_large"
	KindTLS          Kind = "invalid_tls"
	KindBadPack      Kind = "bad_pack"
	KindBadRecipe    Kind = "bad_recipe"
	KindInlineParts  Kind = "inline_chunks"
	KindInlineHash   Kind = "inline_hash"
	KindOther        Kind = "other"
)

// Error is a failed delivery.
type Error struct {
	Kind     Kind
	Detail   string
	Err      error
	Reason   string // for KindWrongOrigin from CheckOrigin: which rule refused (Reason* constants)
	Redirect bool   // KindWrongOrigin caused by a redirect (a cached copy may exist, unlike a refused announcement)
}

// ClientMust returns the actions the client must take after this failure.
func (e *Error) ClientMust() []string {
	if e.Kind == KindWrongOrigin && e.Redirect {
		return []string{DropDownload, KeepCached, KeepPlaying}
	}
	return ClientMust(e.Kind)
}

func (e *Error) Error() string {
	s := "fetch: " + string(e.Kind)
	if e.Detail != "" {
		s += ": " + e.Detail
	}
	if e.Err != nil {
		s += ": " + e.Err.Error()
	}
	return s
}

func (e *Error) Unwrap() error { return e.Err }

func fail(k Kind, format string, a ...any) *Error {
	return &Error{Kind: k, Detail: fmt.Sprintf(format, a...)}
}

// Client actions a failure calls for (the vocabulary of faults.json `client_must`).
const (
	DropDownload    = "drop_download"
	KeepCached      = "keep_cached"
	KeepPlaying     = "keep_playing"
	NoConsentPrompt = "no_consent_prompt"
	LogOnly         = "log_only"
	FallbackBuiltin = "fallback_builtin"
)

// ClientMust returns the actions a client must take after a failure of kind k, as listed in
// conformance/faults.json. keep_cached is omitted where the case lists it as irrelevant (there
// is no cached copy to keep when the origin itself is refused); callers apply the policy:
// discard the bytes, leave the cache and the running session alone, never prompt for unverified content.
func ClientMust(k Kind) []string {
	base := []string{DropDownload, KeepPlaying}
	switch k {
	case KindSlow:
		return []string{DropDownload, KeepCached, KeepPlaying, FallbackBuiltin}
	case KindWrongHash, KindBadPack, KindInlineHash:
		return []string{DropDownload, KeepCached, KeepPlaying, NoConsentPrompt}
	case KindWrongOrigin, KindHTTPOrigin:
		return []string{DropDownload, KeepPlaying, FallbackBuiltin}
	case KindExpired:
		return []string{DropDownload, KeepCached, KeepPlaying, LogOnly}
	case KindTLS:
		return []string{DropDownload, KeepPlaying, FallbackBuiltin}
	case KindBadRecipe:
		return []string{DropDownload, KeepPlaying, LogOnly}
	case KindTruncated, KindSizeMismatch, KindHTTP5xx, KindNotFound, KindTooLarge, KindInlineParts:
		return []string{DropDownload, KeepCached, KeepPlaying}
	}
	return base
}
