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
func (f *TSFilter) ResetCarry() { f.carry = f.carry[:0] }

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
		if f.carry[0] == 0x47 && f.keep(f.carry) {
			out = append(out, f.carry...)
		}
		f.carry = f.carry[:0]
		b = b[need:]
	}
	whole := len(b) - len(b)%PacketSize
	for o := 0; o < whole; o += PacketSize {
		pkt := b[o : o+PacketSize]
		if pkt[0] == 0x47 && f.keep(pkt) {
			out = append(out, pkt...)
		}
	}
	f.carry = append(f.carry, b[whole:]...)
	return out
}

func (f *TSFilter) keep(pkt []byte) bool {
	pid := int(pkt[1]&0x1F)<<8 | int(pkt[2])
	if pid == 0 || f.pmtPIDs[pid] {
		if pkt[1]&0x40 != 0 { // payload unit start: a section begins here
			p := 4
			if pkt[3]&0x20 != 0 {
				p += 1 + int(pkt[4])
			}
			if pkt[3]&0x10 != 0 && p < len(pkt) {
				p += 1 + int(pkt[p]) // pointer_field
				f.parseTable(pkt, p)
			}
		}
		return true
	}
	if f.videoPID != -1 {
		return pid == f.videoPID
	}
	f.droppedNoPMT++
	return f.droppedNoPMT > noPMTFallback
}

// parseTable reads a PAT or PMT section starting at b[o].
func (f *TSFilter) parseTable(b []byte, o int) {
	if o+12 > len(b) {
		return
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
		progInfoLen := int(b[o+10]&0x0F)<<8 | int(b[o+11])
		for i := o + 12 + progInfoLen; i+5 <= end; {
			typ := b[i]
			esPID := int(b[i+1]&0x1F)<<8 | int(b[i+2])
			if videoStreamTypes[typ] && f.videoPID == -1 {
				f.videoPID = esPID
				return
			}
			i += 5 + (int(b[i+3]&0x0F)<<8 | int(b[i+4]))
		}
	}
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
