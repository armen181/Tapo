package video

import (
	"bufio"
	"errors"
	"fmt"
	"image"
	"io"
	"strconv"
	"strings"
)

// Y4MHeader is the stream header of a YUV4MPEG2 stream.
type Y4MHeader struct {
	Width, Height int
	FPS           float64
}

// ReadY4MHeader parses "YUV4MPEG2 W<w> H<h> F<n>:<d> …". Only 4:2:0 is
// accepted; a missing frame rate means 15 fps.
func ReadY4MHeader(r *bufio.Reader) (Y4MHeader, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return Y4MHeader{}, fmt.Errorf("y4m header: %w", err)
	}
	fields := strings.Fields(line)
	if len(fields) == 0 || fields[0] != "YUV4MPEG2" {
		return Y4MHeader{}, errors.New("y4m header: not a YUV4MPEG2 stream")
	}
	h := Y4MHeader{FPS: 15}
	for _, f := range fields[1:] {
		v := f[1:]
		switch f[0] {
		case 'W':
			h.Width, _ = strconv.Atoi(v)
		case 'H':
			h.Height, _ = strconv.Atoi(v)
		case 'F':
			n, d, ok := strings.Cut(v, ":")
			num, err1 := strconv.ParseFloat(n, 64)
			den, err2 := strconv.ParseFloat(d, 64)
			if ok && err1 == nil && err2 == nil && num > 0 && den > 0 {
				if fps := num / den; fps >= 1 && fps <= 60 {
					h.FPS = fps // anything else is nonsense: keep 15
				}
			}
		case 'C':
			if !strings.HasPrefix(v, "420") {
				return Y4MHeader{}, fmt.Errorf("y4m header: unsupported chroma %q", v)
			}
		}
	}
	if h.Width <= 0 || h.Height <= 0 {
		return Y4MHeader{}, errors.New("y4m header: missing size")
	}
	return h, nil
}

// ReadY4MFrame reads the next "FRAME" and its Y, Cb, Cr planes into dst,
// which must be a 4:2:0 image of the header's size. io.EOF means the
// stream ended cleanly before a frame.
func ReadY4MFrame(r *bufio.Reader, h Y4MHeader, dst *image.YCbCr) error {
	line, err := r.ReadString('\n')
	if err != nil {
		if err == io.EOF && line == "" {
			return io.EOF
		}
		return io.ErrUnexpectedEOF
	}
	if !strings.HasPrefix(line, "FRAME") {
		return fmt.Errorf("y4m: expected FRAME, got %q", strings.TrimSpace(line))
	}
	cw, ch := (h.Width+1)/2, (h.Height+1)/2
	for _, plane := range [][]byte{dst.Y[:h.Width*h.Height], dst.Cb[:cw*ch], dst.Cr[:cw*ch]} {
		if _, err := io.ReadFull(r, plane); err != nil {
			if err == io.EOF {
				return io.ErrUnexpectedEOF
			}
			return err
		}
	}
	return nil
}
