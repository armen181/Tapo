package tapo

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"testing"
)

func TestRootCAs_EmbeddedBundle(t *testing.T) {
	var certs []*x509.Certificate
	rest := embeddedCA
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		c, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		certs = append(certs, c)
	}
	if len(certs) != 10 {
		t.Fatalf("embedded bundle has %d certs, want 10", len(certs))
	}
	found := false
	for _, c := range certs {
		if c.Subject.CommonName == "TP-Link Cloud Root CA" {
			found = true
		}
	}
	if !found {
		t.Fatal("TP-Link Cloud Root CA missing from embedded bundle")
	}
	pool, err := RootCAs()
	if err != nil || pool == nil {
		t.Fatalf("RootCAs() = %v, %v", pool, err)
	}
}

func TestTLSConfig_Verifies(t *testing.T) {
	c := TLSConfig()
	if c.InsecureSkipVerify {
		t.Fatal("InsecureSkipVerify must be false")
	}
	if c.RootCAs == nil {
		t.Fatal("RootCAs is nil")
	}
	if c.MinVersion != tls.VersionTLS12 {
		t.Fatalf("MinVersion = %x", c.MinVersion)
	}
}
