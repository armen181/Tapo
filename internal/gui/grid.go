package gui

import (
	"fmt"
	"image"
	"image/color"
	"time"

	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"tapo-go/internal/relay"
	"tapo-go/internal/tapo"
)

const gridMax = 9 // the largest layout, 3x3

type gridView struct {
	cells   []tapo.Device
	feeds   []Feed      // acquired feed per cell; nil until its start is due
	starts  []time.Time // when each cell's feed is due to start
	open    int         // cell whose camera picker is open, -1 when closed
	head    [gridMax]widget.Clickable
	expand  [gridMax]widget.Clickable
	videos  [gridMax]imgCache
	drags   [gridMax]gesture.Drag // drag a cell's name bar to swap cells
	layouts [3]widget.Clickable   // the 1 / 4 / 9 switch
	drag    int                   // cell being dragged, -1 when none
	dragPos image.Point           // the pointer while dragging (grid-area coordinates)
	rects   []image.Rectangle     // cell rectangles (grid-area coordinates)
	scrim   widget.Clickable
	picks   map[string]*widget.Clickable
	list    widget.List
	pickL   widget.List
}

var gridLayouts = [3]int{1, 4, 9}

// gridCells assigns cameras to the (up to) n cells: saved ids that still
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

// gridColumns is the number of columns for a layout (compact: one).
func gridColumns(n int, compact bool) int {
	switch {
	case compact || n <= 1:
		return 1
	case n <= 4:
		return 2
	}
	return 3
}

// gridRects splits area into count cells in cols columns with gap between
// them; the last row and column take the rounding.
func gridRects(area image.Point, count, cols, gap int) []image.Rectangle {
	if count <= 0 || cols <= 0 {
		return nil
	}
	rows := (count + cols - 1) / cols
	out := make([]image.Rectangle, count)
	for i := range out {
		r, c := i/cols, i%cols
		out[i] = image.Rect(
			c*(area.X+gap)/cols, r*(area.Y+gap)/rows,
			(c+1)*(area.X+gap)/cols-gap, (r+1)*(area.Y+gap)/rows-gap)
	}
	return out
}

// cellAt is the cell under p, or -1.
func cellAt(rects []image.Rectangle, p image.Point) int {
	for i, r := range rects {
		if p.In(r) {
			return i
		}
	}
	return -1
}

// gridLayout is the chosen layout (1, 4 or 9 cells).
func (u *UI) gridLayout() int {
	switch n := u.d.Settings.GridLayout; n {
	case 1, 4, 9:
		return n
	}
	return 4
}

func (u *UI) initGrid() {
	u.grid.open, u.grid.drag = -1, -1
	u.onEnter[ScreenGrid] = func() {
		g := &u.grid
		g.cells = gridCells(u.d.Account.Cameras(), u.d.Settings.Grid, u.gridLayout())
		g.feeds = make([]Feed, len(g.cells))
		g.starts = make([]time.Time, len(g.cells))
		now := u.d.Now()
		for i := range g.starts {
			g.starts[i] = now.Add(gridStartDelay(i))
		}
		g.open, g.drag = -1, -1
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
		g.feeds, g.open, g.drag = nil, -1, -1
	}
}

// gridTick starts the cells whose start is due and returns when the next
// one is due (zero when all started).
func (u *UI) gridTick() time.Time {
	g := &u.grid
	now := u.d.Now()
	var next time.Time
	for i, d := range g.cells {
		if g.feeds[i] != nil {
			continue
		}
		due := g.starts[i]
		if !now.Before(due) {
			g.feeds[i] = u.d.Feeds.Get(d, relay.QualitySD)
			g.feeds[i].Acquire()
		} else if next.IsZero() || due.Before(next) {
			next = due
		}
	}
	return next
}

// gridSavedIDs is the arrangement to remember: the cells shown, then the
// cells of a larger layout that are hidden now.
func (u *UI) gridSavedIDs() []string {
	ids := cameraIDs(u.grid.cells)
	shown := map[string]bool{}
	for _, id := range ids {
		shown[id] = true
	}
	if old := u.d.Settings.Grid; len(old) > len(ids) {
		for _, id := range old[len(ids):] {
			if !shown[id] {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

// setGridLayout switches to 1, 4 or 9 cells: cells that stay keep their
// streams, removed cells stop, added cells start staggered.
func (u *UI) setGridLayout(n int) {
	if n != 1 && n != 4 && n != 9 {
		return
	}
	g := &u.grid
	if u.screen == ScreenGrid {
		u.d.Settings.Grid = u.gridSavedIDs()
	}
	u.d.Settings.GridLayout = n
	u.saveSettings()
	if u.screen != ScreenGrid {
		return
	}
	cells := gridCells(u.d.Account.Cameras(), u.d.Settings.Grid, n)
	feeds := make([]Feed, len(cells))
	starts := make([]time.Time, len(cells))
	now, added := u.d.Now(), 0
	for i := range cells {
		if i < len(g.cells) && g.cells[i].DeviceID == cells[i].DeviceID {
			feeds[i], starts[i] = g.feeds[i], g.starts[i]
			g.feeds[i] = nil
			continue
		}
		starts[i] = now.Add(gridStartDelay(added))
		added++
	}
	for _, f := range g.feeds { // cells that went away (or changed)
		if f != nil {
			f.Release()
		}
	}
	g.cells, g.feeds, g.starts, g.open, g.drag = cells, feeds, starts, -1, -1
	u.gridTick()
	u.redraw()
}

// swapCells trades two cells' places; their streams keep running.
func (u *UI) swapCells(i, j int) {
	g := &u.grid
	if i == j || i < 0 || j < 0 || i >= len(g.cells) || j >= len(g.cells) {
		return
	}
	g.cells[i], g.cells[j] = g.cells[j], g.cells[i]
	g.feeds[i], g.feeds[j] = g.feeds[j], g.feeds[i]
	g.starts[i], g.starts[j] = g.starts[j], g.starts[i]
	g.videos[i], g.videos[j] = g.videos[j], g.videos[i]
	u.d.Settings.Grid = u.gridSavedIDs()
	u.saveSettings()
	u.redraw()
}

// pickGridCamera shows camera id in cell i, restarting only that cell; a
// camera already shown in another cell trades places with cell i instead.
func (u *UI) pickGridCamera(i int, id string) {
	g := &u.grid
	d, ok := u.device(id)
	if !ok || i < 0 || i >= len(g.cells) {
		return
	}
	g.open = -1
	for j, c := range g.cells {
		if c.DeviceID == id {
			u.swapCells(i, j)
			return
		}
	}
	if g.feeds[i] != nil {
		g.feeds[i].Release()
	}
	g.cells[i] = d
	g.feeds[i] = u.d.Feeds.Get(d, relay.QualitySD)
	g.feeds[i].Acquire()
	u.d.Settings.Grid = u.gridSavedIDs()
	u.saveSettings()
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

// layoutGrid: the layout switch, then the cells (one scrolling column on
// compact windows), then the camera picker when open.
func (u *UI) layoutGrid(gtx layout.Context) layout.Dimensions {
	g := &u.grid
	for k, n := range gridLayouts {
		if g.layouts[k].Clicked(gtx) {
			u.setGridLayout(n)
		}
	}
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
	compact := sizeClass(widthDp(gtx)) == Compact
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.gridToolbar(gtx, compact)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if compact {
				g.drag = -1
				g.list.Axis = layout.Vertical
				return material.List(u.th, &g.list).Layout(gtx, len(g.cells), func(gtx layout.Context, i int) layout.Dimensions {
					return layout.Inset{Left: 12, Right: 12, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						w := gtx.Constraints.Max.X
						gtx.Constraints = layout.Exact(image.Pt(w, w*9/16+gtx.Dp(gridHeadDp))) // keep the video 16:9
						return u.gridCell(gtx, i, false)
					})
				})
			}
			return u.layoutGridCells(gtx)
		}),
	)
	u.layoutPicker(gtx)
	return dims
}

// gridToolbar: the 1 / 4 / 9 layout switch and, on wide windows, a hint.
func (u *UI) gridToolbar(gtx layout.Context, compact bool) layout.Dimensions {
	n := u.gridLayout()
	return layout.Inset{Left: 12, Right: 12, Top: 12, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return panel(gtx, rgb(0x23272E), 18, func(gtx layout.Context) layout.Dimensions {
					return layout.UniformInset(3).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.layoutButton(gtx, 0, n == 1, compact) }),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.layoutButton(gtx, 1, n == 4, compact) }),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.layoutButton(gtx, 2, n == 9, compact) }),
						)
					})
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if compact || len(u.grid.cells) < 2 {
					return layout.Dimensions{}
				}
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return u.wrapLabel(unit.Sp(13), colTextDim, "Drag a camera's name onto another cell to swap them", text.End).Layout(gtx)
			}),
		)
	})
}

// layoutButton is one choice of the layout switch: a glyph of the grid
// and, when there's room, the number of cells.
func (u *UI) layoutButton(gtx layout.Context, k int, selected, compact bool) layout.Dimensions {
	btn := &u.grid.layouts[k]
	return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		pointer.CursorPointer.Add(gtx.Ops)
		bg, fg := color.NRGBA{}, colTextDim
		switch {
		case selected:
			bg, fg = colAccent, colOnAccent
		case btn.Hovered():
			bg = colSurfaceHover
		}
		return panel(gtx, bg, 15, func(gtx layout.Context) layout.Dimensions {
			in := layout.Inset{Top: 7, Bottom: 7, Left: 12, Right: 14}
			if compact {
				in = layout.Inset{Top: 7, Bottom: 7, Left: 12, Right: 12}
			}
			return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return gridGlyph(gtx, k+1, 16, fg)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if compact {
							return layout.Dimensions{}
						}
						l := u.label(unit.Sp(14), fg, itoa(gridLayouts[k]))
						l.Font.Weight = font.Medium
						return layout.Inset{Left: 8}.Layout(gtx, l.Layout)
					}),
				)
			})
		})
	})
}

// gridGlyph draws side x side little squares in a size x size box.
func gridGlyph(gtx layout.Context, side int, size unit.Dp, c color.NRGBA) layout.Dimensions {
	s := gtx.Dp(size)
	gap := max(1, gtx.Dp(2))
	cell := (s - (side-1)*gap) / side
	for r := 0; r < side; r++ {
		for k := 0; k < side; k++ {
			min := image.Pt(k*(cell+gap), r*(cell+gap))
			rect := image.Rectangle{Min: min, Max: min.Add(image.Pt(cell, cell))}
			paint.FillShape(gtx.Ops, c, clip.UniformRRect(rect, max(1, gtx.Dp(2))).Op(gtx.Ops))
		}
	}
	return layout.Dimensions{Size: image.Pt(s, s)}
}

func itoa(n int) string { return fmt.Sprint(n) }

// layoutGridCells lays the cells out in the layout's columns and handles
// dragging a cell's name bar onto another cell.
func (u *UI) layoutGridCells(gtx layout.Context) layout.Dimensions {
	g := &u.grid
	size := gtx.Constraints.Max
	pad, gap := gtx.Dp(12), gtx.Dp(12)
	if u.gridLayout() == 9 {
		gap = gtx.Dp(8)
	}
	area := image.Pt(size.X-2*pad, size.Y-pad)
	g.rects = gridRects(area, len(g.cells), gridColumns(u.gridLayout(), false), gap)
	defer op.Offset(image.Pt(pad, 0)).Push(gtx.Ops).Pop()
	u.handleGridDrags(gtx)
	for i, r := range g.rects {
		if i >= len(g.cells) {
			break
		}
		c := gtx
		c.Constraints = layout.Exact(r.Size())
		layoutAt(c, r.Min, func(gtx layout.Context) layout.Dimensions {
			return u.gridCell(gtx, i, true)
		})
	}
	if g.drag >= 0 && g.drag < len(g.cells) {
		u.layoutDragGhost(gtx)
	}
	return layout.Dimensions{Size: size}
}

// handleGridDrags follows a drag of a cell's name bar and swaps the cells
// when it is dropped on another one.
func (u *UI) handleGridDrags(gtx layout.Context) {
	g := &u.grid
	for i := range g.cells {
		if i >= len(g.rects) {
			break
		}
		for {
			e, ok := g.drags[i].Update(gtx.Metric, gtx.Source, gesture.Both)
			if !ok {
				break
			}
			pos := g.rects[i].Min.Add(image.Pt(int(e.Position.X), int(e.Position.Y)))
			switch e.Kind {
			case pointer.Drag:
				if e.Priority == pointer.Grabbed { // past the touch slop: a real drag, not a tremor
					g.drag, g.dragPos = i, pos
				}
			case pointer.Release:
				if g.drag == i {
					if t := cellAt(g.rects, pos); t >= 0 && t != i {
						u.swapCells(i, t)
					}
				}
				g.drag = -1
			case pointer.Cancel:
				g.drag = -1
			}
		}
	}
}

// layoutDragGhost: the dragged camera's name follows the pointer and the
// cell under it is outlined.
func (u *UI) layoutDragGhost(gtx layout.Context) {
	g := &u.grid
	if t := cellAt(g.rects, g.dragPos); t >= 0 && t != g.drag {
		rr := clip.UniformRRect(g.rects[t], gtx.Dp(radius))
		paint.FillShape(gtx.Ops, colAccent, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(3))}.Op())
	}
	gtx.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	dims := panel(gtx, colorAlpha(colSurfaceHover, 225), 8, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 8, Bottom: 8, Left: 14, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(18), gtx.Dp(18)))
					return icCamera.Layout(gtx, colAccent)
				}),
				layout.Rigid(layout.Spacer{Width: 8}.Layout),
				layout.Rigid(u.label(unit.Sp(14), colText, g.cells[g.drag].Name()).Layout),
			)
		})
	})
	call := m.Stop()
	defer op.Offset(g.dragPos.Sub(image.Pt(dims.Size.X/2, dims.Size.Y/2))).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

// gridCellRects splits a cell into its header strip and the video area
// below it, so the header never covers the picture (and the camera's own
// clock overlay in the top-left corner).
func gridCellRects(size image.Point, headH int) (header, video image.Rectangle) {
	return image.Rect(0, 0, size.X, headH), image.Rect(0, headH, size.X, size.Y)
}

const gridHeadDp = 36

// gridCell is one live cell: header (name ▾, expand) above the video. A
// draggable cell's header can be dragged onto another cell.
func (u *UI) gridCell(gtx layout.Context, i int, draggable bool) layout.Dimensions {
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
	hdr := clip.Rect(headR).Push(gtx.Ops)
	if draggable {
		g.drags[i].Add(gtx.Ops)
		pointer.CursorGrab.Add(gtx.Ops)
	}
	defer hdr.Pop()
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
