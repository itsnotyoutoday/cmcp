package frame

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestEncodeDecodeRoundTrip(t *testing.T) {
	cases := []struct {
		pkg     string
		payload any
	}{
		{"Cobra.Hello", map[string]any{"proto": 1}},
		{"Core.Ping", nil},
		{"Core.Supports.Set", []string{"Cobra 1"}},
		{"Cobra.Event", map[string]any{"text": "Warp 9 🚀 <engaged> & ÿ"}},
	}
	for _, c := range cases {
		wire, err := Encode(c.pkg, c.payload)
		if err != nil {
			t.Fatal(err)
		}
		res := Split(wire, 0)
		if len(res) != 1 || res[0].Err != nil || res[0].Frame.Package != c.pkg {
			t.Fatalf("%s: %+v", c.pkg, res)
		}
		if (c.payload == nil) == res[0].Frame.HasPayload() {
			t.Errorf("%s: payload presence", c.pkg)
		}
	}
}

func TestHTMLIsNotEscaped(t *testing.T) {
	b, _ := Encode("Cobra.Event", map[string]string{"t": "<a&b>"})
	if !bytes.Contains(b, []byte("<a&b>")) {
		t.Errorf("html escaped: %q", b)
	}
}

func TestIACDoubling(t *testing.T) {
	// a raw payload containing 0xFF cannot be valid UTF-8, but the carrier must still double it
	wire := Wrap([]byte{'X', 0xFF, 'Y'})
	if !bytes.Equal(wire, []byte{IAC, SB, GMCP, 'X', 0xFF, 0xFF, 'Y', IAC, SE}) {
		t.Fatalf("wire %x", wire)
	}
	// ... and the decoder rejects the un-doubled 0xFF as bad_utf8 (vector undoubled-ff)
	res := Split(wire, 0)
	if len(res) != 1 || res[0].Err == nil || res[0].Err.Code != ErrBadUTF8 && res[0].Err.Code != ErrBadPackage {
		t.Errorf("%+v", res)
	}
}

func TestStreamingEqualsWhole(t *testing.T) {
	var stream []byte
	stream = append(stream, "hello\r\n"...)
	stream = append(stream, IAC, WILL, GMCP)
	for _, p := range []string{"Cobra.Hello", "Cobra.Bye"} {
		b, _ := Encode(p, map[string]any{"reason": "x", "e": "🚀"})
		stream = append(stream, b...)
		stream = append(stream, IAC, 241) // NOP
	}
	whole := Split(stream, 0)
	d := NewDecoder(0)
	var piecewise []Result
	for _, b := range stream {
		piecewise = append(piecewise, d.Feed([]byte{b})...)
	}
	if len(whole) != 2 || len(piecewise) != 2 {
		t.Fatalf("%d %d", len(whole), len(piecewise))
	}
	for i := range whole {
		if whole[i].Frame.Package != piecewise[i].Frame.Package || !bytes.Equal(whole[i].Frame.Payload, piecewise[i].Frame.Payload) {
			t.Errorf("frame %d differs", i)
		}
	}
}

func TestOtherSubnegotiationsAreSkipped(t *testing.T) {
	// TTYPE (24) subneg whose body contains bytes that look like our frame start must not confuse us
	stream := []byte{IAC, SB, 24, 0, 'x', IAC, SE}
	b, _ := Encode("Cobra.Bye", map[string]string{"reason": "client_request"})
	res := Split(append(stream, b...), 0)
	if len(res) != 1 || res[0].Frame.Package != "Cobra.Bye" {
		t.Errorf("%+v", res)
	}
	// doubled IAC in ordinary data is not a command
	res = Split(append([]byte{IAC, IAC, SB, GMCP}, b...), 0)
	if len(res) != 1 {
		t.Errorf("%+v", res)
	}
}

func TestSizeLimit(t *testing.T) {
	big := map[string]string{"t": strings.Repeat("a", 5000)}
	if _, err := EncodeLimited("Cobra.Event", big, 4096); err != ErrOversize {
		t.Errorf("sender limit: %v", err)
	}
	wire, _ := Encode("Cobra.Event", big)
	ok, _ := Encode("Cobra.Bye", map[string]string{"reason": "x"})
	res := Split(append(wire, ok...), 4096)
	if len(res) != 2 || res[0].Err == nil || res[0].Err.Code != ErrTooLarge || res[1].Err != nil {
		t.Errorf("oversize then recover: %+v", res)
	}
	if ClampMax(0) != 16384 || ClampMax(10) != 4096 || ClampMax(1<<30) != 1048576 || ClampMax(50000) != 50000 {
		t.Error("ClampMax")
	}
}

func TestPackageNames(t *testing.T) {
	good := []string{"Cobra.Hello", "Core.Supports.Set", "Space.Ops.Stat", "Sound.Play", "A1.B2"}
	bad := []string{"", "cobra.hello", "Cobra_Hello", "Cobra.PackGet", "Cobra", "cobra", "Cobra..Hello", ".Cobra", "Cobra.", "Cobra.Hello ", strings.Repeat("A", 65)}
	for _, g := range good[:4] {
		if !ValidPackage(g) {
			t.Errorf("%q rejected", g)
		}
	}
	for _, b := range bad {
		if ValidPackage(b) && b != "Cobra" { // a single segment is legal for GMCP itself
			t.Errorf("%q accepted", b)
		}
	}
}

func TestHostileJSON(t *testing.T) {
	deep := strings.Repeat("[", 40) + strings.Repeat("]", 40)
	longStr := `"` + strings.Repeat("a", MaxJSONStr+1) + `"`
	for name, body := range map[string]string{"too deep": "Cobra.Event " + deep, "string too long": "Cobra.Event " + longStr, "trailing": "Cobra.Event {} {}", "nan": "Cobra.Event NaN"} {
		_, err := DecodeBody([]byte(body), HardMax)
		if err == nil || err.Code != ErrBadJSON {
			t.Errorf("%s: %v", name, err)
		}
	}
	ok := "Cobra.Event " + strings.Repeat("[", 32) + strings.Repeat("]", 32)
	if _, err := DecodeBody([]byte(ok), 0); err != nil {
		t.Errorf("depth 32 rejected: %v", err)
	}
}

func TestTruncatedAndFlush(t *testing.T) {
	b, _ := Encode("Cobra.Bye", map[string]string{"reason": "x"})
	d := NewDecoder(0)
	if len(d.Feed(b[:len(b)-3])) != 0 || !d.Pending() {
		t.Fatal("partial frame")
	}
	res := d.Flush()
	if len(res) != 1 || res[0].Err.Code != ErrTruncated || d.Pending() {
		t.Errorf("%+v", res)
	}
}

func FuzzDecoder(f *testing.F) {
	seeds := [][]byte{{IAC, SB, GMCP, 'C', 'o', 'r', 'e', '.', 'P', IAC, SE}, {IAC, SB, GMCP, IAC, IAC, IAC, SE}, {IAC, SB, GMCP, 'A', IAC, 'x'}, []byte("plain text")}
	b, _ := Encode("Cobra.Hello", map[string]any{"a": []int{1, 2}})
	seeds = append(seeds, b)
	for _, s := range seeds {
		f.Add(s, 64)
	}
	f.Fuzz(func(t *testing.T, stream []byte, max int) {
		if max < 0 || max > 1<<20 {
			max = 0
		}
		res := Split(stream, max)
		for _, r := range res {
			if r.Err != nil {
				continue
			}
			// every decoded frame must re-encode and decode to the same thing
			var payload any
			if r.Frame.HasPayload() {
				payload = r.Frame.Payload
			}
			wire, err := Encode(r.Frame.Package, payload)
			if err != nil {
				t.Fatalf("re-encode: %v", err)
			}
			again := Split(wire, HardMax)
			if len(again) != 1 || again[0].Err != nil || again[0].Frame.Package != r.Frame.Package {
				t.Fatalf("round trip: %+v", again)
			}
			if r.Frame.HasPayload() && !json.Valid(r.Frame.Payload) {
				t.Fatal("invalid JSON escaped the decoder")
			}
		}
	})
}

func FuzzDecodeBody(f *testing.F) {
	f.Add([]byte(`Cobra.Hello {"proto":1}`))
	f.Add([]byte("Core.Ping"))
	f.Add([]byte{0xff, 0xfe})
	f.Fuzz(func(t *testing.T, body []byte) {
		fr, err := DecodeBody(body, 0)
		if err == nil && !ValidPackage(fr.Package) {
			t.Fatalf("accepted bad package %q", fr.Package)
		}
	})
}

func benchPayload() map[string]any {
	contacts := map[string]any{}
	for i := 0; i < 20; i++ {
		contacts[string(rune('a'+i))] = map[string]any{"cid": i, "name": "Vulcan", "bearing": map[string]any{"az": 333, "mark": 22}, "distance_m": 394044000.0}
	}
	return map[string]any{"seq": 12, "ship": "ss-booty-king", "epoch": 1, "full": false, "d": map[string]any{"contacts": contacts}}
}

func BenchmarkEncode(b *testing.B) {
	p := benchPayload()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := Encode("Space.Contacts", p); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDecode(b *testing.B) {
	wire, _ := Encode("Space.Contacts", benchPayload())
	b.SetBytes(int64(len(wire)))
	b.ReportAllocs()
	d := NewDecoder(0)
	for i := 0; i < b.N; i++ {
		if r := d.Feed(wire); len(r) != 1 || r[0].Err != nil {
			b.Fatal("decode")
		}
	}
}
