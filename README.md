# tapo-go

Watch your TP-Link **Tapo** cameras on **Linux, Windows and macOS**, no Tapo
app needed:

- **Tapo Viewer** (`tapo-viewer`): a native desktop app. Sign in, see your
  cameras, watch one full size or 1, 4 or 9 at once, review motion and person
  events with their clips, and get desktop alerts. Light or dark, follows
  your system, adapts to any window size.
- **`tapo-go`**: the command-line tool (list cameras, play one in mpv/VLC,
  serve streams to other players).

A Go rewrite of the Flutter "Tapo Cam Viewer". MIT licence.

<a href="docs/screenshots/live-dark.png"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/live-dark.png">
  <img src="docs/screenshots/live-light.png" alt="Tapo Viewer's Live screen: the sidebar with every camera, the latest events, and a tile per camera" width="100%">
</picture></a>

<table>
  <tr>
    <td width="33%"><a href="docs/screenshots/grid-dark.png"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/grid-dark.png">
  <img src="docs/screenshots/grid-light.png" alt="Four cameras playing at once in the grid">
</picture></a></td>
    <td width="33%"><a href="docs/screenshots/camera-dark.png"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/camera-dark.png">
  <img src="docs/screenshots/camera-light.png" alt="One camera full size, with its controls and the inspector panel">
</picture></a></td>
    <td width="33%"><a href="docs/screenshots/events-dark.png"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/events-dark.png">
  <img src="docs/screenshots/events-light.png" alt="The Events screen: motion and person events with a clip playing">
</picture></a></td>
  </tr>
  <tr>
    <td align="center">Up to 9 cameras at once</td>
    <td align="center">Camera controls</td>
    <td align="center">Events and their clips</td>
  </tr>
</table>

<sub>The screenshots show made-up cameras and scenes; they follow your light or
dark GitHub theme. <code>make screenshots</code> renders them again.</sub>

## Download

Get the latest release from
**[github.com/armen181/Tapo/releases](https://github.com/armen181/Tapo/releases)**
and unpack the archive for your system (each holds one program, the licence
and this README; `SHA256SUMS` lists their checksums):

| System | Desktop app | Command-line tool |
|---|---|---|
| Windows (Intel/AMD) | `tapo-viewer-<version>-windows-amd64.zip` | `tapo-go-<version>-windows-amd64.zip` |
| Windows (ARM) | `tapo-viewer-<version>-windows-arm64.zip` | `tapo-go-<version>-windows-arm64.zip` |
| macOS (Apple silicon) | `tapo-viewer-<version>-darwin-arm64.tar.gz` | `tapo-go-<version>-darwin-arm64.tar.gz` |
| macOS (Intel) | `tapo-viewer-<version>-darwin-amd64.tar.gz` | `tapo-go-<version>-darwin-amd64.tar.gz` |
| Linux (Intel/AMD) | `tapo-viewer-<version>-linux-amd64.tar.gz` | `tapo-go-<version>-linux-amd64.tar.gz` |
| Linux (ARM, e.g. Raspberry Pi 4/5) | `tapo-viewer-<version>-linux-arm64.tar.gz` | `tapo-go-<version>-linux-arm64.tar.gz` |

The programs aren't signed yet. On macOS, the first time, right-click the
program and choose **Open** (or run `xattr -dr com.apple.quarantine
tapo-viewer`); on Windows, SmartScreen may ask you to confirm ("More info" →
"Run anyway"). With Go installed you can also run
`go install github.com/armen181/Tapo/cmd/tapo-go@latest` for the command-line
tool.

## Desktop app

Download `tapo-viewer` for your system (see [Download](#download), or build
it, below), unpack it and run it. It needs **FFmpeg** to decode the video:

- Linux: your package manager (`apt install ffmpeg`, `pacman -S ffmpeg`, `dnf install ffmpeg`)
- macOS: `brew install ffmpeg`
- Windows: `winget install ffmpeg`, or put `ffmpeg.exe` next to `tapo-viewer.exe`

If FFmpeg is missing the app says so and how to install it, with a Try again
button.

The app looks and moves like a current macOS app on every system: light or
dark (following your system, or your choice), your system's accent colour (or
one of nine), its own line icons, glass panels and soft shadows, and smooth,
interruptible animations (all of which **Reduce motion** turns off).

A floating **sidebar** at the left has **Live** and **Events** (with the
number of new events), every camera with a status dot (click to watch it,
right-click for Open / Show in grid / Info), and your account at the bottom
(Preferences, Keyboard shortcuts, Sign out). It sits beside the content on
windows at least 1000 wide and slides in from the toolbar's sidebar button on
narrower ones; `Ctrl+\` shows or hides it (it slides, and the content with
it), and drag its edge to resize it. While the window isn't focused, the
selection turns grey, as on macOS.

**Quick switcher** (`Ctrl+K`, `Cmd+K` on macOS, on every screen): type a few
letters of a camera's name, or Live, Grid, Events or Preferences, then
`Enter` to go there (`Alt+Enter` shows a camera in the grid). `↑` / `↓` pick a
result; `Esc` closes it.

- **Live → Cameras**: every camera as a tile with its latest picture (it
  cross-fades when a new one arrives, shimmers while loading, and turns grey
  while the camera is offline), its name and **Online** or **Offline · since
  14:32** on a glass pill, plus a strip of the newest events (windows at least
  600 × 600). **Search cameras** (`Ctrl+F`) filters the tiles and the sidebar.
  Right-click a tile for its menu. Clicking a tile opens the camera by zooming
  its picture out of the tile; its last picture shows, dimmed, until the live
  video arrives. **Refresh** turns while the list reloads. The events strip's
  cards lift under the pointer; its arrows appear while you're over it. While
  this screen is open the app refreshes
  pictures older than 10 minutes in the background, one camera at a time, and
  re-reads the camera list every 5 minutes.
- **Live → Grid**: 1, 4 or 9 cameras live at once (always in SD), each filling
  its cell. A cell's name pill (status, name and camera picker, menu, Open)
  shows while the pointer is over it and fades 3 s after. Swap cells by
  dragging one onto another, with the cell menu or right-click ("Swap with
  …"), or with `Ctrl`+arrow; while you drag, the cell under the pointer slides
  into the dragged cell's place to preview the swap. Double-click a cell to
  open its camera. Layout and cells are remembered; narrow windows show one
  column. A cell that is still starting shows its camera's last picture, and
  an offline camera says **Offline · since …** (with **Try now**).
- **Camera view**: the video fills the view. Its controls are glass capsules
  showing the blurred picture behind them (hiding after 3 seconds without
  movement, but never while you're using them, and never with *Keep video
  controls visible* on): Back, name and status at the top left; Cameras (the
  sidebar) and the **inspector** at the top right; **HD / SD**, **Listen**
  (with volume), **Snapshot**, **Pan & tilt** and **Fullscreen** at the bottom.
  The capsules sit in the black bars above and below the picture when they
  fit there, otherwise inside the picture.
  Pan & tilt (`P`, motorised cameras) is a round pad: press for a step, hold
  to keep turning. **Snapshot** (enabled once the live picture is there)
  flashes the picture and shows a card with the picture, its file name and
  **Show in folder**; snapshots go to your Pictures folder under `Tapo` and
  never overwrite. **Zoom**: scroll over the picture to zoom toward the
  pointer (up to 4×), drag to look around, `+` / `-` / `0` from the keyboard;
  a small map shows which part you see. Switching camera or quality shows the
  whole picture again, and snapshots always save the whole frame. `[` / `]`
  switch cameras with a cross-fade and show the name. An offline camera says
  **Offline · since …** over its last picture in grey, and a failed stream
  says why; both have **Try now**, which retries at once instead of waiting.
  The **inspector** (beside the video from 1100 wide, floating over it from
  600, a bottom sheet below) remembers whether it was open and on which tab:
  - **Controls**: Status LED, Privacy mode, Motion detection with
    Low/Medium/High, Night vision Auto/On/Off, this camera's desktop alerts,
    and Restart (asks first). A switch changes at once and turns back if the
    camera refuses.
  - **Pan & tilt** (motorised cameras, e.g. C216): a pad, the saved positions
    (numbered 1–9, as the keys) and **Save position**.
  - **Events**: this camera's newest events; click one to play it.
  - **Info**: model, firmware, MAC, device id, Wi-Fi, SD card, and the
    stream's size, frame rate and quality. Click the MAC, IP or device id to
    copy it.
- **Events**: motion and person events of the last 7 days, Mail-style:
  grouped by day (the day stays pinned at the top), filtered by camera and by
  kind (All · Person · Motion), with "Load more". Events that arrived since
  your last visit have a blue dot; new ones slide in at the top. A filter
  with nothing to show offers **Show all**. On windows at least 1000 wide the
  list and the player sit side by side; on narrower ones an event opens on
  its own. The player has newer / older arrows (`↑` / `↓` or `K` / `J`), a
  glass transport (play/pause, time, a scrubber that shows the time under the
  pointer) that hides 3 s after you stop moving the mouse, the event's details
  and **Open live view**; when a clip ends you get **Replay** and **Next
  event**, and `F` or a double-click plays it fullscreen. Events without video
  show their picture. Right-click an event for Play / Open live view; the
  camera inspector's Events tab has **Show all in Events**.
- **Desktop alerts**: while the app runs it checks for new events every 30 s
  and shows a system notification ("Person at Front door", or "3 new events");
  clicking it (on Linux) opens the event. Needs `notify-send` on Linux
  (libnotify); Windows and macOS use their built-in notifications.
- **Preferences** (`Ctrl+,`, or the account menu): a panel with **General**
  (default live view, *Keep video controls visible*, single-key shortcuts),
  **Appearance** (System / Light / Dark, accent colour, **Text size**
  90–150 %, **Reduce motion**, **Reduce transparency**), **Video** (quality
  for cameras opened the first time, listening volume, FFmpeg), **Notifications**
  (alerts per camera, a test notification), **Account** (Sign out) and
  **About** (version and where the app keeps its files).
- Offline cameras show "Offline · since …" and retry on their own (or **Try
  now**). A stream that stalls shows "Connecting…" over its last picture until
  it picks up again.
- Your sign-in is kept in the system keychain (see below), shared with the CLI.
  Signing out also deletes the saved camera pictures.
- The app only talks to Tapo cloud servers over https.

### Keyboard

| Keys | What | Where |
|---|---|---|
| `Ctrl+1` / `Ctrl+2` (`Cmd` on macOS) | Live / Events | everywhere |
| `Ctrl+,` or `Ctrl+3` | Preferences | everywhere |
| `Ctrl+\` | show or hide the sidebar | everywhere |
| `Ctrl+F` | search cameras | Live |
| `Ctrl+K` | quick switcher: go to a camera or a place | everywhere |
| right-click, `Shift+F10` | the menu of a camera, cell or event | everywhere |
| `Esc` | close the top thing, then go back | everywhere |
| `?` or `F1` | the list of shortcuts | everywhere |
| `Tab` / `Shift+Tab`, `Enter` or `Space` | move between controls, press one | everywhere |
| arrow keys | move between camera tiles | Live |
| `Ctrl`+arrow | swap the focused grid cell | Grid |
| arrow keys (hold) | pan and tilt | camera view |
| `1` … `9` | go to a saved position | camera view |
| `F` / `M` / `S` / `Q` / `I` / `P` | fullscreen / listen / snapshot / HD-SD / inspector / pan & tilt pad | camera view |
| `[` / `]` | previous / next camera | camera view |
| scroll, `+` / `-` / `0` | zoom in / out / whole picture (drag to look around) | camera view |
| `Up` / `Down`, `K` / `J` | newer / older event | Events |
| `Space`, `←` / `→` | play-pause, back / forward 5 s | event clip |
| `F`, double-click | clip fullscreen | event clip |

Single-key shortcuts can be turned off in Preferences, and never fire while
you type in a field.

### Accessibility

Everything works from the keyboard, and the focused control has a visible
ring. Text and controls meet WCAG 2.2 AA contrast in light and dark and with
every accent colour (tests check the colours), click targets are at least
32 dp, statuses always have an icon and text, and icon buttons have tooltips.
**Text size**, **Reduce motion** and **Reduce transparency** are in
Preferences → Appearance. Desktop screen readers can't read the app yet: the Gio toolkit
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
- macOS: on a Mac with the Xcode command-line tools, `make release-gui-macos`
  (archives for Apple silicon and Intel) or `go build -o tapo-viewer
  ./cmd/tapo-viewer`.
- Raspberry Pi / Linux ARM: build on the device with `make gui` (cgo can't
  cross-compile it from here).

## Command-line tool: install

Download the `tapo-go` archive for your system (see [Download](#download)),
or `go install github.com/armen181/Tapo/cmd/tapo-go@latest`, or build it
(below). `tapo-go version` prints its version.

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
make release      # release archives + SHA256SUMS into dist/release/ (not macOS)
make screenshots  # the README's screenshots into docs/screenshots/ (needs a GPU)
```

Builds are stamped with `VERSION` (default: `git describe`), e.g.
`make release VERSION=v0.1.0`.

## Releasing

Releases are built and published by GitHub Actions
(`.github/workflows/release.yml`), and only a version tag starts it:

1. Update `CHANGELOG.md` and merge to `main`.
2. Tag the commit and push the tag:

   ```sh
   git tag -a v0.2.0 -m "Tapo v0.2.0"
   git push origin v0.2.0
   ```

3. The workflow runs the tests, builds every archive (CLI and Windows app on
   Linux, the Linux app on amd64 and arm64, the macOS app on a Mac), and
   publishes a GitHub Release named after the tag with the archives and
   `SHA256SUMS`. A tag with a `-` (e.g. `v0.2.0-rc.1`) makes a pre-release.

Pushing branches runs nothing.

Design and plans: `docs/superpowers/`.

## Licence

MIT — see [LICENSE](LICENSE). Not affiliated with TP-Link. For your own
cameras and account.
