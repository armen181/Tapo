package gui

import (
	"fmt"
	"image"
	"time"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"tapo-go/internal/relay"
	"tapo-go/internal/tapo"
)

const gridSize = 4

type gridView struct {
	cells  []tapo.Device
	feeds  []Feed // acquired feed per cell; nil until its start delay passed
	start  time.Time
	open   int // cell whose camera picker is open, -1 when closed
	head   [gridSize]widget.Clickable
	expand [gridSize]widget.Clickable
	videos [gridSize]imgCache
	scrim  widget.Clickable
	picks  map[string]*widget.Clickable
	list   widget.List
	pickL  widget.List
}

// gridCells assigns cameras to the (up to) 4 cells: saved ids that still
// exist keep their cell; the others take the first unused cameras in order.
func gridCells(cams []tapo.Device, saved []string, n int) []tapo.Device {
	n = min(n, len(cams))
	out := make([]tapo.Device, n)
	filled := make([]bool, n)
	used := map[string]bool{}
	byID := map[string]tapo.Device{}
	for _, d := range cams {
		byID[d.DeviceID] = d
	}
	for i := 0; i < n && i < len(saved); i++ {
		if d, ok := byID[saved[i]]; ok && !used[d.DeviceID] {
			out[i], filled[i], used[d.DeviceID] = d, true, true
		}
	}
	next := 0
	for i := 0; i < n; i++ {
		if filled[i] {
			continue
		}
		for used[cams[next].DeviceID] {
			next++
		}
		out[i], used[cams[next].DeviceID] = cams[next], true
		next++
	}
	return out
}

// gridStartDelay staggers the cells' starts (relay concurrency limits).
func gridStartDelay(i int) time.Duration { return time.Duration(i) * 1500 * time.Millisecond }

func (u *UI) initGrid() {
	u.grid.open = -1
	u.onEnter[ScreenGrid] = func() {
		g := &u.grid
		g.cells = gridCells(u.d.Account.Cameras(), u.d.Settings.Grid, gridSize)
		g.feeds = make([]Feed, len(g.cells))
		g.start, g.open = u.d.Now(), -1
		u.gridTick()
	}
	u.onLeave[ScreenGrid] = func() {
		g := &u.grid
		for i, f := range g.feeds {
			if f != nil {
				f.Release()
				g.feeds[i] = nil
			}
		}
		g.feeds, g.open = nil, -1
	}
}

// gridTick starts the cells whose delay has passed and returns when the
// next one is due (zero when all started).
func (u *UI) gridTick() time.Time {
	g := &u.grid
	now := u.d.Now()
	var next time.Time
	for i, d := range g.cells {
		if g.feeds[i] != nil {
			continue
		}
		due := g.start.Add(gridStartDelay(i))
		if !now.Before(due) {
			g.feeds[i] = u.d.Feeds.Get(d, relay.QualitySD)
			g.feeds[i].Acquire()
		} else if next.IsZero() || due.Before(next) {
			next = due
		}
	}
	return next
}

// pickGridCamera shows camera id in cell i, restarting only that cell.
func (u *UI) pickGridCamera(i int, id string) {
	g := &u.grid
	d, ok := u.device(id)
	if !ok || i < 0 || i >= len(g.cells) {
		return
	}
	g.open = -1
	if g.feeds[i] != nil {
		g.feeds[i].Release()
	}
	g.cells[i] = d
	g.feeds[i] = u.d.Feeds.Get(d, relay.QualitySD)
	g.feeds[i].Acquire()
	saved := make([]string, len(g.cells))
	for j, c := range g.cells {
		saved[j] = c.DeviceID
	}
	u.d.Settings.Grid = saved
	s := *u.d.Settings
	u.run(func() func() {
		_ = s.Save()
		return nil
	})
}

func (u *UI) pickButton(id string) *widget.Clickable {
	if u.grid.picks == nil {
		u.grid.picks = map[string]*widget.Clickable{}
	}
	b, ok := u.grid.picks[id]
	if !ok {
		b = new(widget.Clickable)
		u.grid.picks[id] = b
	}
	return b
}

// layoutGrid: 2x2 on medium/wide windows, one scrolling column on compact.
func (u *UI) layoutGrid(gtx layout.Context) layout.Dimensions {
	g := &u.grid
	if next := u.gridTick(); !next.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: next})
	}
	for i := range g.cells {
		if g.head[i].Clicked(gtx) {
			g.open = i
		}
		if g.expand[i].Clicked(gtx) {
			u.OpenCamera(g.cells[i].DeviceID)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}
	}
	if len(g.cells) == 0 {
		return layout.Center.Layout(gtx, u.label(unit.Sp(15), colTextDim, "No cameras on this account").Layout)
	}
	dims := layout.Dimensions{Size: gtx.Constraints.Max}
	if sizeClass(widthDp(gtx)) == Compact {
		g.list.Axis = layout.Vertical
		material.List(u.th, &g.list).Layout(gtx, len(g.cells), func(gtx layout.Context, i int) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				w := gtx.Constraints.Max.X
				gtx.Constraints = layout.Exact(image.Pt(w, w*9/16+gtx.Dp(gridHeadDp))) // keep the video 16:9
				return u.gridCell(gtx, i)
			})
		})
	} else {
		cell := func(i int) layout.FlexChild {
			return layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if i >= len(g.cells) {
					return layout.Dimensions{Size: gtx.Constraints.Max}
				}
				return u.gridCell(gtx, i)
			})
		}
		row := func(a, b int) layout.FlexChild {
			return layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{}.Layout(gtx, cell(a), layout.Rigid(layout.Spacer{Width: 12}.Layout), cell(b))
			})
		}
		layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, row(0, 1), layout.Rigid(layout.Spacer{Height: 12}.Layout), row(2, 3))
		})
	}
	u.layoutPicker(gtx)
	return dims
}

// gridCellRects splits a cell into its header strip and the video area
// below it, so the header never covers the picture (and the camera's own
// clock overlay in the top-left corner).
func gridCellRects(size image.Point, headH int) (header, video image.Rectangle) {
	return image.Rect(0, 0, size.X, headH), image.Rect(0, headH, size.X, size.Y)
}

const gridHeadDp = 36

// gridCell is one live cell: header (name ▾, expand) above the video.
func (u *UI) gridCell(gtx layout.Context, i int) layout.Dimensions {
	g := &u.grid
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	defer clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(radius)).Push(gtx.Ops).Pop()
	headR, vidR := gridCellRects(size, gtx.Dp(gridHeadDp))

	paint.FillShape(gtx.Ops, colSurface, clip.Rect(headR).Op())
	paint.FillShape(gtx.Ops, colBlack, clip.Rect(vidR).Op())

	vid := gtx
	vid.Constraints = layout.Exact(vidR.Size())
	layoutAt(vid, vidR.Min, func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		var f Feed
		if i < len(g.feeds) {
			f = g.feeds[i]
		}
		if f == nil {
			return layout.Center.Layout(gtx, u.label(unit.Sp(13), colTextDim, "Starting…").Layout)
		}
		hasPicture := false
		if img := f.Frame(); img != nil {
			hasPicture = true
			widget.Image{Src: g.videos[i].get(img), Fit: widget.Contain, Position: layout.Center}.Layout(gtx)
		}
		u.videoOverlay(gtx, f.Status(), hasPicture, true)
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})

	head := gtx
	head.Constraints = layout.Exact(headR.Size())
	layout.Inset{Left: 6, Right: 2}.Layout(head, func(gtx layout.Context) layout.Dimensions {
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return g.head[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						pointer.CursorPointer.Add(gtx.Ops)
						return layout.Inset{Top: 4, Bottom: 4, Left: 6, Right: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									l := u.label(unit.Sp(14), colText, g.cells[i].Name())
									l.Font.Weight = font.Medium
									return l.Layout(gtx)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(20), gtx.Dp(20)))
									return icDropDown.Layout(gtx, colTextDim)
								}),
							)
						})
					})
				}),
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return iconButton(gtx, &g.expand[i], icExpand, colTextDim, 16)
				}),
			)
		})
	})
	return layout.Dimensions{Size: size}
}

// layoutPicker is the modal list for choosing a cell's camera.
func (u *UI) layoutPicker(gtx layout.Context) {
	g := &u.grid
	if g.open < 0 || g.open >= len(g.cells) {
		return
	}
	cams := u.d.Account.Cameras()
	for _, d := range cams {
		if u.pickButton(d.DeviceID).Clicked(gtx) {
			u.pickGridCamera(g.open, d.DeviceID)
			return
		}
	}
	if g.scrim.Clicked(gtx) {
		g.open = -1
		return
	}
	g.scrim.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, colScrim, clip.Rect{Max: gtx.Constraints.Max}.Op())
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		w := min(gtx.Dp(340), gtx.Constraints.Max.X-gtx.Dp(32))
		gtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, gtx.Constraints.Max.Y*7/10)}
		return panel(gtx, colSurface, 14, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(8).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 10, Bottom: 10, Left: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							l := u.label(unit.Sp(16), colText, fmt.Sprintf("Show in cell %d", g.open+1))
							l.Font.Weight = font.Medium
							return l.Layout(gtx)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { // as tall as the list, capped by the panel
						g.pickL.Axis = layout.Vertical
						return material.List(u.th, &g.pickL).Layout(gtx, len(cams), func(gtx layout.Context, k int) layout.Dimensions {
							return u.pickRow(gtx, cams[k], cams[k].DeviceID == g.cells[g.open].DeviceID)
						})
					}),
				)
			})
		})
	})
}

func (u *UI) pickRow(gtx layout.Context, d tapo.Device, current bool) layout.Dimensions {
	btn := u.pickButton(d.DeviceID)
	return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			if btn.Hovered() {
				rrect(gtx, colSurfaceHover, 8, gtx.Constraints.Min)
			}
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Top: 10, Bottom: 10, Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(u.label(unit.Sp(15), colText, d.Name()).Layout),
							layout.Rigid(layout.Spacer{Width: 8}.Layout),
							layout.Rigid(u.label(unit.Sp(12), colTextDim, d.Model).Layout),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !current {
							return layout.Dimensions{}
						}
						gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(20), gtx.Dp(20)))
						return icCheck.Layout(gtx, colAccent)
					}),
				)
			})
		})
	})
}
