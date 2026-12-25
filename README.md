# tapo-go

Watch your TP-Link **Tapo** cameras on **Linux, Windows and macOS**, no Tapo
app needed:

- **Tapo Viewer** (`tapo-viewer`): a native desktop app. Sign in, see your
  cameras, watch one full size or four at once in a 2x2 grid. Dark, modern,
  adapts to any window size.
- **`tapo-go`**: the command-line tool (list cameras, play one in mpv/VLC,
  serve streams to other players).

A Go rewrite of the Flutter "Tapo Cam Viewer".

## Desktop app

Download `tapo-viewer` for your system (`dist/`, or build it, below) and run
it. It needs **FFmpeg** to decode the video:

- Linux: your package manager (`apt install ffmpeg`, `pacman -S ffmpeg`, `dnf install ffmpeg`)
- macOS: `brew install ffmpeg`
- Windows: `winget install ffmpeg`, or put `ffmpeg.exe` next to `tapo-viewer.exe`

If FFmpeg is missing the app says so and how to install it, with a Try again
button.

- **Cameras**: every camera with its latest picture, a **Live** or **Offline**
  badge and "Updated N min ago". While this screen is open the app refreshes
  pictures older than 10 minutes in the background, one camera at a time, and
  re-reads the camera list every 5 minutes. Click a camera to watch it.
- **Camera view**: live video with the camera list beside it (on a narrow
  window, the list button in the bar opens it). Click another camera to
  switch. The controls over the video hide after 3 seconds without mouse
  movement:
  - **HD / SD**: switches quality; each camera remembers its choice (HD by
    default).
  - **Snapshot**: saves the live picture as a PNG in your Pictures folder
    under `Tapo` (on Linux, the XDG Pictures folder); never overwrites.
  - **Info**: model, firmware, MAC, device id, Wi-Fi (network and signal),
    SD card, and the stream's size, frame rate and quality.
  - **Controls** (next to Info): Status LED, Privacy mode, Motion detection
    with Low/Medium/High, Night vision Auto/On/Off, and Restart (asks first).
    A switch changes at once and turns back if the camera refuses.
  - **Pan/tilt** (cameras with a motor, e.g. C216): arrows over the video
    (press for a step, hold to keep turning) and the saved positions; "+ Save"
    stores the current one.
  - **Listen** (speaker icon): plays the camera's sound, with a volume slider;
    it stops when you switch camera or leave the view.
  - **Fullscreen**: also by double-clicking the video or pressing `F`; it
    shows only the video. `Esc` closes the camera list or info first, then
    leaves fullscreen, then goes back. On Linux, use these to enter and leave
    fullscreen: the window manager's own fullscreen shortcut isn't reported
    to the app (a Gio limitation), so the app's layout won't follow it.
- **Grid**: 1, 4 or 9 cameras live at once (always in SD). Drag a camera's
  name onto another cell to swap them, or click the name to pick another
  camera. Layout and cells are remembered. On a narrow window the grid
  becomes one column.
- **Events**: the cameras' motion and person events of the last 7 days,
  grouped by day, with their picture; filter by camera, "Load more". Click
  one to play its cloud clip (play/pause, click the bar to jump) — events
  without video show the picture. The tab shows how many new events came in.
- **Desktop alerts**: while the app runs it checks for new events every 30 s
  and shows a system notification ("Person at Padest", or "3 new events");
  on Linux, clicking it opens the event. Turn alerts off per camera in the
  camera's Controls tab. Needs `notify-send` on Linux (libnotify); Windows
  and macOS use their built-in notifications.
- Offline cameras show "The camera is offline" and retry on their own. A
  stream that stalls (a slow connection at the camera) shows "Connecting…"
  over its last picture until it picks up again.
- Your sign-in is kept in the system keychain (see below), shared with the CLI.
  Signing out also deletes the saved camera pictures.
- Picture refreshing pauses while the window is minimised (Windows, Wayland;
  on X11 the toolkit keeps drawing a minimised window, so it continues).
- The app only talks to Tapo cloud servers over https.

Settings live in your config folder (`tapo-go/settings.json`), thumbnails in
your cache folder. `TAPO_DEBUG=1` logs relay activity to the terminal.

### Building the desktop app

- Linux (here): `make gui` → `dist/tapo-viewer-linux-amd64`. Needs gcc and the
  Wayland/X11/EGL development packages (Arch: `wayland libxkbcommon libx11
  libxcursor libxfixes mesa`; Debian/Ubuntu: `libwayland-dev libxkbcommon-x11-dev
  libgles2-mesa-dev libegl1-mesa-dev libx11-xcb-dev libxcursor-dev libxfixes-dev`).
- Windows (from any OS, no C compiler): `make gui-windows` →
  `dist/tapo-viewer-windows-{amd64,arm64}.exe`.
- macOS: on a Mac with the Xcode command-line tools,
  `go build -o tapo-viewer ./cmd/tapo-viewer`.
- Raspberry Pi / Linux ARM: build on the device with `make gui` (cgo can't
  cross-compile it from here).

## Command-line tool: install

Download the binary for your system from `dist/` (or build it, below):

| System | File |
|---|---|
| Linux (Intel/AMD) | `tapo-go-linux-amd64` |
| Linux (ARM, e.g. Raspberry Pi 4/5) | `tapo-go-linux-arm64` |
| Windows (Intel/AMD) | `tapo-go-windows-amd64.exe` |
| Windows (ARM) | `tapo-go-windows-arm64.exe` |
| macOS (Apple silicon) | `tapo-go-darwin-arm64` |
| macOS (Intel) | `tapo-go-darwin-amd64` |

To watch video you also need **mpv** (recommended) or **VLC**:

- Linux: your package manager (`apt install mpv`, `pacman -S mpv`, `dnf install mpv`)
- macOS: `brew install mpv` (or the mpv/VLC app in /Applications)
- Windows: `winget install mpv` (or VLC in Program Files)

## Use

```sh
tapo-go login                 # asks for your Tapo email and password
tapo-go list                  # your cameras
tapo-go play "Front Door"     # watch one (name, part of a name, slug or id)
tapo-go serve                 # stream every camera over http://127.0.0.1:8080
tapo-go logout                # forget the saved sign-in
```

`serve` prints one URL per camera, e.g. `http://127.0.0.1:8080/cam/front-door.ts`,
which you can open in mpv, VLC, or anything that plays MPEG-TS. Several
players can watch the same camera; they share one connection to the camera.
A camera's stream stops 10 seconds after its last viewer leaves.

`tapo-go capture <camera> -seconds 20` records the raw relay stream to
`captures/` for debugging.

Add `-v` to `play`, `serve` or `capture` to log what the relay is doing.

## Where your sign-in is kept

In the system keychain: Secret Service (GNOME Keyring / KWallet) on Linux,
Keychain on macOS, Credential Manager on Windows. With "remember" on (the
default) the password is stored too, so an expired session renews itself,
as the Tapo app does. Use `tapo-go login -remember=false` to store only the
session. If no keychain is available (for example a headless Linux box,
a Raspberry Pi or WSL without a Secret Service), every command signs in for
that run only: it asks for your email and password, or reads `TAPO_USER`
and `TAPO_PASS`. Nothing is written to a plain file.

`serve` and `play` renew an expired session on their own while running.

## Security

- Every connection to TP-Link verifies certificates, including TP-Link's
  own root CA, which is built into the program.
- `serve` listens on `127.0.0.1` only. `serve -listen 0.0.0.0:8080` makes
  the cameras reachable from your network and requires an access key
  (printed at start) on every request.

## Environment variables

| Variable | Meaning |
|---|---|
| `TAPO_USER`, `TAPO_PASS` | sign in without prompts (`login`) |
| `TAPO_RELAY_CALLS` | relay requests per negotiation (default 2) |
| `TAPO_RELAY_LF=1` | send the relay request head with LF line endings |
| `TAPO_CAPTURE` | capture file for `go test ./internal/relay -run RealCapture` |

## Build

Go 1.27.1 or newer (as `go.mod` says); the CLI needs no C compiler.

```sh
make test         # unit tests (needs gcc for the GUI package on Linux)
make cross        # CLI for linux/windows/darwin × amd64/arm64
make dist         # CLI binaries and desktop apps into dist/
make gui          # desktop app for Linux
make gui-windows  # desktop app for Windows
```

Design and plans: `docs/superpowers/`.

Not affiliated with TP-Link. For your own cameras and account.
