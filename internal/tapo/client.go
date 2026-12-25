package tapo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// Client talks to the Tapo cloud. The zero value is not usable; use NewClient
// (tests set HTTP and LoginBase directly).
type Client struct {
	HTTP      *http.Client
	LoginBase string
}

// NewClient returns a client that verifies TP-Link certificates.
func NewClient() *Client {
	return &Client{
		HTTP: &http.Client{
			Timeout:   30 * time.Second,
			Transport: &http.Transport{TLSClientConfig: TLSConfig(), Proxy: http.ProxyFromEnvironment},
		},
		LoginBase: LoginBase,
	}
}

// envelope is the common response wrapper of the cloud API.
type envelope struct {
	ErrorCode  *int            `json:"error_code"`
	ErrorCode2 *int            `json:"errorCode"`
	Msg        string          `json:"msg"`
	Result     json.RawMessage `json:"result"`
}

// post sends a signed JSON request and returns the "result" member.
// With a session, the token and terminal info go in the query string, the
// way the app's AppServerHttpClient builds URLs.
func (c *Client) post(ctx context.Context, where, rawURL string, body any, s *Session, extra map[string]string) (json.RawMessage, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	if s != nil {
		q := u.Query()
		q.Set("token", s.Token)
		q.Set("appName", AppType)
		q.Set("appVer", AppVersion)
		q.Set("termID", s.TerminalUUID)
		q.Set("ospf", "Android")
		q.Set("locale", "en_US")
		q.Set("brand", "TPLINK")
		q.Set("termMeta", "1")
		q.Set("termName", "Linux Desktop")
		q.Set("model", "Linux")
		u.RawQuery = q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Tapo AndroidClient/"+AppVersion)
	for k, v := range extra {
		req.Header.Set(k, v)
	}
	for k, v := range SignHeaders(u.EscapedPath(), payload, NewNonce()) {
		req.Header.Set(k, v)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		// *url.Error's text includes the URL, and with it the session token
		// (it travels in the query string): keep only the cause.
		var uerr *url.Error
		if errors.As(err, &uerr) {
			err = uerr.Err
		}
		return nil, fmt.Errorf("tapo: %s: %w", where, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, fmt.Errorf("tapo: %s: %w", where, err)
	}
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("tapo: %s: non-JSON response (HTTP %d)", where, resp.StatusCode)
	}
	code := env.ErrorCode
	if code == nil {
		code = env.ErrorCode2
	}
	if code != nil && *code != 0 {
		return nil, &APIError{Where: where, Code: *code, Msg: env.Msg}
	}
	return env.Result, nil
}
