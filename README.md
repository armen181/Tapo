# tapo-go

Watch your TP-Link **Tapo** cameras on **Linux, Windows and macOS**: one
program, no Tapo app needed. It signs in to your Tapo cloud account, finds
your cameras, and streams any of them through a local URL that mpv or VLC
can play.

A Go rewrite of the Flutter "Tapo Cam Viewer". Stage 1 (this) is the
command-line tool; a browser UI comes next.

## Install

Download the binary for your system from `dist/` (or build it, below):

| System | File |
|---|---|
| Linux (Intel/AMD) | `tapo-go-linux-amd64` |
| Linux (ARM, e.g. Raspberry Pi 4/5) | `tapo-go-linux-arm64` |
| Windows | `tapo-go-windows-amd64.exe` |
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
make test     # unit tests
make cross    # compile for linux/windows/darwin × amd64/arm64
make dist     # binaries into dist/
```

Design and plans: `docs/superpowers/`.

Not affiliated with TP-Link. For your own cameras and account.
