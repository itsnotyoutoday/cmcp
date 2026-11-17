package conform

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"

	"github.com/itsnotyoutoday/cmcp/sdks/go/fetch"
	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
)

func init() { register("signatures.json", runSignatures) }

func testKey(name string) ed25519.PrivateKey {
	seed := sha256.Sum256([]byte("cmcp conformance test key: " + name))
	return ed25519.NewKeyFromSeed(seed[:])
}

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

type sigVector struct {
	Name   string        `json:"name"`
	Desc   string        `json:"desc"`
	SHA256 string        `json:"sha256"`
	Sig    msg.Signature `json:"sig"`
	Valid  bool          `json:"valid"`
}

type trustStep struct {
	Host        string         `json:"host"`
	PackID      string         `json:"pack_id"`
	SHA256      string         `json:"sha256"`
	Sig         *msg.Signature `json:"sig,omitempty"`
	Accept      bool           `json:"accept,omitempty"`
	Expect      string         `json:"expect"`
	NeedsPrompt bool           `json:"needs_prompt"`
}

type trustScenario struct {
	Name   string      `json:"name"`
	Desc   string      `json:"desc"`
	Pinned []string    `json:"pinned_keys,omitempty"`
	Steps  []trustStep `json:"steps"`
}

// GenerateSignatures produces conformance/signatures.json: Ed25519 signature vectors (spec 8.8)
// and trust-on-first-use scenarios. Keys derive from fixed seeds (sha256 of a label), so the file
// is reproducible: go run ./cmd/cmcp-conform -gen-signatures > ../../conformance/signatures.json
func GenerateSignatures() ([]byte, error) {
	k1, k2 := testKey("official"), testKey("third party")
	pub := func(k ed25519.PrivateKey) string { return b64(k.Public().(ed25519.PublicKey)) }
	sum := func(s string) (string, []byte) { d := sha256.Sum256([]byte(s)); return hex.EncodeToString(d[:]), d[:] }
	hexA, rawA := sum("pack A bytes")
	hexB, _ := sum("pack B bytes")
	sign := func(k ed25519.PrivateKey, msg []byte) string { return b64(ed25519.Sign(k, msg)) }
	good := msg.Signature{Alg: "ed25519", Key: pub(k1), Sig: sign(k1, rawA)}
	var vecs []sigVector
	add := func(name, desc, sha string, s msg.Signature, valid bool) {
		vecs = append(vecs, sigVector{name, desc, sha, s, valid})
	}
	add("valid", "A signature over the 32 raw digest bytes by the key it names.", hexA, good, true)
	add("signature-over-hex-text", "Signing the 64 hex characters instead of the 32 raw bytes is wrong.", hexA, msg.Signature{Alg: "ed25519", Key: pub(k1), Sig: sign(k1, []byte(hexA))}, false)
	add("other-digest", "A valid signature of pack A presented for pack B's digest.", hexB, good, false)
	add("other-key", "The signature is by key 1 but the entry names key 2.", hexA, msg.Signature{Alg: "ed25519", Key: pub(k2), Sig: good.Sig}, false)
	flipped := ed25519.Sign(k1, rawA)
	flipped[0] ^= 1
	add("flipped-bit", "One bit of the signature changed.", hexA, msg.Signature{Alg: "ed25519", Key: pub(k1), Sig: b64(flipped)}, false)
	add("short-signature", "A 63-byte signature.", hexA, msg.Signature{Alg: "ed25519", Key: pub(k1), Sig: b64(ed25519.Sign(k1, rawA)[:63])}, false)
	add("short-key", "A 31-byte public key.", hexA, msg.Signature{Alg: "ed25519", Key: b64(k1.Public().(ed25519.PublicKey)[:31]), Sig: good.Sig}, false)
	add("not-base64", "The signature is not base64.", hexA, msg.Signature{Alg: "ed25519", Key: pub(k1), Sig: "!!!not base64!!!"}, false)
	add("unsupported-alg", "Only ed25519 is defined in v1.", hexA, msg.Signature{Alg: "rsa", Key: pub(k1), Sig: good.Sig}, false)
	add("bad-digest-length", "A digest that is not 32 bytes of hex.", "abcd", good, false)
	signedBy := func(k ed25519.PrivateKey, raw []byte) *msg.Signature {
		return &msg.Signature{Alg: "ed25519", Key: pub(k), Sig: sign(k, raw)}
	}
	_, rawB := sum("pack B bytes")
	scen := []trustScenario{
		{Name: "pinned-official-skips-the-prompt", Desc: "A valid signature by a key pinned in the client needs no prompt.", Pinned: []string{pub(k1)},
			Steps: []trustStep{{Host: "game.example", PackID: "fspace-std", SHA256: hexA, Sig: signedBy(k1, rawA), Expect: string(fetch.TrustPinned)}}},
		{Name: "tofu-first-then-same-then-changed", Desc: "The first key seen per (host, pack id) is recorded once the player accepts; the same key later is quiet; a different key prompts again.",
			Steps: []trustStep{
				{Host: "game.example", PackID: "p", SHA256: hexA, Sig: signedBy(k2, rawA), Accept: true, Expect: string(fetch.TrustTOFUFirst), NeedsPrompt: true},
				{Host: "game.example", PackID: "p", SHA256: hexB, Sig: signedBy(k2, rawB), Expect: string(fetch.TrustTOFUSame)},
				{Host: "game.example", PackID: "p", SHA256: hexB, Sig: signedBy(k1, rawB), Expect: string(fetch.TrustKeyChanged), NeedsPrompt: true},
			}},
		{Name: "records-are-per-host-and-pack", Desc: "A key recorded for one host or pack id says nothing about another.",
			Steps: []trustStep{
				{Host: "a.example", PackID: "p", SHA256: hexA, Sig: signedBy(k2, rawA), Accept: true, Expect: string(fetch.TrustTOFUFirst), NeedsPrompt: true},
				{Host: "b.example", PackID: "p", SHA256: hexA, Sig: signedBy(k1, rawA), Expect: string(fetch.TrustTOFUFirst), NeedsPrompt: true},
				{Host: "a.example", PackID: "q", SHA256: hexA, Sig: signedBy(k1, rawA), Expect: string(fetch.TrustTOFUFirst), NeedsPrompt: true},
			}},
		{Name: "unsigned-always-prompts", Desc: "An unsigned pack is allowed but always prompts at first use.",
			Steps: []trustStep{{Host: "game.example", PackID: "p", SHA256: hexA, Expect: string(fetch.TrustUnsigned), NeedsPrompt: true}}},
		{Name: "invalid-signature-is-never-offered", Desc: "A present but wrong signature rejects the pack: no prompt.",
			Steps: []trustStep{{Host: "game.example", PackID: "p", SHA256: hexA, Sig: signedBy(k1, rawB), Expect: string(fetch.TrustInvalid)}}},
	}
	out := map[string]any{
		"description": "Ed25519 pack signatures and trust rules (spec 8.8). 'vectors': does sig verify over the 32 raw bytes of the digest 'sha256'. 'trust': per scenario, a keyring (with 'pinned_keys') is asked for each step in order; 'accept' records the key after the check (the player consented); 'expect' is the trust status and 'needs_prompt' whether first use asks the player. Keys derive from sha256('cmcp conformance test key: <label>') as the Ed25519 seed; regenerate with go run ./cmd/cmcp-conform -gen-signatures.",
		"vectors":     vecs,
		"trust":       scen,
	}
	return json.MarshalIndent(out, "", " ")
}

func runSignatures(root string, raw []byte, rep *Report) {
	var f struct {
		Vectors []sigVector     `json:"vectors"`
		Trust   []trustScenario `json:"trust"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	for _, v := range f.Vectors {
		err := fetch.VerifySignature(v.SHA256, v.Sig)
		rep.Check("sig:"+v.Name, (err == nil) == v.Valid, "verify err=%v, want valid=%v", err, v.Valid)
	}
	for _, sc := range f.Trust {
		kr := fetch.NewKeyring(sc.Pinned...)
		ok, detail := true, ""
		for i, st := range sc.Steps {
			ref := msg.PackRef{ID: st.PackID, SHA256: st.SHA256, Sig: st.Sig}
			got := kr.Check(st.Host, ref)
			if string(got) != st.Expect || fetch.NeedsPrompt(got) != st.NeedsPrompt {
				ok, detail = false, "step "+string(rune('1'+i))+": got "+string(got)
				break
			}
			if st.Accept {
				kr.Accept(st.Host, ref)
			}
		}
		rep.Check("trust:"+sc.Name, ok, "%s", detail)
	}
}
