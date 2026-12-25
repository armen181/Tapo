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

The app has three places, on a rail at the left (a bar at the bottom on
narrow windows): **Live**, **Events** and **Settings**. The account button at
the bottom of the rail signs you out.

- **Live → Cameras**: every camera as a tile with its latest picture, a
  **Live** or **Offline · since 14:32** status and "Updated N min ago", plus a
  strip of the newest events (windows at least 600 × 600). While this screen is
  open the app refreshes pictures older than 10 minutes in the background, one
  camera at a time, and re-reads the camera list every 5 minutes. Click a tile
  (or move with the arrow keys and press Enter) to watch it.
- **Live → Grid**: 1, 4 or 9 cameras live at once (always in SD). Swap cells by
  dragging a camera's name onto another cell, with a cell's **⋮** menu ("Swap
  with …"), or with `Ctrl`+arrow on a focused cell; click a name to pick another
  camera. Layout and cells are remembered; narrow windows show one column.
- **Camera view**: the video as large as the window allows. Over it (hiding
  after 3 seconds without movement, but never while you're using them, and
  never with *Keep video controls visible* on): back, the camera's status, the
  camera list and the panel at the top; **HD / SD**, **Listen** (with volume),
  **Snapshot** and **Fullscreen** at the bottom; pan/tilt arrows at the edges
  on cameras with a motor (press for a step, hold to keep turning). Snapshots
  go to your Pictures folder under `Tapo` and never overwrite. On windows at
  least 1600 wide the camera list sits beside the video; on narrower ones it
  slides in. The **panel** (beside the video from 840 wide, a bottom sheet
  below) has four tabs, and remembers whether it was open and on which tab:
  - **Controls**: Status LED, Privacy mode, Motion detection with
    Low/Medium/High, Night vision Auto/On/Off, this camera's desktop alerts,
    and Restart (asks first). A switch changes at once and turns back if the
    camera refuses.
  - **Pan & tilt** (motorised cameras, e.g. C216): a pad, the saved positions
    (numbered 1–9, as the keys) and **Save position**.
  - **Events**: this camera's newest events; click one to play it.
  - **Info**: model, firmware, MAC, device id, Wi-Fi, SD card, and the
    stream's size, frame rate and quality.
- **Events**: motion and person events of the last 7 days, grouped by day,
  filtered by camera and by kind (All · Person · Motion), with "Load more". On
  windows at least 1000 wide the list and the player sit side by side; on
  narrower ones an event opens on its own. The player has play/pause, a bar to
  jump in the clip and **Open live view**; events without video show their
  picture. The rail shows how many new events came in.
- **Desktop alerts**: while the app runs it checks for new events every 30 s
  and shows a system notification ("Person at Padest", or "3 new events");
  clicking it (on Linux) opens the event. Needs `notify-send` on Linux
  (libnotify); Windows and macOS use their built-in notifications.
- **Settings**: account and Sign out; desktop alerts per camera and a test
  notification; the quality for cameras opened the first time, *Keep video
  controls visible* and the listening volume; **Text size** (90–150 %),
  **Reduce motion** and **Single-key shortcuts**; the keyboard shortcuts; and
  the app's version, the FFmpeg it uses and where its files are.
- Offline cameras show "The camera is offline" and retry on their own. A
  stream that stalls shows "Connecting…" over its last picture until it picks
  up again.
- Your sign-in is kept in the system keychain (see below), shared with the CLI.
  Signing out also deletes the saved camera pictures.
- The app only talks to Tapo cloud servers over https.

### Keyboard

| Keys | What | Where |
|---|---|---|
| `Ctrl+1` / `Ctrl+2` / `Ctrl+3` (`Cmd` on macOS) | Live / Events / Settings | everywhere |
| `Esc` | close the top thing, then go back | everywhere |
| `?` or `F1` | the list of shortcuts | everywhere |
| `Tab` / `Shift+Tab`, `Enter` or `Space` | move between controls, press one | everywhere |
| arrow keys | move between camera tiles | Live |
| `Ctrl`+arrow | swap the focused grid cell | Grid |
| arrow keys (hold) | pan and tilt | camera view |
| `1` … `9` | go to a saved position | camera view |
| `F` / `M` / `S` / `Q` / `I` | fullscreen / listen / snapshot / HD-SD / panel | camera view |
| `[` / `]` | previous / next camera | camera view |
| `Up` / `Down` | previous / next event | Events |
| `Space`, `←` / `→` | play-pause, back / forward 5 s | event clip |

Single-key shortcuts can be turned off in Settings, and never fire while you
type in a field.

### Accessibility

Everything works from the keyboard, and the focused control has a visible
ring. Text and controls meet WCAG 2.2 AA contrast (a test checks the
colours), click targets are at least 32 dp, statuses always have an icon and
text, and icon buttons have tooltips. **Text size** and **Reduce motion** are
in Settings. Desktop screen readers can't read the app yet: the Gio toolkit
has no bridge to them on Windows, macOS or Linux (only Android).

On Linux, enter and leave fullscreen with the app's own button, `F` or a
double click: the window manager's fullscreen shortcut isn't reported to the
app (a Gio limitation). Picture refreshing pauses while the window is
minimised (Windows, Wayland; on X11 the toolkit keeps drawing a minimised
window, so it continues).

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
