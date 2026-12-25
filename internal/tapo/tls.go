package tapo

import (
	"crypto/tls"
	"crypto/x509"
	_ "embed"
	"errors"
)

// embeddedCA is the certificate bundle shipped inside the Tapo app
// (mergedCA.pem). Tapo endpoints chain to the private "TP-Link Cloud Root CA",
// which is not in public trust stores.
//
//go:embed tapo_merged_ca.pem
var embeddedCA []byte

// RootCAs returns the system trust store plus the embedded TP-Link bundle.
func RootCAs() (*x509.CertPool, error) {
	pool, err := x509.SystemCertPool()
	if err != nil || pool == nil {
		pool = x509.NewCertPool()
	}
	if !pool.AppendCertsFromPEM(embeddedCA) {
		return nil, errors.New("tapo: embedded CA bundle has no certificates")
	}
	return pool, nil
}

// TLSConfig is the TLS configuration for every connection to TP-Link:
// certificates are always verified against RootCAs.
func TLSConfig() *tls.Config {
	pool, err := RootCAs()
	if err != nil {
		// The bundle is compiled in; failing here is a build defect.
		panic(err)
	}
	return &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
}
