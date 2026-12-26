package gui

import (
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"tapo-go/internal/relay"
	"tapo-go/internal/tapo"
	"tapo-go/internal/video"
)

// The quick switcher (spec "Stage 7c: Quick paths"): Ctrl+K anywhere, type
// to find a camera or a place, Enter to go there.

const switcherMax = 8 // results shown

// switchItem is one result: a camera, or a place to go.
type switchItem struct {
	cam   *tapo.Device // a camera; nil for a place
	dest  string       // "live", "grid", "events", "prefs"
	label string
}

type switcherState struct {
	open  bool
	q     widget.Editor
	sel   int
	items []switchItem // the results last frame
	btns  [switcherMax]widget.Clickable
	scrim tapArea
	panel bool // the popover swallows the pointer
	f     fade
	sc    spring
	focus bool            // move the focus to the field at the next frame
	rect  image.Rectangle // the popover, last frame (tests)
	list  widget.List     // the results (they scroll when the window is short)
	ptr   image.Point     // the pointer last frame: a hover selects only after it moves
	moved bool            // the pointer moved since last frame
	lastQ string          // the query last frame: a new one selects the best match
}

// switchMatches is the items matching q, best first: names that start
// with q, then names that contain it, then names with its letters in
// order; case-insensitive, at most switcherMax.
func switchMatches(items []switchItem, q string) []switchItem {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return items[:min(len(items), switcherMax)]
	}
	var ranks [3][]switchItem
	for _, it := range items {
		l := strings.ToLower(it.label)
		switch {
		case strings.HasPrefix(l, q):
			ranks[0] = append(ranks[0], it)
		case strings.Contains(l, q):
			ranks[1] = append(ranks[1], it)
		case subsequence(l, q):
			ranks[2] = append(ranks[2], it)
		}
	}
	out := append(append(ranks[0], ranks[1]...), ranks[2]...)
	return out[:min(len(out), switcherMax)]
}

// subsequence reports whether q's letters appear in s in order.
func subsequence(s, q string) bool {
	rs := []rune(q)
	i := 0
	for _, r := range s {
		if i < len(rs) && r == rs[i] {
			i++
		}
	}
	return i == len(rs)
}

// switchItems is every camera (sidebar order), then the places.
func (u *UI) switchItems() []switchItem {
	cams := u.d.Account.Cameras()
	items := make([]switchItem, 0, len(cams)+4)
	for i := range cams {
		d := cams[i]
		items = append(items, switchItem{cam: &d, label: d.Name()})
	}
	return append(items,
		switchItem{dest: "live", label: "Live"},
		switchItem{dest: "grid", label: "Grid"},
		switchItem{dest: "events", label: "Events"},
		switchItem{dest: "prefs", label: "Preferences"},
	)
}

func (u *UI) openSwitcher() {
	s := &u.switcher
	if s.open {
		return
	}
	u.closeMenu()
	s.q.SingleLine, s.q.Submit = true, true
	s.q.SetText("")
	s.open, s.sel, s.focus, s.lastQ, s.ptr = true, 0, true, "", u.lastPtr
	s.f = fade{}
	s.sc.snap(0.96)
	s.sc.set(1)
	u.redraw()
}

func (u *UI) closeSwitcher() bool {
	if !u.switcher.open {
		return false
	}
	u.switcher.open = false
	u.redraw()
	return true
}

// pickSwitch goes to a result; inGrid shows a camera in the grid instead.
func (u *UI) pickSwitch(it switchItem, inGrid bool) {
	u.closeSwitcher()
	switch {
	case it.cam != nil && inGrid:
		u.showInGrid(it.cam.DeviceID)
	case it.cam != nil && u.screen == ScreenCamera: // stay in the view (and fullscreen)
		u.switchCamera(it.cam.DeviceID)
	case it.cam != nil:
		u.OpenCamera(it.cam.DeviceID)
	case it.dest == "live":
		u.ShowCameras()
	case it.dest == "grid":
		u.ShowGrid()
	case it.dest == "events":
		u.ShowEvents()
	case it.dest == "prefs":
		u.openPrefs(prefsGeneral)
	}
}

// layoutSwitcher draws the switcher over everything while it is open.
func (u *UI) layoutSwitcher(gtx layout.Context) {
	s := &u.switcher
	if !s.open {
		s.rect = image.Rectangle{}
		return
	}
	s.items = switchMatches(u.switchItems(), s.q.Text())
	if q := s.q.Text(); q != s.lastQ {
		s.lastQ, s.sel = q, 0 // typing: the best match again
	}
	s.moved = u.lastPtr != s.ptr
	s.ptr = u.lastPtr
	s.sel = min(max(s.sel, 0), max(len(s.items)-1, 0))
	// The field's keys, read before the editor so ↑ ↓ and Enter are ours.
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &s.q, Name: key.NameUpArrow},
			key.Filter{Focus: &s.q, Name: key.NameDownArrow},
			key.Filter{Focus: &s.q, Name: key.NameReturn, Optional: key.ModAlt},
			key.Filter{Focus: &s.q, Name: key.NameEnter, Optional: key.ModAlt},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch e.Name {
		case key.NameUpArrow:
			s.sel = max(s.sel-1, 0)
			ensureVisible(&s.list, s.sel)
		case key.NameDownArrow:
			s.sel = min(s.sel+1, max(len(s.items)-1, 0))
			ensureVisible(&s.list, s.sel)
		default:
			if s.sel < len(s.items) {
				u.pickSwitch(s.items[s.sel], e.Modifiers.Contain(key.ModAlt))
				return
			}
		}
	}
	for i := range s.items {
		if s.btns[i].Clicked(gtx) {
			u.pickSwitch(s.items[i], false)
			return
		}
	}
	if s.scrim.tapped(gtx) {
		u.closeSwitcher()
		return
	}
	if s.focus {
		s.focus = false
		u.focusTo(gtx, &s.q)
	}
	if !s.f.on {
		s.f.set(true, gtx.Now)
	}
	reduce := u.reduceMotion()
	v := s.f.value(gtx, 140*time.Millisecond, reduce)
	scale := s.sc.value(gtx, springSnappy, reduce)

	win := gtx.Constraints.Max
	paint.FillShape(gtx.Ops, color.NRGBA{A: uint8(255 * pick[float32](curPalette.Dark, 0.25, 0.12) * v)}, clip.Rect{Max: win}.Op())
	s.scrim.layout(gtx, win)
	w := min(gtx.Dp(560), win.X-gtx.Dp(32))
	// As tall as its results, within the window (they scroll below that).
	top := max(win.Y*15/100, gtx.Dp(16))
	fieldH := max(gtx.Dp(40), gtx.Sp(tsBody.Line)+gtx.Dp(20))
	rowH := max(gtx.Dp(40), gtx.Sp(tsBody.Line)+gtx.Dp(16))
	body := len(s.items) * rowH
	if len(s.items) == 0 {
		body = gtx.Sp(tsBody.Line) + 2*gtx.Dp(gap3)
	}
	h := min(2*gtx.Dp(gap2)+fieldH+gtx.Dp(gap2)+body, win.Y-top-gtx.Dp(16))
	g := gtx
	g.Constraints = layout.Exact(image.Pt(w, max(h, fieldH+2*gtx.Dp(gap2))))
	m := op.Record(gtx.Ops)
	dims := layout.UniformInset(gap2).Layout(g, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.textField(gtx, &s.q, "Go to a camera or a place", FieldOpts{Large: true, Leading: icSearch})
			}),
			layout.Rigid(layout.Spacer{Height: gap2}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if len(s.items) == 0 {
					return layout.UniformInset(gap3).Layout(gtx, u.text(tsBody, colTextSecondary, "No results").Layout)
				}
				return u.scrollList(gtx, &s.list, len(s.items), func(gtx layout.Context, i int) layout.Dimensions { return u.switcherRow(gtx, i) })
			}),
		)
	})
	call := m.Stop()
	at := image.Pt((win.X-dims.Size.X)/2, top)
	s.rect = image.Rectangle{Min: at, Max: at.Add(dims.Size)}
	defer op.Offset(at).Push(gtx.Ops).Pop()
	defer op.Affine(f32.AffineId().Scale(f32.Pt(float32(dims.Size.X)/2, 0), f32.Pt(scale, scale))).Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, v).Pop()
	u.shadow(gtx, dims.Size, rPanel, u.shadowLg())
	u.panel(gtx, dims.Size, rPanel)
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &s.panel) // clicks on the popover stay in it
	area.Pop()
	call.Add(gtx.Ops)
}

// switcherRow is one result: a camera's status dot and name (Offline when
// so), or a place with "Go to".
func (u *UI) switcherRow(gtx layout.Context, i int) layout.Dimensions {
	s := &u.switcher
	it := s.items[i]
	b := &s.btns[i]
	sel := i == s.sel
	h := max(gtx.Dp(40), gtx.Sp(tsBody.Line)+gtx.Dp(16))
	size := image.Pt(gtx.Constraints.Max.X, h)
	return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(it.label).Add(gtx.Ops)
		semantic.SelectedOp(sel).Add(gtx.Ops)
		if b.Hovered() && !sel && s.moved {
			s.sel = i // a moving pointer picks, as the arrows do (a resting one doesn't)
		}
		fg, sub := colText, colTextSecondary
		if sel {
			paint.FillShape(gtx.Ops, colAccent, clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(8)).Op(gtx.Ops))
			fg, sub = colOnAccent, onAccentDim()
		}
		g := gtx
		g.Constraints = layout.Exact(size)
		layout.Inset{Left: gap3, Right: gap3}.Layout(g, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					box := gtx.Dp(20)
					if it.cam == nil {
						ic := map[string]*Icon{"live": icLive, "grid": icGrid, "events": icBell, "prefs": icSettings}[it.dest]
						c := colAccentText
						if sel {
							c = colOnAccent
						}
						return u.icon(gtx, ic, unit.Dp(float32(box)/gtx.Metric.PxPerDp), c, sel)
					}
					a, _ := u.d.Feeds.Get(*it.cam, relay.QualitySD).Availability()
					if a == video.Offline {
						c := colOffline
						if sel {
							c = colOnAccent
						}
						return u.icon(gtx, icOffline, unit.Dp(float32(box)/gtx.Metric.PxPerDp), c, false)
					}
					c := colLive
					if sel {
						c = colOnAccent
					}
					d := gtx.Dp(8)
					off := op.Offset(image.Pt((box-d)/2, (box-d)/2)).Push(gtx.Ops)
					paint.FillShape(gtx.Ops, c, clip.Ellipse{Max: image.Pt(d, d)}.Op(gtx.Ops))
					off.Pop()
					return layout.Dimensions{Size: image.Pt(box, box)}
				}),
				layout.Rigid(layout.Spacer{Width: gap3}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.text(tsBody, fg, it.label)
					l.MaxLines = 1
					return vcenter(gtx, l.Layout)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					note := ""
					switch {
					case it.cam == nil:
						note = "Go to"
					default:
						if a, _ := u.d.Feeds.Get(*it.cam, relay.QualitySD).Availability(); a == video.Offline {
							note = "Offline"
						}
					}
					if note == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: gap2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return vcenter(gtx, u.text(tsCaption, sub, note).Layout)
					})
				}),
			)
		})
		return layout.Dimensions{Size: size}
	})
}
