# Stage 7c: Polish Round — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make the stage 7b GUI feel finished:
- no visible defects or lying states;
- motion where 7b was static;
- new quick paths: a quick switcher, digital zoom, event stepping, unseen
  dots, Try now, a snapshot card, copy in Info;
- 7b's deferred minors.

**Architecture:** All work is inside `internal/gui` (plus a rename in
`internal/appearance`, one `RetryNow` in `internal/video`, and an
`OpenFolder` hook in `cmd/tapo-viewer`), on 7b's systems:
- the springs and fades of `motion.go`;
- the materials of `materials.go`;
- the kit of `kit*.go`.

There is no new package and no new module.
- *Kit and visuals:* T1–T4.
- *Motion:* T5–T9.
- *Quick paths and screens:* T10–T14.
- *Housekeeping and close-out:* T15–T16.

**Tech Stack:** Go 1.27.1, Gio v0.10.3 (`-tags novulkan`), FFmpeg subprocess (unchanged).

**Spec:** `docs/superpowers/specs/2026-12-25-tapo-go-design.md`, section "Stage 7c: polish round *(rev 7)*". The 7b and 7 sections still govern anything 7c does not change.

## Global Constraints

- **Commands and builds:**
  - Every go command runs with `GOTMPDIR=$HOME/tapo-go/.superpowers/tmp`.
  - Test command: `go test -race -count=1 -tags novulkan ./...`.
  - Builds: `make cross` and `make gui gui-windows` pass at the end of
    every task.
- **Dependencies:** no new module downloads. Clipboard writes use Gio's
  `clipboard.WriteCmd`.
- **Goroutines:** the UI goroutine never waits. Greyscale conversion and
  `OpenFolder` run in the background.
- **Reduce motion:** every new transition is instant. The new loops (the
  refresh spin) stop. `newTestUI` turns Reduce motion on; motion tests turn
  it off and drive the clock.
- **Frames:** a settled UI requests no frame. Timers (scrollbar hide,
  snapshot card, transport hide, zoom locator) request exactly one frame at
  their deadline. Loops pace at 66 ms.
- **Contrast:** AA in both appearances (7b's rules). Everything on video
  glass uses `darkPalette` colours.
- **Nothing lost:** every stage 1–7b feature, shortcut and setting stays.
  New keys:
  - `Ctrl+K` / `⌘K`: quick switcher;
  - `+` / `-` / `0`: zoom, camera view;
  - `F`: clip fullscreen, event player;
  - `J` / `K`: older / newer event.
- **Inputs during motion:** a closing panel is inert. Input acts on the
  target state at once.
- **Commit trailer** (every commit):
  ```
  Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
  Claude-Session: https://claude.ai/code/session_01H9C4wYuxNzwdSgFfnxuLTs
  ```
- **Branch:** `stage7c-ui-polish`, from `stage7b-mac-style` (c7882f0).

## Review Focus

- **Reopen during exit.** Preferences or the floating inspector, closed and
  reopened within its 180 ms exit, ends open and takes clicks at once. A
  closing panel never takes a click meant for the screen below. Tests:
  - `TestPrefs_ReopenDuringClose` (T7);
  - `TestInspector_ReopenDuringSlideOut` (T7);
  - `TestPrefs_ClosingPanelInert` (T7).
- **New timers settle.** The scrollbar fade, snapshot card, transport
  hide, zoom locator, badge pop and refresh spin each leave no pending
  frame once done. Test: `TestIdle_NewAnimationsSettle` (T16).
- **Zoom against other video gestures.** A drag pans and never toggles the
  controls. A double-click still toggles fullscreen. Zoom resets on switch
  and quality change. Snapshot saves the full frame. Tests:
  - `TestZoom_DragPansNotOverlay` (T12);
  - `TestZoom_ResetsOnSwitchAndQuality` (T12);
  - `TestZoom_SnapshotFullFrame` (T12).
- **Switcher edge cases.** No cameras, no matches, 60-character names, and
  opening on the camera view in fullscreen all work, and Esc closes only
  the switcher. Tests:
  - `TestSwitcher_NoResults` (T11);
  - `TestSwitcher_LongNameEllipsizes` (T11);
  - `TestSwitcher_EscClosesOnlySwitcher` (T11).
- **Offline without any picture.** An offline camera that never had a
  thumbnail shows the glyph on black (no crash, no spinner), and Try now is
  hidden for feeds without `RetryNow`. Tests:
  - `TestOffline_NoThumbnail` (T3);
  - `TestTryNow_HiddenWithoutSupport` (T3).

---

### Task 1: Kit fixes — badge, switch, ring, text size, checkbox, menu scale, context origin

**Files:**
- Modify: `internal/gui/sidebar.go` (`countPill`)
- Modify: `internal/gui/kit_controls.go` (switch drawing)
- Modify: `internal/gui/prefs.go` (appearance ring, text size)
- Modify: `internal/gui/kit_form.go` (checkbox)
- Modify: `internal/gui/kit_overlays.go` (menu scale, context origin)
- Test: `internal/gui/kit7c_test.go`

**Interfaces:**
- Produces: `countPill(gtx, n, onAccent)`:
  - resets `gtx.Constraints.Min`;
  - is centred in its row: a capsule ≥ 18 dp high, 6 dp horizontal
    padding;
  - its scale pops from 1.25 to 1 (bouncy) when `n` rises, keyed by an
    anim tag per pill.
- Produces: disabled switches draw their normal colours at 40 % opacity.
- Produces: the appearance-preview ring is deferred (it escapes the
  clickable clip).
- Produces: Text size uses a `Segmented`. `textSizeChips` is removed.
- Produces: `menuState` gains a `sc spring`: scale 0.96 → 1, snappy.
- Produces: `contextMenu` takes the origin from the secondary-press
  event's `Position`.

- [ ] **Step 1: Write failing tests:**
  - `TestBadge_CentredCapsule`: the sidebar with 3 new events at 1280×800.
    The badge's red pixels span ≤ 24 dp vertically, and its vertical centre
    is within 1 dp of the Events label's centre.
  - `TestBadge_PopsWhenCountRises`: motion on, 3 → 5. 30 ms later the
    badge is wider than its settled width; at 600 ms it is settled.
  - `TestSwitch_DisabledKeepsTrack`: a switch drawn under `gtx.Disabled()`.
    The track pixel differs from the group fill by ≥ 12 in some channel,
    in both appearances.
  - `TestAppearanceRing_NotClipped`: Preferences › Appearance. Accent
    pixels appear at the selected preview's left and right edges (−3 dp
    and +3 dp).
  - `TestTextSize_Segmented`: the Text size row has a Segmented with 5
    options. Clicking "125 %" sets `Settings.TextScale = 1.25`.
  - `TestCheckbox_TickTiming`: motion on. At 50 % of the tick duration the
    drawn tick covers 40–60 % of its path length. Measure ink along the
    stroke against `len32(a,b)`, which now returns the length, not its
    square.
  - `TestMenu_ScaleSpring`: motion on. The menu's width at 16 ms is
    strictly between 96 % and 100 % of its settled width, independent of
    opacity.
  - `TestContextMenu_OriginFromPress`: press at P, then move the pointer
    20 dp away in the same frame. The menu's origin equals P.
- [ ] **Step 2: Run** `go test -tags novulkan -run 'TestBadge_|TestSwitch_DisabledKeepsTrack|TestAppearanceRing|TestTextSize_Segmented|TestCheckbox_TickTiming|TestMenu_ScaleSpring|TestContextMenu_OriginFromPress' ./internal/gui/`. Expected: FAIL.
- [ ] **Step 3: Implement.** Remove `u.badge` and `TestBadge_PopsOnChange`
  (their job moves to `countPill`), with a ledger line.
- [ ] **Step 4: Run** the full suite. Expected: PASS.
- [ ] **Step 5: Commit** `Stage 7c: kit fixes — centred popping badge, disabled switch track, unclipped ring, text size segmented`.

### Task 2: Overlay scrollbars and list fades

**Files:**
- Create: `internal/gui/scroll.go`, `internal/gui/scroll_test.go`
- Modify: `internal/gui/controls.go`, `events.go`, `grid.go`, `info.go`, `live.go`, `prefs.go`, `shell.go` (shortcuts sheet), `recent.go` (if it scrolls)

**Interfaces:**
- Produces: `type scrollState struct{ list widget.List; f fade; lastAct time.Time; hover, drag bool; ... }`.
- Produces: `func (u *UI) scrollList(gtx layout.Context, s *scrollState, n int, el layout.ListElement) layout.Dimensions`:
  - lays out `s.list.List` at full width;
  - draws the overlay thumb (spec metrics);
  - handles track hover, drag and page clicks;
  - requests one frame at `lastAct + 1 s` to start the fade.
- Produces: `func (u *UI) bottomFade(gtx layout.Context, s *scrollState, bg color.NRGBA)`: a 16 dp gradient while `s.list.Position` isn't at the end.
- Produces: every `material.List` call and the shortcuts sheet's bare
  `widget.List` use `scrollList`.

- [ ] **Step 1: Write failing tests:**
  - `TestScroll_TakesNoWidth`: Live at 1280×800, sidebar docked. The tile
    column's right margin equals its left margin (±1 dp). The rightmost
    tile edge equals the grid's rightmost cell edge.
  - `TestScroll_HiddenUntilScrolled`: Events with 30 rows. No thumb pixels
    at rest. After a wheel scroll, thumb pixels appear within 3 dp of the
    right edge.
  - `TestScroll_FadesAfterIdle`: motion on. Visible at 0.9 s after the
    scroll, fading at 1.15 s, gone at 1.4 s. Once settled, no frame is
    pending.
  - `TestScroll_WidensOnHover`: the thumb is 6 dp wide, and 10 dp while
    the pointer is over the track.
  - `TestScroll_DragMovesList`: dragging the thumb down 100 px moves
    `Position.First` forward.
  - `TestScroll_HiddenWhenFits`: Events with 2 rows. No thumb after a
    scroll.
  - `TestShortcuts_LastRowReachable`: open the shortcuts sheet at 1280×700
    and scroll to the end. The text "← / →" is inside the sheet's
    rectangle, and a bottom fade shows before scrolling.
- [ ] **Step 2: Run** those tests. Expected: FAIL.
- [ ] **Step 3: Implement** `scroll.go`, and replace every list.
- [ ] **Step 4: Run** the full suite. Expected: PASS.
- [ ] **Step 5: Commit** `Stage 7c: overlay scrollbars that fade, and fades on cut lists`.

### Task 3: Honest states on video — colours, offline, failed, Try now, no-picture controls

**Files:**
- Modify: `internal/gui/camera.go` (`videoOverlay`)
- Modify: `internal/gui/overlay.go` (`viewStatus`, `statusDot`, Snapshot and HD/SD disabled)
- Modify: `internal/gui/grid.go` (cell overlay)
- Modify: `internal/gui/recent.go`, `internal/gui/live.go` (chip icon colours on glass)
- Modify: `internal/video/feed.go` (`RetryNow`), plus its test
- Test: `internal/gui/states7c_test.go`

**Interfaces:**
- Produces: `func onVideo(c color.NRGBA) color.NRGBA` maps a light-palette
  status colour to its `darkPalette` twin (Live, Warn, Error, Offline,
  Person, Motion, AccentText). Every draw on video glass or `videoTint`
  goes through it.
- Produces: `videoOverlay(gtx, st video.Status, av video.Availability, since time.Time, poster paint.ImageOp, hasPoster bool, small bool, retry func())`:
  - offline: greyscale poster or black, `icOffline`, "Offline", and
    "since …";
  - failed: `icWarning` in `darkPalette.Warn`.

  A non-nil `retry` shows the "Try now" button (camera view, and grid
  cells ≥ 200 dp wide).
- Produces: `viewStatus()` returns `Status{Label: "Offline", Icon: icOffline, Color: darkPalette.Offline}` when offline and not playing. Failed returns `Status{"Not playing", icWarning, darkPalette.Warn}`.
- Produces: `type retrier interface{ RetryNow() }`. The UI shows Try now
  only when the feed implements it. `(*video.Feed).RetryNow()` cancels the
  pending retry wait and starts a session at once (a no-op while playing
  or not acquired).
- Produces: while the camera view has no picture, the Snapshot and HD/SD
  controls are drawn and laid out under `gtx.Disabled()` (dimmed), and
  their tooltips still show.

- [ ] **Step 1: Write failing tests:**
  - `TestOffline_CameraViewSaysOffline`: the feed is `Offline` (since a
    known time) and Connecting. The labels include "Offline", none
    contains "Connecting", and the chip label is "Offline".
  - `TestOffline_GridCellSaysOffline`: the same, in a 4-grid cell.
  - `TestOffline_NoThumbnail`: offline, never a thumbnail. The overlay
    draws the glyph on black and no activity indicator is drawn (no
    pending loop frame).
  - `TestFailed_ChipAndOverlayAgree`: failed. The chip dot's colour equals
    `darkPalette.Warn`, and the overlay glyph's colour equals
    `darkPalette.Warn`.
  - `TestVideoGlass_DarkColoursInLight`: light appearance. The Person chip
    icon on a recent card draws `darkPalette.Person`, and the Connecting
    dot draws `darkPalette.Warn`.
  - `TestTryNow_CallsRetry`: a fake feed with `RetryNow`, failed. Clicking
    "Try now" calls it once.
  - `TestTryNow_HiddenWithoutSupport`: a fake feed without `RetryNow`. No
    "Try now" label.
  - `TestNoPicture_SnapshotDisabled`: no frame yet. Clicking Snapshot
    saves nothing and HD/SD doesn't change quality. Once a frame arrives,
    both work.
  - In `internal/video`: `TestFeed_RetryNowStartsAtOnce`: a failed feed
    waiting 10 s starts a new session within 100 ms of `RetryNow()`.
- [ ] **Step 2: Run** those tests. Expected: FAIL.
- [ ] **Step 3: Implement.** Adapt any 7b test that asserted "Connecting…"
  for an offline feed, with a ledger line.
- [ ] **Step 4: Run** the full suite. Expected: PASS.
- [ ] **Step 5: Commit** `Stage 7c: honest video states — offline, failed, Try now, dark colours on glass`.

### Task 4: Camera-view chrome — capsule placement, toasts above controls, snapshot card

**Files:**
- Modify: `internal/gui/overlay.go` (capsule rows)
- Modify: `internal/gui/kit_overlays.go` (toast bottom offset)
- Modify: `internal/gui/snapshot.go` (flash and card)
- Modify: `internal/gui/ui.go` (`Deps.OpenFolder`)
- Create: `cmd/tapo-viewer/openfolder.go` (per OS, background `exec`)
- Test: `internal/gui/chrome7c_test.go`

**Interfaces:**
- Consumes: `onVideo` (T3).
- Produces: `func capsuleY(bar, capsule, margin int) (inBar bool)`.
  `layoutControls` places the top and bottom capsules in the letterbox bar
  when `bar ≥ capsule + 2*margin`, else inside the picture, 12 dp from its
  edge.
- Produces: `u.toastLift int`: the camera view and event player set it to
  the bottom capsule's height + its margin + 12 dp, and `layoutToast` adds
  it.
- Produces: the snapshot-saved toast becomes `u.snapCard{img paint.ImageOp; path string; at time.Time; hover bool; show widget.Clickable; f fade; x spring}`.
  `Deps.OpenFolder func(path string) error` may be nil. Errors toast
  "Couldn't open the folder".
- Produces: `u.flash fade` draws white over the picture, from 0.6 opacity
  to 0 in 120 ms.

- [ ] **Step 1: Write failing tests:**
  - `TestCapsules_InsidePictureWhenBarThin`: a 1280×760 window with a 16:9
    frame (bar 20 px). The top capsule's rectangle lies inside the picture
    rectangle.
  - `TestCapsules_InBarWhenTall`: 1280×1000 (bar 140 px). The top
    capsule's rectangle lies inside the bar.
  - `TestToast_AboveBottomCapsule`: a toast on the camera view. Its
    rectangle doesn't intersect the bottom capsule.
  - `TestSnapshotCard_ShowsFileNameAndFolder`: save a snapshot (fake dir).
    The labels include "Snapshot saved" and the base name, but not the
    directory. "Show in folder" calls `OpenFolder` with the full path.
  - `TestSnapshotCard_HiddenFolderButtonWithoutHook`: `OpenFolder` is nil,
    so there is no "Show in folder".
  - `TestSnapshotCard_DismissesAndHoverHolds`: motion on. Gone after 5 s.
    Hovered at 4.9 s, it is still there at 7 s. After leaving, gone 5 s
    later.
  - `TestSnapshot_Flash`: motion on. At 30 ms the picture centre is
    brighter than before. At 200 ms it is back.
- [ ] **Step 2: Run** those tests. Expected: FAIL.
- [ ] **Step 3: Implement.** `openfolder.go`:
  - Linux/BSD: `xdg-open <dir>`;
  - macOS: `open -R <path>`;
  - Windows: `explorer /select,<path>`.

  Start the process with `cmd.Start()`, and reap it with `Wait` in a
  goroutine.
- [ ] **Step 4: Run** the full suite and `make cross`. Expected: PASS.
- [ ] **Step 5: Commit** `Stage 7c: capsules clear the letterbox edge, toasts clear the controls, snapshot card with Show in folder`.

### Task 5: Posters and the camera-open zoom

**Files:**
- Modify: `internal/gui/live.go` (tile rects)
- Modify: `internal/gui/grid.go` (cell rects, cell poster)
- Modify: `internal/gui/camera.go` (poster, zoom-in, `switchCamera` poster)
- Modify: `internal/gui/shell.go` / `nav.go` (skip the push transition when zooming)
- Test: `internal/gui/poster7c_test.go`

**Interfaces:**
- Produces: `u.tileRects map[string]image.Rectangle`: window rects of
  Live tiles and grid cells, recorded each frame (cleared per frame).
- Produces: `func (u *UI) posterFor(id string) (paint.ImageOp, image.Point, bool)`: the tile picture, or the SD feed's `Thumbnail()`.
- Produces: `cam.zoomFrom image.Rectangle; cam.zoomX, zoomY, zoomW, zoomH spring`.
  `openCameraFrom(id string, from image.Rectangle)` is used by tiles and
  cells; plain `OpenCamera` passes an empty rect.
- Produces: the camera view draws the poster (contain-fit, dimmed 30 %,
  with the activity indicator) until the first frame, then cross-fades in
  250 ms. `switchCamera` uses the new camera's poster when it has one.
- Produces: grid cells that aren't playing draw the poster, dimmed, under
  the overlay.

- [ ] **Step 1: Write failing tests:**
  - `TestOpen_ZoomsFromTile`: motion on. Click a tile; at 60 ms the
    poster's rectangle lies strictly between the tile's rectangle and the
    picture rectangle; at 600 ms it equals the picture rectangle.
  - `TestOpen_NoPushWhenZooming`: the screen transition's offset is 0
    during the zoom.
  - `TestOpen_PosterUntilFirstFrame`: no frame. The picture area shows the
    poster's colours (dimmed), not black. After the first frame, the frame
    cross-fades in.
  - `TestOpen_ReduceMotionNoZoom`: Reduce motion on. The poster is at the
    picture rectangle on the first frame.
  - `TestGrid_StartingCellShowsPoster`: a 4-grid with feeds starting. Each
    cell's centre pixel isn't black.
  - `TestSwitch_UsesNewCameraPoster`: `]` to a camera with a thumbnail.
    The picture area shows the new thumbnail's colour, not the old frame.
- [ ] **Step 2: Run** those tests. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the full suite. Expected: PASS.
- [ ] **Step 5: Commit** `Stage 7c: cameras open by zooming from their tile; posters until the first frame`.

### Task 6: Sidebar motion and the inactive window

**Files:**
- Modify: `internal/gui/sidebar.go`, `internal/gui/shell.go`
- Modify: `internal/gui/run.go` (`ConfigEvent.Focused`)
- Modify: `internal/gui/palette.go` (`SelInactive`)
- Modify: `internal/gui/events.go` (selected row)
- Test: `internal/gui/sidebar7c_test.go`

**Interfaces:**
- Produces: `u.side.dockX spring`: the docked sidebar's offset and the
  content origin follow it (smooth) when `Ctrl+\` docks or hides on wide
  windows. It snaps on first layout and on window resize.
- Produces: one `u.side.selY spring` for every sidebar row: the selection
  capsule slides between Library and camera rows.
- Produces: `u.setWindowFocused(bool)`, called from `run.go` on
  `app.ConfigEvent`. `Palette.SelInactive`: dark #3A3A3C, light #DCDCE0.
  While unfocused, selected sidebar rows and the selected event row use it
  with `colText`.

- [ ] **Step 1: Write failing tests:**
  - `TestSidebar_DockSprings`: motion on, at 1280 wide. After `Ctrl+\`
    hides the docked sidebar, at 60 ms the content origin lies strictly
    between the docked x and 0.
  - `TestSidebar_ResizeSnaps`: the window goes from 1280 to 1400. The
    content origin is final on the next frame.
  - `TestSidebar_CameraSelectionSlides`: motion on, on the camera view
    with the sidebar shown. Switch from camera 1 to camera 3; at 40 ms the
    capsule's top lies between the two rows.
  - `TestSidebar_InactiveWindowNeutral`: `setWindowFocused(false)`. The
    Live row's fill is `SelInactive` and its text is `colText`. Focused
    again, the fill is the accent.
  - `TestEvents_InactiveWindowNeutral`: the same for the selected event
    row.
- [ ] **Step 2: Run** those tests. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the full suite. Expected: PASS.
- [ ] **Step 5: Commit** `Stage 7c: sidebar docks with a spring, one sliding selection, neutral selection when the window is inactive`.

### Task 7: Exit motion — floating inspector, Preferences; Preferences tabs and height; About

**Files:**
- Modify: `internal/gui/camera.go` (`floatingPanel`)
- Modify: `internal/gui/prefs.go`
- Test: `internal/gui/exit7c_test.go`

**Interfaces:**
- Produces: `cam.floatOut fade` and `cam.floatX spring`. The floating
  inspector keeps drawing, inert (`gtx.Disabled()` + `pointer.PassOp`),
  while it slides 24 dp right and fades over 180 ms.
- Produces: `prefsState.closing bool`. `layoutPrefs` draws the closing
  panel inert, fading and scaling to 0.96. `openPrefs` during the close
  reverses the fade from its value.
- Produces: `prefsState.tabF fade` cross-fades the body on a tab change.
  `prefsState.h spring` holds the panel height: the content's measured
  height, clamped to [320 dp, min(600 dp, window − 48 dp)]. It snaps on
  open.
- Produces: About: the name and version labels are centred. A section
  with no title gets a `gap4` top inset.

- [ ] **Step 1: Write failing tests:**
  - `TestInspector_SlidesOut`: motion on, at 900 dp (floating). Close; at
    60 ms the panel's pixels are still drawn and shifted right; at 300 ms
    they are gone.
  - `TestInspector_ReopenDuringSlideOut`: close, then reopen at 60 ms. At
    400 ms it is fully open, and a click on its tab works.
  - `TestPrefs_FadesOnClose`: motion on. Close; at 60 ms the panel's
    opacity is between 0 and 1; at 300 ms there is no panel.
  - `TestPrefs_ClosingPanelInert`: close, then at 30 ms click where the
    close button was. Preferences stays closed, and the click reaches the
    screen below (a Live tile under that point opens).
  - `TestPrefs_ReopenDuringClose`: close, then `Ctrl+,` at 60 ms. At
    400 ms it is open, and a tab click works.
  - `TestPrefs_HeightFitsContent`: the About tab's panel height is below
    600 dp, and the General tab's height differs from About's.
  - `TestPrefs_TabCrossFade`: motion on. At 40 ms after a tab change, the
    new tab's title pixels are partly transparent.
  - `TestAbout_Centred`: the name label's centre x is within 2 dp of the
    icon's centre x. The hero card's top is ≥ 16 dp below the tab
    separator.
- [ ] **Step 2: Run** those tests. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the full suite. Expected: PASS.
- [ ] **Step 5: Commit** `Stage 7c: inspector and Preferences animate out; Preferences fits its content and cross-fades tabs`.

### Task 8: Live polish — recent strip motion, card radii, refresh spin

**Files:**
- Modify: `internal/gui/recent.go`, `internal/gui/live.go`
- Test: `internal/gui/live7c_test.go`

**Interfaces:**
- Produces: recent cards use `u.anim(card)`: hover lifts them 2 dp with
  `shadowMd`, and a press scales them to 0.98. The hover outline and focus
  ring have radius 8, and the outline is `colControlEdge`.
- Produces: `u.recentArrows fade`: the arrows show while the strip is
  hovered or focused.
- Produces: `u.recentScroll spring`: an arrow click targets one page and
  the list offset follows it (smooth). A wheel or drag stops the spring.
- Produces: `u.refreshing bool` drives a rotating refresh glyph
  (`op.Affine` around its centre, 1 turn/s, 66 ms pacing).
  `refreshNow` no longer toasts on start.

- [ ] **Step 1: Write failing tests:**
  - `TestRecent_CardHoverLifts`: motion on. A hovered card's top edge is
    2 dp higher after 300 ms.
  - `TestRecent_ArrowsOnlyOnHover`: no arrow pixels at rest; present while
    the pointer is over the strip.
  - `TestRecent_ArrowScrollsSmoothly`: motion on. After an arrow click, at
    60 ms the offset is strictly between the start and the target.
  - `TestRecent_HoverOutlineRadiusAndColour`: the outline pixel at the
    card corner (radius 8) is `colControlEdge`, in light.
  - `TestRefresh_SpinsNoToast`: start a refresh with a blocking fake. No
    toast. The glyph's pixels differ between two frames 100 ms apart. Once
    it's done, no frame is pending.
- [ ] **Step 2: Run** those tests. Expected: FAIL.
- [ ] **Step 3: Implement.** Adapt the 7b test that expected the
  "Refreshing cameras…" toast, with a ledger line.
- [ ] **Step 4: Run** the full suite. Expected: PASS.
- [ ] **Step 5: Commit** `Stage 7c: recent strip lifts, hides its arrows until hovered and scrolls smoothly; refresh spins`.

### Task 9: Grid — drag placeholder and swap preview, double-click, layout icons, resize snaps

**Files:**
- Modify: `internal/gui/grid.go`, `internal/gui/icons.go` (`icGrid1`, `icGrid4`, `icGrid9`), `internal/gui/live.go` (picker)
- Test: `internal/gui/grid7c_test.go`

**Interfaces:**
- Produces: while dragging, the source slot draws the placeholder, and
  the hovered target's `cellAnim` targets the source rect. It retargets
  its own rect when the hover leaves.
- Produces: a double-click on a cell opens that camera (through
  `openCameraFrom`, T5).
- Produces: the layout picker is a `Segmented{IconOnly: true}` with the
  three grid glyphs and the tooltips "1 camera", "4 cameras", "9 cameras".
- Produces: `cellAnim` snaps when the area size changes; layout changes
  and swaps animate.

- [ ] **Step 1: Write failing tests:**
  - `TestGrid_DragPlaceholder`: during a drag, the source slot's centre
    pixel is `colControl` (±6), not black.
  - `TestGrid_SwapPreview`: motion on. Hover the drag over cell 2; at
    300 ms cell 2's animated rect is near the source rect. Move away; it
    returns.
  - `TestGrid_DoubleClickOpens`: double-click cell 3, and the screen is
    the camera view for cell 3's camera.
  - `TestGrid_LayoutPickerIcons`: the picker has the tooltips "1 camera",
    "4 cameras" and "9 cameras", and no "1"/"4"/"9" text labels.
  - `TestGrid_ResizeSnaps`: motion on. Resize the window; on the next
    frame the cell rects equal the layout rects.
- [ ] **Step 2: Run** those tests. Expected: FAIL.
- [ ] **Step 3: Implement.** Adapt 7b grid tests that relied on the digit
  labels, with a ledger line.
- [ ] **Step 4: Run** the full suite. Expected: PASS.
- [ ] **Step 5: Commit** `Stage 7c: grid drag shows a placeholder and swap preview; double-click opens; icon layout picker`.

### Task 10: Event player — stepping, keys, clip end, fullscreen clips, auto-hiding transport, seek bubble

**Files:**
- Modify: `internal/gui/eventplayer.go`, `internal/gui/events.go` (keys), `internal/gui/ui.go` (Esc chain)
- Test: `internal/gui/player7c_test.go`

**Interfaces:**
- Produces: `func (u *UI) stepEvent(dir int)`: −1 newer, +1 older, through
  the filtered rows. The selection moves, the list scrolls to the row, and
  the clip opens.
- Produces: chevron-up and chevron-down icon buttons in the event detail
  toolbar ("Newer event (↑)", "Older event (↓)"), disabled at the ends.
- Produces: `eventKeys` handles ↑/↓ and K/J globally on Events and the
  event detail, unless typing or modal.
- Produces: `ev.ended bool` (clip state Ended). The clip-end overlay shows
  "Replay" (seek 0, then play) and "Next event" (`stepEvent(+1)`, hidden at
  the end).
- Produces: `ev.full bool`. `F` or a double-click on the clip toggles
  window fullscreen showing only the player. Esc leaves fullscreen before
  anything else.
- Produces: `ev.tHide fade` and `ev.lastMove`: the transport hides 3 s
  after the last move while playing. Any move shows it.
- Produces: the seek thumb grows 12 → 16 dp on hover. A time bubble
  (`fmtDur`) is drawn above the pointer x.

- [ ] **Step 1: Write failing tests:**
  - `TestPlayer_ChevronsStep`: on the detail of the second event, "Older
    event" opens the third and "Newer event" opens the first. The newer
    button is disabled on the first event.
  - `TestEvents_ArrowKeysWithoutFocus`: no focused row. ↓ selects the next
    row, J does the same, K goes back.
  - `TestEvents_KeysIgnoredWhileTyping`: the switcher field or a modal is
    open, so ↓ does nothing.
  - `TestPlayer_ClipEndOverlay`: the fake clip reaches Ended. The labels
    include "Replay" and "Next event". Replay seeks to 0 and plays. On the
    last event there is no "Next event".
  - `TestPlayer_FKeyFullscreen`: F calls `Deps.Fullscreen(true)`, and the
    sidebar and toolbar aren't drawn. Esc calls `Fullscreen(false)`.
  - `TestPlayer_TransportAutoHides`: motion on, playing. Visible at 2.9 s
    after the last move, gone by 3.4 s. A move shows it again.
  - `TestPlayer_SeekBubble`: hovering the seek bar at 50 % shows a label
    with the half-duration text.
- [ ] **Step 2: Run** those tests. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the full suite. Expected: PASS.
- [ ] **Step 5: Commit** `Stage 7c: step through events from the player; clip end, fullscreen clips, auto-hiding transport`.

### Task 11: Quick switcher (Ctrl+K)

**Files:**
- Create: `internal/gui/switcher.go`, `internal/gui/switcher_test.go`
- Modify: `internal/gui/ui.go` (layer and Esc chain), `internal/gui/shell.go` (key, shortcut list), `internal/gui/kit_overlays.go` (`modal()` includes the switcher)

**Interfaces:**
- Produces: `type switcherState struct{ open bool; q widget.Editor; sel int; f fade; sc spring; rows []switchItem; btns []widget.Clickable; scrim tapArea }`.
- Produces: `type switchItem struct{ cam *tapo.Device; dest string; label string }`.
- Produces: `func switchMatches(items []switchItem, q string) []switchItem`:
  prefix, then substring, then subsequence, case-insensitive, stable
  within each rank, at most 8.
- Produces: `func (u *UI) openSwitcher()`, `closeSwitcher() bool`, and
  `layoutSwitcher(gtx)`. Enter opens a camera (`OpenCamera`) or goes to a
  destination. Alt+Enter on a camera calls `showInGrid`.

- [ ] **Step 1: Write failing tests:**
  - `TestSwitchMatches_Ranking`: cameras "Padest", "dem_aj", "varot_durs"
    and "verev_aj", in that order.
    - "aj" → [dem_aj, verev_aj]: both substrings, in sidebar order.
    - "va" → [varot_durs, verev_aj]: a prefix, then a subsequence ("v…a").
  - `TestSwitcher_CtrlKOpensAndFocuses`: Ctrl+K on Live opens it, and the
    field is focused.
  - `TestSwitcher_EnterOpensCamera`: type "pad", press Enter, and the
    screen is the camera view for Padest.
  - `TestSwitcher_AltEnterShowsInGrid`: Alt+Enter on Padest puts the grid
    on screen with Padest in cell 1.
  - `TestSwitcher_GoToItems`: "eve" lists "Events", and Enter goes there.
  - `TestSwitcher_NoResults`: "zzz" shows "No results", and Enter does
    nothing.
  - `TestSwitcher_LongNameEllipsizes`: a 60-character camera name stays
    inside the popover's rectangle.
  - `TestSwitcher_EscClosesOnlySwitcher`: on the camera view in
    fullscreen, Esc closes the switcher and fullscreen stays.
  - `TestSwitcher_ArrowsMoveSelection`: ↓ twice, then Enter, opens the
    third result.
- [ ] **Step 2: Run** those tests. Expected: FAIL.
- [ ] **Step 3: Implement.** Add "Ctrl+K — Quick switcher" to the shortcut
  list.
- [ ] **Step 4: Run** the full suite. Expected: PASS.
- [ ] **Step 5: Commit** `Stage 7c: quick switcher (Ctrl+K)`.

### Task 12: Digital zoom on the live picture

**Files:**
- Create: `internal/gui/zoom.go`, `internal/gui/zoom_test.go`
- Modify: `internal/gui/camera.go` (draw through the zoom), `internal/gui/overlay.go` (input), `internal/gui/ui.go` (keys)

**Interfaces:**
- Produces: `type zoomState struct{ level, cx, cy spring; target float32; lastChange time.Time; f fade; dragFrom f32.Point; dragging bool }`.
- Produces: `func zoomRect(pic image.Rectangle, level, cx, cy float32) image.Rectangle`:
  the frame's destination rect for a zoom level centred on the normalised
  point (cx, cy). It is clamped so the picture always covers its rect.
- Produces: `func (z *zoomState) at(p f32.Point, pic image.Rectangle, factor float32)`
  zooms toward p, keeping the frame point under p fixed.
- Produces: wheel input zooms by ×1.25 per notch (clamped to 1–4). A drag
  pans when level > 1 and suppresses the click toggle. `+`, `-` and `0`
  are handled on the camera view. The locator inset and the HUD level
  label fade out 1.5 s after the last change. `switchCamera` and
  `toggleQuality` reset the zoom.

- [ ] **Step 1: Write failing tests:**
  - `TestZoomRect_KeepsPointUnderCursor`: zoom ×2 at (0.25, 0.25) of the
    picture. The frame point under the cursor is the same before and
    after.
  - `TestZoomRect_ClampsToPicture`: zoom ×4 at a corner. The rect still
    covers the picture rect.
  - `TestZoom_WheelZooms`: scroll up over the picture. After settling, a
    known frame pixel near the centre is drawn larger (a test-frame
    feature's width doubles at ×2 within ±1 px).
  - `TestZoom_KeysPlusMinusZero`: `+` gives 1.25×, `+` again 1.5625×, `0`
    gives 1×.
  - `TestZoom_DragPansNotOverlay`: at 2×, a drag of 100 px moves the
    picture, and the controls' visibility is unchanged.
  - `TestZoom_DoubleClickStillFullscreen`: at 2×, a double-click calls
    `Fullscreen(true)`.
  - `TestZoom_ResetsOnSwitchAndQuality`: zoom, then `]`, gives level 1.
    Zoom, then HD/SD, gives level 1.
  - `TestZoom_SnapshotFullFrame`: at 3×, Snapshot saves an image with the
    frame's full size and pixels.
  - `TestZoom_LocatorFades`: motion on. The locator is visible after a
    zoom, gone 1.7 s later, and no frame is pending.
- [ ] **Step 2: Run** those tests. Expected: FAIL.
- [ ] **Step 3: Implement.** Use the spec's metrics. The HUD shows "2.0×"
  (one decimal place).
- [ ] **Step 4: Run** the full suite. Expected: PASS.
- [ ] **Step 5: Commit** `Stage 7c: digital zoom on the live picture`.

### Task 13: Events list — unseen dots, arrivals, filtered empty states, toolbar kind control, inspector link

**Files:**
- Modify: `internal/gui/events.go`
- Modify: `internal/gui/settings.go` (`EventsSeenAt`)
- Modify: `internal/gui/panel.go` or the inspector events tab file ("Show all in Events")
- Test: `internal/gui/events7c_test.go`

**Interfaces:**
- Produces: `Settings.EventsSeenAt time.Time` (JSON `events_seen_at`,
  zero = never), saved when leaving Events. On entering, `ev.seenBefore`
  captures it.
- Produces: rows with `Time > seenBefore` (and a non-zero `seenBefore`)
  that weren't selected this visit draw a 6 dp accent dot before the kind
  icon.
- Produces: `ev.arrive map[string]*spring`: rows added by
  `addNewestEvents` grow from height 0 to h (smooth) with their opacity.
- Produces: empty filtered lists show the spec's sentence and a "Show all"
  button (kind = All, camera = all).
- Produces: at content width ≥ 800 dp, the kind Segmented is in the
  toolbar's trailing items, before the camera filter.
- Produces: the inspector Events tab ends with "Show all in Events", which
  sets the camera filter and goes to Events.
- Produces: the header count reads "30+ events".

- [ ] **Step 1: Write failing tests:**
  - `TestEvents_UnseenDots`: `EventsSeenAt` = 12:00. Events at 13:00 and
    11:00. Only the 13:00 row has an accent dot. Selecting it removes the
    dot.
  - `TestEvents_FirstRunNoDots`: zero `EventsSeenAt`, so no dots.
  - `TestEvents_SeenSavedOnLeave`: leaving Events sets `EventsSeenAt` to
    now, and it is saved.
  - `TestEvents_ArrivalsGrowIn`: motion on. A new event arrives; at 60 ms
    its row height is strictly between 0 and h.
  - `TestEvents_FilteredEmptyShowAll`: kind Person and a camera with no
    person events. The labels include "No person events from <camera>" and
    "Show all". Clicking it resets both filters.
  - `TestEvents_KindInToolbarWhenWide`: at 1280 the kind control's
    rectangle lies within the toolbar's rows. At 600 it is below.
  - `TestInspector_ShowAllInEvents`: the button opens Events filtered to
    the camera.
  - `TestEvents_CountCopy`: with 30 and more pages, the label is
    "30+ events".
- [ ] **Step 2: Run** those tests. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the full suite. Expected: PASS.
- [ ] **Step 5: Commit** `Stage 7c: unseen-event dots, arriving rows, filtered empty states, kind control in the toolbar`.

### Task 14: Info, PTZ icon, sign-in error, screenshot-test fixes

**Files:**
- Modify: `internal/gui/info.go`, `internal/gui/ptz.go`, `internal/gui/signin.go`
- Modify: `internal/gui/screens7_test.go` (tooltip.png), `internal/gui/events_test.go` (events-empty.png)
- Test: `internal/gui/info7c_test.go`

**Interfaces:**
- Produces: Info uses `panelGroupFill` groups and `formRow` rows with
  `Alignment: layout.Baseline`. MAC, IP and Device ID values are
  clickables that write the value with `clipboard.WriteCmd` and toast
  "Copied".
- Produces: Save position uses `icAdd`.
- Produces: the sign-in error label sits under the password field, in a
  reserved-height slot (always laid out; empty text when there is no
  error).

- [ ] **Step 1: Write failing tests:**
  - `TestInfo_Grouped`: the Info tab's rows sit on a `panelGroupFill`
    background, and label and value baselines match (±1 px).
  - `TestInfo_ClickCopies`: clicking the MAC value issues a
    `clipboard.WriteCmd` with that text (read back through the router's
    clipboard). The toast says "Copied".
  - `TestPTZ_SavePositionPlus`: the Save position button draws the plus
    icon (compare with `icAdd` drawn alone).
  - `TestSignin_ErrorNoJump`: the card's rectangle is the same before and
    after an error appears.
  - The screenshot tests are fixed to show their subjects, and they are
    looked at.
- [ ] **Step 2: Run** those tests. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the full suite. Expected: PASS.
- [ ] **Step 5: Commit** `Stage 7c: grouped Info with click-to-copy; steady sign-in card; screenshot tests show their subjects`.

### Task 15: Housekeeping — dead code, appearance package, startup scheme, greyscale off the UI goroutine, weak tests

**Files:**
- Modify: `internal/appearance/detect_linux.go` → `detect_portal.go` (git mv; build tags)
- Modify: `internal/gui/nav.go` / `palette.go` (detect context, `LastScheme`), `internal/gui/settings.go`
- Modify: `internal/gui/imgcache.go` (background grey, fast paths)
- Modify: dead-code files (`kit_controls.go` Tabs, `Status.Pulse`, placeholders), and the stale `layoutPTZ` comment
- Modify: `internal/gui/shell7b_test.go`, `layout_matrix_test.go`, `idle_test.go` (weak tests)
- Test: `internal/gui/house7c_test.go`

**Interfaces:**
- Produces: `Settings.LastScheme string` ("dark" / "light" / ""), written
  when detection answers. `applyAppearance` uses it until the first
  answer.
- Produces: `u.stopCtx`, cancelled in `Stop()`. Detection uses it.
- Produces: `grayOf(img)` has fast paths for `*image.RGBA` and
  `*image.YCbCr`. `tileState.gray` starts the conversion with `u.run` and
  returns the colour picture until it's done.

- [ ] **Step 1: Write failing tests:**
  - `TestStartup_UsesLastScheme`: `LastScheme` = "light" and a detect
    that blocks. The first frame's background is `lightPalette.Bg`.
  - `TestStartup_SavesDetectedScheme`: detection answers light, and
    `LastScheme` is saved as "light".
  - `TestDetect_CancelledOnStop`: `Stop()` cancels the detect context
    (the fake sees `ctx.Done()`).
  - `TestGray_FastPathsMatchAt`: for RGBA and YCbCr inputs, the output
    equals the generic `At` result.
  - `TestGray_OffUIGoroutine`: an offline tile's first frame returns
    without converting (a counter), and a later frame shows grey.
  - Strengthened tests:
    - `TestSidebar_LongNamesEllipsize` asserts the label's right edge is
      inside the row (it fails if the truncation is removed — check by
      breaking it once);
    - `TestShell_NoBottomBar` drops the tautology;
    - `TestMatrix_LargeTextSmallWindows` covers every screen's toolbar;
    - the layout matrix includes the camera view.
- [ ] **Step 2: Run** those tests. Expected: FAIL (the new ones).
- [ ] **Step 3: Implement**, and remove the dead code (the build proves
  there are no callers).
- [ ] **Step 4: Run** the full suite, `go vet`, `make cross`, and
  `GOOS=freebsd go build ./internal/appearance/`. Expected: PASS.
- [ ] **Step 5: Commit** `Stage 7c: housekeeping — startup scheme, detection context, background greyscale, dead code, stronger tests`.

### Task 16: Matrix, idle check, screenshots, README, live check

**Files:**
- Modify: `internal/gui/idle_test.go`, `internal/gui/layout_matrix_test.go`, `internal/gui/screens7b_test.go` (7c screens), `README.md`

- [ ] **Step 1: Write failing or new tests:**
  - `TestIdle_NewAnimationsSettle`: motion on. After each of the
    following, once settled, no frame is pending:
    - a scroll (scrollbar fade);
    - a snapshot (card dismissed);
    - a playing clip with no moves (transport hidden; the clip's own
      frames come from the fake);
    - a zoom (locator gone);
    - a badge pop;
    - a finished refresh.
  - `TestMatrix_BothAppearances` gains the switcher open, the zoomed
    camera view, the clip-end overlay and the filtered empty state.
- [ ] **Step 2: Run.** Expected: FAIL where something overflows or keeps
  redrawing; fix it.
- [ ] **Step 3: Screenshots.** Run `TAPO_SCREENSHOTS=1` for every changed
  screen, in light and dark at 400/800/1280/1920, plus `7c-switcher`,
  `7c-zoom`, `7c-snapshot-card`, `7c-offline-camera`, `7c-clip-end` and
  `7c-events-unseen`. Look at each. Fix what looks wrong, with a test
  where the defect is a behaviour.
- [ ] **Step 4: README.** Cover the quick switcher, zoom, event stepping
  and its keys, clip fullscreen, Try now, the snapshot card, copy in Info
  and unseen dots, and update the shortcuts table.
- [ ] **Step 5: Live check (read-only, saved session, Padest):**
  - zoom on the HD picture;
  - the snapshot card (saving into the snapshot folder is a local file
    write, as in 7b);
  - the switcher;
  - stepping through real events to a clip end.

  No camera setting is changed, and no FFmpeg is left running.
- [ ] **Step 6: Run** the full suite, `make cross` and `make gui
  gui-windows`. Expected: PASS.
- [ ] **Step 7: Commit** `Stage 7c: matrix, idle check for new animations, screenshots, README`.
