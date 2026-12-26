package gui

import (
	"context"
	"image"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"tapo-go/internal/tapo"
)

const (
	recentCount = 12
	recentAgain = 30 * time.Second // reload on entering Live after this
)

// recentView is the Live screen's strip of the newest events.
type recentView struct {
	items   []tapo.Event
	gen     int
	loading bool
	drawn   bool // drawn in the last frame
	at      time.Time
	list    widget.List
	cards   map[string]*widget.Clickable
	all     widget.Clickable
	left    widget.Clickable // the carousel's arrows
	right   widget.Clickable
	fadeL   bool // more cards to the left (an edge fade and an arrow), last frame
	fadeR   bool
	arrows  fade    // the arrows show while the strip is hovered or focused
	arrowsV float32 // their visibility last frame (tests)
	hover   bool    // the pointer is over the strip
	hoverT  bool    // the strip's hover area's tag
	cardW   int     // a card and its gap, last frame
	scroll  spring  // an arrow's smooth scroll: the target offset in px
}

// recentLift is the room above the cards for their hover lift.
const recentLift = unit.Dp(4)

// scrollX is the strip's scroll offset in pixels.
func (r *recentView) scrollX() int {
	return r.list.Position.First*r.cardW + r.list.Position.Offset
}

// reloadRecent fetches the newest events for the strip.
func (u *UI) reloadRecent() {
	src := u.events()
	if src == nil {
		return
	}
	r := &u.recent
	r.gen++
	gen := r.gen
	r.loading, r.at = true, u.d.Now()
	u.run(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		got, _, err := src.List(ctx, nil, time.Time{}, recentCount)
		return func() {
			if gen != r.gen {
				return
			}
			r.loading = false
			if err == nil {
				r.items = got[:min(len(got), recentCount)]
			}
		}
	})
}

// recentVisible: the strip shows in windows at least 600 × 600 dp when the
// account has events.
func (u *UI) recentVisible(gtx layout.Context) bool {
	w := widthDp(gtx)
	h := unit.Dp(float32(gtx.Constraints.Max.Y) / gtx.Metric.PxPerDp)
	return w >= 600 && h >= 600 && h >= heightCompactDp && u.events() != nil && len(u.recent.items) > 0
}

// openRecent opens an event from the strip.
func (u *UI) openRecent(e tapo.Event) { u.OpenEvent(e) }

func (u *UI) recentCard(id string) *widget.Clickable {
	if u.recent.cards == nil {
		u.recent.cards = map[string]*widget.Clickable{}
	}
	b, ok := u.recent.cards[id]
	if !ok {
		b = new(widget.Clickable)
		u.recent.cards[id] = b
	}
	return b
}

// layoutRecent is the "Recent events" title and the cards, scrolling sideways.
func (u *UI) layoutRecent(gtx layout.Context) layout.Dimensions {
	r := &u.recent
	r.drawn = true
	if r.all.Clicked(gtx) {
		u.ShowEvents()
	}
	for _, e := range r.items {
		if u.recentCard(e.ID).Clicked(gtx) {
			u.openRecent(e)
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.text(tsHeadline, colText, "Recent events").Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &r.all, "See all", BtnOpts{Variant: Ghost, Small: true})
				}),
			)
		}),
		layout.Rigid(layout.Spacer{Height: gap2}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			r.list.Axis = layout.Horizontal
			cardW := gtx.Dp(176) + gtx.Dp(gap3)
			r.cardW = cardW
			page := max(1, gtx.Constraints.Max.X/cardW-1)
			maxX := max(0, len(r.items)*cardW-gtx.Dp(gap3)-gtx.Constraints.Max.X)
			reduce := u.reduceMotion()
			// The arrows scroll a page with a spring; a wheel or drag stops it.
			if r.scroll.moving() && r.scrollX() != int(r.scroll.x+0.5) {
				r.scroll = spring{}
			}
			go1 := func(dir int) {
				from := r.scrollX()
				r.scroll.snap(float32(from))
				r.scroll.set(float32(min(max(from+dir*page*cardW, 0), maxX)))
			}
			if r.left.Clicked(gtx) {
				go1(-1)
			}
			if r.right.Clicked(gtx) {
				go1(1)
			}
			if r.scroll.moving() {
				x := int(r.scroll.value(gtx, springSmooth, reduce) + 0.5)
				x = min(max(x, 0), maxX)
				r.list.Position.First, r.list.Position.Offset = x/cardW, x%cardW
				r.scroll.x = float32(x)
			}
			for {
				ev, ok := gtx.Event(pointer.Filter{Target: &r.hoverT, Kinds: pointer.Enter | pointer.Move | pointer.Leave | pointer.Cancel})
				if !ok {
					break
				}
				if e, ok := ev.(pointer.Event); ok {
					r.hover = e.Kind == pointer.Enter || e.Kind == pointer.Move
				}
			}
			d := r.list.Layout(gtx, len(r.items), func(gtx layout.Context, i int) layout.Dimensions {
				// Headroom: the list clips, and a hovered card lifts 2 dp.
				return layout.Inset{Right: gap3, Top: recentLift}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.recentCardView(gtx, r.items[i])
				})
			})
			r.fadeL = r.list.Position.First > 0 || r.list.Position.Offset > 0
			r.fadeR = r.list.Position.BeforeEnd
			ph := gtx.Dp(176) * 9 / 16
			fw := gtx.Dp(28)
			edge := func(x0, x1 int, fromBg bool) {
				st := clip.Rect(image.Rect(x0, 0, x1, d.Size.Y)).Push(gtx.Ops)
				c1, c2 := colBg, colorAlpha(colBg, 0)
				if !fromBg {
					c1, c2 = c2, c1
				}
				paint.LinearGradientOp{Stop1: pt32(x0, 0), Color1: c1, Stop2: pt32(x1, 0), Color2: c2}.Add(gtx.Ops)
				paint.PaintOp{}.Add(gtx.Ops)
				st.Pop()
			}
			hs := clip.Rect{Max: d.Size}.Push(gtx.Ops)
			hp := pointer.PassOp{}.Push(gtx.Ops)
			event.Op(gtx.Ops, &r.hoverT)
			hp.Pop()
			hs.Pop()
			focused := gtx.Focused(&r.left) || gtx.Focused(&r.right)
			for _, e := range r.items {
				if gtx.Focused(u.recentCard(e.ID)) {
					focused = true
				}
			}
			r.arrows.set(r.hover || focused, gtx.Now)
			av := r.arrows.value(gtx, 120*time.Millisecond, reduce)
			r.arrowsV = av
			arrow := func(b *widget.Clickable, ic *Icon, tip string, x int) {
				if av <= 0 {
					return
				}
				layoutAt(gtx, image.Pt(x, gtx.Dp(recentLift)+(ph-gtx.Dp(28))/2), func(gtx layout.Context) layout.Dimensions {
					defer paint.PushOpacity(gtx.Ops, av).Pop()
					return u.iconBtn(gtx, b, ic, tip, IconOpts{OnVideo: true, Size: 28})
				})
			}
			if r.fadeL {
				edge(0, fw, true)
				arrow(&r.left, icChevronLeft, "Scroll left", gtx.Dp(4))
			}
			if r.fadeR {
				edge(d.Size.X-fw, d.Size.X, false)
				arrow(&r.right, icChevronRight, "Scroll right", d.Size.X-gtx.Dp(32))
			}
			return d
		}),
	)
}

// eventKind is an event's status for chips: Person (coral) or the kind (amber).
func eventKind(e tapo.Event) Status {
	label := tapo.KindLabel(e.Kinds)
	if label == "Person" {
		return Status{Label: label, Icon: icPerson, Color: colPerson}
	}
	if label == "" {
		label = "Motion"
	}
	return Status{Label: label, Icon: icMotion, Color: colMotion}
}

// eventWhen is "21:40" today, else "Yesterday 21:40" or "Wed 23 Dec 21:40".
func eventWhen(t, now time.Time) string {
	day := dayLabel(t, now)
	if day == "Today" {
		return t.Format("15:04")
	}
	return day + " " + t.Format("15:04")
}

func (u *UI) recentCardView(gtx layout.Context, e tapo.Event) layout.Dimensions {
	b := u.recentCard(e.ID)
	a := u.anim(b)
	w := gtx.Dp(176)
	ph := w * 9 / 16
	size := image.Pt(w, ph+gtx.Dp(10)+gtx.Sp(tsCallout.Line+tsCaption.Line))
	gtx.Constraints = layout.Exact(size)
	// The clickable only takes the input: it clips what it draws, and a
	// hovered card lifts out of its box.
	var hovered, pressed bool
	dims := b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(eventKind(e).Label + " at " + e.Camera).Add(gtx.Ops)
		hovered, pressed = b.Hovered(), b.Pressed()
		return layout.Dimensions{Size: size}
	})
	// Hover lifts the picture 2 dp onto a shadow; a press shrinks it.
	if !a.Pos.init {
		a.Pos.snap(0)
	}
	if hovered {
		a.Pos.set(1)
	} else {
		a.Pos.set(0)
	}
	reduce := u.reduceMotion()
	lift := a.Pos.value(gtx, springSmooth, reduce)
	scale := u.pressScale(gtx, a, pressed, 0.98)
	dy := -int(lift*float32(gtx.Dp(2)) + 0.5)
	r := gtx.Dp(8) // the picture's radius
	pm := op.Record(gtx.Ops)
	pic := gtx
	pic.Constraints = layout.Exact(image.Pt(w, ph))
	u.snapBox(pic, e, unit.Dp(float32(w)/gtx.Metric.PxPerDp), unit.Dp(float32(ph)/gtx.Metric.PxPerDp))
	layoutAt(gtx, image.Pt(gtx.Dp(6), gtx.Dp(6)), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return u.statusChip(gtx, eventKind(e))
	})
	if lift > 0.01 { // a crisp hairline on the picture's edge pixels
		lw := max(1, gtx.Dp(1))
		h := float32(lw) / 2
		tr := op.Affine(f32.AffineId().Offset(f32.Pt(h, h))).Push(gtx.Ops)
		paint.FillShape(gtx.Ops, colorAlpha(colControlEdge, uint8(255*lift)), clip.Stroke{Path: clip.UniformRRect(image.Rect(0, 0, w-lw, ph-lw), r).Path(gtx.Ops), Width: float32(lw)}.Op())
		tr.Pop()
	}
	pc := pm.Stop()
	off := op.Offset(image.Pt(0, dy)).Push(gtx.Ops)
	if lift > 0.01 {
		opa := paint.PushOpacity(gtx.Ops, lift)
		u.shadow(gtx, image.Pt(w, ph), 8, u.shadowMd())
		opa.Pop()
	}
	scaledCall(gtx, pc, image.Pt(w, ph), scale)
	off.Pop()
	layoutAt(gtx, image.Pt(0, ph+gtx.Dp(6)), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Constraints{Max: image.Pt(w, gtx.Sp(tsCallout.Line+tsCaption.Line))}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.text(tsCallout, colText, e.Camera).Layout),
			layout.Rigid(u.text(tsCaption, colTextSecondary, eventWhen(e.Time, u.d.Now())).Layout),
		)
	})
	u.focusRing(gtx, b, image.Pt(w, ph), 8)
	return dims
}
