package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// tlsState is the persisted local PKI: a self-signed CA and a server certificate for localhost/127.0.0.1,
// plus a "rogue" self-signed certificate (a different key, not signed by the CA) for the invalid_tls fault.
type tlsState struct {
	Dir        string
	CAPath     string
	CertPath   string
	KeyPath    string
	RoguePath  string
	Cert       tls.Certificate
	Rogue      tls.Certificate
	CertDER    []byte
	CADER      []byte
	Hosts      []string
	PinCert    string // hex SHA-256 of the server certificate DER
	PinSPKI    string // base64 SHA-256 of the server SubjectPublicKeyInfo
	PinCA      string // hex SHA-256 of the CA certificate DER
}

func defaultStateDir() string {
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "cmcp-host")
	}
	return ".cmcp-host"
}

func ensureTLS(dir string, extraHosts []string) (*tlsState, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	hosts := []string{"localhost", "127.0.0.1", "::1"}
	for _, h := range extraHosts {
		if h != "" {
			hosts = append(hosts, h)
		}
	}
	st := &tlsState{Dir: dir, Hosts: hosts,
		CAPath: filepath.Join(dir, "ca.pem"), CertPath: filepath.Join(dir, "server.pem"), KeyPath: filepath.Join(dir, "server.key"), RoguePath: filepath.Join(dir, "rogue.pem")}
	caCert, caKey, err := loadOrMakeCA(dir)
	if err != nil {
		return nil, err
	}
	st.CADER = caCert.Raw
	// Reuse the server certificate when it exists, is signed by this CA, covers the hosts and has >30 days left.
	if c, err := tls.LoadX509KeyPair(st.CertPath, st.KeyPath); err == nil {
		leaf, _ := x509.ParseCertificate(c.Certificate[0])
		if leaf != nil && leaf.CheckSignatureFrom(caCert) == nil && time.Until(leaf.NotAfter) > 30*24*time.Hour && coversHosts(leaf, hosts) {
			c.Leaf = leaf
			st.Cert = c
		}
	}
	if st.Cert.Certificate == nil {
		c, err := issueCert(caCert, caKey, hosts, st.CertPath, st.KeyPath)
		if err != nil {
			return nil, err
		}
		st.Cert = c
	}
	st.CertDER = st.Cert.Certificate[0]
	rogueKey := filepath.Join(dir, "rogue.key")
	if c, err := tls.LoadX509KeyPair(st.RoguePath, rogueKey); err == nil {
		st.Rogue = c
	} else {
		c, err := issueCert(nil, nil, hosts, st.RoguePath, rogueKey)
		if err != nil {
			return nil, err
		}
		st.Rogue = c
	}
	leaf, _ := x509.ParseCertificate(st.CertDER)
	h := sha256.Sum256(st.CertDER)
	st.PinCert = hex.EncodeToString(h[:])
	sp := sha256.Sum256(leaf.RawSubjectPublicKeyInfo)
	st.PinSPKI = base64.StdEncoding.EncodeToString(sp[:])
	ch := sha256.Sum256(st.CADER)
	st.PinCA = hex.EncodeToString(ch[:])
	return st, nil
}

func coversHosts(leaf *x509.Certificate, hosts []string) bool {
	for _, h := range hosts {
		if ip := net.ParseIP(h); ip != nil {
			ok := false
			for _, i := range leaf.IPAddresses {
				if i.Equal(ip) {
					ok = true
				}
			}
			if !ok {
				return false
			}
		} else if leaf.VerifyHostname(h) != nil {
			return false
		}
	}
	return true
}

func loadOrMakeCA(dir string) (*x509.Certificate, *ecdsa.PrivateKey, error) {
	cp, kp := filepath.Join(dir, "ca.pem"), filepath.Join(dir, "ca.key")
	if cb, err := os.ReadFile(cp); err == nil {
		if kb, err := os.ReadFile(kp); err == nil {
			cb2, _ := pem.Decode(cb)
			kb2, _ := pem.Decode(kb)
			if cb2 != nil && kb2 != nil {
				cert, e1 := x509.ParseCertificate(cb2.Bytes)
				key, e2 := x509.ParseECPrivateKey(kb2.Bytes)
				if e1 == nil && e2 == nil && time.Until(cert.NotAfter) > 30*24*time.Hour {
					return cert, key, nil
				}
			}
		}
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	tpl := &x509.Certificate{
		SerialNumber: serial(), Subject: pkix.Name{CommonName: "cmcp-host local dev CA", Organization: []string{"cmcp-host (development only)"}},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(10, 0, 0),
		IsCA: true, BasicConstraintsValid: true, MaxPathLenZero: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		// Name-constrained to local names so a leaked dev CA cannot vouch for real hosts.
		PermittedDNSDomainsCritical: true, PermittedDNSDomains: []string{"localhost", ".localhost", ".test", ".local", ".internal", ".invalid", ".example"},
		PermittedIPRanges: []*net.IPNet{mustCIDR("127.0.0.0/8"), mustCIDR("::1/128"), mustCIDR("10.0.0.0/8"), mustCIDR("172.16.0.0/12"), mustCIDR("192.168.0.0/16")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	cert, _ := x509.ParseCertificate(der)
	if err := writePEM(cp, "CERTIFICATE", der, 0o644); err != nil {
		return nil, nil, err
	}
	kd, _ := x509.MarshalECPrivateKey(key)
	if err := writePEM(kp, "EC PRIVATE KEY", kd, 0o600); err != nil {
		return nil, nil, err
	}
	return cert, key, nil
}

func mustCIDR(s string) *net.IPNet { _, n, _ := net.ParseCIDR(s); return n }

func serial() *big.Int {
	n, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	return n
}

func writePEM(path, typ string, der []byte, mode os.FileMode) error {
	return os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: der}), mode)
}

// issueCert makes a server certificate. With ca == nil it is self-signed (the rogue certificate).
func issueCert(ca *x509.Certificate, caKey *ecdsa.PrivateKey, hosts []string, certPath, keyPath string) (tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	tpl := &x509.Certificate{
		SerialNumber: serial(), Subject: pkix.Name{CommonName: "cmcp-host"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(1, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	for _, h := range hosts {
		if ip := net.ParseIP(h); ip != nil {
			tpl.IPAddresses = append(tpl.IPAddresses, ip)
		} else {
			tpl.DNSNames = append(tpl.DNSNames, h)
		}
	}
	parent, signer := tpl, key
	if ca != nil {
		parent, signer = ca, caKey
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, parent, &key.PublicKey, signer)
	if err != nil {
		return tls.Certificate{}, err
	}
	kd, _ := x509.MarshalECPrivateKey(key)
	if err := writePEM(certPath, "CERTIFICATE", der, 0o644); err != nil {
		return tls.Certificate{}, err
	}
	if err := writePEM(keyPath, "EC PRIVATE KEY", kd, 0o600); err != nil {
		return tls.Certificate{}, err
	}
	leaf, _ := x509.ParseCertificate(der)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}, nil
}

func (t *tlsState) Describe() string {
	var b strings.Builder
	fmt.Fprintf(&b, "tls: state dir      %s\n", t.Dir)
	fmt.Fprintf(&b, "tls: CA (trust me)  %s\n", t.CAPath)
	fmt.Fprintf(&b, "tls: server cert    %s (key %s)\n", t.CertPath, t.KeyPath)
	fmt.Fprintf(&b, "tls: hosts          %s\n", strings.Join(t.Hosts, ", "))
	fmt.Fprintf(&b, "tls: pin sha256 (certificate DER, hex)  %s\n", t.PinCert)
	fmt.Fprintf(&b, "tls: pin sha256 (SPKI, base64)          %s\n", t.PinSPKI)
	fmt.Fprintf(&b, "tls: CA sha256 (hex)                    %s\n", t.PinCA)
	fmt.Fprintf(&b, "tls: rogue cert (invalid_tls fault)     %s\n", t.RoguePath)
	return b.String()
}

// serverConfig serves the real certificate, or the rogue one while the invalid_tls fault is active.
func (t *tlsState) serverConfig(faults *FaultSet) *tls.Config {
	return &tls.Config{
		MinVersion: tls.VersionTLS12,
		NextProtos: []string{"h2", "http/1.1"},
		GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
			if faults != nil && faults.Active(mInvalidTLS) {
				return &t.Rogue, nil
			}
			return &t.Cert, nil
		},
	}
}
