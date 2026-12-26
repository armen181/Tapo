package gui

import (
	"fmt"
	"image"
	"image/color"
	"time"

	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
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

const gridMax = 9 // the largest layout, 3x3

type gridView struct {
	cells   []tapo.Device
	feeds   []Feed                    // acquired feed per cell; nil until its start is due
	starts  []time.Time               // when each cell's feed is due to start
	head    [gridMax]widget.Clickable // the name: opens the camera picker
	more    [gridMax]widget.Clickable // the cell menu (open, swap with …)
	expand  [gridMax]widget.Clickable
	tryNow  [gridMax]widget.Clickable // Try now on a failed or offline cell
	videos  [gridMax]imgCache
	drags   [gridMax]gesture.Drag // drag a cell's name bar to swap cells
	layouts Segmented             // the 1 / 4 / 9 switch
	drag    int                   // cell being dragged, -1 when none
	dragPos image.Point           // the pointer while dragging (grid-area coordinates)
	rects   []image.Rectangle     // cell rectangles (grid-area coordinates)
	list    widget.List
	origin  image.Point // the grid area's top left in the window, last frame (tests)

	pill     [gridMax]fade      // each cell's name pill
	hover    [gridMax]bool      // the pointer is over the cell
	hoverTag [gridMax]bool      // the cells' hover areas
	leftAt   [gridMax]time.Time // when the pointer left each cell
	backs    [gridMax]backdrop  // the blurred picture behind each pill
	anims    map[string]*cellAnim
	dragFrom image.Point            // where a drag began (grid-area coordinates)
	clicks   [gridMax]gesture.Click // a double-click opens the cell's camera
	area     image.Point            // the cells' area last frame: a resize snaps the cells
}

// cellAnim moves a camera's cell to its place in the layout (layout
// changes and swaps animate).
type cellAnim struct{ x, y, w, h spring }

func (g *gridView) anim(id string) *cellAnim {
	if g.anims == nil {
		g.anims = map[string]*cellAnim{}
	}
	a, ok := g.anims[id]
	if !ok {
		a = &cellAnim{}
		g.anims[id] = a
	}
	return a
}

// pillHold is how long a cell's pill stays after the pointer leaves.
const pillHold = 3 * time.Second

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
		u.openCameraFrom(g.cells[i].DeviceID)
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
			u.openCameraFrom(g.cells[i].DeviceID)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}
	}
	u.gridKeys(gtx)
	header := func(gtx layout.Context) layout.Dimensions {
		return u.liveHeader(gtx, func(gtx layout.Context) layout.Dimensions {
			sel := map[int]int{1: 0, 4: 1, 9: 2}[u.gridLayout()]
			g.layouts.IconOnly = true // grid glyphs; the labels are the tooltips
			d, p := u.segmented(gtx, &g.layouts, []string{"1 camera", "4 cameras", "9 cameras"}, []*Icon{icGrid1, icGrid, icGrid9}, sel)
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
				return u.scrollList(gtx, &g.list, len(g.cells), func(gtx layout.Context, i int) layout.Dimensions {
					return layout.Inset{Left: pad, Right: pad, Bottom: gap3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						w := gtx.Constraints.Max.X
						gtx.Constraints = layout.Exact(image.Pt(w, w*9/16)) // keep the video 16:9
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
			u.focusTo(gtx, &g.head[j])
		}
	}
}

func itoa(n int) string { return fmt.Sprint(n) }

// layoutGridCells lays the cells out in the layout's columns, each moving
// to its place with a spring, and handles dragging a cell onto another.
func (u *UI) layoutGridCells(gtx layout.Context, padDp unit.Dp) layout.Dimensions {
	g := &u.grid
	size := gtx.Constraints.Max
	pad, gap := gtx.Dp(padDp), gtx.Dp(6)
	area := image.Pt(size.X-2*pad, size.Y-pad)
	g.rects = gridRects(area, len(g.cells), gridColumns(u.gridLayout(), false), gap)
	defer op.Offset(image.Pt(pad, 0)).Push(gtx.Ops).Pop()
	u.handleGridDrags(gtx)
	reduce := u.reduceMotion()
	resized := g.area != area // a window or sidebar resize: the cells follow at once
	g.area = area
	target := -1 // the cell a drag hovers: it moves into the dragged cell's slot (a preview of the swap)
	if g.drag >= 0 && g.drag < len(g.rects) {
		if t := cellAt(g.rects, g.dragPos); t >= 0 && t != g.drag {
			target = t
		}
	}
	drawn := make([]image.Rectangle, len(g.rects))
	for i, r := range g.rects {
		if i >= len(g.cells) {
			break
		}
		want := r
		if i == target {
			want = g.rects[g.drag]
		}
		a := g.anim(g.cells[i].DeviceID)
		if resized {
			a.x.snap(float32(want.Min.X))
			a.y.snap(float32(want.Min.Y))
			a.w.snap(float32(want.Dx()))
			a.h.snap(float32(want.Dy()))
		}
		a.x.set(float32(want.Min.X))
		a.y.set(float32(want.Min.Y))
		a.w.set(float32(want.Dx()))
		a.h.set(float32(want.Dy()))
		x, y := a.x.value(gtx, springSmooth, reduce), a.y.value(gtx, springSmooth, reduce)
		w, h := a.w.value(gtx, springSmooth, reduce), a.h.value(gtx, springSmooth, reduce)
		drawn[i] = image.Rect(int(x+0.5), int(y+0.5), int(x+w+0.5), int(y+h+0.5))
		if i == g.drag {
			// Its slot shows a placeholder; the cell is drawn last, lifted.
			// Its drag keeps listening where the cell is in the layout, so
			// the pointer positions stay in grid terms.
			if target < 0 {
				rr := clip.UniformRRect(r, gtx.Dp(rGroup))
				paint.FillShape(gtx.Ops, colControl, rr.Op(gtx.Ops))
				paint.FillShape(gtx.Ops, colControlEdge, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(max(1, gtx.Dp(1)))}.Op())
			}
			st := clip.Rect(r).Push(gtx.Ops)
			g.drags[i].Add(gtx.Ops)
			st.Pop()
			continue
		}
		c := gtx
		c.Constraints = layout.Exact(drawn[i].Size())
		layoutAt(c, drawn[i].Min, func(gtx layout.Context) layout.Dimensions {
			return u.gridCell(gtx, i, true)
		})
	}
	if i := g.drag; i >= 0 && i < len(g.cells) {
		if t := cellAt(g.rects, g.dragPos); t >= 0 && t != i {
			rr := clip.UniformRRect(g.rects[t].Inset(-gtx.Dp(3)), gtx.Dp(rGroup)+gtx.Dp(3))
			paint.FillShape(gtx.Ops, colFocus, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(3))}.Op())
		}
		r := g.rects[i].Add(g.dragPos.Sub(g.dragFrom))
		off := op.Offset(r.Min).Push(gtx.Ops)
		u.shadow(gtx, r.Size(), rGroup, u.shadowLg())
		m := op.Record(gtx.Ops)
		c := gtx
		c.Constraints = layout.Exact(r.Size())
		u.gridCell(c.Disabled(), i, false)
		scaledCall(gtx, m.Stop(), r.Size(), 1.03)
		off.Pop()
	}
	return layout.Dimensions{Size: size}
}

// handleGridDrags follows a drag of a cell and swaps the cells when it is
// dropped on another one.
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
			case pointer.Press:
				g.dragFrom = pos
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

// gridCell is one live cell: the video filling it (letterboxed), and a
// glass pill at the bottom left with the status, the name (it opens the
// camera picker), the cell menu and Open. The pill shows while the pointer
// is over the cell (and 3 s after), while the keyboard is in use, and
// while there's no picture; the whole cell drags onto another.
func (u *UI) gridCell(gtx layout.Context, i int, draggable bool) layout.Dimensions {
	g := &u.grid
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &g.hoverTag[i], Kinds: pointer.Enter | pointer.Leave | pointer.Move})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			switch e.Kind {
			case pointer.Enter, pointer.Move:
				g.hover[i] = true
			case pointer.Leave:
				if g.hover[i] {
					g.leftAt[i] = gtx.Now
				}
				g.hover[i] = false
			}
		}
	}
	cl := clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(rGroup)).Push(gtx.Ops)
	paint.FillShape(gtx.Ops, colBlack, clip.Rect{Max: size}.Op())
	var f Feed
	if i < len(g.feeds) {
		f = g.feeds[i]
	}
	if draggable {
		for {
			e, ok := g.clicks[i].Update(gtx.Source)
			if !ok {
				break
			}
			if e.Kind == gesture.KindClick && e.NumClicks == 2 && i < len(g.cells) {
				id := g.cells[i].DeviceID
				defer u.openCameraFrom(id) // after the cell is drawn
			}
		}
		st := clip.Rect{Max: size}.Push(gtx.Ops)
		g.drags[i].Add(gtx.Ops)
		g.clicks[i].Add(gtx.Ops)
		pointer.CursorGrab.Add(gtx.Ops)
		st.Pop()
	}
	var img *image.RGBA
	vrect := image.Rectangle{}
	id := g.cells[i].DeviceID
	if f == nil {
		if op, ok := u.posterFor(id); ok { // its last picture, dimmed, until it starts
			widget.Image{Src: op, Fit: widget.Contain, Position: layout.Center}.Layout(gtx)
			paint.FillShape(gtx.Ops, colScrim, clip.Rect{Max: size}.Op())
		}
		layout.Center.Layout(gtx, u.text(tsCaption, rgb(0xAEAEB2), "Starting…").Layout)
	} else {
		if img = f.Frame(); img != nil {
			widget.Image{Src: g.videos[i].get(img), Fit: widget.Contain, Position: layout.Center}.Layout(gtx)
			vrect = containRect(img.Bounds().Size(), size)
		}
		st := f.Status()
		av, since := f.Availability()
		poster := img != nil
		if !poster && st.State != video.Playing {
			if av == video.Offline {
				poster = u.grayPoster(gtx, id)
			} else if op, ok := u.posterFor(id); ok {
				widget.Image{Src: op, Fit: widget.Contain, Position: layout.Center}.Layout(gtx)
				poster = true
			}
		}
		vs := videoState{st: st, avail: av, since: since, hasPic: poster, small: true}
		if r, ok := f.(retrier); ok && size.X >= gtx.Dp(200) {
			vs.retryBtn, vs.retry = &g.tryNow[i], r.RetryNow
		}
		u.videoOverlay(gtx, vs)
	}
	// The pill.
	menuOpen := u.menu.owner == &g.head[i] || u.menu.owner == &g.more[i] || u.menu.ctx == &g.head[i]
	recent := !g.leftAt[i].IsZero() && gtx.Now.Sub(g.leftAt[i]) < pillHold
	show := g.hover[i] || u.kbd || img == nil || menuOpen || recent || g.drag == i
	if recent && !g.hover[i] && !u.kbd {
		gtx.Execute(op.InvalidateCmd{At: g.leftAt[i].Add(pillHold)})
	}
	g.pill[i].set(show, gtx.Now)
	if v := g.pill[i].value(gtx, 200*time.Millisecond, u.reduceMotion()); v > 0 {
		mg := gtx.Dp(gap2)
		ph := gtx.Dp(36)
		at := image.Pt(mg, size.Y-mg-ph)
		if show && img != nil {
			g.backs[i].update(img, gtx.Now)
		}
		pg := gtx
		if !show {
			pg = gtx.Disabled()
		}
		pg.Constraints = layout.Constraints{Max: image.Pt(size.X-2*mg, ph)}
		off := op.Offset(at).Push(gtx.Ops)
		opa := paint.PushOpacity(gtx.Ops, v)
		var pp pointer.PassStack
		if !show {
			pp = pointer.PassOp{}.Push(gtx.Ops)
		}
		u.toolbarGroup(pg, true, &g.backs[i], vrect.Sub(at),
			func(gtx layout.Context) layout.Dimensions {
				btns := gtx.Dp(32 + 4) // Open, and the insets
				if size.X >= gtx.Dp(200) {
					btns += gtx.Dp(32) // More
				}
				gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-btns, gtx.Dp(48))
				d := u.cellName(gtx, i, f)
				u.menuAnchor(gtx, &g.head[i], d.Size)
				return d
			},
			func(gtx layout.Context) layout.Dimensions {
				if size.X < gtx.Dp(200) {
					return layout.Dimensions{}
				}
				d := u.iconBtn(gtx, &g.more[i], icMore, "More", IconOpts{Size: 32, OnVideo: true, Plain: true})
				u.menuAnchor(gtx, &g.more[i], d.Size)
				return d
			},
			func(gtx layout.Context) layout.Dimensions {
				return u.iconBtn(gtx, &g.expand[i], icExpand, "Open camera", IconOpts{Size: 32, OnVideo: true, Plain: true})
			},
		)
		if !show {
			pp.Pop()
		}
		opa.Pop()
		off.Pop()
	}
	cl.Pop()
	// Right-click anywhere on the cell: the cell menu.
	items := u.cellMenuItems(i)
	u.contextMenu(gtx, &g.head[i], size, func() []MenuItem { return items }, func(k int) { u.pickCellMenu(i, k) })
	// Hover: a pass-through area over the whole cell.
	st := clip.Rect{Max: size}.Push(gtx.Ops)
	ps := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &g.hoverTag[i])
	ps.Pop()
	st.Pop()
	return layout.Dimensions{Size: size}
}

// containRect is where a picture of size pic is drawn to fit in box
// (letterboxed, centred).
func containRect(pic, box image.Point) image.Rectangle {
	if pic.X <= 0 || pic.Y <= 0 {
		return image.Rectangle{Max: box}
	}
	s := min(float64(box.X)/float64(pic.X), float64(box.Y)/float64(pic.Y))
	w, h := int(float64(pic.X)*s+0.5), int(float64(pic.Y)*s+0.5)
	x, y := (box.X-w)/2, (box.Y-h)/2
	return image.Rect(x, y, x+w, y+h)
}

// cellName is the status dot, the camera name and a chevron: it opens the
// camera picker.
func (u *UI) cellName(gtx layout.Context, i int, f Feed) layout.Dimensions {
	g := &u.grid
	b := &g.head[i]
	a := u.anim(b)
	return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		a.Hover.set(b.Hovered(), gtx.Now)
		hv := a.Hover.value(gtx, hoverDur, u.reduceMotion())
		semanticButton(gtx, "Camera in cell "+itoa(i+1)+": "+g.cells[i].Name())
		gtx.Constraints.Min = image.Pt(0, gtx.Dp(32))
		dot := rgb(0x8E8E93)
		if f != nil {
			if st, ok := camStatus(f, u.d.Now()); ok {
				dot = st.Color
				if st.Color == colLive {
					dot = darkPalette.Live
				}
			}
		}
		m := op.Record(gtx.Ops)
		nameMax := gtx.Constraints.Max.X - gtx.Dp(10+6) - gtx.Dp(14) - gtx.Dp(17) // insets, dot, chevron
		d := layout.Inset{Left: 10, Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						s := gtx.Dp(7)
						paint.FillShape(gtx.Ops, dot, clip.Ellipse{Max: image.Pt(s, s)}.Op(gtx.Ops))
						return layout.Dimensions{Size: image.Pt(s+gtx.Dp(7), s)}
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Max.X = max(nameMax, gtx.Dp(24))
						return u.text(tsCallout, rgb(0xFFFFFF), g.cells[i].Name()).Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.icon(gtx, icDropDown, 14, rgb(0xD1D1D6), false)
						})
					}),
				)
			})
		})
		c := m.Stop()
		if hv > 0 {
			paint.FillShape(gtx.Ops, color.NRGBA{255, 255, 255, uint8(38 * hv)}, clip.UniformRRect(image.Rectangle{Max: d.Size}, d.Size.Y/2).Op(gtx.Ops))
		}
		c.Add(gtx.Ops)
		u.focusRing(gtx, b, d.Size, unit.Dp(float32(d.Size.Y)/2/gtx.Metric.PxPerDp))
		return d
	})
}
