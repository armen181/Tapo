package gui

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"github.com/armen181/Tapo/internal/video"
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
		err = png.Encode(f, img)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(path) // half a picture (a full disk) helps nobody
			return "", err
		}
		return path, nil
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
	u.cam.flashPending = !u.reduceMotion()
	u.redraw()
	u.run(func() func() {
		path, err := saveSnapshot(dir, d.Slug(), img, now)
		return func() {
			if err != nil {
				u.toastFor("Couldn't save the snapshot: "+err.Error(), 4*time.Second)
				return
			}
			u.showSnapCard(img, path)
		}
	})
}

// snapCardFor is how long the snapshot card stays (while not hovered).
const snapCardFor = 5 * time.Second

// showSnapCard shows the card for a saved snapshot.
func (u *UI) showSnapCard(img image.Image, path string) {
	u.snap = snapCard{on: true, img: paint.NewImageOp(img), pic: img.Bounds().Size(), path: path, until: u.d.Now().Add(snapCardFor)}
	u.redraw()
}

// layoutFlash draws the snapshot's white flash over the picture (120 ms).
func (u *UI) layoutFlash(gtx layout.Context, pic image.Rectangle) {
	c := &u.cam
	if c.flashPending {
		c.flashPending, c.flashAt = false, gtx.Now
	}
	if c.flashAt.IsZero() {
		return
	}
	const d = 120 * time.Millisecond
	t := gtx.Now.Sub(c.flashAt)
	if t >= d || u.reduceMotion() {
		c.flashAt = time.Time{}
		return
	}
	a := 0.6 * (1 - float32(t)/float32(d))
	paint.FillShape(gtx.Ops, color.NRGBA{255, 255, 255, uint8(255 * a)}, clip.Rect(pic).Op())
	gtx.Execute(op.InvalidateCmd{})
}

// layoutSnapCard draws the snapshot card at the bottom right of the video
// area, above the bottom capsule: it slides in, holds while hovered, and
// fades out snapCardFor after it was shown or the pointer left.
func (u *UI) layoutSnapCard(gtx layout.Context, area image.Point) {
	s := &u.snap
	if !s.on {
		return
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &s.tag, Kinds: pointer.Enter | pointer.Leave | pointer.Cancel})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			s.hover = e.Kind == pointer.Enter
		}
	}
	if s.show.Clicked(gtx) && u.d.OpenFolder != nil {
		open, path := u.d.OpenFolder, s.path
		u.run(func() func() {
			err := open(path)
			return func() {
				if err != nil {
					u.toastErr("Couldn't open the folder")
				}
			}
		})
	}
	now := u.d.Now()
	if s.hover {
		s.until = now.Add(snapCardFor) // leaving starts the time again
	}
	visible := now.Before(s.until)
	s.f.set(visible, gtx.Now)
	v := s.f.value(gtx, 180*time.Millisecond, u.reduceMotion())
	if !visible && v <= 0 {
		*s = snapCard{}
		return
	}
	if visible && !s.hover {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(s.until.Sub(now))})
	}
	c := &u.cam
	mg := gtx.Dp(gap3)
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(360), gtx.Dp(120))}
	if !visible {
		g = g.Disabled()
	}
	m := op.Record(gtx.Ops)
	dims := layout.UniformInset(10).Layout(g, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				w := gtx.Dp(96)
				h := w * 9 / 16
				if s.pic.X > 0 {
					h = min(w*s.pic.Y/s.pic.X, w)
				}
				sz := image.Pt(w, h)
				defer clip.UniformRRect(image.Rectangle{Max: sz}, gtx.Dp(6)).Push(gtx.Ops).Pop()
				g := gtx
				g.Constraints = layout.Exact(sz)
				widget.Image{Src: s.img, Fit: widget.Cover, Position: layout.Center}.Layout(g)
				return layout.Dimensions{Size: sz}
			}),
			layout.Rigid(layout.Spacer{Width: gap3}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(220))
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.text(tsCallout, rgb(0xFFFFFF), "Snapshot saved")
						l.Font.Weight = font.SemiBold
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.text(tsCaption, darkPalette.TextSecondary, filepath.Base(s.path))
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if u.d.OpenFolder == nil {
							return layout.Dimensions{}
						}
						return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.glassButton(gtx, &s.show, "Show in folder")
						})
					}),
				)
			}),
		)
	})
	call := m.Stop()
	bottom := u.aboveCapsule(area, mg)
	slide := int((1 - v) * float32(gtx.Dp(24)))
	at := image.Pt(area.X-c.floatW-mg-dims.Size.X+slide, bottom-dims.Size.Y)
	s.rect = image.Rectangle{Min: at, Max: at.Add(dims.Size)}.Add(c.videoRect.Min)
	defer op.Offset(at).Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, v).Pop()
	r := gtx.Dp(14)
	u.shadow(gtx, dims.Size, 14, u.shadowMd())
	paint.FillShape(gtx.Ops, colorAlpha(videoTint, 235), clip.UniformRRect(image.Rectangle{Max: dims.Size}, r).Op(gtx.Ops))
	area0 := clip.UniformRRect(image.Rectangle{Max: dims.Size}, r).Push(gtx.Ops)
	event.Op(gtx.Ops, &s.tag) // hovers hold it; clicks don't reach the video
	call.Add(gtx.Ops)         // inside the area: the pointer on the button still hovers the card
	area0.Pop()
}

// snapCard is the card shown after a snapshot: the picture, its file name
// and Show in folder.
type snapCard struct {
	on    bool
	img   paint.ImageOp
	pic   image.Point // the picture's size
	path  string
	until time.Time // when it hides (while not hovered)
	hover bool
	tag   bool // the hover area's tag
	show  widget.Clickable
	f     fade
	rect  image.Rectangle // in the window, last frame (tests)
}
