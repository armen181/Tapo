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
4. **Camera controls and audio** *(rev 2)*: decompile the Tapo app to find
   the control path and audio format; then pan/tilt, LED, night vision,
   privacy, motion detection, Wi-Fi signal, restart, listening.
5. **Events and recordings** *(rev 2)*: motion events, cloud recordings,
   SD card playback, desktop alerts (old `IMPLEMENTATION_PLAN.md` §4–5).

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
