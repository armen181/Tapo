package gui

import (
	"image/color"
	"testing"

	"gioui.org/unit"

	"tapo-go/internal/video"
)

func TestSidebarVisible(t *testing.T) {
	for _, c := range []struct {
		w    float32
		full bool
		want bool
	}{{599, false, false}, {600, false, true}, {1280, false, true}, {1280, true, false}} {
		if got := sidebarVisible(unit.Dp(c.w), c.full); got != c.want {
			t.Errorf("sidebarVisible(%v, %v) = %v, want %v", c.w, c.full, got, c.want)
		}
	}
}

func TestSidebar_SwitchCamera(t *testing.T) {
	u, a, feeds := signedInUI(t, 4)
	ida, idb := a.cams[0].DeviceID, a.cams[1].DeviceID
	u.OpenCamera(ida)
	u.switchCamera(idb)
	if _, rel := feeds.feed(ida).counts(); rel != 1 || feeds.feed(ida).releasedNow != 1 {
		t.Fatalf("A released %d times (%d at once), want 1 at once", rel, feeds.feed(ida).releasedNow)
	}
	if acq, _ := feeds.feed(idb).counts(); acq != 1 {
		t.Fatalf("B acquired %d times, want 1", acq)
	}
	if u.cameraID != idb || u.Screen() != ScreenCamera {
		t.Fatalf("camera %q screen %v", u.cameraID, u.Screen())
	}
}

func TestSidebar_QuickSwitching(t *testing.T) {
	u, a, feeds := signedInUI(t, 4)
	u.OpenCamera(a.cams[0].DeviceID)
	for _, i := range []int{1, 2, 0} {
		u.switchCamera(a.cams[i].DeviceID)
		frame(u, 1280, 800)
	}
	u.Back()
	for _, c := range a.cams {
		if acq, rel := feeds.feed(c.DeviceID).counts(); acq != rel {
			t.Fatalf("%s acquired %d released %d", c.Alias, acq, rel)
		}
	}
}

func TestDrawer_EscClosesFirst(t *testing.T) {
	u, a, _ := signedInUI(t, 4)
	u.OpenCamera(a.cams[0].DeviceID)
	u.cam.drawerOpen = true
	u.escape()
	if u.cam.drawerOpen || u.Screen() != ScreenCamera {
		t.Fatalf("drawer %v screen %v", u.cam.drawerOpen, u.Screen())
	}
	u.escape()
	if u.Screen() != ScreenCameras {
		t.Fatalf("second Esc: screen %v", u.Screen())
	}
}

func TestScreens_Sidebar(t *testing.T) {
	u, a, feeds := signedInUI(t, 10)
	tints := []color.RGBA{{220, 120, 60, 255}, {60, 160, 220, 255}, {120, 200, 90, 255}, {200, 80, 160, 255}}
	for i, c := range a.cams {
		if i%3 != 2 {
			feeds.feed(c.DeviceID).thumb = testPicture(320, 180, tints[i%len(tints)])
		}
	}
	feeds.feed(a.cams[2].DeviceID).avail = video.Offline
	cur := feeds.feed(a.cams[1].DeviceID)
	u.OpenCamera(a.cams[1].DeviceID)
	cur.frame, cur.status = testPicture(1280, 720, color.RGBA{60, 160, 220, 255}), video.Status{State: video.Playing}
	shoot(t, u, 1280, 800, "camera-sidebar-1280")
	u.cam.drawerOpen = true
	shoot(t, u, 400, 700, "camera-drawer-400")
}

func TestSidebar_CurrentRowUsesVideoCache(t *testing.T) {
	u, a, feeds := signedInUI(t, 4)
	id := a.cams[0].DeviceID
	f := feeds.feed(id)
	u.OpenCamera(id)
	f.frame, f.status = testPicture(1280, 720, color.RGBA{40, 140, 200, 255}), video.Status{State: video.Playing}
	frame(u, 1280, 800)
	if c := u.thumbs[id]; c != nil && c.src != nil {
		t.Fatal("the current camera's row uploaded the live frame a second time (own picture cache)")
	}
}

func TestFullscreen_ClosesDrawer(t *testing.T) {
	u, a, _ := signedInUI(t, 4)
	u.OpenCamera(a.cams[0].DeviceID)
	u.cam.drawerOpen = true
	u.setFullscreen(true)
	if u.cam.drawerOpen {
		t.Fatal("the drawer stays open (hidden) in fullscreen")
	}
	u.escape()
	if u.fullscreen {
		t.Fatal("the first Esc didn't leave fullscreen")
	}
}
