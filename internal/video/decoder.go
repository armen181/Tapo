package video

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/armen181/Tapo/internal/hub"
)

// Frame is one decoded picture. Frames are never modified after they are
// sent, so the UI may keep them as long as it likes.
type Frame struct {
	Img *image.RGBA
	FPS float64
}

// Decoder runs one FFmpeg process: a camera's stream in, frames out.
type Decoder struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	frames  chan Frame
	dropped atomic.Int64
	done    chan struct{}
	stderr  tail

	mu        sync.Mutex
	err       error
	closeOnce sync.Once
	inOnce    sync.Once
}

const frameQueue = 4

var urlRE = regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.-]*://\S+`)

// StartDecoder starts FFmpeg reading a stream of format f (MPEG-TS when
// unknown) from Write. Cancelling ctx kills it.
func StartDecoder(ctx context.Context, ffmpeg string, f hub.Format) (*Decoder, error) {
	return start(ctx, ffmpeg, DecoderArgs(f), true)
}

// StartDecoderInput starts FFmpeg reading input itself (a URL), at the
// media's own speed, from offset. Write is not used.
func StartDecoderInput(ctx context.Context, ffmpeg, input string, offset time.Duration) (*Decoder, error) {
	args := []string{"-hide_banner", "-loglevel", "error"}
	if offset > 0 {
		args = append(args, "-ss", strconv.FormatFloat(offset.Seconds(), 'f', 3, 64))
	}
	args = append(args, "-re", "-i", input,
		"-an", "-sn",
		"-vf", pictureFilter,
		"-pix_fmt", "yuv420p",
		"-f", "yuv4mpegpipe", "pipe:1")
	return start(ctx, ffmpeg, args, false)
}

func start(ctx context.Context, ffmpeg string, args []string, pipeIn bool) (*Decoder, error) {
	cmd := exec.CommandContext(ctx, ffmpeg, args...)
	hideWindow(cmd)
	d := &Decoder{cmd: cmd, frames: make(chan Frame, frameQueue), done: make(chan struct{})}
	var stdin io.WriteCloser
	if pipeIn {
		var err error
		if stdin, err = cmd.StdinPipe(); err != nil {
			return nil, err
		}
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = &d.stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("starting ffmpeg: %w", err)
	}
	if stdin != nil {
		d.stdin = stdin
	}
	go d.read(stdout)
	return d, nil
}

// Write sends bytes of the camera's stream to FFmpeg.
func (d *Decoder) Write(b []byte) error {
	if d.stdin == nil {
		return errors.New("video: this decoder reads its input itself")
	}
	_, err := d.stdin.Write(b)
	return err
}

// Frames delivers decoded frames. When nobody reads, new frames are dropped.
// The channel is closed when the decoder ends.
func (d *Decoder) Frames() <-chan Frame { return d.frames }

// Dropped counts frames dropped because nobody read them in time.
func (d *Decoder) Dropped() int64 { return d.dropped.Load() }

// Done is closed when FFmpeg has exited.
func (d *Decoder) Done() <-chan struct{} { return d.done }

// Err tells why the decoder ended (nil for a clean end).
func (d *Decoder) Err() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.err
}

// Exited reports whether the FFmpeg process has exited.
func (d *Decoder) Exited() bool {
	select {
	case <-d.done:
		return d.cmd.ProcessState != nil
	default:
		return false
	}
}

// CloseInput closes FFmpeg's stdin: it decodes what it has, then exits.
func (d *Decoder) CloseInput() error {
	var err error
	d.inOnce.Do(func() {
		if d.stdin != nil { // a decoder reading a URL has no input pipe
			err = d.stdin.Close()
		}
	})
	return err
}

// Close stops FFmpeg (killing it after 1 s) and waits for it.
func (d *Decoder) Close() error {
	d.closeOnce.Do(func() {
		_ = d.CloseInput()
		select {
		case <-d.done:
		case <-time.After(time.Second):
			_ = d.cmd.Process.Kill()
			<-d.done
		}
	})
	return nil
}

func (d *Decoder) read(stdout io.Reader) {
	defer close(d.done)
	defer close(d.frames)
	err := d.decode(bufio.NewReaderSize(stdout, 1<<20))
	_, _ = io.Copy(io.Discard, stdout) // let FFmpeg finish writing before Wait
	werr := d.cmd.Wait()
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case werr != nil:
		msg := urlRE.ReplaceAllString(strings.TrimSpace(d.stderr.String()), "<url>") // URLs may carry a token
		if msg == "" {
			msg = werr.Error()
		}
		d.err = fmt.Errorf("ffmpeg: %s", msg)
	case err != nil && !errors.Is(err, io.EOF):
		d.err = fmt.Errorf("ffmpeg output: %w", err)
	}
}

func (d *Decoder) decode(r *bufio.Reader) error {
	h, err := ReadY4MHeader(r)
	if err != nil {
		return err
	}
	rect := image.Rect(0, 0, h.Width, h.Height)
	yuv := image.NewYCbCr(rect, image.YCbCrSubsampleRatio420)
	for {
		if err := ReadY4MFrame(r, h, yuv); err != nil {
			return err
		}
		if len(d.frames) == cap(d.frames) { // nobody keeps up: drop before converting
			d.dropped.Add(1)
			continue
		}
		rgba := image.NewRGBA(rect)
		draw.Draw(rgba, rect, yuv, image.Point{}, draw.Src)
		select {
		case d.frames <- Frame{Img: rgba, FPS: h.FPS}:
		default: // never block FFmpeg
			d.dropped.Add(1)
		}
	}
}

// tail keeps the last 4 KiB written to it (FFmpeg's error output).
type tail struct {
	mu  sync.Mutex
	buf []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > 4096 {
		t.buf = t.buf[len(t.buf)-4096:]
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.buf)
}
