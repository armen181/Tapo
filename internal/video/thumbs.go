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

// thumbStore is what is known about one camera, shared by its HD and SD
// feeds: its newest picture (from any feed, else the saved JPEG) with the
// time it was taken, and whether it was last seen online or offline.
type thumbStore struct {
	mu      sync.Mutex
	path    string
	notify  func() // a picture loaded in the background: redraw
	img     image.Image
	at      time.Time
	statted bool // the saved file's time was read
	loading bool // a background decode was started (or isn't wanted)
	gen     int  // bumped by set and clear: stale loads are dropped
	dirty   bool
	avail   Availability
	availAt time.Time

	saveMu sync.Mutex // one save (or clear) at a time
}

func newThumbStore(path string, notify func()) *thumbStore {
	if notify == nil {
		notify = func() {}
	}
	return &thumbStore{path: path, notify: notify}
}

// get returns the picture and its time. The saved file's time is known at
// once (a stat); the JPEG is decoded in the background, never on the
// caller's (UI) goroutine, and notify is called when it is ready.
func (t *thumbStore) get() (image.Image, time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.path != "" && !t.statted {
		t.statted = true
		if st, err := os.Stat(t.path); err == nil {
			t.at = st.ModTime()
		}
	}
	if t.img == nil && !t.loading && !t.at.IsZero() {
		t.loading = true
		go t.load(t.gen)
	}
	return t.img, t.at
}

func (t *thumbStore) load(gen int) {
	var img image.Image
	if f, err := os.Open(t.path); err == nil {
		img, _ = jpeg.Decode(f)
		f.Close()
	}
	t.mu.Lock()
	if t.gen == gen { // no newer picture arrived meanwhile
		if img != nil {
			t.img = img
		} else {
			t.at = time.Time{} // unreadable: treat as no picture
		}
	}
	t.mu.Unlock()
	t.notify()
}

func (t *thumbStore) set(img image.Image, at time.Time) {
	t.mu.Lock()
	t.img, t.at, t.dirty = img, at, true
	t.statted, t.loading = true, true
	t.gen++
	t.mu.Unlock()
}

func (t *thumbStore) availability() (Availability, time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.avail, t.availAt
}

func (t *thumbStore) setAvailability(a Availability, at time.Time) {
	t.mu.Lock()
	t.avail, t.availAt = a, at
	t.mu.Unlock()
}

// clear forgets the picture and availability and deletes the saved file
// (signing out).
func (t *thumbStore) clear() {
	t.saveMu.Lock()
	defer t.saveMu.Unlock()
	t.mu.Lock()
	t.img, t.at, t.dirty = nil, time.Time{}, false
	t.statted, t.loading = true, true
	t.avail, t.availAt = Unknown, time.Time{}
	t.gen++
	path := t.path
	t.mu.Unlock()
	if path != "" {
		_ = os.Remove(path)
	}
}

// save writes the picture (at most 320 px wide) as a private JPEG with its
// capture time as the file's mtime, so the age survives a restart. Each
// save writes its own temporary file, so the HD and SD feeds can't clobber
// each other.
func (t *thumbStore) save() {
	t.saveMu.Lock()
	defer t.saveMu.Unlock()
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
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp") // mode 0600
	if err != nil {
		return
	}
	tmp := f.Name()
	err = jpeg.Encode(f, scaleDown(rgba, 320), &jpeg.Options{Quality: 80})
	if cerr := f.Close(); err == nil && cerr == nil && os.Rename(tmp, path) == nil {
		_ = os.Chtimes(path, at, at)
		return
	}
	_ = os.Remove(tmp)
}
