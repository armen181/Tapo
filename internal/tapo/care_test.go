package tapo

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestEventsURL(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/common/getAppServiceUrl":
			writeJSON(w, map[string]any{"error_code": 0, "result": map[string]any{"serviceUrls": map[string]any{"tapocare.app.cloud": srv.URL}}})
		case "/v2/service/url/secondary":
			checkUT(t, r)
			if r.URL.Query().Get("clientTypes") != "app_cloud,web" {
				t.Errorf("query %s", r.URL.RawQuery)
			}
			_ = json.NewEncoder(w).Encode([]any{
				map[string]any{"clientType": "web", "url": "https://web.example"},
				map[string]any{"clientType": "app_cloud", "url": srv.URL + "/care"},
			})
		}
	}))
	defer srv.Close()
	c := &Client{HTTP: srv.Client(), LoginBase: srv.URL}
	got, err := c.EventsURL(context.Background(), testSession(srv.URL))
	if err != nil || got != srv.URL+"/care" {
		t.Fatalf("EventsURL = %q, %v", got, err)
	}
}

const eventsJSON = `{"from":"1798200000000-9","listing":[
 {"id":"e2","createdOn":1798222000000,"device":{"deviceId":"D1","deviceAlias":"Padest"},
  "event":{"name":"MOTION,PD","timestamp":1798222000000,"data":{
    "snapshot":{"url":"https://s.example/a","encryptionMethod":"AES-128-CTR","decryptionInfo":{"key":"AAAAAAAAAAAAAAAAAAAAAA==","iv":"AQEBAQEBAQEBAQEBAQEBAQ=="}},
    "videoList":[{"status":"processing","streamUrl":"https://v.example/x/stream.m3u8","duration":9},
                 {"status":"ready","streamUrl":"https://v.example/y/stream.m3u8","duration":16,"resolution":"1920*1080"}]}}},
 {"id":"e1","createdOn":1798211000000,"device":{"deviceId":"D9","deviceAlias":"mejtex"},
  "event":{"name":"MOTION","timestamp":1798211000000,"data":{"snapshot":{"url":"https://s.example/b"}}}}]}`

func TestEvents_Parse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(eventsJSON))
	}))
	defer srv.Close()
	c := &Client{HTTP: srv.Client(), LoginBase: srv.URL}
	page, err := c.Events(context.Background(), testSession(srv.URL), srv.URL, nil, time.Now().Add(-time.Hour), time.Now(), 20, "")
	if err != nil {
		t.Fatal(err)
	}
	if page.Next != "1798200000000-9" || len(page.Events) != 2 {
		t.Fatalf("page %+v", page)
	}
	e := page.Events[0]
	if e.ID != "e2" || e.DeviceID != "D1" || e.Camera != "Padest" || strings.Join(e.Kinds, ",") != "MOTION,PD" ||
		!e.Time.Equal(time.UnixMilli(1798222000000)) || e.Snapshot.Method != "AES-128-CTR" || len(e.Snapshot.Key) != 16 || len(e.Snapshot.IV) != 16 {
		t.Fatalf("event %+v", e)
	}
	if e.Clip == nil || e.Clip.StreamURL != "https://v.example/y/stream.m3u8" || e.Clip.Duration != 16*time.Second || e.Clip.Resolution != "1920*1080" {
		t.Fatalf("clip %+v: want the first ready one", e.Clip)
	}
	if page.Events[1].Clip != nil {
		t.Fatal("an event without videos got a clip")
	}
}

func TestEvents_RequestBody(t *testing.T) {
	start, end := time.UnixMilli(1798000000000), time.UnixMilli(1798222000000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		checkUT(t, r)
		if r.URL.Path != "/v2/activities/listActivities" || r.Header.Get("x-cipher-suite") != "2" {
			t.Errorf("request %s cipher %q", r.URL.Path, r.Header.Get("x-cipher-suite"))
		}
		raw, _ := io.ReadAll(r.Body)
		var b map[string]any
		_ = json.Unmarshal(raw, &b)
		f, _ := b["filter"].(map[string]any)
		ids, _ := f["deviceIds"].([]any)
		if b["startTime"] != float64(1798000000000) || b["endTime"] != float64(1798222000000) || b["from"] != "c-1" ||
			b["pageSize"] != float64(10) || b["timestampOrder"] != "desc" || len(ids) != 1 || ids[0] != "D1" {
			t.Errorf("body %s", raw)
		}
		_, _ = w.Write([]byte(`{"listing":[]}`))
	}))
	defer srv.Close()
	c := &Client{HTTP: srv.Client(), LoginBase: srv.URL}
	if _, err := c.Events(context.Background(), testSession(srv.URL), srv.URL, []string{"D1"}, start, end, 10, "c-1"); err != nil {
		t.Fatal(err)
	}
}

var jpegHead = append([]byte{0xFF, 0xD8, 0xFF, 0xDB}, bytes.Repeat([]byte{7}, 60)...)

func snapServer(t *testing.T, body []byte) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("snapshots are fetched without credentials")
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestSnapshot_DecryptCTR(t *testing.T) {
	key, iv := bytes.Repeat([]byte{3}, 16), bytes.Repeat([]byte{5}, 16)
	blk, _ := aes.NewCipher(key)
	enc := make([]byte, len(jpegHead))
	cipher.NewCTR(blk, iv).XORKeyStream(enc, jpegHead)
	srv := snapServer(t, enc)
	c := &Client{HTTP: srv.Client()}
	got, err := c.Snapshot(context.Background(), Media{URL: srv.URL, Method: "AES-128-CTR", Key: key, IV: iv})
	if err != nil || !bytes.Equal(got, jpegHead) {
		t.Fatalf("CTR: % x, %v", got[:4], err)
	}
}

func TestSnapshot_DecryptCBC(t *testing.T) {
	key, iv := bytes.Repeat([]byte{3}, 16), bytes.Repeat([]byte{5}, 16)
	pad := 16 - len(jpegHead)%16
	plain := append(append([]byte{}, jpegHead...), bytes.Repeat([]byte{byte(pad)}, pad)...)
	blk, _ := aes.NewCipher(key)
	enc := make([]byte, len(plain))
	cipher.NewCBCEncrypter(blk, iv).CryptBlocks(enc, plain)
	srv := snapServer(t, enc)
	c := &Client{HTTP: srv.Client()}
	got, err := c.Snapshot(context.Background(), Media{URL: srv.URL, Method: "AES-128-CBC", Key: key, IV: iv})
	if err != nil || !bytes.Equal(got, jpegHead) {
		t.Fatalf("CBC: %d bytes, %v", len(got), err)
	}
}

func TestSnapshot_Plain(t *testing.T) {
	srv := snapServer(t, jpegHead)
	c := &Client{HTTP: srv.Client()}
	if got, err := c.Snapshot(context.Background(), Media{URL: srv.URL}); err != nil || !bytes.Equal(got, jpegHead) {
		t.Fatalf("plain: %v", err)
	}
}

func TestSnapshot_RefusesHTTP(t *testing.T) {
	c := NewClient()
	if _, err := c.Snapshot(context.Background(), Media{URL: "http://evil.invalid/x"}); err == nil {
		t.Fatal("fetched a snapshot over plain http")
	}
}

func TestClipURL(t *testing.T) {
	s := &Session{Token: "tok"}
	if got, err := ClipURL(&Clip{StreamURL: "https://v.example/y/stream.m3u8"}, s); err != nil || got != "https://v.example/y/stream.m3u8?token=tok" {
		t.Fatalf("plain: %s %v", got, err)
	}
	if got, err := ClipURL(&Clip{StreamURL: "https://v.example/y?a=1"}, s); err != nil || got != "https://v.example/y?a=1&token=tok" {
		t.Fatalf("query: %s %v", got, err)
	}
	for _, bad := range []string{"http://v.example/y.m3u8", "file:///etc/passwd", "concat:a|b"} {
		if got, err := ClipURL(&Clip{StreamURL: bad}, s); err == nil {
			t.Fatalf("%q accepted as %q: the token must only go over https", bad, got)
		}
	}
}

func TestKindLabel(t *testing.T) {
	for in, want := range map[string]string{"MOTION": "Motion", "MOTION,PD": "Person", "BABY_CRY": "Baby cry", "": "Event"} {
		var kinds []string
		if in != "" {
			kinds = strings.Split(in, ",")
		}
		if got := KindLabel(kinds); got != want {
			t.Errorf("KindLabel(%q) = %q, want %q", in, got, want)
		}
	}
}

var _ = base64.StdEncoding
