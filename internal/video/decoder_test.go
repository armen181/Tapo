package video

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/armen181/Tapo/internal/hub"
)

func ffmpegOrSkip(t *testing.T) string {
	t.Helper()
	p, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	return p
}

func sample(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/sample.ts")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// feedSample writes the 4 s sample; paced spreads it over ~3 s like a live
// camera. It stops early when stop is closed and returns the first write
// error (it runs in a goroutine, so it never touches *testing.T).
func feedSample(ts []byte, d *Decoder, paced bool, stop <-chan struct{}) error {
	for i := 0; i < len(ts); i += 4096 {
		if paced {
			select {
			case <-stop:
				return nil
			case <-time.After(250 * time.Millisecond):
			}
		}
		if err := d.Write(ts[i:min(i+4096, len(ts))]); err != nil {
			return err
		}
	}
	return nil
}

func TestDecoder_SampleTS(t *testing.T) {
	d, err := StartDecoder(context.Background(), ffmpegOrSkip(t), hub.FormatTS)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	stop := make(chan struct{})
	defer close(stop)
	go feedSample(sample(t), d, true, stop)
	n := 0
	deadline := time.After(8 * time.Second)
	for n < 30 {
		select {
		case f, ok := <-d.Frames():
			if !ok {
				t.Fatalf("decoder ended after %d frames: %v", n, d.Err())
			}
			if f.Img.Bounds().Dx() != 160 || f.Img.Bounds().Dy() != 120 || f.FPS != 15 {
				t.Fatalf("frame %v fps %v", f.Img.Bounds(), f.FPS)
			}
			// FFmpeg's own render of the pattern has red (253,0,0) at (20,10):
			// checks decoding and the full-range colour conversion.
			if c := f.Img.RGBAAt(20, 10); c.R < 230 || c.G > 40 || c.B > 40 {
				t.Fatalf("pixel (20,10) = %v, want red", c)
			}
			n++
		case <-deadline:
			t.Fatalf("only %d frames in 8 s", n)
		}
	}
}

func TestDecoder_DropsWhenNotRead(t *testing.T) {
	d, err := StartDecoder(context.Background(), ffmpegOrSkip(t), hub.FormatTS)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	errc := make(chan error, 1)
	ts := sample(t)
	go func() { errc <- feedSample(ts, d, false, nil) }()
	select {
	case err := <-errc:
		if err != nil {
			t.Fatalf("Write: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Write blocked while nobody read frames")
	}
	time.Sleep(time.Second)
	select {
	case <-d.Done():
		t.Fatalf("decoder exited: %v", d.Err())
	default:
	}
	if d.Dropped() == 0 {
		t.Fatal("no frame was dropped although nobody read them")
	}
}

func TestDecoder_BadInput(t *testing.T) {
	d, err := StartDecoder(context.Background(), ffmpegOrSkip(t), hub.FormatTS)
	if err != nil {
		t.Fatal(err)
	}
	junk := make([]byte, 64<<10)
	for i := range junk {
		junk[i] = 0xAB
	}
	_ = d.Write(junk)
	_ = d.CloseInput()
	select {
	case <-d.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("decoder did not end on bad input")
	}
	d.Close()
}

func TestDecoder_CloseKillsProcess(t *testing.T) {
	d, err := StartDecoder(context.Background(), ffmpegOrSkip(t), hub.FormatTS)
	if err != nil {
		t.Fatal(err)
	}
	go feedSample(sample(t), d, false, nil) // write errors after Close are expected
	time.Sleep(300 * time.Millisecond)
	start := time.Now()
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-d.Done():
	default:
		t.Fatal("Done not closed after Close")
	}
	if !d.Exited() || time.Since(start) > 2*time.Second {
		t.Fatalf("process exited %v after %v", d.Exited(), time.Since(start))
	}
	if err := d.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

// HD video usually says it uses the BT.709 colours; the pictures are made
// with BT.601 ones, so FFmpeg must convert them.
func TestDecoder_BT709Colours(t *testing.T) {
	ffmpeg := ffmpegOrSkip(t)
	ts, err := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "color=c=0x20C040:size=320x240:rate=15", "-t", "2",
		"-vf", "scale=out_color_matrix=bt709:out_range=tv,format=yuv420p", "-colorspace", "bt709", "-color_primaries", "bt709", "-color_trc", "bt709",
		"-c:v", "mpeg2video", "-q:v", "2", "-f", "mpegts", "pipe:1").Output()
	if err != nil {
		t.Fatalf("making a BT.709 video: %v", err)
	}
	d, err := StartDecoder(context.Background(), ffmpeg, hub.FormatTS)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	go func() { _ = d.Write(ts); _ = d.CloseInput() }()
	select {
	case f, ok := <-d.Frames():
		if !ok {
			t.Fatalf("no picture: %v", d.Err())
		}
		c := f.Img.RGBAAt(160, 120)
		off := func(got uint8, want int) bool { return int(got) < want-8 || int(got) > want+8 }
		if off(c.R, 0x20) || off(c.G, 0xC0) || off(c.B, 0x40) {
			t.Fatalf("colour (%d,%d,%d), want about (32,192,64)", c.R, c.G, c.B)
		}
	case <-time.After(8 * time.Second):
		t.Fatal("no picture in 8 s")
	}
}
