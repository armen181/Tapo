package relay_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/armen181/Tapo/internal/media"
	"github.com/armen181/Tapo/internal/relay"
)

// pipeline feeds a raw relay response through the parser and the media
// filters in 4 KiB reads, like a live session does.
type pipeline struct {
	status  int
	session bool
	ts      bool
	out     bytes.Buffer
	filter  *media.TSFilter
	annexb  media.AnnexBSync
}

func runPipeline(raw []byte) *pipeline {
	p := &pipeline{filter: media.NewTSFilter()}
	parser := &relay.Parser{
		OnStatus: func(c int) { p.status = c },
		OnJSON: func(b []byte) {
			if bytes.Contains(b, []byte(`"session_id"`)) {
				p.session = true
			}
		},
		OnVideo: func(b []byte, ts bool) {
			if ts {
				p.ts = true
				p.out.Write(p.filter.Write(b))
			} else {
				p.out.Write(p.annexb.Write(b))
			}
		},
	}
	for i := 0; i < len(raw); i += 4096 {
		parser.Feed(raw[i:min(i+4096, len(raw))])
	}
	return p
}

// TestParser_RealCapture checks a capture recorded with `tapo-go capture`.
func TestParser_RealCapture(t *testing.T) {
	path := os.Getenv("TAPO_CAPTURE")
	if path == "" {
		t.Skip("set TAPO_CAPTURE to a file recorded with `tapo-go capture`")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	p := runPipeline(raw)
	if p.status != 200 || !p.session || p.out.Len() == 0 {
		t.Fatalf("status %d, session id seen %v, video %d bytes", p.status, p.session, p.out.Len())
	}
	if p.ts && (p.filter.VideoPID() == -1 || !media.ContainsSPS(p.out.Bytes())) {
		t.Fatalf("TS capture: video PID %#x, SPS found %v", p.filter.VideoPID(), media.ContainsSPS(p.out.Bytes()))
	}
	t.Logf("%d raw bytes → %d video bytes (ts=%v, video PID %#x)", len(raw), p.out.Len(), p.ts, p.filter.VideoPID())
}

// TestPipeline_FFmpegSample wraps a real ffmpeg-encoded MPEG-TS in the relay's
// multipart framing (with JSON parts interleaved) and checks that what comes
// out of the parser + TS filter still decodes, frame for frame.
func TestPipeline_FFmpegSample(t *testing.T) {
	ffmpeg, err1 := exec.LookPath("ffmpeg")
	ffprobe, err2 := exec.LookPath("ffprobe")
	if err1 != nil || err2 != nil {
		t.Skip("ffmpeg/ffprobe not installed")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "src.ts")
	gen := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc=size=320x240:rate=25",
		"-t", "2", "-c:v", "libx264", "-g", "25", "-pix_fmt", "yuv420p", "-f", "mpegts", src)
	if out, err := gen.CombinedOutput(); err != nil {
		t.Skipf("ffmpeg could not encode a sample: %v %s", err, out)
	}
	ts, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}

	var raw bytes.Buffer
	raw.WriteString("HTTP/1.1 200 OK\r\nContent-Type: multipart/mixed; boundary=" + relay.DeviceBoundary + "\r\n\r\n")
	writePart := func(ct string, body []byte, seq int) {
		fmt.Fprintf(&raw, "\r\n--%s\r\nContent-Type: %s\r\nContent-Length: %d\r\n", relay.DeviceBoundary, ct, len(body))
		if seq > 0 {
			fmt.Fprintf(&raw, "X-Data-Sequence: %d\r\n", seq)
		}
		raw.WriteString("\r\n")
		raw.Write(body)
	}
	writePart("application/json", []byte(`{"type": "response", "params": {"session_id": "S1"}}`), 0)
	seq := 0
	for i := 0; i < len(ts); i += 7 * 188 {
		seq++
		writePart("video/mp2t", ts[i:min(i+7*188, len(ts))], seq)
		if seq%10 == 0 {
			writePart("application/json", []byte(`{"type": "notification", "params": {"event_type": "heartbeat"}}`), 0)
		}
	}

	p := runPipeline(raw.Bytes())
	if p.status != 200 || !p.session || !p.ts {
		t.Fatalf("status %d session %v ts %v", p.status, p.session, p.ts)
	}
	outPath := filepath.Join(dir, "out.ts")
	if err := os.WriteFile(outPath, p.out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if frames(t, ffprobe, outPath) != frames(t, ffprobe, src) {
		t.Fatalf("decoded frame count changed through the pipeline")
	}
}

func frames(t *testing.T, ffprobe, path string) int {
	t.Helper()
	out, err := exec.Command(ffprobe, "-v", "error", "-select_streams", "v:0", "-count_frames",
		"-show_entries", "stream=nb_read_frames", "-of", "csv=p=0", path).Output()
	if err != nil {
		t.Fatalf("ffprobe %s: %v", path, err)
	}
	n, err := strconv.Atoi(strings.TrimSpace(strings.Split(string(out), "\n")[0]))
	if err != nil || n == 0 {
		t.Fatalf("ffprobe %s: %q", path, out)
	}
	return n
}
