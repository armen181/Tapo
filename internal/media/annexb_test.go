package media

import (
	"bytes"
	"testing"

	mt "github.com/armen181/Tapo/internal/media/mediatest"
)

func TestAnnexBSync_DropsUntilSPS(t *testing.T) {
	var s AnnexBSync
	junk := bytes.Repeat([]byte{0xAB}, 30)
	got := s.Write(cat(junk, mt.H264Delta(), mt.H264Keyframe()))
	if !bytes.Equal(got, mt.H264Keyframe()) {
		t.Fatalf("got % x", got)
	}
	if next := s.Write(mt.H264Delta()); !bytes.Equal(next, mt.H264Delta()) {
		t.Fatalf("after sync: % x", next)
	}
}

func TestAnnexBSync_SPSAcrossWrites(t *testing.T) {
	var s AnnexBSync
	first := s.Write(cat(bytes.Repeat([]byte{0xAB}, 20), []byte{0, 0}))
	second := s.Write([]byte{1, 0x67, 0x42, 0x00, 0x1E})
	if len(first) != 0 || !bytes.Equal(second, []byte{0, 0, 1, 0x67, 0x42, 0x00, 0x1E}) {
		t.Fatalf("first % x, second % x", first, second)
	}
}

func TestAnnexBSync_GiveUp(t *testing.T) {
	var s AnnexBSync
	if got := s.Write(bytes.Repeat([]byte{0xAB}, 2<<20+1)); len(got) != 0 {
		t.Fatalf("junk forwarded: %d bytes", len(got))
	}
	if got := s.Write(mt.H264Delta()); !bytes.Equal(got, mt.H264Delta()) {
		t.Fatalf("after give-up: % x", got)
	}
}

func TestAnnexBSync_Reset(t *testing.T) {
	var s AnnexBSync
	s.Write(mt.H264Keyframe())
	s.Reset()
	if got := s.Write(mt.H264Delta()); len(got) != 0 {
		t.Fatalf("delta forwarded after Reset: % x", got)
	}
}
