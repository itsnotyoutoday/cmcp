package fetch

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"sync"

	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
)

// VerifySignature checks an Ed25519 signature (spec 8.8): sig is over the 32 raw bytes of the
// pack's SHA-256 digest (not over the hex text), key is the signer's public key, both base64.
func VerifySignature(sha256hex string, s msg.Signature) error {
	if s.Alg != "ed25519" {
		return errors.New("fetch: unsupported signature algorithm " + s.Alg)
	}
	digest, err := hex.DecodeString(sha256hex)
	if err != nil || len(digest) != 32 {
		return errors.New("fetch: bad sha256")
	}
	pub, err := base64.StdEncoding.DecodeString(s.Key)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return errors.New("fetch: bad public key")
	}
	sig, err := base64.StdEncoding.DecodeString(s.Sig)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return errors.New("fetch: bad signature encoding")
	}
	if !ed25519.Verify(ed25519.PublicKey(pub), digest, sig) {
		return errors.New("fetch: signature does not verify")
	}
	return nil
}

// SignDigest signs a pack digest (tools and tests).
func SignDigest(priv ed25519.PrivateKey, sha256hex string) (msg.Signature, error) {
	digest, err := hex.DecodeString(sha256hex)
	if err != nil || len(digest) != 32 {
		return msg.Signature{}, errors.New("fetch: bad sha256")
	}
	pub := priv.Public().(ed25519.PublicKey)
	return msg.Signature{Alg: "ed25519", Key: base64.StdEncoding.EncodeToString(pub),
		Sig: base64.StdEncoding.EncodeToString(ed25519.Sign(priv, digest))}, nil
}

// Trust status of a pack's signature.
type Trust string

// Trust results.
const (
	TrustUnsigned   Trust = "unsigned"    // allowed, always prompts at first use
	TrustPinned     Trust = "pinned"      // valid signature from a key pinned in the client: skip the prompt
	TrustTOFUFirst  Trust = "tofu_first"  // valid, first key seen for (host, pack id): recorded; prompt
	TrustTOFUSame   Trust = "tofu_same"   // valid, same key as recorded
	TrustKeyChanged Trust = "key_changed" // valid signature but a different key than recorded: prompt again
	TrustInvalid    Trust = "invalid"     // signature present and wrong: reject the pack, never prompt
)

// Keyring holds the keys pinned in the client and the trust-on-first-use records.
type Keyring struct {
	mu     sync.Mutex
	pinned map[string]bool   // base64 public keys of official signers
	tofu   map[string]string // host + "\x00" + packid -> base64 key
}

// NewKeyring returns a keyring with the given pinned public keys (base64).
func NewKeyring(pinned ...string) *Keyring {
	k := &Keyring{pinned: map[string]bool{}, tofu: map[string]string{}}
	for _, p := range pinned {
		k.pinned[p] = true
	}
	return k
}

// Load restores TOFU records (host\x00id -> key), for a persistent store.
func (k *Keyring) Load(records map[string]string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	for a, b := range records {
		k.tofu[a] = b
	}
}

// Records returns a copy of the TOFU records.
func (k *Keyring) Records() map[string]string {
	k.mu.Lock()
	defer k.mu.Unlock()
	out := make(map[string]string, len(k.tofu))
	for a, b := range k.tofu {
		out[a] = b
	}
	return out
}

// Check classifies the signature of an announced pack (after the hash check). An invalid
// signature is TrustInvalid whatever else holds. A TOFU first sight is recorded only by Accept.
func (k *Keyring) Check(host string, ref msg.PackRef) Trust {
	if ref.Sig == nil {
		return TrustUnsigned
	}
	if VerifySignature(ref.SHA256, *ref.Sig) != nil {
		return TrustInvalid
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.pinned[ref.Sig.Key] {
		return TrustPinned
	}
	rec, ok := k.tofu[tofuKey(host, ref.ID)]
	switch {
	case !ok:
		return TrustTOFUFirst
	case rec == ref.Sig.Key:
		return TrustTOFUSame
	}
	return TrustKeyChanged
}

// Accept records the key of a pack the player consented to (TOFU).
func (k *Keyring) Accept(host string, ref msg.PackRef) {
	if ref.Sig == nil {
		return
	}
	k.mu.Lock()
	k.tofu[tofuKey(host, ref.ID)] = ref.Sig.Key
	k.mu.Unlock()
}

func tofuKey(host, id string) string { return strings.ToLower(host) + "\x00" + id }

// NeedsPrompt says whether first use requires the consent prompt (spec 8.8): never for a
// pinned official signature, always for unsigned or a first/changed TOFU key; an invalid
// signature is never offered for consent (the pack is rejected).
func NeedsPrompt(t Trust) bool { return t != TrustPinned && t != TrustTOFUSame && t != TrustInvalid }
