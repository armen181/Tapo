package gui

import (
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

// Materials (spec "Stage 7b: Materials"): soft shadows, app glass, glass
// over video (the live picture blurred behind the control), the activity
// indicator and the loading shimmer.

// shadowSpec is one elevation: offset down, blur radius and darkness.
type shadowSpec struct {
	Y, Blur unit.Dp
	Alpha   float32
}

func (u *UI) shadowSm() shadowSpec {
	return shadowSpec{1, 3, pick[float32](curPalette.Dark, 0.18, 0.08)}
}
func (u *UI) shadowMd() shadowSpec {
	return shadowSpec{4, 12, pick[float32](curPalette.Dark, 0.28, 0.12)}
}
func (u *UI) shadowLg() shadowSpec {
	return shadowSpec{12, 32, pick[float32](curPalette.Dark, 0.36, 0.18)}
}

func pick[T any](c bool, a, b T) T {
	if c {
		return a
	}
	return b
}

type shadowKey struct{ r, blur, alpha int }

// shadowTex is a cached shadow cut into nine slices.
type shadowTex struct {
	corner int              // corner slice size (blur + r)
	slices [9]paint.ImageOp // row-major: TL, T, TR, L, C, R, BL, B, BR
}

// shadowImage is a black rounded square of radius r (2r+1 across) blurred
// by blur, with the given peak alpha: the source of a 9-slice shadow.
func shadowImage(r, blur int, alpha float32) *image.NRGBA {
	n := 2*blur + 2*r + 1
	mask := make([]float32, n*n)
	c := float32(n-1) / 2
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			// Distance outside a circle of radius r+0.5 (the square of side
			// 2r+1 with radius r is that circle).
			dx, dy := float32(x)-c, float32(y)-c
			d := float32(math.Sqrt(float64(dx*dx+dy*dy))) - (float32(r) + 0.5)
			mask[y*n+x] = min(max(0.5-d, 0), 1)
		}
	}
	// Three box blurs approximate a Gaussian of σ ≈ blur/2.
	rad := max(1, blur/3)
	for i := 0; i < 3; i++ {
		mask = boxBlur(mask, n, n, rad)
	}
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	for i, m := range mask {
		img.Pix[i*4+3] = uint8(math.Round(float64(min(m, 1) * alpha * 255)))
	}
	return img
}

// boxBlur blurs a w×h float plane by a (2r+1) box, horizontally then
// vertically, treating outside as zero.
func boxBlur(p []float32, w, h, r int) []float32 {
	tmp := make([]float32, len(p))
	out := make([]float32, len(p))
	k := float32(2*r + 1)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var s float32
			for i := -r; i <= r; i++ {
				if xx := x + i; xx >= 0 && xx < w {
					s += p[y*w+xx]
				}
			}
			tmp[y*w+x] = s / k
		}
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var s float32
			for i := -r; i <= r; i++ {
				if yy := y + i; yy >= 0 && yy < h {
					s += tmp[yy*w+x]
				}
			}
			out[y*w+x] = s / k
		}
	}
	return out
}

// shadow draws a soft shadow behind a size shape of corner radius r at the
// current origin.
func (u *UI) shadow(gtx layout.Context, size image.Point, r unit.Dp, s shadowSpec) {
	if size.X <= 0 || size.Y <= 0 || s.Alpha <= 0 {
		return
	}
	rp := min(gtx.Dp(r), size.X/2, size.Y/2)
	bp := max(1, gtx.Dp(s.Blur))
	key := shadowKey{rp, bp, int(math.Round(float64(s.Alpha) * 1000))}
	if u.shadows == nil {
		u.shadows = map[shadowKey]*shadowTex{}
	}
	tex, ok := u.shadows[key]
	if !ok {
		img := shadowImage(rp, bp, s.Alpha)
		c := bp + rp
		n := img.Bounds().Dx()
		cuts := [4]int{0, c, c + 1, n}
		tex = &shadowTex{corner: c}
		for row := 0; row < 3; row++ {
			for col := 0; col < 3; col++ {
				sub := img.SubImage(image.Rect(cuts[col], cuts[row], cuts[col+1], cuts[row+1])).(*image.NRGBA)
				cp := image.NewNRGBA(image.Rect(0, 0, sub.Bounds().Dx(), sub.Bounds().Dy()))
				for y := 0; y < cp.Rect.Dy(); y++ {
					copy(cp.Pix[y*cp.Stride:], sub.Pix[y*sub.Stride:y*sub.Stride+cp.Rect.Dx()*4])
				}
				op := paint.NewImageOp(cp)
				op.Filter = paint.FilterLinear
				tex.slices[row*3+col] = op
			}
		}
		u.shadows[key] = tex
	}
	c := tex.corner
	x0, y0 := -bp, -bp+gtx.Dp(s.Y)
	x1, y1 := size.X+bp, size.Y+bp+gtx.Dp(s.Y)
	xs := [4]int{x0, x0 + c, x1 - c, x1}
	ys := [4]int{y0, y0 + c, y1 - c, y1}
	if xs[1] > xs[2] {
		xs[1], xs[2] = (x0+x1)/2, (x0+x1)/2
	}
	if ys[1] > ys[2] {
		ys[1], ys[2] = (y0+y1)/2, (y0+y1)/2
	}
	for row := 0; row < 3; row++ {
		for col := 0; col < 3; col++ {
			dst := image.Rect(xs[col], ys[row], xs[col+1], ys[row+1])
			if dst.Empty() {
				continue
			}
			im := tex.slices[row*3+col]
			sz := im.Size()
			st := clip.Rect(dst).Push(gtx.Ops)
			tr := op.Affine(f32.AffineId().
				Scale(f32.Point{}, f32.Pt(float32(dst.Dx())/float32(sz.X), float32(dst.Dy())/float32(sz.Y))).
				Offset(f32.Pt(float32(dst.Min.X), float32(dst.Min.Y)))).Push(gtx.Ops)
			im.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
			tr.Pop()
			st.Pop()
		}
	}
}

// glass is an app panel: its colour slightly translucent (solid with
// Reduce transparency), a hairline inside the edge and a lit top edge.
func (u *UI) glass(gtx layout.Context, size image.Point, r unit.Dp, base color.NRGBA) {
	a := float32(0.92)
	if u.d.Settings.ReduceTransparency {
		a = 1
	}
	u.glassA(gtx, size, r, base, a)
}

// panel is a solid glass panel for text-heavy surfaces (menus, dialogs,
// tooltips, toasts): without a real blur, letting busy video show through
// would cost readability.
func (u *UI) panel(gtx layout.Context, size image.Point, r unit.Dp) {
	u.glassA(gtx, size, r, colElevated, 1)
}

func (u *UI) glassA(gtx layout.Context, size image.Point, r unit.Dp, base color.NRGBA, alpha float32) {
	rr := gtx.Dp(r)
	rect := image.Rectangle{Max: size}
	fill := base
	fill.A = uint8(float32(base.A) * alpha)
	paint.FillShape(gtx.Ops, fill, clip.UniformRRect(rect, rr).Op(gtx.Ops))
	line := pick(curPalette.Dark, color.NRGBA{255, 255, 255, 14}, color.NRGBA{0, 0, 0, 15})
	w := float32(max(1, gtx.Dp(1)))
	paint.FillShape(gtx.Ops, line, clip.Stroke{Path: clip.UniformRRect(rect.Inset(int(w/2)), max(0, rr-int(w/2))).Path(gtx.Ops), Width: w}.Op())
	if curPalette.Dark && size.Y > 2*rr {
		hi := clip.UniformRRect(image.Rect(rr, 0, size.X-rr, int(w)), 0).Op(gtx.Ops)
		paint.FillShape(gtx.Ops, color.NRGBA{255, 255, 255, 18}, hi)
	}
}

// blurDown shrinks a video frame to 1/16 (box average) and blurs it twice
// more: the backdrop of glass controls over video.
func blurDown(src *image.RGBA) *image.RGBA {
	b := src.Bounds()
	w, h := max(1, b.Dx()/16), max(1, b.Dy()/16)
	px := make([][3]float32, w*h)
	for oy := 0; oy < h; oy++ {
		for ox := 0; ox < w; ox++ {
			var s [3]float32
			n := float32(0)
			for sy := 2; sy < 16; sy += 4 {
				for sx := 2; sx < 16; sx += 4 {
					x, y := b.Min.X+ox*16+sx, b.Min.Y+oy*16+sy
					if x >= b.Max.X || y >= b.Max.Y {
						continue
					}
					i := src.PixOffset(x, y)
					s[0] += float32(src.Pix[i])
					s[1] += float32(src.Pix[i+1])
					s[2] += float32(src.Pix[i+2])
					n++
				}
			}
			if n > 0 {
				px[oy*w+ox] = [3]float32{s[0] / n, s[1] / n, s[2] / n}
			}
		}
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for ch := 0; ch < 3; ch++ {
		plane := make([]float32, w*h)
		for i := range px {
			plane[i] = px[i][ch]
		}
		for i := 0; i < 2; i++ {
			plane = clampBlur(plane, w, h, 2)
		}
		for i, v := range plane {
			out.Pix[i*4+ch] = uint8(min(max(v, 0), 255))
		}
	}
	for i := 3; i < len(out.Pix); i += 4 {
		out.Pix[i] = 255
	}
	return out
}

// clampBlur is a box blur that repeats the edge pixels (a picture has no
// black border).
func clampBlur(p []float32, w, h, r int) []float32 {
	tmp := make([]float32, len(p))
	out := make([]float32, len(p))
	k := float32(2*r + 1)
	cl := func(v, n int) int { return min(max(v, 0), n-1) }
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var s float32
			for i := -r; i <= r; i++ {
				s += p[y*w+cl(x+i, w)]
			}
			tmp[y*w+x] = s / k
		}
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var s float32
			for i := -r; i <= r; i++ {
				s += tmp[cl(y+i, h)*w+x]
			}
			out[y*w+x] = s / k
		}
	}
	return out
}

// backdropEvery limits how often the blurred backdrop is rebuilt.
const backdropEvery = 250 * time.Millisecond

// backdrop is a video's blurred picture for the glass over it.
type backdrop struct {
	img    *image.RGBA
	im     paint.ImageOp
	at     time.Time
	ok     bool
	builds int // times rebuilt (tests)
}

// update rebuilds the backdrop from the newest frame, at most 4 times a
// second.
func (b *backdrop) update(src *image.RGBA, now time.Time) {
	if src == nil || src.Bounds().Empty() || b.ok && now.Sub(b.at) < backdropEvery {
		return
	}
	b.img = blurDown(src)
	b.im = paint.NewImageOp(b.img)
	b.im.Filter = paint.FilterLinear
	b.at, b.ok = now, true
	b.builds++
}

func (b *backdrop) op() (paint.ImageOp, bool) { return b.im, b != nil && b.ok }

// videoTint is the glass tint over video (both appearances).
var videoTint = rgb(0x1C1C1E)

// videoGlass fills a rounded control rect ctl with the blurred picture of
// the video under it (video is where the picture is drawn, in the same
// coordinates) and the glass tint; solid with Reduce transparency or
// before the first frame.
func (u *UI) videoGlass(gtx layout.Context, b *backdrop, video, ctl image.Rectangle, r unit.Dp) {
	st := clip.UniformRRect(ctl, gtx.Dp(r)).Push(gtx.Ops)
	defer st.Pop()
	im, ok := b.op()
	if u.d.Settings.ReduceTransparency || !ok || video.Empty() {
		paint.Fill(gtx.Ops, colorAlpha(videoTint, 217))
		return
	}
	sz := im.Size()
	tr := op.Affine(f32.AffineId().
		Scale(f32.Point{}, f32.Pt(float32(video.Dx())/float32(sz.X), float32(video.Dy())/float32(sz.Y))).
		Offset(f32.Pt(float32(video.Min.X), float32(video.Min.Y)))).Push(gtx.Ops)
	im.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	tr.Pop()
	paint.Fill(gtx.Ops, colorAlpha(videoTint, 140))
	paint.FillShape(gtx.Ops, color.NRGBA{255, 255, 255, 36},
		clip.Stroke{Path: clip.UniformRRect(ctl, gtx.Dp(r)).Path(gtx.Ops), Width: float32(max(1, gtx.Dp(1)))}.Op())
}

// activity is the mac activity indicator: 12 spokes fading around, one
// turn a second (still with Reduce motion).
func (u *UI) activity(gtx layout.Context, size unit.Dp, c color.NRGBA) layout.Dimensions {
	s := gtx.Dp(size)
	head := 0
	if !u.reduceMotion() {
		ms := gtx.Now.UnixMilli()
		head = int((ms % 1000) * 12 / 1000)
		u.loop(gtx)
	}
	cx := float32(s) / 2
	sw := max(float32(s)*0.09, 1.5)
	inner, outer := float32(s)*0.27, float32(s)*0.48
	for i := 0; i < 12; i++ {
		age := (head - i + 12) % 12
		a := 1 - float32(age)/12*0.8
		col := c
		col.A = uint8(float32(c.A) * a)
		angle := float32(i) * 2 * math.Pi / 12
		tr := op.Affine(f32.AffineId().Rotate(f32.Pt(0, 0), angle).Offset(f32.Pt(cx, cx))).Push(gtx.Ops)
		rect := image.Rect(int(-sw/2), int(-outer), int(sw/2+0.5), int(-inner))
		paint.FillShape(gtx.Ops, col, clip.UniformRRect(rect, int(sw/2)).Op(gtx.Ops))
		tr.Pop()
	}
	return layout.Dimensions{Size: image.Pt(s, s)}
}

// shimmer is a loading placeholder: the control colour with a soft light
// band sweeping across every 1.2 s (flat with Reduce motion).
func (u *UI) shimmer(gtx layout.Context, size image.Point, r unit.Dp) {
	st := clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(r)).Push(gtx.Ops)
	defer st.Pop()
	paint.Fill(gtx.Ops, colControl)
	if u.reduceMotion() || size.X <= 0 {
		return
	}
	u.loop(gtx)
	band := float32(max(size.X/3, gtx.Dp(60)))
	t := float32(gtx.Now.UnixMilli()%1200) / 1200
	x := -band + t*(float32(size.X)+2*band)
	hi := pick(curPalette.Dark, color.NRGBA{255, 255, 255, 18}, color.NRGBA{255, 255, 255, 110})
	clear := hi
	clear.A = 0
	for _, half := range [2][2]float32{{x - band/2, x}, {x, x + band/2}} {
		c1, c2 := clear, hi
		if half[0] == x {
			c1, c2 = hi, clear
		}
		r := clip.Rect(image.Rect(int(half[0]), 0, int(half[1])+1, size.Y)).Push(gtx.Ops)
		paint.LinearGradientOp{Stop1: f32.Pt(half[0], 0), Color1: c1, Stop2: f32.Pt(half[1], 0), Color2: c2}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		r.Pop()
	}
}
