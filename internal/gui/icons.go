package gui

import (
	"image"
	"image/color"
	"math"
	"sync"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

// The app's own line icons (spec "Stage 7b: Icons"), in the manner of SF
// Symbols: drawn on a 24-unit grid with a 1.7-unit stroke and round ends
// (Gio strokes have round caps and joins), some with a filled variant for
// selected states.

const iconStroke = 1.7 // units of the 24-unit grid

type cmdKind uint8

const (
	cMove cmdKind = iota
	cLine
	cCube
	cClose
)

type pathCmd struct {
	k cmdKind
	p [3]f32.Point
}

type subpath struct {
	cmds []pathCmd
	fill bool
}

// pen records an icon's subpaths in grid units, and where they reach.
type pen struct {
	subs []subpath
	min  f32.Point
	max  f32.Point
	any  bool
}

func (p *pen) begin(fill bool) { p.subs = append(p.subs, subpath{fill: fill}) }

func (p *pen) add(c pathCmd) {
	s := &p.subs[len(p.subs)-1]
	s.cmds = append(s.cmds, c)
}

// reach records a point the drawing touches (a stroke reaches half its
// width further).
func (p *pen) reach(pt f32.Point) {
	pad := float32(0)
	if !p.subs[len(p.subs)-1].fill {
		pad = iconStroke / 2
	}
	lo, hi := pt.Sub(f32.Pt(pad, pad)), pt.Add(f32.Pt(pad, pad))
	if !p.any {
		p.min, p.max, p.any = lo, hi, true
		return
	}
	p.min = f32.Pt(min(p.min.X, lo.X), min(p.min.Y, lo.Y))
	p.max = f32.Pt(max(p.max.X, hi.X), max(p.max.Y, hi.Y))
}

func (p *pen) last() f32.Point {
	s := p.subs[len(p.subs)-1]
	for i := len(s.cmds) - 1; i >= 0; i-- {
		switch s.cmds[i].k {
		case cMove, cLine:
			return s.cmds[i].p[0]
		case cCube:
			return s.cmds[i].p[2]
		}
	}
	return f32.Point{}
}

func (p *pen) move(x, y float32) {
	pt := f32.Pt(x, y)
	p.add(pathCmd{k: cMove, p: [3]f32.Point{pt}})
	p.reach(pt)
}

func (p *pen) lineTo(x, y float32) {
	pt := f32.Pt(x, y)
	p.add(pathCmd{k: cLine, p: [3]f32.Point{pt}})
	p.reach(pt)
}

func (p *pen) cube(c1x, c1y, c2x, c2y, x, y float32) {
	p0 := p.last()
	c1, c2, p3 := f32.Pt(c1x, c1y), f32.Pt(c2x, c2y), f32.Pt(x, y)
	p.add(pathCmd{k: cCube, p: [3]f32.Point{c1, c2, p3}})
	for _, t := range []float32{0.25, 0.5, 0.75, 1} {
		mt := 1 - t
		pt := p0.Mul(mt * mt * mt).Add(c1.Mul(3 * mt * mt * t)).Add(c2.Mul(3 * mt * t * t)).Add(p3.Mul(t * t * t))
		p.reach(pt)
	}
}

func (p *pen) close() { p.add(pathCmd{k: cClose}) }

// line is one stroked segment.
func (p *pen) line(x1, y1, x2, y2 float32) {
	p.begin(false)
	p.move(x1, y1)
	p.lineTo(x2, y2)
}

func (p *pen) points(fill, closed bool, pts []float32) {
	p.begin(fill)
	p.move(pts[0], pts[1])
	for i := 2; i+1 < len(pts); i += 2 {
		p.lineTo(pts[i], pts[i+1])
	}
	if closed || fill {
		p.close()
	}
}

// poly is a stroked polyline; cpoly a closed one; fpoly a filled polygon.
func (p *pen) poly(pts ...float32)  { p.points(false, false, pts) }
func (p *pen) cpoly(pts ...float32) { p.points(false, true, pts) }
func (p *pen) fpoly(pts ...float32) { p.points(true, true, pts) }

const kappa = 0.5523 // cubic approximation of a quarter circle

func (p *pen) roundRect(fill bool, x, y, w, h, r float32) {
	r = min(r, w/2, h/2)
	k := r * (1 - kappa)
	p.begin(fill)
	p.move(x+r, y)
	p.lineTo(x+w-r, y)
	p.cube(x+w-k, y, x+w, y+k, x+w, y+r)
	p.lineTo(x+w, y+h-r)
	p.cube(x+w, y+h-k, x+w-k, y+h, x+w-r, y+h)
	p.lineTo(x+r, y+h)
	p.cube(x+k, y+h, x, y+h-k, x, y+h-r)
	p.lineTo(x, y+r)
	p.cube(x, y+k, x+k, y, x+r, y)
	p.close()
}

func (p *pen) rrect(x, y, w, h, r float32)  { p.roundRect(false, x, y, w, h, r) }
func (p *pen) frrect(x, y, w, h, r float32) { p.roundRect(true, x, y, w, h, r) }

// ring is a circle clockwise; reversed, a filled one cuts a hole in a
// filled shape under the non-zero rule.
func (p *pen) ring(fill, reverse bool, cx, cy, r float32) {
	k := r * kappa
	p.begin(fill)
	if !reverse {
		p.move(cx+r, cy)
		p.cube(cx+r, cy+k, cx+k, cy+r, cx, cy+r)
		p.cube(cx-k, cy+r, cx-r, cy+k, cx-r, cy)
		p.cube(cx-r, cy-k, cx-k, cy-r, cx, cy-r)
		p.cube(cx+k, cy-r, cx+r, cy-k, cx+r, cy)
	} else {
		p.move(cx+r, cy)
		p.cube(cx+r, cy-k, cx+k, cy-r, cx, cy-r)
		p.cube(cx-k, cy-r, cx-r, cy-k, cx-r, cy)
		p.cube(cx-r, cy+k, cx-k, cy+r, cx, cy+r)
		p.cube(cx+k, cy+r, cx+r, cy+k, cx+r, cy)
	}
	p.close()
}

func (p *pen) circle(cx, cy, r float32) { p.ring(false, false, cx, cy, r) }
func (p *pen) dot(cx, cy, r float32)    { p.ring(true, false, cx, cy, r) }
func (p *pen) hole(cx, cy, r float32)   { p.ring(true, true, cx, cy, r) }

// arc strokes part of a circle from a0 to a1 degrees, clockwise on screen
// (0° points right, 90° down).
func (p *pen) arc(cx, cy, r, a0, a1 float32) {
	p.begin(false)
	t0 := float64(a0) * math.Pi / 180
	p.move(cx+r*float32(math.Cos(t0)), cy+r*float32(math.Sin(t0)))
	p.arcTo(cx, cy, r, a0, a1)
}

// arcTo continues the current subpath along a circle.
func (p *pen) arcTo(cx, cy, r, a0, a1 float32) {
	n := int(math.Ceil(math.Abs(float64(a1-a0)) / 90))
	step := (a1 - a0) / float32(n)
	for i := 0; i < n; i++ {
		t1 := float64(a0+step*float32(i)) * math.Pi / 180
		t2 := float64(a0+step*float32(i+1)) * math.Pi / 180
		k := float32(4.0/3*math.Tan((t2-t1)/4)) * r
		x1, y1 := cx+r*float32(math.Cos(t1)), cy+r*float32(math.Sin(t1))
		x2, y2 := cx+r*float32(math.Cos(t2)), cy+r*float32(math.Sin(t2))
		p.cube(x1-k*float32(math.Sin(t1)), y1+k*float32(math.Cos(t1)),
			x2+k*float32(math.Sin(t2)), y2-k*float32(math.Cos(t2)), x2, y2)
	}
}

// head strokes an arrowhead at (x, y) pointing along (dx, dy).
func (p *pen) head(x, y, dx, dy, l float32) {
	n := float32(math.Hypot(float64(dx), float64(dy)))
	dx, dy = dx/n, dy/n
	p.poly(x-l*dx+l*dy, y-l*dy-l*dx, x, y, x-l*dx-l*dy, y-l*dy+l*dx)
}

// Icon is one glyph with an optional filled variant.
type Icon struct {
	Name       string
	draw, fill func(p *pen)
	once       [2]sync.Once
	pens       [2]*pen
}

func newIcon(name string, draw, fill func(p *pen)) *Icon {
	return &Icon{Name: name, draw: draw, fill: fill}
}

// pen is the recorded drawing of one variant (made once).
func (ic *Icon) pen(filled bool) *pen {
	i := 0
	if filled && ic.fill != nil {
		i = 1
	}
	ic.once[i].Do(func() {
		p := new(pen)
		if i == 1 {
			ic.fill(p)
		} else {
			ic.draw(p)
		}
		ic.pens[i] = p
	})
	return ic.pens[i]
}

// Layout draws the line variant, as wide as gtx.Constraints.Min.X (24 dp
// when that is zero), like the Material icons it replaces.
func (ic *Icon) Layout(gtx layout.Context, c color.NRGBA) layout.Dimensions {
	px := gtx.Constraints.Min.X
	if px == 0 {
		px = gtx.Dp(24)
	}
	drawIcon(gtx, ic, px, c, false)
	return layout.Dimensions{Size: image.Pt(px, px)}
}

// icon draws an icon at a size; filled picks the filled variant when the
// icon has one.
func (u *UI) icon(gtx layout.Context, ic *Icon, size unit.Dp, c color.NRGBA, filled bool) layout.Dimensions {
	px := gtx.Dp(size)
	drawIcon(gtx, ic, px, c, filled)
	return layout.Dimensions{Size: image.Pt(px, px)}
}

// iconKey is one recorded icon: an icon at a size, outlined or filled.
type iconKey struct {
	ic     *Icon
	px     int
	filled bool
}

// iconOps holds an icon's recorded clip and paint ops. They live as long
// as the cache, so Gio keeps their built (and stroked) paths between
// frames instead of rebuilding them on the CPU every frame.
type iconOps struct {
	ops  op.Ops
	call op.CallOp
}

var (
	iconCacheMu sync.Mutex
	iconCache   = map[iconKey]*iconOps{}
)

// drawIcon draws an icon px pixels square in colour c: the paths are
// recorded once per (icon, size, variant) and replayed under c.
func drawIcon(gtx layout.Context, ic *Icon, px int, c color.NRGBA, filled bool) {
	if ic == nil || px <= 0 {
		return
	}
	k := iconKey{ic, px, filled}
	iconCacheMu.Lock()
	e := iconCache[k]
	if e == nil {
		e = recordIcon(ic, px, filled)
		iconCache[k] = e
	}
	iconCacheMu.Unlock()
	paint.ColorOp{Color: c}.Add(gtx.Ops)
	e.call.Add(gtx.Ops)
}

// recordIcon records an icon's strokes and fills (paints with the current
// colour, set by the caller before replaying).
func recordIcon(ic *Icon, px int, filled bool) *iconOps {
	e := &iconOps{}
	pn := ic.pen(filled)
	s := float32(px) / 24
	m := op.Record(&e.ops)
	for _, fill := range []bool{false, true} {
		var path clip.Path
		path.Begin(&e.ops)
		n := 0
		for _, sp := range pn.subs {
			if sp.fill != fill {
				continue
			}
			for _, cm := range sp.cmds {
				switch cm.k {
				case cMove:
					path.MoveTo(cm.p[0].Mul(s))
				case cLine:
					path.LineTo(cm.p[0].Mul(s))
				case cCube:
					path.CubeTo(cm.p[0].Mul(s), cm.p[1].Mul(s), cm.p[2].Mul(s))
				case cClose:
					path.Close()
				}
				n++
			}
		}
		spec := path.End()
		if n == 0 {
			continue
		}
		var area clip.Stack
		if fill {
			area = clip.Outline{Path: spec}.Op().Push(&e.ops)
		} else {
			area = clip.Stroke{Path: spec, Width: max(1, iconStroke*s)}.Op().Push(&e.ops)
		}
		paint.PaintOp{}.Add(&e.ops)
		area.Pop()
	}
	e.call = m.Stop()
	return e
}

func gearOutline(p *pen, fill bool) {
	const teeth = 8
	ro, ri := float32(9.6), float32(7.2)
	p.begin(fill)
	for i := 0; i < teeth; i++ {
		base := float64(i) * 2 * math.Pi / teeth
		for j, a := range []float64{-0.21, -0.12, 0.12, 0.21} {
			r := ri
			if j == 1 || j == 2 {
				r = ro
			}
			x, y := 12+r*float32(math.Cos(base+a)), 12+r*float32(math.Sin(base+a))
			if i == 0 && j == 0 {
				p.move(x, y)
			} else {
				p.lineTo(x, y)
			}
		}
		// along the root between teeth
		next := base + 2*math.Pi/teeth
		p.lineTo(12+ri*float32(math.Cos(next-0.21)), 12+ri*float32(math.Sin(next-0.21)))
	}
	p.close()
}

func speaker(p *pen, fill bool) {
	p.points(fill, true, []float32{3.5, 9.3, 7.3, 9.3, 12, 5.2, 12, 18.8, 7.3, 14.7, 3.5, 14.7})
}

func eye(p *pen) {
	p.begin(false)
	p.move(2.6, 12)
	p.cube(5, 7.4, 8.6, 5.6, 12, 5.6)
	p.cube(15.4, 5.6, 19, 7.4, 21.4, 12)
	p.cube(19, 16.6, 15.4, 18.4, 12, 18.4)
	p.cube(8.6, 18.4, 5, 16.6, 2.6, 12)
	p.close()
	p.circle(12, 12, 3.1)
}

func bellBody(p *pen, fill bool) {
	p.begin(fill)
	p.move(5.2, 17)
	p.lineTo(6.6, 15)
	p.lineTo(6.6, 10.8)
	p.cube(6.6, 7.4, 9, 5, 12, 5)
	p.cube(15, 5, 17.4, 7.4, 17.4, 10.8)
	p.lineTo(17.4, 15)
	p.lineTo(18.8, 17)
	p.close()
}

func personShape(p *pen, fill bool) {
	if fill {
		p.dot(12, 7.8, 4)
	} else {
		p.circle(12, 7.8, 3.6)
	}
	p.begin(fill)
	p.move(4.6, 20.4)
	p.cube(5.2, 15.8, 8.2, 13.6, 12, 13.6)
	p.cube(15.8, 13.6, 18.8, 15.8, 19.4, 20.4)
	if fill {
		p.close()
	}
}

var (
	icCamera = newIcon("video", func(p *pen) {
		p.rrect(2.6, 6.4, 13.2, 11.2, 2.8)
		p.cpoly(15.8, 10.4, 21.2, 7.4, 21.2, 16.6, 15.8, 13.6)
	}, func(p *pen) {
		p.frrect(2.2, 6, 14, 12, 3)
		p.fpoly(15.6, 10.2, 21.6, 6.8, 21.6, 17.2, 15.6, 13.8)
	})
	icAdd = newIcon("plus", func(p *pen) {
		p.line(12, 5, 12, 19)
		p.line(5, 12, 19, 12)
	}, func(p *pen) {
		p.line(12, 4.4, 12, 19.6)
		p.line(4.4, 12, 19.6, 12)
	})
	icCopy = newIcon("doc.on.doc", func(p *pen) {
		p.rrect(8.4, 8.4, 11.6, 11.6, 2.4)
		p.poly(5.6, 15.2, 4, 15.2, 4, 4, 15.2, 4, 15.2, 5.6)
	}, func(p *pen) {
		p.frrect(8, 8, 12.4, 12.4, 2.6)
		p.poly(5.6, 15.2, 4, 15.2, 4, 4, 15.2, 4, 15.2, 5.6)
	})
	icGrid1 = newIcon("square", func(p *pen) {
		p.rrect(4, 4, 16, 16, 3)
	}, func(p *pen) {
		p.frrect(3.4, 3.4, 17.2, 17.2, 3.4)
	})
	icGrid9 = newIcon("square.grid.3x3", func(p *pen) {
		for _, x := range []float32{3.2, 9.6, 16} {
			for _, y := range []float32{3.2, 9.6, 16} {
				p.rrect(x, y, 4.8, 4.8, 1.2)
			}
		}
	}, func(p *pen) {
		for _, x := range []float32{2.8, 9.3, 15.8} {
			for _, y := range []float32{2.8, 9.3, 15.8} {
				p.frrect(x, y, 5.4, 5.4, 1.4)
			}
		}
	})
	icGrid = newIcon("square.grid.2x2", func(p *pen) {
		p.rrect(3.4, 3.4, 7.4, 7.4, 2)
		p.rrect(13.2, 3.4, 7.4, 7.4, 2)
		p.rrect(3.4, 13.2, 7.4, 7.4, 2)
		p.rrect(13.2, 13.2, 7.4, 7.4, 2)
	}, func(p *pen) {
		p.frrect(2.6, 2.6, 8.8, 8.8, 2.4)
		p.frrect(12.6, 2.6, 8.8, 8.8, 2.4)
		p.frrect(2.6, 12.6, 8.8, 8.8, 2.4)
		p.frrect(12.6, 12.6, 8.8, 8.8, 2.4)
	})
	icList = newIcon("rectangle.grid.1x2", func(p *pen) {
		p.rrect(3.4, 3.8, 17.2, 7, 2.2)
		p.rrect(3.4, 13.2, 17.2, 7, 2.2)
	}, func(p *pen) {
		p.frrect(2.6, 3, 18.8, 8.4, 2.6)
		p.frrect(2.6, 12.6, 18.8, 8.4, 2.6)
	})
	icBack    = newIcon("chevron.backward", func(p *pen) { p.poly(15, 4.8, 7.8, 12, 15, 19.2) }, nil)
	icSidebar = newIcon("sidebar.left", func(p *pen) {
		p.rrect(2.6, 4.4, 18.8, 15.2, 3.2)
		p.line(9.2, 4.4, 9.2, 19.6)
		p.line(5, 8.2, 6.6, 8.2)
		p.line(5, 11.2, 6.6, 11.2)
	}, nil)
	icInspector = newIcon("sidebar.right", func(p *pen) {
		p.rrect(2.6, 4.4, 18.8, 15.2, 3.2)
		p.line(14.8, 4.4, 14.8, 19.6)
		p.line(17.4, 8.2, 19, 8.2)
		p.line(17.4, 11.2, 19, 11.2)
	}, nil)
	icExpand = newIcon("arrow.up.right.square", func(p *pen) {
		p.poly(10.6, 4.4, 6.6, 4.4, 4.4, 6.6, 4.4, 17.4, 6.6, 19.6, 17.4, 19.6, 19.6, 17.4, 19.6, 13.4)
		p.line(11.8, 12.2, 19.4, 4.6)
		p.poly(13.8, 4.6, 19.4, 4.6, 19.4, 10.2)
	}, nil)
	icFullscreen = newIcon("arrow.up.left.and.arrow.down.right", func(p *pen) {
		p.line(14, 10, 19.6, 4.4)
		p.poly(14.4, 4.4, 19.6, 4.4, 19.6, 9.6)
		p.line(10, 14, 4.4, 19.6)
		p.poly(4.4, 14.4, 4.4, 19.6, 9.6, 19.6)
	}, nil)
	icFullscreenExit = newIcon("arrow.down.right.and.arrow.up.left", func(p *pen) {
		p.line(19.6, 4.4, 14, 10)
		p.poly(14, 4.8, 14, 10, 19.2, 10)
		p.line(4.4, 19.6, 10, 14)
		p.poly(4.8, 14, 10, 14, 10, 19.2)
	}, nil)
	icSwap = newIcon("arrow.left.arrow.right", func(p *pen) {
		p.line(4.4, 8.4, 19.4, 8.4)
		p.poly(15.8, 4.8, 19.4, 8.4, 15.8, 12)
		p.line(19.6, 15.6, 4.6, 15.6)
		p.poly(8.2, 12, 4.6, 15.6, 8.2, 19.2)
	}, nil)
	icChevronLeft  = newIcon("chevron.left", func(p *pen) { p.poly(14.6, 5.4, 8, 12, 14.6, 18.6) }, nil)
	icChevronRight = newIcon("chevron.right", func(p *pen) { p.poly(9.4, 5.4, 16, 12, 9.4, 18.6) }, nil)
	icChevronUp    = newIcon("chevron.up", func(p *pen) { p.poly(5.4, 14.8, 12, 8.2, 18.6, 14.8) }, nil)
	icChevronDown  = newIcon("chevron.down", func(p *pen) { p.poly(5.4, 9.2, 12, 15.8, 18.6, 9.2) }, nil)
	icDropDown     = newIcon("chevron.up.chevron.down", func(p *pen) {
		p.poly(8, 9.6, 12, 5.6, 16, 9.6)
		p.poly(8, 14.4, 12, 18.4, 16, 14.4)
	}, nil)
	icClose = newIcon("xmark", func(p *pen) {
		p.line(6, 6, 18, 18)
		p.line(18, 6, 6, 18)
	}, nil)
	icCheck   = newIcon("checkmark", func(p *pen) { p.poly(4.6, 12.6, 9.6, 17.4, 19.4, 6.6) }, nil)
	icRefresh = newIcon("arrow.clockwise", func(p *pen) {
		p.arc(12, 12.6, 7.4, -40, 250)
		e := polar(12, 12.6, 7.4, 250)
		p.head(e.X, e.Y, 0.94, -0.34, 3)
	}, nil)
	icRestart = newIcon("arrow.counterclockwise", func(p *pen) {
		p.arc(12, 12.6, 7.4, -70, 220)
		e := polar(12, 12.6, 7.4, -70)
		p.head(e.X, e.Y, -0.94, -0.34, 3)
	}, nil)
	icReplay = newIcon("gobackward", func(p *pen) {
		p.arc(12, 12.6, 7.4, -70, 220)
		e := polar(12, 12.6, 7.4, -70)
		p.head(e.X, e.Y, -0.94, -0.34, 3)
		p.fpoly(10.4, 9.8, 15, 12.6, 10.4, 15.4)
	}, nil)
	icSearch = newIcon("magnifyingglass", func(p *pen) {
		p.circle(10.4, 10.4, 6.2)
		p.line(15, 15, 20, 20)
	}, nil)
	icMore = newIcon("ellipsis", func(p *pen) {
		p.dot(5.6, 12, 1.7)
		p.dot(12, 12, 1.7)
		p.dot(18.4, 12, 1.7)
	}, nil)
	icSnapshot = newIcon("camera", func(p *pen) {
		p.begin(false)
		p.move(5.4, 7)
		p.lineTo(8, 7)
		p.lineTo(9.6, 4.8)
		p.lineTo(14.4, 4.8)
		p.lineTo(16, 7)
		p.lineTo(18.6, 7)
		p.cube(20.2, 7, 21.4, 8.2, 21.4, 9.8)
		p.lineTo(21.4, 17)
		p.cube(21.4, 18.6, 20.2, 19.8, 18.6, 19.8)
		p.lineTo(5.4, 19.8)
		p.cube(3.8, 19.8, 2.6, 18.6, 2.6, 17)
		p.lineTo(2.6, 9.8)
		p.cube(2.6, 8.2, 3.8, 7, 5.4, 7)
		p.close()
		p.circle(12, 13.2, 3.6)
	}, func(p *pen) {
		p.begin(true)
		p.move(5.4, 6.6)
		p.lineTo(7.8, 6.6)
		p.lineTo(9.4, 4.2)
		p.lineTo(14.6, 4.2)
		p.lineTo(16.2, 6.6)
		p.lineTo(18.6, 6.6)
		p.cube(20.4, 6.6, 21.8, 8, 21.8, 9.8)
		p.lineTo(21.8, 17.2)
		p.cube(21.8, 19, 20.4, 20.4, 18.6, 20.4)
		p.lineTo(5.4, 20.4)
		p.cube(3.6, 20.4, 2.2, 19, 2.2, 17.2)
		p.lineTo(2.2, 9.8)
		p.cube(2.2, 8, 3.6, 6.6, 5.4, 6.6)
		p.close()
		p.hole(12, 13.4, 3.4)
	})
	icAccount = newIcon("person.crop.circle", func(p *pen) {
		p.circle(12, 12, 9.4)
		p.circle(12, 9.6, 3.2)
		p.begin(false)
		p.move(6.4, 18.4)
		p.cube(7.6, 15.8, 9.6, 14.6, 12, 14.6)
		p.cube(14.4, 14.6, 16.4, 15.8, 17.6, 18.4)
	}, nil)
	icLogout = newIcon("rectangle.portrait.and.arrow.right", func(p *pen) {
		p.poly(13, 4.4, 7, 4.4, 4.8, 6.6, 4.8, 17.4, 7, 19.6, 13, 19.6)
		p.line(10.4, 12, 20, 12)
		p.poly(16.4, 8.4, 20, 12, 16.4, 15.6)
	}, nil)
	icSettings = newIcon("gearshape", func(p *pen) {
		gearOutline(p, false)
		p.circle(12, 12, 3)
	}, func(p *pen) {
		gearOutline(p, true)
		p.hole(12, 12, 3)
	})
	icKeyboard = newIcon("keyboard", func(p *pen) {
		p.rrect(2.6, 6, 18.8, 12, 2.6)
		for _, x := range []float32{6.2, 9.1, 12, 14.9, 17.8} {
			p.dot(x, 9.6, 0.95)
		}
		p.line(8.2, 14.4, 15.8, 14.4)
	}, nil)
	icHelp = newIcon("questionmark.circle", func(p *pen) {
		p.circle(12, 12, 9.4)
		p.begin(false)
		p.move(9.4, 9.6)
		p.cube(9.4, 8, 10.6, 7, 12, 7)
		p.cube(13.5, 7, 14.6, 8, 14.6, 9.4)
		p.cube(14.6, 11.4, 12, 11.6, 12, 13.6)
		p.dot(12, 16.8, 1.05)
	}, nil)
	icInfo = newIcon("info.circle", func(p *pen) {
		p.circle(12, 12, 9.4)
		p.line(12, 11, 12, 16.6)
		p.dot(12, 7.8, 1.1)
	}, nil)
	icTune = newIcon("slider.horizontal.3", func(p *pen) {
		p.line(3.6, 6.6, 20.4, 6.6)
		p.line(3.6, 12, 20.4, 12)
		p.line(3.6, 17.4, 20.4, 17.4)
		p.dot(14.4, 6.6, 2.4)
		p.dot(8.4, 12, 2.4)
		p.dot(16.2, 17.4, 2.4)
	}, nil)
	icPlay = newIcon("play.fill", func(p *pen) {
		p.fpoly(8, 5.6, 18.8, 12, 8, 18.4)
		p.cpoly(8, 5.6, 18.8, 12, 8, 18.4)
	}, nil)
	icPause = newIcon("pause.fill", func(p *pen) {
		p.frrect(6.4, 5.2, 4, 13.6, 1.3)
		p.frrect(13.6, 5.2, 4, 13.6, 1.3)
	}, nil)
	icStop      = newIcon("stop.fill", func(p *pen) { p.frrect(6, 6, 12, 12, 2.6) }, nil)
	icVolumeUp  = newIcon("speaker.wave.2", func(p *pen) { speaker(p, false); p.arc(12, 12, 4.2, -42, 42); p.arc(12, 12, 7.8, -46, 46) }, func(p *pen) { speaker(p, true); p.arc(12, 12, 4.2, -42, 42); p.arc(12, 12, 7.8, -46, 46) })
	icVolumeOff = newIcon("speaker.slash", func(p *pen) {
		speaker(p, false)
		p.line(15.4, 9.4, 20.6, 14.6)
		p.line(20.6, 9.4, 15.4, 14.6)
	}, nil)
	icBell = newIcon("bell", func(p *pen) {
		bellBody(p, false)
		p.line(12, 3.4, 12, 5)
		p.begin(false)
		p.move(10, 19.2)
		p.cube(10.4, 20.4, 13.6, 20.4, 14, 19.2)
	}, func(p *pen) {
		bellBody(p, true)
		p.line(12, 3.4, 12, 5)
		p.begin(true)
		p.move(9.6, 18.4)
		p.cube(10, 20.8, 14, 20.8, 14.4, 18.4)
		p.close()
	})
	icPerson = newIcon("person", func(p *pen) { personShape(p, false) }, func(p *pen) { personShape(p, true) })
	icMotion = newIcon("figure.walk", func(p *pen) {
		p.dot(13.6, 4.6, 2)
		p.poly(8.4, 11, 11.2, 8.4, 13.4, 8.6, 16.4, 11.6)
		p.line(12.6, 8.6, 10.8, 13.8)
		p.poly(10.8, 13.8, 14.4, 16.6, 13.8, 20.6)
		p.poly(10.8, 13.8, 9, 17.4, 6, 19.8)
	}, nil)
	icLive = newIcon("play.rectangle", func(p *pen) {
		p.rrect(2.6, 5, 18.8, 14, 3.2)
		p.fpoly(10, 9, 15.4, 12, 10, 15)
	}, func(p *pen) {
		p.frrect(2.2, 4.6, 19.6, 14.8, 3.4)
		p.fpoly(10, 9, 10, 15, 15.4, 12) // opposite winding: a hole
	})
	icOffline = newIcon("wifi.slash", func(p *pen) {
		p.arc(12, 17.8, 4.6, 222, 318)
		p.arc(12, 17.8, 9.2, 220, 320)
		p.dot(12, 17.8, 1.5)
		p.line(5, 4.6, 19, 20)
	}, nil)
	icOnline  = newIcon("circle.fill", func(p *pen) { p.dot(12, 12, 5) }, nil)
	icWarning = newIcon("exclamationmark.triangle", func(p *pen) {
		p.begin(false)
		p.move(10.3, 5)
		p.cube(11.1, 3.7, 12.9, 3.7, 13.7, 5)
		p.lineTo(20.8, 17.4)
		p.cube(21.6, 18.8, 20.7, 20.2, 19.2, 20.2)
		p.lineTo(4.8, 20.2)
		p.cube(3.3, 20.2, 2.4, 18.8, 3.2, 17.4)
		p.close()
		p.line(12, 9.6, 12, 13.8)
		p.dot(12, 16.8, 1.05)
	}, nil)
	icSchedule = newIcon("clock", func(p *pen) {
		p.circle(12, 12, 9.2)
		p.poly(12, 6.8, 12, 12, 15.6, 14.2)
	}, nil)
	icShow = newIcon("eye", eye, nil)
	icHide = newIcon("eye.slash", func(p *pen) { eye(p); p.line(4.4, 4.4, 19.6, 19.6) }, nil)
	icPTZ  = newIcon("arrow.up.and.down.and.arrow.left.and.right", func(p *pen) {
		p.line(12, 3.6, 12, 20.4)
		p.line(3.6, 12, 20.4, 12)
		p.poly(9.4, 6.2, 12, 3.6, 14.6, 6.2)
		p.poly(9.4, 17.8, 12, 20.4, 14.6, 17.8)
		p.poly(6.2, 9.4, 3.6, 12, 6.2, 14.6)
		p.poly(17.8, 9.4, 20.4, 12, 17.8, 14.6)
	}, nil)
	icLED = newIcon("lightbulb", func(p *pen) {
		p.begin(false)
		p.move(9.2, 15.8)
		p.cube(7.2, 14.4, 6, 12.4, 6, 10)
		p.cube(6, 6.7, 8.7, 4, 12, 4)
		p.cube(15.3, 4, 18, 6.7, 18, 10)
		p.cube(18, 12.4, 16.8, 14.4, 14.8, 15.8)
		p.close()
		p.line(9.4, 18.2, 14.6, 18.2)
		p.line(10.4, 20.6, 13.6, 20.6)
	}, nil)
	icNight = newIcon("moon", func(p *pen) {
		p.begin(false)
		p.move(15, 4.4)
		p.cube(9.6, 4.4, 5, 8.4, 5, 12.8)
		p.cube(5, 17, 8.6, 20, 12.8, 20)
		p.cube(15.8, 20, 18.4, 18.6, 19.8, 16.2)
		p.cube(14.4, 16.8, 10.6, 12.4, 11.8, 7.8)
		p.cube(12.2, 6.4, 13.4, 5.2, 15, 4.4)
		p.close()
	}, nil)
	icAppearance = newIcon("circle.lefthalf.filled", func(p *pen) {
		p.circle(12, 12, 9.2)
		p.begin(true)
		p.move(12, 2.8)
		p.cube(6.9, 2.8, 2.8, 6.9, 2.8, 12)
		p.cube(2.8, 17.1, 6.9, 21.2, 12, 21.2)
		p.close()
	}, nil)
	icPalette = newIcon("paintpalette", func(p *pen) {
		p.begin(false)
		p.move(12, 3)
		p.cube(7, 3, 3, 7, 3, 12)
		p.cube(3, 17, 7, 21, 12, 21)
		p.cube(13.6, 21, 14.2, 19.8, 13.6, 18.6)
		p.cube(13, 17.4, 13.8, 16, 15.4, 16)
		p.lineTo(17, 16)
		p.cube(19.2, 16, 21, 14.2, 21, 12)
		p.cube(21, 7, 17, 3, 12, 3)
		p.close()
		p.dot(7.8, 10.4, 1.35)
		p.dot(11, 7.2, 1.35)
		p.dot(15.6, 7.8, 1.35)
		p.dot(7.8, 14.6, 1.35)
	}, nil)
	icTextSize = newIcon("textformat.size", func(p *pen) {
		p.poly(10.4, 19.4, 15.6, 4.6, 20.8, 19.4)
		p.line(12.4, 14.4, 18.8, 14.4)
		p.poly(3.2, 19.4, 6.2, 11.4, 9.2, 19.4)
		p.line(4.4, 16.4, 8, 16.4)
	}, nil)
	icStatus = newIcon("dot.radiowaves", func(p *pen) {
		p.dot(12, 12, 2.4)
		p.arc(12, 12, 6, -40, 40)
		p.arc(12, 12, 6, 140, 220)
	}, nil)
)

// allIcons lists every icon (tests and the contact sheet).
var allIcons = []*Icon{
	icCamera, icGrid, icGrid1, icGrid9, icAdd, icCopy, icList, icBack, icSidebar, icInspector, icExpand, icFullscreen, icFullscreenExit,
	icSwap, icChevronLeft, icChevronRight, icChevronUp, icChevronDown, icDropDown, icClose, icCheck,
	icRefresh, icRestart, icReplay, icSearch, icMore, icSnapshot, icAccount, icLogout, icSettings,
	icKeyboard, icHelp, icInfo, icTune, icPlay, icPause, icStop, icVolumeUp, icVolumeOff, icBell,
	icPerson, icMotion, icLive, icOffline, icOnline, icWarning, icSchedule, icShow, icHide, icPTZ,
	icLED, icNight, icAppearance, icPalette, icTextSize, icStatus,
}

func polar(cx, cy, r, deg float32) f32.Point {
	t := float64(deg) * math.Pi / 180
	return f32.Pt(cx+r*float32(math.Cos(t)), cy+r*float32(math.Sin(t)))
}
