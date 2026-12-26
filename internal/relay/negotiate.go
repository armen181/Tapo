// Package relay talks to Tapo's cloud relay: it negotiates a stream URL
// (cipc-api) and runs the long-lived pull connection that carries video.
package relay

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/armen181/Tapo/internal/tapo"
)

// StreamInfo is what a relay pull needs.
type StreamInfo struct {
	URL         string
	Host        string // URL authority, host[:port]
	Path        string // path?query
	AuthToken   string // the login token (the relayToken is rejected)
	ClientUUID  string
	ClientModel string
	Quality     Quality
}

// Negotiator asks the CIPC API for a relay URL.
type Negotiator struct {
	HTTP    *http.Client
	BaseURL func(region string) string
	Calls   int           // requests per negotiation; the last answer wins
	Pause   time.Duration // pause between requests
}

// NewNegotiator returns a negotiator with the app's defaults: two requests
// 2 s apart (the first one makes the camera connect to a relay node).
func NewNegotiator(c *http.Client) *Negotiator {
	return &Negotiator{
		HTTP:    c,
		BaseURL: func(region string) string { return "https://" + region + "-cipc-api.i.tplinkcloud.com" },
		Calls:   2,
		Pause:   2 * time.Second,
	}
}

var regionRe = regexp.MustCompile(`^n-([a-z0-9]+)-wap`)

// Region derives the cloud region ("aps1", "euw1", …) from appServerUrlV2.
func Region(appServerURLV2 string) string {
	u, err := url.Parse(appServerURLV2)
	if err == nil {
		if m := regionRe.FindStringSubmatch(u.Hostname()); m != nil {
			return m[1]
		}
	}
	return "aps1"
}

const requestTimeout = 8 * time.Second

// StreamInfo negotiates a relay pull URL for a live preview of d at quality q.
func (n *Negotiator) StreamInfo(ctx context.Context, s *tapo.Session, d tapo.Device, q Quality) (*StreamInfo, error) {
	if q == "" {
		q = QualitySD
	}
	calls := n.Calls
	if calls < 1 {
		calls = 1
	}
	var relayURL string
	for i := 0; i < calls; i++ {
		if i > 0 && n.Pause > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(n.Pause):
			}
		}
		u, err := n.request(ctx, s, d, q)
		if err != nil {
			return nil, err
		}
		relayURL = u
	}
	pu, err := url.Parse(relayURL)
	if err != nil || pu.Host == "" {
		return nil, fmt.Errorf("relay: bad relayUrl %q", relayURL)
	}
	model := d.Model
	if model == "" {
		model = d.DeviceType
	}
	return &StreamInfo{
		URL:         relayURL,
		Host:        pu.Host,
		Path:        pu.RequestURI(),
		AuthToken:   s.Token,
		ClientUUID:  s.TerminalUUID,
		ClientModel: model,
		Quality:     q,
	}, nil
}

func (n *Negotiator) request(ctx context.Context, s *tapo.Session, d tapo.Device, q Quality) (string, error) {
	body, _ := json.Marshal(map[string]any{
		"deviceId":         d.DeviceID,
		"deviceType":       d.DeviceType,
		"playerId":         s.TerminalUUID,
		"cloudType":        2,
		"rootCaVer":        "1",
		"dataTimeoutCount": 0,
		"streamType":       0, // preview
		"preConnection":    0,
		"resolution":       string(q),
	})
	rctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(rctx, http.MethodPost,
		n.BaseURL(Region(s.AppServerURLV2))+"/v2/relay/request", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	req.Header.Set("User-Agent", "Tapo_APP/"+tapo.AppVersion+"_Android/Android 15")
	req.Header.Set("Authorization", s.Token)
	req.Header.Set("Accept", "*/*")
	req.Header.Set("X-Client-Id", s.TerminalUUID)
	req.Header.Set("X-Source", "tapo-app")
	req.Header.Set("X-Brand", "TPLINK")
	req.Header.Set("X-Ca-Type", "cloud-self")
	req.Header.Set("X-Request-Signature", randomSignature())
	resp, err := n.HTTP.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("relay: request: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("relay: request: %w", err)
	}
	var env struct {
		ErrorCode  *int `json:"error_code"`
		ErrorCode2 *int `json:"errorCode"`
		Msg        string
		Result     *relayResult `json:"result"`
		Data       *relayResult `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return "", fmt.Errorf("relay: request: non-JSON response (HTTP %d)", resp.StatusCode)
	}
	code := env.ErrorCode
	if code == nil {
		code = env.ErrorCode2
	}
	if code != nil && *code != 0 {
		return "", &tapo.APIError{Where: "relay request", Code: *code, Msg: env.Msg}
	}
	r := env.Result
	if r == nil {
		r = env.Data
	}
	if r != nil {
		if r.RelayURL != "" {
			return r.RelayURL, nil
		}
		if r.RelayBussinessURL != "" {
			return r.RelayBussinessURL, nil
		}
	}
	return "", errors.New("relay: response has no relayUrl")
}

type relayResult struct {
	RelayURL          string `json:"relayUrl"`
	RelayBussinessURL string `json:"relayBussinessUrl"` // sic, the API's spelling
}

const sigChars = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"

// randomSignature mirrors libtpp2pcommon's d.c(10): 10 random alphanumerics.
func randomSignature() string {
	b := make([]byte, 10)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(sigChars))))
		if err != nil {
			panic("relay: crypto/rand failed: " + err.Error())
		}
		b[i] = sigChars[n.Int64()]
	}
	return string(b)
}
