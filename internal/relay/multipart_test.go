package relay

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"reflect"
	"testing"
)

const okHead = "HTTP/1.1 200 OK\r\nContent-Type: multipart/mixed; boundary=--device-stream-boundary--\r\n\r\n"

// part builds one standard multipart part: CRLF, "--"+boundary, headers, body.
func part(boundary, ct string, body []byte, withLength bool, seq int) []byte {
	var b bytes.Buffer
	b.WriteString("\r\n--" + boundary + "\r\n")
	if ct != "" {
		b.WriteString("Content-Type: " + ct + "\r\n")
	}
	if withLength {
		fmt.Fprintf(&b, "Content-Length: %d\r\n", len(body))
	}
	if seq > 0 {
		fmt.Fprintf(&b, "X-Data-Sequence: %d\r\n", seq)
	}
	b.WriteString("\r\n")
	b.Write(body)
	return b.Bytes()
}

// tsBytes returns n fake TS packets (sync byte + a recognisable fill).
func tsBytes(n int, fill byte) []byte {
	out := make([]byte, 0, n*188)
	for i := 0; i < n; i++ {
		p := bytes.Repeat([]byte{fill}, 188)
		p[0] = 0x47
		out = append(out, p...)
	}
	return out
}

type capture struct {
	status []int
	parts  []PartInfo
	video  []byte
	tsFlag []bool
	json   []string
}

func newCaptureParser() (*Parser, *capture) {
	c := &capture{}
	p := &Parser{
		OnStatus: func(code int) { c.status = append(c.status, code) },
		OnPart:   func(pi PartInfo) { c.parts = append(c.parts, pi) },
		OnVideo: func(b []byte, ts bool) {
			c.video = append(c.video, b...)
			if len(c.tsFlag) == 0 || c.tsFlag[len(c.tsFlag)-1] != ts {
				c.tsFlag = append(c.tsFlag, ts)
			}
		},
		OnJSON: func(b []byte) { c.json = append(c.json, string(b)) },
	}
	return p, c
}

func feed(data []byte) *capture {
	p, c := newCaptureParser()
	p.Feed(data)
	return c
}

func cat(chunks ...[]byte) []byte { return bytes.Join(chunks, nil) }

func TestParser_Status(t *testing.T) {
	if c := feed([]byte(okHead)); !reflect.DeepEqual(c.status, []int{200}) {
		t.Fatalf("status = %v", c.status)
	}
	if c := feed([]byte("HTTP/1.1 401 Unauthorized\r\n\r\n")); !reflect.DeepEqual(c.status, []int{401}) {
		t.Fatalf("status = %v", c.status)
	}
}

func TestParser_TSAndJSON(t *testing.T) {
	js := []byte(`{"type": "response", "params": {"session_id": "S1"}}`)
	ts := tsBytes(2, 0x11)
	c := feed(cat([]byte(okHead),
		part(DeviceBoundary, "application/json", js, true, 0),
		part(DeviceBoundary, "video/mp2t", ts, true, 1)))
	if len(c.json) != 1 || c.json[0] != string(js) {
		t.Fatalf("json = %q", c.json)
	}
	if !bytes.Equal(c.video, ts) || !reflect.DeepEqual(c.tsFlag, []bool{true}) {
		t.Fatalf("video %d bytes, ts flags %v", len(c.video), c.tsFlag)
	}
	if len(c.parts) != 2 || c.parts[0].Video || !c.parts[1].Video || !c.parts[1].TS || c.parts[1].Length != 376 {
		t.Fatalf("parts = %+v", c.parts)
	}
}

func TestParser_MixedBoundaries(t *testing.T) {
	a, b := tsBytes(1, 0x21), tsBytes(1, 0x22)
	c := feed(cat([]byte(okHead),
		part(DeviceBoundary, "video/mp2t", a, true, 1),
		part(ClientBoundary, "video/mp2t", b, true, 2)))
	if !bytes.Equal(c.video, cat(a, b)) {
		t.Fatalf("video = %d bytes", len(c.video))
	}
}

func TestParser_NoContentLength(t *testing.T) {
	a, b := tsBytes(3, 0x31), tsBytes(1, 0x32)
	c := feed(cat([]byte(okHead),
		part(DeviceBoundary, "video/mp2t", a, false, 1),
		part(DeviceBoundary, "video/mp2t", b, true, 2)))
	if !bytes.Equal(c.video, cat(a, b)) {
		t.Fatalf("video = %d bytes, want %d", len(c.video), len(a)+len(b))
	}
	if c.parts[0].Length != -1 {
		t.Fatalf("unknown length reported as %d", c.parts[0].Length)
	}
}

func TestParser_NoContentLengthBareDelimiter(t *testing.T) {
	// Some relays delimit with CRLF + boundary (no extra "--").
	a := tsBytes(2, 0x33)
	stream := cat([]byte(okHead),
		[]byte("\r\n"+DeviceBoundary+"\r\nContent-Type: video/mp2t\r\n\r\n"), a,
		[]byte("\r\n"+DeviceBoundary+"\r\nContent-Type: application/json\r\nContent-Length: 2\r\n\r\n{}"))
	c := feed(stream)
	if !bytes.Equal(c.video, a) || len(c.json) != 1 {
		t.Fatalf("video %d bytes (want %d), json %q", len(c.video), len(a), c.json)
	}
}

func TestParser_EmptyContentType(t *testing.T) {
	a := tsBytes(1, 0x41)
	c := feed(cat([]byte(okHead), part(DeviceBoundary, "", a, true, 1)))
	if !bytes.Equal(c.video, a) || !c.parts[0].Video || c.parts[0].TS {
		t.Fatalf("parts %+v video %d", c.parts, len(c.video))
	}
}

func TestParser_AudioAfterTS(t *testing.T) {
	early, ts, late := []byte("AAC-early"), tsBytes(1, 0x51), []byte("AAC-late")
	c := feed(cat([]byte(okHead),
		part(DeviceBoundary, "audio/aac", early, true, 1),
		part(DeviceBoundary, "video/mp2t", ts, true, 2),
		part(DeviceBoundary, "audio/aac", late, true, 3)))
	if !bytes.Equal(c.video, cat(early, ts)) {
		t.Fatalf("video = %q", c.video)
	}
}

func TestParser_Sequence(t *testing.T) {
	c := feed(cat([]byte(okHead), part(DeviceBoundary, "video/mp2t", tsBytes(1, 1), true, 42)))
	if c.parts[0].Sequence != 42 {
		t.Fatalf("sequence = %d", c.parts[0].Sequence)
	}
}

func TestParser_GarbageHeadersResync(t *testing.T) {
	good := tsBytes(1, 0x61)
	garbage := cat([]byte("\r\n--"+DeviceBoundary+"\r\n"), bytes.Repeat([]byte("x"), 9000))
	stream := cat([]byte(okHead), garbage, part(DeviceBoundary, "video/mp2t", good, true, 7))
	for _, size := range []int{len(stream), 1} {
		p, c := newCaptureParser()
		for i := 0; i < len(stream); i += size {
			p.Feed(stream[i:min(i+size, len(stream))])
		}
		if !bytes.Equal(c.video, good) {
			t.Fatalf("chunk %d: video = %d bytes, want the good part only", size, len(c.video))
		}
	}
}

func TestParser_Reset(t *testing.T) {
	p, c := newCaptureParser()
	p.Feed(cat([]byte(okHead), part(DeviceBoundary, "video/mp2t", tsBytes(1, 1), true, 1)))
	p.Feed([]byte("HTTP/1.1 20")) // connection died mid-head
	p.Reset()
	p.Feed(cat([]byte(okHead), part(DeviceBoundary, "video/mp2t", tsBytes(1, 2), true, 1)))
	if !reflect.DeepEqual(c.status, []int{200, 200}) || len(c.video) != 376 {
		t.Fatalf("status %v video %d", c.status, len(c.video))
	}
}

func syntheticStream() []byte {
	return cat([]byte(okHead),
		part(DeviceBoundary, "application/json", []byte(`{"session_id": "S9"}`), true, 0),
		part(DeviceBoundary, "audio/aac", []byte("early-audio"), true, 1),
		part(DeviceBoundary, "video/mp2t", tsBytes(5, 0x71), true, 2),
		part(ClientBoundary, "video/mp2t", tsBytes(3, 0x72), false, 3),
		part(DeviceBoundary, "", tsBytes(2, 0x73), true, 4),
		part(DeviceBoundary, "audio/aac", []byte("late-audio"), true, 5),
		part(DeviceBoundary, "application/json", []byte(`{"event_type": "heartbeat"}`), false, 0),
		part(ClientBoundary, "video/mp2t", tsBytes(4, 0x74), true, 6),
		[]byte("\r\n--"+DeviceBoundary+"\r\n"))
}

func TestParser_SplitInvariance(t *testing.T) {
	stream := syntheticStream()
	whole := feed(stream)
	wantVideo := cat([]byte("early-audio"), tsBytes(5, 0x71), tsBytes(3, 0x72), tsBytes(2, 0x73), tsBytes(4, 0x74))
	if !bytes.Equal(whole.video, wantVideo) || len(whole.json) != 2 || len(whole.parts) != 8 {
		t.Fatalf("whole feed: video %d bytes (want %d), json %q, parts %d",
			len(whole.video), len(wantVideo), whole.json, len(whole.parts))
	}
	r := rand.New(rand.NewPCG(1, 2))
	for name, next := range map[string]func() int{
		"bytewise": func() int { return 1 },
		"random":   func() int { return 1 + r.IntN(97) },
	} {
		p, c := newCaptureParser()
		for i := 0; i < len(stream); {
			n := min(next(), len(stream)-i)
			p.Feed(stream[i : i+n])
			i += n
		}
		if !bytes.Equal(c.video, whole.video) || !reflect.DeepEqual(c.json, whole.json) || !reflect.DeepEqual(c.parts, whole.parts) {
			t.Fatalf("%s: differs from whole feed (video %d/%d, json %q, parts %+v)",
				name, len(c.video), len(whole.video), c.json, c.parts)
		}
	}
}

// offlineResponse is what the relay answered for an offline C216.
const offlineResponse = "HTTP/1.1 500 Internal Server Error\r\npragma: no-cache\r\nserver: soho-ipc\r\n" +
	"content-type: application/json; charset=UTF-8\r\ncontent-length: 50\r\n" +
	"x-request-type: relayservice-appStream\r\n\r\n" +
	`{"errorCode":-1007,"closeReason":"device offline"}`

func TestParser_ErrorBody(t *testing.T) {
	var gotCode int
	var gotBody string
	for _, size := range []int{len(offlineResponse), 1} {
		p, c := newCaptureParser()
		p.OnError = func(code int, body []byte) { gotCode, gotBody = code, string(body) }
		for i := 0; i < len(offlineResponse); i += size {
			p.Feed([]byte(offlineResponse[i:min(i+size, len(offlineResponse))]))
		}
		if gotCode != 500 || gotBody != `{"errorCode":-1007,"closeReason":"device offline"}` {
			t.Fatalf("chunk %d: OnError(%d, %q)", size, gotCode, gotBody)
		}
		if !reflect.DeepEqual(c.status, []int{500}) || len(c.parts) != 0 || len(c.video) != 0 {
			t.Fatalf("chunk %d: status %v parts %v video %d", size, c.status, c.parts, len(c.video))
		}
	}
}

func TestParser_EmptyContentTypeAfterTSIsTS(t *testing.T) {
	a, b := tsBytes(1, 0x81), tsBytes(1, 0x82)
	c := feed(cat([]byte(okHead),
		part(DeviceBoundary, "video/mp2t", a, true, 1),
		part(DeviceBoundary, "", b, true, 2)))
	if len(c.parts) != 2 || !c.parts[1].TS || !c.parts[1].Video {
		t.Fatalf("parts = %+v", c.parts)
	}
	if !reflect.DeepEqual(c.tsFlag, []bool{true}) || !bytes.Equal(c.video, cat(a, b)) {
		t.Fatalf("ts flags %v, video %d bytes", c.tsFlag, len(c.video))
	}
}

func TestParser_BoundsHeadAndJSON(t *testing.T) {
	var p Parser
	p.Feed(bytes.Repeat([]byte("x"), 70<<10)) // a head that never ends
	if p.Err() == nil || len(p.buf) > 64<<10 {
		t.Fatalf("err %v, %d bytes held", p.Err(), len(p.buf))
	}
	var q Parser
	q.Feed([]byte("HTTP/1.1 200 OK\r\n\r\n--" + DeviceBoundary + "\r\nContent-Type: application/json\r\n\r\n"))
	for i := 0; i < 3 && q.Err() == nil; i++ {
		q.Feed(bytes.Repeat([]byte("{"), 1<<20)) // a JSON part without length that never ends
	}
	if q.Err() == nil || len(q.jsonBuf) > 1<<20 {
		t.Fatalf("err %v, %d JSON bytes held", q.Err(), len(q.jsonBuf))
	}
}
