package gui

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
)

func menuOwner(owner *widget.Clickable, picked *[]int, items []MenuItem) func(u *UI, gtx layout.Context) {
	return func(u *UI, gtx layout.Context) {
		if owner.Clicked(gtx) {
			u.openMenu(owner, items, func(i int) { *picked = append(*picked, i) }, TipBelow)
		}
		layout.UniformInset(40).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			d := u.button(gtx, owner, "Choose", BtnOpts{Variant: Secondary})
			u.menuAnchor(gtx, owner, d.Size)
			return d
		})
	}
}

var threeItems = []MenuItem{{Label: "One"}, {Label: "Two"}, {Label: "Three"}}

func TestKit_MenuKeyboard(t *testing.T) {
	var owner widget.Clickable
	var picked []int
	u, _ := kitUI(t, menuOwner(&owner, &picked, threeItems))
	var x routed
	x.frame(u, 800, 600)
	u.openMenu(&owner, threeItems, func(i int) { picked = append(picked, i) }, TipBelow)
	x.frame(u, 800, 600)
	x.frame(u, 800, 600) // the first item takes the focus
	for _, k := range []key.Name{key.NameDownArrow, key.NameDownArrow} {
		x.key(k, 0)
		x.frame(u, 800, 600)
		x.frame(u, 800, 600)
	}
	x.key(key.NameReturn, 0)
	x.frame(u, 800, 600)
	if len(picked) != 1 || picked[0] != 2 || u.menu.owner != nil {
		t.Fatalf("picked %v, menu open %v", picked, u.menu.owner != nil)
	}
}

func TestKit_MenuEscReturnsFocus(t *testing.T) {
	var owner widget.Clickable
	var picked []int
	u, _ := kitUI(t, menuOwner(&owner, &picked, threeItems))
	var x routed
	x.frame(u, 800, 600)
	x.r.MoveFocus(key.FocusForward)
	x.frame(u, 800, 600)
	x.key(key.NameReturn, 0) // opens the menu
	x.frame(u, 800, 600)
	x.frame(u, 800, 600)
	if u.menu.owner != &owner {
		t.Fatal("Enter didn't open the menu")
	}
	u.escape()
	x.frame(u, 800, 600)
	x.frame(u, 800, 600)
	if u.menu.owner != nil || u.ringTag != &owner || len(picked) != 0 {
		t.Fatalf("menu open %v, ring %v (want the owner), picked %v", u.menu.owner != nil, u.ringTag, picked)
	}
}

func TestKit_MenuClickOutsideCloses(t *testing.T) {
	var owner, other widget.Clickable
	var picked []int
	clicked := 0
	inner := menuOwner(&owner, &picked, threeItems)
	u, _ := kitUI(t, func(u *UI, gtx layout.Context) {
		if other.Clicked(gtx) {
			clicked++
		}
		inner(u, gtx)
		layout.SE.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.button(gtx, &other, "Other", BtnOpts{}) })
	})
	var x routed
	x.frame(u, 800, 600)
	u.openMenu(&owner, threeItems, func(int) {}, TipBelow)
	x.frame(u, 800, 600)
	x.click(f32.Pt(780, 590)) // on "Other", under the menu's click catcher
	x.frame(u, 800, 600)
	if u.menu.owner != nil || clicked != 0 {
		t.Fatalf("menu open %v, the button under the click fired %d", u.menu.owner != nil, clicked)
	}
}

func TestKit_DialogTrapsFocusAndEsc(t *testing.T) {
	var a, b widget.Clickable
	var clicks [2]int
	u, _ := kitUI(t, twoButtons(&a, &b, &clicks))
	confirmed := 0
	d := Dialog{Title: "Restart camera?", Text: "It goes offline for a minute.", Confirm: "Restart", Danger: true, OnConfirm: func() { confirmed++ }}
	u.openDialog(d)
	var x routed
	x.frame(u, 800, 600)
	x.frame(u, 800, 600)
	for i := 0; i < 5; i++ {
		x.r.MoveFocus(key.FocusForward)
		x.frame(u, 800, 600)
		if u.ringTag != &u.dlg.ok && u.ringTag != &u.dlg.cancel {
			t.Fatalf("focus left the dialog: %v", u.ringTag)
		}
	}
	for u.ringTag != &u.dlg.cancel {
		x.r.MoveFocus(key.FocusForward)
		x.frame(u, 800, 600)
	}
	x.key(key.NameReturn, 0) // on Cancel
	x.frame(u, 800, 600)
	if u.dlg.d != nil || confirmed != 0 {
		t.Fatalf("open %v confirmed %d", u.dlg.d != nil, confirmed)
	}
	u.openDialog(d)
	x.frame(u, 800, 600)
	if !u.modal() {
		t.Fatal("an open dialog is modal")
	}
	u.escape()
	if u.dlg.d != nil || confirmed != 0 {
		t.Fatalf("Esc: open %v confirmed %d", u.dlg.d != nil, confirmed)
	}
}

func TestKit_DialogDefaultButton(t *testing.T) {
	for _, danger := range []bool{false, true} {
		u, _ := kitUI(t, func(*UI, layout.Context) {})
		confirmed := 0
		u.openDialog(Dialog{Title: "Save?", Confirm: "Save", Danger: danger, OnConfirm: func() { confirmed++ }})
		var x routed
		x.frame(u, 800, 600)
		x.frame(u, 800, 600)
		x.key(key.NameReturn, 0) // on the default button
		x.frame(u, 800, 600)
		if want := map[bool]int{false: 1, true: 0}[danger]; confirmed != want || u.dlg.d != nil {
			t.Fatalf("danger %v: confirmed %d (want %d), open %v", danger, confirmed, want, u.dlg.d != nil)
		}
	}
}
