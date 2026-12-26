package gui

import (
	"image"
	"image/color"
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

// grayOf is a greyscale copy of a picture (offline cameras), with fast
// paths for the decoder's RGBA frames and JPEG thumbnails (YCbCr).
func grayOf(img image.Image) *image.RGBA {
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	luma := func(r, g, bl uint32) uint8 { return uint8((299*r + 587*g + 114*bl) / 1000 >> 8) }
	switch src := img.(type) {
	case *image.RGBA:
		for y := 0; y < b.Dy(); y++ {
			si := src.PixOffset(b.Min.X, b.Min.Y+y)
			di := out.PixOffset(0, y)
			for x := 0; x < b.Dx(); x++ {
				p := src.Pix[si : si+4 : si+4]
				l := luma(uint32(p[0])*0x101, uint32(p[1])*0x101, uint32(p[2])*0x101)
				out.Pix[di], out.Pix[di+1], out.Pix[di+2], out.Pix[di+3] = l, l, l, p[3]
				si, di = si+4, di+4
			}
		}
	case *image.YCbCr:
		for y := b.Min.Y; y < b.Max.Y; y++ {
			di := out.PixOffset(0, y-b.Min.Y)
			for x := b.Min.X; x < b.Max.X; x++ {
				yi, ci := src.YOffset(x, y), src.COffset(x, y)
				r, g, bl := color.YCbCrToRGB(src.Y[yi], src.Cb[ci], src.Cr[ci])
				l := luma(uint32(r)*0x101, uint32(g)*0x101, uint32(bl)*0x101)
				out.Pix[di], out.Pix[di+1], out.Pix[di+2], out.Pix[di+3] = l, l, l, 0xff
				di += 4
			}
		}
	default:
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				r, g, bl, a := img.At(x, y).RGBA()
				i := out.PixOffset(x-b.Min.X, y-b.Min.Y)
				l := luma(r, g, bl)
				out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = l, l, l, uint8(a>>8)
			}
		}
	}
	return out
}

// tileState is a camera tile's pictures: the current one, the one it is
// cross-fading from, and a greyscale copy for when the camera is offline.
type tileState struct {
	cur      image.Image
	curOp    paint.ImageOp
	prev     paint.ImageOp
	hasPrev  bool
	pending  bool // a cross-fade starts at the next frame
	f        fade
	graySrc  image.Image // the picture grayOp was made from
	grayOp   paint.ImageOp
	grayBusy image.Image // being converted in the background

	noPicSince time.Time // when the tile was first drawn without a picture
}

// shimmerFor is how long a tile shimmers while waiting for its first
// picture.
const shimmerFor = 8 * time.Second

func (u *UI) tileCache(id string) *tileState { return lazy(&u.tiles, id) }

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

// grayFor is the greyscale op of a camera's picture: made in the
// background (once per picture); false until it is ready.
func (u *UI) grayFor(id string, img image.Image) (paint.ImageOp, bool) {
	t := u.tileCache(id)
	if t.graySrc == img && img != nil {
		return t.grayOp, true
	}
	if t.grayBusy != img {
		t.grayBusy = img
		u.run(func() func() {
			g := grayOf(img)
			return func() {
				if t.grayBusy == img {
					t.graySrc, t.grayOp, t.grayBusy = img, paint.NewImageOp(g), nil
				}
			}
		})
	}
	return paint.ImageOp{}, false
}

// grayOrColour is a camera's picture in grey, or in colour until the grey
// copy is made.
func (u *UI) grayOrColour(id string, img image.Image) paint.ImageOp {
	if op, ok := u.grayFor(id, img); ok {
		return op
	}
	t := u.tileCache(id)
	t.picture(img)
	return t.curOp
}
