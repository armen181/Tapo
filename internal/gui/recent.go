package gui

import (
	"context"
	"image"
	"time"

	"gioui.org/io/semantic"
	"gioui.org/layout"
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
			return r.list.Layout(gtx, len(r.items), func(gtx layout.Context, i int) layout.Dimensions {
				return layout.Inset{Right: gap3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.recentCardView(gtx, r.items[i])
				})
			})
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
	return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(eventKind(e).Label + " at " + e.Camera).Add(gtx.Ops)
		w := gtx.Dp(176)
		ph := w * 9 / 16
		gtx.Constraints = layout.Exact(image.Pt(w, ph+gtx.Dp(10)+gtx.Sp(tsCallout.Line+tsCaption.Line)))
		pic := gtx
		pic.Constraints = layout.Exact(image.Pt(w, ph))
		u.snapBox(pic, e, unit.Dp(float32(w)/gtx.Metric.PxPerDp), unit.Dp(float32(ph)/gtx.Metric.PxPerDp))
		layoutAt(gtx, image.Pt(gtx.Dp(6), gtx.Dp(6)), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			return u.statusChip(gtx, eventKind(e))
		})
		layoutAt(gtx, image.Pt(0, ph+gtx.Dp(6)), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Constraints{Max: image.Pt(w, gtx.Sp(tsCallout.Line+tsCaption.Line))}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.text(tsCallout, colText, e.Camera).Layout),
				layout.Rigid(u.text(tsCaption, colTextSecondary, eventWhen(e.Time, u.d.Now())).Layout),
			)
		})
		if b.Hovered() {
			paint.FillShape(gtx.Ops, colControlEdge, clip.Stroke{Path: clip.UniformRRect(image.Rect(0, 0, w, ph), gtx.Dp(rButton)).Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
		}
		u.focusRing(gtx, b, image.Pt(w, ph), rButton)
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})
}
