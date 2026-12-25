package tapo

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Tapo Care (the cloud event service): motion/person events with an
// encrypted snapshot and, with cloud storage, an encrypted HLS clip.

const careService = "tapocare.app.cloud"

// EventsURL finds the account's event service base URL.
func (c *Client) EventsURL(ctx context.Context, s *Session) (string, error) {
	svc, err := c.ServiceURLs(ctx, s, careService)
	if err != nil {
		return "", err
	}
	host := svc[careService]
	if host == "" {
		return "", errors.New("tapo: no event service for this account")
	}
	var list []struct {
		ClientType string `json:"clientType"`
		URL        string `json:"url"`
	}
	if err := c.iot(ctx, s, "event service", http.MethodGet, host+"/v2/service/url/secondary?clientTypes=app_cloud,web", nil, nil, &list); err != nil {
		return "", err
	}
	for _, e := range list {
		if e.ClientType == "app_cloud" && e.URL != "" {
			return e.URL, nil
		}
	}
	return "", errors.New("tapo: the event service has no app URL")
}

// Media is an encrypted picture: Key/IV empty means it isn't encrypted.
type Media struct {
	URL, Method string
	Key, IV     []byte
}

// Clip is an event's video (HLS; FFmpeg fetches its key itself).
type Clip struct {
	StreamURL  string
	Duration   time.Duration
	Resolution string
}

// Event is one camera event.
type Event struct {
	ID, DeviceID, Camera string
	Kinds                []string // e.g. MOTION, PD (person)
	Time                 time.Time
	Snapshot             Media
	Clip                 *Clip // nil without a ready video
}

// EventPage is one page of events, newest first; Next continues it.
type EventPage struct {
	Events []Event
	Next   string // "" when there are no more
}

type rawMedia struct {
	URL            string `json:"url"`
	Method         string `json:"encryptionMethod"`
	DecryptionInfo struct {
		Key string `json:"key"`
		IV  string `json:"iv"`
	} `json:"decryptionInfo"`
}

func (m rawMedia) media() Media {
	key, _ := base64.StdEncoding.DecodeString(m.DecryptionInfo.Key)
	iv, _ := base64.StdEncoding.DecodeString(m.DecryptionInfo.IV)
	return Media{URL: m.URL, Method: m.Method, Key: key, IV: iv}
}

// Events lists events between start and end (newest first). deviceIDs
// empty means every camera; from is the previous page's Next ("" first).
func (c *Client) Events(ctx context.Context, s *Session, base string, deviceIDs []string, start, end time.Time, pageSize int, from string) (EventPage, error) {
	if from == "" {
		from = "0-0"
	}
	filter := map[string]any{}
	if len(deviceIDs) > 0 {
		filter["deviceIds"] = deviceIDs
	}
	body := map[string]any{"startTime": start.UnixMilli(), "endTime": end.UnixMilli(), "from": from,
		"pageSize": pageSize, "timestampOrder": "desc", "filter": filter}
	var r struct {
		From    string `json:"from"`
		Listing []struct {
			ID        string `json:"id"`
			CreatedOn int64  `json:"createdOn"`
			Device    struct {
				ID    string `json:"deviceId"`
				Alias string `json:"deviceAlias"`
			} `json:"device"`
			Event struct {
				Name      string `json:"name"`
				Timestamp int64  `json:"timestamp"`
				Data      struct {
					Snapshot  rawMedia `json:"snapshot"`
					VideoList []struct {
						Status     string  `json:"status"`
						StreamURL  string  `json:"streamUrl"`
						Duration   float64 `json:"duration"`
						Resolution string  `json:"resolution"`
					} `json:"videoList"`
				} `json:"data"`
			} `json:"event"`
		} `json:"listing"`
	}
	if err := c.iot(ctx, s, "events", http.MethodPost, base+"/v2/activities/listActivities", body,
		map[string]string{"x-cipher-suite": "2"}, &r); err != nil {
		return EventPage{}, err
	}
	page := EventPage{Next: r.From}
	for _, l := range r.Listing {
		ms := l.Event.Timestamp
		if ms == 0 {
			ms = l.CreatedOn
		}
		e := Event{ID: l.ID, DeviceID: l.Device.ID, Camera: l.Device.Alias, Time: time.UnixMilli(ms),
			Snapshot: l.Event.Data.Snapshot.media()}
		if l.Event.Name != "" {
			e.Kinds = strings.Split(l.Event.Name, ",")
		}
		for _, v := range l.Event.Data.VideoList {
			if v.Status == "ready" && v.StreamURL != "" {
				e.Clip = &Clip{StreamURL: v.StreamURL, Duration: time.Duration(v.Duration * float64(time.Second)), Resolution: v.Resolution}
				break
			}
		}
		page.Events = append(page.Events, e)
	}
	if len(r.Listing) == 0 {
		page.Next = "" // nothing more
	}
	return page, nil
}

const maxSnapshot = 4 << 20

// Snapshot downloads an event picture (no credentials; the URL is signed)
// and decrypts it.
func (c *Client) Snapshot(ctx context.Context, m Media) ([]byte, error) {
	if err := checkServerURL(m.URL); err != nil {
		return nil, fmt.Errorf("tapo: snapshot: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.URL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		var uerr *url.Error
		if errors.As(err, &uerr) {
			err = uerr.Err
		}
		return nil, fmt.Errorf("tapo: snapshot: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tapo: snapshot: HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxSnapshot))
	if err != nil {
		return nil, fmt.Errorf("tapo: snapshot: %w", err)
	}
	if len(m.Key) == 0 {
		return data, nil
	}
	return decrypt(m, data)
}

// decrypt undoes AES-128-CTR or AES-128-CBC (PKCS#7).
func decrypt(m Media, data []byte) ([]byte, error) {
	blk, err := aes.NewCipher(m.Key)
	if err != nil || len(m.IV) != aes.BlockSize {
		return nil, errors.New("tapo: snapshot: bad key")
	}
	out := make([]byte, len(data))
	switch m.Method {
	case "AES-128-CTR":
		cipher.NewCTR(blk, m.IV).XORKeyStream(out, data)
		return out, nil
	case "AES-128-CBC":
		if len(data) == 0 || len(data)%aes.BlockSize != 0 {
			return nil, errors.New("tapo: snapshot: bad length")
		}
		cipher.NewCBCDecrypter(blk, m.IV).CryptBlocks(out, data)
		pad := int(out[len(out)-1])
		if pad == 0 || pad > aes.BlockSize || !bytes.Equal(out[len(out)-pad:], bytes.Repeat([]byte{byte(pad)}, pad)) {
			return nil, errors.New("tapo: snapshot: bad padding")
		}
		return out[:len(out)-pad], nil
	}
	return nil, fmt.Errorf("tapo: snapshot: unknown encryption %q", m.Method)
}

// ClipURL is the address FFmpeg plays a clip from: its stream URL with the
// session token added. The token only ever goes over https, so any other
// address (http, file:, FFmpeg's own protocols) is refused.
func ClipURL(cl *Clip, s *Session) (string, error) {
	u, err := url.Parse(cl.StreamURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return "", errors.New("tapo: clip address is not https")
	}
	if u.RawQuery != "" {
		return cl.StreamURL + "&token=" + s.Token, nil
	}
	return cl.StreamURL + "?token=" + s.Token, nil
}

// KindLabel names an event for people: Person when a person was detected,
// else the first kind ("Motion", "Baby cry" …).
func KindLabel(kinds []string) string {
	for _, k := range kinds {
		if k == "PD" || k == "PERSON_ENHANCED" {
			return "Person"
		}
	}
	if len(kinds) == 0 || kinds[0] == "" {
		return "Event"
	}
	w := strings.ToLower(strings.ReplaceAll(kinds[0], "_", " "))
	return strings.ToUpper(w[:1]) + w[1:]
}
