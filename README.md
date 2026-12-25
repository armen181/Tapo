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

- **Cameras**: every camera with its last picture. Click one to watch it.
- **Camera view**: live video; Snapshot saves a PNG to `Pictures/Tapo`;
  Fullscreen (or `F`); `Esc` goes back.
- **Grid**: four cameras live at once. Click a camera's name to pick
  another; the choice is remembered. On a narrow window the grid becomes one
  column.
- Offline cameras show "The camera is offline" and retry on their own.
- Your sign-in is kept in the system keychain (see below), shared with the CLI.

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

Go 1.27+, no C compiler needed.

```sh
make test         # unit tests (needs gcc for the GUI package on Linux)
make cross        # CLI for linux/windows/darwin × amd64/arm64
make dist         # CLI binaries into dist/
make gui          # desktop app for Linux
make gui-windows  # desktop app for Windows
```

Design and plans: `docs/superpowers/`.

Not affiliated with TP-Link. For your own cameras and account.
