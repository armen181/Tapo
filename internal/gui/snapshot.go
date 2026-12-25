package gui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"time"
)

// saveSnapshot writes img as <dir>/<slug>-YYYYMMDD-HHMMSS.png.
func saveSnapshot(dir, slug string, img image.Image, now time.Time) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, slug+"-"+now.Format("20060102-150405")+".png")
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return "", err
	}
	return path, f.Close()
}

// snapshot saves the camera view's current frame in the background.
func (u *UI) snapshot() {
	if u.camFeed == nil {
		return
	}
	img := u.camFeed.Frame()
	if img == nil {
		u.toastFor("No picture to save yet", 3*time.Second)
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
			u.toastFor("Saved "+filepath.Base(path), 3*time.Second)
		}
	})
}
