package video

import (
	"path/filepath"
	"sync"

	"tapo-go/internal/hub"
	"tapo-go/internal/tapo"
)

// HubSource gives a camera's hub (nil when signed out).
type HubSource interface {
	Hub(d tapo.Device) *hub.Hub
}

// Feeds keeps one Feed per camera.
type Feeds struct {
	src      HubSource
	thumbDir string

	mu         sync.Mutex
	ffmpeg     string
	invalidate func()
	feeds      map[string]*Feed
}

// NewFeeds returns an empty registry. Thumbnails go to thumbDir/<id>.jpg.
func NewFeeds(src HubSource, ffmpeg, thumbDir string) *Feeds {
	return &Feeds{src: src, ffmpeg: ffmpeg, thumbDir: thumbDir, feeds: map[string]*Feed{}}
}

// SetInvalidate sets the window's redraw function (known once it exists).
func (fs *Feeds) SetInvalidate(f func()) {
	fs.mu.Lock()
	fs.invalidate = f
	fs.mu.Unlock()
}

// SetFFmpeg sets the FFmpeg path used from the next (re)start of any feed.
func (fs *Feeds) SetFFmpeg(path string) {
	fs.mu.Lock()
	fs.ffmpeg = path
	fs.mu.Unlock()
}

// Get returns the camera's feed, creating it on first use.
func (fs *Feeds) Get(d tapo.Device) *Feed {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if f, ok := fs.feeds[d.DeviceID]; ok {
		return f
	}
	thumb := ""
	if fs.thumbDir != "" {
		thumb = filepath.Join(fs.thumbDir, d.DeviceID+".jpg")
	}
	f := NewFeed(FeedConfig{
		Hub: func() *hub.Hub { return fs.src.Hub(d) },
		FFmpeg: func() string {
			fs.mu.Lock()
			defer fs.mu.Unlock()
			return fs.ffmpeg
		},
		Invalidate: func() {
			fs.mu.Lock()
			inv := fs.invalidate
			fs.mu.Unlock()
			if inv != nil {
				inv()
			}
		},
		ThumbPath: thumb,
	})
	fs.feeds[d.DeviceID] = f
	return f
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
