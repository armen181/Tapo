package relay

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// syncBuf is a goroutine-safe byte buffer.
type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// fakeRelay accepts one connection and records what the client sends.
type fakeRelay struct {
	t     *testing.T
	ln    net.Listener
	conn  net.Conn
	ready chan struct{}
	got   syncBuf
}

func newFakeRelay(t *testing.T) *fakeRelay {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	fr := &fakeRelay{t: t, ln: ln, ready: make(chan struct{})}
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		fr.conn = c
		close(fr.ready)
		buf := make([]byte, 4096)
		for {
			n, err := c.Read(buf)
			fr.got.Write(buf[:n])
			if err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() {
		ln.Close()
		if fr.conn != nil {
			fr.conn.Close()
		}
	})
	return fr
}

func (fr *fakeRelay) opts() DialOptions {
	return DialOptions{
		Dial: func(ctx context.Context, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "tcp", fr.ln.Addr().String())
		},
		OnVideo: func([]byte, bool) {},
	}
}

func (fr *fakeRelay) send(b []byte) {
	fr.t.Helper()
	<-fr.ready
	if _, err := fr.conn.Write(b); err != nil {
		fr.t.Fatalf("fake relay write: %v", err)
	}
}

// waitFor polls until the client has sent substr.
func (fr *fakeRelay) waitFor(substr string, d time.Duration) {
	fr.t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if strings.Contains(fr.got.String(), substr) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	fr.t.Fatalf("client never sent %q; got:\n%s", substr, fr.got.String())
}

func waitDone(t *testing.T, s *Session, d time.Duration) {
	t.Helper()
	select {
	case <-s.Done():
	case <-time.After(d):
		t.Fatal("session not done")
	}
}

var sessInfo = &StreamInfo{Host: "relay.example", Path: "/relayservice?x=1", AuthToken: "tok", ClientUUID: "T-1", ClientModel: "C200"}

func sessionPart(id string) []byte {
	return part(DeviceBoundary, "application/json", []byte(`{"type": "response", "seq": 0, "params": {"session_id": "`+id+`", "error_code": 0}}`), true, 0)
}

func TestSession_HeadPreviewHeartbeat(t *testing.T) {
	fr := newFakeRelay(t)
	o := fr.opts()
	o.Heartbeat = 50 * time.Millisecond
	s, err := Dial(context.Background(), sessInfo, o)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	fr.waitFor("POST /relayservice?x=1 HTTP/1.1\r\n", time.Second)
	got := fr.got.String()
	for _, want := range []string{"X-token: tok\r\n", "Content-Length: 9223372036854775807\r\n"} {
		if !strings.Contains(got, want) {
			t.Fatalf("head missing %q", want)
		}
	}
	fr.waitFor(`"preview"`, time.Second)
	deadline := time.Now().Add(time.Second)
	for strings.Count(fr.got.String(), HeartbeatJSON) < 2 { // hello + one periodic
		if time.Now().After(deadline) {
			t.Fatal("no periodic heartbeat")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestSession_VideoAndAcks(t *testing.T) {
	fr := newFakeRelay(t)
	var mu sync.Mutex
	total, sawTS := 0, false
	o := fr.opts()
	o.OnVideo = func(b []byte, ts bool) {
		mu.Lock()
		total += len(b)
		sawTS = sawTS || ts
		mu.Unlock()
	}
	s, err := Dial(context.Background(), sessInfo, o)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	stream := cat([]byte(okHead), sessionPart("S1"))
	for seq := 1; seq <= 30; seq++ {
		stream = append(stream, part(DeviceBoundary, "video/mp2t", tsBytes(1, byte(seq)), true, seq)...)
	}
	fr.send(stream)
	fr.waitFor("X-Data-Received: 25\r\n", time.Second)
	fr.waitFor("X-Session-Id: S1\r\n", time.Second)
	deadline := time.Now().Add(time.Second)
	for {
		mu.Lock()
		n, ts := total, sawTS
		mu.Unlock()
		if n == 30*188 && ts {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("video bytes %d (want %d), ts %v", n, 30*188, ts)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if strings.Contains(fr.got.String(), "X-Data-Received: 30") {
		t.Fatal("acked before 25 more parts arrived")
	}
}

func TestSession_StatusError(t *testing.T) {
	fr := newFakeRelay(t)
	s, err := Dial(context.Background(), sessInfo, fr.opts())
	if err != nil {
		t.Fatal(err)
	}
	fr.send([]byte("HTTP/1.1 401 Unauthorized\r\n\r\n"))
	waitDone(t, s, time.Second)
	var se *StatusError
	if !errors.As(s.Err(), &se) || se.Code != 401 {
		t.Fatalf("Err = %v", s.Err())
	}
}

func TestSession_CloseSendsStop(t *testing.T) {
	fr := newFakeRelay(t)
	known := make(chan struct{})
	var once sync.Once
	o := fr.opts()
	o.OnEvent = func(msg string) {
		if strings.Contains(msg, "S1") {
			once.Do(func() { close(known) })
		}
	}
	s, err := Dial(context.Background(), sessInfo, o)
	if err != nil {
		t.Fatal(err)
	}
	fr.send(cat([]byte(okHead), sessionPart("S1")))
	select {
	case <-known:
	case <-time.After(time.Second):
		t.Fatal("session id never reported")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	fr.waitFor(`"stop": "preview"`, time.Second)
	if stop := fr.got.String()[strings.LastIndex(fr.got.String(), "----client"):]; !strings.Contains(stop, "X-Session-Id: S1\r\n") {
		t.Fatalf("stop part without session id: %q", stop)
	}
	waitDone(t, s, time.Second)
	if err := s.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

func TestSession_RelayCloses(t *testing.T) {
	fr := newFakeRelay(t)
	s, err := Dial(context.Background(), sessInfo, fr.opts())
	if err != nil {
		t.Fatal(err)
	}
	<-fr.ready
	fr.conn.Close()
	waitDone(t, s, time.Second)
	if s.Err() == nil {
		t.Fatal("Err is nil after the relay closed")
	}
}

func TestSession_ContextCancel(t *testing.T) {
	fr := newFakeRelay(t)
	ctx, cancel := context.WithCancel(context.Background())
	s, err := Dial(ctx, sessInfo, fr.opts())
	if err != nil {
		t.Fatal(err)
	}
	fr.waitFor(`"preview"`, time.Second)
	cancel()
	waitDone(t, s, time.Second)
	fr.waitFor(`"stop": "preview"`, time.Second)
}

func TestSession_RawTap(t *testing.T) {
	fr := newFakeRelay(t)
	var raw syncBuf
	o := fr.opts()
	o.Raw = &raw
	s, err := Dial(context.Background(), sessInfo, o)
	if err != nil {
		t.Fatal(err)
	}
	sent := cat([]byte(okHead), sessionPart("S1"), part(DeviceBoundary, "video/mp2t", tsBytes(2, 9), true, 1))
	fr.send(sent)
	fr.conn.Close()
	waitDone(t, s, time.Second)
	if raw.String() != string(sent) {
		t.Fatalf("raw tap has %d bytes, want %d", len(raw.String()), len(sent))
	}
	if s.BytesReceived() != int64(len(sent)) {
		t.Fatalf("BytesReceived = %d", s.BytesReceived())
	}
}

func TestDial_VerifiesCertificates(t *testing.T) {
	srv := httptest.NewTLSServer(http.NotFoundHandler()) // self-signed, not TP-Link
	defer srv.Close()
	info := *sessInfo
	info.Host = srv.Listener.Addr().String()
	_, err := Dial(context.Background(), &info, DialOptions{OnVideo: func([]byte, bool) {}})
	var ua x509.UnknownAuthorityError
	if !errors.As(err, &ua) {
		t.Fatalf("err = %v, want an unknown-authority certificate error", err)
	}
}

func TestSession_StatusErrorReason(t *testing.T) {
	fr := newFakeRelay(t)
	s, err := Dial(context.Background(), sessInfo, fr.opts())
	if err != nil {
		t.Fatal(err)
	}
	fr.send([]byte(offlineResponse))
	waitDone(t, s, time.Second)
	var se *StatusError
	if !errors.As(s.Err(), &se) || se.Code != 500 || se.ErrorCode != -1007 || se.Reason != "device offline" {
		t.Fatalf("Err = %#v", s.Err())
	}
	if !strings.Contains(se.Error(), "device offline") || !se.Permanent() {
		t.Fatalf("Error() = %q, Permanent() = %v", se.Error(), se.Permanent())
	}
	if (&StatusError{Code: 401}).Permanent() {
		t.Fatal("a plain 401 must not be permanent")
	}
}

func TestSession_VideoWatchdog(t *testing.T) {
	fr := newFakeRelay(t)
	o := fr.opts()
	o.IdleTimeout = 200 * time.Millisecond
	o.Heartbeat = 50 * time.Millisecond
	s, err := Dial(context.Background(), sessInfo, o)
	if err != nil {
		t.Fatal(err)
	}
	// One video part, then only relay heartbeats on an open connection.
	fr.send(cat([]byte(okHead), sessionPart("S1"), part(DeviceBoundary, "video/mp2t", tsBytes(1, 1), true, 1)))
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		for {
			select {
			case <-stop:
				return
			case <-time.After(50 * time.Millisecond):
				fr.conn.Write(part(DeviceBoundary, "application/json", []byte(HeartbeatJSON), true, 0))
			}
		}
	}()
	waitDone(t, s, 2*time.Second)
	if err := s.Err(); err == nil || !strings.Contains(err.Error(), "no video") {
		t.Fatalf("Err = %v, want a no-video timeout", err)
	}
}

func TestSession_CloseDoesNotWaitForBlockedWrite(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c2.Close()
	s := &Session{conn: c1, done: make(chan struct{})}
	go func() { _ = s.write(make([]byte, 1<<20)) }() // nobody reads: blocks
	time.Sleep(50 * time.Millisecond)
	start := time.Now()
	s.Close()
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("Close took %v behind a blocked write", d)
	}
}

func TestSession_ParserErrorEndsSession(t *testing.T) {
	fr := newFakeRelay(t)
	s, err := Dial(context.Background(), sessInfo, fr.opts())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	fr.send(bytes.Repeat([]byte("x"), 70<<10)) // a head that never ends
	waitDone(t, s, 2*time.Second)
	if s.Err() == nil || !strings.Contains(s.Err().Error(), "head") {
		t.Fatalf("err %v", s.Err())
	}
}

func TestSession_ReadDoneAfterCallbacks(t *testing.T) {
	fr := newFakeRelay(t)
	var finished atomic.Bool
	started := make(chan struct{}, 1)
	o := fr.opts()
	o.OnVideo = func([]byte, bool) {
		select {
		case started <- struct{}{}:
		default:
		}
		time.Sleep(200 * time.Millisecond)
		finished.Store(true)
	}
	s, err := Dial(context.Background(), sessInfo, o)
	if err != nil {
		t.Fatal(err)
	}
	fr.send([]byte("HTTP/1.1 200 OK\r\n\r\n--" + DeviceBoundary + "\r\nContent-Type: video/mp2t\r\nContent-Length: 4\r\n\r\nabcd"))
	<-started
	s.Close()
	<-s.Done()
	<-s.ReadDone()
	if !finished.Load() {
		t.Fatal("ReadDone closed while a callback was still running (capture reads its counters too early)")
	}
}
