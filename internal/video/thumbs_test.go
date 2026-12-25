package video

import (
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func picture(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, 255
	}
	return img
}

func TestThumbStore_ConcurrentSaves(t *testing.T) {
	path := filepath.Join(t.TempDir(), "D1.jpg")
	s := newThumbStore(path, nil)
	for round := 0; round < 40; round++ {
		var wg sync.WaitGroup
		for g := 0; g < 6; g++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				s.set(picture(640, 360, color.RGBA{uint8(round), uint8(g * 40), 90, 255}), time.Now())
				s.save()
			}()
		}
		wg.Wait()
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		_, err = jpeg.Decode(f)
		f.Close()
		if err != nil {
			t.Fatalf("round %d: saved picture is corrupt: %v", round, err)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "*.tmp*")); len(left) > 0 {
		t.Fatalf("temporary files left: %v", left)
	}
}

// The HD and SD feeds of a camera may save at the same moment: a fixed
// temporary name ("D1.jpg.tmp") lets one save clobber the other's file.
func TestThumbStore_NoFixedTempName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "D1.jpg")
	if err := os.Mkdir(path+".tmp", 0o755); err != nil { // occupy the fixed name
		t.Fatal(err)
	}
	s := newThumbStore(path, nil)
	s.set(picture(32, 18, color.RGBA{1, 2, 3, 255}), time.Now())
	s.save()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("picture not saved: %v", err)
	}
}

func TestThumbStore_FileMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "D1.jpg")
	s := newThumbStore(path, nil)
	s.set(picture(32, 18, color.RGBA{1, 2, 3, 255}), time.Now())
	s.save()
	st, err := os.Stat(path)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v (%v), want 0600", st.Mode().Perm(), err)
	}
}

func TestThumbStore_DecodeOffUIGoroutine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "D1.jpg")
	f, _ := os.Create(path)
	_ = jpeg.Encode(f, picture(320, 180, color.RGBA{200, 100, 50, 255}), nil)
	f.Close()
	at := time.Date(2026, 12, 25, 10, 0, 0, 0, time.Local)
	_ = os.Chtimes(path, at, at)
	var notified atomic.Int32
	s := newThumbStore(path, func() { notified.Add(1) })
	img, got := s.get()
	if img != nil {
		t.Fatal("first get decoded the JPEG on the caller's goroutine")
	}
	if !got.Equal(at) {
		t.Fatalf("time %v, want the file's %v at once (the refresher needs it)", got, at)
	}
	eventually(t, 2*time.Second, "picture loaded in the background", func() bool { img, _ := s.get(); return img != nil })
	if notified.Load() == 0 {
		t.Fatal("nobody was told the picture arrived")
	}
}

func TestFeeds_ClearThumbs(t *testing.T) {
	dir := t.TempDir()
	fs := NewFeeds(hubsByQuality{}, "ffmpeg", dir)
	defer fs.Close()
	d := tapoDevice("D1")
	f := fs.Get(d, "VGA")
	f.cfg.thumbs.set(picture(32, 18, color.RGBA{1, 2, 3, 255}), time.Now())
	f.cfg.thumbs.save()
	other := filepath.Join(dir, "D2.jpg") // a camera not opened this run
	_ = os.WriteFile(other, []byte("x"), 0o600)
	fs.ClearThumbs()
	if f.Thumbnail() != nil || !f.ThumbTime().IsZero() {
		t.Fatal("picture still cached after ClearThumbs")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.jpg")); len(left) > 0 {
		t.Fatalf("pictures left on disk: %v", left)
	}
}

func TestFeeds_TightensOldPictureModes(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "thumbs")
	_ = os.MkdirAll(dir, 0o755)
	old := filepath.Join(dir, "D1.jpg")
	_ = os.WriteFile(old, []byte("x"), 0o644) // saved by an earlier version
	fs := NewFeeds(hubsByQuality{}, "ffmpeg", dir)
	defer fs.Close()
	if st, _ := os.Stat(old); st.Mode().Perm() != 0o600 {
		t.Fatalf("old picture mode %v, want 0600", st.Mode().Perm())
	}
	if st, _ := os.Stat(dir); st.Mode().Perm() != 0o700 {
		t.Fatalf("picture folder mode %v, want 0700", st.Mode().Perm())
	}
}
