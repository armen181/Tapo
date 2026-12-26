package audio

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"

	"github.com/armen181/Tapo/internal/media"
)

func TestDecodeG711(t *testing.T) {
	u := DecodeG711(media.PCMU, []byte{0xFF, 0x00, 0x80, 0x7F})
	if u[0] != 0 || u[1] != -32124 || u[2] != 32124 || u[3] != 0 {
		t.Fatalf("µ-law %v", u)
	}
	a := DecodeG711(media.PCMA, []byte{0xD5, 0x55, 0x2A, 0xAA})
	if a[0] != 8 || a[1] != -8 || a[2] != -32256 || a[3] != 32256 {
		t.Fatalf("A-law %v", a)
	}
}

func TestUpsample2(t *testing.T) {
	if got := Upsample2([]int16{1, -2, 3}); len(got) != 6 || got[0] != 1 || got[1] != 1 || got[2] != -2 || got[5] != 3 {
		t.Fatalf("Upsample2 = %v", got)
	}
}

func pcm(b []byte) []int16 {
	out := make([]int16, len(b)/2)
	for i := range out {
		out[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
	}
	return out
}

func TestStream_ReadSilenceWhenEmpty(t *testing.T) {
	s := NewStream()
	p := bytes.Repeat([]byte{0xAA}, 64)
	n, err := s.Read(p)
	if err != nil || n != len(p) || !bytes.Equal(p, make([]byte, 64)) {
		t.Fatalf("Read on empty: %d %v % x", n, err, p[:8])
	}
}

func TestStream_Order(t *testing.T) {
	s := NewStream()
	// 0.3 s of µ-law at 16 kHz: first half 0x80 (32124), second half 0x00 (-32124)
	s.Push(media.AudioChunk{Codec: media.PCMU, Rate: 16000, Data: bytes.Repeat([]byte{0x80}, 2400)})
	s.Push(media.AudioChunk{Codec: media.PCMU, Rate: 16000, Data: bytes.Repeat([]byte{0x00}, 2400)})
	out := make([]byte, 4800*2)
	if n, _ := s.Read(out); n != len(out) {
		t.Fatalf("read %d", n)
	}
	got := pcm(out)
	if got[0] != 32124 || got[2399] != 32124 || got[2400] != -32124 || got[4799] != -32124 {
		t.Fatalf("order wrong: %d %d %d %d", got[0], got[2399], got[2400], got[4799])
	}
}

func TestStream_WaitsAfterUnderrun(t *testing.T) {
	s := NewStream()
	s.Push(media.AudioChunk{Codec: media.PCMU, Rate: 16000, Data: bytes.Repeat([]byte{0x80}, 160)}) // 10 ms
	out := make([]byte, 320)
	s.Read(out)
	if pcm(out)[0] != 0 {
		t.Fatal("played 10 ms right away: it should gather a little first (no choppy sound)")
	}
	s.Push(media.AudioChunk{Codec: media.PCMU, Rate: 16000, Data: bytes.Repeat([]byte{0x80}, 4000)}) // +250 ms
	s.Read(out)
	if pcm(out)[0] != 32124 {
		t.Fatal("didn't play once enough was buffered")
	}
}

func TestStream_Bounded(t *testing.T) {
	s := NewStream()
	for i := 0; i < 20; i++ { // 2 s
		s.Push(media.AudioChunk{Codec: media.PCMU, Rate: 16000, Data: bytes.Repeat([]byte{byte(0x80 + i)}, 1600)})
	}
	if b := s.Buffered(); b > 500*time.Millisecond {
		t.Fatalf("buffered %v, want ≤ 500 ms", b)
	}
	out := make([]byte, 2)
	s.Read(out)
	if first := pcm(out)[0]; first == DecodeG711(media.PCMU, []byte{0x80})[0] {
		t.Fatal("kept the oldest audio instead of the newest")
	}
}

func TestStream_8kUpsampled(t *testing.T) {
	s := NewStream()
	s.Push(media.AudioChunk{Codec: media.PCMA, Rate: 8000, Data: bytes.Repeat([]byte{0xD5}, 80)}) // 10 ms
	if b := s.Buffered(); b != 10*time.Millisecond {
		t.Fatalf("buffered %v, want 10ms (80 samples at 8 kHz → 160 at 16 kHz)", b)
	}
}
