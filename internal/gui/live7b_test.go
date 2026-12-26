package gui

import (
	"image"
	"image/color"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/armen181/Tapo/internal/video"
)

// tileBounds is a camera tile's rectangle (the sidebar has a row with the
// same label).
func tileBounds(t *testing.T, x *routed, u *UI, name string) image.Rectangle {
	t.Helper()
	var hit image.Rectangle
	var walk func(ns []input.SemanticNode)
	walk = func(ns []input.SemanticNode) {
		for _, n := range ns {
			if n.Desc.Label == name && n.Desc.Bounds.Min.X >= u.contentOrigin.X && hit.Empty() {
				hit = n.Desc.Bounds
			}
			walk(n.Children)
		}
	}
	walk(x.r.AppendSemantics(nil))
	if hit.Empty() {
		t.Fatalf("no tile %q", name)
	}
	return hit
}

// labelsIn lists the semantic labels whose bounds lie inside r.
func labelsIn(x *routed, r image.Rectangle) []string {
	var out []string
	var walk func(ns []input.SemanticNode)
	walk = func(ns []input.SemanticNode) {
		for _, n := range ns {
			if n.Desc.Label != "" && n.Desc.Bounds.In(r) {
				out = append(out, n.Desc.Label)
			}
			walk(n.Children)
		}
	}
	walk(x.r.AppendSemantics(nil))
	return out
}

func TestLive_SearchFilters(t *testing.T) {
	u, _, _ := signedInUI(t, 6)
	var x routed
	x.frame(u, 1280, 800)
	u.live.search.SetText("pad")
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	content := image.Rect(u.contentOrigin.X, 60, 1280, 800)
	side := image.Rect(0, 0, u.contentOrigin.X, 800)
	for _, name := range []string{"ners", "avto", "varot"} {
		if slices.Contains(labelsIn(&x, content), name) || slices.Contains(labelsIn(&x, side), name) {
			t.Fatalf("%q still shown while searching for \"pad\"", name)
		}
	}
	if !slices.Contains(labelsIn(&x, content), "Padest") || !slices.Contains(labelsIn(&x, side), "Padest") {
		t.Fatal("Padest missing from the tiles or the sidebar")
	}
}

func TestLive_CtrlFFocusesSearch(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	var x routed
	x.frame(u, 1280, 800)
	x.key("F", key.ModShortcut)
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if !u.typing {
		t.Fatal("Ctrl+F didn't focus the camera search")
	}
}

func TestLive_SearchEscClears(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	var x routed
	x.frame(u, 1280, 800)
	x.key("F", key.ModShortcut)
	x.frame(u, 1280, 800)
	u.live.search.SetText("pad")
	x.frame(u, 1280, 800)
	x.key(key.NameEscape, 0)
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if u.live.search.Text() != "" || u.Screen() != ScreenCameras {
		t.Fatalf("first Esc: search %q, screen %v — want it cleared, Live kept", u.live.search.Text(), u.Screen())
	}
	x.key(key.NameEscape, 0)
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if u.typing || u.Screen() != ScreenCameras {
		t.Fatalf("second Esc: typing %v, screen %v — want the search left, Live kept", u.typing, u.Screen())
	}
}

func TestLive_SearchNoMatch(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	u.recordTexts = true
	u.live.search.SetText("zzz")
	frame(u, 1280, 800)
	if !slices.Contains(u.lastTexts, "No cameras match “zzz”") {
		t.Fatalf("texts %q", u.lastTexts)
	}
}

func TestTile_StatusPill(t *testing.T) {
	u, a, feeds := signedInUI(t, 3)
	for _, d := range a.cams[:2] { // they showed a picture: online
		feeds.feed(d.DeviceID).avail = video.Online
	}
	f := feeds.feed(a.cams[2].DeviceID)
	f.avail, f.availAt = video.Offline, time.Now().Add(-time.Hour)
	u.recordTexts = true
	frame(u, 1280, 800)
	online, offline := 0, 0
	for _, s := range u.lastTexts {
		if s == "Online" {
			online++
		}
		if strings.HasPrefix(s, "Offline · since") {
			offline++
		}
	}
	if online != 2 || offline != 1 {
		t.Fatalf("Online ×%d, Offline ×%d in %q", online, offline, u.lastTexts)
	}
}

func TestTile_PictureAgeAfterMinute(t *testing.T) {
	u, a, feeds := signedInUI(t, 2)
	f := feeds.feed(a.cams[0].DeviceID)
	f.thumb, f.thumbAt = testPicture(320, 180, colorRGBA(200, 100, 50)), u.d.Now().Add(-3*time.Minute)
	f.avail = video.Online
	u.recordTexts = true
	frame(u, 1280, 800)
	if !slices.Contains(u.lastTexts, "Online · 3 min ago") {
		t.Fatalf("texts %q", u.lastTexts)
	}
}

func TestTile_OfflineGrayscale(t *testing.T) {
	src := testPicture(64, 36, colorRGBA(220, 60, 30))
	g := grayOf(src)
	for _, p := range []image.Point{{1, 1}, {32, 18}, {63, 35}} {
		c := g.RGBAAt(p.X, p.Y)
		if c.R != c.G || c.G != c.B {
			t.Fatalf("pixel %v = %v, not grey", p, c)
		}
	}
	u, a, feeds := signedInUI(t, 2)
	f := feeds.feed(a.cams[1].DeviceID)
	f.thumb, f.avail = src, video.Offline
	frame(u, 1280, 800)
	u.Drain() // stage 7c: the grey copy is made in the background
	frame(u, 1280, 800)
	if tc := u.tileCache(a.cams[1].DeviceID); tc.graySrc != image.Image(src) {
		t.Fatal("the offline tile didn't draw the greyscale picture")
	}
}

func TestTile_CrossfadeOnNewPicture(t *testing.T) {
	u, a, feeds := signedInUI(t, 1)
	u.d.Settings.HideSidebar = true
	u.d.Settings.ReduceMotion = false
	f := feeds.feed(a.cams[0].DeviceID)
	f.thumb = solidPicture(320, 180, colorRGBA(220, 0, 0))
	p := newPix(t, 1280, 800)
	var x routed
	p.frame(t, u, &x)
	x.advance(time.Second)
	p.frame(t, u, &x)
	tile := tileBounds(t, &x, u, a.cams[0].Name())
	f.thumb = solidPicture(320, 180, colorRGBA(0, 0, 220))
	p.frame(t, u, &x)
	x.advance(100 * time.Millisecond)
	img := p.frame(t, u, &x)
	c := img.RGBAAt(tile.Min.X+20, tile.Min.Y+20)
	if c.R < 30 || c.B < 30 {
		t.Fatalf("100 ms after the new picture: %v, want a mix of red and blue", c)
	}
	x.advance(600 * time.Millisecond)
	c = p.frame(t, u, &x).RGBAAt(tile.Min.X+20, tile.Min.Y+20)
	if c.R > 10 || c.B < 180 {
		t.Fatalf("after the cross-fade: %v, want the new (blue) picture", c)
	}
}

func TestTile_HoverLift(t *testing.T) {
	u, a, _ := signedInUI(t, 2)
	u.d.Settings.ReduceMotion = false
	var x routed
	x.advance(0)
	x.frame(u, 1280, 800)
	b := u.cardButton(a.cams[0].DeviceID)
	r := tileBounds(t, &x, u, a.cams[0].Name())
	x.send(pointer.Move, mid(r), 0)
	for i := 0; i < 35; i++ {
		x.advance(20 * time.Millisecond)
		x.frame(u, 1280, 800)
	}
	if s := u.anim(b).Pos.x; s < 0.99 {
		t.Fatalf("hover lift %v after 700 ms, want ~1", s)
	}
}

func TestTile_LongNameEllipsizes(t *testing.T) {
	u, a, _ := signedInUI(t, 2)
	u.d.Settings.HideSidebar = true
	p := newPix(t, 1280, 800)
	var x routed
	a.cams[0].Alias = "Gate"
	p.frame(t, u, &x)
	tile := tileBounds(t, &x, u, "Gate")
	probe := image.Pt(tile.Max.X-4, tile.Max.Y-24) // the pill's row, at the tile's right edge
	short := p.frame(t, u, &x).RGBAAt(probe.X, probe.Y)
	a.cams[0].Alias = strings.Repeat("Garden path ", 6)
	long := p.frame(t, u, &x).RGBAAt(probe.X, probe.Y)
	if !nearColour(long, color.NRGBA{short.R, short.G, short.B, 255}, 3) {
		t.Fatalf("a long name's pill reaches the tile's edge: %v there, %v with a short name", long, short)
	}
}

func TestRecent_EdgeFades(t *testing.T) {
	u, _, _ := eventsUI(t, 20)
	u.ShowGrid() // leave and re-enter Live: the strip reloads
	u.ShowCameras()
	u.Drain()
	frame(u, 1280, 860)
	u.Drain()
	frame(u, 1280, 860)
	if u.recent.fadeL || !u.recent.fadeR {
		t.Fatalf("at the start: left fade %v, right fade %v — want only the right", u.recent.fadeL, u.recent.fadeR)
	}
}

func TestRecent_ArrowScrollsPage(t *testing.T) {
	u, _, _ := eventsUI(t, 20)
	u.ShowGrid() // leave and re-enter Live: the strip reloads
	u.ShowCameras()
	u.Drain()
	var x routed
	x.frame(u, 1280, 860)
	u.Drain()
	x.frame(u, 1280, 860)
	first := u.recent.list.Position.First
	e := u.recent.items[1] // stage 7c: the arrows show while the strip is hovered
	x.send(pointer.Move, centre(t, &x, eventKind(e).Label+" at "+e.Camera), 0)
	x.frame(u, 1280, 860)
	x.frame(u, 1280, 860)
	x.click(centre(t, &x, "Scroll right"))
	x.frame(u, 1280, 860)
	x.frame(u, 1280, 860)
	if u.recent.list.Position.First <= first+1 {
		t.Fatalf("first card %d → %d: want a page further", first, u.recent.list.Position.First)
	}
}

// textWidth is how wide a label is.
func textWidth(u *UI, ts TypeStyle, s string) int {
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(4000, 100)}}
	return u.text(ts, color.NRGBA{}, s).Layout(gtx).Size.X
}

func TestLive_SubtitleFitsAt400(t *testing.T) {
	u, _, _ := signedInUI(t, 10)
	var x routed
	x.frame(u, 400, 760)
	x.frame(u, 400, 760)
	sum := u.liveSummaryNow()
	need := textWidth(u, tsCaption, sum)
	side, ok1 := boundsOf(&x, "Show the sidebar")
	search, ok2 := boundsOf(&x, "Search cameras")
	if !ok1 || !ok2 {
		t.Fatal("toolbar controls missing at 400 dp")
	}
	if room := search.Min.X - side.Max.X - 8; room < need {
		t.Fatalf("%d px for the subtitle %q, which needs %d", room, sum, need)
	}
}

func solidPicture(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return img
}
