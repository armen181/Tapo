# Stage 5 — Events and Alerts Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** An Events screen with the cameras' motion/person events (snapshot, camera, time), playing an event's cloud clip, and desktop alerts for new events.

**Architecture:** `internal/tapo` gets a Tapo Care client (events base URL, `listActivities`, snapshot download + AES decryption, clip URL). `internal/events` pages events and polls for new ones; `internal/notify` shows system notifications with each OS's own tool. `internal/video` gets a clip player (FFmpeg reads the HLS URL itself, `-re` pacing, restart with `-ss` to seek/resume). The GUI adds an Events tab, an event player screen, an alerts switch per camera and a new-events badge.

**Tech Stack:** Go 1.27, Gio v0.10.3, FFmpeg (already required), stdlib crypto/aes. No new dependencies.

**Spec:** `docs/superpowers/specs/2026-12-25-tapo-go-design.md` — "Stage 5: events and alerts *(rev 3)*". Research: `~/tapo-apk/notes/recordings.md`. Live facts (read-only probes, 2026-12-25): events base = `app_cloud` entry of `GET {tapocare}/v2/service/url/secondary` (a JSON array); `listActivities` → `listing[]` with `event{name: "MOTION" | "MOTION,PD", timestamp ms, data{snapshot{url, encryptionMethod "AES-128-CTR", decryptionInfo{key, iv} base64}, videoList[{status "ready", streamUrl, duration s, resolution, encryptionMethod "AES-128-CBC"}]}}`, `device{deviceId, deviceAlias}`; the snapshot is a plain GET, decrypted → JPEG; FFmpeg decodes `streamUrl + "?token=" + token` (HLS VOD, AES-128 key fetched by FFmpeg). Branch: `stage5-events-alerts` (from `stage4-controls-audio` after its review fixes).

## Global Constraints

- Everything from stages 1–4 holds (CGO-free non-GUI packages, `-tags novulkan`, UI goroutine never blocks, GOTMPDIR, commit trailer).
- No token in logs, errors, test output or notification text; clip URLs (which carry the token) are passed to FFmpeg as an argument only, never logged, and FFmpeg's error text is cleaned of URLs before it is shown.
- Notification text from camera names is escaped for the OS tool (no shell; PowerShell/AppleScript strings quoted safely).
- Live tests are read-only.

## Review Focus

1. Paging and polling never show an event twice or skip one (Task 2 `TestEvents_PagesWithoutGapsOrRepeats`, `TestPoller_NewOnlyOnce`).
2. The first poll after start or sign-in raises no alerts for old events (Task 2 `TestPoller_FirstPollIsBaseline`).
3. A camera name with quotes or `$(...)` can't break or inject into the notification command (Task 3 `TestNotify_Escaping`).
4. Leaving the event player stops FFmpeg; pause/seek don't leave extra FFmpeg processes (Task 4 `TestClip_PauseSeekClose`).
5. Snapshots load in the background with a bounded cache; scrolling a long list doesn't download everything at once (Task 5 `TestEventsScreen_SnapshotsLazyBounded`).

---

### Task 1: Tapo Care client

**Files:** Create `internal/tapo/care.go`, `internal/tapo/care_test.go`.

**Interfaces (Produces):**
- `func (c *Client) EventsURL(ctx, s *Session) (string, error)` — `ServiceURLs("tapocare.app.cloud")` → `GET {host}/v2/service/url/secondary?clientTypes=app_cloud,web` (ut| headers; answer is a JSON array) → the `app_cloud` URL.
- `type Event struct { ID, DeviceID, Camera string; Kinds []string /* "MOTION", "PD" … */; Time time.Time; Snapshot Media; Clip *Clip }`; `type Media struct { URL, Method string; Key, IV []byte }`; `type Clip struct { StreamURL string; Duration time.Duration; Resolution string }` (first `videoList` entry with status "ready"; nil otherwise).
- `type EventPage struct { Events []Event; Next string /* "from" cursor, "" when done */ }`
- `func (c *Client) Events(ctx, s, base string, deviceIDs []string, start, end time.Time, pageSize int, from string) (EventPage, error)` — `POST {base}/v2/activities/listActivities` with `x-cipher-suite: 2`, body `{"startTime","endTime" ms,"from" ("0-0" first),"pageSize","timestampOrder":"desc","filter":{"deviceIds"}}` (omit `deviceIds` when empty).
- `func (c *Client) Snapshot(ctx, m Media) ([]byte, error)` — plain GET (https check, no auth header, 4 MiB cap), decrypt AES-128-CTR or -CBC (PKCS7) when Key/IV set.
- `func ClipURL(cl *Clip, s *Session) string` — `streamUrl + "?token="` (or `"&token="` when it has a query).
- `func KindLabel(kinds []string) string` — "Person" if PD present, else "Motion" (others title-cased).

- [ ] Tests: `TestEventsURL` (array answer, picks app_cloud), `TestEvents_Parse` (two events, kinds split, ms → time, clip chosen only when ready, missing videoList → nil Clip, Next from `from`), `TestEvents_RequestBody` (ms times, cursor, filter, header), `TestSnapshot_DecryptCTR` and `_CBC` (encrypt a JPEG header in the test, server returns ciphertext → plaintext back; no Authorization header sent), `TestSnapshot_RefusesHTTP`, `TestClipURL`, `TestKindLabel`. → FAIL; implement; `go test -race ./internal/tapo/` → PASS.
- [ ] Commit `"tapo: Tapo Care events, snapshots and clip URLs"`.

### Task 2: Events paging and polling

**Files:** Create `internal/events/{events.go,events_test.go}`; modify `internal/account/account.go` (`func (a *Account) Events() *events.Service`, nil when signed out).

**Interfaces (Produces):**
- `type Cloud interface { EventsURL(...); Events(...); Snapshot(...) }`; `type Keeper` like camctl (renew once on auth errors).
- `func New(c Cloud, k Keeper, now func() time.Time) *Service`
- `func (s *Service) List(ctx, cameras []string, before time.Time, n int) ([]tapo.Event, time.Time, error)` — the n newest events before `before` (in the last 7 days), and the `before` for the next page (oldest returned time); internally follows `Next` cursors; de-duplicates by ID.
- `func (s *Service) Snapshot(ctx, e tapo.Event) (image.Image, error)` — download + decrypt + JPEG decode; LRU cache of 200 images.
- `type Poller struct{...}`; `func (s *Service) Poller(every time.Duration, onNew func([]tapo.Event)) *Poller`; `Start()`, `Stop()`; first poll records the newest event time as a baseline (no `onNew`); later polls ask for events after the newest seen and call `onNew` with each new event once (oldest first); errors are skipped (next tick retries).

- [ ] Tests (fake Cloud): `TestEvents_PagesWithoutGapsOrRepeats` (35 events, pages of 10 via cursors, then List(before=oldest) continues), `TestEvents_RenewsOnAuthError`, `TestEvents_SnapshotCached` (second call no download; 201st evicts oldest), `TestPoller_FirstPollIsBaseline`, `TestPoller_NewOnlyOnce` (event appears on two polls → onNew once; two new → oldest first), `TestPoller_StopIsClean`, `TestAccount_Events`. → FAIL; implement; `go test -race ./internal/events/ ./internal/account/` → PASS.
- [ ] Commit `"events: paging, snapshot cache and a poller for new events"`.

### Task 3: Desktop notifications

**Files:** Create `internal/notify/{notify.go,notify_test.go}`.

**Interfaces (Produces):**
- `type Notifier struct{...}`; `func New(goos string, run func(name string, args ...string) *exec.Cmd, lookPath func(string) (string, error)) *Notifier`; `func Default() *Notifier`
- `func (n *Notifier) Show(title, body string, onClick func()) error` — Linux: `notify-send -a "Tapo Viewer" --action=default=Open --wait <title> <body>` (when notify-send exists; onClick when it prints `default`); Windows: `powershell -NoProfile -NonInteractive -Command <script>` with a Windows.UI.Notifications toast (strings as single-quoted PowerShell literals, `'` doubled); macOS: `osascript -e 'display notification "<body>" with title "<title>"'` (AppleScript strings, `\` and `"` escaped). No shell is ever used. Missing tool → `ErrUnsupported` (alerts quietly unavailable).
- `func (n *Notifier) Available() bool`

- [ ] Tests (fake run capturing argv): `TestNotify_Linux` (argv exact; click → onClick), `TestNotify_Windows`, `TestNotify_Mac`, `TestNotify_Escaping` (title `Bob's "cam" $(rm -rf ~)` → exact quoted argv per OS, no shell), `TestNotify_Unsupported`. → FAIL; implement; `go test -race ./internal/notify/` → PASS.
- [ ] Commit `"notify: system notifications without a shell"`.

### Task 4: Clip player

**Files:** Create `internal/video/clip.go`, `internal/video/clip_test.go`; modify `internal/video/decoder.go` (`StartDecoderInput(ctx, ffmpeg, input string, args ...string)`: FFmpeg reads `input` itself, `-re`, optional `-ss`; stderr URLs replaced by `<url>`).

**Interfaces (Produces):**
- `type Clip struct{...}`; `func NewClip(ffmpeg, url string, dur time.Duration, invalidate func()) *Clip`
- `Play()`, `Pause()`, `Seek(t time.Duration)`, `Close()`; `Frame() *image.RGBA`; `Position() time.Duration` (from frames shown / fps + start offset); `Duration()`; `State() ClipState` (`ClipLoading`, `ClipPlaying`, `ClipPaused`, `ClipEnded`, `ClipFailed`), `Err()`.
- Pause stops FFmpeg and remembers the position; Play/Seek start FFmpeg with `-ss`; at most one FFmpeg at a time.

- [ ] Tests (local HTTP server serving the sample TS; real FFmpeg, skipped if absent): `TestClip_Plays` (frames arrive, Position advances, ends → ClipEnded), `TestClip_PauseSeekClose` (pause → no FFmpeg running; seek 2 s → Position ≥ 2 s; Close → no FFmpeg left), `TestClip_ErrorHidesURL` (404 URL → ClipFailed, Err text has no "http"). → FAIL; implement; `go test -race ./internal/video/` → PASS.
- [ ] Commit `"video: clip player for cloud event clips"`.

### Task 5: Events screen and event player

**Files:** Create `internal/gui/{events.go,eventplayer.go}`, tests beside them; modify `internal/gui/{ui.go,nav.go,widgets.go,fakes_test.go}`, `cmd/tapo-viewer/main.go`.

**Interfaces:**
- `gui.Events` interface `{ List(ctx, cameras []string, before time.Time, n int) ([]tapo.Event, time.Time, error); Snapshot(ctx, tapo.Event) (image.Image, error) }`; `Deps.Events func() Events`; `Deps.NewClip func(url string, dur time.Duration) Clip` (gui.Clip interface = video.Clip methods); `ScreenEvents`, `ScreenEvent`.
- Top bar: third segment "Events" (bell icon) with a badge of new events since the screen was last opened.
- Events screen: header "Events" + camera filter (All cameras / one camera, a dropdown list), list grouped by day ("Today", "Yesterday", "Mon 23 Dec"), each row: snapshot (16:9, loaded lazily when the row is laid out, at most 4 downloads at once), camera name, kind ("Motion"/"Person"), time, clip length if any; "Load more" at the end; empty and error states; reload when entering (newest 30).
- Event player (`OpenEvent(e)`): back, title "<camera> · <kind> · <time>", the clip (letterboxed) with play/pause, a progress bar (click to seek) and time `0:05 / 0:16`; events without a clip show the snapshot large and "No video for this event". Leaving closes the clip.

- [ ] Tests: `TestEventsScreen_LoadsAndGroups` (fake events over 3 days → groups; filter → List called with that camera), `TestEventsScreen_LoadMore` (before = oldest), `TestEventsScreen_SnapshotsLazyBounded` (60 rows, only rows laid out fetch; ≤ 4 at once), `TestEventPlayer_PlaysAndCloses` (OpenEvent → NewClip with ClipURL; Back → Close), `TestEventPlayer_NoClip`, `TestEventsBadge`, `TestScreens_Events` (list 1280×800 and 400×800; player playing/paused; no-clip; empty). → FAIL; implement; screenshots looked at; `go test -race -tags novulkan ./internal/gui/` → PASS.
- [ ] Commit `"gui: Events screen and event player"`.

### Task 6: Desktop alerts

**Files:** Create `internal/gui/alerts.go`, test beside it; modify `internal/gui/{controls.go,settings.go,ui.go,run.go}`, `cmd/tapo-viewer/main.go`.

**Interfaces:**
- `Settings.Alerts map[string]bool` (device id → false when turned off; missing = on).
- `Deps.Alerts` interface `{ Start(onNew func([]tapo.Event)); Stop() }` (main: `events.Poller` every 30 s) and `Deps.Notify func(title, body string, onClick func()) error`.
- While signed in the poller runs; new events of cameras with alerts on: badge count up and a notification "Person at Padest" / "Motion at Padest" (body: time); several at once → one notification "3 new events" listing cameras. Clicking (where supported) raises the window and opens the event (`app.Window.Perform(system.ActionRaise)` via a Deps hook).
- Controls tab gets an app switch "Desktop alerts" for the camera (stored in Settings, not on the camera).

- [ ] Tests: `TestAlerts_StartStopWithSignIn`, `TestAlerts_NotifiesEnabledCamerasOnly`, `TestAlerts_ManyBecomeOne`, `TestAlerts_ClickOpensEvent`, `TestControls_AlertsSwitchSaved`. → FAIL; implement; `go test -race -tags novulkan ./internal/gui/` → PASS.
- [ ] Commit `"gui: desktop alerts for new events"`.

### Task 7: Live verification, README

- [ ] Read-only live test: `EventsURL`, `List` (Padest, mejtex, all: counts, kinds), one snapshot decrypted → JPEG decodes, one clip played 3 s by the clip player (frames, position), a Poller baseline poll.
- [ ] README: Events, event clips, desktop alerts (per camera; click opens on Linux).
- [ ] `make gui gui-windows`; the user tries it.
- [ ] Commit `"Stage 5 live-verified"`.
