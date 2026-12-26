package relay

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/armen181/Tapo/internal/tapo"
)

// DialOptions configures one relay pull. Zero values take the defaults.
type DialOptions struct {
	TLSConfig *tls.Config   // default tapo.TLSConfig()
	LineEnd   string        // request head line ending, default "\r\n"
	Heartbeat time.Duration // default 15 s
	AckEvery  int           // stream_sequence ack interval in parts, default 25
	// IdleTimeout ends the session when no video arrives for this long
	// (default 20 s), so a stalled connection is renegotiated instead of
	// freezing viewers until TCP gives up.
	IdleTimeout time.Duration
	// Dial replaces the default verified-TLS dial (tests).
	Dial func(ctx context.Context, addr string) (net.Conn, error)
	// Raw, if set, receives every byte read from the relay.
	Raw io.Writer
	// OnVideo receives video bytes (copies), ts tells MPEG-TS from raw H.264.
	OnVideo func(b []byte, ts bool)
	// OnEvent receives human-readable log lines.
	OnEvent func(msg string)
}

// StatusError means the relay answered with a non-200 status. ErrorCode
// and Reason come from its JSON body when there is one.
type StatusError struct {
	Code      int
	ErrorCode int
	Reason    string
}

// codeDeviceOffline is the relay's errorCode for an offline camera.
const codeDeviceOffline = -1007

func (e *StatusError) Error() string {
	msg := fmt.Sprintf("relay: HTTP status %d", e.Code)
	if e.Reason != "" {
		msg += ": " + e.Reason
	}
	if e.ErrorCode != 0 {
		msg += fmt.Sprintf(" (error %d)", e.ErrorCode)
	}
	return msg
}

// Permanent reports that retrying won't help (the camera is offline).
func (e *StatusError) Permanent() bool { return e.ErrorCode == codeDeviceOffline }

// ErrClosed is the session error after Close.
var ErrClosed = errors.New("relay: session closed")

const (
	dialTimeout  = 10 * time.Second
	writeTimeout = 10 * time.Second
	stopTimeout  = 500 * time.Millisecond
	// errBodyTimeout bounds the wait for a non-200 response's body.
	errBodyTimeout = 3 * time.Second
)

// Session is one relay pull: an endless POST whose response carries video.
// The relay ends it after about a minute; the caller then negotiates again.
type Session struct {
	conn      net.Conn
	opt       DialOptions
	parser    Parser
	bytes     atomic.Int64
	lastVideo atomic.Int64 // unix nanos of the last video bytes

	wmu sync.Mutex // serializes writes

	mu        sync.Mutex
	sessionID string
	badStatus int // non-200 status seen, waiting for its body
	seq       int
	lastAck   int
	err       error

	done      chan struct{}
	readDone  chan struct{} // closed when the read loop (and its callbacks) ended
	doneOnce  sync.Once
	closeOnce sync.Once
}

var (
	sessionIDRe = regexp.MustCompile(`"session_id"\s*:\s*"([^"]+)"`)
	eventTypeRe = regexp.MustCompile(`"event_type"\s*:\s*"([^"]+)"`)
)

// Dial connects to the relay, sends the request head and the preview
// request, and starts reading. Cancelling ctx closes the session.
func Dial(ctx context.Context, info *StreamInfo, opt DialOptions) (*Session, error) {
	if opt.LineEnd == "" {
		opt.LineEnd = "\r\n"
	}
	if opt.Heartbeat <= 0 {
		opt.Heartbeat = 15 * time.Second
	}
	if opt.AckEvery <= 0 {
		opt.AckEvery = 25
	}
	if opt.IdleTimeout <= 0 {
		opt.IdleTimeout = 20 * time.Second
	}
	if opt.Dial == nil {
		cfg := opt.TLSConfig
		if cfg == nil {
			cfg = tapo.TLSConfig()
		}
		opt.Dial = func(ctx context.Context, addr string) (net.Conn, error) {
			host, _, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			c := cfg.Clone()
			c.ServerName = host
			d := tls.Dialer{NetDialer: &net.Dialer{Timeout: dialTimeout}, Config: c}
			return d.DialContext(ctx, "tcp", addr)
		}
	}
	addr := info.Host
	if _, _, err := net.SplitHostPort(addr); err != nil {
		addr = net.JoinHostPort(addr, "443")
	}
	conn, err := opt.Dial(ctx, addr)
	if err != nil {
		return nil, fmt.Errorf("relay: connect %s: %w", addr, err)
	}
	s := &Session{conn: conn, opt: opt, done: make(chan struct{}), readDone: make(chan struct{})}
	s.lastVideo.Store(time.Now().UnixNano())
	s.parser = Parser{OnStatus: s.onStatus, OnPart: s.onPart, OnVideo: s.onVideo, OnJSON: s.onJSON, OnError: s.onError}
	first := append(RequestHead(info, opt.LineEnd), JSONPart(PreviewJSON(0, info.Quality))...)
	if err := s.write(first); err != nil {
		conn.Close()
		return nil, fmt.Errorf("relay: send request: %w", err)
	}
	go s.readLoop()
	go s.heartbeatLoop()
	go s.watchdog()
	go func() {
		select {
		case <-ctx.Done():
			s.Close()
		case <-s.done:
		}
	}()
	return s, nil
}

// Done is closed when the session has ended.
func (s *Session) Done() <-chan struct{} { return s.done }

// ReadDone is closed once the read loop has returned: no callback (OnVideo,
// Raw) runs after it. Done can close earlier, while a read is in flight.
func (s *Session) ReadDone() <-chan struct{} { return s.readDone }

// Err tells why the session ended (nil while running).
func (s *Session) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

// BytesReceived counts all bytes read from the relay.
func (s *Session) BytesReceived() int64 { return s.bytes.Load() }

// Close sends a best-effort stop-preview (so the relay frees the camera at
// once) and closes the connection. Safe to call more than once.
func (s *Session) Close() error {
	s.closeOnce.Do(func() {
		select {
		case <-s.done:
		default:
			s.mu.Lock()
			s.seq++
			seq, id := s.seq, s.sessionID
			s.mu.Unlock()
			var h []Header
			if id != "" {
				h = append(h, Header{"X-Session-Id", id})
			}
			// The deadline first: it also cuts short a write that blocks
			// while holding wmu, so Close never waits out writeTimeout.
			_ = s.conn.SetWriteDeadline(time.Now().Add(stopTimeout))
			s.wmu.Lock()
			_ = s.conn.SetWriteDeadline(time.Now().Add(stopTimeout))
			_, _ = s.conn.Write(JSONPart(StopJSON(seq), h...))
			s.wmu.Unlock()
		}
		s.finish(ErrClosed)
	})
	return nil
}

func (s *Session) finish(err error) {
	s.mu.Lock()
	if s.err == nil {
		s.err = err
	}
	s.mu.Unlock()
	s.doneOnce.Do(func() { close(s.done) })
	s.conn.Close()
}

func (s *Session) write(b []byte) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	_ = s.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	_, err := s.conn.Write(b)
	return err
}

func (s *Session) event(format string, args ...any) {
	if s.opt.OnEvent != nil {
		s.opt.OnEvent(fmt.Sprintf(format, args...))
	}
}

func (s *Session) readLoop() {
	defer close(s.readDone)
	buf := make([]byte, 64<<10)
	for {
		n, err := s.conn.Read(buf)
		if n > 0 {
			s.bytes.Add(int64(n))
			if s.opt.Raw != nil {
				_, _ = s.opt.Raw.Write(buf[:n])
			}
			s.parser.Feed(buf[:n])
			if perr := s.parser.Err(); perr != nil {
				s.finish(perr) // would need unbounded memory: give up on this session
				return
			}
		}
		if err != nil {
			s.mu.Lock()
			bad := s.badStatus
			s.mu.Unlock()
			if bad != 0 {
				err = &StatusError{Code: bad}
			}
			s.finish(err)
			return
		}
	}
}

func (s *Session) heartbeatLoop() {
	t := time.NewTicker(s.opt.Heartbeat)
	defer t.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-t.C:
			if err := s.write(JSONPart(HeartbeatJSON)); err != nil {
				s.finish(err)
				return
			}
		}
	}
}

func (s *Session) onVideo(b []byte, ts bool) {
	s.lastVideo.Store(time.Now().UnixNano())
	if s.opt.OnVideo != nil {
		s.opt.OnVideo(b, ts)
	}
}

// watchdog ends the session when video stops arriving.
func (s *Session) watchdog() {
	t := time.NewTicker(s.opt.IdleTimeout / 4)
	defer t.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-t.C:
			if idle := time.Since(time.Unix(0, s.lastVideo.Load())); idle > s.opt.IdleTimeout {
				s.event("no video for %v, closing", idle.Round(time.Second))
				s.mu.Lock()
				if s.err == nil {
					s.err = fmt.Errorf("relay: no video for %v", s.opt.IdleTimeout)
				}
				s.mu.Unlock()
				s.Close() // also sends stop-preview
				return
			}
		}
	}
}

func (s *Session) onStatus(code int) {
	s.event("relay status %d", code)
	if code == 200 {
		return
	}
	s.mu.Lock()
	s.badStatus = code
	s.mu.Unlock()
	// Don't wait forever for an error body that never comes.
	time.AfterFunc(errBodyTimeout, func() { s.finish(&StatusError{Code: code}) })
}

// onError turns the relay's error body into the session error.
func (s *Session) onError(code int, body []byte) {
	var e struct {
		ErrorCode   int    `json:"errorCode"`
		CloseReason string `json:"closeReason"`
	}
	_ = json.Unmarshal(body, &e)
	s.finish(&StatusError{Code: code, ErrorCode: e.ErrorCode, Reason: e.CloseReason})
}

// onPart acks every AckEvery video parts, like the app's VideoStreamConnection;
// without it the relay throttles or drops the pull.
func (s *Session) onPart(pi PartInfo) {
	if !pi.Video || pi.Sequence <= 0 {
		return
	}
	s.mu.Lock()
	if pi.Sequence-s.lastAck < s.opt.AckEvery {
		s.mu.Unlock()
		return
	}
	s.lastAck = pi.Sequence
	id := s.sessionID
	s.mu.Unlock()
	h := []Header{{"X-Data-Received", strconv.Itoa(pi.Sequence)}}
	if id != "" {
		h = append(h, Header{"X-Session-Id", id})
	}
	if err := s.write(JSONPart(StreamSequenceJSON, h...)); err != nil {
		s.finish(err)
	}
}

func (s *Session) onJSON(body []byte) {
	if m := sessionIDRe.FindSubmatch(body); m != nil {
		s.mu.Lock()
		changed := s.sessionID != string(m[1])
		s.sessionID = string(m[1])
		s.mu.Unlock()
		if changed {
			s.event("relay session %s", m[1])
		}
	}
	if m := eventTypeRe.FindSubmatch(body); m != nil && string(m[1]) != "heartbeat" {
		s.event("relay event %s", m[1])
	}
}
