package svgconv

import (
	"bytes"
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// The output document is built as an ordered tree so key order is stable.

type kv struct {
	K string
	V any
}

// Obj is an ordered JSON object.
type Obj []kv

// Set appends a key (callers never repeat keys).
func (o *Obj) Set(k string, v any) { *o = append(*o, kv{k, v}) }

// Get returns the value of key k.
func (o Obj) Get(k string) (any, bool) {
	for _, e := range o {
		if e.K == k {
			return e.V, true
		}
	}
	return nil, false
}

// Num is a number written with at most 3 decimals.
type Num float64

// Prec is a number written with at most 6 decimals (transform factors).
type Prec float64

func fmtFloat(v float64, prec int) string {
	s := strconv.FormatFloat(v, 'f', prec, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(s, "0")
		s = strings.TrimSuffix(s, ".")
	}
	if s == "-0" || s == "" {
		s = "0"
	}
	return s
}

func fmtNum(v float64) string { return fmtFloat(v, 3) }

func compact(b *bytes.Buffer, v any) {
	switch x := v.(type) {
	case Obj:
		b.WriteByte('{')
		for i, e := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			writeString(b, e.K)
			b.WriteByte(':')
			compact(b, e.V)
		}
		b.WriteByte('}')
	case []any:
		b.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			compact(b, e)
		}
		b.WriteByte(']')
	case string:
		writeString(b, x)
	case Num:
		b.WriteString(fmtFloat(float64(x), 3))
	case Prec:
		b.WriteString(fmtFloat(float64(x), 6))
	case int:
		b.WriteString(strconv.Itoa(x))
	case bool:
		if x {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case nil:
		b.WriteString("null")
	default:
		panic("svgconv: unsupported value in output tree")
	}
}

func writeString(b *bytes.Buffer, s string) {
	var t bytes.Buffer
	enc := json.NewEncoder(&t)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	b.Write(bytes.TrimRight(t.Bytes(), "\n"))
}

func isScalar(v any) bool {
	switch v.(type) {
	case Obj, []any:
		return false
	}
	return true
}

func pretty(b *bytes.Buffer, v any, ind int) {
	var c bytes.Buffer
	compact(&c, v)
	const width = 96
	if c.Len()+ind*2 <= width {
		b.Write(c.Bytes())
		return
	}
	pad := strings.Repeat("  ", ind+1)
	switch x := v.(type) {
	case Obj:
		b.WriteString("{\n")
		for i, e := range x {
			b.WriteString(pad)
			writeString(b, e.K)
			b.WriteString(": ")
			pretty(b, e.V, ind+1)
			if i < len(x)-1 {
				b.WriteByte(',')
			}
			b.WriteByte('\n')
		}
		b.WriteString(strings.Repeat("  ", ind) + "}")
	case []any:
		allScalar := true
		for _, e := range x {
			if !isScalar(e) {
				allScalar = false
				break
			}
		}
		b.WriteString("[")
		if allScalar {
			// wrap scalars to the width
			b.WriteString("\n" + pad)
			col := len(pad)
			for i, e := range x {
				var t bytes.Buffer
				compact(&t, e)
				if i > 0 {
					b.WriteByte(',')
					col++
					if col+t.Len()+1 > width {
						b.WriteString("\n" + pad)
						col = len(pad)
					} else {
						b.WriteByte(' ')
						col++
					}
				}
				b.Write(t.Bytes())
				col += t.Len()
			}
			b.WriteString("\n" + strings.Repeat("  ", ind) + "]")
			return
		}
		b.WriteString("\n")
		for i, e := range x {
			b.WriteString(pad)
			pretty(b, e, ind+1)
			if i < len(x)-1 {
				b.WriteByte(',')
			}
			b.WriteByte('\n')
		}
		b.WriteString(strings.Repeat("  ", ind) + "]")
	default:
		b.Write(c.Bytes())
	}
}

// Marshal writes the tree as readable, deterministic JSON ending in a newline.
func Marshal(v any) []byte {
	var b bytes.Buffer
	pretty(&b, v, 0)
	b.WriteByte('\n')
	return b.Bytes()
}

// MarshalCompact writes the tree on one line.
func MarshalCompact(v any) []byte {
	var b bytes.Buffer
	compact(&b, v)
	return b.Bytes()
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
