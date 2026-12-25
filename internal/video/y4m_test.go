package video

import (
	"bufio"
	"bytes"
	"errors"
	"image"
	"io"
	"math"
	"strings"
	"testing"
)

func TestReadY4MHeader(t *testing.T) {
	cases := []struct {
		in   string
		want Y4MHeader
		err  bool
	}{
		{"YUV4MPEG2 W160 H120 F15:1 Ip A1:1 C420jpeg\n", Y4MHeader{160, 120, 15}, false},
		{"YUV4MPEG2 W1280 H720 F30000:1001 C420mpeg2 XCOLORRANGE=FULL\n", Y4MHeader{1280, 720, 30000.0 / 1001}, false},
		{"YUV4MPEG2 W2 H2\n", Y4MHeader{2, 2, 15}, false},
		{"YUV4MPEG2 W2 H2 C444\n", Y4MHeader{}, true},
		{"NOTY4M W2 H2\n", Y4MHeader{}, true},
		{"YUV4MPEG2 H2\n", Y4MHeader{}, true},
	}
	for _, c := range cases {
		got, err := ReadY4MHeader(bufio.NewReader(strings.NewReader(c.in)))
		if c.err {
			if err == nil {
				t.Errorf("%q: want an error", c.in)
			}
			continue
		}
		if err != nil || got.Width != c.want.Width || got.Height != c.want.Height || math.Abs(got.FPS-c.want.FPS) > 1e-6 {
			t.Errorf("%q: got %+v, %v; want %+v", c.in, got, err, c.want)
		}
	}
}

func TestReadY4MFrame(t *testing.T) {
	h := Y4MHeader{Width: 4, Height: 2, FPS: 15}
	y := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	cb, cr := []byte{10, 11}, []byte{20, 21}
	frame := append(append(append([]byte("FRAME\n"), y...), cb...), cr...)
	dst := image.NewYCbCr(image.Rect(0, 0, 4, 2), image.YCbCrSubsampleRatio420)
	if err := ReadY4MFrame(bufio.NewReader(bytes.NewReader(frame)), h, dst); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(dst.Y, y) || !bytes.Equal(dst.Cb, cb) || !bytes.Equal(dst.Cr, cr) {
		t.Fatalf("planes Y %v Cb %v Cr %v", dst.Y, dst.Cb, dst.Cr)
	}
	err := ReadY4MFrame(bufio.NewReader(bytes.NewReader(frame[:len(frame)-1])), h, dst)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("truncated frame: err = %v", err)
	}
	if err := ReadY4MFrame(bufio.NewReader(bytes.NewReader(nil)), h, dst); !errors.Is(err, io.EOF) {
		t.Fatalf("no more frames: err = %v, want io.EOF", err)
	}
}

func TestY4M_FrameRateClamped(t *testing.T) {
	for in, want := range map[string]float64{"F30:1": 30, "F1000:1": 15, "F1:10": 15, "F15:1": 15} {
		h, err := ReadY4MHeader(bufio.NewReader(strings.NewReader("YUV4MPEG2 W4 H2 " + in + " C420jpeg\n")))
		if err != nil || h.FPS != want {
			t.Errorf("%s: fps %v (%v), want %v", in, h.FPS, err, want)
		}
	}
}
