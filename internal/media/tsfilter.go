// Package media cleans up the camera's video stream: MPEG-TS PID filtering
// and raw H.264 (Annex-B) keyframe sync.
package media

// PacketSize is the MPEG-TS packet size.
const PacketSize = 188

// videoStreamTypes are PMT stream types treated as video
// (H.264, HEVC, MPEG-4 part 2, MPEG-2, SVC).
var videoStreamTypes = map[byte]bool{0x1B: true, 0x24: true, 0x10: true, 0x02: true, 0x1F: true}

// noPMTFallback: if no PMT shows up after this many dropped packets,
// forward everything rather than nothing.
const noPMTFallback = 600

// TSFilter keeps only the program tables and the video elementary stream.
// Tapo multiplexes a proprietary data stream (type 0x90) whose packets make
// ffmpeg's stream probing spin forever.
type TSFilter struct {
	esTail       []byte // last video payload bytes, for start codes split across writes
	esBuf        []byte // scratch for Keyframe
	videoPID     int
	pmtPIDs      map[int]bool
	carry        []byte
	droppedNoPMT int
}

// NewTSFilter returns a filter that has seen no tables yet.
func NewTSFilter() *TSFilter {
	return &TSFilter{videoPID: -1, pmtPIDs: map[int]bool{}}
}

// VideoPID is the video PID from the PMT, or -1.
func (f *TSFilter) VideoPID() int { return f.videoPID }

// ResetCarry drops a partial packet left by a closed connection. Learned
// PIDs are kept: they stay the same across relay sessions.
func (f *TSFilter) ResetCarry() { f.carry, f.esTail = f.carry[:0], f.esTail[:0] }

// Keyframe reports whether the video packets in out (whole packets, as
// Write returns them) carry an H.264 SPS. It looks only at the video
// stream's payload, past TS and PES headers, and finds a start code split
// across packets or Write calls. Before the PMT is known it falls back to
// scanning the raw bytes.
func (f *TSFilter) Keyframe(out []byte) bool {
	if f.videoPID == -1 {
		return ContainsSPS(out)
	}
	es := append(f.esBuf[:0], f.esTail...)
	for o := 0; o+PacketSize <= len(out); o += PacketSize {
		pkt := out[o : o+PacketSize]
		if pkt[0] != 0x47 || int(pkt[1]&0x1F)<<8|int(pkt[2]) != f.videoPID || pkt[3]&0x10 == 0 {
			continue
		}
		p := 4
		if pkt[3]&0x20 != 0 {
			p += 1 + int(pkt[4])
		}
		if p >= PacketSize {
			continue
		}
		payload := pkt[p:]
		if pkt[1]&0x40 != 0 && len(payload) >= 9 && payload[0] == 0 && payload[1] == 0 && payload[2] == 1 {
			hl := 9 + int(payload[8]) // PES header
			if hl > len(payload) {
				continue
			}
			payload = payload[hl:]
		}
		es = append(es, payload...)
	}
	found := ContainsSPS(es)
	f.esTail = append(f.esTail[:0], es[max(0, len(es)-3):]...) // a start code may continue
	f.esBuf = es[:0]
	return found
}

// Write filters the next bytes and returns whole kept packets (a new slice).
func (f *TSFilter) Write(b []byte) []byte {
	if len(f.carry) == 0 && len(b) > 0 && b[0] != 0x47 {
		// Not packet-aligned: find three sync bytes 188 apart near the start.
		idx := -1
		for i := 0; i+2*PacketSize < len(b) && i < 1024; i++ {
			if b[i] == 0x47 && b[i+PacketSize] == 0x47 && b[i+2*PacketSize] == 0x47 {
				idx = i
				break
			}
		}
		if idx < 0 {
			return nil // not TS; a clean packet follows later
		}
		b = b[idx:]
	}
	var out []byte
	if len(f.carry) > 0 {
		need := PacketSize - len(f.carry)
		if len(b) < need {
			f.carry = append(f.carry, b...)
			return nil
		}
		f.carry = append(f.carry, b[:need]...)
		if f.carry[0] == 0x47 {
			if kept, ok := f.keep(f.carry); ok {
				out = append(out, kept...)
			}
		}
		f.carry = f.carry[:0]
		b = b[need:]
	}
	whole := len(b) - len(b)%PacketSize
	for o := 0; o < whole; o += PacketSize {
		pkt := b[o : o+PacketSize]
		if pkt[0] != 0x47 {
			continue
		}
		if kept, ok := f.keep(pkt); ok {
			out = append(out, kept...)
		}
	}
	f.carry = append(f.carry, b[whole:]...)
	return out
}

// keep reports whether pkt is forwarded, and returns the packet to forward
// (a PMT is rewritten to list only the video stream).
func (f *TSFilter) keep(pkt []byte) ([]byte, bool) {
	pid := int(pkt[1]&0x1F)<<8 | int(pkt[2])
	if pid == 0 || f.pmtPIDs[pid] {
		if pkt[1]&0x40 != 0 { // payload unit start: a section begins here
			p := 4
			if pkt[3]&0x20 != 0 {
				p += 1 + int(pkt[4])
			}
			if pkt[3]&0x10 != 0 && p < len(pkt) {
				ptr := p
				p += 1 + int(pkt[p]) // pointer_field
				if rewritten := f.parseTable(pkt, ptr, p); rewritten != nil {
					return rewritten, true
				}
			}
		}
		return pkt, true
	}
	if f.videoPID != -1 {
		return pkt, pid == f.videoPID
	}
	f.droppedNoPMT++
	return pkt, f.droppedNoPMT > noPMTFallback
}

// parseTable reads a PAT or PMT section starting at b[o] (b[ptr] is its
// pointer_field). For a PMT that lists more than the video stream it
// returns a rewritten packet listing only the video: players otherwise
// wait during probing for streams whose packets were filtered out (Tapo's
// G.711 audio is private stream type 0x91, which ffmpeg can't identify).
func (f *TSFilter) parseTable(b []byte, ptr, o int) []byte {
	if o+12 > len(b) {
		return nil
	}
	sectionLen := int(b[o+1]&0x0F)<<8 | int(b[o+2])
	end := min(o+3+sectionLen-4, len(b)) // exclude CRC
	switch b[o] {
	case 0x00: // PAT: (program_number, PMT PID) pairs
		for i := o + 8; i+4 <= end; i += 4 {
			if pmt := int(b[i+2]&0x1F)<<8 | int(b[i+3]); pmt != 0 {
				f.pmtPIDs[pmt] = true
			}
		}
	case 0x02: // PMT: first video elementary stream
		esStart := o + 12 + (int(b[o+10]&0x0F)<<8 | int(b[o+11]))
		var videoES []byte
		entries := 0
		for i := esStart; i+5 <= end; {
			typ := b[i]
			esPID := int(b[i+1]&0x1F)<<8 | int(b[i+2])
			next := i + 5 + (int(b[i+3]&0x0F)<<8 | int(b[i+4]))
			if videoStreamTypes[typ] && f.videoPID == -1 {
				f.videoPID = esPID
			}
			if esPID == f.videoPID && videoES == nil {
				videoES = b[i:min(next, end)]
			}
			entries++
			i = next
		}
		if videoES == nil || entries == 1 || o+3+sectionLen > len(b) || esStart > end {
			return nil // nothing to drop, or the section spans packets
		}
		sec := append(append(make([]byte, 0, PacketSize), b[o:esStart]...), videoES...)
		n := len(sec) - 3 + 4 // section_length counts the CRC
		sec[1] = sec[1]&0xF0 | byte(n>>8)&0x0F
		sec[2] = byte(n)
		c := crc32MPEG2(sec)
		sec = append(sec, byte(c>>24), byte(c>>16), byte(c>>8), byte(c))
		out := make([]byte, PacketSize)
		copy(out, b[:ptr]) // TS header and adaptation field
		out[ptr] = 0       // pointer_field: the section starts right away
		k := ptr + 1 + copy(out[ptr+1:], sec)
		for ; k < PacketSize; k++ {
			out[k] = 0xFF
		}
		return out
	}
	return nil
}

// crc32MPEG2 is the CRC used by MPEG-2 PSI sections.
func crc32MPEG2(b []byte) uint32 {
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

// ContainsSPS reports whether b holds an H.264 SPS NAL (start code 00 00 01
// followed by NAL type 7). Every Tapo IDR is preceded by an SPS.
func ContainsSPS(b []byte) bool {
	for i := 0; i+3 < len(b); i++ {
		if b[i] == 0 && b[i+1] == 0 && b[i+2] == 1 && b[i+3]&0x1F == 7 {
			return true
		}
	}
	return false
}
