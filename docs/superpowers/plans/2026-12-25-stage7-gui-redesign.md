# Stage 7 — GUI Redesign Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Rebuild every screen of the Tapo Viewer desktop app on one design system and one navigation model: modern, responsive, keyboard-accessible, and with a Settings screen, keeping every stage 1–5 feature.

**Architecture:** A design-system layer in `internal/gui` (tokens, an interaction base with keyboard focus rings and tooltips, controls, overlays) and a new shell (rail / bottom bar, destinations, shortcuts, Esc chain). Screens are rewritten on top of them, reusing the existing state and services (feeds, controls, listening, events, alerts, settings, background tasks). Tests drive the UI through the existing headless harnesses (`frame`, `routed`).

**Tech Stack:** Go 1.27, Gio v0.10.3 (`-tags novulkan`), the existing `golang.org/x/exp/shiny/materialdesign/icons` set. No new dependencies.

**Spec:** `docs/superpowers/specs/2026-12-25-tapo-go-design.md`, section "Stage 7: GUI redesign *(rev 5)*" (binding), plus the research behind it in `~/tapo-apk/notes/ui-research.md`.

## Global Constraints

- Every go command runs with `GOTMPDIR=$HOME/tapo-go/.superpowers/tmp` (/tmp is full; never clean it without asking).
- GUI tests: `go test -race -count=1 -tags novulkan ./internal/gui/`. Whole suite: `go test -race -count=1 -tags novulkan ./...`. Builds that must keep passing: `make cross` and `make gui gui-windows`.
- No new modules in `go.mod`. No network in tests (fakes only; `.invalid` hosts).
- The UI goroutine never waits on the network, the keychain or FFmpeg (spec "Smoothness rules").
- Colour tokens, type scale, spacing, radii, breakpoints and copy: exactly the values in the spec's Stage 7 section (copied into Task 1).
- Typeface list: `Segoe UI Variable Text, Segoe UI, SF Pro Text, Helvetica Neue, Inter, Cantarell, Noto Sans, Go`.
- Interactive targets ≥ 32 dp; icon buttons 40 dp; rail items 56 dp tall; focus ring 2 dp, 2 dp outside the shape, colour `focus`.
- Destinations: Live, Events, Settings. Shortcuts: `Ctrl+1/2/3` (Cmd on macOS via `key.ModShortcut`), `Esc`, `?`/`F1`; camera view single keys arrows, `1`–`9`, `F`, `M`, `S`, `Q`, `I`, `[`, `]`; player `Space`, `←`/`→` 5 s; Events `↑`/`↓`/`Enter`.
- Commits end with:
  ```
  Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
  Claude-Session: https://claude.ai/code/session_01H9C4wYuxNzwdSgFfnxuLTs
  ```
- Never commit on `main`; this plan runs on branch `stage7-gui-redesign`.

## Review Focus

1. Keyboard focus after something disappears (a menu or dialog closes, a screen changes, a camera is removed): focus returns to the control that opened it, or Tab starts from the top — never on an invisible widget. Pinned by `TestKit_MenuEscReturnsFocus` (Task 3) and `TestShell_TabAfterScreenChange` (Task 4).
2. Resizing across a breakpoint while a sheet, panel, menu or clip is open: an invisible sheet never stays modal, and the Events detail clip stops when its pane disappears. Pinned by `TestCamera_ResizeSheetBecomesPanel` (Task 7) and `TestEvents_NarrowingStopsDetailClip` (Task 9).
3. Single-key shortcuts while typing (sign-in fields, the save-position name) or when turned off in Settings: no shortcut fires. Pinned by `TestShortcuts_NotWhileTyping` and `TestShortcuts_SingleKeysOff` (Task 7).
4. Text size 150 % in a 360 × 480 dp window: navigation stays reachable with targets ≥ 32 dp inside the window, on every screen. Pinned by `TestLayout_EverySizeAndScale` (Task 12).
5. Auto-hide while a keyboard user is inside the video controls or a menu/slider is open: the controls stay. Pinned by `TestOverlay_StaysWhileFocusedInside` and `TestOverlay_StaysWhileMenuOpen` (Task 7).

---

## File Structure

| File | Responsibility |
|---|---|
| `internal/gui/tokens.go` (new, replaces `theme.go`) | colour tokens, type scale, spacing, radii, typeface, `contrast`, theme, icons |
| `internal/gui/responsive.go` (rewrite) | width classes, tile columns, height rule |
| `internal/gui/kit.go` (new) | interaction base: focus ring, keyboard-vs-pointer focus, buttons, icon buttons, semantics, `fade` |
| `internal/gui/kit_tooltip.go` (new) | tooltips |
| `internal/gui/kit_controls.go` (new) | chip, status chip, badge, segmented, switch row, tabs, slider, list row, section header, empty state, spinner |
| `internal/gui/kit_overlays.go` (new) | menu/dropdown, dialog, sheet/drawer, toast |
| `internal/gui/shell.go` (new, replaces the top bar in `widgets.go`) | rail, bottom bar, account menu, destinations, shortcuts, Esc chain, window title, shortcut sheet |
| `internal/gui/live.go` (new) + `cameras.go` (rewrite) + `recent.go` (new) | Live header and view switch, camera tiles, recent events strip |
| `internal/gui/grid.go` (restyle) | grid cells on the kit, swap menu, Ctrl+arrow swap |
| `internal/gui/camera.go`, `overlay.go`, `camlist.go` (renamed from `sidebar.go`), `panel.go` (new) | camera view panes, overlay bars, auto-hide, camera list, panel shell |
| `internal/gui/controls.go`, `ptz.go`, `info.go`, `listen.go` (restyle) | panel tabs content |
| `internal/gui/events.go`, `eventplayer.go` (restyle) | list-detail, filters, rows, player |
| `internal/gui/settingsview.go` (new) | the Settings screen |
| `internal/gui/settings.go` | new persisted fields |
| `internal/gui/signin.go`, `noffmpeg.go`, `offline.go`, `ui.go`, `nav.go`, `run.go` | restyle, wiring |
| `cmd/tapo-viewer/main.go` | new Deps (`SetTitle`, `CanNotify`, `FFmpegPath`, `Version`) |
| `README.md` | the new UI, shortcuts, accessibility limits |

`widgets.go` and `theme.go` are removed by Task 11 once nothing uses them.

---

### Task 1: Design tokens, type and width classes

**Files:**
- Create: `internal/gui/tokens.go`, `internal/gui/tokens_test.go`
- Modify: `internal/gui/responsive.go`, `internal/gui/theme.go` (old colour names become aliases of the new tokens until Task 11), `internal/gui/ui.go` (text scale)

**Interfaces:**
- Produces:
  - colours `colBg, colSurface1, colSurface2, colSurface3, colSurface4, colOutline, colOutlineStrong, colText, colTextMuted, colTextFaint, colAccent, colOnAccent, colFocus, colLive, colWarn, colError, colOffline, colPerson color.NRGBA`; `const scrimAlpha = 0.80`
  - `type TypeStyle struct{ Size, Line unit.Sp; Weight font.Weight }`; `tsDisplay, tsTitle, tsSubtitle, tsBody, tsLabel, tsCaption TypeStyle`
  - spacing `gap1=4, gap2=8, gap3=12, gap4=16, gap6=24, gap8=32, gap12=48` (`unit.Dp`); radii `rControl=8, rButton=12, rCard=16` (`unit.Dp`)
  - `const uiTypeface font.Typeface`; `func newTheme() *material.Theme` (Face = uiTypeface, TextSize = tsBody.Size)
  - `func (u *UI) text(ts TypeStyle, c color.NRGBA, s string) material.LabelStyle`
  - `func contrast(a, b color.NRGBA) float64` (WCAG relative luminance ratio)
  - `var textScales = []float64{0.9, 1, 1.1, 1.25, 1.5}`
  - `type WidthClass int`; `Compact, Medium, Expanded, Large, XLarge`; `func widthClass(w unit.Dp) WidthClass`; `func tileColumns(w unit.Dp) int`; `const heightCompactDp = 480`

- [ ] **Step 1: Write the failing tests** in `tokens_test.go`:

```go
func TestTokens_TextContrast(t *testing.T) {
	surfaces := []color.NRGBA{colBg, colSurface1, colSurface2, colSurface3, colSurface4}
	for name, c := range map[string]color.NRGBA{"text": colText, "textMuted": colTextMuted, "accent": colAccent, "error": colError} {
		for _, s := range surfaces {
			if r := contrast(c, s); r < 4.5 {
				t.Errorf("%s on %v = %.2f, want ≥ 4.5", name, s, r)
			}
		}
	}
	if r := contrast(colOnAccent, colAccent); r < 4.5 {
		t.Errorf("onAccent on accent = %.2f", r)
	}
}

func TestTokens_NonTextContrast(t *testing.T) {
	for name, c := range map[string]color.NRGBA{"outlineStrong": colOutlineStrong, "focus": colFocus, "live": colLive, "warn": colWarn, "offline": colOffline, "person": colPerson} {
		for _, s := range []color.NRGBA{colBg, colSurface1, colSurface2, colSurface3, colSurface4} {
			if r := contrast(c, s); r < 3 {
				t.Errorf("%s on %v = %.2f, want ≥ 3", name, s, r)
			}
		}
	}
}

func TestTokens_TextOverScrim(t *testing.T) { // 80 % black over a white picture
	over := color.NRGBA{R: 51, G: 51, B: 51, A: 255}
	if r := contrast(colTextMuted, over); r < 4.5 {
		t.Fatalf("muted text over scrim = %.2f", r)
	}
}

func TestWidthClass(t *testing.T) {
	for w, want := range map[unit.Dp]WidthClass{359: Compact, 599: Compact, 600: Medium, 839: Medium, 840: Expanded, 1199: Expanded, 1200: Large, 1599: Large, 1600: XLarge, 3840: XLarge} {
		if got := widthClass(w); got != want {
			t.Errorf("widthClass(%v) = %v, want %v", w, got, want)
		}
	}
}

func TestTileColumns(t *testing.T) {
	for w, want := range map[unit.Dp]int{300: 1, 560: 2, 1200: 4, 1680: 6, 3840: 6} {
		if got := tileColumns(w); got != want {
			t.Errorf("tileColumns(%v) = %d, want %d", w, got, want)
		}
	}
}

func TestTheme_SystemFontsFirst(t *testing.T) {
	if th := newTheme(); th.Face != uiTypeface || !strings.HasSuffix(string(uiTypeface), ", Go") {
		t.Fatalf("face %q", th.Face)
	}
}

func TestTextScale_Applied(t *testing.T) {
	u, _, _ := signedInUI(t, 2)
	u.d.Settings.TextScale = 1.5
	if got := u.scaled(unit.Metric{PxPerDp: 2, PxPerSp: 2}).PxPerSp; got != 3 {
		t.Fatalf("PxPerSp = %v, want 3", got)
	}
}
```

- [ ] **Step 2: Run** `go test -count=1 -tags novulkan ./internal/gui/ -run 'Tokens|WidthClass|TileColumns|Theme_|TextScale'` — Expected: FAIL to compile (undefined: contrast, colSurface1, widthClass, Settings.TextScale …).

- [ ] **Step 3: Implement** `tokens.go` with the spec's table values (`colBg #0E1013, colSurface1 #15181D, colSurface2 #1B1F25, colSurface3 #232830, colSurface4 #2C323C, colOutline #2F3540, colOutlineStrong #7A8494, colText #ECEEF1, colTextMuted #A7AFBB, colTextFaint #6F7785, colAccent #2CC5B5, colOnAccent #00201D, colFocus #8FEDE2, colLive #3FCF8E, colWarn #F2B544, colError #FF6B6B, colOffline #8B93A0, colPerson #FF8A65`), type scale (display 28/34 bold, title 20/26 semibold, subtitle 16/22 medium, body 14/20 regular, label 13/18 medium, caption 12/16 regular), spacing and radii; move the icon vars here from `theme.go`. Keep the old names in `theme.go` as aliases (`colSurface = colSurface2`, `colSurfaceHover = colSurface3`, `colBorder = colOutline`, `colTextDim = colTextMuted`) so untouched screens compile. Add `TextScale float64 \`json:"textScale,omitempty"\`` to `Settings` (validated in `LoadSettings`: not in `textScales` → 0, meaning 1). Add `func (u *UI) scaled(m unit.Metric) unit.Metric` (multiplies `PxPerSp` by the scale) and use it at the top of `Layout`. Rewrite `responsive.go`: `widthClass` boundaries 600/840/1200/1600, `tileColumns = clamp(w/280, 1, 6)`; keep the old `sizeClass`/`cardColumns` until their callers are rewritten (removed in Task 11).

- [ ] **Step 4: Run** the same command — Expected: PASS. Then the whole GUI package — Expected: PASS.

- [ ] **Step 5: Commit** `git add internal/gui && git commit -m "Stage 7: design tokens, type scale, width classes, text size"` (with the trailer).

---

### Task 2: Interaction base, buttons, tooltips

**Files:**
- Create: `internal/gui/kit.go`, `internal/gui/kit_tooltip.go`, `internal/gui/kit_test.go`
- Modify: `internal/gui/ui.go` (pointer observer, top layer call, `kbd` state)

**Interfaces:**
- Consumes: Task 1 tokens.
- Produces:
  - `type Variant int` — `Primary, Secondary, Ghost, Danger`
  - `type BtnOpts struct { Variant Variant; Icon *widget.Icon; Busy, Disabled, Small bool }`
  - `func (u *UI) button(gtx layout.Context, b *widget.Clickable, label string, o BtnOpts) layout.Dimensions`
  - `type TipSide int` — `TipBelow, TipAbove, TipRight, TipLeft`
  - `type IconOpts struct { Toggled, Disabled, OnVideo bool; Size unit.Dp; Side TipSide }` (Size 0 → 40 dp)
  - `func (u *UI) iconBtn(gtx layout.Context, b *widget.Clickable, ic *widget.Icon, tip string, o IconOpts) layout.Dimensions` — `tip` must be non-empty (panics in tests otherwise)
  - `func (u *UI) focusRing(gtx layout.Context, tag event.Tag, size image.Point, r unit.Dp)` and `func (u *UI) focusable(gtx layout.Context, tag event.Tag) bool` (true when focused by keyboard)
  - `type fade struct{ on bool; at time.Time }`; `func (f *fade) set(on bool, now time.Time)`; `func (f *fade) value(gtx layout.Context, d time.Duration, reduce bool) float32` (0..1, ease-out; invalidates while moving; instant when `reduce`)
  - UI fields: `kbd bool` (focus came from the keyboard), `ringTag event.Tag` (last ring drawn; for tests), `tipState` (`owner *widget.Clickable, text string, side TipSide, since time.Time, dismissed bool`)
  - `func (u *UI) dismissTip() bool` (Esc chain; true if a tooltip was showing)
  - Settings: `ReduceMotion bool \`json:"reduceMotion,omitempty"\``

**Keyboard-vs-pointer focus (decided):** a full-window, pass-through (`pointer.PassOp`) pointer observer is laid out last in `Layout`; at the start of each `Layout` its `Press` events set `u.kbd = false` and `pressedThisFrame = true`. In `focusable`, when `gtx.Focused(tag)` and `tag != u.lastFocused`, the focus changed: `u.kbd = !pressedThisFrame`; remember `u.lastFocused = tag`. Components that handle arrow keys set `u.kbd = true`. The ring draws only when `focusable` is true.

**Tooltips (decided):** a tooltip shows after 500 ms of hover, or at once when its button is keyboard-focused; it stays while the pointer is over the button or the tip; Esc hides it until the pointer leaves or focus moves. It is drawn with `op.Defer` relative to its button on the side in `IconOpts.Side` (rail buttons `TipRight`, bottom-of-window buttons `TipAbove`), fades in 150 ms (instant with Reduce motion). Only one tooltip shows at a time (`tipState.owner`).

- [ ] **Step 1: Write the failing tests** in `kit_test.go` (use `routed` from `router_test.go`; a tiny test screen hook: `u.testLayout func(gtx layout.Context) layout.Dimensions`, drawn instead of the screen when set — test-only hook declared in `kit_test.go` is not possible for a struct field, so declare `testLayout` in `ui.go` with the comment "tests only"):

```go
func TestKit_TabFocusShowsRing(t *testing.T) {
	u, _, _ := signedInUI(t, 2)
	var a, b widget.Clickable
	u.testLayout = func(gtx layout.Context) layout.Dimensions {
		layout.Flex{}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.button(gtx, &a, "One", BtnOpts{}) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.button(gtx, &b, "Two", BtnOpts{}) }))
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	var x routed
	x.frame(u, 800, 600)
	x.r.MoveFocus(key.FocusForward)
	x.frame(u, 800, 600)
	x.frame(u, 800, 600)
	if u.ringTag != &a {
		t.Fatalf("ring on %v, want the first button", u.ringTag)
	}
}

func TestKit_ClickFocusNoRing(t *testing.T) { /* click the first button with x.click; two frames; u.ringTag must be nil */ }

func TestKit_EnterActivates(t *testing.T) {
	/* focus the first button (MoveFocus), queue key.Event{Name: key.NameReturn, State: key.Press} and Release; frame; a.Clicked must have fired once (count clicks inside testLayout) */
}

func TestKit_IconButtonTooltipAfterHover(t *testing.T) {
	/* iconBtn with tip "Snapshot"; move the pointer over it; frame at t0 → u.tipState.owner == nil;
	   advance u.d.Now by 600 ms; frame → owner == &btn and text "Snapshot" */
}

func TestKit_TooltipOnKeyboardFocusAndEsc(t *testing.T) {
	/* MoveFocus onto the icon button; frame → tip shown at once; u.escape(); tip hidden and u.Screen() unchanged */
}

func TestKit_IconButtonSemantics(t *testing.T) {
	/* after a routed frame, x.r.AppendSemantics(nil) holds a node whose Desc.Label == "Snapshot" and Desc.Class == semantic.Button */
}

func TestKit_TargetSizes(t *testing.T) {
	/* layout button (Small) and iconBtn with Size 0 in frame(); their returned Dimensions are ≥ 32×32 and 40×40 dp */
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
}
```

- [ ] **Step 2: Run** `go test -count=1 -tags novulkan ./internal/gui/ -run 'Kit_|Fade_'` — Expected: FAIL to compile.

- [ ] **Step 3: Implement** `kit.go` and `kit_tooltip.go` as decided above. Button looks: Primary accent fill + `onAccent` text; Secondary `surface3` + 1 dp `outline`; Ghost transparent; Danger `surface3` + `error` text; hover = one tone lighter, pressed = `surface4`; disabled = `textFaint`, no events (`gtx = gtx.Disabled()`); height 40 dp (Small 32 dp), radius `rButton`, label `tsLabel`. Icon buttons: 40 dp circle, 22 dp icon; `OnVideo` uses a black 45 % disc behind the icon; `Toggled` uses `colAccent` icon on `surface4`. Each adds `semantic.LabelOp` (label or tip) and `semantic.Button`. Wire the pointer observer and `u.layoutTooltip` at the end of `Layout`; `escape()` calls `dismissTip()` first.

- [ ] **Step 4: Run** the same command — Expected: PASS; whole GUI package — Expected: PASS.

- [ ] **Step 5: Commit** `"Stage 7: interaction base — focus rings, buttons, icon buttons, tooltips"`.

---

### Task 3: Controls and overlays

**Files:**
- Create: `internal/gui/kit_controls.go`, `internal/gui/kit_overlays.go`, `internal/gui/kit_overlays_test.go`, `internal/gui/kit_controls_test.go`

**Interfaces:**
- Consumes: Task 2 (`button`, `iconBtn`, `focusRing`, `focusable`, `fade`).
- Produces:
  - `func (u *UI) chip(gtx, b *widget.Clickable, label string, selected bool) D`
  - `type Status struct{ Label string; Icon *widget.Icon; Color color.NRGBA }`; `func (u *UI) statusChip(gtx, s Status) D` (always icon + text)
  - `func (u *UI) badge(gtx, n int, w layout.Widget) D` (count, hidden at 0) and `func badgeText(n int) string` ("1" … "99", then "99+")
  - `type Segmented struct{ btns []widget.Clickable }`; `func (u *UI) segmented(gtx, s *Segmented, labels []string, icons []*widget.Icon, sel int) (D, int)` — returns the newly picked index or -1; Left/Right arrows move when focused
  - `func (u *UI) switchRow(gtx, b *widget.Clickable, title, desc string, on, disabled bool) D` (whole row toggles; draws the switch)
  - `type Tabs struct{ btns []widget.Clickable }`; `func (u *UI) tabs(gtx, t *Tabs, labels []string, icons []*widget.Icon, sel int) (D, int)` (arrows move)
  - `func (u *UI) slider(gtx, f *widget.Float, label string) D` (arrow keys step 0.05)
  - `func (u *UI) listRow(gtx, b *widget.Clickable, selected bool, w layout.Widget) D`; `func (u *UI) sectionHeader(gtx, title string) D`; `func (u *UI) card(gtx, w layout.Widget) D`
  - `func (u *UI) emptyState(gtx, ic *widget.Icon, title, text string, action *widget.Clickable, actionLabel string) D`; `func (u *UI) spinner(gtx, size unit.Dp) D` (static ring when Reduce motion)
  - Menu: `type MenuItem struct{ Label string; Icon *widget.Icon; Danger bool; Selected bool }`; `func (u *UI) openMenu(owner *widget.Clickable, items []MenuItem, pick func(i int), side TipSide)`; `func (u *UI) menuAnchor(gtx layout.Context, owner *widget.Clickable)` (call right after laying out the owner: draws the open menu with `op.Defer` there); `u.menu` state (`owner, items, pick, sel, side`); `func (u *UI) closeMenu() bool`
  - Dialog: `type Dialog struct{ Title, Text, Confirm string; Danger bool; Body func(gtx layout.Context) layout.Dimensions; OnConfirm func() }`; `func (u *UI) openDialog(d Dialog)`; `func (u *UI) closeDialog() bool`; `func (u *UI) layoutDialog(gtx)`; `func (u *UI) modal() bool` (dialog or sheet open)
  - Sheet: `type SheetSide int` — `SheetLeft, SheetRight, SheetBottom`; `func (u *UI) sheet(gtx, side SheetSide, f *fade, scrim *widget.Clickable, w layout.Widget)` (scrim click closes via the caller; the panel swallows the pointer)
  - Toast: keep `toastFor(msg, d)`; add `func (u *UI) toastErr(msg string)` (6 s, error icon); toast drawn above the bottom bar.
  - Modal rule (decided): while `u.modal()`, the screen is laid out with `gtx.Disabled()` (no events, not focusable) and only the dialog/sheet takes input; this is the focus trap.

- [ ] **Step 1: Write the failing tests:**

```go
func TestKit_MenuKeyboard(t *testing.T) {
	/* owner button + openMenu with 3 items; frame; queue Down, Down, Return key presses; frame;
	   pick called with 2; menu closed (u.menu.owner == nil) */
}

func TestKit_MenuEscReturnsFocus(t *testing.T) {
	/* focus owner via MoveFocus; Enter opens the menu (owner's Clicked → openMenu); u.escape() closes it;
	   two frames; gtx.Focused(owner) is true (check via u.ringTag == owner) */
}

func TestKit_MenuClickOutsideCloses(t *testing.T) { /* openMenu; click far away; frame; menu closed; nothing under the click activated */ }

func TestKit_DialogTrapsFocusAndEsc(t *testing.T) {
	/* openDialog{Title: "Restart camera?", Confirm: "Restart", Danger: true}; MoveFocus forward 5 times; every focused tag
	   belongs to the dialog (u.ringTag is one of the dialog's buttons); Enter on the default (Cancel for Danger) closes without
	   OnConfirm; reopen; u.escape() closes without OnConfirm */
}

func TestKit_DialogEnterConfirmsNonDanger(t *testing.T) { /* Danger false: Return confirms and calls OnConfirm once */ }

func TestKit_SegmentedArrows(t *testing.T) { /* focused segmented with 3 labels, sel 0; Right arrow; picked index 1 */ }

func TestKit_SwitchRowWholeRowToggles(t *testing.T) { /* click at the row's left edge (title text); Clicked fires */ }

func TestKit_StatusChipHasIconAndText(t *testing.T) { /* statusChip with Icon nil panics in tests: every status needs an icon */ }

func TestKit_BadgeText(t *testing.T) {
	for n, want := range map[int]string{1: "1", 99: "99", 100: "99+"} {
		if got := badgeText(n); got != want {
			t.Errorf("badgeText(%d) = %q, want %q", n, got, want)
		}
	}
}
```

- [ ] **Step 2: Run** `go test -count=1 -tags novulkan ./internal/gui/ -run 'Kit_'` — Expected: FAIL to compile.

- [ ] **Step 3: Implement** `kit_controls.go` and `kit_overlays.go` per the interfaces. Menu: `surface3`, 1 dp `outline`, radius `rButton`, rows 36 dp, max height 320 dp then scrolls; flips above when `side == TipAbove`; a transparent full-window click-catcher under it closes it; on close, `u.refocus = owner` and the next frame executes `key.FocusCmd{Tag: owner}`. Dialog: scrim `colScrim`, panel max 440 dp, radius `rCard`, buttons right-aligned (Cancel = Secondary, Confirm = Primary or Danger), the default button focused on open. Sheet: `surface1`, radius `rCard` on the free corners, bottom sheet ≤ 60 % height, side sheets 320 dp; slide 200 ms via `fade`.

- [ ] **Step 4: Run** the same command — Expected: PASS; whole GUI package — Expected: PASS.

- [ ] **Step 5: Commit** `"Stage 7: controls, menus, dialogs, sheets, toasts"`.

---

### Task 4: The shell — destinations, rail, bottom bar, shortcuts, Esc chain, settings fields

**Files:**
- Create: `internal/gui/shell.go`, `internal/gui/shell_test.go`
- Modify: `internal/gui/nav.go` (ScreenSettings, Back, destinations), `internal/gui/ui.go` (`layoutMain`, `handleKeys`, `escape`), `internal/gui/settings.go`, `internal/gui/run.go`, `cmd/tapo-viewer/main.go`, `internal/gui/widgets.go` (top bar no longer used for main screens)

**Interfaces:**
- Consumes: Tasks 1–3.
- Produces:
  - `ScreenSettings` appended to the `Screen` enum (String "settings"); `func (u *UI) ShowSettings()`
  - `type Dest int` — `DestLive, DestEvents, DestSettings`; `func destOf(s Screen) Dest` (Cameras/Grid/Camera → Live; Events/Event → Events; Settings → Settings); `func (u *UI) goDest(d Dest)` (Live goes to the remembered live view: `Settings.LiveView` "grid" → Grid else Cameras)
  - `func (u *UI) layoutShell(gtx, content layout.Widget) layout.Dimensions` — rail (width ≥ 600 dp) or bottom bar (compact; hidden on Camera and Event screens)
  - `u.navRects []image.Rectangle` (window coordinates of each destination target, recorded every frame; tests)
  - `type shortcut struct{ Keys, What, Where string }`; `var shortcuts []shortcut` (the full list, used by the sheet and Settings)
  - `func (u *UI) openShortcuts()` (a Dialog whose Body lists `shortcuts`)
  - Deps: `SetTitle func(string)`, `CanNotify func() bool`, `FFmpegPath func() string`, `Version string` (all may be nil/empty)
  - `func windowTitle(s Screen, camera string) string` — "Tapo Viewer", "Padest — Tapo Viewer", "Events — Tapo Viewer", "Settings — Tapo Viewer"
  - Settings fields (JSON names fixed): `DefQuality string "defaultQuality"` ("" = HD; validated HD/VGA), `KeepControls bool "keepControls"`, `NoSingleKeys bool "noSingleKeys"`, `Panel string "panel"` ("" never set, "none" closed, else "controls" | "ptz" | "events" | "info"; invalid → ""), `HideCamList bool "hideCameraList"`, `LiveView string "liveView"` ("" | "cameras" | "grid"); plus `TextScale`, `ReduceMotion` from Tasks 1–2.
  - Esc chain (decided, in `escape()`): tooltip → menu → dialog → sheet/drawer → camera panel (only when it is a sheet) → grid picker → fullscreen → `Back()`.

- [ ] **Step 1: Write the failing tests** in `shell_test.go`:

```go
func TestShell_Destinations(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	for _, c := range []struct{ d Dest; want Screen }{{DestEvents, ScreenEvents}, {DestSettings, ScreenSettings}, {DestLive, ScreenCameras}} {
		u.goDest(c.d)
		if u.Screen() != c.want {
			t.Fatalf("goDest(%v) → %v, want %v", c.d, u.Screen(), c.want)
		}
	}
	u.ShowGrid()
	u.goDest(DestSettings)
	u.goDest(DestLive)
	if u.Screen() != ScreenGrid {
		t.Fatalf("Live must return to the grid view, got %v", u.Screen())
	}
}

func TestShell_CtrlNumberShortcuts(t *testing.T) {
	/* routed frame; queue key.Event{Name: "2", Modifiers: key.ModShortcut, State: key.Press}; frame → ScreenEvents;
	   "3" → ScreenSettings; "1" → ScreenCameras */
}

func TestShell_RailWideBottomBarCompact(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	frame(u, 1280, 800)
	if len(u.navRects) != 3 || u.navRects[0].Max.X > 80 {
		t.Fatalf("wide: rects %v (rail is 80 dp on the left)", u.navRects)
	}
	frame(u, 400, 700)
	if len(u.navRects) != 3 || u.navRects[0].Min.Y < 700-64 {
		t.Fatalf("compact: rects %v (bottom bar)", u.navRects)
	}
	u.OpenCamera(u.d.Account.Cameras()[0].DeviceID)
	frame(u, 400, 700)
	if len(u.navRects) != 0 {
		t.Fatal("the bottom bar must hide on the camera screen")
	}
}

func TestShell_TabAfterScreenChange(t *testing.T) {
	/* routed: MoveFocus onto the Events rail item; Enter → ScreenEvents; MoveFocus forward; frame; the focused tag is drawn
	   on this screen (u.ringTag != nil and is not a tag of the previous screen's widgets) */
}

func TestShell_EscChainOrder(t *testing.T) {
	/* on the camera screen with fullscreen on and a menu open: escape() closes the menu only; again → fullscreen off;
	   again → ScreenCameras */
}

func TestShell_ShortcutSheet(t *testing.T) {
	/* queue key.Event{Name: "?"} (and separately key.NameF1); frame; u.dialog is open with title "Keyboard shortcuts";
	   Esc closes it */
}

func TestShell_WindowTitle(t *testing.T) {
	var titles []string
	u, a, _ := signedInUI(t, 2)
	u.d.SetTitle = func(s string) { titles = append(titles, s) }
	u.OpenCamera(a.cams[0].DeviceID)
	u.ShowSettings()
	want := []string{a.cams[0].Name() + " — Tapo Viewer", "Settings — Tapo Viewer"}
	if !slices.Equal(titles, want) {
		t.Fatalf("titles %q, want %q", titles, want)
	}
}

func TestSettings_NewFieldsDefaultsAndValidation(t *testing.T) {
	p := t.TempDir() + "/s.json"
	os.WriteFile(p, []byte(`{"defaultQuality":"4K","textScale":3,"panel":"bogus","liveView":"x"}`), 0o600)
	s := LoadSettings(p)
	if s.DefQuality != "" || s.TextScale != 0 || s.Panel != "" || s.LiveView != "" || s.NoSingleKeys || s.KeepControls {
		t.Fatalf("%+v", s)
	}
}
```

- [ ] **Step 2: Run** `go test -count=1 -tags novulkan ./internal/gui/ -run 'Shell_|Settings_New'` — Expected: FAIL to compile.

- [ ] **Step 3: Implement.** Rail: `surface1`, 80 dp, app mark (32 dp) at top, items 56 dp tall with a 56×32 dp pill (`surface4`, accent icon when selected) and the label (`tsCaption`) below; Events wrapped in `badge(newEvents)`; the account icon button at the bottom opens a Menu (email as a disabled item, "Sign out"). Bottom bar: 64 dp, three items with icon + label. `layoutMain` → `layoutShell` around the screen content; fullscreen camera still gets the whole window. Keys: `handleKeys` registers `key.Filter{Name: "1"|"2"|"3", Required: key.ModShortcut}`, `"?"`, `key.NameF1`, Escape, plus the camera keys of Task 7 (registered here as a table `screenKeys` so Task 7 only adds entries). `setScreen` calls `SetTitle(windowTitle(...))` when the title changes. `run.go`: `SetTitle: func(s string) { w.Option(app.Title(s)) }`. `main.go`: `CanNotify: notifier.Available`, `FFmpegPath: feeds.FFmpegPath`, `Version: version()` (from `debug.ReadBuildInfo`, "development build" when `(devel)`). Back(): Settings → the previous destination's screen (Cameras when unknown).

- [ ] **Step 4: Run** the same command — Expected: PASS; whole GUI package — Expected: PASS (older tests that looked for the top bar are updated to the shell in this task).

- [ ] **Step 5: Commit** `"Stage 7: shell — rail, bottom bar, destinations, shortcuts, Esc chain"`.

---

### Task 5: Live screen — header, camera tiles, recent events strip

**Files:**
- Create: `internal/gui/live.go`, `internal/gui/recent.go`, `internal/gui/live_screen_test.go`
- Modify: `internal/gui/cameras.go` (tiles), `internal/gui/events.go` (`frameNo` moves to `UI`), `internal/gui/alerts.go` (strip reload)

**Interfaces:**
- Consumes: Tasks 1–4; `Events.List`, `u.eventSnap`, `badge(f Feed)` (existing status logic), `humanAgo`.
- Produces:
  - `func (u *UI) liveHeader(gtx layout.Context) layout.Dimensions` (title "Live", subtitle "N cameras · M online", [Cameras | Grid] segmented, [1 | 4 | 9] in Grid, refresh icon button "Refresh pictures")
  - `func liveSummary(cams []tapo.Device, online func(tapo.Device) bool) string` — "10 cameras · 8 online"; "1 camera · 1 online"
  - `func camStatus(f Feed, now time.Time) (Status, bool)` — Live (`colLive`, icon), "Offline · since 14:32" (`colOffline`, warning icon), "Connecting…" (`colWarn`); false when unknown
  - `type recentView struct{ items []tapo.Event; gen int; loading bool; drawn bool /* drawn in the last frame */; list widget.List; cards map[string]*widget.Clickable; all widget.Clickable }`; `func (u *UI) reloadRecent()` (List(nil, zero, 12)); `func (u *UI) layoutRecent(gtx) layout.Dimensions`
  - `u.frameNo int` incremented once per `Layout` (replaces `u.evs.frameNo`)
  - Strip rule: shown in the Cameras view when width ≥ 600 dp, height ≥ 600 dp, `u.events() != nil` and there are events; `handleNewEvents` also calls `reloadRecent()` when the Cameras view is showing.

- [ ] **Step 1: Write the failing tests:**

```go
func TestLiveSummary(t *testing.T) {
	cams := cams("a", "b", "c")
	if got := liveSummary(cams, func(d tapo.Device) bool { return d.DeviceID != "c" }); got != "3 cameras · 2 online" {
		t.Fatalf("%q", got)
	}
	if got := liveSummary(cams[:1], func(tapo.Device) bool { return true }); got != "1 camera · 1 online" {
		t.Fatalf("%q", got)
	}
}

func TestCamStatus(t *testing.T) { /* fakeFeed Playing → "Live"; Availability offline at 14:32 → "Offline · since 14:32" with colOffline; unknown → ok false */ }

func TestLive_ViewSwitchRemembered(t *testing.T) {
	/* picking Grid in the header segmented → ScreenGrid and Settings.LiveView == "grid" (saved); goDest(DestLive) from Events returns to Grid */
}

func TestLive_TileArrowKeys(t *testing.T) {
	/* routed at 1280×800 (4 columns): MoveFocus to the first tile; Right → second tile focused (ringTag == u.cardButton(id2));
	   Down → tile 6; Enter → ScreenCamera for that camera */
}

func TestLive_RecentStrip(t *testing.T) {
	/* eventsUI with 20 events; ShowCameras; Drain; frame 1280×800 → u.recent.items has 12; click the first card → ScreenEvent/Events
	   detail for that event; frame 1280×500 (compact height) → strip not drawn (u.recent.drawn == false); no events → not drawn */
}

func TestLive_RecentReloadsOnAlert(t *testing.T) { /* on Cameras view, handleNewEvents with an alert-enabled event → reloadRecent called (fe.lists grows) */ }
```

- [ ] **Step 2: Run** `go test -count=1 -tags novulkan ./internal/gui/ -run 'LiveSummary|CamStatus|Live_'` — Expected: FAIL to compile.

- [ ] **Step 3: Implement.** Tiles: `tileColumns`, gap 16 dp (12 compact), 16:9 picture edge-to-edge with radius `rCard`, bottom scrim gradient (0 → `scrimAlpha`) carrying the name (`tsSubtitle`, `colText`), `statusChip`, and "Updated 3 min ago" (`tsCaption`, `colTextMuted`); offline pictures drawn at 50 % alpha; hover outline `colOutlineStrong`; focus ring; the model is not shown. Arrow keys: each tile's Clickable registers `key.Filter{Focus: btn, Name: arrows}`; on press `gtx.Execute(key.FocusCmd{Tag: next})`, `u.kbd = true`, and `list.ScrollTo(row)`. Recent cards: 176 dp wide, picture 16:9 radius 12, a 4 dp left colour bar (`colPerson` for Person, `colWarn` otherwise) plus the kind icon, camera (`tsLabel`), time (`tsCaption`); "See all" ghost button → Events. Keep the refresher/thumbnail behaviour of stage 3 unchanged.

- [ ] **Step 4: Run** the same command — Expected: PASS; whole GUI package — Expected: PASS.

- [ ] **Step 5: Commit** `"Stage 7: Live screen — header, camera tiles, recent events"`.

---

### Task 6: Grid on the kit, swap alternatives

**Files:**
- Modify: `internal/gui/grid.go`, `internal/gui/grid_test.go`

**Interfaces:**
- Consumes: Tasks 2–5 (`iconBtn`, `openMenu`/`menuAnchor`, `statusChip`, `camStatus`, `segmented`).
- Produces: `gridView` gains `more [gridMax]widget.Clickable` (cell "More" menu), `focus [gridMax]bool` tags via `head[i]`; `func (u *UI) cellMenuItems(i int) []MenuItem` ("Open camera", then "Swap with <name>" for every other cell); the camera picker becomes a Menu anchored to the name bar (`u.grid.open` keeps meaning "picker open for cell i" for the Esc chain).

- [ ] **Step 1: Write the failing tests:**

```go
func TestGrid_SwapWithMenu(t *testing.T) {
	u, _, _, _ := gridUI(t)
	frame(u, 1280, 800)
	before := ids(u.grid.cells)
	items := u.cellMenuItems(0)
	if items[2].Label != "Swap with "+u.grid.cells[2].Name() {
		t.Fatalf("items %v", items)
	}
	u.pickCellMenu(0, 2) // the item for cell 2
	if got := ids(u.grid.cells); got[0] != before[2] || got[2] != before[0] {
		t.Fatalf("cells %v, want 0 and 2 swapped from %v", got, before)
	}
}

func TestGrid_CtrlArrowSwaps(t *testing.T) {
	/* routed 1280×800, layout 4: MoveFocus to cell 0's name bar; queue Right with key.ModShortcut; frame;
	   cells 0 and 1 swapped and focus follows to cell 1 */
}

func TestGrid_PickerIsMenu(t *testing.T) { /* clicking cell 1's name opens u.menu with one item per camera (current one Selected); picking swaps/assigns as TestGrid_PickCamera */ }
```

- [ ] **Step 2: Run** `go test -count=1 -tags novulkan ./internal/gui/ -run 'Grid'` — Expected: FAIL to compile.

- [ ] **Step 3: Implement.** Cells: black video, radius `rCard`, a top scrim bar (36 dp) with the camera name + chevron (the picker owner) and the `statusChip`; at the top right an `iconBtn` "More" (`icons.NavigationMoreVert`) whose Menu is `cellMenuItems` and an `iconBtn` "Open camera" (`OnVideo`); drag on the name bar keeps working (stage 3). The toolbar moves into `liveHeader` (Task 5). `pickCellMenu(i, item int)` runs the chosen item (exported to tests by name; unexported in code).

- [ ] **Step 4: Run** the same command — Expected: PASS; whole GUI package — Expected: PASS.

- [ ] **Step 5: Commit** `"Stage 7: grid on the kit — picker menu, swap menu, Ctrl+arrow swap"`.

---

### Task 7: Camera view — panes, overlay bars, auto-hide, shortcuts

**Files:**
- Create: `internal/gui/panel.go`, `internal/gui/camera_view_test.go`
- Rename: `internal/gui/sidebar.go` → `internal/gui/camlist.go` (`git mv`)
- Modify: `internal/gui/camera.go`, `internal/gui/overlay.go`, `internal/gui/ptz.go` (arrow keys, 1–9), `internal/gui/listen.go`, `internal/gui/ui.go` (`screenKeys` entries)

**Interfaces:**
- Consumes: Tasks 1–6.
- Produces:
  - `type camLayout struct{ list, panel, listDrawer, panelSheet bool }`; `func cameraLayout(w unit.Dp, panelOpen, listHidden bool) camLayout` — ≥ 1600: list (unless hidden) + panel beside; 840–1599: panel beside, list as drawer; < 840: panel as bottom sheet, list as drawer
  - `cameraView` fields: `videoRect image.Rectangle` (the video area in the last frame, window coordinates), `panelOpen bool`, `panelTab int` with constants `tabControls, tabPTZ, tabEvents, tabInfo` (replace `infoOpen` and the old 0/1 tab), `panelBtn, listBtn widget.Clickable`, `panelFade, listFade fade`, `tabsW Tabs`
  - `func (u *UI) togglePanel()` (I key / panel button; opens at the remembered tab; saves `Settings.Panel`), `func (u *UI) setPanelTab(t int)`
  - `func (u *UI) overlayVisible(now time.Time) bool` gains the rules: true while `KeepControls`, focus inside the overlay (`u.focusInOverlay`), a menu open, the volume slider dragged, a PTZ arrow held, the video not Playing
  - `func (u *UI) nextCamera(step int)` (`[` / `]`, wraps)
  - Single-key gate (decided): `func (u *UI) singleKeysOn(gtx layout.Context) bool` — false when `Settings.NoSingleKeys`, when an editor has focus (`u.typing`, set by `field`/editors each frame from `gtx.Focused(editor)`), or when a dialog/menu is open
  - Camera keys: arrows → `ptzUpdate(dir, pressed)` (press/release), `1`–`9` → `gotoPreset(presets[n-1])`, `F` fullscreen, `M` toggleListen, `S` snapshot, `Q` toggleQuality, `I` togglePanel, `[` / `]` nextCamera

- [ ] **Step 1: Write the failing tests** in `camera_view_test.go`:

```go
func TestCameraLayout(t *testing.T) {
	for _, c := range []struct {
		w            unit.Dp
		open, hidden bool
		want         camLayout
	}{
		{1920, true, false, camLayout{list: true, panel: true}},
		{1920, true, true, camLayout{panel: true, listDrawer: true}},
		{1280, true, false, camLayout{panel: true, listDrawer: true}},
		{800, true, false, camLayout{panelSheet: true, listDrawer: true}},
		{400, false, false, camLayout{listDrawer: true}},
	} {
		if got := cameraLayout(c.w, c.open, c.hidden); got != c.want {
			t.Errorf("cameraLayout(%v,%v,%v) = %+v, want %+v", c.w, c.open, c.hidden, got, c.want)
		}
	}
}

func TestCamera_VideoNotSmallerThanBefore(t *testing.T) {
	/* at 1280×800 with the panel closed and no saved panel state, u.cam.videoRect width ≥ 1100 dp (stage 6 had 720) */
}

func TestPanel_DefaultAndRemembered(t *testing.T) {
	/* Settings.Panel "" : frame 1920 → panelOpen true on tabControls; frame 1280 fresh UI → closed;
	   togglePanel + setPanelTab(tabInfo) → Settings.Panel == "info"; reopen the camera → panel open on Info */
}

func TestCamera_ResizeSheetBecomesPanel(t *testing.T) {
	/* panel open at 800 (sheet, u.modal() true); frame at 1280 → panel beside, u.modal() false, the screen takes input again */
}

func TestOverlay_StaysWhileFocusedInside(t *testing.T) {
	/* playing camera; routed; MoveFocus onto the snapshot button; advance the clock 10 s; frame; overlayVisible == true */
}

func TestOverlay_StaysWhileMenuOpen(t *testing.T) { /* quality/HD menu or any overlay menu open; 10 s idle; still visible */ }

func TestOverlay_KeepControlsSetting(t *testing.T) { /* Settings.KeepControls true; 10 s idle; visible */ }

func TestShortcuts_CameraKeys(t *testing.T) {
	/* routed camera screen with fakeControls PTZ capable and presets [a b c]; key "2" → GotoPreset "b"; "M" → listen started;
	   "S" → snapshot toast; "Q" → quality VGA; "I" → panel open; "]" → next camera; Right press/release → Move then StopMove */
}

func TestShortcuts_NotWhileTyping(t *testing.T) {
	/* open the save-position dialog (editor focused); type "S" and "M"; no snapshot, no listen; the editor text is "SM" */
}

func TestShortcuts_SingleKeysOff(t *testing.T) { /* Settings.NoSingleKeys true; "S" does nothing; Ctrl+2 still goes to Events; Esc still works */ }
```

- [ ] **Step 2: Run** `go test -count=1 -tags novulkan ./internal/gui/ -run 'CameraLayout|Camera_|Panel_|Overlay_|Shortcuts_'` — Expected: FAIL to compile.

- [ ] **Step 3: Implement.** Over the video: top scrim bar (56 dp) — back `iconBtn` "Back", name (`tsSubtitle`) + `statusChip`, spacer, "Cameras" `iconBtn` (list drawer; hidden when the list is beside), "Panel" `iconBtn` (`Toggled` when open); bottom scrim bar (64 dp) — HD/SD `segmented` (2 items), Listen `iconBtn` (`Toggled` while listening) + volume `slider` (120 dp, shown while listening), Snapshot, Fullscreen (`TipAbove`). PTZ edge arrows as stage 4 (restyled `OnVideo` 48 dp). Auto-hide uses `fade` (150 ms) and the rules above; a click on the video toggles the overlay, double-click is fullscreen (existing). The panel (`panel.go`): `surface1`, 360 dp beside or bottom sheet, header with `tabs` (Controls · Pan & tilt · Events · Info; Pan & tilt only when the camera can move) and a close `iconBtn`; Task 8 fills the tab bodies (until then they show the existing content). Camera list (`camlist.go`): rows 56 dp with 64×36 picture, name, `statusChip`; selected row `surface4` with an accent bar; the drawer uses `sheet(SheetLeft)`. Update older tests that used `infoOpen`/`panelTab` (Info = 0) to the new fields.

- [ ] **Step 4: Run** the same command — Expected: PASS; whole GUI package — Expected: PASS.

- [ ] **Step 5: Commit** `"Stage 7: camera view — panes, overlay bars, auto-hide rules, shortcuts"`.

---

### Task 8: Camera panel tabs — Controls, Pan & tilt, Events, Info

**Files:**
- Modify: `internal/gui/controls.go`, `internal/gui/ptz.go`, `internal/gui/info.go`, `internal/gui/panel.go`
- Create: `internal/gui/panel_tabs_test.go`

**Interfaces:**
- Consumes: Task 3 (`switchRow`, `segmented`, `chip`, `button`, `openDialog`, `sectionHeader`), Task 7 (`panelTab` constants), `Events.List` (camera filter), `OpenEvent`.
- Produces:
  - Controls tab sections: "Camera" (Status LED, Privacy mode), "Detection" (Motion detection + Sensitivity segmented), "Night vision" segmented (Auto · On · Off), "Alerts" (Desktop alerts switch), "Maintenance" (Restart camera = Danger button → `openDialog{Title: "Restart camera?", Text: "The camera goes offline for about a minute.", Confirm: "Restart", Danger: true}`)
  - Pan & tilt tab: a d-pad (4 `iconBtn`s 48 dp + centre "Stop"), saved positions as `chip`s (click = go to), "Save position" Secondary button → `openDialog` with an editor Body (replaces the old save dialog; `presetName` editor kept)
  - Events tab: `type camEvents struct{ id string; items []tapo.Event; gen int; loading bool; err error; rows map[string]*widget.Clickable }`; `func (u *UI) loadCamEvents(id string)` (List([]string{id}, zero, 10)); rows as `listRow` with 96×54 picture, kind, time; click → `OpenEvent(e)`; empty state "No events in the last 7 days"
  - Info tab: `infoRows` and `statusRows` rendered as label/value rows (`tsCaption` label, `tsBody` value), grouped "Camera", "Connection", "Stream"

- [ ] **Step 1: Write the failing tests:**

```go
func TestPanel_RestartUsesDangerDialog(t *testing.T) {
	/* Controls tab; click Restart → u.dialog open, Danger true; Enter → no Reboot (default is Cancel); reopen; click Restart in the dialog → fakeControls log has "reboot" */
}

func TestPanel_SavePositionDialog(t *testing.T) { /* Pan & tilt tab; Save position → dialog with editor; type "gate"; confirm → SavePreset "gate" */ }

func TestPanel_EventsTabLoadsThisCamera(t *testing.T) {
	/* eventsUI; open camera a; setPanelTab(tabEvents); Drain → fe.lists last == []string{a}; click the first row → u.ev.e.ID is that event */
}

func TestPanel_PTZTabHiddenWhenFixed(t *testing.T) { /* PTZ() false → tab labels are Controls, Events, Info */ }
```

- [ ] **Step 2: Run** `go test -count=1 -tags novulkan ./internal/gui/ -run 'Panel_|Controls_|PTZ_|Info'` — Expected: the new tests FAIL; existing Controls/PTZ/Info tests keep their behaviour assertions (update only the ones that clicked the old restart/save dialogs to drive the new Dialog).

- [ ] **Step 3: Implement** the tab bodies on the kit with the section titles above; every row keeps the stage 4 behaviour (`applyControl`, optimistic switches, reverts, `ptzCall` chains).

- [ ] **Step 4: Run** the same command and the whole GUI package — Expected: PASS.

- [ ] **Step 5: Commit** `"Stage 7: camera panel tabs — controls, pan & tilt, events, info"`.

---

### Task 9: Events — list-detail, filters, rows, player

**Files:**
- Modify: `internal/gui/events.go`, `internal/gui/eventplayer.go`, `internal/gui/events_test.go`
- Create: `internal/gui/events_redesign_test.go`

**Interfaces:**
- Consumes: Tasks 2–4, the stage 5 Events logic (paging, stale, snapshots, `addNewestEvents`).
- Produces:
  - `eventsView` gains `kind int` (`kindAll, kindPerson, kindMotion`), `sel string` (selected event id), `kindSeg Segmented` (rendered as chips), `filterMenu` via `openMenu`
  - `func filterKind(items []tapo.Event, kind int) []tapo.Event` (Person = `tapo.KindLabel == "Person"`; Motion = the rest)
  - `func eventsSplit(w unit.Dp) bool` (≥ 1000 dp)
  - `func (u *UI) selectEvent(e tapo.Event)` — in split mode plays in the right pane without changing screen (closes the previous clip first)
  - `OpenEvent(e)` (decided): when the last drawn width was split-capable (`u.lastWidth ≥ 1000 dp`), go to `ScreenEvents` and `selectEvent(e)`; else stage 5 behaviour (`ScreenEvent`)
  - `u.lastWidth unit.Dp` recorded each `Layout`
  - Player keys: `Space` toggleClip, `←`/`→` `seekClip` ∓/± 5 s of `Duration()`; "Open live view" button → `OpenCamera(e.DeviceID)`
  - Narrowing rule: when `eventsSplit` turns false on `ScreenEvents` while a detail clip plays, the clip is closed (`leaveEvent`) and the selection is kept

- [ ] **Step 1: Write the failing tests:**

```go
func TestFilterKind(t *testing.T) {
	evs := []tapo.Event{evAt("1", "D1", "A", "MOTION"), evAt("2", "D1", "A", "MOTION", "PD"), evAt("3", "D2", "B", "MOTION")}
	if got := filterKind(evs, kindPerson); len(got) != 1 || got[0].ID != "2" {
		t.Fatalf("person %v", got)
	}
	if got := filterKind(evs, kindMotion); len(got) != 2 {
		t.Fatalf("motion %v", got)
	}
}

func TestEvents_SplitSelectsAndPlays(t *testing.T) {
	/* eventsUI 10; NewClip fake; ShowEvents; Drain; frame 1280×800; click the second row → ScreenEvents still, u.evs.sel == items[1].ID,
	   one clip created and playing; click the third → first clip closed, second created */
}

func TestEvents_NarrowOpensScreen(t *testing.T) { /* frame 800×700; click a row → ScreenEvent */ }

func TestEvents_NarrowingStopsDetailClip(t *testing.T) {
	/* split mode with a playing clip; frame at 800 → clip closed (closes == 1), sel kept; frame at 1280 again → no clip until a row is picked */
}

func TestEvents_UpDownMovesSelection(t *testing.T) { /* split: focus the list; Down twice → sel == items[2].ID and that clip plays; Enter in narrow mode opens ScreenEvent */ }

func TestEventPlayer_Keys(t *testing.T) { /* playing fakeClip dur 16 s pos 8 s: Space → Pause; Right → Seek(13 s); Left → Seek(3 s) */ }

func TestEventPlayer_OpenLiveView(t *testing.T) { /* click "Open live view" → ScreenCamera for e.DeviceID; the clip closed */ }

func TestOpenEvent_WideGoesToSplit(t *testing.T) { /* frame 1280; OpenEvent(e) from Cameras → ScreenEvents with sel == e.ID */ }
```

- [ ] **Step 2: Run** `go test -count=1 -tags novulkan ./internal/gui/ -run 'FilterKind|Events_|EventPlayer_|OpenEvent_|Alerts_|Event_'` — Expected: the new tests FAIL; all stage 5 tests (badge, stale, paging, pictures, alerts) still PASS.

- [ ] **Step 3: Implement.** Header: "Events" (`tsDisplay` wide / `tsTitle` compact), a camera dropdown button (Secondary, chevron) opening a Menu ("All cameras" + each camera, current Selected), and three `chip`s All · Person · Motion. List pane 420 dp in split mode with a 1 dp `outline` divider; rows 160×90 picture (120×68 compact), a 4 dp kind colour bar, kind icon + label (`tsLabel`), camera (`tsBody`), time (`tsCaption`), duration chip "0:16" or "No video"; day headers `sectionHeader`. Detail pane: empty state "Select an event" when none; otherwise the player — video fitted 16:9 on black, a control bar (play/pause `iconBtn`, time `m:ss / m:ss`, seek bar 6 dp track with a 14 dp thumb, accent fill), title "Person at Padest", "Wed 23 Dec, 21:40", and "Open live view" (Secondary, camera icon). The full-screen `ScreenEvent` reuses the same player with a back bar.

- [ ] **Step 4: Run** the same command and the whole GUI package — Expected: PASS.

- [ ] **Step 5: Commit** `"Stage 7: Events — list-detail, kind filters, player keys"`.

---

### Task 10: The Settings screen

**Files:**
- Create: `internal/gui/settingsview.go`, `internal/gui/settingsview_test.go`
- Modify: `internal/gui/camera.go` (`cameraQuality` uses `DefQuality`), `internal/gui/listen.go` (volume shared)

**Interfaces:**
- Consumes: Tasks 2–4 (`sectionHeader`, `switchRow`, `segmented`, `slider`, `button`), `Deps.CanNotify`, `Deps.Notify`, `Deps.FFmpegPath`, `Deps.Version`, `Settings`.
- Produces: `type settingsView struct{ list widget.List; signOut, test widget.Clickable; alerts map[string]*widget.Clickable; quality, scale Segmented; keep, motion, keys widget.Clickable; vol widget.Float }`; `func (u *UI) layoutSettings(gtx layout.Context) layout.Dimensions`; `func (u *UI) sendTestNotification()`.
- Sections and copy (fixed):
  - **Account** — the email; "Sign out" (Danger).
  - **Alerts** — "Show a desktop notification when a camera sees motion or a person. Alerts check every 30 seconds while the app is open."; one switch row per camera (title = camera name; same setting as the Controls tab); "Send a test notification" (Secondary) → `Notify("Tapo Viewer", "Desktop alerts are working.", nil)`; when `CanNotify` is false the note "This system has no notification tool, so desktop alerts can't be shown." replaces the button.
  - **Video** — "Quality for new cameras" segmented HD · SD (`DefQuality` "" / "VGA"); "Keep video controls visible" switch; "Listening volume" slider (`Settings.Volume`, applied with `applyVolume`).
  - **Appearance & accessibility** — "Text size" segmented 90 % · 100 % · 110 % · 125 % · 150 %; "Reduce motion" switch ("Turns off animations and pulsing dots"); "Single-key shortcuts" switch ("Keys like F, M and S in the camera view. Turn off if they get in the way.").
  - **Keyboard shortcuts** — the `shortcuts` table.
  - **About** — "Tapo Viewer" + `Version` (or "development build"), "FFmpeg: <path>", "Settings: <folder>", "Snapshots: <SnapshotDir>".
- Layout: one column, max 720 dp, centred; each section a `card`.

- [ ] **Step 1: Write the failing tests:**

```go
func TestSettings_AlertSwitchSharesControlsSetting(t *testing.T) {
	/* ShowSettings; click camera b's alert row → Settings.AlertOn(b) false (saved); the Controls tab switch for b reads off */
}

func TestSettings_TestNotification(t *testing.T) {
	/* Notify fake records calls; CanNotify true; click "Send a test notification"; Drain → one call ("Tapo Viewer", "Desktop alerts are working.") */
}

func TestSettings_NoNotificationTool(t *testing.T) { /* CanNotify false → no test button; the note text is drawn (search recorded labels via u.lastTexts in tests) */ }

func TestSettings_TextSizeApplies(t *testing.T) { /* pick 125 % → Settings.TextScale == 1.25, saved; scaled(m).PxPerSp == 1.25*m.PxPerSp */ }

func TestSettings_DefaultQualityForNewCameras(t *testing.T) {
	/* pick SD → DefQuality "VGA"; cameraQuality(unseen id) == relay.SD (VGA); a camera with its own saved HD stays HD */
}

func TestSettings_SignOut(t *testing.T) { /* click Sign out → ScreenSignIn */ }
```

(`u.lastTexts []string` — every string drawn by `u.text` in the last frame, recorded only when `u.recordTexts` is true; tests set it.)

- [ ] **Step 2: Run** `go test -count=1 -tags novulkan ./internal/gui/ -run 'Settings_'` — Expected: FAIL.

- [ ] **Step 3: Implement** per the interfaces and copy above.

- [ ] **Step 4: Run** the same command and the whole GUI package — Expected: PASS.

- [ ] **Step 5: Commit** `"Stage 7: Settings screen"`.

---

### Task 11: Sign-in, starting, FFmpeg missing, offline; remove the old widgets

**Files:**
- Modify: `internal/gui/signin.go`, `internal/gui/noffmpeg.go`, `internal/gui/offline.go`, `internal/gui/ui.go` (`layoutStarting`), `internal/gui/responsive.go`
- Remove (`git rm` — files tracked in git, recoverable from history): `internal/gui/widgets.go`, `internal/gui/theme.go` after moving any still-used helpers (`appMark`, `fill`, `rrect`, `layoutAt`, `friendly` already in nav.go) into `kit.go`/`tokens.go`
- Modify: `README.md`

**Interfaces:**
- Consumes: Tasks 1–3.
- Produces: sign-in card (max 400 dp, `surface2`, radius `rCard`): app mark 48 dp, "Tapo Viewer" (`tsTitle`), "Sign in with your TP-Link account" (`tsBody`, muted), email field, password field with a show/hide `iconBtn` ("Show password"/"Hide password"), "Stay signed in" checkbox row, "Sign in" Primary button (Busy while signing in), error row with `icWarning` + `colError` text. Focus order: email → password → show → stay signed in → Sign in; Enter submits from either field. Starting: app mark + `spinner` + "Connecting to Tapo…". FFmpeg missing and offline: `emptyState` with their existing texts and actions (Retry / Try again, retry countdown).

- [ ] **Step 1: Write the failing tests:**

```go
func TestSignIn_FocusOrder(t *testing.T) {
	/* routed signInUI: MoveFocus ×5 records u.ringTag/editor focus sequence: email editor, password editor, show button, remember, submit */
}

func TestSignIn_EnterSubmitsFromPassword(t *testing.T) { /* type email + password; Return in the password field → fakeAccount SignIn called once */ }

func TestNoOldWidgets(t *testing.T) {
	// The old ad-hoc styles are gone: every screen uses the kit.
	for _, f := range []string{"widgets.go", "theme.go"} {
		if _, err := os.Stat(f); err == nil {
			t.Errorf("%s still exists", f)
		}
	}
}
```

- [ ] **Step 2: Run** `go test -count=1 -tags novulkan ./internal/gui/ -run 'SignIn_|NoOldWidgets|Nav_'` — Expected: the new tests FAIL; Nav tests PASS.

- [ ] **Step 3: Implement** the screens; replace every remaining use of `accentButton`, `smallButton`, `segment`, `chip`(old), `choice`, `choiceRow`, `qualityPill`, `statusChip`(old), `layoutButton`, `banner`, `iconButton`, `panel`, `modalPanel`, `modalBackdrop`, `sizeClass`, `cardColumns`, `colSurface`/`colSurfaceHover`/`colBorder`/`colTextDim` with kit equivalents; `git rm internal/gui/widgets.go internal/gui/theme.go`. README: a "Using the app" section (destinations, Live/Grid, camera view panes and panel tabs, Events list-detail, Settings) and a "Keyboard shortcuts" table generated from `shortcuts` by hand; an "Accessibility" paragraph (keyboard, focus, text size, reduce motion; desktop screen readers can't read Gio apps yet).

- [ ] **Step 4: Run** the whole GUI package, `go vet -tags novulkan ./...`, `make cross`, `make gui gui-windows` — Expected: all PASS.

- [ ] **Step 5: Commit** `"Stage 7: sign-in and status screens on the kit; old widgets removed; README"`.

---

### Task 12: Every size and scale, screenshots, live check

**Files:**
- Create: `internal/gui/layout_matrix_test.go`
- Modify: `internal/gui/screens_test.go` (new shots), `internal/gui/live_test.go` (`TestLive_Screens` new shots)

**Interfaces:**
- Consumes: everything above; `u.navRects`.
- Produces: screenshots in `internal/gui/testdata/screens/` (old files replaced; `git rm` the ones no longer produced).

- [ ] **Step 1: Write the failing test:**

```go
func TestLayout_EverySizeAndScale(t *testing.T) {
	sizes := []image.Point{{360, 480}, {599, 700}, {600, 700}, {839, 700}, {840, 800}, {1199, 800}, {1200, 800}, {1599, 900}, {1600, 900}, {2560, 1440}}
	for _, scale := range []float64{1, 1.5} {
		for _, sz := range sizes {
			u, a, fe := eventsUI(t, 20)
			u.d.Settings.TextScale = scale
			for _, show := range []func(){u.ShowCameras, u.ShowGrid, u.ShowEvents, u.ShowSettings, func() { u.OpenCamera(a.cams[0].DeviceID) }} {
				show()
				u.Drain()
				frame(u, sz.X, sz.Y) // must not panic
				if u.Screen() == ScreenCamera {
					continue // detail screen: navigation hidden on compact, back button instead
				}
				for _, r := range u.navRects {
					if r.Dx() < 32 || r.Dy() < 32 || !r.In(image.Rect(0, 0, sz.X, sz.Y)) {
						t.Errorf("scale %v size %v screen %v: nav target %v", scale, sz, u.Screen(), r)
					}
				}
			}
			_ = fe
		}
	}
}
```

- [ ] **Step 2: Run** `go test -count=1 -tags novulkan ./internal/gui/ -run Layout_EverySizeAndScale` — Expected: PASS if Tasks 4–11 hold the rules; any failure is fixed in the owning screen (record a ruling if a rule had to change).

- [ ] **Step 3: Screenshots.** Update `screens_test.go` so `TAPO_SCREENSHOTS=1` renders: `signin-{400,800,1280}`, `live-{400,800,1280,1920}`, `live-recent`, `grid-{400,1280}`, `grid-menu`, `camera-{400,1280,1920}`, `camera-panel-{controls,ptz,events,info}`, `camera-sheet-800`, `events-{400,1280}`, `events-split-1280`, `event-player`, `settings-{400,1280}`, `shortcuts`, `dialog-restart`, `noffmpeg-800`, `offline-800`, `tooltip`, `focus-ring`. Run `TAPO_SCREENSHOTS=1 go test -count=1 -tags novulkan ./internal/gui/ -run Screens` and look at every image (Read tool); fix what looks wrong (overlaps, clipped text, contrast) before committing. `git rm` stale screenshots no test produces.

- [ ] **Step 4: Live check (read-only, the user's saved session, Padest first).** Update `TestLive_Screens` to shoot `live-cameras`, `live-camera-padest` (panel open on Info) and `live-events-split`; run `TAPO_LIVE=1 TAPO_SCREENSHOTS=1 go test -count=1 -tags novulkan ./internal/gui/ -run 'Live_Screens|Live_Events'` — Expected: PASS; the images show real pictures, Padest live video and real events. No control changes.

- [ ] **Step 5: Full verification and commit.** Run `go test -race -count=1 -tags novulkan ./...`, `make cross`, `make gui gui-windows` — Expected: all PASS. Commit `"Stage 7: layout matrix, screenshots, live check"`.

---

## Final checks (after Task 12)

- Run: `go test -race -count=1 -tags novulkan ./...` — Expected: every package `ok`.
- Run: `make cross && make gui gui-windows` — Expected: success; `dist/tapo-viewer-linux-amd64` and the Windows apps rebuilt.
- Run: `grep -rn "accentButton\|smallButton\|qualityPill\|modalPanel\|colTextDim\|sizeClass(" internal/gui/*.go` — Expected: no output.
- Then the whole-branch review (opus) with this plan's Review Focus.
