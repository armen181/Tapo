package gui

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"tapo-go/internal/video"
)

// saveSnapshot writes img as <dir>/<slug>-YYYYMMDD-HHMMSS.png, adding -2,
// -3 … rather than overwrite an existing file.
func saveSnapshot(dir, slug string, img image.Image, now time.Time) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	base := filepath.Join(dir, slug+"-"+now.Format("20060102-150405"))
	for n := 1; ; n++ {
		path := base + ".png"
		if n > 1 {
			path = fmt.Sprintf("%s-%d.png", base, n)
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) && n < 1000 {
			continue
		}
		if err != nil {
			return "", err
		}
		if err := png.Encode(f, img); err != nil {
			f.Close()
			return "", err
		}
		return path, f.Close()
	}
}

// snapshot saves the camera view's live picture in the background.
func (u *UI) snapshot() {
	if u.camFeed == nil {
		return
	}
	img := u.camFeed.Frame()
	if img == nil || u.camFeed.Status().State != video.Playing {
		u.toastFor("Wait for the live picture", 3*time.Second)
		return
	}
	d, _ := u.device(u.cameraID)
	dir, now := u.d.SnapshotDir, u.d.Now()
	u.run(func() func() {
		path, err := saveSnapshot(dir, d.Slug(), img, now)
		return func() {
			if err != nil {
				u.toastFor("Couldn't save the snapshot: "+err.Error(), 4*time.Second)
				return
			}
			u.toastFor("Snapshot saved to "+path, 4*time.Second)
		}
	})
}
