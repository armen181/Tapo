package gui

import (
	"image"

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
