package video

import (
	"image"
	"image/draw"
	"image/jpeg"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// thumbStore is one camera's picture, shared by its HD and SD feeds: the
// newest frame any of them showed, else the saved JPEG (time = its mtime).
type thumbStore struct {
	mu    sync.Mutex
	path  string
	img   image.Image
	at    time.Time
	tried bool
	dirty bool
}

func newThumbStore(path string) *thumbStore { return &thumbStore{path: path} }

func (t *thumbStore) get() (image.Image, time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.img == nil && !t.tried && t.path != "" {
		t.tried = true
		if f, err := os.Open(t.path); err == nil {
			if img, err := jpeg.Decode(f); err == nil {
				t.img = img
				if st, err := f.Stat(); err == nil {
					t.at = st.ModTime()
				}
			}
			f.Close()
		}
	}
	return t.img, t.at
}

func (t *thumbStore) set(img image.Image, at time.Time) {
	t.mu.Lock()
	t.img, t.at, t.dirty, t.tried = img, at, true, true
	t.mu.Unlock()
}

// save writes the picture (at most 320 px wide) as JPEG with its capture
// time as the file's mtime, so the age survives a restart.
func (t *thumbStore) save() {
	t.mu.Lock()
	img, at, path, dirty := t.img, t.at, t.path, t.dirty
	t.dirty = false
	t.mu.Unlock()
	if !dirty || img == nil || path == "" {
		return
	}
	rgba, ok := img.(*image.RGBA)
	if !ok {
		rgba = image.NewRGBA(img.Bounds())
		draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return
	}
	err = jpeg.Encode(f, scaleDown(rgba, 320), &jpeg.Options{Quality: 80})
	if cerr := f.Close(); err == nil && cerr == nil && os.Rename(tmp, path) == nil {
		_ = os.Chtimes(path, at, at)
	}
}
