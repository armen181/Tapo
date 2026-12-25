// Package mediatest builds small MPEG-TS and H.264 samples for tests.
package mediatest

// Stream is one PMT elementary stream entry.
type Stream struct {
	Type, PID int
	RateIndex int // TP-Link audio sample-rate index in the ES entry (0: none)
}

// Packet returns one 188-byte TS packet carrying payload (no adaptation
// field), padded with 0xFF.
func Packet(pid int, pusi bool, payload []byte) []byte {
	if len(payload) > 184 {
		panic("mediatest: payload larger than 184 bytes")
	}
	p := make([]byte, 188)
	for i := range p {
		p[i] = 0xFF
	}
	p[0] = 0x47
	p[1] = byte(pid>>8) & 0x1F
	if pusi {
		p[1] |= 0x40
	}
	p[2] = byte(pid)
	p[3] = 0x10 // payload only, continuity counter 0
	copy(p[4:], payload)
	return p
}

// PAT returns a PAT packet with one program whose PMT is on pmtPID.
func PAT(pmtPID int) []byte {
	section := []byte{
		0x00,       // table_id
		0xB0, 0x0D, // section_syntax_indicator + section_length 13
		0x00, 0x01, // transport_stream_id
		0xC1,       // version 0, current
		0x00, 0x00, // section numbers
		0x00, 0x01, // program_number 1
		0xE0 | byte(pmtPID>>8)&0x1F, byte(pmtPID),
	}
	return Packet(0, true, psi(section))
}

// PMT returns a PMT packet on pmtPID listing the given streams.
func PMT(pmtPID int, streams ...Stream) []byte {
	pcr := 0x1FFF
	if len(streams) > 0 {
		pcr = streams[0].PID
	}
	sectionLen := 9 + 5*len(streams) + 4
	section := []byte{
		0x02,
		0xB0 | byte(sectionLen>>8)&0x0F, byte(sectionLen),
		0x00, 0x01, // program_number
		0xC1,
		0x00, 0x00,
		0xE0 | byte(pcr>>8)&0x1F, byte(pcr),
		0xF0, 0x00, // program_info_length 0
	}
	for _, s := range streams {
		b3 := byte(0xF0)
		if s.RateIndex != 0 {
			b3 = byte(s.RateIndex) << 4
		}
		section = append(section, byte(s.Type), 0xE0|byte(s.PID>>8)&0x1F, byte(s.PID), b3, 0x00)
	}
	return Packet(pmtPID, true, psi(section))
}

// psi prefixes pointer_field 0 and appends the MPEG-2 CRC32.
func psi(section []byte) []byte {
	c := CRC32MPEG2(section)
	out := append([]byte{0x00}, section...)
	return append(out, byte(c>>24), byte(c>>16), byte(c>>8), byte(c))
}

// CRC32MPEG2 is the MPEG-2 section CRC; over a section including its CRC it is 0.
func CRC32MPEG2(b []byte) uint32 {
	crc := uint32(0xFFFFFFFF)
	for _, v := range b {
		crc ^= uint32(v) << 24
		for i := 0; i < 8; i++ {
			if crc&0x80000000 != 0 {
				crc = crc<<1 ^ 0x04C11DB7
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

// H264Keyframe is an Annex-B access unit: SPS, PPS, IDR slice.
func H264Keyframe() []byte {
	return []byte{
		0, 0, 0, 1, 0x67, 0x42, 0x00, 0x1E,
		0, 0, 0, 1, 0x68, 0xCE, 0x38, 0x80,
		0, 0, 0, 1, 0x65, 0x88, 0x84, 0x21,
	}
}

// H264Delta is an Annex-B access unit with one non-IDR slice.
func H264Delta() []byte {
	return []byte{0, 0, 0, 1, 0x41, 0x9A, 0x02, 0x03}
}

// PESPackets wraps payload in one PES (stream id sid, no optional fields)
// and splits it into TS packets on pid, stuffing the last one with an
// adaptation field as real muxers do.
func PESPackets(pid int, sid byte, payload []byte) []byte {
	pes := append([]byte{0, 0, 1, sid, byte((len(payload) + 3) >> 8), byte(len(payload) + 3), 0x80, 0x00, 0x00}, payload...)
	var out []byte
	for first := true; len(pes) > 0; first = false {
		p := make([]byte, 188)
		p[0], p[1], p[2] = 0x47, byte(pid>>8)&0x1F, byte(pid)
		if first {
			p[1] |= 0x40
		}
		n := min(len(pes), 184)
		if n == 184 {
			p[3] = 0x10
			copy(p[4:], pes[:n])
		} else {
			p[3] = 0x30   // adaptation field + payload
			af := 183 - n // adaptation_field_length
			p[4] = byte(af)
			if af > 0 {
				p[5] = 0x00
				for i := 6; i < 5+af; i++ {
					p[i] = 0xFF
				}
			}
			copy(p[5+af:], pes[:n])
		}
		out = append(out, p...)
		pes = pes[n:]
	}
	return out
}
