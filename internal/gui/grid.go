package gui

import (
	"fmt"
	"image"
	"time"

	"gioui.org/gesture"
	"gioui.org/io/key"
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

const gridMax = 9 // the largest layout, 3x3

type gridView struct {
	cells   []tapo.Device
	feeds   []Feed                    // acquired feed per cell; nil until its start is due
	starts  []time.Time               // when each cell's feed is due to start
	head    [gridMax]widget.Clickable // the name: opens the camera picker
	more    [gridMax]widget.Clickable // the cell menu (open, swap with …)
	expand  [gridMax]widget.Clickable
	videos  [gridMax]imgCache
	drags   [gridMax]gesture.Drag // drag a cell's name bar to swap cells
	layouts Segmented             // the 1 / 4 / 9 switch
	drag    int                   // cell being dragged, -1 when none
	dragPos image.Point           // the pointer while dragging (grid-area coordinates)
	rects   []image.Rectangle     // cell rectangles (grid-area coordinates)
	list    widget.List
	origin  image.Point // the grid area's top left in the window, last frame (tests)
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
	u.grid.drag = -1
	u.onEnter[ScreenGrid] = func() {
		g := &u.grid
		g.cells = gridCells(u.d.Account.Cameras(), u.d.Settings.Grid, u.gridLayout())
		g.feeds = make([]Feed, len(g.cells))
		g.starts = make([]time.Time, len(g.cells))
		now := u.d.Now()
		for i := range g.starts {
			g.starts[i] = now.Add(gridStartDelay(i))
		}
		g.drag = -1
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
		g.feeds, g.drag = nil, -1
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
	g.cells, g.feeds, g.starts, g.drag = cells, feeds, starts, -1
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

// openGridPicker opens cell i's camera picker (a menu under its name).
func (u *UI) openGridPicker(i int) {
	g := &u.grid
	if i < 0 || i >= len(g.cells) {
		return
	}
	cams := u.d.Account.Cameras()
	items := make([]MenuItem, len(cams))
	for k, d := range cams {
		items[k] = MenuItem{Label: d.Name(), Icon: icCamera, Selected: d.DeviceID == g.cells[i].DeviceID}
	}
	u.openMenu(&g.head[i], items, func(k int) {
		if k < len(cams) {
			u.pickGridCamera(i, cams[k].DeviceID)
		}
	}, TipBelow)
}

// gridPickerOpen is the cell whose picker is open, or -1.
func (u *UI) gridPickerOpen() int {
	for i := range u.grid.cells {
		if u.menu.owner == &u.grid.head[i] {
			return i
		}
	}
	return -1
}

// cellMenuItems is cell i's menu: Open camera, then Swap with each other
// cell (the single-pointer alternative to dragging, WCAG 2.5.7).
func (u *UI) cellMenuItems(i int) []MenuItem {
	items := []MenuItem{{Label: "Open camera", Icon: icExpand}}
	for j, d := range u.grid.cells {
		if j != i {
			items = append(items, MenuItem{Label: "Swap with " + d.Name(), Icon: icSwap})
		}
	}
	return items
}

// pickCellMenu runs item k of cell i's menu.
func (u *UI) pickCellMenu(i, k int) {
	g := &u.grid
	if i < 0 || i >= len(g.cells) {
		return
	}
	if k == 0 {
		u.OpenCamera(g.cells[i].DeviceID)
		return
	}
	j := k - 1 // the other cells in order, skipping i
	if j >= i {
		j++
	}
	u.swapCells(i, j)
}

// layoutGrid is the Live screen's grid view: the header with the layout
// switch, then the live cells.
func (u *UI) layoutGrid(gtx layout.Context) layout.Dimensions {
	g := &u.grid
	if next := u.gridTick(); !next.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: next})
	}
	for i := range g.cells {
		if g.head[i].Clicked(gtx) {
			u.openGridPicker(i)
		}
		if g.more[i].Clicked(gtx) {
			i := i
			u.openMenu(&g.more[i], u.cellMenuItems(i), func(k int) { u.pickCellMenu(i, k) }, TipBelow)
		}
		if g.expand[i].Clicked(gtx) {
			u.OpenCamera(g.cells[i].DeviceID)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}
	}
	u.gridKeys(gtx)
	header := func(gtx layout.Context) layout.Dimensions {
		return u.liveHeader(gtx, func(gtx layout.Context) layout.Dimensions {
			sel := map[int]int{1: 0, 4: 1, 9: 2}[u.gridLayout()]
			d, p := u.segmented(gtx, &g.layouts, []string{"1", "4", "9"}, nil, sel)
			if p >= 0 && p != sel {
				u.setGridLayout(gridLayouts[p])
			}
			return d
		})
	}
	if len(g.cells) == 0 {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(header),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return u.emptyState(gtx, icGrid, "No cameras on this account", "", nil, "")
			}),
		)
	}
	w := widthDp(gtx)
	compact := widthClass(w) == WCompact
	pad := screenPad(w)
	headH := 0
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			d := header(gtx)
			headH = d.Size.Y
			return d
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			g.origin = u.contentOrigin.Add(image.Pt(gtx.Dp(pad), headH))
			if compact {
				g.drag = -1
				g.list.Axis = layout.Vertical
				return material.List(u.th, &g.list).Layout(gtx, len(g.cells), func(gtx layout.Context, i int) layout.Dimensions {
					return layout.Inset{Left: pad, Right: pad, Bottom: gap3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						w := gtx.Constraints.Max.X
						gtx.Constraints = layout.Exact(image.Pt(w, w*9/16+gtx.Dp(gridHeadDp))) // keep the video 16:9
						return u.gridCell(gtx, i, false)
					})
				})
			}
			return u.layoutGridCells(gtx, pad)
		}),
	)
}

// gridKeys swaps the focused cell with its neighbour on Ctrl+arrow; the
// focus follows the camera.
func (u *UI) gridKeys(gtx layout.Context) {
	g := &u.grid
	cols := gridColumns(u.gridLayout(), widthClass(widthDp(gtx)) == WCompact)
	for i := range g.cells {
		b := &g.head[i]
		for {
			ev, ok := gtx.Event(
				key.Filter{Focus: b, Name: key.NameLeftArrow, Required: key.ModShortcut}, key.Filter{Focus: b, Name: key.NameRightArrow, Required: key.ModShortcut},
				key.Filter{Focus: b, Name: key.NameUpArrow, Required: key.ModShortcut}, key.Filter{Focus: b, Name: key.NameDownArrow, Required: key.ModShortcut},
			)
			if !ok {
				break
			}
			e, ok := ev.(key.Event)
			if !ok || e.State != key.Press {
				continue
			}
			j := map[key.Name]int{key.NameLeftArrow: i - 1, key.NameRightArrow: i + 1, key.NameUpArrow: i - cols, key.NameDownArrow: i + cols}[e.Name]
			if j < 0 || j >= len(g.cells) {
				continue
			}
			u.swapCells(i, j)
			u.kbd = true
			gtx.Execute(key.FocusCmd{Tag: &g.head[j]})
		}
	}
}

func itoa(n int) string { return fmt.Sprint(n) }

// layoutGridCells lays the cells out in the layout's columns and handles
// dragging a cell's name bar onto another cell.
func (u *UI) layoutGridCells(gtx layout.Context, padDp unit.Dp) layout.Dimensions {
	g := &u.grid
	size := gtx.Constraints.Max
	pad, gap := gtx.Dp(padDp), gtx.Dp(gap3)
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

const gridHeadDp = 40

// gridCell is one live cell: header (name ▾, status, menu, open) above the
// video. A draggable cell's header can be dragged onto another cell.
func (u *UI) gridCell(gtx layout.Context, i int, draggable bool) layout.Dimensions {
	g := &u.grid
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	cl := clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(rCard)).Push(gtx.Ops)
	headR, vidR := gridCellRects(size, gtx.Dp(gridHeadDp))
	paint.FillShape(gtx.Ops, colSurface2, clip.Rect(headR).Op())
	paint.FillShape(gtx.Ops, colBlack, clip.Rect(vidR).Op())
	var f Feed
	if i < len(g.feeds) {
		f = g.feeds[i]
	}
	vid := gtx
	vid.Constraints = layout.Exact(vidR.Size())
	layoutAt(vid, vidR.Min, func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		if f == nil {
			return layout.Center.Layout(gtx, u.text(tsCaption, colTextMuted, "Starting…").Layout)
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
	layout.Inset{Left: gap1, Right: gap1}.Layout(head, func(gtx layout.Context) layout.Dimensions {
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						d := u.cellName(gtx, i)
						u.menuAnchor(gtx, &g.head[i], d.Size)
						return d
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if f == nil || size.X < gtx.Dp(260) {
						return layout.Dimensions{}
					}
					st, ok := camStatus(f, u.d.Now())
					if !ok {
						return layout.Dimensions{}
					}
					return layout.Inset{Right: gap1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.statusChip(gtx, st) })
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					d := u.iconBtn(gtx, &g.more[i], icMore, "More", IconOpts{Size: 32})
					u.menuAnchor(gtx, &g.more[i], d.Size)
					return d
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.iconBtn(gtx, &g.expand[i], icExpand, "Open camera", IconOpts{Size: 32})
				}),
			)
		})
	})
	hdr.Pop()
	cl.Pop()
	return layout.Dimensions{Size: size}
}

// cellName is the camera name with a chevron: it opens the picker.
func (u *UI) cellName(gtx layout.Context, i int) layout.Dimensions {
	g := &u.grid
	b := &g.head[i]
	return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semanticButton(gtx, "Camera in cell "+itoa(i+1)+": "+g.cells[i].Name())
		gtx.Constraints.Min = image.Pt(0, gtx.Dp(32))
		m := op.Record(gtx.Ops)
		d := layout.Inset{Left: gap2, Right: gap1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.text(tsLabel, colText, g.cells[i].Name()).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(20), gtx.Dp(20)))
						return icDropDown.Layout(gtx, colTextMuted)
					}),
				)
			})
		})
		c := m.Stop()
		if b.Hovered() {
			paint.FillShape(gtx.Ops, colSurface3, clip.UniformRRect(image.Rectangle{Max: d.Size}, gtx.Dp(rControl)).Op(gtx.Ops))
		}
		c.Add(gtx.Ops)
		u.focusRing(gtx, b, d.Size, rControl)
		return d
	})
}
