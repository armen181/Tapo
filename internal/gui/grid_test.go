package gui

import (
	"image"
	"image/color"
	"slices"
	"testing"
	"time"

	"tapo-go/internal/tapo"
	"tapo-go/internal/video"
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
	u.grid.open = 1
	shoot(t, u, 1280, 800, "grid-picker")
}

func TestGridCellRects_VideoBelowHeader(t *testing.T) {
	head, vid := gridCellRects(image.Pt(600, 400), 36)
	if head != image.Rect(0, 0, 600, 36) || vid != image.Rect(0, 36, 600, 400) {
		t.Fatalf("header %v video %v: the header must not cover the picture (camera clock overlay)", head, vid)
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
