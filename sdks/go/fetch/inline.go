package fetch

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
)

// Inline transfer limits (spec 8.3).
const (
	MaxInlineBytes = 128 << 10
	MaxChunkRaw    = 12288
	MaxParts       = 64
	PartTimeout    = 30 * time.Second
	ChunkInterval  = 50 * time.Millisecond // the server's pacing
)

// Inline reassembles one inline pack transfer (Cobra.Pack.Data chunks) and verifies it.
// Not safe for concurrent use. One transfer runs at a time per connection (the caller keeps one).
type Inline struct {
	ref     msg.PackRef
	parts   int
	got     map[int][]byte
	bytes   int
	last    time.Time
	maxBody int
	done    bool
}

// NewInline starts a transfer for a pack entry. maxChunk is the largest raw chunk to accept
// (derive it from the negotiated max; 0 = 12288).
func NewInline(ref msg.PackRef, now time.Time, maxChunk int) (*Inline, error) {
	if ref.Size < 1 || ref.Size > MaxInlineBytes {
		return nil, fail(KindTooLarge, "inline pack of %d bytes (max %d)", ref.Size, MaxInlineBytes)
	}
	if maxChunk <= 0 || maxChunk > MaxChunkRaw {
		maxChunk = MaxChunkRaw
	}
	return &Inline{ref: ref, got: map[int][]byte{}, last: now, maxBody: maxChunk}, nil
}

// Add feeds one chunk. When the last part arrives and the transfer is complete it returns the
// verified bytes. Any violation ends the transfer: the caller sends Cobra.Pack.Cancel and
// discards (vectors inline-missing-part, inline-hash-mismatch).
func (in *Inline) Add(now time.Time, d *msg.PackData) ([]byte, error) {
	if in.done {
		return nil, fail(KindInlineParts, "transfer already finished")
	}
	if d.SHA256 != in.ref.SHA256 || d.ID != in.ref.ID || d.Version != in.ref.Version {
		return nil, in.abort(KindInlineParts, "chunk for another pack")
	}
	if d.Parts < 1 || d.Parts > MaxParts || d.Part < 1 || d.Part > d.Parts {
		return nil, in.abort(KindInlineParts, "part %d of %d", d.Part, d.Parts)
	}
	if in.parts == 0 {
		in.parts = d.Parts
	} else if in.parts != d.Parts {
		return nil, in.abort(KindInlineParts, "parts changed from %d to %d", in.parts, d.Parts)
	}
	raw, err := base64.StdEncoding.DecodeString(d.Data)
	if err != nil {
		return nil, in.abort(KindInlineParts, "bad base64")
	}
	if len(raw) > in.maxBody {
		return nil, in.abort(KindTooLarge, "chunk of %d bytes", len(raw))
	}
	if prev, dup := in.got[d.Part]; dup {
		if string(prev) != string(raw) {
			return nil, in.abort(KindInlineParts, "part %d repeated with different data", d.Part)
		}
		return nil, nil
	}
	in.bytes += len(raw)
	if in.bytes > in.ref.Size {
		return nil, in.abort(KindSizeMismatch, "more than the announced %d bytes", in.ref.Size)
	}
	in.got[d.Part] = raw
	in.last = now
	if len(in.got) < in.parts {
		return nil, nil
	}
	out := make([]byte, 0, in.ref.Size)
	for i := 1; i <= in.parts; i++ {
		out = append(out, in.got[i]...)
	}
	in.done = true
	if len(out) != in.ref.Size {
		return nil, fail(KindSizeMismatch, "reassembled %d bytes, announced %d", len(out), in.ref.Size)
	}
	sum := sha256.Sum256(out)
	if hex.EncodeToString(sum[:]) != in.ref.SHA256 {
		return nil, fail(KindInlineHash, "reassembled bytes do not match the announced sha256")
	}
	return out, nil
}

func (in *Inline) abort(k Kind, format string, a ...any) *Error {
	in.done = true
	in.got = nil
	return fail(k, format, a...)
}

// Expired reports whether a part is overdue (30 s without progress): cancel and discard.
func (in *Inline) Expired(now time.Time) bool {
	return !in.done && now.Sub(in.last) >= PartTimeout
}

// Cancel marks the transfer finished and drops the bytes; it returns the message to send.
func (in *Inline) Cancel() msg.PackCancel {
	in.done = true
	in.got = nil
	return msg.PackCancel{ID: in.ref.ID, SHA256: in.ref.SHA256}
}

// ChunkPlan splits data for a server: raw chunks of at most chunk bytes (<= 12288) and an error
// when the pack would need more than 64 parts or exceeds 128 KiB. Used by tests and by servers in Go.
func ChunkPlan(data []byte, chunk int) ([][]byte, error) {
	if chunk <= 0 || chunk > MaxChunkRaw {
		chunk = MaxChunkRaw
	}
	if len(data) > MaxInlineBytes {
		return nil, fail(KindTooLarge, "%d bytes", len(data))
	}
	var out [][]byte
	for i := 0; i < len(data); i += chunk {
		end := i + chunk
		if end > len(data) {
			end = len(data)
		}
		out = append(out, data[i:end])
	}
	if len(out) > MaxParts {
		return nil, fail(KindTooLarge, "%d parts", len(out))
	}
	return out, nil
}
