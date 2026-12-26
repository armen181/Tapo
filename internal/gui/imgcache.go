package gui

import (
	"image"
	"time"

	"gioui.org/op/paint"
)

// imgCache keeps one ImageOp per picture, so a frame or thumbnail is
// uploaded to the GPU once, not on every redraw.
type imgCache struct {
	src image.Image
	op  paint.ImageOp
}

func (c *imgCache) get(img image.Image) paint.ImageOp {
	if img != c.src {
		c.src, c.op = img, paint.NewImageOp(img)
	}
	return c.op
}

// grayOf is a greyscale copy of a picture (offline cameras).
func grayOf(img image.Image) *image.RGBA {
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			l := uint8((299*r + 587*g + 114*bl) / 1000 >> 8)
			i := out.PixOffset(x-b.Min.X, y-b.Min.Y)
			out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = l, l, l, uint8(a>>8)
		}
	}
	return out
}

// tileState is a camera tile's pictures: the current one, the one it is
// cross-fading from, and a greyscale copy for when the camera is offline.
type tileState struct {
	cur     image.Image
	curOp   paint.ImageOp
	prev    paint.ImageOp
	hasPrev bool
	pending bool // a cross-fade starts at the next frame
	f       fade
	graySrc image.Image
	grayOp  paint.ImageOp

	noPicSince time.Time // when the tile was first drawn without a picture
}

// shimmerFor is how long a tile shimmers while waiting for its first
// picture.
const shimmerFor = 8 * time.Second

func (u *UI) tileCache(id string) *tileState {
	if u.tiles == nil {
		u.tiles = map[string]*tileState{}
	}
	t, ok := u.tiles[id]
	if !ok {
		t = &tileState{}
		u.tiles[id] = t
	}
	return t
}

// picture is the tile's current picture op, starting a cross-fade when it
// changed.
func (t *tileState) picture(img image.Image) {
	if img == t.cur {
		return
	}
	if t.cur != nil {
		t.prev, t.hasPrev, t.pending = t.curOp, true, true
	}
	t.cur, t.curOp = img, paint.NewImageOp(img)
}

// gray is the greyscale op of img (made once per picture).
func (t *tileState) gray(img image.Image) paint.ImageOp {
	if t.graySrc != img {
		t.graySrc, t.grayOp = img, paint.NewImageOp(grayOf(img))
	}
	return t.grayOp
}
