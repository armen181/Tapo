// Package audio decodes a camera's G.711 audio and plays it.
package audio

import "github.com/armen181/Tapo/internal/media"

// DecodeG711 turns G.711 bytes (one per sample) into 16-bit PCM (ITU G.711).
func DecodeG711(c media.Codec, in []byte) []int16 {
	out := make([]int16, len(in))
	for i, b := range in {
		if c == media.PCMA {
			out[i] = alaw(b)
		} else {
			out[i] = ulaw(b)
		}
	}
	return out
}

func ulaw(b byte) int16 {
	b = ^b
	exp, man := (b>>4)&7, int(b&0x0F)
	v := ((man << 3) + 0x84) << exp
	v -= 0x84
	if b&0x80 != 0 {
		return int16(-v)
	}
	return int16(v)
}

func alaw(b byte) int16 {
	b ^= 0x55
	seg, man := int(b>>4)&7, int(b&0x0F)
	t := man<<4 + 8
	if seg > 0 {
		t = (t + 0x100) << (seg - 1)
	}
	if b&0x80 != 0 {
		return int16(t)
	}
	return int16(-t)
}

// Upsample2 doubles every sample (8 kHz to 16 kHz).
func Upsample2(in []int16) []int16 {
	out := make([]int16, 2*len(in))
	for i, s := range in {
		out[2*i], out[2*i+1] = s, s
	}
	return out
}
