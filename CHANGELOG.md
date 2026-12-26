# Changelog

All notable changes. Versions follow [Semantic Versioning](https://semver.org/);
before 1.0, minor versions may change behaviour.

## v0.1.0 — 2026-12-26

First release.

### Desktop app (Tapo Viewer)

- Sign in with your TP-Link account; the session is kept in the system
  keychain (shared with the command-line tool).
- Live: every camera as a tile with its latest picture, status, and a strip
  of recent events; camera search; quick switcher (`Ctrl+K`).
- Grid of 1, 4 or 9 live cameras; drag to swap, double-click to open.
- Camera view: HD/SD, listen, snapshot (with Show in folder), pan & tilt with
  saved positions, digital zoom, fullscreen, and an inspector with camera
  controls (LED, privacy, motion detection, night vision, restart), the
  camera's events and device info.
- Events: motion and person events of the last 7 days with their clips;
  newer/older stepping, Replay / Next event, fullscreen clips, unseen-event
  dots; desktop alerts for new events.
- macOS-style look on every system: light, dark or system appearance,
  accent colours, glass sidebar and toolbars, smooth interruptible motion;
  Reduce motion, Reduce transparency and Text size for accessibility; full
  keyboard use.
- Offline and failing cameras say so, with Try now.

### Command-line tool (tapo-go)

- `login`, `logout`, `list`, `play` (mpv or VLC), `serve` (local HTTP streams
  for any player), `capture` (raw relay stream, for debugging), `version`.

### Platforms

- Windows, macOS and Linux, amd64 and arm64. The desktop app needs FFmpeg.
