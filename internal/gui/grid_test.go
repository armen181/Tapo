package gui

import (
	"image"
	"image/color"
	"slices"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/armen181/Tapo/internal/relay"
	"github.com/armen181/Tapo/internal/tapo"
	"github.com/armen181/Tapo/internal/video"
)

func cams(ids ...string) []tapo.Device {
	var out []tapo.Device
	for _, id := range ids {
		out = append(out, tapo.Device{DeviceID: id, DeviceType: "SMART.IPCAMERA", Alias: id})
	}
	return out
}

func ids(ds []tapo.Device) []string {
	var out []string
	for _, d := range ds {
		out = append(out, d.DeviceID)
	}
	return out
}

func TestGridCells(t *testing.T) {
	got := ids(gridCells(cams("c1", "c2", "c3", "c4", "c5", "c6"), []string{"c3", "gone", "c1"}, 4))
	if want := []string{"c3", "c2", "c1", "c4"}; !slices.Equal(got, want) {
		t.Fatalf("cells = %v, want %v", got, want)
	}
	if got := ids(gridCells(cams("c1", "c2", "c3", "c4", "c5"), nil, 4)); !slices.Equal(got, []string{"c1", "c2", "c3", "c4"}) {
		t.Fatalf("defaults = %v", got)
	}
}

func TestGridCells_FewCameras(t *testing.T) {
	if got := gridCells(cams("c1", "c2"), nil, 4); len(got) != 2 {
		t.Fatalf("cells = %v", ids(got))
	}
}

func TestGridStartDelay(t *testing.T) {
	for i, want := range []time.Duration{0, 1500 * time.Millisecond, 3 * time.Second, 4500 * time.Millisecond} {
		if got := gridStartDelay(i); got != want {
			t.Errorf("gridStartDelay(%d) = %v, want %v", i, got, want)
		}
	}
}

// clock is a settable time source.
type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }

func gridUI(t *testing.T) (*UI, *fakeAccount, *fakeFeeds, *clock) {
	t.Helper()
	u, a, feeds := signedInUI(t, 6)
	c := &clock{t: time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)}
	u.d.Now = c.now
	return u, a, feeds, c
}

func TestGrid_AcquireStaggered(t *testing.T) {
	u, a, feeds, c := gridUI(t)
	u.ShowGrid()
	frame(u, 1280, 800)
	if acq, _ := feeds.feed(a.cams[0].DeviceID).counts(); acq != 1 {
		t.Fatalf("cell 0 acquired %d", acq)
	}
	if acq, _ := feeds.feed(a.cams[3].DeviceID).counts(); acq != 0 {
		t.Fatal("cell 3 started without waiting")
	}
	c.advance(4500 * time.Millisecond)
	frame(u, 1280, 800)
	for _, d := range a.cams[:4] {
		if acq, _ := feeds.feed(d.DeviceID).counts(); acq != 1 {
			t.Fatalf("%s acquired %d", d.Alias, acq)
		}
	}
}

func TestGrid_LeaveReleasesAll(t *testing.T) {
	u, a, feeds, c := gridUI(t)
	u.ShowGrid()
	c.advance(2 * time.Second)
	frame(u, 1280, 800)
	u.ShowCameras()
	c.advance(5 * time.Second)
	frame(u, 1280, 800)
	for i, d := range a.cams[:4] {
		acq, rel := feeds.feed(d.DeviceID).counts()
		want := 1
		if i >= 2 {
			want = 0
		}
		if acq != want || rel != want {
			t.Fatalf("%s: acquired %d released %d, want %d/%d", d.Alias, acq, rel, want, want)
		}
	}
}

func TestGrid_PickCamera(t *testing.T) {
	u, a, feeds, c := gridUI(t)
	u.ShowGrid()
	c.advance(2 * time.Second)
	frame(u, 1280, 800)
	pick := a.cams[5]
	u.pickGridCamera(1, pick.DeviceID)
	u.Drain()
	if _, rel := feeds.feed(a.cams[1].DeviceID).counts(); rel != 1 {
		t.Fatalf("old cell-1 feed released %d", rel)
	}
	if acq, _ := feeds.feed(pick.DeviceID).counts(); acq != 1 {
		t.Fatalf("picked feed acquired %d", acq)
	}
	if u.d.Settings.Grid[1] != pick.DeviceID {
		t.Fatalf("settings grid = %v", u.d.Settings.Grid)
	}
	if got := LoadSettings(u.d.Settings.path).Grid; len(got) < 2 || got[1] != pick.DeviceID {
		t.Fatalf("saved grid = %v", got)
	}
}

func TestScreens_Grid(t *testing.T) {
	u, a, feeds, c := gridUI(t)
	tints := []color.RGBA{{220, 120, 60, 255}, {60, 160, 220, 255}, {0, 0, 0, 0}, {120, 200, 90, 255}}
	for i, d := range a.cams[:4] {
		f := feeds.feed(d.DeviceID)
		if i == 2 {
			f.status = video.Status{State: video.Failed, Err: errOffline, RetryAt: c.t.Add(8 * time.Second)}
			continue
		}
		f.frame, f.status = testPicture(640, 360, tints[i]), video.Status{State: video.Playing}
	}
	u.ShowGrid()
	c.advance(5 * time.Second)
	shoot(t, u, 1280, 800, "grid-1280")
	shoot(t, u, 400, 800, "grid-400")
	u.openGridPicker(1)
	shoot(t, u, 1280, 800, "grid-picker")
}

func TestContainRect_Letterboxes(t *testing.T) {
	if r := containRect(image.Pt(1280, 720), image.Pt(600, 400)); r != image.Rect(0, 31, 600, 369) {
		t.Fatalf("16:9 in 600×400 at %v, want centred bars above and below", r)
	}
	if r := containRect(image.Pt(1280, 720), image.Pt(800, 300)); r.Dy() != 300 || r.Min.X <= 0 {
		t.Fatalf("16:9 in 800×300 at %v, want bars at the sides", r)
	}
}

func TestGridCells_Layouts(t *testing.T) {
	all := cams("c1", "c2", "c3", "c4", "c5", "c6", "c7", "c8", "c9", "c10", "c11", "c12")
	if got := ids(gridCells(all, nil, 9)); !slices.Equal(got, []string{"c1", "c2", "c3", "c4", "c5", "c6", "c7", "c8", "c9"}) {
		t.Fatalf("9 cells = %v", got)
	}
	if got := gridCells(all, nil, 1); len(got) != 1 {
		t.Fatalf("1 cell = %v", ids(got))
	}
	got := ids(gridCells(all, []string{"c12", "c11"}, 9))
	if got[0] != "c12" || got[1] != "c11" || len(got) != 9 {
		t.Fatalf("saved cells not kept: %v", got)
	}
}

func gridUIN(t *testing.T, cams int) (*UI, *fakeAccount, *fakeFeeds, *clock) {
	t.Helper()
	u, a, feeds := signedInUI(t, cams)
	c := &clock{t: time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)}
	u.d.Now = c.now
	return u, a, feeds, c
}

func TestGridColumns(t *testing.T) {
	for _, c := range []struct {
		n       int
		compact bool
		want    int
	}{{1, false, 1}, {4, false, 2}, {9, false, 3}, {9, true, 1}} {
		if got := gridColumns(c.n, c.compact); got != c.want {
			t.Errorf("gridColumns(%d, %v) = %d, want %d", c.n, c.compact, got, c.want)
		}
	}
}

func TestGridRects_CellAt(t *testing.T) {
	rects := gridRects(image.Pt(1000, 600), 9, 3, 10)
	if len(rects) != 9 || rects[0] != image.Rect(0, 0, 326, 193) || rects[8].Max != image.Pt(1000, 600) {
		t.Fatalf("rects %v", rects)
	}
	if got := cellAt(rects, image.Pt(500, 300)); got != 4 {
		t.Fatalf("centre is cell %d, want 4", got)
	}
	if got := cellAt(rects, image.Pt(331, 300)); got != -1 {
		t.Fatalf("the gap is cell %d, want -1", got)
	}
}

func TestGridLayout_Switch(t *testing.T) {
	u, a, feeds, c := gridUIN(t, 12)
	u.ShowGrid()
	c.advance(5 * time.Second)
	frame(u, 1280, 800) // the 4 cells run
	u.setGridLayout(9)
	c.advance(6 * time.Second)
	frame(u, 1280, 800)
	u.Drain()
	for i, d := range a.cams[:9] {
		acq, rel := feeds.feed(d.DeviceID).counts()
		if acq != 1 || rel != 0 {
			t.Fatalf("cell %d (%s): acquired %d released %d, want 1/0", i, d.Alias, acq, rel)
		}
	}
	if got := LoadSettings(u.d.Settings.path).GridLayout; got != 9 {
		t.Fatalf("saved layout %d", got)
	}
	u.setGridLayout(1)
	u.Drain()
	released := 0
	for _, d := range a.cams[:9] {
		_, rel := feeds.feed(d.DeviceID).counts()
		released += rel
	}
	if _, rel := feeds.feed(a.cams[0].DeviceID).counts(); rel != 0 || released != 8 {
		t.Fatalf("to 1 cell: released %d (cell 0 %d), want 8 (0)", released, rel)
	}
	if got := LoadSettings(u.d.Settings.path); got.GridLayout != 1 || len(got.Grid) != 9 {
		t.Fatalf("saved %+v: want layout 1 and the 9-cell arrangement kept", got)
	}
}

func TestGridLayout_NineUsesSD(t *testing.T) {
	u, a, feeds, c := gridUIN(t, 12)
	u.d.Settings.GridLayout = 9
	u.ShowGrid()
	c.advance(15 * time.Second)
	frame(u, 1280, 800)
	for _, d := range a.cams[:9] {
		f := feeds.feed(d.DeviceID)
		if acq, _ := f.counts(); acq != 1 {
			t.Fatalf("%s acquired %d", d.Alias, acq)
		}
		for _, q := range f.qualities {
			if q != relay.QualitySD {
				t.Fatalf("%s requested %v", d.Alias, q)
			}
		}
	}
}

func TestGridSwap(t *testing.T) {
	u, a, feeds, c := gridUI(t)
	u.ShowGrid()
	c.advance(5 * time.Second)
	frame(u, 1280, 800)
	u.swapCells(0, 3)
	u.Drain()
	if u.grid.cells[0].DeviceID != a.cams[3].DeviceID || u.grid.cells[3].DeviceID != a.cams[0].DeviceID {
		t.Fatalf("cells %v", ids(u.grid.cells))
	}
	for _, d := range a.cams[:4] {
		if acq, rel := feeds.feed(d.DeviceID).counts(); acq != 1 || rel != 0 {
			t.Fatalf("%s: acquired %d released %d", d.Alias, acq, rel)
		}
	}
	want := []string{a.cams[3].DeviceID, a.cams[1].DeviceID, a.cams[2].DeviceID, a.cams[0].DeviceID}
	if got := LoadSettings(u.d.Settings.path).Grid; !slices.Equal(got[:4], want) {
		t.Fatalf("saved grid %v, want %v", got, want)
	}
}

func TestGridPickExistingSwaps(t *testing.T) {
	u, a, feeds, c := gridUI(t)
	u.ShowGrid()
	c.advance(5 * time.Second)
	frame(u, 1280, 800)
	u.openGridPicker(0)
	u.chooseMenu(2) // the third camera, shown in cell 2
	got := ids(u.grid.cells)
	if got[0] != a.cams[2].DeviceID || got[2] != a.cams[0].DeviceID || u.gridPickerOpen() != -1 {
		t.Fatalf("cells %v open %d", got, u.gridPickerOpen())
	}
	for _, d := range a.cams[:4] {
		if acq, rel := feeds.feed(d.DeviceID).counts(); acq != 1 || rel != 0 {
			t.Fatalf("%s: acquired %d released %d", d.Alias, acq, rel)
		}
	}
}

func TestGrid_EscClosesPicker(t *testing.T) {
	u, _, _, _ := gridUI(t)
	u.ShowGrid()
	u.openGridPicker(1)
	u.escape()
	if u.gridPickerOpen() != -1 || u.Screen() != ScreenGrid {
		t.Fatalf("open %d screen %v", u.gridPickerOpen(), u.Screen())
	}
}

func TestScreens_GridLayouts(t *testing.T) {
	u, a, feeds, c := gridUIN(t, 12)
	tints := []color.RGBA{{220, 120, 60, 255}, {60, 160, 220, 255}, {120, 200, 90, 255}, {200, 80, 160, 255}}
	for i, d := range a.cams[:9] {
		f := feeds.feed(d.DeviceID)
		if i == 2 {
			f.status = video.Status{State: video.Failed, Err: errOffline, RetryAt: c.t.Add(8 * time.Second)}
			continue
		}
		f.frame, f.status = testPicture(640, 360, tints[i%len(tints)]), video.Status{State: video.Playing}
	}
	u.ShowGrid()
	for _, n := range []int{1, 4, 9} {
		u.setGridLayout(n)
		c.advance(15 * time.Second)
		shoot(t, u, 1280, 800, "grid-layout-"+itoa(n))
	}
	shoot(t, u, 400, 800, "grid-layout-9-400")
	u.grid.drag, u.grid.dragPos = 0, image.Pt(700, 430)
	shoot(t, u, 1280, 800, "grid-drag")
}

func TestGrid_PickerIsMenu(t *testing.T) {
	u, a, _, c := gridUI(t)
	u.ShowGrid()
	c.advance(5 * time.Second)
	frame(u, 1280, 800)
	u.openGridPicker(1)
	if u.gridPickerOpen() != 1 || len(u.menu.items) != len(a.cams) {
		t.Fatalf("open %d items %d", u.gridPickerOpen(), len(u.menu.items))
	}
	for k, it := range u.menu.items {
		if it.Selected != (a.cams[k].DeviceID == u.grid.cells[1].DeviceID) || it.Label != a.cams[k].Name() {
			t.Fatalf("item %d %+v", k, it)
		}
	}
	u.chooseMenu(len(a.cams) - 1) // a camera not shown yet
	if u.grid.cells[1].DeviceID != a.cams[len(a.cams)-1].DeviceID {
		t.Fatalf("cell 1 shows %s", u.grid.cells[1].DeviceID)
	}
}

func TestGrid_SwapWithMenu(t *testing.T) {
	u, _, _, c := gridUI(t)
	u.ShowGrid()
	c.advance(5 * time.Second)
	frame(u, 1280, 800)
	before := ids(u.grid.cells)
	items := u.cellMenuItems(0)
	if items[0].Label != "Open camera" || items[2].Label != "Swap with "+u.grid.cells[2].Name() || len(items) != len(u.grid.cells) {
		t.Fatalf("items %+v", items)
	}
	u.pickCellMenu(0, 2) // the item for cell 2
	if got := ids(u.grid.cells); got[0] != before[2] || got[2] != before[0] {
		t.Fatalf("cells %v, want 0 and 2 swapped from %v", got, before)
	}
	u.pickCellMenu(1, 0) // Open camera
	if u.Screen() != ScreenCamera || u.cameraID != before[1] {
		t.Fatalf("screen %v camera %s", u.Screen(), u.cameraID)
	}
}

func TestGrid_CtrlArrowSwaps(t *testing.T) {
	u, _, _, c := gridUI(t)
	u.ShowGrid()
	c.advance(5 * time.Second)
	var x routed
	x.frame(u, 1280, 800)
	for i := 0; i < 20 && u.ringTag != &u.grid.head[0]; i++ {
		x.r.MoveFocus(key.FocusForward)
		x.frame(u, 1280, 800)
	}
	if u.ringTag != &u.grid.head[0] {
		t.Fatalf("Tab never reached cell 0's name (ring on %v)", u.ringTag)
	}
	before := ids(u.grid.cells)
	x.key(key.NameRightArrow, key.ModShortcut)
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if got := ids(u.grid.cells); got[0] != before[1] || got[1] != before[0] {
		t.Fatalf("cells %v, want 0 and 1 swapped from %v", got, before)
	}
	if u.ringTag != &u.grid.head[1] {
		t.Fatalf("focus must follow the moved camera to cell 1 (ring on %v)", u.ringTag)
	}
	x.key(key.NameDownArrow, key.ModShortcut) // 2×2: cell 1 → cell 3
	x.frame(u, 1280, 800)
	if got := ids(u.grid.cells); got[3] != before[0] {
		t.Fatalf("cells %v: Ctrl+Down moved it to cell 3", got)
	}
}
