package media

import (
	"bytes"
	"math/rand/v2"
	"testing"

	mt "tapo-go/internal/media/mediatest"
)

const (
	pmtPID   = 0x1000
	videoPID = 0x100
	dataPID  = 0x101
)

func tables() []byte {
	return cat(mt.PAT(pmtPID), mt.PMT(pmtPID, mt.Stream{Type: 0x1B, PID: videoPID}, mt.Stream{Type: 0x90, PID: dataPID}))
}

func video(n byte) []byte { return mt.Packet(videoPID, false, []byte{n, n, n}) }
func data(n byte) []byte  { return mt.Packet(dataPID, false, []byte{n}) }

func cat(chunks ...[]byte) []byte { return bytes.Join(chunks, nil) }

func TestTSFilter_KeepsTablesAndVideo(t *testing.T) {
	f := NewTSFilter()
	in := cat(tables(), video(1), data(1), video(2), data(2), data(3), video(3))
	got := f.Write(in)
	want := cat(tables(), video(1), video(2), video(3))
	if !bytes.Equal(got, want) {
		t.Fatalf("got %d bytes, want %d", len(got), len(want))
	}
	if f.VideoPID() != videoPID {
		t.Fatalf("VideoPID = %#x", f.VideoPID())
	}
}

func TestTSFilter_SplitWrites(t *testing.T) {
	in := cat(tables(), video(1), data(1), video(2), data(2), video(3))
	want := NewTSFilter().Write(in)
	f := NewTSFilter()
	var got []byte
	for i := 0; i < len(in); i += 100 {
		got = append(got, f.Write(in[i:min(i+100, len(in))])...)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("split output %d bytes, whole %d", len(got), len(want))
	}
}

func TestTSFilter_Realign(t *testing.T) {
	junk := bytes.Repeat([]byte{0x12}, 50)
	got := NewTSFilter().Write(cat(junk, tables(), video(1)))
	if !bytes.Equal(got, cat(tables(), video(1))) {
		t.Fatalf("got %d bytes", len(got))
	}
}

func TestTSFilter_NonTSDropped(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	junk := make([]byte, 4000)
	for i := range junk {
		junk[i] = byte(r.UintN(256))
		if junk[i] == 0x47 {
			junk[i] = 0x48
		}
	}
	if got := NewTSFilter().Write(junk); len(got) != 0 {
		t.Fatalf("kept %d bytes of junk", len(got))
	}
}

func TestTSFilter_DropsBeforePMT(t *testing.T) {
	got := NewTSFilter().Write(cat(video(9), tables(), video(1)))
	if !bytes.Equal(got, cat(tables(), video(1))) {
		t.Fatalf("got %d bytes", len(got))
	}
}

func TestTSFilter_NoPMTFallback(t *testing.T) {
	f := NewTSFilter()
	var in []byte
	for i := 0; i < 601; i++ {
		in = append(in, video(byte(i))...)
	}
	if got := f.Write(in); len(got) != 188 {
		t.Fatalf("forwarded %d bytes, want exactly one packet", len(got))
	}
}

func TestTSFilter_ResetCarryKeepsPID(t *testing.T) {
	f := NewTSFilter()
	f.Write(tables())
	f.Write(video(1)[:94]) // connection dies mid-packet
	f.ResetCarry()
	if got := f.Write(video(2)); !bytes.Equal(got, video(2)) {
		t.Fatalf("got %d bytes after reset", len(got))
	}
	if f.VideoPID() != videoPID {
		t.Fatal("video PID forgotten across ResetCarry")
	}
}

func TestTSFilter_CarriedPacketIsFiltered(t *testing.T) {
	f := NewTSFilter()
	f.Write(tables())
	d := data(1)
	got := cat(f.Write(d[:100]), f.Write(d[100:]))
	if len(got) != 0 {
		t.Fatalf("data packet reassembled from carry was forwarded (%d bytes)", len(got))
	}
}

func TestContainsSPS(t *testing.T) {
	cases := []struct {
		b    []byte
		want bool
	}{
		{[]byte{0, 0, 1, 0x67, 1}, true},
		{[]byte{9, 0, 0, 0, 1, 0x27, 1}, true},
		{[]byte{0, 0, 1, 0x41, 1}, false},
		{[]byte{0, 0, 1}, false},
		{nil, false},
	}
	for _, c := range cases {
		if got := ContainsSPS(c.b); got != c.want {
			t.Errorf("ContainsSPS(% x) = %v", c.b, got)
		}
	}
}
