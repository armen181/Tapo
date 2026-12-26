package video

import (
	"os"
	"path/filepath"
	"sync"

	"github.com/armen181/Tapo/internal/hub"
	"github.com/armen181/Tapo/internal/relay"
	"github.com/armen181/Tapo/internal/tapo"
)

// HubSource gives a camera's hub at a quality (nil when signed out).
type HubSource interface {
	HubAt(d tapo.Device, q relay.Quality) *hub.Hub
}

// Feeds keeps one Feed per camera.
type Feeds struct {
	src      HubSource
	thumbDir string

	mu         sync.Mutex
	ffmpeg     string
	invalidate func()
	feeds      map[string]*Feed
	thumbs     map[string]*thumbStore // per camera, shared by its qualities
}

// NewFeeds returns an empty registry. Thumbnails go to thumbDir/<id>.jpg.
func NewFeeds(src HubSource, ffmpeg, thumbDir string) *Feeds {
	tightenModes(thumbDir)
	return &Feeds{src: src, ffmpeg: ffmpeg, thumbDir: thumbDir, feeds: map[string]*Feed{}, thumbs: map[string]*thumbStore{}}
}

// SetInvalidate sets the window's redraw function (known once it exists).
func (fs *Feeds) SetInvalidate(f func()) {
	fs.mu.Lock()
	fs.invalidate = f
	fs.mu.Unlock()
}

// FFmpegPath is the FFmpeg in use.
func (fs *Feeds) FFmpegPath() string {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	return fs.ffmpeg
}

// SetFFmpeg sets the FFmpeg path used from the next (re)start of any feed.
func (fs *Feeds) SetFFmpeg(path string) {
	fs.mu.Lock()
	fs.ffmpeg = path
	fs.mu.Unlock()
}

// Get returns the camera's feed at quality q, creating it on first use.
func (fs *Feeds) Get(d tapo.Device, q relay.Quality) *Feed {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	key := d.DeviceID + "|" + string(q)
	if f, ok := fs.feeds[key]; ok {
		return f
	}
	store, ok := fs.thumbs[d.DeviceID]
	if !ok {
		path := ""
		if fs.thumbDir != "" {
			path = filepath.Join(fs.thumbDir, d.DeviceID+".jpg")
		}
		store = newThumbStore(path, fs.redraw)
		fs.thumbs[d.DeviceID] = store
	}
	f := NewFeed(FeedConfig{
		Hub: func() *hub.Hub { return fs.src.HubAt(d, q) },
		FFmpeg: func() string {
			fs.mu.Lock()
			defer fs.mu.Unlock()
			return fs.ffmpeg
		},
		Invalidate: fs.redraw,
		thumbs:     store,
	})
	fs.feeds[key] = f
	return f
}

// ClearThumbs forgets every camera's picture and availability and deletes
// the saved pictures (signing out: the next account starts clean).
func (fs *Feeds) ClearThumbs() {
	fs.mu.Lock()
	stores := make([]*thumbStore, 0, len(fs.thumbs))
	for _, s := range fs.thumbs {
		stores = append(stores, s)
	}
	dir := fs.thumbDir
	fs.mu.Unlock()
	for _, s := range stores {
		s.clear()
	}
	if dir != "" {
		files, _ := filepath.Glob(filepath.Join(dir, "*.jpg"))
		for _, f := range files {
			_ = os.Remove(f)
		}
	}
}

// redraw asks the window for a new frame.
func (fs *Feeds) redraw() {
	fs.mu.Lock()
	inv := fs.invalidate
	fs.mu.Unlock()
	if inv != nil {
		inv()
	}
}

// Close stops every feed and waits for their FFmpeg processes.
func (fs *Feeds) Close() {
	fs.mu.Lock()
	feeds := make([]*Feed, 0, len(fs.feeds))
	for _, f := range fs.feeds {
		feeds = append(feeds, f)
	}
	fs.mu.Unlock()
	var wg sync.WaitGroup
	for _, f := range feeds {
		wg.Add(1)
		go func() { defer wg.Done(); f.Close() }()
	}
	wg.Wait()
}

// tightenModes makes pictures saved by earlier versions (0644 in a 0755
// folder) private like new ones.
func tightenModes(dir string) {
	if dir == "" {
		return
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return
	}
	_ = os.Chmod(dir, 0o700)
	files, _ := filepath.Glob(filepath.Join(dir, "*.jpg"))
	for _, f := range files {
		_ = os.Chmod(f, 0o600)
	}
}
