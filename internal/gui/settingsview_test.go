package gui

import (
	"errors"
	"slices"
	"testing"

	"gioui.org/unit"

	"github.com/armen181/Tapo/internal/relay"
)

func settingsUI(t *testing.T) (*UI, *fakeAccount, *[]string) {
	t.Helper()
	u, a, _ := signedInUI(t, 3)
	var notes []string
	u.d.Notify = func(title, body string, onClick func()) error {
		notes = append(notes, title+"|"+body)
		return nil
	}
	u.d.CanNotify = func() bool { return true }
	u.d.Alerts = &fakeAlerts{}
	u.ShowSettings()
	return u, a, &notes
}

func TestSettings_AlertSwitchSharesControlsSetting(t *testing.T) {
	u, a, _ := settingsUI(t)
	frame(u, 1280, 800)
	id := a.cams[1].DeviceID
	u.set.alertBtn(id).Click()
	frame(u, 1280, 800)
	u.Drain()
	if u.d.Settings.AlertOn(id) {
		t.Fatal("the switch didn't turn the camera's alerts off")
	}
	if LoadSettings(u.d.Settings.path).AlertOn(id) {
		t.Fatal("not saved")
	}
}

func TestSettings_TestNotification(t *testing.T) {
	u, _, notes := settingsUI(t)
	frame(u, 1280, 800)
	u.set.test.Click()
	frame(u, 1280, 800)
	u.Drain()
	if !slices.Equal(*notes, []string{"Tapo Viewer|Desktop alerts are working."}) {
		t.Fatalf("notes %v", *notes)
	}
}

func TestSettings_TestNotificationFails(t *testing.T) {
	u, _, _ := settingsUI(t)
	u.d.Notify = func(string, string, func()) error { return errors.New("no tool") }
	u.sendTestNotification()
	u.Drain()
	if u.toast == "" || !u.toastIsErr {
		t.Fatalf("toast %q err %v", u.toast, u.toastIsErr)
	}
}

func TestSettings_NoNotificationTool(t *testing.T) {
	u, _, _ := settingsUI(t)
	u.d.CanNotify = func() bool { return false }
	u.closePrefs()
	u.ShowSettings() // looked up on opening Preferences
	u.prefs.tab = prefsNotifications
	u.Drain()
	u.recordTexts = true
	frame(u, 1280, 800)
	if !slices.Contains(u.lastTexts, "This system has no notification tool, so desktop alerts can't be shown.") {
		t.Fatalf("no note; texts %q", u.lastTexts)
	}
	if slices.Contains(u.lastTexts, "Send a test notification") {
		t.Fatal("the test button shows without a notification tool")
	}
}

func TestSettings_TextSizeApplies(t *testing.T) {
	u, _, _ := settingsUI(t)
	u.pickTextScale(3) // 125 %
	u.Drain()
	if u.d.Settings.TextScale != 1.25 || LoadSettings(u.d.Settings.path).TextScale != 1.25 {
		t.Fatalf("scale %v", u.d.Settings.TextScale)
	}
	if got := u.scaled(unit.Metric{PxPerDp: 2, PxPerSp: 2}).PxPerSp; got != 2.5 {
		t.Fatalf("PxPerSp %v", got)
	}
}

func TestSettings_DefaultQualityForNewCameras(t *testing.T) {
	u, a, _ := settingsUI(t)
	u.d.Settings.Quality[a.cams[0].DeviceID] = "HD" // chosen before
	u.pickDefaultQuality(1)                         // SD
	if u.d.Settings.DefQuality != "VGA" {
		t.Fatalf("saved %q", u.d.Settings.DefQuality)
	}
	if q := u.cameraQuality(a.cams[1].DeviceID); q != relay.QualitySD {
		t.Fatalf("a camera opened the first time: %v", q)
	}
	if q := u.cameraQuality(a.cams[0].DeviceID); q != relay.QualityHD {
		t.Fatalf("a camera with its own choice: %v", q)
	}
}

func TestSettings_Toggles(t *testing.T) {
	u, _, _ := settingsUI(t)
	u.d.Settings.ReduceMotion = false // the test UI starts with it on
	frame(u, 1280, 800)
	u.set.keep.Click()
	u.set.motion.Click()
	u.set.keys.Click()
	frame(u, 1280, 800)
	s := u.d.Settings
	if !s.KeepControls || !s.ReduceMotion || !s.NoSingleKeys {
		t.Fatalf("keep %v motion %v nokeys %v", s.KeepControls, s.ReduceMotion, s.NoSingleKeys)
	}
}

func TestSettings_SignOut(t *testing.T) {
	u, _, _ := settingsUI(t)
	frame(u, 400, 700) // compact: Settings is where Sign out lives
	u.set.signOut.Click()
	frame(u, 400, 700)
	if u.Screen() != ScreenSignIn {
		t.Fatalf("screen %v", u.Screen())
	}
}

func TestScreens_Settings(t *testing.T) {
	u, _, _ := settingsUI(t)
	u.d.Version = "v0.7.0"
	u.set.ffmpeg = "/usr/bin/ffmpeg"
	shoot(t, u, 1280, 900, "settings-1280")
	shoot(t, u, 400, 800, "settings-400")
}
