# tapo-go — design

Date: 2026-12-25 · Status: approved (user: "start implementing all … one by one",
plus "it needs to work on Windows and macOS too").

Source of truth for protocol behaviour: the Flutter app in `~/tapo_cam_viewer`
(`lib/src/api/*`, `lib/src/players/relay_stream_proxy.dart`,
`lib/src/crypto/tapo_crypto.dart`). This doc records what to carry over, what
to fix, and how the Go app is shaped.

## Intent

Rewrite the Flutter Tapo Cam Viewer in Go as **one program** that runs on
**Linux, Windows and macOS**, with the UI in the browser. The user wants every
feature of the current app and the roadmap, built stage by stage.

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

- A native desktop window (needs cgo + libmpv; breaks cross-compiling).
- Direct LAN access to cameras (KLAP / RTSP). The old app has this code but
  never uses it. Revisit after stage 5 if wanted.
- Two-way talk (needs the WebRTC data channel, not reverse-engineered yet).

## Anti-goals (failure even if it "works")

- Re-encoding video. The camera's H.264 is only repackaged.
- Certificate checks turned off anywhere, or the login token sent over plain HTTP.
- A relay stream that keeps running when nobody is watching.
- Anything that only builds on Linux (cgo, `ip neigh`, `/tmp` paths, `xdg-open` only).

## Constraints

- Go 1.27, `CGO_ENABLED=0`; cross-compile linux/windows/darwin × amd64/arm64.
- Dependencies kept small: `github.com/bluenviron/mediacommon/v2`
  (MPEG-TS demux, H.264 helpers, fMP4 muxing), `github.com/zalando/go-keyring`
  (Secret Service / macOS Keychain / Windows Credential Manager). Standard
  library for everything else (HTTP, TLS, crypto, embed).
- Browser video via Media Source Extensions, fMP4/H.264: Chrome, Edge, Firefox,
  Safari (macOS).
- The TP-Link CA bundle (`tapo_merged_ca.pem`, 10 certs incl. "TP-Link Cloud
  Root CA") and the web UI are embedded with `go:embed`.

## Approaches considered

| Approach | Trade-off | Verdict |
|---|---|---|
| **A. Go server + browser UI** (picked) | One static binary per OS, no cgo, browser does hardware H.264 decode; UI in a browser tab, not a native window | **Picked**: only option that cross-compiles cleanly and plays 4 streams cheaply |
| B. Native GUI (Fyne/Gio/GTK) + libmpv via cgo | Native window like today; cgo per OS, mpv must be installed/bundled per OS, no cross-compiling | Rejected (conflicts with Windows/macOS requirement) |
| C. CLI + mpv windows only | Smallest; no PTZ/LED buttons, one window per camera, mpv required | Kept as the stage-1 `play` command, not the main UI |

## Architecture

```
cmd/tapo-go/          CLI: login | logout | list | play | serve | capture
internal/tapo/        cloud client: signing, login, device list, passthrough,
                      typed camera API (PTZ, LED, quality, settings …)
internal/relay/       relay negotiation (cipc-api) + one relay pull session over
                      raw TLS: request writer, multipart parser, control
                      messages (get_preview, heartbeat, stream_sequence, stop)
internal/media/       TS packet filter (PAT/PMT + video PID), H.264 access-unit
                      extraction, raw-H.264 path, fMP4 muxer (init + fragments)
internal/hub/         one hub per camera: starts the relay on first viewer,
                      re-negotiates every relay rotation, stops after the last
                      viewer leaves (grace period); fans out to viewers
internal/store/       keychain (password, session, terminal UUID); config dir
internal/server/      HTTP API + embedded web UI
web/                  HTML/CSS/JS, no build step; MSE player
```

Data path:

```
Tapo relay ──TLS──▶ relay.Session ──multipart──▶ media filter ──TS──▶ hub
   hub ──▶ /cam/{id}.ts            (filtered MPEG-TS, mpv/VLC)
   hub ──▶ /api/cameras/{id}/live.mp4  (fMP4 over chunked HTTP → MSE)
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

## Video to the browser

- Hub turns filtered TS into H.264 access units with timestamps, builds an
  fMP4 init segment (avc1 from SPS/PPS) and one fragment per frame.
- `GET /api/cameras/{id}/live.mp4` streams init + fragments as a chunked
  response. Browser JS reads it with `fetch` streaming and appends to a MSE
  `SourceBuffer`. It jumps to the live edge when more than ~1.5 s behind.
- New viewers start at the latest keyframe (the hub keeps the current GOP).
- `GET /cam/{id}.ts`: filtered MPEG-TS for mpv/VLC, starting at the latest IDR.
- Snapshot: done in the browser (draw the `<video>` frame to a canvas and
  download a PNG). No server-side decoding.

## Stream lifecycle

One hub per camera, reference-counted by viewers (browser tabs, TS clients,
CLI). First viewer starts negotiation; the last one leaving starts a 10 s grace
timer, then stop-preview + close. Grid cells start staggered (~1.5 s apart)
to avoid relay concurrency refusals.

## UI (stage 2–3)

Pages: sign-in → cameras (cards: name, model, online status from the device
list `status`) → single view (video, toolbar: snapshot, LED, pan/tilt pad,
quality, "open in mpv" URL) and 2x2 grid (per-cell camera picker, open full
view). Dark theme like the Flutter app (#0F1115 surfaces, teal #00B8A9 accent).
Keyboard: arrows = pan/tilt, F = fullscreen, Esc = back.

## Security & platform

- Server listens on `127.0.0.1:8080` by default. `--listen 0.0.0.0:8080` is
  opt-in, prints a warning, and requires an access key shown in the console
  (the UI has no user accounts).
- Credentials in the OS keychain. If no keychain is available, ask for the
  password on every run; never write it to a plain file.
- Paths via `os.UserConfigDir` / `os.UserCacheDir`; snapshots via browser download.
- Open browser: `xdg-open` (Linux), `open` (macOS), `rundll32 url.dll,FileProtocolHandler` (Windows).
- `play` looks for `mpv`/`mpv.exe` (then `vlc`) on PATH.
- `make dist` (or `scripts/build.sh`) builds all 6 targets.

## Stages

1. **Core + CLI**: tapo client, store, relay session, TS filter, hub (TS only),
   `login/logout/list/play/serve/capture`. Verified against live cameras.
2. **Web UI + browser live video**: server, fMP4 muxer, MSE player, cameras
   page, single view, 2x2 grid.
3. **Camera controls**: pan/tilt (`motorMove`, fallback `startMovingDevice`),
   LED, quality (`getVideoQualities`/`setResolution`), reboot, info, snapshot.
4. **Camera settings page**: detection, night vision, privacy zones, SD card,
   record plan (method names in the old `IMPLEMENTATION_PLAN.md` §4).
5. **Events & cloud clips**: activities list, clip list, encrypted HLS play +
   download (old `IMPLEMENTATION_PLAN.md` §5).

## Testing

- Offline unit tests: signing (independent HMAC check), request building,
  multipart parser (synthetic streams, both boundaries, empty content-type,
  split at every byte), TS filter (synthetic PAT/PMT/0x90), fMP4 muxer
  (box structure; `ffprobe` check when available), hub lifecycle (fake relay).
- `tapo-go capture <camera>` records a raw relay response to a file. Captures
  become regression fixtures for the parser.
- Live tests run only when `TAPO_USER`/`TAPO_PASS` are set (skipped otherwise).
  The user supplies these; the program never reads the old app's keychain entries.

## Left to the builder

Package internals, exact fragment duration, UI layout details, CLI flag names.

## To verify live (stage 1)

Relay certificate chain with verification on; CRLF vs LF head; one vs two
negotiation calls; whether heartbeat/stream_sequence are still required.
