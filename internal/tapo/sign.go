package tapo

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"fmt"
)

// SignHeaders returns the headers the Tapo cloud requires on every signed
// request (the app's interceptor l7.r): Content-MD5 = base64(md5(body)) and
// an X-Authorization HMAC-SHA1 over md5 + timestamp + nonce + URL path.
// A nil or empty body is signed as "{}", like the app does.
func SignHeaders(urlPath string, body []byte, nonce string) map[string]string {
	if len(body) == 0 {
		body = []byte("{}")
	}
	sum := md5.Sum(body)
	md5b64 := base64.StdEncoding.EncodeToString(sum[:])
	mac := hmac.New(sha1.New, []byte(SecretKey))
	mac.Write([]byte(md5b64 + "\n" + signTimestamp + "\n" + nonce + "\n" + urlPath))
	sig := hex.EncodeToString(mac.Sum(nil))
	return map[string]string{
		"Content-MD5": md5b64,
		"X-Authorization": fmt.Sprintf("Timestamp=%s, Nonce=%s, AccessKey=%s, Signature=%s",
			signTimestamp, nonce, ClientID, sig),
		"signature-required": "true",
	}
}

// NewNonce returns a random RFC 4122 version-4 UUID.
func NewNonce() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("tapo: crypto/rand failed: " + err.Error())
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}
