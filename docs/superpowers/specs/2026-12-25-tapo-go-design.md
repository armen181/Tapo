# tapo-go — design

Date: 2026-12-25 · Status: approved (user: "start implementing all … one by one",
plus "it needs to work on Windows and macOS too").

**Revision 1 (2026-12-25, after stage 1):** the user ruled out the browser UI
("we should not use any browser, our app needs to be a native Go application")
and picked a native Gio window with FFmpeg decoding the video, asking for a
"nice, modern and functional GUI" that is "responsive". Sections marked
*(rev 1)* replace the browser-UI design; stage 1 (core + CLI) is unchanged.

**Revision 2 (2026-12-25, after stage 2):** the user asked for a more
user-oriented UI and more features, and picked every option offered: camera
sidebar, better camera cards, video overlay controls, more grid layouts;
pan/tilt, camera switches, quality & info, listening; later motion events,
cloud recordings, SD card playback, desktop alerts. Probing their cameras
showed the cloud passthrough answers "Device is offline" for cameras that
stream fine, and the audio track is not plain G.711, so controls and audio
need research in the Tapo app first. New "Stage 3" section and the stage
list are marked *(rev 2)*.

**Revision 3 (2026-12-25, after the bug-fix pass):** the user approved
downloading the Tapo Android app (3.23.510) to decompile it, then approved
stages 4 and 5 as proposed and the `oto` audio library. Read-only probes on
their account proved the control path (IoT "things" services), the audio
format (plain G.711) and the cloud event API; no camera has an SD card, so
SD playback is dropped for now. New sections "Stage 4" and "Stage 5" and the
stage list are marked *(rev 3)*.

**Revision 4 (2026-12-25, after stage 5):** the user queued stage 6 (camera
settings, clips, talk, easy install — all four parts), stage 7 (a complete
GUI redesign) and stage 8 (release). Stage list marked *(rev 4)*.

**Revision 5 (2026-12-25):** the stage 7 design, from web research on camera
and NVR apps, design guidance and WCAG 2.2 (`~/tapo-apk/notes/ui-research.md`)
and an audit of today's GUI. The user opted out of design questions ("lets
implement stage 7 as it is, i will ask fixes if needed"), so every choice in
the "Stage 7" section is the builder's call. Marked *(rev 5)*.

**Revision 6 (2026-12-26):** after stage 7, the user asked to continue the
redesign ("do deep investigation, analyze all, every small detail … make it
modern, with animations … kind of mac application style") without new
questions, as for stage 7. The "Stage 7b" section is the builder's design,
from an audit of stage 7's screens. It reverses two stage 7 non-goals: a
light theme and a new icon set. Marked *(rev 6)*.

**Revision 7 (2026-12-26):** after stage 7b, the user asked for "another
round of improvements of ui", again without new questions. The "Stage 7c"
section is the builder's design, from the builder's screenshot audit plus a
fresh-eyes review of every screen; it also takes up all of 7b's deferred
minors. Marked *(rev 7)*.

**Revision 8 (2026-12-26):** the user asked to clean the code, merge to
main and make the project ready to publish on GitHub, with a tag starting
the job that publishes the artifacts. Asked and answered: MIT licence, a
public repository github.com/armen181/Tapo, first tag v0.1.0. The "Stage 8"
section is the builder's design. Marked *(rev 8)*.

Source of truth for protocol behaviour: the Flutter app in `~/tapo_cam_viewer`
(`lib/src/api/*`, `lib/src/players/relay_stream_proxy.dart`,
`lib/src/crypto/tapo_crypto.dart`). This doc records what to carry over, what
to fix, and how the Go app is shaped.

## Intent

Rewrite the Flutter Tapo Cam Viewer in Go as a **native desktop app** that runs
on **Linux, Windows and macOS** (no browser, no web technology), plus the
stage-1 command-line tool. The user wants every feature of the current app and
the roadmap, built stage by stage, in a nice, modern, functional and responsive
GUI. *(rev 1)*

## Goals

- Sign in to the Tapo cloud with email + password; stay signed in (OS keychain).
- List cameras; live view of one camera and a 2x2 grid.
- Camera controls: pan/tilt, LED, video quality, snapshot, reboot, info.
- A plain stream URL per camera that opens in mpv/VLC.
- CLI: `login`, `logout`, `list`, `play <camera>`, `serve`, `capture <camera>`.
- Later stages: per-camera settings (motion/person detection, night vision,
  privacy zones, SD card, record plan) and events + cloud clips (list, play,
  download encrypted HLS).

## Non-goals

- A browser or web-view UI. *(rev 1: the user ruled it out)*
- Direct LAN access to cameras (KLAP / RTSP). The old app has this code but
  never uses it. Revisit after stage 5 if wanted.
- Two-way talk (needs the WebRTC data channel, not reverse-engineered yet).

## Anti-goals (failure even if it "works")

- Re-encoding video. The camera's H.264 is only repackaged.
- Certificate checks turned off anywhere, or the login token sent over plain HTTP.
- A relay stream that keeps running when nobody is watching.
- Anything that only builds on Linux (`ip neigh`, `/tmp` paths, Linux-only tools).
- A GUI that freezes, stutters or waits on the network: the window must stay
  responsive at all times. *(rev 1)*

## Constraints

- Go 1.27. The CLI and every non-GUI package keep `CGO_ENABLED=0` and
  cross-compile to linux/windows/darwin × amd64/arm64. *(rev 1)* The GUI uses
  Gio: on Windows it also builds without cgo (cross-compiled from Linux, amd64
  and arm64); on Linux it needs cgo (built natively, with the `novulkan` build
  tag so the Vulkan headers aren't required); on macOS it needs cgo and is
  built on a Mac.
- Dependencies kept small: `github.com/zalando/go-keyring` (Secret Service /
  macOS Keychain / Windows Credential Manager), `golang.org/x/term`; *(rev 1)*
  for the GUI `gioui.org` v0.10.3 and `golang.org/x/exp` (Material icons only).
  Standard library for everything else.
- *(rev 1)* Video decoding uses the **FFmpeg executable** as a subprocess
  (found next to the app, on PATH, or in Homebrew's folders): shipped next to
  the app on Windows/macOS, from the package manager on Linux. Nothing is
  linked into the binary.
- The TP-Link CA bundle (`tapo_merged_ca.pem`, 10 certs incl. "TP-Link Cloud
  Root CA") is embedded with `go:embed`; the GUI embeds the Go fonts so it looks
  the same everywhere.

## Approaches considered

| Approach | Trade-off | Verdict |
|---|---|---|
| A. Go server + browser UI | One static binary, browser decodes video; but the UI lives in a browser | Picked first, then **ruled out by the user** *(rev 1)* |
| **D. Gio window + FFmpeg subprocess decoding** | All-Go native UI; FFmpeg decodes (≈8 % of a core per 720p/15 fps camera, measured); cgo for the GUI on Linux/macOS; FFmpeg shipped/installed per OS | **Picked** *(rev 1)* |
| E. Fyne window + FFmpeg | Popular toolkit, easy forms; weaker at redrawing several live videos | Rejected |
| F. Native window with a system web view (Wails) | Reuses browser video decoding; still web technology inside | Rejected (the user wants no web technology) |
| B. Native GUI + libmpv via cgo | Best video path; hardest C integration per OS (Wayland/macOS embedding) | Rejected |
| C. CLI + mpv windows only | Smallest; no buttons, one window per camera | Kept as the stage-1 `play` command |

## Architecture

```
cmd/tapo-go/          CLI: login | logout | list | play | serve | capture
internal/tapo/        cloud client: signing, login, device list, passthrough,
                      typed camera API (PTZ, LED, quality, settings …)
internal/relay/       relay negotiation (cipc-api) + one relay pull session over
                      raw TLS: request writer, multipart parser, control
                      messages (get_preview, heartbeat, stream_sequence, stop)
internal/media/       TS packet filter (PAT/PMT + video PID), H.264 access-unit
                      extraction, raw-H.264 path
internal/hub/         one hub per camera: starts the relay on first viewer,
                      re-negotiates every relay rotation, stops after the last
                      viewer leaves (grace period); fans out to viewers
internal/store/       keychain (password, session, terminal UUID); config dir
internal/server/      local HTTP stream server (CLI `serve`/`play`)
internal/account/     sign-in state + hub manager, shared by GUI and CLI (rev 1)
internal/video/       FFmpeg decoder (TS → frames) and per-camera feeds (rev 1)
internal/gui/         Gio app: screens, theme, responsive layouts (rev 1)
cmd/tapo-viewer/      the desktop app (rev 1)
```

Data path:

```
Tapo relay ──TLS──▶ relay.Session ──multipart──▶ media filter ──TS──▶ hub
   hub ──▶ /cam/{id}.ts                      (CLI: mpv/VLC)
   hub ──▶ video.Feed ──TS──▶ ffmpeg ──y4m──▶ RGBA frames ──▶ Gio window  (rev 1)
```

## Protocol reference (carry over exactly)

**Cloud signing** (every signed request): `Content-MD5 = base64(md5(body))`;
`X-Authorization: Timestamp=9999999999, Nonce=<uuid4>, AccessKey=<clientId>,
Signature=<hex(hmac_sha1(secretKey, md5b64 + "\n" + ts + "\n" + nonce + "\n" + urlPath))>`;
plus header `signature-required: true`. `clientId`/`secretKey`/login base and
`appType = TP-Link_Tapo_Android` from `tapo_crypto.dart`.

**Login:** `POST {loginBase}/api/v2/account/getAccountStatusAndUrl`
`{appType, cloudUserName}` → `result.accountApiUrl`; then
`POST {accountApiUrl}/api/v2/account/login` with the body in
`tapo_api_client.dart` (`terminalUUID` = persisted random UUIDv4,
`refreshTokenNeeded: true`) → `token`, `refreshToken`, `appServerUrlV2`, ….
Error = `errorCode`/`error_code` ≠ 0. Token refresh = log in again with the
stored password (what the APK does).

**Authenticated cloud calls:** token and terminal info go in the **query
string** (`token, appName, appVer, termID, ospf, locale, brand, termMeta,
termName, model`), never a header. Device list:
`POST {appServerUrlV2}/api/v2/common/getDeviceListByPage {index:0, limit:100}`.
Passthrough: `POST {device.appServerUrlV2 || session.appServerUrlV2}/api/v2/common/passthrough`
body `{requestData:{method, params}, deviceId}` with headers `X-Source: tapo-app`,
`X-Brand: TPLINK`, `X-Client-Id: <terminalUuid>`, `User-Agent: p2p-client-native/0.0.1`;
device result at `result.response.{error_code, result}`. Camera detection:
`deviceType` contains `IPCAMERA`/`camera`, or model matches `^C\d{2,3}`.

**Relay negotiation:** region = `^n-([a-z0-9]+)-wap` on the `appServerUrlV2`
host (default `aps1`). `POST https://{region}-cipc-api.i.tplinkcloud.com/v2/relay/request`
with headers `Authorization: <login token>`, `User-Agent: Tapo_APP/3.20.512_Android/Android 15`,
`X-Client-Id`, `X-Source: tapo-app`, `X-Brand: TPLINK`, `X-Ca-Type: cloud-self`,
`X-Request-Signature: <random 10 alphanumerics>`; body
`{deviceId, deviceType, playerId:<terminalUuid>, cloudType:2, rootCaVer:"1",
dataTimeoutCount:0, streamType:0, preConnection:0, resolution:"VGA"}` →
`result.relayUrl` (or `relayBussinessUrl`). The old app effectively ran this
request twice with a 2 s pause and used the second answer (its
`preConnectionBatchRequest` step never succeeds, see the analysis). Keep
that parity first; test live whether one call is enough.

**Relay pull** (one session ≈ 60 s): raw TLS to the relay host:443 — Go's
`net/http` can't be used because of `Content-Length: 9223372036854775807`.
Request head and headers exactly as in `relay_stream_proxy.dart`
`_openUpstream` (`X-token` = **login token**; the relayToken is rejected).
Body is an endless multipart with boundary `--client-stream-boundary--`;
JSON parts written by the client:
1. hello `{"type": "notification", "params": {"event_type": "heartbeat"}}`
2. `{"type": "request", "seq": N, "params": {"preview": {"streams": [0, 1], "channels": [0], "resolutions": ["VGA"], "audio": ["default"]}}}`
3. heartbeat every 15 s
4. every 25 received video parts: `{"type": "notification", "params": {"event_type": "stream_sequence"}}`
   with extra part headers `X-Data-Received: <last X-Data-Sequence>`, `X-Session-Id`
5. on close: `{"type": "request", "seq": N, "params": {"stop": "preview"}}` (+ `X-Session-Id`)

The old app wrote the HTTP head with LF line endings (Dart `writeln`). Use
CRLF; if the relay rejects it, fall back to LF.

**Relay response:** HTTP head, then multipart whose boundary may be
`--device-stream-boundary--` **or** `--client-stream-boundary--` (can change
between sessions; match whichever appears). Part headers: `Content-Type`
(`video/mp2t`, `application/json`, audio, or **empty**), optional
`Content-Length`, `X-Data-Sequence`. JSON parts carry `session_id` and
`event_type`. Forward every part that isn't JSON (or audio once TS was seen).

**TS filtering:** re-align to the 188-byte grid; parse PAT/PMT; forward only
PID 0, PMT PIDs and the first video PID (stream types 0x1B, 0x24, 0x10, 0x02,
0x1F). Drop the proprietary stream (type 0x90), which otherwise hangs ffmpeg's probe.
Cameras that send raw H.264 instead of TS (C216): sync on the first SPS, then
synthesize 25 fps timestamps.

**Rotation:** the relay closes the pull about every 60 s. Re-negotiate in the
background (backoff 1, 2, 4, 8 s; give up after 6 failures) and splice the
new session onto the same viewers. Viewers never see the gap.

## Fixes vs. the old app (by design, not copied)

- Certificate verification on for the relay socket too (system roots +
  embedded TP-Link CA). If the relay certificate doesn't chain, find out
  which CA it needs. Don't switch verification off.
- No plain-HTTP relay hosts.
- Stream lifetime is owned by the hub with `context` cancellation: no
  orphaned sessions when a view closes mid-negotiation.
- Bounded buffers on every path (keep only the current GOP for late joiners).
- Watchdog/reconnect state reset on every new session.

## Video in the app *(rev 1)*

- One `video.Feed` per camera on screen, shared by every view showing it. It
  subscribes to the camera's hub and pipes the filtered TS into FFmpeg:
  `ffmpeg -hide_banner -loglevel error -flags low_delay -probesize 1000000
  -analyzeduration 1000000 -f mpegts -i pipe:0 -an -sn
  -vf scale='min(1920,iw)':-2:out_range=full -pix_fmt yuv420p
  -f yuv4mpegpipe pipe:1` (no `-fflags nobuffer`: with piped input it drops
  half the frames; `out_range=full` matches Go's YCbCr conversion). FFmpeg
  starts only when the camera's first video arrives. The y4m header gives
  the size and frame rate; each frame is converted to a new RGBA image off
  the UI goroutine (frames are immutable; the UI and pacer may hold them).
- A pacer releases frames at the camera's frame rate with a jitter buffer of
  about 2 frames (relay data arrives in bursts) and drops old frames instead of
  falling behind live.
- The window redraws only when a new frame or state arrives; the GPU scales
  the frame (letterboxed) to its area.
- A feed that nobody shows stops 3 s later (FFmpeg exits, the hub viewer
  closes; the hub's 10 s grace then stops the relay). A failed feed shows the
  reason and retries with backoff (2, 4, 8, 15 s).
- Snapshot: the current frame is saved as PNG to `<Pictures>/Tapo/`.

## Stream lifecycle

One hub per camera, reference-counted by viewers (app feeds, TS clients,
CLI). First viewer starts negotiation; the last one leaving starts a 10 s grace
timer, then stop-preview + close. Grid cells start staggered (~1.5 s apart)
to avoid relay concurrency refusals.

## GUI *(rev 1)*

Dark, modern Material-style look: background `#0F1115`, surfaces `#1A1D21`,
accent `#00B8A9`, text `#E6E6E6`, errors `#FF6B6B`, 12 dp corner radius, Go
fonts, Material icons. Video areas are black.

Screens:
- **Sign-in:** centered card (max 400 dp): app mark, "Tapo Viewer", "Sign in
  with your TP-Link account", email, password (masked, show/hide), "Stay signed
  in" (on), "Sign in" button with a spinner while working, error text. Enter
  submits.
- **Cameras:** top bar (app mark + title, Cameras/Grid toggle, account menu with
  Sign out); a grid of camera cards: last frame as thumbnail (placeholder icon
  if none), name, model; hover highlight; click opens the camera.
- **Camera:** top bar with back, name and model; the video fills the rest,
  letterboxed; centered overlay while connecting (spinner) or failed (reason +
  "Retrying in N s"); toolbar buttons: Snapshot, Fullscreen. Stage 3 adds the
  pan/tilt pad, LED and quality here.
- **Grid:** four live cells, each with the camera name (click to pick another
  camera from a list), a status overlay and an expand button. Cells start 1.5 s
  apart. Choices persist.
- **FFmpeg missing:** what is missing and how to install it on this OS, with a
  Retry button.

```
Wide (≥ 1000 dp)                          Compact (< 600 dp)
┌─────────────────────────────────────┐   ┌──────────────────┐
│ ◉ Tapo Viewer   [Cameras][Grid]  ⋮  │   │ ◉ Tapo   [▦][⊞] ⋮│
├─────────────────────────────────────┤   ├──────────────────┤
│ ┌───────┐ ┌───────┐ ┌───────┐ ┌───┐ │   │ ┌──────────────┐ │
│ │ frame │ │ frame │ │ frame │ │   │ │   │ │    frame     │ │
│ ├───────┤ ├───────┤ ├───────┤ ├───┤ │   │ ├──────────────┤ │
│ │Padest │ │ ners  │ │ avto  │ │   │ │   │ │ Padest  C100 │ │
│ │C100   │ │ C100  │ │ C216  │ │   │ │   │ └──────────────┘ │
│ └───────┘ └───────┘ └───────┘ └───┘ │   │ ┌──────────────┐ │
└─────────────────────────────────────┘   │ │    frame     │ │
                                          └──────────────────┘
Camera view                               Grid (medium/wide 2x2, compact 1 column)
┌─────────────────────────────────────┐   ┌─────────────────┬─────────────────┐
│ ←  Padest · C100        [Snap] [⛶]  │   │ Padest ▾      ⤢ │ ners ▾        ⤢ │
├─────────────────────────────────────┤   │     (video)     │     (video)     │
│                                     │   ├─────────────────┼─────────────────┤
│            (live video)             │   │ avto ▾        ⤢ │ varot ▾       ⤢ │
│           ⟳ Connecting…             │   │ ⚠ device offline│     (video)     │
└─────────────────────────────────────┘   └─────────────────┴─────────────────┘
```

Responsive rules: size classes by window width — compact < 600 dp, medium
600–999 dp, wide ≥ 1000 dp. Camera cards: `clamp(width / 260 dp, 1, 5)`
columns. Grid: 2 columns on medium/wide, 1 scrolling column on compact. The top
bar shows icon-only buttons on compact. Minimum window 360 × 480 dp.

Smoothness rules: the UI goroutine never waits on the network, the keychain or
FFmpeg; sign-in, restore and device refresh run in the background and post
their result; frames are prepared off the UI goroutine.

Keyboard: `Esc` back, `F` fullscreen in the camera view.

The app binary is `tapo-viewer` (built with `-H windowsgui` on Windows); the
CLI stays `tapo-go`. Settings (grid cells) live in
`<UserConfigDir>/tapo-go/settings.json`; thumbnails in
`<UserCacheDir>/tapo-go/thumbs/`.

## Stage 3: a more user-oriented app *(rev 2)*

**Camera cards:** each card shows a status badge — **Live** (playing now),
**Offline** (the relay said the camera is offline), nothing while unknown —
and "Updated N min ago" under the name. While the cameras screen is open, a
background refresher visits cameras whose picture is missing or older than
10 minutes, one at a time: it opens the stream until the first frame (or an
offline answer, or 20 s), saves the picture and closes it. The device list is
refreshed in the background every 5 minutes.

**Camera view:**
- A sidebar (260 dp, medium/wide) lists every camera with a small picture,
  name and badge; clicking one switches the live view. On compact windows a
  "cameras" button in the bar opens the same list as a drawer.
- The controls sit over the bottom of the video on a dark gradient: quality
  (HD/SD), Snapshot, Info, Fullscreen. They hide after 3 s without mouse
  movement while playing and come back on movement; they stay while
  connecting or failed. Double-click the video for fullscreen.
- Fullscreen is immersive: no top bar, no sidebar. `Esc` or the window
  manager leaves it (the app follows the window's real mode where the
  toolkit reports it: Windows and macOS; Gio doesn't report window-manager
  fullscreen changes on Linux).
- Info opens a panel (right side on wide windows, a bottom sheet otherwise)
  with name, model, firmware, hardware version, MAC, device id, IP when known,
  and the live stream's resolution, frame rate and quality.
- Snapshot only saves a live picture, never overwrites (adds -2, -3 …), goes
  to the system Pictures folder (XDG on Linux) under `Tapo/`, and the toast
  shows the full path.

**Quality:** HD and SD are separate relay streams (`resolution` "HD" or
"VGA" in negotiation and in the preview request), so a camera's feed and hub
are per quality. The camera view remembers each camera's choice (default HD);
grid cells use SD.

**Grid:** a 1 / 4 / 9 layout switch above the grid (1×1, 2×2, 3×3; compact is
always one column); drag a cell's name bar onto another cell to swap them;
picking a camera that is already shown swaps the two cells; `Esc` closes the
picker first. Layout and cells persist.

**Moved to stage 4 (research first):** listening (the audio track uses a
private stream type that no standard codec decodes — possibly encrypted per
`getMediaEncrypt`), pan/tilt, the LED/night vision/privacy/motion switches,
Wi-Fi signal and restart (the cloud passthrough path doesn't reach these
cameras). Stage 4 starts by decompiling the Tapo Android app.

## Stage 4: controls and listening *(rev 3)*

**Control path (live-verified, read-only):** the old cloud passthrough answers
-20571 for these cameras; the Tapo app uses the IoT "things" service instead.
1. `POST {appServerUrlV2}/api/v2/common/getAppServiceUrl` (signed like the
   device list) with `{"serviceIds":["nbu.iot-app-server.app-v2"]}` →
   `serviceUrls` (e.g. `https://aps1-app-server.iot.i.tplinkcloud.com`).
2. `GET {iot}/v2/things?page=0&pageSize=100&deviceTypes=SMART.IPCAMERA` →
   `data[]` with `thingName` (= device id) and the thing's `appServerUrlV2`.
3. `POST {thing appServerUrlV2}/v1/things/{deviceId}/services-sync` with body
   `{"serviceId":"passthrough","inputParams":{"requestData":{"method":"multipleRequest","params":{"requests":[{method,params}…]}}}}`
   → `outputParams.responseData.result.responses[]` (each with `method`,
   `error_code`, `result`; some answers omit `responseData`).
   These two IoT calls are not signed: headers `Authorization: ut|<token>`,
   `app-cid: app:TP-Link_Tapo_Android:<termID>`, `x-app-name`,
   `x-app-version`, `x-term-id`, `x-ospf`, `x-net-type`, `x-strict: 0`,
   `x-locale`, a Tapo `User-Agent`, `Content-Type: application/json;charset=UTF-8`.
   An expired token is renewed like for streams.

**Camera methods** (inside `multipleRequest`; values are strings):
`getLedStatus`/`setLedStatus` `{"led":{"config":{"enabled":"on|off"}}}`;
`getLensMaskConfig`/`setLensMaskConfig` (privacy)
`{"lens_mask":{"lens_mask_info":{"enabled":"on|off"}}}`;
`getDetectionConfig`/`setDetectionConfig`
`{"motion_detection":{"motion_det":{"enabled":"on|off","sensitivity":"low|medium|high"}}}`;
`getDayNightModeConfig`/`setDayNightModeConfig` `{"image":{"common":{"inf_type":"auto|on|off"}}}`;
`rebootDevice` `{"system":{"reboot":{}}}`; `getConnectionType`
`{"network":{"get_connection_type":["null"]}}` (→ `ssid`, `rssiValue` dBm);
`getSdCardStatus` `{"harddisk_manage":{"table":["hd_info"]}}`; pan/tilt
`motorMove` `{"motor":{"move":{"x_coord":"10","y_coord":"0"}}}` (relative),
`stopMove` `{"motor":{"stop":"null"}}`, `getPresetConfig`
`{"preset":{"name":["preset"]}}` (→ `id[]`, `name[]`), `motorMoveToPreset`
`{"preset":{"goto_preset":{"id":"1"}}}`, `addMotorPostion`
`{"preset":{"set_preset":{"name":"…","save_ptz":"1"}}}`.

**What the user sees:**
- The camera view's side panel / sheet gets two tabs: **Info** and
  **Controls**. Controls has switches for Status LED, Privacy mode, Motion
  detection (with Low/Medium/High), Night vision (Auto/On/Off), and a Restart
  button that asks first. A switch changes at once and turns back with a toast
  if the camera refuses. Info adds Wi-Fi (network name and signal) and SD card.
- Pan/tilt shows only for cameras that answer `getPresetConfig` (the C216s):
  four arrow buttons over the video (a press moves a step; holding repeats),
  the saved positions as buttons, and "Save position" (asks for a name).
- The video controls get a **Listen** button (speaker icon) and a volume
  slider: off by default; one camera at a time (switching camera or leaving
  stops it).

**Audio (live-verified):** the relay TS carries G.711 on the PMT's audio PID:
stream type 0x91 = µ-law, 0x90 = A-law; 16 kHz unless the TP-Link rate nibble
(top 4 bits of the ES entry's 4th byte) says 8 (16 kHz) or 11 (8 kHz); A-law
defaults to 8 kHz. Not encrypted on the relay. The hub extracts the audio PES
payloads for audio subscribers (video viewers are unchanged); the GUI decodes
to 16-bit PCM, doubles 8 kHz samples to 16 kHz, and plays through `oto`
(one 16 kHz mono context per process) with a ~250 ms buffer.

## Stage 5: events and alerts *(rev 3)*

**Events API (live-verified, read-only):** `getAppServiceUrl` with
`["tapocare.app.cloud"]` → host; `GET {host}/v2/service/url/secondary?clientTypes=app_cloud,web`
→ a JSON array; the `app_cloud` entry's `url` is the events base.
`POST {base}/v2/activities/listActivities` (ut| headers plus
`x-cipher-suite: 2`), body `{"startTime":ms,"endTime":ms,"from":"0-0","pageSize":N,"timestampOrder":"desc","filter":{"deviceIds":[…]}}`
→ `listing[]` with `device`, `event{type, timestamp ms, data{snapshot{url,
encryptionMethod, decryptionInfo{key, iv}}, video{streamUrl, duration…}}}`.
Snapshots are fetched without auth and decrypted with AES-128-CBC (PKCS7) or
-CTR (base64 key/iv). Clips are HLS at `streamUrl` + `?token=<token>` (AES-128
inside the playlist), played by FFmpeg into the existing video pipeline.

**What the user sees:** an **Events** tab next to Cameras and Grid: events
grouped by day (snapshot, camera, event type, time), a camera filter, "Load
more"; clicking an event plays its clip (play/pause, progress). **Desktop
alerts:** while the app runs it asks for new events every 30 s and shows a
system notification ("Motion at Padest"), using the system's own tool
(`notify-send`, PowerShell toast, `osascript`); clicking opens the event
where the system reports clicks (Linux); elsewhere the Events tab shows how
many are new. Alerts can be turned off per camera.

**Not now:** SD-card playback (no camera has a card; the method names are in
the research notes), two-way talk (not requested).

## Stage 7: GUI redesign *(rev 5)*

**Intent.** The GUI grew screen by screen through stages 2–5: about ten button
and pill styles, spacing and sizes set per screen, navigation that changes per
screen (top tabs on Cameras/Grid/Events, different bars in the camera view and
the player), settings scattered (alerts in each camera's Controls tab, volume
on the video, quality per camera, no settings screen), only `Esc` and `F` on
the keyboard, no visible keyboard focus, no hover hints on icon buttons, and
the live video gets about half the window in the camera view. The user wants a
complete redesign: modern, responsive, easy to use, functional and accessible.
Success: it feels like one product; every feature from stages 1–5 is still
there and easier to reach; it works from 360 dp to 4K and from the keyboard.

**Goals.** One design system (tokens + components) used by every screen; one
navigation model; the video as large as the window allows; every action
reachable by mouse and keyboard with visible focus; WCAG 2.2 AA where the
toolkit allows; a Settings screen; the event loop (alerts → events → clip →
live camera) one click per step.

**Non-goals.** New camera features (stage 6: zones, siren, schedules, saving
clips, the day timeline, talk, tray, installers — stage 7 leaves room for
them: a Recordings destination and more Controls sections). A light theme
(camera apps are dark-first; the tokens allow one later). A new icon set (the
Material icons stay: one consistent family). Desktop screen-reader support
(Gio v0.10.3 has no Windows/macOS/Linux accessibility bridge — only Android
reads `io/semantic`; labels are added anyway). Camera groups/sites (the API
has no such data). Streaming live video on hover (the site's upload is slow).

**Anti-goals.** Losing any feature, shortcut or setting; a camera view whose
video is smaller than today's at the same window size; the UI goroutine
waiting on anything; animation running while video plays; controls that
vanish while the user is using them; colour as the only signal of a state.

**Approaches.**
1. *Restyle in place* — new colours and widgets on today's screens. Cheapest,
   but keeps the per-screen navigation and the per-screen code that caused
   the inconsistency: not a redesign.
2. *A design-system layer and a new shell, screens rebuilt on them, reusing
   the app's state and services* (feeds, controls, listening, events, alerts,
   settings, tasks). **Picked:** it fixes the cause (no shared building
   blocks) while keeping the tested non-visual logic.
3. *Another toolkit* (Fyne, or a web view such as Wails). Ruled out: the user
   requires a native Go app without a browser, and Gio already runs on all
   three systems. Using gio-x components was also set aside: their look and
   focus handling differ, and tooltips/menus/dialogs are small enough to own.

### Design system

**Colour tokens (dark).** Elevation by tone, not shadows; black only behind
video.

| Token | Value | Use |
|---|---|---|
| `bg` | `#0E1013` | window background |
| `surface1` | `#15181D` | rail, panels, sheets |
| `surface2` | `#1B1F25` | cards, tiles, rows |
| `surface3` | `#232830` | hover, inputs, menus, dialogs |
| `surface4` | `#2C323C` | pressed, selected |
| `outline` | `#2F3540` | hairlines, dividers |
| `outlineStrong` | `#7A8494` | control edges (≥ 3:1 on surfaces) |
| `text` | `#ECEEF1` | primary text |
| `textMuted` | `#A7AFBB` | secondary text (≥ 4.5:1 on surface3) |
| `textFaint` | `#6F7785` | disabled only, never information |
| `accent` | `#2CC5B5` | primary actions, selection, links |
| `onAccent` | `#00201D` | text on accent |
| `focus` | `#8FEDE2` | 2 dp focus ring (≥ 3:1 on every surface) |
| `live` | `#3FCF8E` | Live, online |
| `warn` | `#F2B544` | Connecting, motion events |
| `error` | `#FF6B6B` | errors, failures |
| `offline` | `#8B93A0` | Offline (always with an icon) |
| `person` | `#FF8A65` | person events |
| `scrim` | black 0 → 80 % gradient | text over video (≥ 4.5:1 even over a white picture) |

A test checks every text/background pair the UI uses is ≥ 4.5:1 and every
control edge, status colour and the focus ring is ≥ 3:1 on its surfaces.

**Type.** The system's UI font with the Go font as fallback (Gio loads system
fonts): typeface list `Segoe UI, Helvetica Neue, Noto Sans, Go` — TrueType
families only (amended during the build: Gio draws nothing for CFF2 fonts —
Cantarell's variable OTF left every label empty — so OTF-only families such
as SF Pro, Inter and Cantarell are left out; a test renders text with the
theme to catch this). Scale (size/line,
weight): display 28/34 bold (screen titles, wide), title 20/26 semibold,
subtitle 16/22 medium, body 14/20, label 13/18 medium, caption 12/16. A
**Text size** setting (90, 100, 110, 125, 150 %) scales `sp`.

**Space and shape.** 4 dp grid: 4, 8, 12, 16, 24, 32, 48. Radii: 8 controls,
12 buttons/inputs/rows, 16 cards/tiles/panels/dialogs, full for chips and
pills. Interactive targets ≥ 32 dp (icon buttons 40 dp, rail items 56 dp
tall), spaced so 24 dp circles never overlap (WCAG 2.5.8).

**Motion.** Overlays and tooltips fade in 150 ms; panels and sheets slide
200 ms ease-out; nothing animates on or over playing video beyond the
overlay fade. **Reduce motion** (setting) makes all of it instant and stops
pulsing dots.

**Components** (every screen uses only these):
- *Clickable base:* hover tone, pressed tone, disabled style; focusable with
  `Tab`/`Shift+Tab` in visual order; `Enter`/`Space` activate; a 2 dp `focus`
  ring 2 dp outside the shape when focused by keyboard; an `io/semantic`
  label and class.
- *Button:* primary (accent), secondary (surface3 + outline), ghost, danger
  (error text; never the primary/default action); optional leading icon; busy
  state with spinner. *IconButton:* 40 dp, toggled state, and a **mandatory
  tooltip**.
- *Tooltip:* after 500 ms hover or immediately on keyboard focus; stays while
  the pointer is over it; `Esc` hides; drawn in a top layer, kept on screen.
- *Chip* (filter, selectable), *StatusChip* (icon + text + colour: Live,
  Offline · since 14:32, Connecting…, Privacy on), *Badge* (count, 99+).
- *Segmented* (single choice; arrow keys move), *Switch row* (title,
  description, switch; the whole row toggles), *Tabs* (arrow keys move),
  *Slider* (arrow keys step), *List row*, *Section header*, *Card*.
- *Menu / Dropdown:* opens below its anchor (flips if needed); Up/Down/Home/
  End move, Enter picks, Esc closes and returns focus to the anchor.
- *Dialog:* modal on a scrim, focus kept inside, Esc cancels, Enter confirms
  (not for danger: a danger dialog's default is Cancel).
- *Sheet / drawer:* side or bottom panel on a scrim for narrow windows.
- *Toast:* bottom centre, icon + text + optional action, 4 s (errors 6 s),
  never covers the focused element's row.
- *Empty state:* icon, title, text, optional action. *Spinner.*

### Shell and navigation

Destinations: **Live**, **Events**, **Settings** (stage 6 adds Recordings
before Settings). Detail screens: **Camera** (from Live, Events or a grid
cell) and **Event** (inside Events).

- **Rail** (width ≥ 600 dp): 80 dp, app mark on top, destinations as icon +
  label (selected: accent pill behind the icon), Events with a count badge;
  the account button at the bottom (menu: email, Sign out).
- **Bottom bar** (width < 600 dp): the three destinations, 64 dp; hidden on
  detail screens, which show a back button instead.
- Keyboard: `Ctrl+1/2/3` destinations (Cmd on macOS), `Esc` closes the
  top-most thing (menu → dialog → sheet/panel → fullscreen → back to the
  previous screen), `?` or `F1` opens the shortcut sheet. The window title
  follows the screen ("Padest — Tapo Viewer").

```
Wide (≥ 1200 dp), Live                     Compact (< 600 dp), Live
┌────┬──────────────────────────────────┐  ┌──────────────────┐
│ ◉  │ Live  10 cameras · 8 online       │  │ Live    [▦|⊞]    │
│    │                 [Cameras|Grid] ⟳  │  ├──────────────────┤
│ ▣  │ Recent events            See all ›│  │ ┌──────────────┐ │
│Live│ ┌────┐┌────┐┌────┐┌────┐┌────┐     │  │ │   picture    │ │
│ 🔔3│ └────┘└────┘└────┘└────┘└────┘     │  │ │▁Padest ●Live▁│ │
│Evts│ ┌────────┐┌────────┐┌────────┐     │  │ └──────────────┘ │
│ ⚙  │ │picture │ │picture │ │picture │   │  │ ┌──────────────┐ │
│Set.│ │▁Padest ●Live▁│ ners ○Offline│   │  ├──────────────────┤
│ 👤 │ └────────┘└────────┘└────────┘     │  │ ▣Live 🔔Evts ⚙Set│
└────┴──────────────────────────────────┘  └──────────────────┘
```

### Screens

**Live.** Header: "Live", "10 cameras · 8 online", a [Cameras | Grid]
segmented switch, in Grid a [1 | 4 | 9] layout switch, and a refresh-pictures
icon button.
- *Recent events strip* (Cameras view, window ≥ 600 × 600 dp, when the
  account has events): the 12 newest events as small cards (picture 16:9,
  kind icon + colour, camera, time), scrolling sideways; click opens the
  event; "See all" opens Events. It reloads with new alerts.
- *Camera tiles:* auto-fit columns `clamp(width / 280 dp, 1, 6)`, 16:9
  picture edge to edge (radius 16), a bottom scrim with the name (subtitle),
  a StatusChip and "Updated 3 min ago" (caption). Offline: picture dimmed,
  Offline chip with the time. Hover: lighter outline; keyboard: arrow keys
  move between tiles, `Enter` opens. The model moves to Info.
- *Grid:* 1×1 / 2×2 / 3×3 cells sized to fit (compact: one scrolling
  column). Each cell: a top scrim bar with the camera name (a dropdown to
  pick another camera) and status; an open-camera icon button. Swap by
  dragging the name bar (as today), **or** with the cell menu "Swap with…"
  (single-pointer alternative, WCAG 2.5.7), **or** `Ctrl+arrow` on a focused
  cell.

**Camera.** The video is as large as possible:

| Width | Layout |
|---|---|
| ≥ 1600 dp | rail · camera list (240 dp, collapsible) · video · panel (360 dp, collapsible) |
| 840–1599 dp | rail · video · panel (360 dp); camera list as a drawer |
| 600–839 dp | rail · video; panel as a bottom sheet (≤ 60 % height); list as drawer |
| < 600 dp | video full width with a back bar; panel as bottom sheet; list as drawer |

The panel starts closed below 1600 dp and remembers its state and tab.
- *Over the video* (scrims, auto-hiding): top — back, name + StatusChip,
  camera-list toggle, panel toggle; bottom — HD/SD, Listen (+ volume),
  Snapshot, Fullscreen; pan/tilt arrows at the edges when the camera can
  move. Connecting/failed states as today, centred.
- *Auto-hide:* after 3 s idle while playing; never while the pointer is over
  the controls, keyboard focus is inside them, a menu/slider is in use, the
  video is connecting/failed, or **Keep video controls visible** (setting) is
  on. Mouse movement or any key shows them; a click on the video toggles them;
  double-click is fullscreen.
- *Panel tabs:* **Controls** (the stage 4 switches, sensitivity, night vision,
  Desktop alerts, Restart), **Pan & tilt** (d-pad, saved positions as chips,
  Save position), **Events** (this camera's newest events; click plays it in
  Events), **Info** (device + stream details, Wi-Fi, SD).
- *Shortcuts:* arrows pan/tilt, `1`–`9` saved positions, `F` fullscreen, `M`
  listen, `S` snapshot, `Q` quality, `I` panel, `[` / `]` previous/next
  camera. Single-key shortcuts can be turned off (WCAG 2.1.4).

**Events.** Header: "Events", a camera dropdown and kind chips [All · Person
· Motion] (kind filters the loaded events; Load more continues).
- Width ≥ 1000 dp: list-detail — list pane 420 dp, the selected event plays
  on the right ("Select an event" when none). Narrower: the list, and the
  event opens as its own screen with a back button.
- Rows: picture 160×90 (compact 120×68), kind icon + colour + label, camera,
  time, "0:16" or "No video"; grouped by day; the selected row highlighted.
  Up/Down move the selection (list-detail plays it), Enter opens.
- Player: video fitted 16:9, play/pause, time, a seek bar (click, drag,
  `←`/`→` 5 s), the title (kind at camera, day and time) and **Open live
  view**. `Space` plays/pauses.
- Badge, alerts, stale reload and paging behave as stage 5 (with its fixes).

**Settings** (one scrolling column, max 720 dp, section headers):
- *Account:* email; Sign out.
- *Alerts:* what desktop alerts do; a switch per camera (the same setting as
  the Controls tab); **Send a test notification**; a note when the system has
  no notification tool.
- *Video:* quality for cameras opened the first time (HD/SD); Keep video
  controls visible; listening volume.
- *Appearance & accessibility:* Text size, Reduce motion, Single-key
  shortcuts.
- *Keyboard shortcuts:* the same list as the `?` sheet.
- *About:* version, FFmpeg path, data folders.
New settings persist in `settings.json` with defaults: quality HD, keep
controls off, text 100 %, reduce motion off, single-key shortcuts on.

**Sign-in, starting, FFmpeg missing, offline:** sign-in as a centred card
(max 400 dp) on the new components, focus order email → password → show →
stay signed in → Sign in, Enter submits, errors inline with an icon; the
others as empty states with their action (Retry, Try again).

### Responsive rules *(rev 5, replace rev 1)*

Width classes: compact < 600, medium 600–839, expanded 840–1199, large
1200–1599, extra-large ≥ 1600 dp. Height compact < 480 dp hides the recent
events strip. Minimum window 360 × 480 dp. Tables above give each screen's
layout per class.

### Accessibility

Contrast as in the token table (tested); visible 2 dp focus ring; `Tab` order
follows the visual order; every icon button has a tooltip and a semantic
label; every status has an icon and text; targets ≥ 32 dp; `Esc` everywhere;
drag has single-pointer and keyboard alternatives; Reduce motion; Text size;
single-key shortcuts can be turned off. Desktop screen readers can't read a
Gio app today; the README says so.

### Testing

Unit tests for tokens (contrast), width classes, every component's keyboard
and pointer behaviour (focus traversal, activation, tooltip timing, Esc,
menus, dialogs), the shell (destinations, shortcuts, Esc chain), each screen
through the existing headless frame harness, and every setting's effect.
Screenshots of every screen at 400, 800, 1280 and 1920 dp wide replace the
old ones in `internal/gui/testdata/screens/`. A read-only live run on the
user's account checks Live, Camera (Padest) and Events.

### Left to the builder

Exact component APIs and file layout; icon choices within the Material set;
copy wording beyond what is fixed above; animation helper design.

## Stage 7b: Mac-style look and motion *(rev 6)*

**Intent.** Stage 7 gave the app one design system and one navigation model,
but it still looks like an Android app on a desktop: Material filled icons, a
navigation rail and a phone-style bottom bar, underline tabs, flat
blue-black surfaces, a teal accent on every control, and no motion at all
(things appear and vanish in one frame). The user asked to continue the
redesign: "do deep investigation, analyse all, every small detail, think how
it would be better, make it modern, with animations, that user will like
use it, kind of mac application style". Success: the app feels like a
current macOS app (macOS 26 style: floating glass sidebar, toolbar
capsules, soft depth, spring motion) on all three systems. Every stage 1–7
feature, shortcut and setting is still there, and nothing gets slower.

**Audit of stage 7 (what this stage fixes, from screenshots at 400–1920 dp).**
- *Identity:* rail + bottom bar + Material icons read as Android. The teal
  accent fills every selected control (segmented thumbs, switches, chips,
  rail pill), so nothing stands out. Surfaces are blue-black and flat, with
  no depth between sidebar, content and popovers.
- *Hierarchy:* the 28 sp page titles ("Live", "Settings") are phone-style
  large titles. The toolbar controls sit at different heights from the
  title. Section headers and body text are close in size and weight.
- *Small defects:*
  - The Settings volume slider's inactive track is invisible on its card.
  - "Updated just now" on a bright tile picture is hard to read.
  - The "Stay signed in" label sits 5 px above its checkbox's centre.
  - At 400 dp the Live header truncates to "10 cameras · 10 o…".
  - The recent-events strip cuts its last card with no edge fade.
  - Online tiles show no status, only offline ones do.
  - The camera view's top-right glyphs (list, "view day") don't say what
    they do.
  - The grid's per-cell header strips take 40 dp from every cell's video.
- *Structure:* cameras are picked in three places (tiles, the camera-view
  list drawer, grid menus). Settings is one long column at any width.
  Overlays, sheets and menus pop with no transition; tooltips can leave the
  window (stage 7 deferred minors).
- *Missing desktop conventions:* no right-click menus, no search, no
  appearance choice (light/dark, accent), no hover feedback beyond colour.

**Goals.** One mac-style look on Windows, macOS and Linux:
- Light, Dark and System appearance, plus accent colours.
- Own thin-line icons.
- A floating glass sidebar that also lists the cameras, and a unified
  toolbar per screen.
- Glass controls over video that blur the live picture behind them.
- A motion system (springs and fades) used by every interactive element.
- Right-click menus and camera search.
- A Preferences panel in place of the long Settings page.
- All stage 7 accessibility kept (keyboard, focus, contrast AA in both
  appearances, text size, Reduce motion), plus Reduce transparency.

**Non-goals.**
- A custom window title bar. The native frame stays: Gio's undecorated
  windows lose OS snapping on Windows and resizing behaviour on Linux.
- A separate Settings window. Gio supports more windows, but shared state
  across window goroutines is a new class of bugs; a floating panel looks
  the same.
- Real blur behind non-video surfaces. Gio cannot read back the frame, so
  sidebar, menus and dialogs use tinted solid "glass".
- Bundling a font: SF Pro and Inter are OTF or variable-only, Gio draws
  nothing for CFF2, and bundling needs a download nobody approved.
- New camera features (stage 6). A screen-reader bridge (Gio has none).

**Anti-goals.**
- An animation that delays input: every transition is interruptible, and a
  click during one acts on the target state.
- Redraws while idle: once settled, nothing requests a frame. Only the
  spinner, the live-dot pulse and the sign-in background loop, and never
  while video plays.
- Lost features, shortcuts or settings.
- Text below WCAG AA in either appearance.
- A camera view whose video is smaller than stage 7's at the same window size.
- Colour as the only signal of a state.

**Approaches.**
1. *Re-skin stage 7*: new tokens, icons and fades on today's layout. Cheap,
   but the rail, bottom bar and three camera pickers stay, and it does not
   read as a mac app.
2. *Design system v2 + mac shell + motion engine on stage 7's structure*:
   - new palette and appearance;
   - an icon set, materials (glass, shadows) and springs;
   - the kit restyled on them;
   - shell and screens re-laid, reusing all non-visual state and every
     tested behaviour.

   **Picked:** it changes what the user sees and touches, and keeps the
   logic stage 7's 14 test packages pin down.
3. *Another toolkit with native widgets* (Fyne, a web view, per-OS
   AppKit/WinUI). Ruled out: the user requires a native Go app without a
   browser, and per-OS widgets triple the GUI code.

### Design language

**Appearance.** Settings → Appearance: *System* (default), *Light*, *Dark*.
System follows the OS:
- *Linux:* the XDG portal `org.freedesktop.appearance color-scheme`
  (1 = dark, 2 = light), through `busctl` or else `gdbus`; else dark.
- *macOS:* `defaults read -g AppleInterfaceStyle`.
- *Windows:* registry `AppsUseLightTheme`, read with `x/sys/windows/registry`
  (no console window).

The OS is re-read every 15 s in the background. The video area stays black
in both appearances.

**Accent.** *System* (default; the OS accent where it reports one: the
portal `accent-color`, macOS `AppleAccentColor`, Windows DWM `AccentColor`;
else Blue), or one of Blue `#0A84FF`, Purple `#BF5AF2`, Pink `#FF375F`,
Red `#FF453A`, Orange `#FF9F0A`, Yellow `#FFD60A`, Green `#32D74B`, Teal
`#2CC5B5` (stage 7's), Graphite `#8E8E93`. Each accent gives three derived
colours, computed and contrast-tested for both appearances:
- `accentFill`: buttons, selected rows. Its text is white, or black when
  white needs the fill darkened by more than 18 %. Text on the fill
  ≥ 4.5:1.
- `accentText`: links, icons, tinted labels; ≥ 4.5:1 on every surface.
- `focus`: `accentText` at 75 %, a 3 dp ring outside the control.

**Palettes.** Status colours keep an icon or word beside them.

| Token | Dark | Light | Use |
|---|---|---|---|
| `bg` | `#161618` | `#F2F2F5` | window |
| `sidebar` | `#232326` | `#E6E6EB` | sidebar glass (solid) |
| `surface` | `#1F1F22` | `#FFFFFF` | tiles, groups, cards |
| `elevated` | `#2A2A2D` | `#FFFFFF` | menus, dialogs, inspector, popovers |
| `control` | `#313135` | `#E4E4E9` | button/field/segment fill |
| `controlHover` | `#3A3A3F` | `#DADADF` | hover |
| `controlPressed` | `#45454A` | `#CFCFD5` | pressed |
| `separator` | `#323236` | `#DCDCE1` | hairlines |
| `controlEdge` | `#7C7C84` | `#8A8A92` | field/switch/checkbox edges (≥ 3:1) |
| `text` | `#F5F5F7` | `#1D1D1F` | primary text |
| `textSecondary` | `#A1A1A8` | `#636368` | secondary (≥ 4.5:1 on bg, sidebar, surface, elevated) |
| `textTertiary` | `#6C6C72` | `#A1A1A6` | disabled only |
| `live` | `#30D158` | `#1A7F37` | Live, online |
| `warn` | `#FFD60A` | `#946B00` | Connecting |
| `error` | `#FF7E76` | `#C00013` | errors (≥ 4.5:1 on control and hover fills too) |
| `offline` | `#98989D` | `#6E6E73` | Offline |
| `person` | `#FF9F0A` | `#A85A00` | person events |
| `motion` | `#64D2FF` | `#0071A4` | motion events |

On video (both appearances): glass tint `#1C1C1E` at 55 %, text white,
hairline white 14 %.

**Type.** Typeface list unchanged (Segoe UI, Helvetica Neue, Noto Sans,
Go). Mac-style scale:

| Style | Size/line, weight | Use |
|---|---|---|
| `largeTitle` | 26/32 bold | sign-in, empty states |
| `title` | 17/22 semibold | toolbar titles, dialog titles |
| `headline` | 15/20 semibold | section headers |
| `body` | 14/20 regular | text, rows |
| `callout` | 13/18 medium | buttons, segments, sidebar rows |
| `caption` | 12/16 regular | subtitles, metadata |
| `small` | 11/14 semibold | badges, sidebar section headers |

**Shape and metrics.** 4 dp grid. Radii:
- capsule (height/2) for buttons, segmented controls and toolbar groups;
- 10 for fields and inset rows;
- 12 for groups and tiles;
- 16 for floating panels (sidebar, inspector, popovers, dialogs). A panel
  inset 8 dp from the window edge has a 16 dp radius, concentric with its
  content's 8 dp.

Control heights: 28 small, 32 regular, 40 large (sign-in), all with a
≥ 32 dp hit area (small ones grow the hit area, not the look). Sidebar
rows 32. Toolbar 52. Content padding 20.

**Materials.**
- *Glass (app):* the panel colour at 92 % (100 % with Reduce transparency),
  a 1 dp top-lit hairline (white 8 % dark / black 6 % light), a soft
  shadow.
- *Glass (over video):* the live picture under the control, blurred:
  1. downscale the current frame to ~1/16;
  2. box-blur it twice;
  3. draw it with linear filtering, aligned to the video and clipped to the
     control;
  4. tint `#1C1C1E` 55 %.

  The blur is refreshed at most 4 times a second, and at no cost when the
  controls are hidden. With Reduce transparency it is a solid
  `#1C1C1E` 85 %.
- *Shadows:* a 9-slice of a pre-blurred rounded rectangle, cached per size.
  `shadowSm` (y 1, blur 3), `shadowMd` (y 4, blur 12) and `shadowLg`
  (y 12, blur 32); alpha 0.18 / 0.28 / 0.36 dark, 0.08 / 0.12 / 0.18
  light.

**Icons.** An own set of ~45 thin-line icons in the SF Symbols manner,
drawn in code as paths on a 24-unit grid: 1.6 units stroke, round ends,
filled variants for selected states. They replace every Material icon; no
download.

### Motion

**Engine.** Two primitives, both driven by the frame clock:
- *Springs* (SwiftUI-style response/damping), interruptible: a new target
  keeps the current velocity.
  - snappy: response 0.25 s, damping 1;
  - smooth: 0.4 s, 1;
  - bouncy: 0.35 s, 0.75.
- *Tweens* with ease-out-cubic for fades: 120 ms hover, 180 ms appear,
  120 ms disappear.

A value requests a frame only while it moves. Reduce motion makes every
transition instant (no slides, scales or fades). The spinner becomes a
still glyph, and the pulses and the sign-in background stop.

**Where motion is used.**
- *Hover:* hover fills fade (buttons, rows, tiles, segments, menu items).
  Press scales a control to 0.97 with snappy.
- *Selection:* selection indicators slide between items, spring-driven:
  sidebar highlight, segmented thumb, event-list selection. Switch knobs
  slide; checkbox ticks draw in.
- *Screens:* destinations fade in and rise 8 dp. Detail screens slide 24 dp
  from the right, and back slides from the left.
- *Panels:* the sidebar, inspector and sheets slide in and out. Menus and
  popovers fade and scale from 0.96 at their anchor. Dialogs scale from
  0.94 with bouncy over a fading scrim; their exit is a 120 ms fade. Toasts
  rise and fade.
- *Video controls:* fade and drift 6 dp when hiding.
- *Pictures:*
  - tile pictures cross-fade when a new snapshot arrives;
  - camera switches cross-fade from the last frame;
  - loading pictures shimmer;
  - grid cells move and resize with smooth when the layout changes or two
    cells swap.
- *Small details:*
  - the focus ring settles from 8 dp outside to 3 dp in 180 ms;
  - count badges pop;
  - the live dot pulses on tiles (not over playing video);
  - a wrong password shakes the sign-in card.

### Shell

- **Sidebar** (floating glass, inset 8 dp, radius 16, width 232, 200–320 by
  dragging its edge, remembered):
  - the app mark and name;
  - *Library:* **Live** and **Events** (with the unseen badge); stage 6 adds
    **Recordings**;
  - *Cameras:* every camera with a status dot and name. Click opens it,
    right-click gives a menu (Open, Open in grid, Snapshot, Info);
  - the footer: the account (initial avatar, email) with a menu (Preferences…,
    Keyboard shortcuts, Sign out).

  The selected row has a sliding highlight. With the window ≥ 1000 dp the
  sidebar is docked; below that it is hidden and slides over the content
  (scrim, `Esc` closes). `Ctrl+\` or the toolbar's sidebar button shows or
  hides it at any width (remembered).

  The camera view starts with the sidebar hidden, so its video is at least
  as large as stage 7's (1280 dp: 1280 wide vs 1200 beside the rail). Its
  own shown/hidden state is remembered separately.

  The camera view's list drawer and the bottom bar are removed: the
  sidebar's Cameras section replaces both. In fullscreen, the top capsule's
  Cameras button slides the sidebar in, and `[`/`]` show a HUD with the new
  camera's name.
- **Toolbar** (per screen, 52 dp):
  - leading: the sidebar button when the sidebar is hidden, Back on detail
    screens;
  - the title (17 semibold) and a subtitle (12);
  - trailing: glass capsule groups.

  Content scrolls under it with a fading edge.
- **Shortcuts:**
  - `Ctrl+,` opens Preferences;
  - `Ctrl+F` focuses the camera search;
  - `Ctrl+\` toggles the sidebar;
  - all stage 7 shortcuts stay (`Ctrl+3` opens Preferences).

### Screens

- **Live.**
  - *Toolbar:* "Live", "10 cameras · 9 online", a search field ("Search
    cameras"; it filters tiles and the sidebar list), a [Cameras | Grid]
    segmented control, in Grid a [1 | 4 | 9] layout control, and Refresh.
  - *Recent events:* a carousel with edge fades and glass arrow buttons on
    hover.
  - *Tiles:*
    - radius 12, the name and a status line ("● Live", "Offline · since
      00:49", or the picture age when over 1 min) on a glass pill over the
      picture;
    - hover lifts the tile (scale 1.015, `shadowMd`);
    - offline tiles show the last picture in greyscale;
    - right-click gives the camera menu.
- **Grid.** Cells have 6 dp gaps and radius 12. The name pill sits at the
  bottom-left and fades out 3 s after the pointer leaves, so the camera's
  own clock (top-left) stays visible. The 40 dp header strips are gone, so
  the video gets bigger. Status and the cell menu move into the pill and
  the right-click menu. Layout changes and swaps animate. A dragged cell
  lifts with `shadowLg`.
- **Camera view.** Video fills the content area, letterboxed.
  - *Top glass capsules:* left Back · name · status; right Cameras (in
    fullscreen) · Inspector.
  - *Bottom (QuickTime-style):* one centred glass capsule with
    [HD | SD] · volume (icon + slider) · Listen · Snapshot · Pan & tilt pad
    toggle · Fullscreen.
  - *Pan & tilt:* the pad is a round glass ring with four chevrons and a
    home dot, at the bottom-right.
  - *Inspector:* a floating glass panel (width 320, inset 8, radius 16)
    with a segmented [Controls | Pan & tilt | Events | Info] header and
    inset-grouped rows. Below 1100 dp it slides over the video; below
    600 dp it is a bottom sheet.
- **Events.** Mail-style.
  - *Toolbar:* "Events", the count, an [All | Person | Motion] segmented
    control and a camera pop-up button.
  - *List:* sticky date headers. Rows hold a 96×54 rounded thumbnail, the
    kind icon and word in its colour, the camera, and the time at the top
    right. The accent selection highlight slides between rows.
  - *Detail:* the rounded video with a floating glass transport (play/pause,
    scrubber with elapsed/total time), then the metadata (camera, time,
    kind) and "Open live view". Right-click on a row: Play, Open live view.
- **Preferences** (`Ctrl+,`, the account menu, `Ctrl+3`).
  - *Shape:* a centred floating panel (680 × up to 600, radius 16,
    `shadowLg`). A toolbar of icon+label tabs: General, Appearance, Video,
    Notifications, Account, About. Inset-grouped rows (label left, control
    right, hairlines between). Fills the window below 720 dp. `Esc` closes.
  - *Appearance tab:*
    - System/Light/Dark with small window previews;
    - accent swatches (System + 9);
    - Text size;
    - Reduce motion;
    - Reduce transparency.
- **Sign-in.** A slow ambient gradient (accent-tinted, 20 s loop; still with
  Reduce motion). A glass card with a 64 dp app icon, "Welcome to Tapo
  Viewer", large fields (40 dp, accent focus glow) and a full-width capsule
  button. A wrong password shakes the card (3 cycles, 300 ms).
- **Overlays.**
  - *Menus:* glass, radius 12, 28 dp rows with a 4 dp-inset accent
    highlight, shortcuts right-aligned, separators.
  - *Dialogs:* macOS alert layout: app icon, bold title, text, capsule
    buttons, default button accent.
  - *Toasts:* a bottom-centre HUD capsule with an icon.
  - *Tooltips:* a small rounded bubble kept inside the window.
  - *Spinner:* the mac activity indicator (12 fading spokes).
  - *Loading:* a shimmer.

### Accessibility *(rev 6 additions)*

Contrast AA is tested for every text/surface pair, every accent, and both
appearances. The focus ring stays visible on every control. Reduce
transparency (solid surfaces, no video blur) joins Reduce motion and Text
size. Right-click menus repeat actions that are also reachable by keyboard
(the context-menu key and `Shift+F10` open them on the focused item).

### Testing *(rev 6)*

- *Unit tests:*
  - palettes and accents (contrast);
  - the OS appearance parsers (sample outputs per OS);
  - springs and tweens (convergence, interruption, Reduce motion, no frame
    requested once settled);
  - shadow and blur generators;
  - every icon drawing inside its box.
- *Behaviour tests:* through the real input router, as in stage 7. The test
  UI turns Reduce motion on, so layout is final in one frame; motion tests
  turn it off and drive the clock.
- *Screens:* the layout matrix runs in both appearances.
- *Screenshots and live check:* every screen in light and dark, at
  400/800/1280/1920. Then a live read-only check against the account.

### Left to the builder

Exact icon geometry; per-component spring choice within the presets; glass
hairline alphas within ±4 %; anything this section leaves open, ledgered as
a ruling.

## Stage 7c: polish round *(rev 7)*

**Intent.** The user asked for "another round of improvements of ui" after
stage 7b, without new questions (as for stages 7 and 7b). Stage 7b gave the
app its mac-style look; this round makes it *feel* finished: no visible
defects, every state honest, motion on the places 7b left static, and the
quick paths a camera-viewer user reaches for daily. Success: a fresh
reviewer looking at every screen in both appearances finds no clipping,
misalignment or wrong state, and the common jobs (find a camera, look
closer, review events one after another, take a snapshot and find it) take
fewer steps than in 7b.

**Audit of stage 7b** (the builder's screenshots plus a fresh-eyes review
of every screen and the code):
- *Defects you can see:*
  - The Events count badge is a 32 dp red disc with the digit in its corner
    (`countPill` inherits the row's minimum height).
  - Preferences › Appearance: the ring around the selected look is cut off
    left and right (the clickable clips its content).
  - Disabled switches lose their track: behind any dialog, LED and Motion
    show a floating knob.
  - About: the icon is centred but name and version are left-aligned, and
    the hero card touches the tab separator.
  - Text size chips are invisible in dark (chip fill = group fill), and the
    selected one is accent-filled, unlike every other choice.
  - The shortcuts sheet cuts its last row with no scrollbar or fade.
  - Live tiles have a 34 dp right margin against 24 dp left (the stock
    scrollbar takes width), so the right edge jumps between Cameras and Grid.
  - Camera-view capsules straddle the letterbox edge: half blurred video,
    half black.
  - Recent cards: picture radius 8, hover outline and focus ring 12; the
    white hover outline is invisible in light.
  - The Info tab isn't inset-grouped like Controls, and labels aren't
    baseline-aligned with values.
  - "30 events+" (should be "30+ events"); Save position uses a checkmark.
- *States that lie:*
  - An offline camera's grid cell and camera view spin "Connecting…" forever.
  - The failed state mixes a red "Not playing" dot with a yellow triangle.
  - In light appearance, chips and dots drawn on dark video glass use
    light-palette colours (dark on dark).
  - The toast "Snapshot saved to /full/path…" covers HD/SD and Snapshot for
    4 s.
- *Static places:*
  - Opening a camera cuts to black with a spinner; grid cells start black.
  - Docking or hiding the sidebar on a wide window jumps.
  - Camera rows in the sidebar don't slide their selection (Library rows do).
  - The floating inspector and Preferences vanish in one frame; Preferences
    tabs swap instantly inside a fixed 600 dp panel that is half empty on
    About and General.
  - Stock scrollbars are always visible and take width.
  - Recent cards have no hover lift; the strip's arrows jump a page.
  - Refresh shows a toast instead of motion on its own button.
  - The event transport never hides.
  - The grid drag leaves the source slot empty.
  - The sign-in card jumps 16 dp when the error appears.
- *Missing quick paths:*
  - No way to jump to a camera from anywhere.
  - No closer look at a live picture.
  - Events can't be stepped through from the player.
  - A finished clip just stops.
  - New events aren't marked.
  - A filtered empty list has no way out.
  - A failed feed can only wait.
  - Snapshot gives no way to the file.
- *Stage 7b deferred minors* (all taken up here):
  - inspector and Preferences have no exit motion;
  - badges don't pop;
  - dead code;
  - checkbox tick timing;
  - grid springs animate on resize;
  - dark frames before the first appearance read on light systems;
  - detection on `context.Background()`;
  - `grayOf` per-pixel `At` on the UI goroutine;
  - the Events kind control sits under the toolbar;
  - the menu scale follows the fade;
  - the context-menu origin uses the end-of-frame pointer;
  - the BSD file name;
  - weak tests;
  - two screenshot tests that no longer show what they're named for.

**Goals.**
- Every defect and lying state above fixed, with a test for each.
- Exit and layout motion where 7b had none: inspector, Preferences,
  sidebar dock, camera open, grid drag, recent strip, scrollbars.
- New quick paths:
  - a quick switcher (`Ctrl+K`);
  - digital zoom on the live picture;
  - stepping through events from the player, with "Replay / Next event"
    at the end of a clip and fullscreen clips;
  - unseen-event dots;
  - "Try now" on failed feeds;
  - a snapshot card with "Show in folder";
  - click-to-copy in Info.
- The window looks inactive when it is (mac selection behaviour).

**Non-goals.** Everything in 7b's non-goals still holds (native frame, one
window, no real blur behind non-video surfaces, no bundled font, no new
camera features: those are stage 6). No playback speed control (needs FFmpeg
filter changes). No zoom in grid cells or clips (camera view only).

**Anti-goals.** 7b's anti-goals hold. In particular:
- No new idle redraws: scrollbar fade, snapshot card, transport hide, zoom
  locator and badge pop each settle, and then no frame is pending.
- A closing (exiting) panel never takes input; input acts on the target
  state at once.
- Zoom never changes what Snapshot saves (always the full frame).

**Approaches.**
1. *Fix list only*: the defects and lying states, no new motion or quick
   paths. Cheap, but leaves the static places and missing paths the user
   meets every day.
2. *Polish round on 7b's systems*:
   - the defects and states;
   - motion through the existing springs and fades;
   - quick paths built from the existing kit (menus, fields, video glass,
     toasts).

   No new module, no new package. **Picked:** everything the audit found,
   on machinery that is already tested.
3. *A new interaction layer* (animation timeline, command framework). Ruled
   out: 7b's spring/fade engine already covers every motion here.

### Fixes (exact)

- **Count badge:**
  - `countPill` resets `Min` and centres vertically in its row.
  - It is a capsule at least 18 dp high, 6 dp horizontal padding,
    `tsSmall` semibold.
  - When the count rises, it pops: scale springs (bouncy) from 1.25 to 1.
- **Appearance ring:** drawn deferred (as `focusRing`), 2 dp `colAccent`,
  3 dp outside the preview, so nothing clips it.
- **Disabled switch:** drawn in its normal colours at 40 % opacity (track
  included), like disabled segmented controls.
- **Text size:** a `Segmented` (90 % … 150 %), as every other choice.
- **About:**
  - the name and version are centred under the icon;
  - a section with no title gets a `gap4` top inset.
- **Lists:** see Overlay scrollbars. Live tiles get equal left and right
  margins, and the grid and the tiles share the same right edge.
- **Camera-view capsules:**
  - If the letterbox bar is at least capsule height + 2 × 12 dp, the
    top/bottom capsules sit in the bar, 12 dp from the window edge.
  - Otherwise they sit inside the picture, 12 dp from its edge.
- **Recent cards:**
  - the hover outline and focus ring use the picture's radius (8);
  - the hover outline is `colControlEdge` (visible in both appearances).
- **Info:**
  - inset-grouped (`panelGroupFill` + `formRow`), label and value on one
    baseline;
  - MAC, IP and Device ID values are buttons that copy the value to the
    clipboard, with the toast "Copied".
- **Copy and icon:** "30+ events"; Save position uses the plus icon.
- **Sign-in:**
  - the error line sits under the password field;
  - its height is reserved, so the card doesn't move when it appears.
- **Screenshot tests:** `tooltip.png` hovers the real Fullscreen button, and
  `events-empty.png` shows the Events screen's empty state.

### Honest states on video

- **Colours on video glass:** everything drawn on video glass or
  `videoTint` (status dots, chip icons on recent cards and tiles, overlay
  glyphs) uses `darkPalette` colours in both appearances.
- **Offline:** when a feed's `Availability()` is `Offline` and it isn't
  playing, the camera view and its grid cell show:
  - the last thumbnail in greyscale, or black;
  - the wifi-slash glyph and "Offline";
  - "since <when>" when known.

  The camera-view chip says "Offline" with the same glyph and
  `darkPalette.Offline`.
- **Failed:** the chip and the overlay agree: "Not playing" with
  `icWarning` in `darkPalette.Warn` on both.
- **Try now:**
  - Failed and offline overlays (camera view; grid cells ≥ 200 dp wide)
    show a small video-glass "Try now" button under the retry line.
  - It calls `RetryNow()` on feeds that implement it (`video.Feed` does:
    it cancels the wait and starts a session at once).
  - It is hidden for feeds that don't.
- **No picture:** while the camera view has no picture, Snapshot and HD/SD
  are disabled (dimmed; tooltips still show).

### Motion (exact)

- **Overlay scrollbars** (every scrolling list, including the shortcuts
  sheet):
  - Shape: a capsule thumb 6 dp thick, 3 dp from the edge, drawn over the
    content (takes no width). It widens to 10 dp while the pointer is over
    its 14 dp track.
  - Colour: `colText` at 35 % (55 % hovered or dragging).
  - Showing: it appears (120 ms fade) on scroll, on hover over the track,
    and while dragging. It fades out (300 ms) 1 s after the last of those.
  - Size and drag: minimum thumb 32 dp. Hidden when the content fits.
    Draggable, and a click on the track pages.
  - Lists cut off by their container show a 16 dp bottom fade to the
    surface colour while more content is below.
- **Inspector exit:** the floating inspector slides 24 dp right and fades
  out (180 ms) on close.
- **Preferences:**
  - Exit: it fades and scales to 0.96 (180 ms) on close.
  - Tabs: content cross-fades (120 ms) on a tab change.
  - Height: the panel height springs (smooth) to its content, clamped to
    [320 dp, min(600 dp, window − 48 dp)].
- **Closing panels:** a closing panel is drawn inert. Reopening it during
  its exit reverses from where it is.
- **Sidebar:**
  - Docking or hiding it on a wide window springs (smooth) both its
    offset and the content origin.
  - One selection capsule slides between all sidebar rows (Library and
    cameras).
- **Inactive window:** while the window isn't focused (`Config.Focused`),
  selected sidebar rows and the selected event row use a neutral fill
  (`SelInactive`: dark #3A3A3C, light #DCDCE0) with `colText`. They return
  to the accent on focus.
- **Camera open:**
  - Opening a camera from a Live tile or a grid cell springs (smooth) the
    camera's poster from the tile's rectangle to the picture rectangle, in
    place of the push transition.
  - The poster is the tile picture or SD thumbnail: dimmed 30 %, with the
    activity indicator, until the first frame, which cross-fades in (250 ms).
  - Opening without a tile (sidebar, keyboard, switcher) shows the poster
    in place.
  - Reduce motion: no zoom; the poster still shows.
- **Grid posters:** cells that are starting or connecting show their
  camera's thumbnail, dimmed, instead of black.
- **`[` / `]` switch:** the new camera's thumbnail is the poster (the old
  camera's dimmed frame only when there is none).
- **Grid:**
  - Drag: while dragging, the source slot shows a placeholder (a `colControl`
    rounded rect with a 1 dp `colControlEdge` edge). The hovered target
    springs into the source slot (swap preview) and springs back when the
    pointer leaves it.
  - Springs: cell springs snap on window or sidebar resize; only layout
    changes and swaps animate.
  - Double-click on a cell opens that camera.
  - The layout picker shows 1×1, 2×2 and 3×3 glyphs, with tooltips
    "1 camera", "4 cameras" and "9 cameras".
- **Recent strip:**
  - Cards lift 2 dp with `shadowMd` on hover and scale to 0.98 on press.
  - The arrows show only while the strip is hovered or focused (120 ms
    fade).
  - An arrow click scrolls one page with a smooth spring.
- **Refresh:** the toolbar glyph spins while a refresh runs (looping at
  66 ms pacing). There is no "Refreshing cameras…" toast; errors still
  toast.
- **Event transport:**
  - It auto-hides 3 s after the last pointer move while playing, as the
    live controls do.
  - The seek thumb grows from 12 to 16 dp on hover, and a time bubble
    follows the pointer above the bar.
- **Events list:** rows added by a refresh grow in from 0 height and fade
  in (smooth).
- **Menus:** the scale follows a spring (snappy), not the fade.
- **Snapshot:**
  - A 120 ms white flash over the picture (none with Reduce motion).
  - Then a snapshot card slides in from the right at the bottom-right of
    the video area: a 96 dp-wide thumbnail, "Snapshot saved", the file
    name, and "Show in folder" when `Deps.OpenFolder` is set.
  - It dismisses after 5 s; hover holds it.
  - Opening the folder: `Deps.OpenFolder(path)` shows the file in the
    system file manager (`xdg-open <dir>` on Linux, `open -R <path>` on
    macOS, `explorer /select,<path>` on Windows), run in the background.
- **Toasts** on the camera view and event player sit above the bottom
  capsule, and show file names, not full paths.

### Quick paths

- **Quick switcher** (`Ctrl+K`, `⌘K` on macOS; works on every signed-in
  screen, fullscreen included):
  - Layout: a popover 560 dp wide (window − 32 dp below that), 15 % from
    the top, on a light scrim. It holds a large search field, then up to 8
    results.
  - Results: cameras first (status dot, name, "Offline" in secondary text),
    then "Go to" items (Live, Grid, Events, Preferences).
  - Matching: case-insensitive. Prefix matches rank first, then substring,
    then subsequence. An empty query lists all cameras in sidebar order,
    then the Go-to items.
  - Keys: ↑/↓ move the selection; Enter opens; Alt+Enter shows a camera in
    the grid; Esc or a click outside closes.
  - Opens with a fade and a scale from 0.96. No matches shows "No results".
  - Shortcut list and README updated.
- **Digital zoom** (camera view only):
  - Zooming: the scroll wheel over the picture zooms toward the pointer,
    1×–4× in ×1.25 steps, with a snappy spring; `+` and `-` zoom on the
    centre; `0` resets.
  - Panning: dragging pans while zoomed (grab cursor); a drag never toggles
    the controls.
  - Locator: a 96 dp-wide inset at the bottom-left, above the bottom
    capsule, shows the visible part. The HUD shows the level ("2.0×"). Both
    fade out 1.5 s after the last change.
  - Reset: switching camera or quality resets the zoom. Snapshot always
    saves the full frame.
- **Event review:**
  - The event detail toolbar has ↑ (newer) and ↓ (older) chevron buttons,
    disabled at the ends of the filtered list.
  - ↑/↓ and K/J work on Events and the event detail without a focused row,
    unless typing or a modal is open.
  - When a clip ends, the player shows a video-glass overlay with "Replay"
    and "Next event" ("Next event" opens the older event; hidden at the
    end).
  - `F` and a double-click on the clip toggle fullscreen: window
    fullscreen showing only the player and its transport. Esc leaves it.
- **Unseen events:**
  - Rows newer than the previous Events visit (`Settings.EventsSeenAt`,
    saved when you leave Events) show a 6 dp accent dot before the kind
    icon.
  - Selecting a row clears its dot.
  - The first run marks none.
- **Filtered empty states:**
  - "No person events" / "No motion events" / "No events from <camera>"
    (combined when both filters apply).
  - A "Show all" button resets both filters.
- **Inspector Events tab:** a "Show all in Events" button opens Events
  filtered to this camera.
- **Events toolbar:** at ≥ 800 dp content width, the All/Person/Motion
  control sits in the toolbar, before the camera filter. Below that, it
  stays under the toolbar.

### Housekeeping (from 7b's deferred minors)

- **Dead code removed:** `u.tabs`/`Tabs`, `Status.Pulse`, and the
  placeholder lines.
- **Checkbox:** tick timing uses the real stroke length, and the checkbox
  no longer resets its Focus fade.
- **Appearance detection:**
  - The file is renamed to `detect_portal.go`, with build tags
    linux || freebsd || openbsd || netbsd || dragonfly.
  - Detection runs on a context cancelled when the UI stops.
- **Startup scheme:** the last detected scheme is saved
  (`Settings.LastScheme`) and used for the first frame until detection
  answers.
- **Greyscale pictures:** made in the background, with a fast path for
  `*image.RGBA` and `*image.YCbCr`. The UI shows colour until the grey copy
  is ready.
- **Context-menu origin:** the press event's position, not the end-of-frame
  pointer.
- **Weak tests strengthened:**
  - the long-name sidebar test can fail;
  - no tautology in the bottom-bar test;
  - the large-text matrix covers every toolbar;
  - the layout matrix includes the camera view.
- **Stale comments fixed.**

### Testing *(rev 7)*

Headless pixel and router tests, as in 7b:
- one failing test per defect, state and behaviour above;
- motion tests drive the clock with Reduce motion off;
- the idle check covers every new animation;
- screenshots in both appearances at 400/800/1280/1920 for every changed
  screen (new: `7c-switcher`, `7c-zoom`, `7c-snapshot-card`,
  `7c-offline-camera`, `7c-clip-end`, `7c-events-unseen`).

Live check: read-only, saved session, Padest. It covers:
- zoom on the HD picture;
- the snapshot card;
- the switcher;
- stepping through real events with a clip end.

### Left to the builder

Spring choice within the presets; the exact glyph geometry of the grid-layout
icons; sub-dp positions; anything this section leaves open, ledgered as a
ruling.

## Stage 8: release *(rev 8)*

**Intent.** The user asked to "clean the code, merge to main, make ready for
publishing to GitHub, we need to create tag and only after creating tag we
need to start job and publish artifact". Decisions (asked): **MIT** licence,
a **public** repository **github.com/armen181/Tapo**, first tag **v0.1.0**.
Success: from a clean checkout of `main`, pushing a `vX.Y.Z` tag — and only a
tag — runs one GitHub Actions workflow that tests the code, builds every
artifact, and publishes a GitHub Release with them; nothing runs on ordinary
pushes.

**Goals.**
- Module path `github.com/armen181/Tapo`, so `go install
  github.com/armen181/Tapo/cmd/tapo-go@latest` works.
- Builds stamped with their version (`-X main.buildVersion=<tag>`): the
  desktop app's About and a new `tapo-go version` show it.
- One release workflow, triggered only by tags `v*.*.*`:
  1. **test** (Linux): vet + the race test suite (FFmpeg and Gio's system
     libraries installed; GPU-less tests skip themselves as today);
  2. **build** (after test): CLI for linux/windows/darwin × amd64/arm64;
     desktop app for Linux amd64 + arm64 (native runners, cgo), Windows
     amd64 + arm64 (no cgo), macOS arm64 + amd64 (macOS runner, cgo);
  3. **release** (after build): `SHA256SUMS`, then a GitHub Release named
     after the tag with generated notes and every artifact.
  The build steps are Makefile targets (`make release VERSION=…`), so the
  same commands run locally.
- `LICENSE` (MIT), `CHANGELOG.md` (v0.1.0), README install section pointing
  at the Releases page and a "Releasing" section.
- `git tag -a v0.1.0` on `main` after the merge (local; pushing it publishes).

**Non-goals.** Installers, app icon, code signing and notarisation (stage
6c). CI on pull requests or branch pushes (the user wants jobs only after a
tag). Creating the GitHub repository or pushing anything: the user does
that (pushing `main` is blocked for the assistant by policy; the first push
and the tag push publish to the world).

**Anti-goals.** A release built from untested code; artifacts without
checksums; a workflow that publishes on a branch push; secrets or personal
data in the repository (checked: tests use `me@example.com`; the only key is
the Tapo app's public signing key, which other open-source Tapo projects
also publish).

**Build machines.** The desktop app needs cgo on Linux (Gio's system
libraries: `libwayland-dev libx11-dev libx11-xcb-dev libxkbcommon-x11-dev
libgles2-mesa-dev libegl1-mesa-dev libffi-dev libxcursor-dev`) and on macOS
(Xcode); the audio library loads ALSA/PulseAudio at run time (no headers).
Windows builds without cgo. Tests need FFmpeg. Artifacts: Linux and macOS
`.tar.gz`, Windows `.zip`, each holding one binary, named
`<tapo-go|tapo-viewer>-<version>-<os>-<arch>`.

**Approaches.**
1. *Makefile + one tag-triggered workflow using `gh release`* (preinstalled
   on runners, no third-party release action). **Picked:** the commands are
   testable locally, few moving parts, no extra dependencies.
2. GoReleaser: one config builds and releases, but it is a new tool, and
   the desktop app's per-OS cgo builds need its split/merge mode.
3. Third-party release actions (softprops/action-gh-release): another
   dependency to trust with a write token, for what `gh` already does.

## Security & platform

- Server listens on `127.0.0.1:8080` by default. `--listen 0.0.0.0:8080` is
  opt-in, prints a warning, and requires an access key shown in the console
  (the UI has no user accounts).
- Credentials in the OS keychain. If no keychain is available, ask for the
  password on every run; never write it to a plain file.
- Paths via `os.UserConfigDir` / `os.UserCacheDir`; snapshots to `<Pictures>/Tapo/`. *(rev 1)*
- `play` looks for `mpv`/`mpv.exe` (then `vlc`) on PATH.
- `make dist` (or `scripts/build.sh`) builds all 6 targets.

## Stages

1. **Core + CLI**: tapo client, store, relay session, TS filter, hub (TS only),
   `login/logout/list/play/serve/capture`. Verified against live cameras.
2. **Native GUI with live video** *(rev 1)*: account, FFmpeg decoder, feeds,
   sign-in, cameras, camera view, 2x2 grid, responsive layouts, snapshot.
3. **A more user-oriented app** *(rev 2)*: camera cards with status and fresh
   pictures, camera sidebar, overlay controls, immersive fullscreen, info
   panel, HD/SD quality, grid layouts 1/4/9 with drag to swap.
4. **Camera controls and listening** *(rev 3)*: IoT control path; Controls
   tab (LED, privacy, motion detection, night vision, restart), Wi-Fi and SD
   in Info, pan/tilt with saved positions, Listen.
5. **Events and alerts** *(rev 3)*: Events tab with snapshots and cloud
   clips, desktop alerts. (SD-card playback deferred: no card.)
6. **Camera settings, clips, talk and easy install** *(rev 4, queued)*: the
   user chose all four parts. 6a: motion zones, siren/alarm light,
   recording schedule, the camera's notification settings, save a clip as
   MP4, cloud recordings by day. 6b: talk through the camera (microphone
   recorded through FFmpeg — the user's choice; no new library). 6c: app
   icon, start with the computer, tray icon, installers (Windows with an
   official FFmpeg build included — download approved by the user; Linux
   AppImage and .deb; a macOS build script).
7. **A complete GUI redesign** *(rev 4, queued)*: modern, responsive, easy to
   use, functional and accessible, from a deep investigation (camera apps,
   design guidance, WCAG 2.2) and an audit of today's GUI; one shared design
   system, then every screen. The user opted out of design questions ("I
   will ask fixes if needed").
7b. **Mac-style look and motion** *(rev 6)*: the user asked to continue the
   redesign: deep investigation, every small detail, modern, animated, "kind
   of mac application style". Light/Dark/System appearance and accents, own
   line icons, glass sidebar and toolbars, blurred glass over video, a
   spring motion system, right-click menus, search, a Preferences panel.
   Built on stage 7's branch before stage 6 (the executor's call).
7c. **Polish round** *(rev 7)*: the user asked for another round of UI
   improvements. Every visible defect and lying state from an audit of 7b,
   exit and layout motion, overlay scrollbars, a quick switcher, digital
   zoom, event stepping, unseen-event dots, a snapshot card, and 7b's
   deferred minors. Built on 7b's branch, still before stage 6.
8. **Release** *(rev 4; designed in rev 8)*: production readiness, publishing on GitHub,
   CI builds and tests, versioning and tags, release artifacts.

Order *(rev 4)*: 7 before 6 (stage 6's new screens are built once, on the
new design — the executor's call; the user may reverse it), then 6, then 8.

## Testing

- Offline unit tests: signing (independent HMAC check), request building,
  multipart parser (synthetic streams, both boundaries, empty content-type,
  split at every byte), TS filter (synthetic PAT/PMT/0x90), hub lifecycle
  (fake relay); *(rev 1)* y4m reader, FFmpeg decoder and feeds against an
  ffmpeg-made sample, GUI logic (navigation, responsive rules, persistence).
- *(rev 1)* Screenshot tests render every GUI screen off-screen (Gio
  `gpu/headless`) at compact, medium and wide sizes with fake data; the images
  are looked at, not just generated. The user checks the real window live.
- `tapo-go capture <camera>` records a raw relay response to a file. Captures
  become regression fixtures for the parser.
- Live tests run only when `TAPO_USER`/`TAPO_PASS` are set (skipped otherwise).
  The user supplies these; the program never reads the old app's keychain entries.

## Left to the builder

Package internals, exact pacing constants, pixel-level UI details, CLI flag names.

## To verify live (stage 1)

Relay certificate chain with verification on; CRLF vs LF head; one vs two
negotiation calls; whether heartbeat/stream_sequence are still required.
