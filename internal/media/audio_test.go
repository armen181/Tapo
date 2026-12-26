package media

import (
	"bytes"
	"testing"

	mt "github.com/armen181/Tapo/internal/media/mediatest"
)

const audioPID = 0x45

func audioTables(typ, rateIndex int) []byte {
	return cat(mt.PAT(pmtPID), mt.PMT(pmtPID, mt.Stream{Type: 0x1B, PID: videoPID}, mt.Stream{Type: typ, PID: audioPID, RateIndex: rateIndex}))
}

func samples(n int, start byte) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = start + byte(i%7)
	}
	return b
}

func TestAudioExtractor_PCMU16k(t *testing.T) {
	var x AudioExtractor
	a, b := samples(400, 0x70), samples(320, 0xF0) // 400 bytes span 3 packets
	chunks := x.Write(cat(audioTables(0x91, 0), video(1), mt.PESPackets(audioPID, 0xC0, a), video(2), mt.PESPackets(audioPID, 0xC0, b)))
	if len(chunks) != 2 {
		t.Fatalf("%d chunks, want 2", len(chunks))
	}
	if c := chunks[0]; c.Codec != PCMU || c.Rate != 16000 || !bytes.Equal(c.Data, a) {
		t.Fatalf("first chunk codec %v rate %d %d bytes", c.Codec, c.Rate, len(c.Data))
	}
	if !bytes.Equal(chunks[1].Data, b) {
		t.Fatal("second chunk differs")
	}
}

func TestAudioExtractor_RateNibble(t *testing.T) {
	var x AudioExtractor
	chunks := x.Write(cat(audioTables(0x91, 11), mt.PESPackets(audioPID, 0xC0, samples(80, 0x70))))
	if len(chunks) != 1 || chunks[0].Rate != 8000 {
		t.Fatalf("nibble 11: %+v", chunks)
	}
	var y AudioExtractor
	chunks = y.Write(cat(audioTables(0x90, 0), mt.PESPackets(audioPID, 0xC0, samples(80, 0x50))))
	if len(chunks) != 1 || chunks[0].Codec != PCMA || chunks[0].Rate != 8000 {
		t.Fatalf("A-law default: %+v", chunks)
	}
	var z AudioExtractor
	chunks = z.Write(cat(audioTables(0x90, 8), mt.PESPackets(audioPID, 0xC0, samples(80, 0x50))))
	if len(chunks) != 1 || chunks[0].Rate != 16000 {
		t.Fatalf("A-law nibble 8: %+v", chunks)
	}
}

func TestAudioExtractor_SkipsHeaders(t *testing.T) {
	var x AudioExtractor
	a := samples(50, 0x70) // a short PES: one packet with a long adaptation field
	chunks := x.Write(cat(audioTables(0x91, 0), mt.PESPackets(audioPID, 0xC0, a)))
	if len(chunks) != 1 || !bytes.Equal(chunks[0].Data, a) {
		t.Fatalf("data % x, want only the samples", chunks[0].Data)
	}
}

func TestAudioExtractor_SplitWrites(t *testing.T) {
	var x AudioExtractor
	all := cat(audioTables(0x91, 0), mt.PESPackets(audioPID, 0xC0, samples(700, 0x70)))
	var got []byte
	for i := 0; i < len(all); i += 100 { // writes that cut packets in half
		for _, c := range x.Write(all[i:min(i+100, len(all))]) {
			got = append(got, c.Data...)
		}
	}
	if !bytes.Equal(got, samples(700, 0x70)) {
		t.Fatalf("got %d bytes", len(got))
	}
}

func TestAudioExtractor_NoAudioStream(t *testing.T) {
	var x AudioExtractor
	if chunks := x.Write(cat(tables(), video(1), video(2))); len(chunks) != 0 {
		t.Fatalf("chunks without an audio stream: %+v", chunks)
	}
}
