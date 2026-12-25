# Stage 2 — Native GUI with Live Video Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `tapo-viewer`, a native desktop app (Gio, no browser) for Linux, Windows and macOS: sign in, see the cameras, and watch one camera or a 2x2 grid live, in a modern dark UI that adapts to any window size and never freezes.

**Architecture:** A new `internal/account` owns sign-in state and the stage-1 hub manager (shared by GUI and CLI). `internal/video` turns a camera's filtered MPEG-TS into paced RGBA frames by piping it through an FFmpeg subprocess (y4m out), with one reference-counted `Feed` per camera. `internal/gui` is the Gio app: a `UI` value holding all state (testable without a window), screens for sign-in, cameras, camera and grid, responsive size classes, and background tasks that post results back to the UI goroutine. `cmd/tapo-viewer` wires it up.

**Tech Stack:** Go 1.27; `gioui.org` v0.10.3; `golang.org/x/exp/shiny/materialdesign/icons`; FFmpeg executable at runtime; stage-1 packages.

**Spec:** `docs/superpowers/specs/2026-12-25-tapo-go-design.md` — Revision 1 sections: "Video in the app", "GUI", "Constraints", "Stages" item 2. Branch: `stage2-native-gui` (from `stage1-core-cli`).

## Global Constraints

- CLI and non-GUI packages keep `CGO_ENABLED=0`; `make cross` builds `./cmd/tapo-go` plus every package except `internal/gui` and `cmd/tapo-viewer` for linux/windows/darwin × amd64/arm64.
- GUI builds: Linux natively with cgo and `-tags novulkan`; Windows with `CGO_ENABLED=0` (amd64 + arm64) and `-ldflags "-H windowsgui"`; macOS on a Mac (documented, not built here).
- Tests run with `go test -tags novulkan ./...` (the Makefile's `test` target uses it).
- New Go dependencies: `gioui.org@v0.10.3`, `golang.org/x/exp` (icons only). No others.
- FFmpeg is a runtime subprocess, never linked. Lookup order: next to the executable (`ffmpeg`/`ffmpeg.exe`), PATH, then on macOS `/opt/homebrew/bin/ffmpeg`, `/usr/local/bin/ffmpeg`.
- The UI goroutine never blocks on the network, keychain or FFmpeg.
- Look: background `#0F1115`, surface `#1A1D21`, surface-hover `#242830`, accent `#00B8A9`, text `#E6E6E6`, secondary text `#9AA0A6`, error `#FF6B6B`; corner radius 12 dp; Go fonts (`gofont.Collection()`); Material icons.
- Size classes by window width: compact < 600 dp, medium 600–999 dp, wide ≥ 1000 dp; camera cards `clamp(width/260dp, 1, 5)` columns; grid 2 columns (medium/wide) or 1 scrolling column (compact); minimum window 360 × 480 dp.
- The device `status` field is never shown (it is always 0).
- Every commit ends with:
  `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>` and
  `Claude-Session: https://claude.ai/code/session_01H9C4wYuxNzwdSgFfnxuLTs`

## Review Focus

1. Relay reconnect or watchdog restart while watching → the picture pauses briefly and resumes by itself, no app restart (Task 3 `TestFeed_ResumesAfterUpstreamEnds`).
2. Switching cameras quickly, leaving a screen, or closing the window → decoders and relay sessions stop; no FFmpeg process left behind (Task 3 `TestFeed_StopsAfterRelease`, `TestFeed_CloseKillsFFmpeg`; Task 5 `TestCameraView_BackReleasesFeed`; Task 7 window-close path).
3. One camera offline in the grid → that cell shows the reason and retries; the other cells keep playing (Task 3 `TestFeed_FailedRetries`; Task 6 grid screenshot with a failed cell).
4. Slow machine or 4 cameras at once → the UI stays responsive; late frames are dropped, never queued without bound (Task 2 `TestDecoder_DropsWhenNotRead`, Task 3 `TestPacer_*`).
5. FFmpeg missing, or crashing mid-stream → a clear screen with install steps, or the feed restarts the decoder (Task 2 `TestFindFFmpeg`; Task 3 `TestFeed_DecoderCrashRestarts`; Task 7 `TestUI_NoFFmpegScreen`).

---

### Task 1: Account — sign-in state and hubs in one place

**Files:**
- Create: `internal/account/account.go`, `internal/account/manager.go` (move `renewing` and the manager wiring from `cmd/tapo-go/streams.go`)
- Modify: `internal/server/server.go` (`Source.Cameras()` → `Source.Devices()`), `internal/server/server_test.go`, `cmd/tapo-go/{app.go,streams.go,cmd_list.go,cmd_serve.go,cmd_play.go,cmd_capture.go}`, `Makefile` (`test`: `-tags novulkan`; `cross`: package list without GUI)
- Test: `internal/account/account_test.go`, `internal/account/manager_test.go` (move `TestRenewing_RetriesWithFreshToken`)

**Interfaces:**
- Consumes: `tapo.Client`, `store.{Store,Keeper,Restore,SignIn,ErrSignedOut,ErrKeychain,ErrNotSaved}`, `relay`, `hub`.
- Produces:
  - `type ManagerOptions struct{ HTTP *http.Client; RelayCalls int; RelayLF bool; Logf func(string, ...any) }`
  - `func NewManager(k *store.Keeper, o ManagerOptions) *hub.Manager` (stage-1 `app.manager`, unchanged behaviour)
  - `type Status struct{ SignedIn bool; Email string; Saved bool }`
  - `func New(c *tapo.Client, st *store.Store, o ManagerOptions) *Account`
  - `func (a *Account) Restore(ctx context.Context) error` — nil, `store.ErrSignedOut`, or wraps `store.ErrKeychain`
  - `func (a *Account) SignIn(ctx context.Context, email, pass string, remember bool) error` — a failed keychain write is not an error: signed in for this run, `Status().Saved == false`, password kept in memory for renewal
  - `func (a *Account) SignOut() error` — stops all hubs, clears the keychain session
  - `func (a *Account) Status() Status`, `Devices() []tapo.Device` (all), `Cameras() []tapo.Device` (cameras only), `Keeper() *store.Keeper`
  - `func (a *Account) Hub(d tapo.Device) *hub.Hub` — nil when signed out
  - `func (a *Account) Close()` — stops everything, waits for stop-preview
  - `server.Source` becomes `interface{ Devices() []tapo.Device; Hub(d tapo.Device) *hub.Hub }`; `*account.Account` satisfies it
  - CLI: `func (a *app) signedIn(ctx context.Context) (*account.Account, error)` — `Restore`; on `ErrKeychain` print the stage-1 warning and `SignIn(remember=false)` with `a.credentials("")`

- [ ] **Step 1: Write the failing tests** (fake cloud `httptest` server and in-memory keyring like `cmd/tapo-go/main_test.go`)

```go
func TestAccount_SignedOut(t *testing.T)             // Status().SignedIn false; Devices()/Cameras() empty; Hub(d) nil; Restore → errors.Is(err, store.ErrSignedOut)
func TestAccount_SignIn(t *testing.T)                // SignIn(ctx,"me@x","pw",true) → Status{true,"me@x",true}; Devices() = camera + Deco; Cameras() = camera only; Hub(d) non-nil and the same on each call
func TestAccount_SignInWrongPassword(t *testing.T)   // error containing the cloud's message; still signed out
func TestAccount_SignInWithoutKeychain(t *testing.T) // keyring Set fails → nil error, Status{SignedIn:true, Saved:false}
func TestAccount_RestoreFromKeychain(t *testing.T)   // remembered SignIn, then a new Account on the same keyring → Restore nil, SignedIn true
func TestAccount_SignOut(t *testing.T)               // SignOut → signed out, Hub(d) nil, no session in the keyring; a new Account's Restore → ErrSignedOut
```

- [ ] **Step 2: Run** `go test -tags novulkan ./internal/account/` → FAIL (undefined).
- [ ] **Step 3: Implement**, move the manager wiring, refactor the CLI and the server `Source`.
- [ ] **Step 4: Run** `go test -race -tags novulkan ./... && make cross` → PASS (all stage-1 tests green).
- [ ] **Step 5: Commit** `"account: sign-in state and hubs shared by CLI and GUI"`.

---

### Task 2: Video decoder — FFmpeg subprocess, y4m frames

**Files:**
- Create: `internal/video/ffmpeg.go` (lookup + args), `internal/video/y4m.go`, `internal/video/decoder.go`, `internal/video/testdata/sample.ts`, `internal/video/testdata/README.md`
- Test: `internal/video/ffmpeg_test.go`, `internal/video/y4m_test.go`, `internal/video/decoder_test.go`

**Interfaces:**
- Produces:
  - `func FindFFmpeg(goos, exeDir string, lookPath func(string) (string, error), exists func(string) bool) (string, error)`; `var ErrNoFFmpeg` — its message includes the per-OS install hint (Linux: package manager; macOS: `brew install ffmpeg`; Windows: `winget install ffmpeg`, or put `ffmpeg.exe` next to `tapo-viewer.exe`)
  - `func DecoderArgs() []string` — exactly the spec's command line after `ffmpeg`: `-hide_banner -loglevel error -fflags nobuffer -flags low_delay -probesize 1000000 -analyzeduration 1000000 -f mpegts -i pipe:0 -an -sn -vf scale='min(1920,iw)':-2 -pix_fmt yuv420p -f yuv4mpegpipe pipe:1` (the `-vf` value is one argument: `scale='min(1920,iw)':-2`)
  - `type Y4MHeader struct{ Width, Height int; FPS float64 }`
  - `func ReadY4MHeader(r *bufio.Reader) (Y4MHeader, error)` — line `YUV4MPEG2 W<w> H<h> F<n>:<d> …`; requires 4:2:0 (`C420*` or no `C` tag); FPS 0 → 15
  - `func ReadY4MFrame(r *bufio.Reader, h Y4MHeader, dst *image.YCbCr) error` — `FRAME…\n` then Y, Cb, Cr planes
  - `type Frame struct{ Img *image.RGBA; FPS float64 }`
  - `type Decoder struct`; `func StartDecoder(ctx context.Context, ffmpeg string) (*Decoder, error)`
  - `func (d *Decoder) Write(ts []byte) error` (to FFmpeg's stdin); `func (d *Decoder) Frames() <-chan Frame` (capacity 4; when full the frame is dropped, never blocking the reader); `func (d *Decoder) Done() <-chan struct{}`; `func (d *Decoder) Err() error`; `func (d *Decoder) Close() error` (closes stdin, kills the process after 1 s, waits; idempotent)

Rules: the reader goroutine converts each YCbCr frame into the next buffer of a ring of 4 reused `*image.RGBA` (`draw.Draw` with `draw.Src`); a frame's buffer is overwritten only 4 frames later. FFmpeg's stderr is kept (last 4 KiB) and included in `Err()` when the process exits non-zero.

- [ ] **Step 1: Make the sample** (record in `testdata/README.md`): `ffmpeg -f lavfi -i testsrc=size=160x120:rate=15 -t 4 -c:v libx264 -profile:v high -pix_fmt yuv420p -g 15 -bf 0 -f mpegts internal/video/testdata/sample.ts`
- [ ] **Step 2: Write the failing tests**

```go
func TestFindFFmpeg(t *testing.T)            // table: exeDir has ffmpeg(.exe on windows) → that path wins; else PATH; darwin falls back to /opt/homebrew/bin/ffmpeg then /usr/local/bin/ffmpeg;
                                             // none → errors.Is(err, ErrNoFFmpeg) and the message contains "winget install ffmpeg" (windows) / "brew install ffmpeg" (darwin)
func TestDecoderArgs(t *testing.T)           // equals the exact slice above; the -vf element is "scale='min(1920,iw)':-2"
func TestReadY4MHeader(t *testing.T)         // "YUV4MPEG2 W160 H120 F15:1 Ip A1:1 C420jpeg\n" → {160,120,15}; "F30000:1001" → 29.97; no F → FPS 15; "C444" → error
func TestReadY4MFrame(t *testing.T)          // synthetic 4x2 frame with known planes → dst.Y/Cb/Cr equal; truncated frame → io.ErrUnexpectedEOF
func TestDecoder_SampleTS(t *testing.T)      // (skip without ffmpeg) write sample.ts in 4 KiB pieces, read Frames for 3 s → ≥ 30 frames, each 160x120 with FPS 15, top-left pixel not black
func TestDecoder_DropsWhenNotRead(t *testing.T) // write the whole sample, read nothing for 1 s → the decoder neither blocks Write nor exits; then ≤ 4 frames are waiting
func TestDecoder_BadInput(t *testing.T)      // write 64 KiB of 0xAB and close stdin → Done closes within 5 s
func TestDecoder_CloseKillsProcess(t *testing.T) // Close() → Done closed and the process has exited (cmd.ProcessState != nil) within 2 s
```

- [ ] **Step 3: Run** `go test ./internal/video/` → FAIL.
- [ ] **Step 4: Implement** `ffmpeg.go`, `y4m.go`, `decoder.go`.
- [ ] **Step 5: Run** `go test -race ./internal/video/ && make cross` → PASS.
- [ ] **Step 6: Commit** `"video: FFmpeg decoder producing RGBA frames"`.

---

### Task 3: Feeds — one live picture per camera, paced, shared, self-healing

**Files:**
- Create: `internal/video/pacer.go`, `internal/video/feed.go`, `internal/video/feeds.go`
- Test: `internal/video/pacer_test.go`, `internal/video/feed_test.go`

**Interfaces:**
- Consumes: Task 2 `StartDecoder`, `Frame`; stage-1 `hub.Hub` (`Subscribe`, `Viewer.C/Err/Close`), `hub.New`, `hub.Config`; `tapo.Device`.
- Produces:
  - `type pacer struct`; `func (p *pacer) push(f Frame)`; `func (p *pacer) tick() (Frame, bool)` — FIFO; `tick` pops one frame; if more than 4 are queued it first drops all but the newest 2
  - `type State int` with `Connecting`, `Playing`, `Failed`; `type Status struct{ State State; Err error; RetryAt time.Time }`
  - `type FeedConfig struct{ Hub *hub.Hub; FFmpeg string; Invalidate func(); IdleStop time.Duration /* 3 s */; Backoff []time.Duration /* 2,4,8,15 s */; ThumbPath string; Logf func(string, ...any) }`
  - `func NewFeed(cfg FeedConfig) *Feed`
  - `func (f *Feed) Acquire()` / `func (f *Feed) Release()` — reference count; first Acquire starts, last Release stops after `IdleStop`
  - `func (f *Feed) Frame() *image.RGBA` (newest paced frame; nil before the first); `func (f *Feed) Thumbnail() image.Image` (last frame, or the JPEG at `ThumbPath`, or nil); `func (f *Feed) Status() Status`; `func (f *Feed) Close()`
  - `type HubSource interface{ Hub(d tapo.Device) *hub.Hub }`
  - `func NewFeeds(src HubSource, ffmpeg string, thumbDir string) *Feeds`; `func (fs *Feeds) Get(d tapo.Device) *Feed` (one per DeviceID; `ThumbPath = thumbDir/<DeviceID>.jpg`); `func (fs *Feeds) SetInvalidate(f func())` (the window's redraw, known only once it exists; feeds call the current one); `func (fs *Feeds) SetFFmpeg(path string)` (used for feeds started afterwards); `func (fs *Feeds) Close()`

Run loop rules: subscribe to the hub and start a decoder; copy hub chunks into `Decoder.Write`; decoder frames go to the pacer; a ticker at `1/FPS` (from the frame, default 15) calls `tick`, stores the frame, sets `Playing`, calls `Invalidate`. Hub viewer closed → `Failed` with its `Err()`, retry after the next backoff step (reset after 30 s of `Playing`). Decoder `Done` while the hub is fine → restart the decoder (counts as a failure). Every state change calls `Invalidate`. On stop and every 30 s while playing, write the frame as JPEG (quality 80, scaled to 320 px wide) to `ThumbPath`.

- [ ] **Step 1: Write the failing tests** (test hub: `hub.New` with a fake relay whose upstream feeds `testdata/sample.ts` at real-time pace, looping; options: offline, end after one pass)

```go
func TestPacer_FIFO(t *testing.T)                  // push 3, tick ×3 → same order; 4th tick → false
func TestPacer_DropsWhenBehind(t *testing.T)       // push 10 → tick returns frame 8 (newest 2 kept: 8, 9)
func TestFeed_Plays(t *testing.T)                  // (skip without ffmpeg) Acquire → Status Playing within 5 s; Frame() 160x120; Invalidate called
func TestFeed_SharedSubscription(t *testing.T)     // Acquire twice → the fake relay is dialed once
func TestFeed_StopsAfterRelease(t *testing.T)      // IdleStop 100 ms: Acquire, play, Release → within 1 s the decoder process has exited and the hub viewer is closed (hub Grace 50 ms → Running() false)
func TestFeed_ReacquireDuringIdleKeepsStream(t *testing.T) // Release then Acquire within IdleStop → no new dial
func TestFeed_FailedRetries(t *testing.T)          // offline hub (MaxFailures 1), Backoff [50ms]: Status Failed with the reason; RetryAt set; negotiations keep increasing
func TestFeed_ResumesAfterUpstreamEnds(t *testing.T) // upstream ends after one pass (rotation): Status returns to Playing and new frames keep coming without Acquire again
func TestFeed_DecoderCrashRestarts(t *testing.T)   // kill the FFmpeg process (test hook exposing its PID) → a new decoder starts and frames resume
func TestFeed_ThumbnailPersists(t *testing.T)      // play, Release, stop → ThumbPath JPEG exists; a new Feed with the same ThumbPath returns a non-nil Thumbnail() before playing
func TestFeed_CloseKillsFFmpeg(t *testing.T)       // Close while playing → no FFmpeg process left (decoder Done closed) within 2 s
```

- [ ] **Step 2: Run** `go test ./internal/video/ -run 'Pacer|Feed'` → FAIL.
- [ ] **Step 3: Implement** `pacer.go`, `feed.go`, `feeds.go`.
- [ ] **Step 4: Run** `go test -race -count=2 ./internal/video/` → PASS.
- [ ] **Step 5: Commit** `"video: paced, shared, self-healing camera feeds"`.

---

### Task 4: GUI foundation — theme, app shell, navigation, sign-in

**Files:**
- Create: `internal/gui/theme.go`, `internal/gui/ui.go` (UI state + `Layout`), `internal/gui/nav.go`, `internal/gui/responsive.go`, `internal/gui/tasks.go`, `internal/gui/widgets.go` (top bar, buttons, overlay spinner, toast), `internal/gui/signin.go`, `internal/gui/run.go` (window loop)
- Test: `internal/gui/nav_test.go`, `internal/gui/responsive_test.go`, `internal/gui/screens_test.go` (screenshot harness; runs with `TAPO_SCREENSHOTS=1`)

**Interfaces:**
- Consumes: Task 1 `account.Status`; Task 3 `video.Status`.
- Produces:
  - `type Account interface{ Status() account.Status; Restore(ctx context.Context) error; SignIn(ctx context.Context, email, pass string, remember bool) error; SignOut() error; Cameras() []tapo.Device }`
  - `type Feed interface{ Acquire(); Release(); Frame() *image.RGBA; Thumbnail() image.Image; Status() video.Status }`; `type Feeds interface{ Get(d tapo.Device) Feed }`
  - `type Deps struct{ Account Account; Feeds Feeds; Settings *Settings; FFmpegErr error; RetryFFmpeg func() error; SnapshotDir string; Fullscreen func(on bool); SetInvalidate func(func()); Now func() time.Time }` — `Run` passes the window's `Invalidate` to `SetInvalidate` (nil-safe in tests)
  - `type Screen int` with `ScreenStarting, ScreenSignIn, ScreenCameras, ScreenCamera, ScreenGrid, ScreenNoFFmpeg`
  - `func NewUI(d Deps) *UI`; `func (u *UI) Layout(gtx layout.Context) layout.Dimensions`; `func (u *UI) Screen() Screen`; `func (u *UI) Start()` (kicks off `Restore` in the background)
  - navigation used by handlers and tests: `u.SignIn(email, pass string, remember bool)`, `u.SignOut()`, `u.OpenCamera(id string)`, `u.ShowGrid()`, `u.ShowCameras()`, `u.Back()`
  - background work: `u.run(func() result)` executes off the UI goroutine; results are applied on the next `Layout` (or by `u.Drain()` in tests, which waits for running tasks and applies their results); every completion calls the window's `Invalidate`
  - `type SizeClass int` with `Compact, Medium, Wide`; `func sizeClass(width unit.Dp) SizeClass`; `func cardColumns(width unit.Dp) int`
  - `func Run(d Deps) error` — creates the `app.Window` (title "Tapo Viewer", size 1280×800 dp, min 360×480 dp), event loop, `Esc`/`F` keys; returns when the window closes
  - screenshot harness: `func shoot(t *testing.T, u *UI, wDp, hDp int, name string)` — `headless.NewWindow`, `PxPerDp = 1`, writes `internal/gui/testdata/screens/<name>.png` (directory git-ignored)

Navigation rules: Starting → (`Restore` nil) Cameras | (`ErrSignedOut` or `ErrKeychain`) SignIn; `FFmpegErr != nil` → NoFFmpeg first. SignIn success → Cameras; failure → stays with the error text. SignOut → SignIn. OpenCamera from Cameras or Grid → Camera; Back → where it came from. `Esc` = Back; on Cameras and SignIn it does nothing.

Sign-in screen (spec "GUI"): centered card max 400 dp on the background; camera icon in an accent circle, "Tapo Viewer" (H5), "Sign in with your TP-Link account" (secondary); Email editor (single line, submit = Enter); Password editor (masked with `•`, eye icon toggles); "Stay signed in" checkbox (checked); full-width accent "Sign in" button (disabled + spinner while the task runs); error text in error colour under the button. Top bar on other screens: app mark + "Tapo Viewer" (wide/medium) or "Tapo" (compact), Cameras/Grid toggle (labels on wide/medium, icons on compact), account icon button opening a small menu with the email and "Sign out".

- [ ] **Step 1: Write the failing tests** (fake `Account` with programmable results and a call log; fake `Feeds`)

```go
func TestSizeClass(t *testing.T)               // 599→Compact, 600→Medium, 999→Medium, 1000→Wide
func TestCardColumns(t *testing.T)             // 300→1, 520→2, 800→3, 1300→5, 3000→5
func TestNav_RestoreSignedIn(t *testing.T)     // Restore nil → Start(); Drain() → ScreenCameras
func TestNav_RestoreSignedOut(t *testing.T)    // Restore ErrSignedOut → ScreenSignIn; ErrKeychain → ScreenSignIn
func TestNav_NoFFmpeg(t *testing.T)            // Deps.FFmpegErr set → ScreenNoFFmpeg regardless of Restore
func TestNav_SignInFlow(t *testing.T)          // wrong password → stays SignIn, error text set; right → ScreenCameras; SignIn called with remember=true
func TestNav_SignInDoesNotBlock(t *testing.T)  // Account.SignIn sleeps 2 s: u.SignIn returns immediately and Layout runs (headless frame) while the task is pending
func TestNav_SignOut(t *testing.T)             // from Cameras → SignOut() → ScreenSignIn; Account.SignOut called
func TestScreens_SignIn(t *testing.T)          // TAPO_SCREENSHOTS=1: sign-in at 400×700, 800×600, 1280×800; and with an error and while signing in
```

- [ ] **Step 2: Run** `go test -tags novulkan ./internal/gui/` → FAIL.
- [ ] **Step 3: Implement**; `go get gioui.org@v0.10.3 golang.org/x/exp`.
- [ ] **Step 4: Run** `TAPO_SCREENSHOTS=1 go test -tags novulkan ./internal/gui/ -v` → PASS; open every PNG in `testdata/screens/` and check it against the spec's sketch and colours (card centered, nothing clipped at 400 dp, spinner visible while signing in). Fix what looks wrong before committing.
- [ ] **Step 5: Commit** `"gui: theme, app shell, navigation and sign-in"`.

---

### Task 5: Cameras screen and camera view

**Files:**
- Create: `internal/gui/cameras.go`, `internal/gui/camera.go`, `internal/gui/snapshot.go`
- Test: `internal/gui/cameras_test.go`, `internal/gui/camera_test.go`, `internal/gui/screens_test.go`

**Interfaces:**
- Consumes: Task 4 `UI`, `Feed(s)`, `cardColumns`, `sizeClass`.
- Produces: `func saveSnapshot(dir, slug string, img image.Image, now time.Time) (string, error)` — PNG at `<dir>/<slug>-YYYYMMDD-HHMMSS.png`, creating `dir`.

Rules:
- **Cameras:** a scrolling grid of cards, `cardColumns` columns, 16 dp gaps; each card: 16:9 thumbnail area (`Feed.Thumbnail()` letterboxed on black, or a camera icon on the surface colour), then name (body1) and model (caption, secondary); hover → surface-hover colour; click → `OpenCamera`. No feed is acquired on this screen.
- **Camera:** on entering, `Acquire` the camera's feed; on leaving, `Release`. Top bar: back arrow, "name · model", Snapshot and Fullscreen icon buttons (with tooltips). Video area: black, the current `Frame()` scaled with `widget.Image{Fit: widget.Contain}` and linear filtering; overlay: `Connecting` → spinner + "Connecting…"; `Failed` → warning icon, the error text, "Retrying in N s" (from `RetryAt` and `Deps.Now`). Snapshot → `saveSnapshot(Deps.SnapshotDir, …)` then a toast "Saved <file name>" for 3 s (or the error). Fullscreen → `Deps.Fullscreen(!on)`; `F` toggles; `Esc` leaves fullscreen first, then goes back.

- [ ] **Step 1: Write the failing tests**

```go
func TestCameraView_AcquiresFeed(t *testing.T)     // OpenCamera(id) → that camera's fake feed Acquire count 1; other feeds untouched
func TestCameraView_BackReleasesFeed(t *testing.T) // Back() → Release count 1; ScreenCameras
func TestCameraView_SwitchQuickly(t *testing.T)    // Open A, Back, Open B, Back within one frame → A and B each Acquire 1 / Release 1
func TestSaveSnapshot(t *testing.T)                // 160x120 image, fixed time 2026-12-25 18:30:05 → "<dir>/padest-20261225-183005.png" decodes to 160x120
func TestCameraView_Fullscreen(t *testing.T)       // toggling calls Deps.Fullscreen(true) then (false); Esc while fullscreen → Fullscreen(false), screen unchanged
func TestScreens_Cameras(t *testing.T)             // 10 fake cameras, some with thumbnails: at 400, 800, 1280, 1920 dp wide
func TestScreens_Camera(t *testing.T)              // camera view at 400×700 and 1280×800: Playing (frame from sample), Connecting, Failed ("device offline", retry in 8 s)
```

- [ ] **Step 2: Run** `go test -tags novulkan ./internal/gui/ -run 'Camera|Snapshot'` → FAIL.
- [ ] **Step 3: Implement** `cameras.go`, `camera.go`, `snapshot.go`.
- [ ] **Step 4: Run** `TAPO_SCREENSHOTS=1 go test -tags novulkan ./internal/gui/ -v` → PASS; look at every new PNG: columns per width as specified, text not clipped, video letterboxed, overlays centered and readable. Fix before committing.
- [ ] **Step 5: Commit** `"gui: cameras screen and camera view"`.

---

### Task 6: Grid screen

**Files:**
- Create: `internal/gui/grid.go`, `internal/gui/settings.go`
- Test: `internal/gui/grid_test.go`, `internal/gui/settings_test.go`, `internal/gui/screens_test.go`

**Interfaces:**
- Produces:
  - `type Settings struct{ Grid []string \`json:"grid"\` }` (device ids); `func LoadSettings(path string) *Settings` (missing or broken file → defaults, never an error); `func (s *Settings) Save() error` (writes atomically: temp file + rename)
  - `func gridCells(cams []tapo.Device, saved []string) []tapo.Device` — 4 cells: saved ids that still exist, others filled with the first cameras not already used; fewer than 4 cameras → fewer cells
  - `func gridStartDelay(i int) time.Duration` — `i × 1500 ms`

Rules: medium/wide → 2×2 cells filling the area (16:9 video per cell, letterboxed); compact → one column, scrolling, each cell full width. Each cell: header with the camera name and a ▾ (click → a popup list of all cameras, current one checked; choosing replaces the cell, saves settings, restarts only that cell), and an expand icon → `OpenCamera`; body = video + the same overlay as the camera view. Entering the grid acquires each cell's feed after `gridStartDelay(i)`; leaving releases all (including not-yet-started delays, which are cancelled).

- [ ] **Step 1: Write the failing tests**

```go
func TestGridCells(t *testing.T)            // cams c1…c6, saved [c3, "gone", c1] → [c3, c2, c1, c4] (saved ids keep their cell; empty or unknown cells take the first unused cameras in order)
func TestGridCells_FewCameras(t *testing.T) // 2 cameras → 2 cells
func TestGridStartDelay(t *testing.T)       // 0, 1.5 s, 3 s, 4.5 s
func TestSettings_RoundTrip(t *testing.T)   // Save then LoadSettings → equal; broken JSON file → defaults
func TestGrid_AcquireStaggered(t *testing.T) // fake clock: ShowGrid → feed 0 acquired at once, feed 3 only after 4.5 s
func TestGrid_LeaveReleasesAll(t *testing.T) // ShowGrid, advance 2 s (2 acquired), ShowCameras → both released, the other two never acquired
func TestGrid_PickCamera(t *testing.T)      // pick c5 for cell 1 → cell 1's old feed released, c5 acquired, Settings.Grid[1] == c5.DeviceID and saved
func TestScreens_Grid(t *testing.T)         // 1280×800 (2×2: three playing, one Failed "device offline") and 400×800 (one column)
```

- [ ] **Step 2: Run** `go test -tags novulkan ./internal/gui/ -run 'Grid|Settings'` → FAIL.
- [ ] **Step 3: Implement** `grid.go`, `settings.go`.
- [ ] **Step 4: Run** `TAPO_SCREENSHOTS=1 go test -tags novulkan ./internal/gui/ -v` → PASS; look at the grid PNGs (2×2 balanced, failed cell readable, compact column usable). Fix before committing.
- [ ] **Step 5: Commit** `"gui: 2x2 live grid with per-cell camera choice"`.

---

### Task 7: The `tapo-viewer` app and builds

**Files:**
- Create: `cmd/tapo-viewer/main.go`, `internal/gui/noffmpeg.go`
- Modify: `Makefile` (`gui`, `gui-windows`, `dist` includes them), `.gitignore` (`internal/gui/testdata/screens/`), `README.md`
- Test: `internal/gui/noffmpeg_test.go`, `internal/gui/screens_test.go`

**Interfaces:**
- Consumes: everything above.
- `cmd/tapo-viewer/main.go`: `tapo.NewClient()`, `store.New()`, `account.New(…, ManagerOptions{HTTP: client.HTTP})`, `video.FindFFmpeg(runtime.GOOS, <dir of os.Executable()>, exec.LookPath, <file exists>)`, `video.NewFeeds(acc, ffmpeg, invalidate, <UserCacheDir>/tapo-go/thumbs)`, `gui.LoadSettings(<UserConfigDir>/tapo-go/settings.json)`, snapshot dir `<home>/Pictures/Tapo`; run `gui.Run` in a goroutine and `app.Main()` on the main goroutine; after the window closes: `feeds.Close()`, `acc.Close()` (stop-preview sent), `os.Exit(0)`.
- `Deps.SetInvalidate = feeds.SetInvalidate`; `Deps.RetryFFmpeg` re-runs `FindFFmpeg` and on success calls `feeds.SetFFmpeg`. A small adapter `type feedsAdapter struct{ *video.Feeds }` with `Get(d tapo.Device) gui.Feed` makes `*video.Feeds` satisfy `gui.Feeds`.
- NoFFmpeg screen: warning icon, "FFmpeg is needed to show video", the `ErrNoFFmpeg` hint for this OS, a "Retry" button calling `Deps.RetryFFmpeg` (nil error → Starting; else the new error is shown).
- Makefile: `gui` → `go build -tags novulkan -trimpath -o dist/tapo-viewer-linux-amd64 ./cmd/tapo-viewer`; `gui-windows` → `CGO_ENABLED=0 GOOS=windows GOARCH={amd64,arm64} go build -trimpath -ldflags "-H windowsgui -s -w" -o dist/tapo-viewer-windows-$arch.exe ./cmd/tapo-viewer`.
- README: "Desktop app" section first (download, install FFmpeg per OS, run `tapo-viewer`), building per OS (Linux packages: Wayland/X11/EGL dev packages; macOS: on a Mac with Xcode tools; Windows: from any OS), then the stage-1 CLI.

- [ ] **Step 1: Write the failing tests**

```go
func TestUI_NoFFmpegScreen(t *testing.T)  // Deps.FFmpegErr = video.ErrNoFFmpeg → ScreenNoFFmpeg; Retry with RetryFFmpeg failing → stays, shows the error; RetryFFmpeg returning nil → ScreenStarting → (Restore nil) ScreenCameras
func TestScreens_NoFFmpeg(t *testing.T)   // screenshot at 800×600
```

- [ ] **Step 2: Run** `go test -tags novulkan ./internal/gui/ -run NoFFmpeg` → FAIL.
- [ ] **Step 3: Implement** `noffmpeg.go`, `cmd/tapo-viewer/main.go`, Makefile targets, README.
- [ ] **Step 4: Run** `make test vet cross gui gui-windows` → all pass; `file dist/tapo-viewer-*` shows an ELF and two PE32+ GUI executables.
- [ ] **Step 5: Commit** `"tapo-viewer: the desktop app, builds for Linux and Windows"`.

---

### Task 8: Live verification

**Files:**
- Create: `internal/gui/live_test.go` (runs only with `TAPO_LIVE=1`; uses the saved keychain sign-in, real FFmpeg)
- Modify: whatever the checks prove wrong (each fix with a failing test first)

- [ ] **Step 1: Live screenshots** — `TestLive_Screens`: real `account.Restore`, real feeds; screenshot the cameras screen (1280×800), Padest's camera view after 8 s of playing, and the grid after 12 s. Run `TAPO_LIVE=1 go test -tags novulkan ./internal/gui/ -run Live -v` → PASS; look at the PNGs: real video frames, offline camera "avto" shows "device offline".
- [ ] **Step 2: Resource check** — during the grid screenshot test, sample the test process + its FFmpeg children (`ps -o %cpu,rss`) for 10 s: CPU and memory stay flat (no growth).
- [ ] **Step 3: Cleanup check** — after the test, no `ffmpeg` process from the test remains (`pgrep -f yuv4mpegpipe` empty).
- [ ] **Step 4: The user's turn** — the user runs `! ~/tapo-go/dist/tapo-viewer-linux-amd64`, resizes the window from narrow to fullscreen, opens Padest and the grid, and reports how it looks and feels.
- [ ] **Step 5: Commit** fixes and README notes: `"Stage 2 live-verified"`.
