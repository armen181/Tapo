package gui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
)

// kitUI is a signed-in UI drawing only w (tests only), with a test clock.
// The kit panics on misuse in tests (strictKit).
func init() { strictKit = true }

func kitUI(t *testing.T, w func(u *UI, gtx layout.Context)) (*UI, *clock) {
	t.Helper()
	u, _, _ := signedInUI(t, 2)
	c := &clock{t: time.Date(2026, 12, 26, 10, 0, 0, 0, time.Local)}
	u.d.Now = c.now
	u.testLayout = func(gtx layout.Context) layout.Dimensions {
		w(u, gtx)
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	return u, c
}

func (x *routed) key(name key.Name, mods key.Modifiers) {
	x.r.Queue(key.Event{Name: name, Modifiers: mods, State: key.Press})
	x.r.Queue(key.Event{Name: name, Modifiers: mods, State: key.Release})
}

func twoButtons(a, b *widget.Clickable, clicks *[2]int) func(u *UI, gtx layout.Context) {
	return func(u *UI, gtx layout.Context) {
		if a.Clicked(gtx) {
			clicks[0]++
		}
		if b.Clicked(gtx) {
			clicks[1]++
		}
		layout.Flex{}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.button(gtx, a, "One", BtnOpts{}) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.button(gtx, b, "Two", BtnOpts{}) }))
	}
}

func TestKit_TabFocusShowsRing(t *testing.T) {
	var a, b widget.Clickable
	var clicks [2]int
	u, _ := kitUI(t, twoButtons(&a, &b, &clicks))
	var x routed
	x.frame(u, 800, 600)
	x.r.MoveFocus(key.FocusForward)
	x.frame(u, 800, 600)
	if u.ringTag != &a {
		t.Fatalf("ring on %v, want the first button", u.ringTag)
	}
	x.r.MoveFocus(key.FocusForward)
	x.frame(u, 800, 600)
	if u.ringTag != &b {
		t.Fatalf("ring on %v, want the second button", u.ringTag)
	}
}

func TestKit_ClickHidesRing(t *testing.T) {
	var a, b widget.Clickable
	var clicks [2]int
	u, _ := kitUI(t, twoButtons(&a, &b, &clicks))
	var x routed
	x.frame(u, 800, 600)
	x.r.MoveFocus(key.FocusForward)
	x.frame(u, 800, 600)
	x.click(f32.Pt(400, 500)) // somewhere else
	x.frame(u, 800, 600)
	x.frame(u, 800, 600)
	if u.ringTag != nil {
		t.Fatalf("ring on %v after a mouse click", u.ringTag)
	}
}

func TestKit_EnterActivates(t *testing.T) {
	var a, b widget.Clickable
	var clicks [2]int
	u, _ := kitUI(t, twoButtons(&a, &b, &clicks))
	var x routed
	x.frame(u, 800, 600)
	x.r.MoveFocus(key.FocusForward)
	x.frame(u, 800, 600)
	x.key(key.NameReturn, 0)
	x.frame(u, 800, 600)
	if clicks != [2]int{1, 0} {
		t.Fatalf("clicks %v", clicks)
	}
}

func snapButton(btn *widget.Clickable) func(u *UI, gtx layout.Context) {
	return func(u *UI, gtx layout.Context) {
		layout.UniformInset(100).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.iconBtn(gtx, btn, icSnapshot, "Snapshot", IconOpts{})
		})
	}
}

func TestKit_IconButtonTooltipAfterHover(t *testing.T) {
	var btn widget.Clickable
	u, c := kitUI(t, snapButton(&btn))
	var x routed
	x.frame(u, 800, 600)
	x.send(pointer.Move, f32.Pt(120, 120), 0)
	x.frame(u, 800, 600)
	if u.tip.shown {
		t.Fatal("tooltip at once on hover; want after 500 ms")
	}
	c.advance(600 * time.Millisecond)
	x.frame(u, 800, 600)
	if !u.tip.shown || u.tip.owner != &btn || u.tip.text != "Snapshot" {
		t.Fatalf("tip %+v", u.tip)
	}
}

func TestKit_TooltipOnKeyboardFocusAndEsc(t *testing.T) {
	var btn widget.Clickable
	u, _ := kitUI(t, snapButton(&btn))
	var x routed
	x.frame(u, 800, 600)
	x.r.MoveFocus(key.FocusForward)
	x.frame(u, 800, 600)
	if !u.tip.shown || u.tip.owner != &btn {
		t.Fatalf("keyboard focus must show the tooltip at once: %+v", u.tip)
	}
	screen := u.Screen()
	u.escape()
	x.frame(u, 800, 600)
	if u.tip.shown || u.Screen() != screen {
		t.Fatalf("Esc must hide the tooltip only: shown %v screen %v", u.tip.shown, u.Screen())
	}
}

func findSemantic(nodes []input.SemanticNode, label string) *input.SemanticNode {
	for i := range nodes {
		if nodes[i].Desc.Label == label {
			return &nodes[i]
		}
		if n := findSemantic(nodes[i].Children, label); n != nil {
			return n
		}
	}
	return nil
}

func TestKit_IconButtonSemantics(t *testing.T) {
	var btn widget.Clickable
	u, _ := kitUI(t, snapButton(&btn))
	var x routed
	x.frame(u, 800, 600)
	n := findSemantic(x.r.AppendSemantics(nil), "Snapshot")
	if n == nil || n.Desc.Class != semantic.Button {
		t.Fatalf("semantic node %+v", n)
	}
}

func TestKit_TargetSizes(t *testing.T) {
	u, _, _ := signedInUI(t, 2)
	var a, b widget.Clickable
	gtx := layout.Context{Ops: new(op.Ops), Metric: u.scaled(unitMetric1()), Constraints: layout.Constraints{Max: image.Pt(800, 600)}, Now: time.Now()}
	if d := u.button(gtx, &a, "OK", BtnOpts{Small: true}); d.Size.X < 32 || d.Size.Y < 32 {
		t.Fatalf("small button %v", d.Size)
	}
	if d := u.iconBtn(gtx, &b, icSnapshot, "Snapshot", IconOpts{}); d.Size != image.Pt(32, 32) { // mac-size, ≥ 24 dp (WCAG 2.5.8)
		t.Fatalf("icon button %v", d.Size)
	}
}

func TestFade_ReduceMotionInstant(t *testing.T) {
	var f fade
	now := time.Now()
	f.set(true, now)
	gtx := layout.Context{Now: now.Add(10 * time.Millisecond), Ops: new(op.Ops)}
	if v := f.value(gtx, 200*time.Millisecond, false); v <= 0 || v >= 1 {
		t.Fatalf("mid-fade %v", v)
	}
	if v := f.value(gtx, 200*time.Millisecond, true); v != 1 {
		t.Fatalf("reduce motion %v, want 1", v)
	}
	gtx.Now = now.Add(time.Second)
	if v := f.value(gtx, 200*time.Millisecond, false); v != 1 {
		t.Fatalf("after the fade %v", v)
	}
}

func unitMetric1() unit.Metric { return unit.Metric{PxPerDp: 1, PxPerSp: 1} }
