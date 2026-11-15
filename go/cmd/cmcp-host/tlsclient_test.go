package main

import (
	"crypto/tls"
	"crypto/x509"
)

func tlsClientConfig(ca *x509.CertPool) *tls.Config {
	return &tls.Config{RootCAs: ca, MinVersion: tls.VersionTLS12}
}
