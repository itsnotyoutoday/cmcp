package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Pack signatures (spec 8.8): sig = Ed25519 signature over the 32 raw bytes of the pack's SHA-256 digest;
// "key" is the signer's public key; both are standard base64. The sidecar file <pack>.sig holds
// {"alg":"ed25519","key":"<b64>","sig":"<b64>"}, which is the packref "sig" member verbatim.

type keyFile struct {
	Alg     string `json:"alg"`
	Public  string `json:"public"`
	Private string `json:"private"` // base64 of the 32-byte seed
}

func loadKey(path string) (ed25519.PrivateKey, ed25519.PublicKey, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	var kf keyFile
	if err := json.Unmarshal(b, &kf); err != nil || kf.Alg != "ed25519" {
		return nil, nil, fmt.Errorf("%s is not an ed25519 key file", path)
	}
	seed, err := base64.StdEncoding.DecodeString(kf.Private)
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, nil, fmt.Errorf("%s: bad private seed", path)
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	if kf.Public != base64.StdEncoding.EncodeToString(pub) {
		return nil, nil, fmt.Errorf("%s: public key does not match the private seed", path)
	}
	return priv, pub, nil
}

func signDigest(priv ed25519.PrivateKey, shaHex string) (Sig, error) {
	dig, err := hex.DecodeString(shaHex)
	if err != nil || len(dig) != 32 {
		return Sig{}, fmt.Errorf("bad digest")
	}
	pub := priv.Public().(ed25519.PublicKey)
	return Sig{Alg: "ed25519", Key: base64.StdEncoding.EncodeToString(pub), Sig: base64.StdEncoding.EncodeToString(ed25519.Sign(priv, dig))}, nil
}

func cmdKeygen(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("keygen", flag.ContinueOnError)
	name := fs.String("out", defaultKeyPath(), "key file to write (mode 0600); the default is outside any repository")
	force := fs.Bool("force", false, "overwrite an existing file")
	inRepo := fs.Bool("allow-in-repo", false, "allow a key file inside a git work tree (do not)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !*inRepo {
		if err := refuseInRepo(*name); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(*name), 0o700); err != nil {
		return err
	}
	seed := make([]byte, ed25519.SeedSize)
	if _, err := rand.Read(seed); err != nil {
		return err
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pub := base64.StdEncoding.EncodeToString(priv.Public().(ed25519.PublicKey))
	b, _ := json.MarshalIndent(keyFile{"ed25519", pub, base64.StdEncoding.EncodeToString(seed)}, "", " ")
	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if *force {
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	f, err := os.OpenFile(*name, flags, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(append(b, '\n')); err != nil {
		return err
	}
	fmt.Fprintf(out, "wrote %s\npublic key (pin this in the client): %s\n", *name, pub)
	return nil
}

func cmdSign(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("sign", flag.ContinueOnError)
	key := fs.String("key", "", "key file made by `cmcp-host keygen`")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *key == "" || fs.NArg() == 0 {
		return fmt.Errorf("usage: cmcp-host sign -key KEYFILE PACKFILE...")
	}
	priv, _, err := loadKey(*key)
	if err != nil {
		return err
	}
	for _, p := range fs.Args() {
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		sum := sha256hex(data)
		sg, _ := signDigest(priv, sum)
		b, _ := json.MarshalIndent(sg, "", " ")
		if err := os.WriteFile(p+".sig", append(b, '\n'), 0o644); err != nil {
			return err
		}
		fmt.Fprintf(out, "%s  sha256 %s  -> %s.sig\n", p, sum, p)
	}
	return nil
}

type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

func cmdVerify(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	var pins multiFlag
	fs.Var(&pins, "pin", "pinned public key (base64); repeatable. Without it any valid signature passes and the key is reported")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return fmt.Errorf("usage: cmcp-host verify [-pin KEY]... PACKFILE...")
	}
	bad := 0
	for _, p := range fs.Args() {
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		sb, err := os.ReadFile(p + ".sig")
		if err != nil {
			fmt.Fprintf(out, "FAIL %s: no signature file %s.sig\n", p, p)
			bad++
			continue
		}
		var sg Sig
		if err := json.Unmarshal(sb, &sg); err != nil {
			fmt.Fprintf(out, "FAIL %s: signature file is not JSON\n", p)
			bad++
			continue
		}
		if err := verifySig(sg, sha256hex(data)); err != nil {
			fmt.Fprintf(out, "FAIL %s: %v\n", p, err)
			bad++
			continue
		}
		status := "valid (key not pinned: TOFU)"
		if len(pins) > 0 {
			pinned := false
			for _, k := range pins {
				if k == sg.Key {
					pinned = true
				}
			}
			if !pinned {
				fmt.Fprintf(out, "FAIL %s: signature is valid but key %s is not pinned\n", p, sg.Key)
				bad++
				continue
			}
			status = "valid, pinned key"
		}
		fmt.Fprintf(out, "ok   %s: %s key=%s\n", p, status, sg.Key)
	}
	if bad > 0 {
		return fmt.Errorf("%d file(s) failed", bad)
	}
	return nil
}

func defaultKeyPath() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = os.TempDir()
	}
	return filepath.Join(d, "cmcp-host", "signing.key")
}

// refuseInRepo returns an error if path lies inside a git work tree: signing keys never belong in a repository.
func refuseInRepo(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	for d := filepath.Dir(abs); ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return fmt.Errorf("%s is inside the git work tree %s: keep signing keys outside any repository (default %s)", abs, d, defaultKeyPath())
		}
		if d == filepath.Dir(d) {
			return nil
		}
	}
}
