package media

import "bytes"

// annexBGiveUp: stop waiting for an SPS after this many bytes and pass
// everything through, so the player can resync on its own.
const annexBGiveUp = 2 << 20

// AnnexBSync drops raw H.264 bytes until the first SPS, so a player joins
// on a decoder refresh point. Some cameras (e.g. C216) send raw H.264
// instead of MPEG-TS.
type AnnexBSync struct {
	synced  bool
	tail    []byte
	scanned int
}

// Reset starts waiting for an SPS again (new upstream session).
func (s *AnnexBSync) Reset() { *s = AnnexBSync{} }

// Write returns the bytes to forward: nothing before the first SPS, then
// everything from its start code on.
func (s *AnnexBSync) Write(b []byte) []byte {
	if s.synced {
		return b
	}
	s.scanned += len(b)
	hay := append(bytes.Clone(s.tail), b...)
	if i := findSPS(hay); i >= 0 {
		s.synced = true
		s.tail = nil
		return hay[i:]
	}
	if len(hay) > 8 {
		hay = hay[len(hay)-8:]
	}
	s.tail = hay
	if s.scanned >= annexBGiveUp {
		s.synced = true
	}
	return nil
}

// findSPS returns the index of the first SPS start code (3- or 4-byte).
func findSPS(b []byte) int {
	for i := 0; i+3 < len(b); i++ {
		if b[i] != 0 || b[i+1] != 0 {
			continue
		}
		if b[i+2] == 1 && b[i+3]&0x1F == 7 {
			return i
		}
		if b[i+2] == 0 && i+4 < len(b) && b[i+3] == 1 && b[i+4]&0x1F == 7 {
			return i
		}
	}
	return -1
}
