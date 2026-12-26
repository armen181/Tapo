package gui

import (
	"image"
	"image/color"
	"math"
	"testing"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// Made-up camera pictures for the README screenshots: simple scenes drawn
// with Gio's vector ops, so no real footage is ever published.

type scene int

const (
	sceneFrontDoor scene = iota
	sceneDriveway
	sceneGarden
	sceneLivingRoom
	sceneGarage
	sceneBackYard
)

// painter draws in fractions of the picture: (0,0) top left, (1,1) bottom right.
type painter struct {
	ops  *op.Ops
	w, h float32
}

func (p painter) pt(x, y float32) f32.Point { return f32.Pt(x*p.w, y*p.h) }

func (p painter) box(x0, y0, x1, y1 float32) image.Rectangle {
	return image.Rect(int(x0*p.w), int(y0*p.h), int(x1*p.w), int(y1*p.h))
}

func (p painter) rect(c color.NRGBA, x0, y0, x1, y1 float32) {
	paint.FillShape(p.ops, c, clip.Rect(p.box(x0, y0, x1, y1)).Op())
}

// rrect is a rounded box; r is a fraction of the picture's height.
func (p painter) rrect(c color.NRGBA, x0, y0, x1, y1, r float32) {
	paint.FillShape(p.ops, c, p.rrectOp(x0, y0, x1, y1, r))
}

func (p painter) rrectOp(x0, y0, x1, y1, r float32) clip.Op {
	n := int(r * p.h)
	return clip.RRect{Rect: p.box(x0, y0, x1, y1), SE: n, SW: n, NW: n, NE: n}.Op(p.ops)
}

func (p painter) oval(c color.NRGBA, cx, cy, rx, ry float32) {
	paint.FillShape(p.ops, c, clip.Ellipse(p.box(cx-rx, cy-ry, cx+rx, cy+ry)).Op(p.ops))
}

// ring is an oval outline of width w (a fraction of the height).
func (p painter) ring(c color.NRGBA, cx, cy, rx, ry, w float32) {
	path := clip.Ellipse(p.box(cx-rx, cy-ry, cx+rx, cy+ry)).Path(p.ops)
	paint.FillShape(p.ops, c, clip.Stroke{Path: path, Width: w * p.h}.Op())
}

func (p painter) path(closed bool, xy ...float32) clip.PathSpec {
	var path clip.Path
	path.Begin(p.ops)
	path.MoveTo(p.pt(xy[0], xy[1]))
	for i := 2; i+1 < len(xy); i += 2 {
		path.LineTo(p.pt(xy[i], xy[i+1]))
	}
	if closed {
		path.Close()
	}
	return path.End()
}

func (p painter) poly(c color.NRGBA, xy ...float32) {
	paint.FillShape(p.ops, c, clip.Outline{Path: p.path(true, xy...)}.Op())
}

func (p painter) polyOp(xy ...float32) clip.Op { return clip.Outline{Path: p.path(true, xy...)}.Op() }

// line is an open stroke of width w (a fraction of the height).
func (p painter) line(c color.NRGBA, w float32, xy ...float32) {
	paint.FillShape(p.ops, c, clip.Stroke{Path: p.path(false, xy...), Width: w * p.h}.Op())
}

// grad fills shape with a gradient from c0 at y0 to c1 at y1.
func (p painter) grad(shape clip.Op, y0, y1 float32, c0, c1 color.NRGBA) {
	defer shape.Push(p.ops).Pop()
	paint.LinearGradientOp{Stop1: p.pt(0, y0), Stop2: p.pt(0, y1), Color1: c0, Color2: c1}.Add(p.ops)
	paint.PaintOp{}.Add(p.ops)
}

func (p painter) gradRect(x0, y0, x1, y1 float32, c0, c1 color.NRGBA) {
	p.grad(clip.Rect(p.box(x0, y0, x1, y1)).Op(), y0, y1, c0, c1)
}

func shade(c color.NRGBA, a uint8) color.NRGBA { c.A = a; return c }

var (
	inkBlack = rgb(0x000000)
	inkWhite = rgb(0xFFFFFF)
)

// shadow is a soft dark ellipse on the ground.
func (p painter) shadow(cx, cy, rx, ry float32) {
	for i, a := range []uint8{0x18, 0x18, 0x20} {
		k := 1 - float32(i)*0.18
		p.oval(shade(inkBlack, a), cx, cy, rx*k, ry*k)
	}
}

// tree is a trunk with a leafy crown centred at (x, y).
func (p painter) tree(x, y, size float32, light, dark color.NRGBA) {
	p.rect(rgb(0x6B4A2F), x-size*0.08, y, x+size*0.08, y+size*1.6)
	for _, b := range [][4]float32{{-0.5, 0.2, 0.55, 0.45}, {0.5, 0.15, 0.6, 0.5}, {0, -0.3, 0.7, 0.55}, {-0.25, 0.35, 0.5, 0.4}, {0.3, 0.4, 0.5, 0.4}} {
		p.oval(dark, x+b[0]*size, y+b[1]*size, b[2]*size, b[3]*size*1.6)
	}
	for _, b := range [][4]float32{{-0.3, -0.05, 0.45, 0.35}, {0.25, -0.2, 0.45, 0.35}, {0.05, 0.15, 0.4, 0.3}} {
		p.oval(light, x+b[0]*size, y+b[1]*size, b[2]*size, b[3]*size*1.6)
	}
}

// bush is a row of overlapping leafy ovals.
func (p painter) bush(x0, x1, y, r float32, light, dark color.NRGBA) {
	for x := x0; x <= x1; x += r * 0.9 {
		p.oval(dark, x, y, r, r*1.4)
	}
	for x := x0 + r*0.4; x <= x1; x += r * 1.3 {
		p.oval(light, x, y-r*0.35, r*0.6, r*0.8)
	}
}

// person stands with their feet at (x, y); h is their height.
func (p painter) person(x, y, h float32, shirt, trousers color.NRGBA) {
	w := h * 0.17 * p.h / p.w // in x fractions: people stay upright in wide pictures
	p.shadow(x, y, w*1.4, h*0.04)
	skin, hair := rgb(0xC98E6B), rgb(0x3A2A20)
	p.rrect(trousers, x-w*0.48, y-h*0.47, x-w*0.04, y, h*0.03)
	p.rrect(trousers, x+w*0.04, y-h*0.47, x+w*0.48, y, h*0.03)
	p.rrect(rgb(0x2B2B2E), x-w*0.55, y-h*0.03, x-w*0.02, y+h*0.01, h*0.01)
	p.rrect(rgb(0x2B2B2E), x+w*0.02, y-h*0.03, x+w*0.55, y+h*0.01, h*0.01)
	p.rrect(shirt, x-w*0.7, y-h*0.82, x-w*0.48, y-h*0.45, h*0.04) // arms
	p.rrect(shirt, x+w*0.48, y-h*0.82, x+w*0.7, y-h*0.45, h*0.04)
	p.oval(skin, x-w*0.59, y-h*0.44, w*0.1, h*0.035)
	p.oval(skin, x+w*0.59, y-h*0.44, w*0.1, h*0.035)
	p.rrect(shirt, x-w*0.52, y-h*0.84, x+w*0.52, y-h*0.42, h*0.08)
	p.rect(skin, x-w*0.12, y-h*0.88, x+w*0.12, y-h*0.82)
	p.oval(skin, x, y-h*0.92, w*0.3, h*0.085)
	p.poly(hair, x-w*0.31, y-h*0.92, x-w*0.28, y-h*0.99, x, y-h*1.02, x+w*0.28, y-h*0.99, x+w*0.31, y-h*0.92, x, y-h*0.96)
}

func drawFrontDoor(p painter, who bool) {
	p.gradRect(0, 0, 1, 0.66, rgb(0xEADFCB), rgb(0xD5C4A8))
	for y := float32(0.04); y < 0.66; y += 0.046 {
		p.rect(shade(rgb(0x8C7A5E), 0x30), 0, y, 1, y+0.004)
	}
	// Window.
	p.rect(rgb(0xF4F1EA), 0.07, 0.09, 0.35, 0.49)
	p.gradRect(0.09, 0.11, 0.33, 0.47, rgb(0xA9CDE3), rgb(0x5E8DAE))
	p.poly(shade(inkWhite, 0x40), 0.09, 0.30, 0.20, 0.11, 0.26, 0.11, 0.09, 0.40)
	p.rect(rgb(0xF4F1EA), 0.205, 0.11, 0.215, 0.47)
	p.rect(rgb(0xF4F1EA), 0.09, 0.285, 0.33, 0.295)
	p.rect(rgb(0xEFEBE3), 0.06, 0.49, 0.36, 0.515)
	// Door.
	p.rect(rgb(0xF4F1EA), 0.49, 0.07, 0.77, 0.66)
	p.gradRect(0.515, 0.095, 0.745, 0.66, rgb(0x34676C), rgb(0x23474B))
	p.rrect(shade(inkBlack, 0x22), 0.54, 0.29, 0.62, 0.62, 0.008)
	p.rrect(shade(inkBlack, 0x22), 0.64, 0.29, 0.72, 0.62, 0.008)
	p.gradRect(0.55, 0.13, 0.71, 0.25, rgb(0xB9D6E6), rgb(0x7FA6BE))
	p.oval(rgb(0xD4B06A), 0.725, 0.42, 0.008, 0.016)
	// Lamp and house number.
	p.oval(shade(rgb(0xFFE6A6), 0x50), 0.84, 0.26, 0.05, 0.09)
	p.rrect(rgb(0x2C2C2C), 0.825, 0.19, 0.855, 0.33, 0.01)
	p.rect(rgb(0xFFE9B0), 0.83, 0.21, 0.85, 0.30)
	p.rrect(rgb(0x2C2C2C), 0.815, 0.40, 0.865, 0.46, 0.008)
	p.rrect(rgb(0xE8E2D6), 0.83, 0.415, 0.85, 0.445, 0.004)
	// Porch.
	p.gradRect(0, 0.66, 1, 1, rgb(0xBDB7AE), rgb(0x8E8981))
	p.rect(rgb(0xD3CEC6), 0, 0.66, 1, 0.685)
	for _, x := range []float32{-0.6, -0.2, 0.2, 0.6, 1.0, 1.4} {
		p.line(shade(inkBlack, 0x18), 0.003, 0.5+(x-0.5)*0.35, 0.685, x, 1)
	}
	p.rect(shade(inkBlack, 0x18), 0, 0.80, 1, 0.803)
	p.poly(rgb(0x5B4636), 0.53, 0.70, 0.73, 0.70, 0.765, 0.81, 0.495, 0.81)
	p.poly(rgb(0x6E5643), 0.545, 0.715, 0.715, 0.715, 0.74, 0.795, 0.52, 0.795)
	// Pots.
	for _, x := range []float32{0.42, 0.84} {
		p.shadow(x, 0.80, 0.06, 0.02)
		p.poly(rgb(0xB5653E), x-0.045, 0.68, x+0.045, 0.68, x+0.035, 0.80, x-0.035, 0.80)
		p.rect(rgb(0xC77750), x-0.05, 0.67, x+0.05, 0.695)
		p.bush(x-0.05, x+0.05, 0.62, 0.035, rgb(0x6AA84F), rgb(0x3E7330))
	}
	// A parcel.
	p.shadow(0.20, 0.87, 0.10, 0.025)
	p.poly(rgb(0xD8B285), 0.12, 0.73, 0.25, 0.73, 0.29, 0.70, 0.16, 0.70)
	p.poly(rgb(0xA57E55), 0.25, 0.73, 0.29, 0.70, 0.29, 0.83, 0.25, 0.87)
	p.rect(rgb(0xC49A6C), 0.12, 0.73, 0.25, 0.87)
	p.rect(rgb(0xE9DDC4), 0.175, 0.73, 0.195, 0.87)
	if who {
		p.person(0.36, 0.95, 0.62, rgb(0xC0392B), rgb(0x2E3B55))
	}
}

func drawDriveway(p painter, who bool) {
	p.gradRect(0, 0, 1, 0.45, rgb(0x86AEDB), rgb(0xF2D7AE))
	p.oval(shade(inkWhite, 0xB0), 0.70, 0.12, 0.10, 0.035)
	p.oval(shade(inkWhite, 0xB0), 0.78, 0.10, 0.07, 0.03)
	p.bush(0.36, 1.05, 0.42, 0.05, rgb(0x5E8F55), rgb(0x3F6B3A))
	// Garage.
	p.poly(rgb(0x555A62), -0.02, 0.22, 0.20, 0.10, 0.42, 0.22)
	p.gradRect(0, 0.22, 0.40, 0.64, rgb(0xE2DBCD), rgb(0xCFC6B5))
	p.gradRect(0.05, 0.33, 0.34, 0.64, rgb(0xF2F0EB), rgb(0xD9D6CF))
	for y := float32(0.37); y < 0.64; y += 0.045 {
		p.rect(shade(inkBlack, 0x1C), 0.05, y, 0.34, y+0.004)
	}
	// Hedge and gate.
	p.bush(0.58, 1.05, 0.50, 0.04, rgb(0x4F8A45), rgb(0x2F5E2E))
	p.rect(rgb(0x7D7D7D), 0.43, 0.38, 0.445, 0.56)
	p.rect(rgb(0x7D7D7D), 0.555, 0.38, 0.57, 0.56)
	for x := float32(0.452); x < 0.555; x += 0.014 {
		p.rect(rgb(0x2E2E2E), x, 0.41, x+0.004, 0.555)
	}
	p.rect(rgb(0x2E2E2E), 0.445, 0.41, 0.555, 0.418)
	// Lawn and drive.
	p.gradRect(0, 0.56, 1, 1, rgb(0x86B35E), rgb(0x4E8A34))
	p.rect(rgb(0xCFC6B5), 0, 0.56, 0.40, 0.64)
	drive := p.polyOp(0.42, 0.555, 0.58, 0.555, 1.05, 1, -0.05, 1)
	p.grad(drive, 0.555, 1, rgb(0x9A9692), rgb(0x6C6864))
	for _, y := range []float32{0.6, 0.67, 0.76, 0.88} {
		k := (y - 0.555) / 0.445
		p.line(shade(inkBlack, 0x20), 0.002, 0.42-k*0.47, y, 0.58+k*0.47, y)
	}
	// Car.
	p.shadow(0.585, 0.83, 0.22, 0.04)
	p.poly(rgb(0x1E4F8C), 0.43, 0.62, 0.48, 0.52, 0.69, 0.52, 0.74, 0.62)
	p.poly(rgb(0x1C2836), 0.455, 0.615, 0.495, 0.535, 0.675, 0.535, 0.715, 0.615)
	p.poly(shade(inkWhite, 0x30), 0.50, 0.615, 0.53, 0.535, 0.56, 0.535, 0.53, 0.615)
	p.grad(p.rrectOp(0.40, 0.60, 0.77, 0.80, 0.03), 0.60, 0.80, rgb(0x3A7BD5), rgb(0x1E4F8C))
	p.rrect(rgb(0xD63031), 0.415, 0.65, 0.48, 0.69, 0.01)
	p.rrect(rgb(0xD63031), 0.69, 0.65, 0.755, 0.69, 0.01)
	p.rrect(rgb(0xF2F2F2), 0.545, 0.70, 0.625, 0.74, 0.006)
	p.rrect(rgb(0x1A1A1A), 0.42, 0.78, 0.48, 0.85, 0.015)
	p.rrect(rgb(0x1A1A1A), 0.69, 0.78, 0.75, 0.85, 0.015)
	if who {
		p.person(0.28, 0.93, 0.5, rgb(0x2D6A4F), rgb(0x3B3B3B))
	}
}

func drawGarden(p painter, who bool) {
	p.gradRect(0, 0, 1, 0.45, rgb(0x8EC5EA), rgb(0xDCEEF8))
	p.oval(shade(inkWhite, 0xC0), 0.25, 0.10, 0.09, 0.03)
	p.oval(shade(inkWhite, 0xC0), 0.31, 0.08, 0.06, 0.03)
	p.bush(-0.05, 1.05, 0.38, 0.055, rgb(0x5C8A4E), rgb(0x3F6B3A))
	p.poly(rgb(0x8A4B3A), 0.60, 0.36, 0.68, 0.26, 0.86, 0.26, 0.94, 0.36)
	// Fence.
	for x, i := float32(0), 0; x < 1; x, i = x+0.04, i+1 {
		c := rgb(0xA47B55)
		if i%2 == 1 {
			c = rgb(0x96704C)
		}
		p.poly(c, x, 0.36, x+0.0175, 0.345, x+0.035, 0.36, x+0.035, 0.53, x, 0.53)
	}
	p.rect(rgb(0x8A6542), 0, 0.39, 1, 0.405)
	// Lawn with stripes.
	p.gradRect(0, 0.53, 1, 1, rgb(0x86BC5C), rgb(0x4E8A34))
	for i := 0; i < 7; i += 2 {
		x := float32(i) * 0.16
		p.poly(shade(inkWhite, 0x14), x-0.1, 1, x+0.06, 1, x+0.13, 0.53, x+0.06, 0.53)
	}
	p.gradRect(0, 0.53, 1, 0.59, rgb(0x5A3E2B), rgb(0x4A3323))
	flowers := []color.NRGBA{rgb(0xE0533D), rgb(0xF2C641), rgb(0xE77FB0), rgb(0xFAFAFA), rgb(0x9B6BD6)}
	for i := 0; i < 60; i++ {
		x := float32(i)*0.0167 + 0.004*float32(i%3)
		p.oval(rgb(0x3E7330), x, 0.545, 0.008, 0.02)
		p.oval(flowers[i%len(flowers)], x, 0.535+0.012*float32(i%2), 0.006, 0.011)
	}
	// Tree and its shadow.
	p.shadow(0.74, 0.80, 0.18, 0.05)
	p.tree(0.82, 0.30, 0.22, rgb(0x6FAF53), rgb(0x3D7A33))
	// Stepping stones.
	for i := 0; i < 6; i++ {
		k := float32(i) / 5
		x := 0.40 + 0.12*float32(math.Sin(float64(k)*2.2))
		p.oval(rgb(0x9C968C), x, 0.97-k*0.36, 0.06-k*0.035, 0.03-k*0.017)
		p.oval(rgb(0xBAB4A9), x, 0.965-k*0.36, 0.055-k*0.032, 0.026-k*0.015)
	}
	// Bench.
	p.shadow(0.20, 0.71, 0.12, 0.02)
	p.rect(rgb(0x5B3F28), 0.10, 0.63, 0.115, 0.71)
	p.rect(rgb(0x5B3F28), 0.285, 0.63, 0.30, 0.71)
	for _, y := range []float32{0.565, 0.59} {
		p.rect(rgb(0x8A6240), 0.09, y, 0.31, y+0.018)
	}
	p.rect(rgb(0x9C7049), 0.08, 0.62, 0.32, 0.645)
	if who {
		p.person(0.56, 0.86, 0.42, rgb(0xF4A261), rgb(0x264653))
	}
}

func drawLivingRoom(p painter, who bool) {
	p.gradRect(0, 0, 1, 0.62, rgb(0xF0E7DB), rgb(0xE0D3C2))
	// Window with curtains.
	p.rect(rgb(0xFBFAF7), 0.61, 0.07, 0.93, 0.53)
	p.gradRect(0.63, 0.09, 0.91, 0.51, rgb(0xBFDDF0), rgb(0xEAF4FA))
	p.bush(0.63, 0.91, 0.44, 0.04, rgb(0x9BC48A), rgb(0x7FAE6E))
	p.rect(rgb(0xFBFAF7), 0.765, 0.09, 0.775, 0.51)
	p.poly(rgb(0xC9B79C), 0.57, 0.04, 0.65, 0.04, 0.63, 0.60, 0.56, 0.60)
	p.poly(rgb(0xC9B79C), 0.89, 0.04, 0.97, 0.04, 0.98, 0.60, 0.91, 0.60)
	p.rect(rgb(0x8C7B66), 0.55, 0.035, 0.99, 0.045)
	// Picture.
	p.rect(rgb(0x3A3330), 0.12, 0.11, 0.31, 0.31)
	p.gradRect(0.13, 0.125, 0.30, 0.295, rgb(0xF2B880), rgb(0xD9658B))
	p.oval(rgb(0xFCE9C8), 0.25, 0.19, 0.025, 0.04)
	p.poly(rgb(0x6B4E71), 0.13, 0.295, 0.19, 0.22, 0.24, 0.27, 0.30, 0.20, 0.30, 0.295)
	// Floor and rug.
	p.gradRect(0, 0.62, 1, 1, rgb(0xBC8E5A), rgb(0x8E6338))
	for i := -6; i < 14; i++ {
		x := float32(i) * 0.1
		p.line(shade(inkBlack, 0x1A), 0.002, 0.5+(x-0.5)*0.45, 0.62, x, 1)
	}
	p.oval(rgb(0x5D6E8A), 0.42, 0.87, 0.33, 0.10)
	p.oval(rgb(0x7186A6), 0.42, 0.87, 0.30, 0.085)
	// Sofa.
	p.shadow(0.30, 0.74, 0.27, 0.03)
	p.rrect(rgb(0x58788B), 0.07, 0.43, 0.53, 0.62, 0.03)
	p.rrect(rgb(0x6C8C9F), 0.05, 0.57, 0.55, 0.72, 0.03)
	p.rrect(rgb(0x4E6D80), 0.03, 0.50, 0.11, 0.74, 0.03)
	p.rrect(rgb(0x4E6D80), 0.49, 0.50, 0.57, 0.74, 0.03)
	p.rrect(rgb(0xE2B65C), 0.13, 0.46, 0.24, 0.59, 0.03)
	p.rrect(rgb(0xD9826A), 0.36, 0.46, 0.47, 0.59, 0.03)
	// Table, lamp, plant.
	p.shadow(0.43, 0.84, 0.13, 0.02)
	p.rect(rgb(0x3E3127), 0.33, 0.79, 0.345, 0.84)
	p.rect(rgb(0x3E3127), 0.515, 0.79, 0.53, 0.84)
	p.rrect(rgb(0x4A3B2E), 0.31, 0.765, 0.55, 0.795, 0.008)
	p.rrect(rgb(0xF5F1EA), 0.41, 0.74, 0.44, 0.765, 0.004)
	p.oval(shade(rgb(0xFFE7B0), 0x40), 0.61, 0.33, 0.08, 0.12)
	p.line(rgb(0x2E2E2E), 0.006, 0.61, 0.36, 0.61, 0.74)
	p.oval(rgb(0x2E2E2E), 0.61, 0.745, 0.03, 0.01)
	p.poly(rgb(0xF3E3BE), 0.585, 0.26, 0.635, 0.26, 0.655, 0.36, 0.565, 0.36)
	p.poly(rgb(0xA35B3A), 0.875, 0.64, 0.945, 0.64, 0.935, 0.75, 0.885, 0.75)
	for _, l := range [][4]float32{{0.88, 0.56, 0.03, 0.08}, {0.94, 0.55, 0.03, 0.09}, {0.91, 0.50, 0.025, 0.1}, {0.86, 0.60, 0.025, 0.05}, {0.96, 0.60, 0.025, 0.05}} {
		p.oval(rgb(0x3E7A3A), l[0], l[1], l[2], l[3])
	}
	if who {
		p.person(0.72, 0.93, 0.6, rgb(0x6C5CE7), rgb(0x2D3436))
	}
}

func drawGarage(p painter, who bool) {
	p.gradRect(0, 0, 1, 0.62, rgb(0xC9C6C0), rgb(0xA9A59E))
	// Shelves with boxes.
	for _, x := range []float32{0.04, 0.32} {
		p.rect(rgb(0x5A5A5A), x, 0.08, x+0.012, 0.64)
	}
	for _, y := range []float32{0.18, 0.34, 0.50} {
		p.rect(rgb(0x6A6A6A), 0.04, y, 0.332, y+0.012)
	}
	boxes := [][5]float32{{0.06, 0.10, 0.13, 0.18, 0}, {0.14, 0.12, 0.22, 0.18, 1}, {0.23, 0.09, 0.31, 0.18, 2},
		{0.07, 0.25, 0.17, 0.34, 1}, {0.19, 0.27, 0.30, 0.34, 0}, {0.06, 0.41, 0.15, 0.50, 2}, {0.17, 0.43, 0.24, 0.50, 0}, {0.25, 0.40, 0.31, 0.50, 1}}
	tones := []color.NRGBA{rgb(0xB88D5E), rgb(0x8F8F8F), rgb(0xD0C3A8)}
	for _, b := range boxes {
		p.rect(tones[int(b[4])], b[0], b[1], b[2], b[3])
		p.rect(shade(inkBlack, 0x20), b[0], b[1], b[2], b[1]+0.008)
	}
	// Garage door.
	p.gradRect(0.48, 0.08, 0.96, 0.62, rgb(0xE6E3DD), rgb(0xCFCBC4))
	for y := float32(0.14); y < 0.62; y += 0.06 {
		p.rect(shade(inkBlack, 0x22), 0.48, y, 0.96, y+0.005)
	}
	p.rect(rgb(0x8C8C8C), 0.46, 0.06, 0.98, 0.08)
	// Floor and a bike.
	p.gradRect(0, 0.62, 1, 1, rgb(0xB2AEA7), rgb(0x8A867F))
	p.oval(shade(inkBlack, 0x18), 0.70, 0.86, 0.12, 0.03)
	p.shadow(0.62, 0.92, 0.2, 0.03)
	for _, x := range []float32{0.50, 0.74} {
		p.ring(rgb(0x262626), x, 0.80, 0.07, 0.12, 0.018)
		p.oval(rgb(0x555555), x, 0.80, 0.008, 0.014)
	}
	frameC := rgb(0xB03A2E)
	p.line(frameC, 0.012, 0.50, 0.80, 0.58, 0.66, 0.70, 0.66, 0.74, 0.80)
	p.line(frameC, 0.012, 0.50, 0.80, 0.60, 0.80, 0.70, 0.66)
	p.line(frameC, 0.012, 0.60, 0.80, 0.57, 0.62)
	p.line(rgb(0x262626), 0.014, 0.545, 0.615, 0.60, 0.615)
	p.line(rgb(0x262626), 0.01, 0.70, 0.66, 0.69, 0.60, 0.72, 0.59)
	if who {
		p.person(0.28, 0.95, 0.66, rgb(0x6E6E6E), rgb(0x404040))
	}
}

func drawBackYard(p painter, who bool) {
	p.gradRect(0, 0, 1, 0.42, rgb(0x9CC9EA), rgb(0xE3F0F8))
	p.tree(0.12, 0.16, 0.16, rgb(0x6FAF53), rgb(0x3D7A33))
	p.bush(0.2, 1.05, 0.36, 0.06, rgb(0x5C8A4E), rgb(0x3F6B3A))
	p.gradRect(0, 0.40, 1, 1, rgb(0x8CBF62), rgb(0x55913A))
	patio := p.polyOp(0.18, 0.55, 0.82, 0.55, 1.05, 1, -0.05, 1)
	p.grad(patio, 0.55, 1, rgb(0xD8D2C6), rgb(0xB5AE9F))
	for _, y := range []float32{0.62, 0.71, 0.83} {
		k := (y - 0.55) / 0.45
		p.line(shade(inkBlack, 0x1C), 0.002, 0.18-k*0.23, y, 0.82+k*0.23, y)
	}
	for _, x := range []float32{0.1, 0.3, 0.5, 0.7, 0.9} {
		p.line(shade(inkBlack, 0x1C), 0.002, 0.5+(x-0.5)*0.64, 0.55, x+(x-0.5)*0.1, 1)
	}
	// Table, chairs, umbrella.
	p.shadow(0.50, 0.80, 0.22, 0.05)
	p.rrect(rgb(0xEDEDED), 0.30, 0.66, 0.37, 0.80, 0.01)
	p.rrect(rgb(0xEDEDED), 0.63, 0.66, 0.70, 0.80, 0.01)
	p.line(rgb(0x6B6B6B), 0.008, 0.44, 0.73, 0.43, 0.81)
	p.line(rgb(0x6B6B6B), 0.008, 0.56, 0.73, 0.57, 0.81)
	p.oval(rgb(0xF4F4F4), 0.50, 0.71, 0.11, 0.03)
	p.line(rgb(0x5A5A5A), 0.008, 0.50, 0.70, 0.50, 0.30)
	p.poly(rgb(0xD9534F), 0.30, 0.38, 0.50, 0.24, 0.70, 0.38)
	p.poly(rgb(0xF4F1EA), 0.40, 0.38, 0.50, 0.24, 0.47, 0.38)
	p.poly(rgb(0xF4F1EA), 0.53, 0.38, 0.50, 0.24, 0.60, 0.38)
	if who {
		p.person(0.80, 0.90, 0.5, rgb(0x2A9D8F), rgb(0x34495E))
	}
}

var sceneDrawers = map[scene]func(painter, bool){
	sceneFrontDoor: drawFrontDoor, sceneDriveway: drawDriveway, sceneGarden: drawGarden,
	sceneLivingRoom: drawLivingRoom, sceneGarage: drawGarage, sceneBackYard: drawBackYard,
}

// renderScene draws a scene at w×h. With person, someone is in it; with
// night, it looks like a camera's infrared picture. Skips without a GPU.
func renderScene(t *testing.T, s scene, w, h int, person, night bool) *image.RGBA {
	t.Helper()
	win, err := headless.NewWindow(w, h)
	if err != nil {
		t.Skipf("no headless GPU: %v", err)
	}
	defer win.Release()
	var ops op.Ops
	sceneDrawers[s](painter{ops: &ops, w: float32(w), h: float32(h)}, person)
	if err := win.Frame(&ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if err := win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	lens(img, night)
	return img
}

// lens turns a night picture into a camera's infrared grey, brightest where
// its lamps point. By day it leaves the picture alone: flat colours keep the
// PNG screenshots small.
func lens(img *image.RGBA, night bool) {
	if !night {
		return
	}
	b := img.Bounds()
	cx, cy := float64(b.Dx())/2, float64(b.Dy())/2
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			dx, dy := (float64(x)-cx)/cx, (float64(y)-cy)/cy
			r2 := (dx*dx + dy*dy) / 2
			i := img.PixOffset(x, y)
			px := img.Pix[i : i+3 : i+3]
			// The lamps light what is near and low; the sky stays dark.
			l := 0.30*float64(px[0]) + 0.59*float64(px[1]) + 0.11*float64(px[2])
			near := 0.25 + 0.75*float64(y-b.Min.Y)/float64(b.Dy())
			l = l*(1.15-0.85*r2)*near + 8
			v := uint8(math.Min(255, math.Max(0, l)))
			px[0], px[1], px[2] = v, v, v
		}
	}
}
