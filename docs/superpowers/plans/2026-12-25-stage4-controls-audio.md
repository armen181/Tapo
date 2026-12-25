# Stage 4 — Camera Controls and Listening Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Control the cameras from the app (LED, privacy, motion detection, night vision, restart, pan/tilt with saved positions), show Wi-Fi and SD status, and listen to a camera's audio.

**Architecture:** A small IoT client in `internal/tapo` (service URLs, things list, `services-sync` multipleRequest); `internal/camctl` turns it into typed camera operations with session renewal and a thing-URL cache. Audio: `internal/media` extracts G.711 from the relay TS, the hub hands it to audio subscribers, `internal/audio` decodes it and plays it with `oto`. The GUI adds Info/Controls tabs, a pan/tilt overlay and a Listen button.

**Tech Stack:** Go 1.27, Gio v0.10.3, `github.com/ebitengine/oto/v3` v3.5.1 (approved; GUI only), existing packages.

**Spec:** `docs/superpowers/specs/2026-12-25-tapo-go-design.md` — "Stage 4: controls and listening *(rev 3)*". Research: `~/tapo-apk/notes/{controls,audio}.md`. Branch: `stage4-controls-audio` (from main 9da18bf).

## Global Constraints

- Everything from stages 1–3 holds: `CGO_ENABLED=0` for non-GUI packages (`make cross`: `oto` only in `internal/audio`, imported only by the GUI), GUI tests `-tags novulkan`, `make gui gui-windows` build, the UI goroutine never blocks (every cloud call and keychain read runs in `u.run`).
- Go commands run with `GOTMPDIR=$HOME/tapo-go/.superpowers/tmp`.
- No token, password or key in logs, errors or test output.
- Live tests are read-only; any live change to a camera (LED, move) needs the user's OK first.
- Every commit ends with:
  `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>` and
  `Claude-Session: https://claude.ai/code/session_01H9C4wYuxNzwdSgFfnxuLTs`

## Review Focus

1. A switch the camera refuses (or a network error) must return to the camera's real state, with a toast — never show a state the camera doesn't have (Task 5 `TestControls_SwitchRevertsOnError`).
2. An expired token during a control call is renewed once, like streams; a non-auth error is not (Task 2 `TestCamctl_RenewsOnAuthError`, `TestCamctl_NoRenewOnOtherError`).
3. Listening never outlives its camera: switching camera, quality, leaving the view or signing out stops the sound (Task 6 `TestListen_StopsOnSwitchAndLeave`).
4. Audio extraction must not disturb video: viewers get the same bytes with or without an audio subscriber (Task 3 `TestHub_AudioDoesNotChangeVideo`).
5. Holding a pan/tilt arrow repeats moves but stops when released or when the pointer leaves (Task 6 `TestPTZ_HoldRepeatsAndStops`).

---

### Task 1: IoT client

**Files:** Create `internal/tapo/iot.go`, `internal/tapo/iot_test.go`; modify `internal/tapo/models.go` (IsAuthError: add -5001, the IoT "token expired").

**Interfaces (Produces):**
- `func (c *Client) ServiceURLs(ctx context.Context, s *Session, ids ...string) (map[string]string, error)` — signed `POST {s.AppServerURLV2}/api/v2/common/getAppServiceUrl` `{"serviceIds":ids}` → `serviceUrls`.
- `type Thing struct { ID string \`json:"thingName"\`; Model string \`json:"model"\`; URL string \`json:"appServerUrlV2"\`; Status int \`json:"status"\` }`
- `func (c *Client) Things(ctx context.Context, s *Session, iotURL string) ([]Thing, error)` — `GET {iotURL}/v2/things?page=P&pageSize=100&deviceTypes=SMART.IPCAMERA`, all pages.
- `type CameraRequest struct { Method string; Params any }`; `type CameraResponse struct { Method string \`json:"method"\`; ErrorCode int \`json:"error_code"\`; Result json.RawMessage \`json:"result"\` }`
- `func (c *Client) CameraCall(ctx context.Context, s *Session, thingURL, deviceID string, reqs ...CameraRequest) ([]CameraResponse, error)` — `POST {thingURL}/v1/things/{deviceID}/services-sync`, body per spec; accepts responses with or without `responseData`; a non-zero outer `error_code` or a non-2xx answer `{code,message}` → `*APIError{Where, Code, Msg}` (HTTP 401 → Code -5001).
- IoT requests: `checkServerURL` on every URL; headers per spec (`Authorization: ut|<token>`, `app-cid`, `x-app-name`, `x-app-version`, `x-term-id`, `x-ospf`, `x-net-type`, `x-strict: 0`, `x-locale`, User-Agent, Content-Type); no Content-MD5/X-Authorization; no token in the URL.

- [ ] Tests: `TestServiceURLs` (signed request, map parsed), `TestThings_Pages` (two pages joined, headers checked: `Authorization == "ut|tok"`, no `X-Authorization`), `TestCameraCall` (body shape `serviceId`/`multipleRequest`, both response shapes, per-method error codes kept), `TestCameraCall_Errors` (401 → APIError -5001 and `IsAuthError`; 500 `{code:-1,message:"x"}` → APIError -1; http URL refused), `TestIsAuthError` gains -5001. → FAIL.
- [ ] Implement; `go test -race ./internal/tapo/` → PASS.
- [ ] Commit `"tapo: IoT things client (service URLs, things, services-sync)"`.

### Task 2: Typed camera controls

**Files:** Create `internal/camctl/{camctl.go,camctl_test.go}`; modify `internal/account/account.go` (`func (a *Account) Controls() *camctl.Controls`, nil when signed out; built in `set()` from the keeper).

**Interfaces (Produces):**
- `type Keeper interface { Session() *tapo.Session; Renew(ctx context.Context, used *tapo.Session) (*tapo.Session, error) }` (satisfied by `*store.Keeper`)
- `type Cloud interface { ServiceURLs(...); Things(...); CameraCall(...) }` (satisfied by `*tapo.Client`)
- `func New(c Cloud, k Keeper) *Controls`
- `type Status struct { LED, Privacy, Motion bool; Sensitivity string /* low|medium|high */; Night string /* auto|on|off */; WiFiSSID string; WiFiDBm int; SD string /* "none" | "ok" | "full" | raw status */; SDTotal, SDFree string; Known map[string]bool /* which fields the camera answered */ }`
- `func (c *Controls) Status(ctx, d tapo.Device) (Status, error)` — one multipleRequest: getLedStatus, getLensMaskConfig, getDetectionConfig, getDayNightModeConfig, getConnectionType, getSdCardStatus; fields whose call failed are left out of `Known`.
- `SetLED(ctx, d, on bool) error`, `SetPrivacy(ctx, d, on bool) error`, `SetMotion(ctx, d, on bool, sensitivity string) error`, `SetNight(ctx, d, mode string) error`, `Reboot(ctx, d) error` (params `{"system":{"reboot":{}}}`)
- `type Preset struct { ID, Name string }`; `PTZ(ctx, d) ([]Preset, bool, error)` (false when getPresetConfig fails: no motor); `Move(ctx, d, dx, dy int) error` (motorMove strings), `StopMove(ctx, d) error`, `GotoPreset(ctx, d, id string) error`, `SavePreset(ctx, d, name string) error`
- Thing URL: `ServiceURLs("nbu.iot-app-server.app-v2")` once, `Things` cached; unknown device or HTTP 404 → reload the list once.
- A response's `error_code != 0` → `*tapo.APIError{Where: method, Code}`; an auth error (`tapo.IsAuthError`) → `k.Renew` and one retry.

- [ ] Tests (fake Cloud): `TestCamctl_Status` (all fields; one failing method → that field not Known), `TestCamctl_Setters` (exact params for each setter incl. strings), `TestCamctl_PTZ` (presets parsed from parallel arrays; no motor → false), `TestCamctl_ThingURLCached` (one ServiceURLs + one Things for many calls; unknown device reloads once), `TestCamctl_RenewsOnAuthError`, `TestCamctl_NoRenewOnOtherError`, `TestAccount_Controls` (nil when signed out). → FAIL.
- [ ] Implement; `go test -race ./internal/camctl/ ./internal/account/` → PASS.
- [ ] Commit `"camctl: typed camera controls over the IoT path"`.

### Task 3: Audio out of the relay stream

**Files:** Create `internal/media/audio.go`, `internal/media/audio_test.go`; modify `internal/hub/hub.go`, `internal/hub/hub_test.go`, `internal/media/mediatest/mediatest.go` (PMT with an audio stream + rate nibble, PES builder).

**Interfaces (Produces):**
- `type Codec int` with `PCMU`, `PCMA`; `type AudioChunk struct { Codec Codec; Rate int; Data []byte }`
- `type AudioExtractor struct{...}`; `func (x *AudioExtractor) Write(ts []byte) []AudioChunk` — parses PAT/PMT itself (first stream of type 0x90/0x91; rate: nibble 8 → 16000, 11 → 8000, else 16000 for PCMU, 8000 for PCMA), assembles PES across packets and calls, emits one chunk per completed PES (payload after the PES header; TS headers and adaptation fields never included); `Reset()`.
- Hub: `func (h *Hub) SubscribeAudio() *AudioViewer` (`C <-chan media.AudioChunk`, buffered 64, drop when full; `Close()`); the hub runs the extractor on the raw TS (before the video filter) only while audio viewers exist; an audio viewer alone keeps the stream running like a video viewer (grace applies).

- [ ] Tests: `TestAudioExtractor_PCMU16k` (PMT 0x91 no nibble → PCMU 16000; payload bytes exactly the PES payloads across 3 packets), `TestAudioExtractor_RateNibble` (nibble 11 → 8000; PCMA default 8000), `TestAudioExtractor_SkipsHeaders` (adaptation field bytes not in Data), `TestAudioExtractor_SplitWrites`, `TestHub_AudioSubscriber` (gets chunks), `TestHub_AudioDoesNotChangeVideo` (video viewer bytes identical with and without an audio viewer), `TestHub_AudioViewerKeepsStream` (audio viewer alone keeps it running; closing starts grace). → FAIL.
- [ ] Implement; `go test -race ./internal/media/ ./internal/hub/` → PASS.
- [ ] Commit `"media/hub: extract G.711 audio for listeners"`.

### Task 4: Decoding and playing audio

**Files:** Create `internal/audio/{g711.go,stream.go,player.go,audio_test.go}`.

**Interfaces (Produces):**
- `func DecodeG711(c media.Codec, in []byte) []int16` (ITU tables), `func Upsample2(in []int16) []int16` (sample doubling for 8 kHz)
- `type Stream struct{...}`; `func NewStream() *Stream`; `func (s *Stream) Push(c media.AudioChunk)` (decode, upsample 8k → 16k, append; keeps at most 500 ms, dropping the oldest); `Read(p []byte) (int, error)` — 16 kHz mono s16le; when empty returns silence, never blocks for long (oto reads continuously); `func (s *Stream) Buffered() time.Duration`
- `type Player struct{...}`; `func NewPlayer() *Player` (lazy: the `oto` context, 16000 Hz mono s16le, ~100 ms device buffer, is created on first `Play`, once per process); `func (p *Player) Play(s *Stream) error` (replaces any current stream), `Stop()`, `SetVolume(v float64)`, `Playing() bool`.

- [ ] Tests: `TestDecodeG711` (µ-law 0xFF → 0, 0x00 → -32124, 0x80 → 32124; A-law 0xD5 → 8, 0x55 → -8), `TestUpsample2`, `TestStream_ReadSilenceWhenEmpty`, `TestStream_Order` (pushed chunks come out in order as PCM), `TestStream_Bounded` (pushing 2 s keeps ≤ 500 ms, newest kept), `TestStream_8kUpsampled` (8 kHz chunk of 80 bytes → 320 bytes out). Player has no unit test (needs a sound device); `go build` for linux, windows (CGO_ENABLED=0) checks it compiles. → FAIL.
- [ ] Implement; `go test -race ./internal/audio/`; `CGO_ENABLED=0 GOOS=windows go build ./internal/audio/` → PASS.
- [ ] Commit `"audio: G.711 decoding, a bounded PCM stream, oto player"`.

### Task 5: Controls tab and status in Info

**Files:** Create `internal/gui/controls.go`, `internal/gui/controls_test.go`; modify `internal/gui/{info.go,camera.go,ui.go,fakes_test.go}`, `cmd/tapo-viewer/main.go`.

**Interfaces:**
- Consumes Task 2.
- `gui.Controls` interface (the camctl methods the GUI uses; `Deps.Controls func() Controls`, nil-safe).
- Panel/sheet header gets two tabs "Info" | "Controls" (`u.cam.panelTab int`); opening Info shows the Info tab.
- Entering the camera view (and switching camera) loads `Status` in the background (`u.cam.ctl` holds the last status, loading/error state); Info rows add "Wi-Fi" (`SSID · -71 dBm`, or "—") and "SD card" ("No card" / "OK · 12.3 GB free" / raw).
- Controls tab: switches "Status LED", "Privacy mode", "Motion detection" (+ segmented Low/Medium/High when on), segmented "Night vision" Auto/On/Off, button "Restart camera" → confirm dialog ("Restart <name>? It will be offline for about a minute." Restart / Cancel). A switch flips at once (optimistic), the call runs in the background; on error it flips back and toasts "Couldn't change <thing>: <reason>". Fields not Known are hidden. While loading: spinner; load error: message + Retry.

- [ ] Tests: `TestControls_LoadsOnEnter` (fake Controls called once per camera; switching camera reloads), `TestControls_SwitchOptimistic` (toggle LED → state flips before the call returns; call made with the new value), `TestControls_SwitchRevertsOnError`, `TestControls_RestartConfirms` (button → dialog; Cancel → no call; Restart → Reboot called), `TestInfoRows_WiFiSD`, `TestScreens_ControlsTab` (1280×800 panel; 400×700 sheet; loading; error). → FAIL.
- [ ] Implement; `TAPO_SCREENSHOTS=1 go test -race -tags novulkan ./internal/gui/` → PASS; look at the PNGs.
- [ ] Commit `"gui: Controls tab (LED, privacy, motion, night vision, restart); Wi-Fi and SD in Info"`.

### Task 6: Pan/tilt and Listen

**Files:** Create `internal/gui/{ptz.go,listen.go}`, tests beside them; modify `internal/gui/{overlay.go,camera.go,sidebar.go,ui.go,nav.go}`, `cmd/tapo-viewer/main.go`.

**Interfaces:**
- Pan/tilt: shown when `PTZ` reported a motor (loaded with Status). Four round arrow buttons at the video's left/right/top/bottom middle (hidden with the other controls); press → `Move(±10, 0)` / `(0, ±10)`; holding repeats every 400 ms; release or leaving the button → no further moves (one `StopMove`). Presets: a row of buttons above the bottom bar ("Positions: darpas · hayat · ners · +"); "+" opens a small dialog with a name field → `SavePreset`, then presets reload.
- Listen: `Deps.Listen` interface `{ Start(d tapo.Device, q relay.Quality) error; Stop(); SetVolume(v float64); Active() bool }` (main.go: subscribes `HubAt(d,q).SubscribeAudio()`, pushes chunks into an `audio.Stream`, plays it on one `audio.Player`); overlay button "Listen" (speaker / speaker-off icon) left of Snapshot, and a volume slider (0–100 %, saved in Settings.Volume) shown while listening. Stops on camera switch, quality toggle, leaving the camera view, fullscreen exit? (no — keeps), sign-out.

- [ ] Tests: `TestPTZ_ShownOnlyWithMotor`, `TestPTZ_PressMoves` (right arrow → Move(10,0)), `TestPTZ_HoldRepeatsAndStops` (fake clock: held 1 s → 3 moves; release → StopMove once, no more moves; pointer leave same), `TestPTZ_GotoAndSavePreset`, `TestListen_StartStop` (button toggles Start/Stop with the view's quality), `TestListen_StopsOnSwitchAndLeave` (switch camera, toggle quality, Back, SignOut → Stop), `TestListen_VolumeSaved`, `TestScreens_PTZAndListen` (C216 view with arrows + presets; listening with slider; save-position dialog). Router tests (`routed`) for press/hold/release. → FAIL.
- [ ] Implement; `TAPO_SCREENSHOTS=1 go test -race -tags novulkan ./internal/gui/` → PASS; look at the PNGs.
- [ ] Commit `"gui: pan/tilt with saved positions; Listen with volume"`.

### Task 7: Live verification, README

- [ ] Read-only live test (`TAPO_LIVE=1`): `Controls.Status` for Padest and mejtex (log fields); `PTZ(mejtex)` lists darpas/hayat/ners; Listen on Padest for 5 s with a fake player that records PCM: chunks arrive at ~16 kHz rate, PCM not silent-clipping (peak < full scale).
- [ ] **Ask the user** before any live change; with OK: Padest LED off → read → on → read; mejtex move right one step then left one step.
- [ ] README: Controls, pan/tilt, Listen.
- [ ] `make gui gui-windows`; the user tries the app.
- [ ] Commit `"Stage 4 live-verified"`.
