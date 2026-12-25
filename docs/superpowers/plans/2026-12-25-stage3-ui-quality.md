# Stage 3 — A More User-Oriented App Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make Tapo Viewer pleasant to use: camera cards with live/offline status and fresh pictures, a camera sidebar, controls over the video that hide by themselves, immersive fullscreen, an info panel, HD/SD quality, and grid layouts 1/4/9 with drag-to-swap.

**Architecture:** Quality becomes a first-class parameter (relay → account hubs → video feeds keyed by camera *and* quality). Feeds report availability and thumbnail age; a `video.Refresher` refreshes stale camera pictures one at a time while the cameras screen is open. The GUI gains a sidebar/drawer, an overlay control bar with auto-hide (pointer Move events + the UI clock), an info sheet, window-mode sync from `app.ConfigEvent`, and a grid with a layout switch and drag (`gesture.Drag`) to swap cells.

**Tech Stack:** Go 1.27, Gio v0.10.3 (`gesture.Click`, `gesture.Drag`, `io/pointer`, `app.ConfigEvent`), stage-1/2 packages. No new dependencies.

**Spec:** `docs/superpowers/specs/2026-12-25-tapo-go-design.md` — "Stage 3: a more user-oriented app *(rev 2)*" plus the rev-1 GUI section. Branch: `stage3-ui-quality` (from `stage2-native-gui`).

## Global Constraints

- Everything from stages 1–2 holds: `CGO_ENABLED=0` for non-GUI packages (`make cross`), GUI tests with `-tags novulkan`, `make gui` / `make gui-windows` build, UI goroutine never blocks, colours and size classes as in the spec.
- No new Go dependencies.
- Qualities are exactly `relay.QualityHD = "HD"` and `relay.QualitySD = "VGA"` (the relay's resolution names). Camera view default HD; grid cells SD; the CLI keeps SD.
- The refresher opens at most one extra stream at a time and only while the cameras screen is shown; pictures older than 10 min (or missing) are refreshed; each visit ends at the first frame, an offline answer, or 20 s.
- Overlay controls hide after 3 s without pointer movement while playing; always visible otherwise.
- Every screenshot test is looked at after rendering (`TAPO_SCREENSHOTS=1 go test -tags novulkan ./internal/gui/ -run Screens`).
- Every commit ends with:
  `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>` and
  `Claude-Session: https://claude.ai/code/session_01H9C4wYuxNzwdSgFfnxuLTs`

## Review Focus

1. Switching quality while watching → the picture returns within a few seconds and the old quality's stream stops (Task 5 `TestQualityToggle_SwitchesFeed`).
2. The refresher must not disturb the user: it shares a feed the user is watching, never runs two streams at once, and stops at once when the cameras screen is left (Task 2 `TestRefresher_*`, Task 3 `TestCameras_RefresherLifecycle`).
3. Clicking through cameras quickly in the sidebar → every feed acquired is released, nothing keeps streaming (Task 4 `TestSidebar_QuickSwitching`).
4. A 3×3 grid on a modest computer → nine SD streams, started 1.5 s apart, CPU stays bounded (Task 6 `TestGridLayout_NineUsesSD`, Task 7 resource check).
5. Fullscreen entered/left by Esc, double-click, the button or the window manager → the app's state always matches the window (Task 5 `TestWindowModeSync`).

---

### Task 1: Quality as a parameter; settings for layouts

**Files:**
- Modify: `internal/relay/wire.go` (`PreviewJSON`), `internal/relay/negotiate.go`, `internal/relay/session.go`, `internal/account/{account.go,manager.go}`, `internal/video/feeds.go`, `internal/gui/{ui.go,settings.go,grid.go}`, `cmd/tapo-viewer/main.go`, `cmd/tapo-go/cmd_capture.go`
- Test: `internal/relay/wire_test.go`, `internal/relay/negotiate_test.go`, `internal/account/account_test.go`, `internal/video/feed_test.go`, `internal/gui/{settings_test.go,grid_test.go}`

**Interfaces:**
- Produces:
  - `type Quality string`; `const QualityHD Quality = "HD"; const QualitySD Quality = "VGA"` (package `relay`)
  - `func PreviewJSON(seq int, q Quality) string` — `"resolutions": ["<q>"]`
  - `StreamInfo.Quality Quality`; `func (n *Negotiator) StreamInfo(ctx, s *tapo.Session, d tapo.Device, q Quality) (*StreamInfo, error)` (the `Resolution` field goes away; the request body's `resolution` is `q`); `relay.Dial` sends `PreviewJSON(0, info.Quality)` (empty → SD)
  - `func (a *Account) HubAt(d tapo.Device, q relay.Quality) *hub.Hub` (one manager per quality); `Hub(d)` stays = `HubAt(d, QualitySD)` for the CLI/server; `StreamInfo(ctx, d)` uses SD
  - `video.HubSource` becomes `interface{ HubAt(d tapo.Device, q relay.Quality) *hub.Hub }`; `func (fs *Feeds) Get(d tapo.Device, q relay.Quality) *Feed` (one per id+quality, shared thumbnail path per camera)
  - `gui.Feeds` becomes `interface{ Get(d tapo.Device, q relay.Quality) Feed }`
  - `Settings{ Grid []string; GridLayout int /* 1, 4 or 9; 0 → 4 */; Quality map[string]string /* device id → "HD"/"VGA" */ }`
  - `func gridCells(cams []tapo.Device, saved []string, n int) []tapo.Device` (n = 1, 4 or 9; fewer cameras → fewer cells)

- [ ] **Step 1: Write the failing tests**

```go
func TestPreviewJSON_Quality(t *testing.T)   // PreviewJSON(0, QualityHD) contains `"resolutions": ["HD"]`; QualitySD → ["VGA"]
func TestStreamInfo_Quality(t *testing.T)     // request body resolution == "HD" for QualityHD; info.Quality == QualityHD
func TestAccount_HubPerQuality(t *testing.T)  // signed in: HubAt(d, HD) != HubAt(d, SD); each stable on repeat; Hub(d) == HubAt(d, SD)
func TestFeeds_PerQuality(t *testing.T)       // Get(d, HD) != Get(d, SD); Get(d, HD) twice → same feed
func TestSettings_RoundTrip(t *testing.T)     // extend: GridLayout 9 and Quality{"D1":"HD"} survive Save/Load; missing GridLayout loads as 4
func TestGridCells_Layouts(t *testing.T)      // 12 cams: n=9 → 9 cells in order; n=1 → 1; saved ids keep their cells for n=9 too
```

- [ ] **Step 2: Run** `go test -tags novulkan ./internal/relay/ ./internal/account/ ./internal/video/ ./internal/gui/` → FAIL.
- [ ] **Step 3: Implement**; update every caller (gui uses SD in the grid, the camera view's stored quality or HD).
- [ ] **Step 4: Run** `go test -race -tags novulkan ./... && make cross` → PASS.
- [ ] **Step 5: Commit** `"Quality (HD/SD) as a stream parameter; settings for grid layouts"`.

---

### Task 2: Availability, thumbnail age, refresher, device refresh

**Files:**
- Create: `internal/video/refresher.go`
- Modify: `internal/video/feed.go`, `internal/account/account.go`
- Test: `internal/video/refresher_test.go`, `internal/video/feed_test.go`, `internal/account/account_test.go`

**Interfaces:**
- Produces:
  - `type Availability int` with `Unknown, Online, Offline`; `func (f *Feed) Availability() (Availability, time.Time)` — `Online` at the first frame of a session; `Offline` when a session ends with an error whose chain has `Permanent() bool == true` (relay "device offline"); time = when it was learned
  - `func (f *Feed) ThumbTime() time.Time` — when the saved picture was taken (file mtime when loaded from disk; zero when none)
  - `type RefreshFeed interface{ Acquire(); Release(); Status() Status; ThumbTime() time.Time }`
  - `func NewRefresher(get func(tapo.Device) RefreshFeed, maxAge, visit time.Duration, now func() time.Time) *Refresher`; `func (r *Refresher) Start(cams []tapo.Device)` (restarts with this list); `func (r *Refresher) Stop()` (releases the camera being visited, waits for the goroutine)
  - `func (a *Account) Refresh(ctx context.Context) error` — re-fetches the device list (keeps the old list on error)

Refresher loop: for each camera in order whose `ThumbTime` is zero or older than `maxAge`: `Acquire`; wait until `Status().State` is `Playing` (the first frame) or `Failed`, or `visit` elapses; `Release`; next. After a full pass, sleep until the oldest picture turns `maxAge` old (or 1 min), then pass again. One camera at a time.

- [ ] **Step 1: Write the failing tests**

```go
func TestFeed_AvailabilityOnline(t *testing.T)   // loop relay: after playing → Online, time set
func TestFeed_AvailabilityOffline(t *testing.T)  // hub whose Dial returns an upstream ending with a Permanent() error → Offline
func TestFeed_ThumbTimeFromDisk(t *testing.T)     // write a JPEG at ThumbPath with mtime 2026-12-25 10:00 → new feed's ThumbTime() equals it
func TestRefresher_VisitsStaleOnly(t *testing.T)  // fake feeds: A fresh (ThumbTime now), B stale, C none → B then C acquired+released, A untouched
func TestRefresher_OneAtATime(t *testing.T)       // fake feeds never reach Playing: at most 1 acquired at any instant; each released after `visit`
func TestRefresher_StopReleases(t *testing.T)     // Stop during a visit → that feed released, no further Acquire
func TestAccount_Refresh(t *testing.T)            // cloud adds a camera → after Refresh, Cameras() has it; cloud down → Refresh errors, list unchanged
```

- [ ] **Step 2: Run** `go test ./internal/video/ ./internal/account/` → FAIL.
- [ ] **Step 3: Implement**.
- [ ] **Step 4: Run** `go test -race ./internal/video/ ./internal/account/` → PASS.
- [ ] **Step 5: Commit** `"Feed availability and thumbnail age; background picture refresher"`.

---

### Task 3: Camera cards with status and fresh pictures

**Files:**
- Modify: `internal/gui/{cameras.go,ui.go,nav.go}`, `cmd/tapo-viewer/main.go`
- Test: `internal/gui/cameras_test.go`, `internal/gui/screens_test.go`

**Interfaces:**
- Consumes: Task 2.
- Produces:
  - `gui.Feed` gains `Availability() (video.Availability, time.Time)` and `ThumbTime() time.Time`
  - `gui.Account` gains `Refresh(ctx context.Context) error`
  - `Deps.Refresher interface{ Start([]tapo.Device); Stop() }` (nil-safe)
  - `func humanAgo(d time.Duration) string` — < 1 min "just now", < 60 min "N min ago", < 24 h "N h ago", else "N days ago"
  - `func badge(f Feed) (label string, c color.NRGBA, ok bool)` — Playing → "Live" (accent); Availability Offline → "Offline" (`#9AA0A6` on dark); else none

Rules: entering the cameras screen starts the refresher with the cameras, leaving stops it; a background `Account.Refresh` runs on entering when the last one is older than 1 min and every 5 min while shown (results replace the list; new cameras appear). Cards: badge chip (12 sp, rounded) top-left over the picture; the model line becomes "C100 · Updated 3 min ago" when `ThumbTime` is set. Card feeds come from `Feeds.Get(d, SD)` (thumbnails are per camera).

- [ ] **Step 1: Write the failing tests**

```go
func TestHumanAgo(t *testing.T)                  // 30s "just now", 3m "3 min ago", 2h5m "2 h ago", 49h "2 days ago"
func TestBadge(t *testing.T)                     // Playing → "Live"; Offline availability → "Offline"; unknown → !ok
func TestCameras_RefresherLifecycle(t *testing.T) // ShowCameras → fake refresher Start(4 cams); OpenCamera → Stop; Back → Start again
func TestCameras_DeviceRefresh(t *testing.T)      // fake clock: entering cameras with last refresh > 1 min → Account.Refresh called once; +5 min while shown → again
func TestScreens_CamerasBadges(t *testing.T)      // 1280×800: Live, Offline and unknown cards with "Updated …" lines
```

- [ ] **Step 2: Run** `go test -tags novulkan ./internal/gui/` → FAIL.
- [ ] **Step 3: Implement**; wire `video.NewRefresher` in `cmd/tapo-viewer/main.go` (maxAge 10 min, visit 20 s).
- [ ] **Step 4: Run** `TAPO_SCREENSHOTS=1 go test -race -tags novulkan ./internal/gui/ -v` → PASS; look at the PNG.
- [ ] **Step 5: Commit** `"gui: camera cards with live/offline status and fresh pictures"`.

---

### Task 4: Camera sidebar and drawer

**Files:**
- Create: `internal/gui/sidebar.go`
- Modify: `internal/gui/camera.go`, `internal/gui/ui.go`
- Test: `internal/gui/sidebar_test.go`, `internal/gui/screens_test.go`

**Interfaces:**
- Produces: `func (u *UI) switchCamera(id string)` (release the current feed, acquire the new one at its stored quality); `func sidebarVisible(w unit.Dp, fullscreen bool) bool` (medium/wide and not fullscreen); `u.cam.drawerOpen bool`

Rules: medium/wide: a 260 dp column left of the video (surface colour, 1 dp border right) with a "Cameras" header and one row per camera: 72×40 picture (Cover, 6 dp radius), name (14 sp), badge dot (accent = live, grey = offline); the current camera's row is highlighted (surface-hover + 3 dp accent bar on the left). Compact: hidden; a list icon in the camera bar opens the same list as a drawer (280 dp, from the left, over a scrim; choosing or clicking the scrim closes it; `Esc` closes it first).

- [ ] **Step 1: Write the failing tests**

```go
func TestSidebarVisible(t *testing.T)        // 599 → false, 600 → true, 1280 → true, fullscreen → false
func TestSidebar_SwitchCamera(t *testing.T)  // in camera A, switchCamera(B): A released 1, B acquired 1, cameraID == B, screen still Camera
func TestSidebar_QuickSwitching(t *testing.T) // A→B→C→A then Back: every feed's acquired == released
func TestDrawer_EscClosesFirst(t *testing.T) // drawer open, Esc → drawer closed, screen still Camera; Esc again → Cameras
func TestScreens_Sidebar(t *testing.T)       // 1280×800 with sidebar; 400×700 with the drawer open
```

- [ ] **Step 2: Run** → FAIL. **Step 3: Implement.** **Step 4: Run** with screenshots → PASS; look at the PNGs.
- [ ] **Step 5: Commit** `"gui: camera sidebar and drawer for one-click switching"`.

---

### Task 5: Overlay controls, info panel, immersive fullscreen, quality toggle, better snapshots

**Files:**
- Create: `internal/gui/overlay.go`, `internal/gui/info.go`, `internal/gui/pictures.go`
- Modify: `internal/gui/{camera.go,snapshot.go,run.go,ui.go}`, `internal/video/feed.go` (`FrameRate()`)
- Test: `internal/gui/overlay_test.go`, `internal/gui/info_test.go`, `internal/gui/camera_test.go`, `internal/gui/screens_test.go`

**Interfaces:**
- Produces:
  - `func (f *Feed) FrameRate() float64` (the decoder's FPS, 0 before the first frame); `gui.Feed` gains it
  - `func (u *UI) overlayVisible(now time.Time) bool` — true unless the feed is Playing and the pointer hasn't moved over the video for 3 s
  - `func (u *UI) onVideoClicks(n int)` — 2 → toggle fullscreen
  - `func (u *UI) setWindowMode(fullscreen bool)` — follows the real window (from `app.ConfigEvent`) without calling `Deps.Fullscreen`
  - `func (u *UI) toggleQuality()` — HD ↔ SD for the current camera: release the old feed, acquire `Get(d, q)`, store in `Settings.Quality`, save in the background
  - `func picturesDir(goos, home string, readFile func(string) ([]byte, error), getenv func(string) string) string` — Linux: `XDG_PICTURES_DIR` from `$XDG_CONFIG_HOME/user-dirs.dirs` (else `~/.config/user-dirs.dirs`), `$HOME` expanded; else `<home>/Pictures`; result + `/Tapo`
  - `saveSnapshot` never overwrites: `<slug>-YYYYMMDD-HHMMSS.png`, then `-2`, `-3` …
  - `type infoRow struct{ Label, Value string }`; `func infoRows(d tapo.Device, f Feed, q relay.Quality) []infoRow` — Name, Model, Firmware, Hardware, MAC, Device ID, IP (only if set), Stream (`1280×720 · 15 fps · HD`, or "—")

Rules: the camera view's top bar keeps back, name·model and (compact) the drawer button; Snapshot/Fullscreen move into the overlay: a bottom bar over the video on a vertical gradient (transparent → 70 % black), left: quality pill "HD"/"SD"; right: Snapshot, Info, Fullscreen icon buttons. Pointer `Move`/`Enter` over the video records `lastMove`; `op.InvalidateCmd` at `lastMove + 3 s` hides it. Snapshot when not Playing → toast "Wait for the live picture"; success toast "Saved to <full path>". Fullscreen: no top bar, no sidebar, video fills the window. `run.go` handles `app.ConfigEvent` → `u.setWindowMode(e.Config.Mode == app.Fullscreen)`. Info: right panel 300 dp on medium/wide, bottom sheet on compact; `Esc` closes it first.

- [ ] **Step 1: Write the failing tests**

```go
func TestOverlay_AutoHide(t *testing.T)          // fake clock, playing feed: move at t0 → visible at t0+2.9s, hidden at t0+3.1s; Connecting → visible regardless
func TestOverlay_DoubleClickFullscreen(t *testing.T) // onVideoClicks(1) → no change; onVideoClicks(2) → Fullscreen(true); again → Fullscreen(false)
func TestWindowModeSync(t *testing.T)            // fullscreen via button, then setWindowMode(false) (window manager left it) → u.fullscreen false, Deps.Fullscreen not called again; Esc then goes back
func TestQualityToggle_SwitchesFeed(t *testing.T) // open camera (HD feed acquired) → toggleQuality → HD released, SD acquired, Settings.Quality[id] == "VGA" (saved); toggle again → HD
func TestSnapshot_OnlyWhenPlaying(t *testing.T)  // feed Connecting with a stale frame → no file, toast "Wait for the live picture"
func TestSaveSnapshot_NoOverwrite(t *testing.T)  // same timestamp twice → second file "<slug>-…-2.png"; both exist
func TestPicturesDir(t *testing.T)               // linux with user-dirs.dirs `XDG_PICTURES_DIR="$HOME/Bilder"` → /home/me/Bilder/Tapo; linux without → /home/me/Pictures/Tapo; windows → C:\Users\me\Pictures\Tapo
func TestInfoRows(t *testing.T)                  // device with IP "" → no IP row; feed 1280×720 at 15 fps, HD → Stream "1280×720 · 15 fps · HD"
func TestInfo_EscClosesFirst(t *testing.T)       // info open → Esc closes it, screen unchanged
func TestScreens_Overlay(t *testing.T)           // 1280×800: overlay visible; hidden; info panel open; fullscreen (no bar/sidebar); 400×700 info bottom sheet
```

- [ ] **Step 2: Run** → FAIL. **Step 3: Implement.** **Step 4: Run** with screenshots → PASS; look at the PNGs.
- [ ] **Step 5: Commit** `"gui: overlay controls, info panel, immersive fullscreen, HD/SD, better snapshots"`.

---

### Task 6: Grid layouts 1/4/9 and drag to swap

**Files:**
- Modify: `internal/gui/grid.go`, `internal/gui/ui.go`
- Test: `internal/gui/grid_test.go`, `internal/gui/screens_test.go`

**Interfaces:**
- Produces: `func (u *UI) setGridLayout(n int)` (1, 4 or 9; keeps feeds of cells that stay, releases removed ones, starts added ones staggered, saves); `func (u *UI) swapCells(i, j int)` (cells and their feeds trade places, no acquire/release, saves); `func gridColumns(n int, compact bool) int` (compact → 1; n=1 → 1, 4 → 2, 9 → 3)

Rules: a toolbar row above the grid: segmented control with three icons (one square, 2×2, 3×3) and labels "1 · 4 · 9" on wide; cells fill the area in `gridColumns` columns (compact: one scrolling column of 16:9 cells). Drag a cell's name bar (`gesture.Drag` on the header; a translucent copy follows the pointer) and drop it on another cell to `swapCells`. Picking a camera already shown in cell j swaps the two cells. `Esc` with the picker open closes the picker. Grid feeds are SD.

- [ ] **Step 1: Write the failing tests**

```go
func TestGridColumns(t *testing.T)            // (1,false)→1, (4,false)→2, (9,false)→3, (9,true)→1
func TestGridLayout_Switch(t *testing.T)      // 12 cams, layout 4 running → setGridLayout(9): first 4 feeds untouched (no release), 5 more acquired after their stagger; → setGridLayout(1): 8 released; Settings.GridLayout saved
func TestGridLayout_NineUsesSD(t *testing.T)  // layout 9: every acquired feed was requested with QualitySD
func TestGridSwap(t *testing.T)               // swapCells(0, 3): cells swapped, acquire/release counts unchanged, Settings.Grid order updated and saved
func TestGridPickExistingSwaps(t *testing.T)  // pick the camera of cell 2 for cell 0 → cells 0 and 2 swapped, no duplicate
func TestGrid_EscClosesPicker(t *testing.T)   // picker open → Esc closes it, still ScreenGrid
func TestScreens_GridLayouts(t *testing.T)    // 1280×800 layouts 1, 4 and 9 (one offline); 400×800 layout 9 (one column); a drag in progress
```

- [ ] **Step 2: Run** → FAIL. **Step 3: Implement.** **Step 4: Run** with screenshots → PASS; look at the PNGs.
- [ ] **Step 5: Commit** `"gui: grid layouts 1/4/9 and drag to swap cells"`.

---

### Task 7: Live verification, README

**Files:**
- Modify: `internal/gui/live_test.go`, `README.md`; whatever the checks prove wrong (each fix with a failing test first)

- [ ] **Step 1: HD vs SD live** — extend `TestLive_Screens`: Padest and mejtex at HD and SD; log each frame size (expected HD larger than SD) and screenshot the camera view with sidebar + overlay + info panel at HD.
- [ ] **Step 2: Refresher live** — cameras screen for 90 s with a fresh thumbnail directory: several cards gain pictures and "Updated just now", avto shows "Offline"; screenshot.
- [ ] **Step 3: 3×3 grid live** — layout 9 for 25 s: screenshot; sample CPU and RSS of the test process and its FFmpeg children twice (stays flat); afterwards no FFmpeg left.
- [ ] **Step 4: README** — the desktop-app section describes the sidebar, overlay controls (auto-hide, double-click fullscreen), info, HD/SD, card status and refresh, grid layouts and drag to swap.
- [ ] **Step 5: The user's turn** — rebuild `make gui gui-windows`; the user runs `~/tapo-go/dist/tapo-viewer-linux-amd64` and reports.
- [ ] **Step 6: Commit** `"Stage 3 live-verified"`.
