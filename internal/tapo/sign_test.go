package tapo

import (
	"regexp"
	"testing"
)

const testNonce = "00000000-0000-4000-8000-000000000000"

func TestSignHeaders_Golden(t *testing.T) {
	h := SignHeaders("/api/v2/account/login", []byte("{}"), testNonce)
	// Golden values computed independently with openssl:
	//   printf '{}' | openssl dgst -md5 -binary | base64
	//   printf '<md5b64>\n9999999999\n<nonce>\n<path>' | openssl dgst -sha1 -hmac <SecretKey>
	if got := h["Content-MD5"]; got != "mZFLkyvTelC5g8XnyQrpOw==" {
		t.Fatalf("Content-MD5 = %q", got)
	}
	want := "Timestamp=9999999999, Nonce=" + testNonce +
		", AccessKey=4d11b6b9d5ea4d19a829adbb9714b057" +
		", Signature=3aa1448138c13e806dd35097883c96453152f738"
	if got := h["X-Authorization"]; got != want {
		t.Fatalf("X-Authorization =\n %q\nwant\n %q", got, want)
	}
	if h["signature-required"] != "true" {
		t.Fatalf("signature-required = %q", h["signature-required"])
	}
}

func TestSignHeaders_EmptyBodySignsBraces(t *testing.T) {
	a := SignHeaders("/p", nil, testNonce)
	b := SignHeaders("/p", []byte{}, testNonce)
	c := SignHeaders("/p", []byte("{}"), testNonce)
	for k := range c {
		if a[k] != c[k] || b[k] != c[k] {
			t.Fatalf("header %s: nil=%q empty=%q braces=%q", k, a[k], b[k], c[k])
		}
	}
}

func TestNewNonce_V4(t *testing.T) {
	re := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	a, b := NewNonce(), NewNonce()
	if !re.MatchString(a) || !re.MatchString(b) {
		t.Fatalf("not a v4 UUID: %q %q", a, b)
	}
	if a == b {
		t.Fatal("two nonces are equal")
	}
}
