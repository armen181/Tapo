# Stage 8: Release — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** A tag `vX.Y.Z` pushed to github.com/armen181/Tapo — and only a tag — tests, builds and publishes every artifact as a GitHub Release.

**Architecture:** Makefile targets do every build and package step (runnable locally); one GitHub Actions workflow, triggered by tags only, runs them on Linux (amd64, arm64) and macOS runners and publishes with `gh release`.

**Tech Stack:** Go 1.27.1, Gio v0.10.3 (`-tags novulkan`), GNU make, GitHub Actions, `gh`.

**Spec:** `docs/superpowers/specs/2026-12-25-tapo-go-design.md`, section "Stage 8: release (rev 8)".

## Global Constraints

- Module path `github.com/armen181/Tapo`; licence MIT; first tag `v0.1.0`.
- The workflow runs on `push: tags: ['v*.*.*']` only; release job needs the test and build jobs.
- No new Go modules; actions limited to actions/checkout, actions/setup-go, actions/upload-artifact, actions/download-artifact (official); publishing with the runner's `gh` and `GITHUB_TOKEN` (`contents: write`).
- Every go command locally runs with `GOTMPDIR=$HOME/tapo-go/.superpowers/tmp`.
- Nothing is pushed by the assistant; the tag is created locally on `main`.

## Review Focus

- A tag that isn't on main, or a pre-release tag (`v0.2.0-rc1`): the workflow still builds and the release is marked pre-release for `-` tags.
- A build job failing: no release is created (release `needs:` every build).
- Version strings: binaries built by CI say the tag; local `go build` says "development build"/devel.
- Artifact names unique across jobs (upload-artifact v4 rejects duplicates).
- Linux arm64 desktop app built natively (no cgo cross-compiler).

### Task 1: Module path github.com/armen181/Tapo
- Rewrite `module` and every import `tapo-go/...` → `github.com/armen181/Tapo/...`; `go build ./...`, full suite, `make cross`.
- Commit `Stage 8: module path github.com/armen181/Tapo`.

### Task 2: Version stamping and `tapo-go version`
- Test first: `TestVersion_StampedWins` (cmd/tapo-viewer: buildVersion set → version() returns it), CLI `TestVersionCommand` prints the stamped version (or "development build").
- `var buildVersion string` in both mains (set by `-ldflags -X main.buildVersion=…`), falling back to build info; `tapo-go version`.
- Makefile: `VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)`; every build passes the ldflag.
- Commit `Stage 8: versions stamped from the tag; tapo-go version`.

### Task 3: Release targets
- `make release-cli` (6 CLI targets + Windows desktop app ×2), `make release-gui-linux` (native arch), `make release-gui-macos` (arm64 + amd64), `make checksums`; archives `.tar.gz` (Linux, macOS) / `.zip` (Windows) in `dist/`.
- Verify locally: `make release-cli release-gui-linux checksums VERSION=v0.1.0`, list `dist/`, run the Linux binaries' `version`, `sha256sum -c`.
- Commit `Stage 8: release targets — archives and checksums`.

### Task 4: Tag-triggered workflow
- `.github/workflows/release.yml`: jobs test → build-cli, build-linux-gui (ubuntu-latest, ubuntu-24.04-arm), build-macos-gui (macos-latest) → release (download, checksums, `gh release create`, `--prerelease` when the tag has a `-`).
- Validate: YAML parses; job graph as above; trigger is tags only.
- Commit `Stage 8: release workflow — a tag tests, builds and publishes`.

### Task 5: Licence, changelog, README
- `LICENSE` (MIT, 2026, Armen), `CHANGELOG.md` (v0.1.0: stages 1–7c), README: install from Releases (per OS, macOS quarantine note), `go install`, "Releasing".
- Commit `Stage 8: MIT licence, changelog, install and release docs`.

### Task 6: Final checks and tag
- Full suite, `make cross gui gui-windows`, secrets/personal-data scan of the tree, final review, merge to main, `git tag -a v0.1.0`.
