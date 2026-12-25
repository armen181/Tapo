package relay

import (
	"bytes"
	"strconv"
	"strings"
)

// PartInfo describes one part of the relay's multipart response.
type PartInfo struct {
	ContentType string // lowercased; may be empty
	Length      int    // -1 when the part has no Content-Length
	Sequence    int    // X-Data-Sequence, 0 when absent
	Video       bool   // forwarded to OnVideo
	TS          bool   // MPEG-TS (else raw H.264 or unknown)
}

// Parser incrementally splits the relay response (HTTP head + endless
// multipart/mixed body) into video bytes and JSON control messages.
// Callbacks may be nil. Bytes passed to OnVideo/OnJSON are copies.
type Parser struct {
	OnStatus func(code int)
	OnPart   func(PartInfo)
	OnVideo  func(b []byte, ts bool)
	OnJSON   func(body []byte)

	buf     []byte
	state   int
	cur     PartInfo
	isJSON  bool
	remain  int
	jsonBuf []byte
	seenTS  bool
}

const (
	stHead = iota
	stBoundary
	stHeaders
	stBody
)

const maxHeaderBlock = 8192

var (
	crlfcrlf   = []byte("\r\n\r\n")
	boundaries = [][]byte{[]byte(DeviceBoundary), []byte(ClientBoundary)}
	// A part body ends at CRLF + "--" + boundary (standard) or CRLF + boundary.
	bodyEnds = [][]byte{
		[]byte("\r\n--" + DeviceBoundary), []byte("\r\n" + DeviceBoundary),
		[]byte("\r\n--" + ClientBoundary), []byte("\r\n" + ClientBoundary),
	}
	boundaryKeep = len(DeviceBoundary) - 1
	bodyHoldback = len("\r\n--"+DeviceBoundary) - 1
)

// Reset prepares for a new upstream connection.
func (p *Parser) Reset() {
	*p = Parser{OnStatus: p.OnStatus, OnPart: p.OnPart, OnVideo: p.OnVideo, OnJSON: p.OnJSON}
}

// Feed consumes the next bytes read from the relay.
func (p *Parser) Feed(data []byte) {
	p.buf = append(p.buf, data...)
	off := 0
loop:
	for {
		rest := p.buf[off:]
		switch p.state {
		case stHead:
			i := bytes.Index(rest, crlfcrlf)
			if i < 0 {
				break loop
			}
			p.status(rest[:i])
			off += i + 4
			p.state = stBoundary
		case stBoundary:
			i, n := earliest(rest, boundaries)
			if i < 0 {
				if len(rest) > boundaryKeep {
					off += len(rest) - boundaryKeep
				}
				break loop
			}
			off += i + n
			p.state = stHeaders
		case stHeaders:
			i := bytes.Index(rest, crlfcrlf)
			if i > maxHeaderBlock || (i < 0 && len(rest) > maxHeaderBlock) {
				p.state = stBoundary // garbage: resync on the next boundary
				continue
			}
			if i < 0 {
				break loop
			}
			p.startPart(string(rest[:i]))
			off += i + 4
			p.state = stBody
		case stBody:
			if p.remain == 0 {
				p.endPart()
				continue
			}
			if len(rest) == 0 {
				break loop
			}
			if p.remain > 0 {
				n := min(p.remain, len(rest))
				p.body(rest[:n])
				p.remain -= n
				off += n
				continue
			}
			i, _ := earliest(rest, bodyEnds)
			if i < 0 {
				if len(rest) > bodyHoldback {
					n := len(rest) - bodyHoldback
					p.body(rest[:n])
					off += n
				}
				break loop
			}
			p.body(rest[:i])
			off += i // the delimiter is matched by stBoundary
			p.endPart()
		}
	}
	n := copy(p.buf, p.buf[off:])
	p.buf = p.buf[:n]
}

func (p *Parser) status(head []byte) {
	line, _, _ := strings.Cut(string(head), "\r\n")
	f := strings.Fields(line)
	if len(f) >= 2 && p.OnStatus != nil {
		if code, err := strconv.Atoi(f[1]); err == nil {
			p.OnStatus(code)
		}
	}
}

func (p *Parser) startPart(h string) {
	pi := PartInfo{Length: -1}
	for _, line := range strings.Split(h, "\r\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "content-type":
			pi.ContentType = strings.ToLower(v)
		case "content-length":
			if n, err := strconv.Atoi(v); err == nil && n >= 0 {
				pi.Length = n
			}
		case "x-data-sequence":
			pi.Sequence, _ = strconv.Atoi(v)
		}
	}
	ct := pi.ContentType
	pi.TS = strings.Contains(ct, "mp2t") || strings.Contains(ct, "mpeg")
	if pi.TS {
		p.seenTS = true
	}
	// Forward everything that isn't JSON, except audio once TS was seen
	// (parts with an empty content type do carry video).
	p.isJSON = strings.Contains(ct, "json")
	pi.Video = !p.isJSON && (!p.seenTS || !strings.Contains(ct, "audio"))
	p.cur = pi
	p.remain = pi.Length
	p.jsonBuf = p.jsonBuf[:0]
	if p.OnPart != nil {
		p.OnPart(pi)
	}
}

func (p *Parser) body(b []byte) {
	if len(b) == 0 {
		return
	}
	switch {
	case p.cur.Video:
		if p.OnVideo != nil {
			p.OnVideo(bytes.Clone(b), p.cur.TS)
		}
	case p.isJSON:
		p.jsonBuf = append(p.jsonBuf, b...)
	}
}

func (p *Parser) endPart() {
	if p.isJSON && p.OnJSON != nil {
		p.OnJSON(bytes.Clone(p.jsonBuf))
	}
	p.isJSON = false
	p.jsonBuf = p.jsonBuf[:0]
	p.remain = -1
	p.cur = PartInfo{}
	p.state = stBoundary
}

// earliest returns the first index of any needle in b and that needle's length.
func earliest(b []byte, needles [][]byte) (int, int) {
	best, bestLen := -1, 0
	for _, n := range needles {
		if i := bytes.Index(b, n); i >= 0 && (best < 0 || i < best) {
			best, bestLen = i, len(n)
		}
	}
	return best, bestLen
}
