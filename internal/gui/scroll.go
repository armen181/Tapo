package gui

import (
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
)

// Overlay scrollbars (spec "Stage 7c: Motion"): a thin thumb over the
// content that shows while scrolling or hovering its track, then fades.
const (
	scrollHold = time.Second            // shown this long after the last activity
	scrollIn   = 120 * time.Millisecond // fade in
	scrollOut  = 300 * time.Millisecond // fade out
)

// scrollState is a list's overlay scrollbar.
type scrollState struct {
	f         fade
	v         float32 // the thumb's visibility last frame (tests)
	lastAct   time.Time
	first     int // the list position last frame: a change is a scroll
	offset    int
	seen      bool
	hovered   bool            // the pointer is over the track
	thumb     image.Rectangle // last frame, in the list's coordinates (tests)
	wheel     bool            // the track's scroll handler (the drag area blocks the list's own)
	fadeShown bool            // the bottom fade was drawn last frame (tests)
}

func (u *UI) scrollOf(l *widget.List) *scrollState {
	if u.scrolls == nil {
		u.scrolls = map[*widget.List]*scrollState{}
	}
	s, ok := u.scrolls[l]
	if !ok {
		s = &scrollState{}
		u.scrolls[l] = s
	}
	return s
}

// scrollList lays a vertical list out at its full width, with an overlay
// scroll thumb that takes no width.
func (u *UI) scrollList(gtx layout.Context, l *widget.List, n int, el layout.ListElement) layout.Dimensions {
	s := u.scrollOf(l)
	l.Axis = layout.Vertical
	dims := l.List.Layout(gtx, n, el)
	size := dims.Size
	// A scroll (wheel, keys, or the program moving the list) shows the thumb.
	if s.seen && (l.Position.First != s.first || l.Position.Offset != s.offset) {
		s.lastAct = gtx.Now
	}
	s.first, s.offset, s.seen = l.Position.First, l.Position.Offset, true
	start, end := float32(0), float32(1)
	if n > 0 && l.Position.Length > 0 {
		start, end = scrollRange(l.Position, n, size.Y)
	}
	scrollable := end-start < 0.999

	track := gtx.Dp(14)
	tr := image.Rect(size.X-track, 0, size.X, size.Y)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: s, Kinds: pointer.Enter | pointer.Move | pointer.Leave | pointer.Cancel})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			s.hovered = e.Kind == pointer.Enter || e.Kind == pointer.Move
		}
	}
	st := clip.Rect(tr).Push(gtx.Ops)
	pp := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, s)
	pp.Pop()
	st.Pop()

	dragging := l.Scrollbar.Dragging()
	if scrollable && (s.hovered || dragging) {
		s.lastAct = gtx.Now
	}
	visible := scrollable && !s.lastAct.IsZero() && (s.hovered || dragging || gtx.Now.Sub(s.lastAct) < scrollHold)
	s.f.set(visible, gtx.Now)
	d := scrollOut
	if visible {
		d = scrollIn
	}
	v := s.f.value(gtx, d, u.reduceMotion())
	s.v = v
	if visible && !s.hovered && !dragging {
		gtx.Execute(op.InvalidateCmd{At: s.lastAct.Add(scrollHold)})
	}
	if v <= 0 || !scrollable {
		s.thumb = image.Rectangle{}
		return dims
	}

	// The wheel over the shown track scrolls the list (the track's drag area
	// would otherwise take it).
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &s.wheel, Kinds: pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Scroll.Y != 0 && n > 0 && l.Position.Length > 0 {
			per := float32(l.Position.Length) / float32(n)
			l.List.ScrollBy(e.Scroll.Y / per)
			s.lastAct = gtx.Now
		}
	}
	// The track takes drags and page clicks only while the thumb shows.
	edge := gtx.Dp(3)
	tg := gtx
	tg.Constraints = layout.Exact(image.Pt(track, size.Y-2*edge))
	off := op.Offset(image.Pt(size.X-track, edge)).Push(gtx.Ops)
	l.Scrollbar.Update(tg, layout.Vertical, start, end)
	area := clip.Rect{Max: tg.Constraints.Max}.Push(gtx.Ops)
	l.Scrollbar.AddDrag(gtx.Ops)
	event.Op(gtx.Ops, &s.wheel)
	pp = pointer.PassOp{}.Push(gtx.Ops)
	l.Scrollbar.AddTrack(gtx.Ops)
	pp.Pop()
	area.Pop()
	off.Pop()
	if delta := l.Scrollbar.ScrollDistance(); delta != 0 {
		l.List.ScrollBy(delta * float32(n))
	}

	w := gtx.Dp(6)
	alpha := float32(0.35)
	if s.hovered || dragging {
		w, alpha = gtx.Dp(10), 0.55
	}
	trackLen := size.Y - 2*edge
	y0 := int(math.Round(float64(start) * float64(trackLen)))
	y1 := int(math.Round(float64(end) * float64(trackLen)))
	h := max(y1-y0, gtx.Dp(32))
	if y0+h > trackLen {
		y0 = trackLen - h
	}
	r := image.Rect(size.X-edge-w, edge+y0, size.X-edge, edge+y0+h)
	s.thumb = r
	c := colorAlpha(colText, uint8(255*alpha*v))
	paint.FillShape(gtx.Ops, c, clip.UniformRRect(r, w/2).Op(gtx.Ops))
	return dims
}

// scrollRange is the visible part of a list as fractions of its content
// (after Gio's material list).
func scrollRange(lp layout.Position, elements, major int) (start, end float32) {
	length := float32(lp.Length)
	per := length / float32(elements)
	vs := clamp01((float32(lp.First)*per + float32(lp.Offset)) / length)
	ve := clamp01((float32(lp.First+lp.Count)*per + float32(lp.OffsetLast)) / length)
	frac := ve - vs
	err := float32(major)/length - frac
	if frac < 1 {
		ss := vs / (1 - frac)
		es := (1 - ve) / (1 - frac)
		vs -= ss * err
		ve += es * err
	}
	return clamp01(vs), clamp01(ve)
}

func clamp01(v float32) float32 { return min(max(v, 0), 1) }

// bottomFade draws a 16 dp fade to bg at the bottom of a list of n items
// while more of it is below (lists cut off by their container).
func (u *UI) bottomFade(gtx layout.Context, l *widget.List, n int, size image.Point, bg color.NRGBA) {
	s := u.scrollOf(l)
	more := l.Position.First+l.Position.Count < n || l.Position.OffsetLast < 0
	s.fadeShown = more
	if !more {
		return
	}
	h := gtx.Dp(16)
	r := image.Rect(0, size.Y-h, size.X, size.Y)
	clear := bg
	clear.A = 0
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	paint.LinearGradientOp{Stop1: f32.Pt(0, float32(r.Min.Y)), Color1: clear, Stop2: f32.Pt(0, float32(r.Max.Y)), Color2: bg}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}
