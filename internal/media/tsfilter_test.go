package media

import (
	"bytes"
	"math/rand/v2"
	"testing"

	mt "github.com/armen181/Tapo/internal/media/mediatest"
)

const (
	pmtPID   = 0x1000
	videoPID = 0x100
	dataPID  = 0x101
)

func tables() []byte {
	return cat(mt.PAT(pmtPID), mt.PMT(pmtPID, mt.Stream{Type: 0x1B, PID: videoPID}, mt.Stream{Type: 0x90, PID: dataPID}))
}

// filteredTables is what the filter emits for tables(): the PMT rewritten
// to list only the video stream.
func filteredTables() []byte {
	return cat(mt.PAT(pmtPID), mt.PMT(pmtPID, mt.Stream{Type: 0x1B, PID: videoPID}))
}

func video(n byte) []byte { return mt.Packet(videoPID, false, []byte{n, n, n}) }
func data(n byte) []byte  { return mt.Packet(dataPID, false, []byte{n}) }

func cat(chunks ...[]byte) []byte { return bytes.Join(chunks, nil) }

func TestTSFilter_KeepsTablesAndVideo(t *testing.T) {
	f := NewTSFilter()
	in := cat(tables(), video(1), data(1), video(2), data(2), data(3), video(3))
	got := f.Write(in)
	want := cat(filteredTables(), video(1), video(2), video(3))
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
	if !bytes.Equal(got, cat(filteredTables(), video(1))) {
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
	if !bytes.Equal(got, cat(filteredTables(), video(1))) {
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

func TestTSFilter_RewritesPMTToVideoOnly(t *testing.T) {
	// The real PMT from a Tapo C100: H.264 on 0x44 plus G.711 audio as
	// private stream type 0x91 on 0x45, which ffmpeg can't identify.
	real := []byte{0x02, 0xB0, 0x17, 0x00, 0x01, 0xF1, 0x00, 0x00, 0xE0, 0x44, 0xF0, 0x00,
		0x1B, 0xE0, 0x44, 0xF0, 0x00, 0x91, 0xE0, 0x45, 0x80, 0x00, 0x18, 0xAD, 0xC0, 0xBE}
	if mt.CRC32MPEG2(real) != 0 {
		t.Fatal("fixture CRC is wrong")
	}
	f := NewTSFilter()
	got := f.Write(cat(mt.PAT(0x12), mt.Packet(0x12, true, append([]byte{0}, real...))))
	if len(got) != 2*188 {
		t.Fatalf("got %d bytes", len(got))
	}
	pmt := got[188:]
	section := pmt[5 : 5+3+int(pmt[6]&0x0F)<<8|int(pmt[7])]
	wantHead := []byte{0x02, 0xB0, 0x12, 0x00, 0x01, 0xF1, 0x00, 0x00, 0xE0, 0x44, 0xF0, 0x00, 0x1B, 0xE0, 0x44, 0xF0, 0x00}
	if !bytes.Equal(section[:len(section)-4], wantHead) {
		t.Fatalf("rewritten section % x", section)
	}
	if mt.CRC32MPEG2(section) != 0 {
		t.Fatalf("rewritten section has a bad CRC: % x", section)
	}
	if pmt[0] != 0x47 || pmt[1] != 0x40 || pmt[2] != 0x12 || pmt[4] != 0 {
		t.Fatalf("packet header or pointer_field changed: % x", pmt[:5])
	}
	if f.VideoPID() != 0x44 {
		t.Fatalf("VideoPID = %#x", f.VideoPID())
	}
}

func TestTSFilter_RewritesEveryPMTRepeat(t *testing.T) {
	f := NewTSFilter()
	got := f.Write(cat(tables(), video(1), tables()))
	want := cat(filteredTables(), video(1), filteredTables())
	if !bytes.Equal(got, want) {
		t.Fatalf("got %d bytes, want %d", len(got), len(want))
	}
}

func TestKeyframe_PESAware(t *testing.T) {
	pes := []byte{0, 0, 1, 0xE0, 0, 0, 0x80, 0, 0} // PES header, no optional fields
	p1 := append(append(append([]byte{}, pes...), bytes.Repeat([]byte{0x11}, 184-len(pes)-2)...), 0, 0)
	p2 := append([]byte{1, 0x67}, bytes.Repeat([]byte{0x22}, 182)...) // ...00 00 | 01 67: SPS split

	f := NewTSFilter()
	f.Write(tables())
	chunk := f.Write(cat(mt.Packet(videoPID, true, p1), mt.Packet(videoPID, false, p2)))
	if !f.Keyframe(chunk) {
		t.Fatal("an SPS start code split across two TS packets wasn't found")
	}

	// Split across two writes: reporting it on the second would start the
	// hub's keyframe group mid-frame (its first packet is in the first
	// write), so it is left to the next keyframe.
	g := NewTSFilter()
	g.Write(tables())
	c1, c2 := g.Write(mt.Packet(videoPID, true, p1)), g.Write(mt.Packet(videoPID, false, p2))
	if g.Keyframe(c1) || g.Keyframe(c2) {
		t.Fatal("an SPS split across two writes was reported (the group would start mid-frame)")
	}

	af := mt.Packet(videoPID, false, nil)
	af[3] = 0x30 // adaptation field + payload
	af[4] = 10
	copy(af[5:], []byte{0x00, 0, 0, 1, 0x67, 0, 0, 0, 0, 0}) // looks like an SPS, but isn't video
	for i := 15; i < len(af); i++ {
		af[i] = 0x33
	}
	h := NewTSFilter()
	h.Write(tables())
	if h.Keyframe(h.Write(af)) {
		t.Fatal("bytes in a TS adaptation field were taken for an SPS")
	}
}
