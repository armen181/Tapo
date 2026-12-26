# Stage 7b: Mac-style Look and Motion — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give the stage 7 GUI a macOS 26-style look on all three systems:
- Light/Dark/System appearance and accents;
- own line icons;
- a glass sidebar with the cameras, and unified toolbars;
- blurred glass over video;
- a spring motion system;
- right-click menus, search, and a Preferences panel.

**Architecture:**
- *Foundation (T1–T6):*
  - palette and appearance detection (new `internal/appearance` package);
  - motion primitives;
  - materials;
  - icons;
  - the kit and overlays restyled on them.
- *Rebuild (T7–T13):* the shell (sidebar and toolbar) and every screen,
  reusing all of stage 7's non-visual state.
- *Close-out (T14):* verification.

**Tech Stack:** Go 1.27.1, Gio v0.10.3 (`-tags novulkan`), FFmpeg subprocess (unchanged).

**Spec:** `docs/superpowers/specs/2026-12-25-tapo-go-design.md`, section "Stage 7b: Mac-style look and motion *(rev 6)*" (tokens, metrics, motion list, screens). Stage 7's section still governs anything 7b does not change.

## Global Constraints

- **Commands and builds:**
  - Every go command runs with `GOTMPDIR=$HOME/tapo-go/.superpowers/tmp`.
  - Test command: `go test -race -count=1 -tags novulkan ./...`.
  - Builds: `make cross` and `make gui gui-windows` must pass at the end of
    every task that touches the GUI.
- **Dependencies:** no new module downloads. `golang.org/x/sys`
  (already in the module cache, v0.51.0) may become a direct dependency.
  `golang.org/x/exp/shiny` is dropped once no icon uses it.
- **Goroutines:** the UI goroutine never waits. OS appearance detection
  runs in the background (timeout 2 s) and posts results the same way
  stage 5's background work does.
- **Reduce motion:** makes every transition instant (no slide, scale or
  fade). Looping animations (activity indicator, live-dot pulse, sign-in
  background) stop. The test UI (`newTestUI`) turns Reduce motion on;
  motion tests turn it off and drive the clock.
- **Frames:** a settled UI requests no frame. Looping animations request
  frames at most every 66 ms (`op.InvalidateCmd{At: now+66ms}`).
- **Contrast** (both appearances, every accent):
  - text and secondary text ≥ 4.5:1 on `bg`, `sidebar`, `surface` and
    `elevated`;
  - text on `accentFill` ≥ 4.5:1;
  - `accentText` and status colours ≥ 4.5:1 on `surface` and `elevated`;
  - `controlEdge` ≥ 3:1 on `surface`, `elevated` and `bg`.
- **Nothing lost:** every stage 1–7 feature, shortcut and setting stays
  reachable. New shortcuts: `Ctrl+,` (Preferences, as `Ctrl+3`), `Ctrl+F`
  (camera search), `Ctrl+\` (sidebar), `Shift+F10` and the context-menu
  key (right-click menu of the focused item). Cmd replaces Ctrl on macOS,
  as in stage 7.
- **Camera view size:** the camera view's video area at a given window
  size is ≥ stage 7's: the camera view starts with the sidebar hidden.
- **Commit trailer** (every commit):
  ```
  Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
  Claude-Session: https://claude.ai/code/session_01H9C4wYuxNzwdSgFfnxuLTs
  ```
- **Branch:** `stage7b-mac-style`, from `stage7-gui-redesign`.

## Review Focus

- **Rapid interruption.** A menu, sidebar, inspector or dialog opened and
  closed several times inside one animation ends in the state of the last
  action, never stuck half-way, and takes input as soon as it is open.
  Tests:
  - `TestMenu_RapidToggleEndsClosed` (T6);
  - `TestSidebar_RapidToggleEndsInLastState` (T7).
- **Appearance switch with things open.** Switching Light/Dark with a menu,
  the inspector or Preferences open recolours everything on the next
  frame. No cached shadow, backdrop or icon keeps the old colours. Tests:
  - `TestAppearance_SwitchRecoloursOpenMenu` (T6);
  - `TestShadow_CacheKeyedByAlpha` (T3).
- **Very long names.** A 60-character camera name or email ellipsizes in
  sidebar rows, tile and grid pills, toolbar titles and the account
  footer, and never overflows. Tests:
  - `TestSidebar_LongNamesEllipsize` (T7);
  - `TestTile_LongNameEllipsizes` (T8).
- **OS detection failure.** `busctl`/`gdbus` missing, a timeout or garbage
  output gives dark + Blue, with no blocking and no repeated log lines.
  Tests:
  - `TestParse_Garbage` (T1);
  - `TestDetect_TimeoutFallsBack` (T1).
- **Large text on small windows.** Text size 150 % at 360–600 dp: toolbar
  items collapse (search becomes an icon, segments go icon-only) and
  nothing overlaps or clips. Test: `TestMatrix_LargeTextSmallWindows`
  (T14).

---

### Task 1: Palettes, accents and OS appearance

**Files:**
- Create: `internal/appearance/appearance.go`, `internal/appearance/parse.go`, `internal/appearance/detect_linux.go`, `internal/appearance/detect_darwin.go`, `internal/appearance/detect_windows.go`, `internal/appearance/detect_other.go`, `internal/appearance/parse_test.go`
- Create: `internal/gui/palette.go`, `internal/gui/palette_test.go`
- Modify: `internal/gui/tokens.go` (colour vars become the palette's; old names migrated), `internal/gui/settings.go`, `internal/gui/ui.go` (apply at frame start; detection loop), every GUI file using a renamed colour (mechanical), `cmd/tapo-viewer/main.go`
- Test: `internal/gui/tokens_test.go` (old contrast tests replaced by palette tests)

**Interfaces:**
- Produces:
  - `appearance.Scheme` (`Unknown`, `Dark`, `Light`);
  - `appearance.Info{Scheme Scheme; Accent color.NRGBA; HasAccent bool}`;
  - `appearance.Detect(ctx context.Context) Info`.
- Produces: `gui.Palette` with fields `Bg, Sidebar, Surface, Elevated,
  Control, ControlHover, ControlPressed, Separator, ControlEdge, Text,
  TextSecondary, TextTertiary, Live, Warn, Error, Offline, Person, Motion`
  and `Dark bool`; vars `darkPalette`, `lightPalette`.
- Produces: `type Accent struct{ID, Name string; Base color.NRGBA}`, plus:
  - `var accents []Accent`, in spec order: blue, purple, pink, red, orange,
    yellow, green, teal, graphite;
  - `deriveAccent(base color.NRGBA, p Palette) (fill, onFill, text, focus
    color.NRGBA)`.
- Produces: package colour vars, used by every later task:

  | Kind | Vars |
  |---|---|
  | Surfaces | `colBg`, `colSidebar`, `colSurface`, `colElevated` |
  | Controls | `colControl`, `colControlHover`, `colControlPressed`, `colSeparator`, `colControlEdge` |
  | Text | `colText`, `colTextSecondary`, `colTextTertiary` |
  | Accent | `colAccent` (= fill), `colOnAccent`, `colAccentText`, `colFocus` |
  | Status | `colLive`, `colWarn`, `colError`, `colOffline`, `colPerson`, `colMotion` |
  | Video | `colBlack` |

  They are set by `(u *UI) applyAppearance()` at the start of every
  `Layout`.
- Produces: settings, all validated (unknown values reset to ""):
  - `Settings.Appearance string` (`""` system, `"light"`, `"dark"`);
  - `Settings.Accent string` (`""` system, or an accent ID);
  - `Settings.ReduceTransparency bool`.
- Produces: `Deps.Appearance func(ctx context.Context) appearance.Info`. If
  nil, there is no detection (dark, Blue).

- [ ] **Step 1: Write failing parser tests** in `internal/appearance/parse_test.go`:
  - `TestParsePortalScheme`: `"v u 1"` → Dark, `"v u 2"` → Light, `"v u 0"`
    → Unknown, gdbus `"(<<uint32 1>>,)"` → Dark.
  - `TestParsePortalAccent`: `"v (ddd) 0.239216 0.682353 0.913725"` →
    `#3DAEE9` (±1 per channel). gdbus `"(<(0.2392, 0.6823, 0.9137)>,)"`
    gives the same. Values outside 0..1 → no accent.
  - `TestParseMacStyle`: `"Dark\n"` → Dark; an empty string with an error
    → Light.
  - `TestMacAccent`: 4 → Blue, 3 → Green, -1 → Graphite, missing → no
    accent.
  - `TestWindowsAccent`: ABGR `0xFFD77800` → `#0078D7`.
  - `TestWindowsScheme`: 0 → Dark, 1 → Light.
  - `TestParse_Garbage`: random bytes give Unknown/no accent, without
    panicking.
  - `TestDetect_TimeoutFallsBack`: an injected runner that sleeps past the
    context gives Unknown within 2.1 s.

  Detect takes its command runner from a package var so the test can swap
  it.
- [ ] **Step 2: Run** `go test ./internal/appearance/`. Expected: FAIL (undefined).
- [ ] **Step 3: Implement the parsers and per-OS `Detect`.**
  - Linux: `busctl --user call org.freedesktop.portal.Desktop
    /org/freedesktop/portal/desktop org.freedesktop.portal.Settings ReadOne
    ss org.freedesktop.appearance color-scheme` (and `accent-color`). The
    `gdbus call --session …` form is the fallback.
  - macOS: `defaults read -g AppleInterfaceStyle` and `AppleAccentColor`.
  - Windows: `registry` package, `HKCU\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`
    `AppsUseLightTheme` and `HKCU\Software\Microsoft\Windows\DWM`
    `AccentColor`.
  - Other systems: Unknown.
- [ ] **Step 4: Run** the parser tests. Expected: PASS.
- [ ] **Step 5: Write failing palette tests** in `internal/gui/palette_test.go`:
  - `TestPalette_TextContrast`: both palettes; `Text` and `TextSecondary`
    ≥ 4.5 on Bg, Sidebar, Surface and Elevated.
  - `TestPalette_EdgesAndStatus`: `ControlEdge` ≥ 3 on Surface, Elevated
    and Bg; Live, Warn, Error, Offline, Person and Motion ≥ 4.5 on Surface
    and Elevated.
  - `TestAccent_AllDerivedPass`: for every accent × both palettes:
    `contrast(onFill, fill) ≥ 4.5`, `text` ≥ 4.5 on Bg, Sidebar, Surface
    and Elevated, and `focus.A ≈ 191`.
  - `TestAccent_YellowUsesBlackText`: yellow's `onFill` is black.
  - `TestAppearance_SystemFollowsOS`: a fake `Deps.Appearance` returns
    Light. After `u.Start()`, `Drain` and one frame, `colBg ==
    lightPalette.Bg`. Setting `Appearance="dark"` and one more frame →
    dark Bg.
  - `TestAccent_SystemUsesOSAccent`: the OS accent `#3DAEE9` → `colAccent`
    derives from it. `Accent="purple"` → derived from `#BF5AF2`.
  - `TestSettings_AppearanceValidated`: `appearance:"neon"` and
    `accent:"x"` in the file load as `""`.

  If a spec palette value fails its contrast test, adjust it by the
  smallest step that passes and ledger a ruling.
- [ ] **Step 6: Run.** Expected: FAIL (undefined).
- [ ] **Step 7: Implement.**
  - **`palette.go`:** palettes and accents from the spec tables.
    `deriveAccent`:
    - `fill`: the base, darkened in HSL until white text reaches 4.5;
      if that darkens it by more than 25 % lightness, use the base with
      black text;
    - `text`: the base, lightened (dark) or darkened (light) until it
      reaches 4.5 on all four surfaces;
    - `focus`: `text` at alpha 191.
  - **`applyAppearance`:**
    - picks the palette from `Settings.Appearance`, or the last detected
      `Info`;
    - takes the accent from `Settings.Accent`, else the OS accent, else
      Blue;
    - sets the colour vars and `u.th.Palette`.
  - **Detection:** a background loop started in `Start()`, every 15 s,
    stopped by the UI's existing shutdown context. It posts the `Info`,
    and requests a frame only when the value changed.
  - **Colour migration (mechanical, all GUI files):**

    | Old | New |
    |---|---|
    | `colSurface1` | `colSidebar` |
    | `colSurface2` | `colSurface` |
    | `colSurface3` | `colControl` |
    | `colSurface4` | `colControlPressed` |
    | `colOutline` | `colSeparator` |
    | `colOutlineStrong` | `colControlEdge` |
    | `colTextMuted` | `colTextSecondary` |
    | `colTextFaint` | `colTextTertiary` |

    Menus and dialogs use `colElevated`. Motion events use `colMotion`
    instead of `colWarn` (`eventKind`).
  - **`main.go`:** wires `Deps.Appearance = appearance.Detect`.
- [ ] **Step 8: Run** `go test -race -count=1 -tags novulkan ./...`. Expected: PASS (stage 7 tests unchanged in behaviour). Then `make cross && make gui gui-windows`: OK.
- [ ] **Step 9: Commit** `Stage 7b: palettes, accents, OS appearance`.

### Task 2: Motion engine

**Files:**
- Create: `internal/gui/motion.go`, `internal/gui/motion_test.go`
- Modify: `internal/gui/kit.go` (`fade` stays and keeps its API; ease helpers move to motion.go), `internal/gui/kit.go` `endInput` (prune), `internal/gui/fakes_test.go` / `nav_test.go` (`newTestUI` sets `ReduceMotion = true`), `internal/gui/router_test.go` (`routed.now`, `routed.advance(d)`)

**Interfaces:**
- Produces: `type springSpec struct{Response, Damping float32}` with
  `springSnappy{0.25,1}`, `springSmooth{0.4,1}` and
  `springBouncy{0.35,0.75}`.
- Produces: `type spring struct{…}` with:
  - `set(target float32)`;
  - `snap(v float32)`;
  - `value(gtx layout.Context, s springSpec, reduce bool) float32`;
  - `target() float32`;
  - `moving() bool`.
- Produces: `easeOutCubic(t float32) float32`, `lerp(a, b, t float32)
  float32`, `lerpColor(a, b color.NRGBA, t float32) color.NRGBA` and
  `lerpRect(a, b image.Rectangle, t float32) image.Rectangle`.
- Produces: `type widgetAnim struct{Hover fade; Press spring; Focus fade}`
  and `(u *UI) anim(tag any) *widgetAnim`. It creates the entry on first
  use and marks it seen this frame; entries unseen for 120 frames are
  dropped in `endInput`.
- Produces: `(u *UI) loop(gtx layout.Context)`, which requests the next
  frame in 66 ms (for looping animations).
- Produces, for tests: `routed.now time.Time` (used by `frame` when
  non-zero) and `routed.advance(d time.Duration)`.

- [ ] **Step 1: Write failing tests** (`motion_test.go`, motion on, a clock stepped by 16 ms through `routed`):
  - `TestSpring_ConvergesAndStops`: target 0→100, smooth. It reaches
    100 ± 0.01 within 1.2 s, then the router's `WakeupTime` has no pending
    frame.
  - `TestSpring_InterruptKeepsVelocity`: retarget at 100 ms; the value
    keeps moving the same way for the next frame (no jump), then converges
    to the new target.
  - `TestSpring_ReduceMotionSnaps`: `value(…, reduce=true)` returns the
    target on the first frame and requests no frame.
  - `TestSpring_LongGapNoJump`: settled at 0; set 100 after 10 s idle; the
    first value is < 20.
  - `TestSpring_BouncyOvershoots`: bouncy passes the target once, then
    settles.
  - `TestAnims_PrunesUnseen`: `u.anim(k)` once, then 121 frames without it
    → the entry is gone.
  - `TestLoop_RequestsAt66ms`: `WakeupTime ≥ now+60ms`.
- [ ] **Step 2: Run** `go test -tags novulkan -run 'Spring|Anims|Loop' ./internal/gui/`. Expected: FAIL (undefined).
- [ ] **Step 3: Implement.**
  - **Spring stepping:** semi-implicit Euler, sub-steps ≤ 4 ms, dt capped
    at 64 ms per frame. Stiffness `k = (2π/response)²`, damping
    `c = 2·ζ·√k`.
  - **Start and settle:** the first frame after `set` from a settled state
    uses dt = 0. It settles when `|x−target| < 0.005·max(1,|target|)` and
    `|v|` is small, then snaps.
  - **Frames:** it requests a frame (`op.InvalidateCmd{}`) only while
    moving.
  - **Tests:** `newTestUI` sets `ReduceMotion = true` after loading
    settings.
- [ ] **Step 4: Run** the motion tests, then the full suite. Expected: PASS.
- [ ] **Step 5: Commit** `Stage 7b: motion engine (springs, anims, test clock)`.

### Task 3: Materials — shadows, glass, video blur, activity indicator, shimmer

**Files:**
- Create: `internal/gui/materials.go`, `internal/gui/materials_test.go`
- Modify: `internal/gui/kit.go` / `kit_controls.go` (`spinner`/`spinnerColor` become `activity`; callers switched), `internal/gui/settings.go` (no change if T1 added `ReduceTransparency`)

**Interfaces:**
- Produces: `type shadowSpec struct{Y, Blur unit.Dp; Alpha float32}`, and
  `(u *UI) shadowSm() / shadowMd() / shadowLg() shadowSpec`, with alphas per
  appearance as in the spec.
- Produces:
  - `(u *UI) shadow(gtx layout.Context, size image.Point, r unit.Dp, s
    shadowSpec)`: draws the 9-slice behind a shape at the origin;
  - `shadowImage(rPx, blurPx int, alpha float32) *image.NRGBA`, cached in
    `u.shadows` by `(rPx, blurPx, alpha)`.
- Produces: `(u *UI) glass(gtx layout.Context, size image.Point, r unit.Dp,
  base color.NRGBA)`:
  - the panel colour at 92 % (100 % with ReduceTransparency);
  - a 1 dp hairline inside the edge (white 8 % dark / black 6 % light) and
    a 1 dp top highlight.
- Produces:
  - `blurDown(src *image.RGBA) *image.RGBA`: 1/16 box downscale, then two
    3×3 box blurs;
  - `type backdrop struct{…}` with `(b *backdrop) update(src *image.RGBA,
    now time.Time)` (≤ 4 Hz) and `(b *backdrop) op() (paint.ImageOp, bool)`;
  - `(u *UI) videoGlass(gtx, b *backdrop, video, ctl image.Rectangle, r
    unit.Dp)`: the backdrop scaled to `video`, clipped to the `ctl`
    rounded rect, with a `#1C1C1E` 55 % tint (solid 85 % with
    ReduceTransparency).
- Produces: `(u *UI) activity(gtx layout.Context, size unit.Dp, c
  color.NRGBA) layout.Dimensions`: 12 spokes, one turn per second, `loop`
  pacing; a still glyph with Reduce motion.
- Produces: `(u *UI) shimmer(gtx layout.Context, size image.Point, r
  unit.Dp)`: a 1.2 s gradient sweep with `loop` pacing; a flat `colControl`
  with Reduce motion.

- [ ] **Step 1: Write failing tests:**
  - `TestShadowImage_SoftEdge`: size `2·blur+2·r+1` square. Alpha is
    highest at the centre and does not increase moving outward along the
    middle row; the outer pixel is < 5 % of the peak.
  - `TestShadow_CacheKeyedByAlpha`: the same r/blur with two alphas → two
    cache entries. Switching appearance changes the alpha used.
  - `TestBlurDown_SmallAndSmooth`: 1280×720 half black / half white → about
    80×45. Neighbouring pixels across the edge differ by ≤ 64 per channel.
  - `TestBackdrop_RateLimited`: updates 100 ms apart with different
    sources → one rebuild. At 300 ms → rebuilt.
  - `TestGlass_SolidWithReduceTransparency`: headless render (as in
    `TestTheme_TextIsDrawn`); the centre pixel equals the opaque base.
    Without the setting it is a blend (alpha 92 % over bg).
  - `TestActivity_StillWithReduceMotion`: no pending frame after one frame.
  - `TestActivity_LoopsAt66ms`: motion on → a frame is requested ≥ 60 ms
    ahead.
- [ ] **Step 2: Run.** Expected: FAIL.
- [ ] **Step 3: Implement.** The shadow pre-blur is three box blurs on the
  alpha mask, the cheap Gaussian approximation. The 9-slice uses 4 corners
  at 1:1, edges stretched along one axis, and the centre stretched. Every
  spinner call site switches to `activity`.
- [ ] **Step 4: Run** the tests and the full suite. Expected: PASS.
- [ ] **Step 5: Commit** `Stage 7b: materials (shadows, glass, video blur, activity, shimmer)`.

### Task 4: Line icon set

**Files:**
- Create: `internal/gui/icons.go`, `internal/gui/icons_test.go`
- Modify: `internal/gui/tokens.go` (Material icon vars removed), `kit.go` (`BtnOpts.Icon`, `IconOpts`, `iconBtn` take `*Icon`), every caller of `ic*.Layout`, `go.mod`/`go.sum` (drop `x/exp/shiny`)

**Interfaces:**
- Produces: `type Icon struct{Name string; draw, fill func(p *pen)}`. The
  `pen` draws on a 24-unit grid scaled to the size, with:
  - `line(x1,y1,x2,y2)`, `poly(pts ...float32)`, `rrect(x,y,w,h,r)`;
  - `circle(cx,cy,r)`, `arc(cx,cy,r,a0,a1)`, `dot(cx,cy,r)` (filled);
  - stroke 1.6 units; round ends drawn as dots when Gio's stroke has none;
  - bounds tracking.
- Produces: `(u *UI) icon(gtx layout.Context, ic *Icon, size unit.Dp, c
  color.NRGBA, filled bool) layout.Dimensions`.
- Produces the vars below. Names stage 7 already used keep the same name;
  the type changes.
  - *Navigation and windows:* `icCamera`, `icGrid`, `icList`, `icBack`,
    `icSidebar`, `icInspector`, `icExpand`, `icFullscreen`,
    `icFullscreenExit`, `icSwap`.
  - *Arrows:* `icChevronLeft/Right/Up/Down`, `icDropDown` (chevron up+down,
    for pop-up buttons).
  - *Actions:* `icClose`, `icCheck`, `icRefresh`, `icRestart`, `icSearch`,
    `icMore`, `icSnapshot`.
  - *Account and app:* `icAccount`, `icLogout`, `icSettings`, `icKeyboard`,
    `icHelp`, `icInfo`, `icTune`.
  - *Playback and sound:* `icPlay`, `icPause`, `icStop`, `icReplay`,
    `icVolumeUp`, `icVolumeOff`.
  - *Events and status:* `icBell`, `icPerson`, `icMotion`, `icLive`,
    `icOffline`, `icOnline`, `icWarning`, `icSchedule`.
  - *Camera controls:* `icShow`, `icHide`, `icPrivacy`, `icPTZ`, `icLED`,
    `icNight`.
  - *Preferences:* `icAppearance`, `icPalette`, `icTextSize`.
  - *Window:* `icPanel` (alias of `icInspector`).

- [ ] **Step 1: Write failing tests:**
  - `TestIcons_AllInsideGrid`: every icon's recorded bounds (stroke
    included) lie within [1, 23] units.
  - `TestIcons_DrawSomething`: each draws non-transparent pixels at 24 px
    (headless).
  - `TestIcons_FilledDiffers`: `icBell`, `icCamera`, `icPerson`,
    `icSettings` and `icLive` have fill variants with more painted pixels
    than the line variants.
  - `TestIcons_UniqueNames`.

  A screenshot test `TestShot_Icons` writes `icons.png` (a contact sheet in
  both appearances) when `TAPO_SCREENSHOTS=1`.
- [ ] **Step 2: Run.** Expected: FAIL.
- [ ] **Step 3: Implement** the icons in SF Symbols' manner: rounded
  joins, optical centring, 2-unit inner margin. Switch every caller, then
  run `go mod tidy` (offline; it only removes).
- [ ] **Step 4: Look at `icons.png`.** Every glyph must read at 16 and 24 px in both appearances; fix any that don't. Run the full suite plus `make cross`. Expected: PASS, and `grep -rn materialdesign internal/` is empty.
- [ ] **Step 5: Commit** `Stage 7b: own line icon set (Material icons removed)`.

### Task 5: Kit restyle with motion

**Files:**
- Modify: `internal/gui/kit.go`, `internal/gui/kit_controls.go`, `internal/gui/kit_util.go`, `internal/gui/signin.go` (`field`, `checkRow` move to the kit as `textField`, `checkbox`)
- Create: `internal/gui/kit_form.go` (groups and form rows), `internal/gui/kit7b_test.go`

**Interfaces:**
- Produces: `BtnOpts` gains `Large bool`; `Small` stays. Heights are
  28/32/40 with a ≥ 32 dp hit area. Buttons are capsules. Variants:
  - Primary: `colAccent` fill, `colOnAccent` text;
  - Secondary: `colControl`;
  - Ghost: transparent, `colControlHover` on hover;
  - Danger: `colControl` fill with `colError` text, or `colError` fill and
    white text when `Primary` is also set.

  Hover fades in 120 ms (`u.anim(b).Hover`); press scales to 0.97 (snappy).
- Produces: `(u *UI) toolbarGroup(gtx layout.Context, onVideo bool, b
  *backdrop, video image.Rectangle, items ...layout.Widget)
  layout.Dimensions`. It is a capsule: app glass, or video glass when
  `onVideo`.
- Produces: the segmented control:
  - a capsule track in `colControl`;
  - the thumb is `colElevated`-light (dark `#5B5B60`, light white +
    `shadowSm`) and slides with smooth;
  - `Segmented` gains `IconOnly bool`.
- Produces: switch 38×22 (hit 44×32). The track is `colAccent` when on, or
  `colControl` + `colControlEdge` edge when off. The white knob with
  `shadowSm` slides (snappy).
- Produces: `(u *UI) checkbox(gtx, b *widget.Clickable, label string, on
  bool) layout.Dimensions`. The box is 16 dp, radius 4; the tick draws in
  over 150 ms. The label is centred on the box.
- Produces: slider with a 4 dp track:
  - active `colAccent`;
  - inactive `colControlPressed`, ≥ 1.5:1 against `surface` (the stage 7
    invisible-track defect);
  - an 18 dp white knob with `shadowSm`.
- Produces: `(u *UI) textField(gtx, e *widget.Editor, hint string, o
  FieldOpts{Large, Password bool; Reveal *widget.Clickable})`. Radius 10,
  `colControl` fill, a `colControlEdge` 1 dp edge, and a 3 dp `colFocus`
  glow when focused. It sets `typingNext` as stage 7's `field` did.
- Produces: `(u *UI) popupButton(gtx, b *widget.Clickable, label string, ic
  *Icon) layout.Dimensions`: a capsule with `icDropDown` trailing.
- Produces: the focus ring settles from 8 dp outside to 3 dp in 180 ms
  (`u.anim(tag).Focus`), in `colFocus`, with radius = control radius +
  outset.
- Produces: `(u *UI) group(gtx layout.Context, rows ...layout.Widget)
  layout.Dimensions` (inset-grouped: `colSurface`, radius 12, hairlines
  inset 12 between rows) and `(u *UI) formRow(gtx, title, desc string,
  control layout.Widget) layout.Dimensions` (label left, control right,
  min height 44).
- Produces: the badge is a red capsule (`colError` fill, white `small`
  text) that pops (bouncy scale 1.2 → 1) when its number changes.
  `statusChip` gets a dot with an optional pulse (`loop`; off with Reduce
  motion or when `onVideo`).
- Produces: the type scale from the spec replaces stage 7's: `tsLargeTitle,
  tsTitle, tsHeadline, tsBody, tsCallout, tsCaption, tsSmall`. Old names
  are migrated as follows:

  | Stage 7 | Stage 7b |
  |---|---|
  | display | largeTitle |
  | title | title |
  | subtitle | headline |
  | label | callout |
  | caption | caption |

- [ ] **Step 1: Write failing tests** (`kit7b_test.go`):
  - `TestButton_HoverFades`: motion on. Hover at t0 gives a fill alpha
    between the rest and hover values at t0+60 ms, and the hover value at
    t0+200 ms.
  - `TestButton_PressScales`: the press scale is < 1 after one frame
    pressed.
  - `TestSegmented_ThumbSlides`: motion on. The thumb's x at 60 ms lies
    strictly between the old and new segment; at 600 ms it is the new one.
    Reduce motion → the new one on the first frame.
  - `TestSwitch_KnobSlides`: same pattern.
  - `TestSlider_InactiveTrackVisible`: contrast(inactive track, colSurface)
    ≥ 1.5 in both appearances.
  - `TestCheckbox_LabelCentred`: the label's vertical centre equals the
    box's ±1 px (semantic bounds).
  - `TestFocusRing_SettlesInward`: the outset is ~8 dp at 0 ms and 3 dp at
    300 ms.
  - `TestGroup_HairlinesBetweenRows`: 3 rows → 2 hairlines (record the
    paint ops through a test hook counting `separator` fills).
  - `TestButton_CapsuleHeights`: 28/32/40 for small, regular and large.
  - `TestBadge_PopsOnChange`.
- [ ] **Step 2: Run.** Expected: FAIL.
- [ ] **Step 3: Implement.** Adapt stage 7's kit tests where only the look
  changed (sizes and colours); each adapted assertion keeps its intent.
  Ledger any test whose intent changes.
- [ ] **Step 4: Run** the full suite and `make cross`. Expected: PASS.
- [ ] **Step 5: Commit** `Stage 7b: kit restyle with motion (buttons, segmented, switch, checkbox, slider, fields, groups, focus)`.

### Task 6: Menus, context menus, dialogs, sheets, toasts, tooltips

**Files:**
- Modify: `internal/gui/kit_overlays.go`, `internal/gui/kit_tooltip.go`
- Create: `internal/gui/kit_context.go`, `internal/gui/overlays7b_test.go`

**Interfaces:**
- Produces: `MenuItem` gains `Icon *Icon`, `Shortcut string`, `Separator
  bool` and `Danger bool`.
- Produces: menus are app glass on `colElevated`, radius 12, with
  `shadowLg`. Rows are 28 dp with a 4 dp-inset rounded highlight
  (`colAccent` fill, `colOnAccent` text on hover or focus); shortcuts are
  right-aligned in `colTextSecondary`. A menu opens with a fade and a
  scale from 0.96 at its anchor (snappy), and closes with a 120 ms fade.
  While closing it is a *ghost*: re-laid with `gtx.Disabled()` inside
  `pointer.PassOp`, so clicks reach what is under it.
- Produces: `(u *UI) contextMenu(gtx layout.Context, tag event.Tag, area
  image.Point, items func() []MenuItem, pick func(i int))`. A secondary
  press inside `area` opens the menu at the pointer. `Shift+F10` or the
  context-menu key opens it when `tag` has focus, at the area's
  bottom-left. `menuState` gains `at image.Point` (point anchor) besides
  `owner`.
- Produces: the dialog is a macOS alert:
  - width 320 (260 below 400 dp), radius 16, `colElevated`, `shadowLg`;
  - a 48 dp app mark, then the title (`tsTitle`, centred), then the text
    (centred);
  - up to 2 equal-width capsule buttons side by side (stacked below
    300 dp); the default button is `colAccent`, or the `colError` fill
    when `Danger`.

  The scrim is black 35 % dark / 20 % light and fades. The panel scales
  from 0.94 with bouncy and fades in; its exit is a 120 ms fade (ghost).
- Produces: `sheet` slides in and out with smooth (side: from the right;
  bottom: from below) and stays drawn as a ghost until off-screen. When
  opened from the keyboard, focus goes to the sheet's first control
  (caller-given `firstTag`); closing returns focus to the opener. The new
  signature is `sheet(gtx, side, st *sheetState, firstTag event.Tag, w
  layout.Widget)`, where `sheetState` holds the open spring, the scrim
  `tapArea`, the panel tag and the opener.
- Produces: the toast is a bottom-centre HUD capsule (app glass on
  `colElevated`, `shadowMd`) with an icon (`icCheck`, or `icWarning` for
  errors). It rises 12 dp and fades in, and fades out at its end.
- Produces: the tooltip is a radius 6 bubble on `colElevated` with
  `shadowSm` and `tsCaption` text, clamped inside the window with an 8 dp
  margin.

- [ ] **Step 1: Write failing tests:**
  - `TestMenu_OpensWithFadeAndScale`: motion on; the opacity is < 1 at
    30 ms and 1 by 300 ms.
  - `TestMenu_ClosingGhostPassesClicks`: pick an item, then click a button
    under the fading menu at 40 ms → the button gets the click.
  - `TestMenu_RapidToggleEndsClosed`: open/close/open/close within 50 ms →
    closed after settling, nothing drawn.
  - `TestMenu_ShortcutShown`: an item with `Shortcut:"S"` → the recorded
    texts include "S".
  - `TestContextMenu_RightClickOpensAtPointer`: the menu's top-left is
    within 4 px of the pointer (flipped when near the edge).
  - `TestContextMenu_ShiftF10OnFocused`.
  - `TestDialog_ButtonsEqualWidth`.
  - `TestDialog_ScalesInAndFadesOut`: motion on.
  - `TestSheet_SlidesOutAndTakesNoInput`: after close, the sheet is still
    drawn at 100 ms, offset > 0. A click at its old place reaches the
    video. It is gone by 600 ms.
  - `TestSheet_FocusMovesInAndBack`: keyboard open → focus on `firstTag`;
    `Esc` → focus back on the opener.
  - `TestTooltip_ClampedToWindow`: the tooltip of a button at the
    top-right corner lies within the window.
  - `TestToast_HUDBottomCentre`.
  - `TestAppearance_SwitchRecoloursOpenMenu`: with the menu open, switch
    to light → the menu fill on the next frame is the light `elevated`
    (paint op colour probe).
- [ ] **Step 2: Run.** Expected: FAIL.
- [ ] **Step 3: Implement.** Switch the stage 7 menu, dialog and sheet
  callers to the new signatures. The camera view's sheets get their
  `firstTag` (the inspector's segmented control).
- [ ] **Step 4: Run** the full suite. Expected: PASS.
- [ ] **Step 5: Commit** `Stage 7b: overlays (menus, context menus, alerts, sliding sheets, HUD toasts, clamped tooltips)`.

### Task 7: Shell — floating sidebar, toolbar, screen transitions

**Files:**
- Create: `internal/gui/sidebar.go`, `internal/gui/toolbar.go`, `internal/gui/shell7b_test.go`
- Modify: `internal/gui/shell.go` (rail, bottom bar and navItem removed; `layoutShell` rebuilt), `internal/gui/nav.go` (transitions on `setScreen`/`Back`), `internal/gui/settings.go`, `internal/gui/live.go` / `events.go` / `settingsview.go` (their headers call `toolbar`), stage 7 tests that used `navRects`/the rail/the bottom bar

**Interfaces:**
- Produces: `sidebarState`, holding:
  - the width, with a drag on the edge;
  - the highlight springs (y and h);
  - the open spring and the overlay scrim;
  - the list;
  - buttons for Live and Events, plus per-camera buttons in a map;
  - the account button.
- Produces: `(u *UI) layoutSidebar(gtx layout.Context) layout.Dimensions`,
  `(u *UI) sidebarShown() bool`, `(u *UI) sidebarDocked() bool` (shown,
  window ≥ 1000 dp, not the camera view's overlay case) and `(u *UI)
  toggleSidebar()`.
- Produces: settings:
  - `SidebarW int` (200–320, default 232);
  - `HideSidebar bool` (library screens);
  - `SidebarInCamera bool` (shown in the camera view; default false);
  - stage 7's `HideCamList` is no longer read; the JSON key is ignored.
- Produces: `(u *UI) toolbar(gtx layout.Context, t Toolbar)
  layout.Dimensions` with `Toolbar{Title, Subtitle string; Back
  *widget.Clickable; Trailing layout.Widget}`.
  - Height 52; title `tsTitle`, subtitle `tsCaption`.
  - The sidebar button is leading when the sidebar is hidden.
  - `(u *UI) scrollEdge(gtx, y int)` draws the fading edge when the
    content is scrolled.
- Produces: `u.trans` with kinds `transRise` (destinations), `transPush`
  (into a detail screen) and `transPop` (Back), plus `(u *UI)
  transform(gtx) (opacity float32, offset image.Point)`. They are applied
  around the content in `layoutShell`, and instant with Reduce motion.
- Produces: the sidebar rows:
  - *Library:* Live, Events with the unseen badge;
  - *Cameras:* a status dot + name per camera;
    - click: `OpenCamera`;
    - right-click: `contextMenu` with Open, Show in grid, Info.
  - *Footer:* the account (an initial avatar in `colAccent`, the email
    ellipsized). Its menu: "Preferences…" (`Ctrl+,`), "Keyboard shortcuts"
    (`?`), "Sign out".
- Produces: keys: `Ctrl+\` (`toggleSidebar`), `Ctrl+,` (Settings; T12
  turns it into the panel); `Esc` closes the overlay sidebar first.

- [ ] **Step 1: Write failing tests** (`shell7b_test.go`):
  - `TestSidebar_DockedAt1000OverlayBelow`: at 1280 the content starts at
    x ≥ 248 dp. At 900 the sidebar is hidden and the content starts at 0;
    the toolbar's sidebar button slides it over the content with a scrim,
    and `Esc` closes it.
  - `TestSidebar_ToggleRemembered`: `Ctrl+\` saves `HideSidebar`, which
    survives `LoadSettings`.
  - `TestSidebar_CameraRowOpensCamera` and
    `TestSidebar_RightClickCameraMenu` (Open, Show in grid, Info; "Info"
    opens the camera with the Info tab).
  - `TestSidebar_HighlightSlides`: motion on; between Live and Events the
    highlight y is mid-way at 60 ms.
  - `TestSidebar_ResizeByDrag`: dragging the edge to +200 dp clamps at 320
    and persists. To −200 it clamps at 200.
  - `TestSidebar_CameraViewStartsHidden`: `OpenCamera` at 1280×800 → video
    width 1280 (with the inspector closed). `Ctrl+\` shows the sidebar and
    saves `SidebarInCamera`.
  - `TestSidebar_RapidToggleEndsInLastState`.
  - `TestSidebar_LongNamesEllipsize`: a 60-character camera name and email
    → the text bounds fit inside the sidebar width.
  - `TestShell_NoBottomBar`: at 400×700 nothing is reserved at the bottom;
    Live and Events are reachable through the sidebar button.
  - `TestTransition_PushAndPop`: motion on. `OpenCamera` → the content
    offset x > 0 at 30 ms and 0 at 500 ms. `Back` → offset x < 0 at 30 ms.
  - `TestToolbar_TitleSubtitle`.
  - `TestShell_AccountMenuItems`.
  - `TestShell_CtrlCommaOpensSettings`.
- [ ] **Step 2: Run.** Expected: FAIL.
- [ ] **Step 3: Implement.** Remove `rail`, `bottomBar` and `navItem`.
  `navRects` becomes the sidebar rows' rectangles for tests. The selection
  highlight is laid out with `op.Record`: first measure the rows, then
  draw the highlight, then replay the rows. Adapt the stage 7 shell, nav
  and layout tests to the sidebar, keeping each test's intent; ledger any
  whose intent changes.
- [ ] **Step 4: Run** the full suite, `make cross` and `make gui
  gui-windows`. Expected: PASS. Then screenshots of Live and Events at 400,
  800 and 1280 in both appearances. Look at them, and send the user one
  dark and one light shot (`SendUserFile`) as a progress check.
- [ ] **Step 5: Commit** `Stage 7b: floating sidebar with cameras, unified toolbar, screen transitions`.

### Task 8: Live — toolbar, search, tiles, recent carousel

**Files:**
- Modify: `internal/gui/live.go`, `internal/gui/recent.go`, `internal/gui/sidebar.go` (filter), `internal/gui/imgcache.go` (greyscale cache)
- Create: `internal/gui/live7b_test.go`

**Interfaces:**
- Produces: `u.search widget.Editor` and `(u *UI) cameraMatches(name string)
  bool` (case-insensitive substring; empty matches all). It filters the
  tiles and the sidebar Cameras list. `Ctrl+F` focuses the field;
  `Esc` in it clears it, then a second `Esc` leaves it.
- Produces: the Live toolbar:
  - "Live", with the subtitle "10 cameras · 9 online";
  - trailing: search (200 dp; below 700 dp a search icon button that
    expands it over the title), [Cameras | Grid] (icons + labels
    ≥ 800 dp, icon-only below), and Refresh.
- Produces: tiles:
  - radius 12;
  - the picture cross-fades over 300 ms when a new snapshot arrives;
  - `shimmer` while there is no picture;
  - offline: greyscale picture (`grayOf(img *image.RGBA) *image.RGBA`,
    cached per source pointer) with an "Offline · since 00:49" glass pill
    and `icOffline`;
  - online: a glass pill at the bottom-left with the name, "● Live" (pulse)
    and, when the picture is over 1 min old, "2 min ago";
  - hover lifts (scale 1.015, `shadowMd`, smooth); press 0.985;
  - right-click: the camera context menu (shared with the sidebar).
- Produces: the recent strip:
  - edge fades (24 dp, `colBg` → transparent) on whichever side has more
    content;
  - glass chevron buttons on hover, each scrolling one page;
  - cards radius 12 with a glass kind pill (icon + word in its colour).

- [ ] **Step 1: Write failing tests:**
  - `TestLive_SearchFilters`: typing "pad" → only the Padest tile and
    sidebar row.
  - `TestLive_SearchEscClears`.
  - `TestLive_CtrlFFocusesSearch`.
  - `TestLive_SearchNoMatch`: the empty state "No cameras match “zzz”".
  - `TestTile_StatusPill`: "Live" for online; "Offline · since" for
    offline.
  - `TestTile_PictureAgeAfterMinute`: a picture 3 min old → "3 min ago".
  - `TestTile_OfflineGrayscale`: the drawn source has R=G=B on sampled
    pixels.
  - `TestTile_CrossfadeOnNewPicture`: motion on; both the old and new ops
    are drawn at 100 ms, only the new one at 500 ms.
  - `TestTile_HoverLift`: motion on; scale > 1 after hovering 400 ms.
  - `TestTile_LongNameEllipsizes`.
  - `TestRecent_EdgeFades`: at scroll start there is no left fade and
    there is a right fade.
  - `TestRecent_ArrowScrollsPage`.
  - `TestLive_SubtitleFitsAt400`: the full "10 cameras · 9 online" is
    recorded untruncated at 400 dp.
- [ ] **Step 2: Run.** Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the full suite. Expected: PASS.
- [ ] **Step 5: Commit** `Stage 7b: Live — search, glass tile pills, greyscale offline, carousel`.

### Task 9: Grid — header-less cells, name pills, animated layout

**Files:**
- Modify: `internal/gui/grid.go`
- Create: `internal/gui/grid7b_test.go`

**Interfaces:**
- Produces: cells have radius 12 and 6 dp gaps, and the video fills the
  cell, letterboxed in black. `gridHeadDp` is removed.
- Produces: the name pill (video glass, bottom-left) holds a status dot,
  the name and a chevron menu button. It is shown while the cell is
  hovered or keyboard-focused, or the cell has no video, and fades out 3 s
  after the pointer leaves.
- Produces: the cell menu (pill button and right-click): Open camera, Swap
  with…, Remove from grid. Remove empties the cell, as stage 7's empty-cell
  picker does.
- Produces: `cellAnim` per camera: x/y/w/h springs (smooth) toward the
  layout rect. It snaps on first appearance and animates layout changes
  (1/4/9) and swaps. A dragged cell follows the pointer, scaled 1.03 with
  `shadowLg`; the drop target has a `colFocus` ring.
- Produces: the [1 | 4 | 9] segmented control sits in the Live toolbar in
  Grid.

- [ ] **Step 1: Write failing tests:**
  - `TestGrid_NoHeaderStrip`: at 1280×800 with the sidebar hidden, layout
    4 → each cell's video rect height equals the cell height (16:9 cells
    letterbox horizontally).
  - `TestGrid_PillFadesAfterLeave`: motion on; visible while hovered,
    still at 2.9 s after leaving, fading at 3.1 s, gone at 3.5 s.
  - `TestGrid_PillMenu` and `TestGrid_RightClickMenu`.
  - `TestGrid_LayoutChangeAnimates`: motion on; 4→9, and at 60 ms a cell's
    rect is strictly between the old and new.
  - `TestGrid_SwapAnimates`.
  - `TestGrid_RemoveFromGrid`.
- [ ] **Step 2: Run.** Expected: FAIL.
- [ ] **Step 3: Implement.** Adapt stage 7's grid tests (origins, header
  strip, cell menus) and ledger any intent change.
- [ ] **Step 4: Run** the full suite. Expected: PASS.
- [ ] **Step 5: Commit** `Stage 7b: grid — full-height cells, auto-hiding name pills, animated layout and swaps`.

### Task 10: Camera view — glass capsules, PTZ pad, inspector, HUD

**Files:**
- Modify: `internal/gui/camera.go`, `internal/gui/overlay.go`, `internal/gui/ptz.go`, `internal/gui/panel.go`, `internal/gui/controls.go`, `internal/gui/info.go`
- Delete: `internal/gui/camlist.go` (git rm; its tests adapted or removed with a ledger line)
- Create: `internal/gui/camera7b_test.go`

**Interfaces:**
- Produces: `cameraLayout` drops the list column and drawer. The inspector
  is:
  - beside the video at ≥ 1100 dp (window minus sidebar);
  - floating over the video at 600–1099;
  - a bottom sheet below 600.

  It is a floating glass panel: inset 8, radius 16, width 320.
- Produces: the overlay:
  - *top-left capsule:* Back · name · status;
  - *top-right capsule:* Cameras (when the sidebar is hidden; toggles it) ·
    Inspector;
  - *bottom-centre capsule:* [HD | SD] · volume (icon + slider; slider
    hidden below 480 dp) · Listen · Snapshot · Pan & tilt (when supported)
    · Fullscreen.

  All three use `toolbarGroup(onVideo=true)` with the camera's `backdrop`.
  The backdrop updates only while the overlay is visible. Hiding fades
  (180 ms) and drifts 6 dp toward its edge.
- Produces: the PTZ pad (`u.cam.pad bool`, toggled by the capsule button
  or `P`) is a 120 dp round glass ring at the bottom-right with four
  chevrons and stage 7's hold/tap logic (`ptzButton`). The edge arrows are
  removed, and arrow keys work as before.
- Produces: the inspector header is a segmented control [Controls | Pan &
  tilt | Events | Info] plus a close button; its content uses
  `group`/`formRow`. Opening and closing slide (smooth).
- Produces: `[`/`]` show a HUD capsule with the camera name at the top
  centre for 1.2 s.
- Produces: a camera switch cross-fades. The old camera's last frame stays,
  dimmed, with `activity`, until the new feed's first frame, which fades
  in over 250 ms.

- [ ] **Step 1: Write failing tests:**
  - `TestCamera_NoCameraList`: at 1280×800 with the sidebar hidden and the
    inspector closed, `videoRect` width = 1280.
  - `TestCamera_CamerasButtonShowsSidebar`.
  - `TestCamera_ControlsFadeAndDrift`: motion on; after the hide timeout
    the opacity falls and the offset rises toward 6 dp.
  - `TestCamera_BottomCapsuleCentred`.
  - `TestCamera_BackdropOnlyWhenVisible`.
  - `TestCamera_ReduceTransparencySolid`.
  - `TestPTZPad_HoldAndTap`: stage 7's PTZ hold/tap expectations, on the
    pad.
  - `TestPTZPad_PKeyToggles`.
  - `TestInspector_Placement`: beside at 1280 (video shrinks by 336 dp),
    floating at 900 (video width unchanged), sheet at 400.
  - `TestInspector_SegmentedKeys`.
  - `TestCamera_BracketHUD`.
  - `TestCamera_SwitchCrossfade`.
- [ ] **Step 2: Run.** Expected: FAIL.
- [ ] **Step 3: Implement.** Adapt stage 7's camera, overlay, PTZ, panel
  and fullscreen tests (video rects, the list's removal). Ledger each
  intent change. The `P` key joins the shortcut sheet and the README.
- [ ] **Step 4: Run** the full suite, then `make cross` and `make gui
  gui-windows`. Expected: PASS.
- [ ] **Step 5: Commit** `Stage 7b: camera view — glass capsules over blurred video, PTZ pad, floating inspector, HUD`.

### Task 11: Events — Mail-style list and glass transport

**Files:**
- Modify: `internal/gui/events.go`, `internal/gui/eventplayer.go`
- Create: `internal/gui/events7b_test.go`

**Interfaces:**
- Produces: the toolbar has "Events", the count subtitle ("30 events"), a
  segmented [All | Person | Motion] (replacing the chips, same
  `setEventKind`) and a camera `popupButton` (same menu as stage 7).
- Produces: list rows hold:
  - a 96×54 thumbnail, radius 8, `shimmer` while loading;
  - the kind icon + word in `colPerson`/`colMotion`;
  - the camera (`tsBody`);
  - the time at the top right (`tsCaption`).

  Sticky date headers. The selection highlight (`colAccent` fill,
  `colOnAccent` text) slides between rows with smooth. Right-click on a
  row: Play, Open live view.
- Produces: detail:
  - the video at radius 12;
  - a glass transport over its bottom: play/pause, elapsed, scrubber,
    total. The scrubber keeps stage 7's drag-and-release seeking;
  - a metadata `group` below (Camera, Time, Kind) and "Open live view".

- [ ] **Step 1: Write failing tests:**
  - `TestEvents_SegmentedFilter`: clicks and arrow keys change the kind,
    as the chips did.
  - `TestEvents_StickyHeader`: after scrolling past the Today rows,
    "Yesterday" is drawn at the list's top y.
  - `TestEvents_TimeTopRight`.
  - `TestEvents_SelectionSlides`: motion on.
  - `TestEvents_RowContextMenu`.
  - `TestEventDetail_TransportInsideVideo`.
  - `TestEventDetail_Metadata`.
- [ ] **Step 2: Run.** Expected: FAIL.
- [ ] **Step 3: Implement.** Adapt stage 7's events and player tests;
  ledger any intent changes.
- [ ] **Step 4: Run** the full suite. Expected: PASS.
- [ ] **Step 5: Commit** `Stage 7b: events — Mail-style list, sticky dates, glass transport`.

### Task 12: Preferences panel

**Files:**
- Create: `internal/gui/prefs.go`, `internal/gui/prefs_test.go`
- Modify: `internal/gui/settingsview.go` (its controls move into prefs tabs; the file is removed when empty), `internal/gui/nav.go` (`ScreenSettings` and `DestSettings` removed; `ShowSettings()` opens the panel), `internal/gui/shell.go` (keys), `internal/gui/ui.go` (layer order: screen → prefs → menu → dialog → toast), `internal/gui/kit_overlays.go` (`modal()` also true while Preferences is open)

**Interfaces:**
- Produces: `prefsState{open spring; tab int; tabs [6]widget.Clickable; …stage 7 settings controls}`, `(u *UI) openPrefs(tab int)` and `(u *UI) closePrefs()`. The tabs are `prefsGeneral`, `prefsAppearance`, `prefsVideo`, `prefsNotifications`, `prefsAccount` and `prefsAbout`. `ShowSettings()` = `openPrefs(prefsGeneral)`.
- Produces: the panel:
  - centred, 680 × min(600, window − 48), radius 16, `colElevated`,
    `shadowLg`, over a fading scrim;
  - it fills the window below 720 dp;
  - a tab toolbar of icon (24) + label (`tsCaption`) buttons with a
    sliding selection capsule;
  - the content in `group`/`formRow`;
  - `Esc` closes it and returns focus. `Ctrl+,`, `Ctrl+3` and the account
    menu open it.
- Produces: what each tab holds:

  | Tab | Contents |
  |---|---|
  | General | Default live view; Keep video controls visible; Single-key shortcuts |
  | Appearance | System/Light/Dark as three 80×52 window previews; accent swatches (System + 9, 20 dp circles, selected ring, tooltips with names); Text size; Reduce motion; Reduce transparency |
  | Video | Quality for new cameras; Listening volume; FFmpeg path |
  | Notifications | Alerts per camera; Send a test notification |
  | Account | Email; Sign out (confirm dialog as stage 7) |
  | About | App mark, name, version, FFmpeg path |

- [ ] **Step 1: Write failing tests:**
  - `TestPrefs_OpenKeys`: `Ctrl+,`, `Ctrl+3` and the account-menu item
    each open the panel.
  - `TestPrefs_EscClosesFocusReturns`.
  - `TestPrefs_SixTabsKeys`: arrows move between tabs when the tab bar has
    focus.
  - `TestPrefs_AppearanceLight`: clicking the Light preview → `colBg` is
    light on the next frame and `Appearance == "light"` is saved.
  - `TestPrefs_AccentSwatchSaves`.
  - `TestPrefs_ReduceTransparencySaves`.
  - `TestPrefs_FullWindowBelow720`.
  - `TestPrefs_EveryStage7SettingPresent`: walking all tabs records the
    text of every stage 7 setting:
    - alerts per camera, "Send a test notification";
    - quality, "Keep video controls visible", "Listening volume";
    - "Text size", "Reduce motion", single keys;
    - "Sign out", the FFmpeg path, the version.
  - `TestPrefs_ScreenTakesNoInputWhileOpen`.
- [ ] **Step 2: Run.** Expected: FAIL.
- [ ] **Step 3: Implement.** Remove `ScreenSettings`/`DestSettings` and
  adapt their stage 7 tests (`Back` from Settings is now `Esc` closing the
  panel). Ledger each intent change.
- [ ] **Step 4: Run** the full suite. Expected: PASS.
- [ ] **Step 5: Commit** `Stage 7b: Preferences panel with Appearance tab`.

### Task 13: Sign-in and status screens

**Files:**
- Modify: `internal/gui/signin.go`, `internal/gui/kit_util.go` (`appMark` becomes the app icon: a rounded square with an accent gradient and `icCamera`), `internal/gui/offline.go`, `internal/gui/noffmpeg.go`, `internal/gui/ui.go` (`layoutStarting`)
- Create: `internal/gui/signin7b_test.go`

**Interfaces:**
- Produces: `(u *UI) ambient(gtx layout.Context)`, a slow accent-tinted
  gradient over `colBg`. Two `LinearGradientOp`s drift on a 20 s loop with
  `loop` pacing; they are still with Reduce motion. It is used only by
  sign-in.
- Produces: the sign-in card:
  - app glass on `colElevated`, `shadowLg`, width 380;
  - a 64 dp app icon, "Welcome to Tapo Viewer" (`tsLargeTitle`) and a
    subtitle;
  - `textField(Large)` for email and password (reveal button);
  - `checkbox` "Stay signed in";
  - a Large Primary button, full width, with `activity` while busy.

  A wrong password shakes the card: x offset `10dp·sin(…)`, 3 cycles,
  300 ms.
- Produces: the starting, offline and no-FFmpeg screens use the new
  `emptyState` with `activity` and the new icons.

- [ ] **Step 1: Write failing tests:**
  - `TestSignIn_ShakesOnError`: motion on; the card offset ≠ 0 at 50 ms
    and 0 at 400 ms.
  - `TestSignIn_AmbientStillWithReduceMotion`: no pending frame.
  - `TestSignIn_AmbientStopsAfterSignIn`: after sign-in, the idle Live
    screen (no tiles loading) has no pending frame beyond the live-dot
    loop.
  - `TestSignIn_LargeFields`: the field height is 40 dp.
  - `TestSignIn_EnterSubmits`: stage 7's behaviour kept.
- [ ] **Step 2: Run.** Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the full suite. Expected: PASS.
- [ ] **Step 5: Commit** `Stage 7b: sign-in with ambient background and shake; status screens`.

### Task 14: Matrix, idle check, screenshots, README, live check

**Files:**
- Modify: `internal/gui/layout_matrix_test.go`, `internal/gui/screens7_test.go` (screens in both appearances), `README.md`
- Create: `internal/gui/idle_test.go`

- [ ] **Step 1: Write failing or new tests:**
  - `TestMatrix_BothAppearances`: the stage 7 matrix (every screen ×
    widths 360/400/600/800/1000/1280/1600/1920 × heights) in dark and
    light: no text outside the window and no overlapping controls (stage 7
    checks).
  - `TestMatrix_LargeTextSmallWindows`: Text size 150 % at 360–600 dp,
    same checks.
  - `TestIdle_NoFramesWhenSettled`: motion on. For Live (with no online
    tiles, so no pulse), Events, Grid with no feeds, and Preferences, once
    settled there is no pending frame. With a Live tile showing "● Live",
    the pending frame is ≥ 60 ms ahead (loop pacing).
- [ ] **Step 2: Run.** Expected: FAIL where a screen still overflows or keeps redrawing; fix it.
- [ ] **Step 3: Screenshots.** Run `TAPO_SCREENSHOTS=1` for every screen in
  light and dark at 400/800/1280/1920, plus `icons.png`, and look at each.
  Fix what looks wrong (alignment, clipping, contrast), with a test where
  the defect is a behaviour.
- [ ] **Step 4: README.** Cover Appearance, Preferences, the sidebar, search,
  right-click menus, the new shortcuts (`Ctrl+,`, `Ctrl+F`, `Ctrl+\`, `P`,
  `Shift+F10`) and Reduce transparency.
- [ ] **Step 5: Live check (read-only, saved session):**
  - Live with real pictures, light and dark;
  - Padest HD in the camera view with glass capsules;
  - the 9 grid;
  - Events with a real clip.

  No camera setting is changed, and no FFmpeg is left running.
- [ ] **Step 6: Run** the full suite, `make cross` and `make gui
  gui-windows`. Expected: PASS.
- [ ] **Step 7: Commit** `Stage 7b: matrix in both appearances, idle check, screenshots, README`.
