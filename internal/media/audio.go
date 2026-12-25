package media

// Codec is the audio encoding in a Tapo TS stream.
type Codec int

const (
	PCMU Codec = iota + 1 // G.711 µ-law (PMT stream type 0x91)
	PCMA                  // G.711 A-law (PMT stream type 0x90)
)

// AudioChunk is one PES worth of G.711 samples (one byte per sample).
type AudioChunk struct {
	Codec Codec
	Rate  int // samples per second
	Data  []byte
}

// AudioExtractor pulls the G.711 audio out of an MPEG-TS stream: it reads
// the PAT/PMT itself, follows the first G.711 stream, and returns the PES
// payloads (no TS, adaptation-field or PES header bytes).
type AudioExtractor struct {
	pmtPIDs map[int]bool
	pid     int // 0 until the PMT names an audio stream
	codec   Codec
	rate    int
	carry   []byte // a TS packet split across writes
	pes     []byte // the PES being assembled
	pesLen  int    // its total length from the PES header (0: unknown)
}

// Reset forgets everything (a new relay session).
func (x *AudioExtractor) Reset() { *x = AudioExtractor{} }

// Write consumes TS bytes and returns the audio chunks completed by them.
func (x *AudioExtractor) Write(ts []byte) []AudioChunk {
	var out []AudioChunk
	if len(x.carry) > 0 {
		need := PacketSize - len(x.carry)
		if len(ts) < need {
			x.carry = append(x.carry, ts...)
			return nil
		}
		x.carry = append(x.carry, ts[:need]...)
		out = x.packet(x.carry, out)
		x.carry = x.carry[:0]
		ts = ts[need:]
	}
	for len(ts) >= PacketSize {
		if ts[0] != 0x47 { // resync
			ts = ts[1:]
			continue
		}
		out = x.packet(ts[:PacketSize], out)
		ts = ts[PacketSize:]
	}
	x.carry = append(x.carry, ts...)
	return out
}

func (x *AudioExtractor) packet(p []byte, out []AudioChunk) []AudioChunk {
	if p[0] != 0x47 || p[3]&0x10 == 0 {
		return out
	}
	pid := int(p[1]&0x1F)<<8 | int(p[2])
	pusi := p[1]&0x40 != 0
	o := 4
	if p[3]&0x20 != 0 {
		o += 1 + int(p[4])
	}
	if o >= PacketSize {
		return out
	}
	payload := p[o:]
	switch {
	case pid == 0 && pusi:
		x.parsePAT(payload)
	case x.pmtPIDs[pid] && pusi:
		x.parsePMT(payload)
	case pid == x.pid && x.pid != 0:
		if pusi {
			out = x.flush(out)
			if len(payload) >= 6 && payload[0] == 0 && payload[1] == 0 && payload[2] == 1 {
				x.pesLen = 6 + (int(payload[4])<<8 | int(payload[5]))
				if x.pesLen == 6 {
					x.pesLen = 0 // unbounded: ends at the next PES
				}
			}
		}
		if len(x.pes) > 0 || pusi {
			x.pes = append(x.pes, payload...)
		}
		if x.pesLen > 0 && len(x.pes) >= x.pesLen {
			x.pes = x.pes[:x.pesLen]
			out = x.flush(out)
		}
	}
	return out
}

// flush emits the assembled PES's payload.
func (x *AudioExtractor) flush(out []AudioChunk) []AudioChunk {
	pes := x.pes
	x.pes, x.pesLen = nil, 0
	if len(pes) < 9 || pes[0] != 0 || pes[1] != 0 || pes[2] != 1 {
		return out
	}
	h := 9 + int(pes[8])
	if h >= len(pes) {
		return out
	}
	return append(out, AudioChunk{Codec: x.codec, Rate: x.rate, Data: pes[h:]})
}

func section(payload []byte) []byte {
	if len(payload) < 1 {
		return nil
	}
	o := 1 + int(payload[0]) // pointer_field
	if o+3 > len(payload) {
		return nil
	}
	n := int(payload[o+1]&0x0F)<<8 | int(payload[o+2])
	end := min(o+3+n, len(payload))
	return payload[o:end]
}

func (x *AudioExtractor) parsePAT(payload []byte) {
	s := section(payload)
	if len(s) < 12 || s[0] != 0x00 {
		return
	}
	if x.pmtPIDs == nil {
		x.pmtPIDs = map[int]bool{}
	}
	for i := 8; i+4 <= len(s)-4; i += 4 {
		if prog := int(s[i])<<8 | int(s[i+1]); prog != 0 {
			x.pmtPIDs[int(s[i+2]&0x1F)<<8|int(s[i+3])] = true
		}
	}
}

func (x *AudioExtractor) parsePMT(payload []byte) {
	s := section(payload)
	if len(s) < 16 || s[0] != 0x02 {
		return
	}
	i := 12 + (int(s[10]&0x0F)<<8 | int(s[11]))
	for i+5 <= len(s)-4 {
		typ, pid := s[i], int(s[i+1]&0x1F)<<8|int(s[i+2])
		rateIdx := int(s[i+3] >> 4)
		infoLen := int(s[i+3]&0x0F)<<8 | int(s[i+4])
		if (typ == 0x90 || typ == 0x91) && (x.pid == 0 || x.pid == pid) {
			x.pid = pid
			x.codec, x.rate = PCMU, 16000
			if typ == 0x90 {
				x.codec, x.rate = PCMA, 8000
			}
			switch rateIdx { // TP-Link puts the rate in the reserved bits
			case 8:
				x.rate = 16000
			case 11:
				x.rate = 8000
			}
			return
		}
		i += 5 + infoLen
	}
}
