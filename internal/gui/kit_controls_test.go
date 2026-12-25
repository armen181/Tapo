package gui

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
)

func TestKit_SegmentedArrows(t *testing.T) {
	var s Segmented
	picked := -1
	sel := 0
	u, _ := kitUI(t, func(u *UI, gtx layout.Context) {
		if _, p := u.segmented(gtx, &s, []string{"Auto", "On", "Off"}, nil, sel); p >= 0 {
			picked, sel = p, p
		}
	})
	var x routed
	x.frame(u, 800, 600)
	x.r.MoveFocus(key.FocusForward)
	x.frame(u, 800, 600)
	x.key(key.NameRightArrow, 0)
	x.frame(u, 800, 600)
	if picked != 1 {
		t.Fatalf("picked %d, want 1", picked)
	}
}

func TestKit_SwitchRowWholeRowToggles(t *testing.T) {
	var b widget.Clickable
	n := 0
	u, _ := kitUI(t, func(u *UI, gtx layout.Context) {
		if b.Clicked(gtx) {
			n++
		}
		gtx.Constraints.Max.X = 400
		u.switchRow(gtx, &b, "Status LED", "The light on the camera", true, false)
	})
	var x routed
	x.frame(u, 800, 600)
	x.click(f32.Pt(30, 20)) // on the title text, far from the switch
	x.frame(u, 800, 600)
	if n != 1 {
		t.Fatalf("clicks %d", n)
	}
}

func TestKit_StatusChipNeedsIcon(t *testing.T) {
	u, _ := kitUI(t, func(u *UI, gtx layout.Context) { u.statusChip(gtx, Status{Label: "Live", Color: colLive}) })
	defer func() {
		if recover() == nil {
			t.Fatal("a status without an icon must panic in tests (status is never colour only)")
		}
	}()
	frame(u, 400, 300)
}

func TestKit_BadgeText(t *testing.T) {
	for n, want := range map[int]string{1: "1", 99: "99", 100: "99+", 250: "99+"} {
		if got := badgeText(n); got != want {
			t.Errorf("badgeText(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestKit_SliderArrowKeys(t *testing.T) {
	var f widget.Float
	f.Value = 0.5
	changed := 0
	u, _ := kitUI(t, func(u *UI, gtx layout.Context) {
		gtx.Constraints.Max.X = 300
		if _, ch := u.slider(gtx, &f, "Volume"); ch {
			changed++
		}
	})
	var x routed
	x.frame(u, 800, 600)
	x.r.MoveFocus(key.FocusForward)
	x.frame(u, 800, 600)
	x.key(key.NameRightArrow, 0)
	x.frame(u, 800, 600)
	if f.Value < 0.549 || f.Value > 0.551 || changed != 1 {
		t.Fatalf("value %v changed %d", f.Value, changed)
	}
}
