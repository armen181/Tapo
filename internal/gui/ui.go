package gui

import (
	"context"
	"image"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/armen181/Tapo/internal/appearance"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/armen181/Tapo/internal/account"
	"github.com/armen181/Tapo/internal/relay"
	"github.com/armen181/Tapo/internal/tapo"
	"github.com/armen181/Tapo/internal/video"
)

// Account is what the GUI needs from internal/account.
type Account interface {
	Status() account.Status
	Restore(ctx context.Context) error
	SignIn(ctx context.Context, email, pass string, remember bool) error
	SignOut() error
	Cameras() []tapo.Device
	Refresh(ctx context.Context) error
	LastEmail() string // the saved session's email, even if expired (keychain read)
}

// Feed is one camera's live picture (internal/video.Feed).
type Feed interface {
	Acquire()
	Release()
	ReleaseNow()
	Frame() *image.RGBA
	Thumbnail() image.Image
	ThumbTime() time.Time
	FrameRate() float64
	Availability() (video.Availability, time.Time)
	Status() video.Status
}

// Feeds gives each camera's feed at a quality.
type Feeds interface {
	Get(d tapo.Device, q relay.Quality) Feed
}

// Deps is everything the UI talks to.
type Deps struct {
	Account       Account
	Feeds         Feeds
	Settings      *Settings
	FFmpegErr     error
	RetryFFmpeg   func() error
	SnapshotDir   string
	Fullscreen    func(on bool)
	SetInvalidate func(func())
	Now           func() time.Time
	Refresher     Refresher                                      // keeps camera pictures fresh; may be nil
	Controls      func() Controls                                // the camera control client (nil when signed out); may be nil
	Listen        Listen                                         // plays a camera's audio; may be nil
	Events        func() Events                                  // cloud events (nil when signed out); may be nil
	NewClip       func(e tapo.Event) Clip                        // a player for an event's clip; may be nil
	Alerts        Alerts                                         // new events while signed in; may be nil
	Notify        func(title, body string, onClick func()) error // a desktop notification; may be nil
	Raise         func()                                         // brings the window to the front; may be nil
	SetTitle      func(string)                                   // sets the window title; may be nil
	CanNotify     func() bool                                    // the system can show notifications; may be nil
	FFmpegPath    func() string                                  // where FFmpeg was found; may be nil
	Version       string                                         // the app's version ("" for a development build)
	Appearance    func(context.Context) appearance.Info          // reads the system's light/dark and accent; may be nil
	OpenFolder    func(path string) error                        // shows a file in the system file manager; may be nil
}

// Refresher refreshes stale camera pictures in the background
// (internal/video.Refresher).
type Refresher interface {
	Start(cams []tapo.Device)
	Stop()
}

// UI holds all app state; Layout draws it. Everything but the background
// tasks runs on the window's goroutine.
type UI struct {
	d  Deps
	th *material.Theme

	mu      sync.Mutex
	results []func()
	pending sync.WaitGroup

	invalidate func()

	screen     Screen
	lastScreen Screen // the screen before this one
	back       Screen
	cameraID   string
	onEnter    map[Screen]func()
	onLeave    map[Screen]func()

	signin        signinForm
	prefs         prefsState // the Preferences panel (prefs.go)
	side          sidebarState
	sidebarAt     image.Point       // where the sidebar is drawn, last frame
	trans         transition        // the screen transition
	transOffset   image.Point       // its content offset, last frame
	navRects      []image.Rectangle // destination targets in window coordinates, last frame (tests)
	contentOrigin image.Point       // where the screen's content starts in the window, last frame
	frameNo       int               // frames drawn (pictures remember when they were last drawn)
	recent        recentView
	set           settingsView
	recordTexts   bool     // tests: keep every text drawn in lastTexts
	lastTexts     []string // the texts drawn last frame (when recordTexts)
	live          liveView
	tileRows      int     // list rows before the first row of tiles
	title         string  // the window title set last
	typing        bool    // an editor had the focus last frame: single-key shortcuts are off
	typingNext    bool    // an editor has the focus this frame
	winW          unit.Dp // the window's width
	cam           cameraView
	grid          gridView
	ff            noFFmpegView
	offline       offlineState
	evs           eventsView
	ev            eventView
	newEvents     int  // events since the Events screen was last opened
	alertsOn      bool // the alert poller runs
	signGen       int  // bumped on sign-out: old polls and notification clicks are ignored
	camFeed       Feed
	camList       widget.List
	cards         map[string]*widget.Clickable
	thumbs        map[string]*imgCache
	tiles         map[string]*tileState // camera tiles\' pictures (imgcache.go)
	fullscreen    bool
	saveGen       uint64        // settings changes (UI goroutine)
	saveMu        sync.Mutex    // serialises background saves
	savedGen      uint64        // newest change written (under saveMu)
	lastList      time.Time     // when the device list was last fetched
	lastDraw      atomic.Int64  // when a frame was last drawn (unix ns), read by the refresher
	acctTail      chan struct{} // the last queued account operation (UI goroutine)
	listing       bool          // a device list refresh is running
	notice        string
	toast         string
	toastUntil    time.Time

	// The kit's interaction state.
	kbd              bool      // focus came from the keyboard: rings show
	pressedThisFrame bool      // a mouse press arrived since the last frame
	lastFocused      event.Tag // the focused tag last frame
	ringTag          event.Tag // the tag whose focus ring was drawn last frame (tests)
	ptrTag           bool      // the window-wide pass-through pointer observer
	expectFocus      event.Tag // a focus the app moved itself (not the keyboard)
	tip              tipState
	menu             menuState
	dlg              dialogState
	refocus          event.Tag // gets the focus on the next frame (a closed menu's owner)
	toastIsErr       bool

	// Appearance (palette.go).
	look          lookKey         // what the colours were last derived from
	lookSet       bool            // look is valid
	lookChecking  bool            // a system appearance read is running
	lookCheckedAt time.Time       // when it was last started
	osLook        appearance.Info // what the system reported last

	anims     map[any]*widgetAnim      // the controls' motion state (motion.go)
	shadows   map[shadowKey]*shadowTex // cached shadow slices (materials.go)
	menuGhost menuGhost                // a closed menu fading out
	dlgGhost  *dialogState             // a closed dialog fading out
	toastFade fade
	lastPtr   image.Point                   // the pointer in window coordinates, last seen
	lastPress image.Point                   // where the last press was, in window coordinates
	scrolls   map[*widget.List]*scrollState // overlay scrollbars, by list
	toastRect image.Rectangle               // the toast, in the window, last frame (tests)
	toastLift int                           // extra room under the toast this frame (camera controls)
	snap      snapCard                      // the snapshot card
	tileRects map[string]tileRect           // where tiles were drawn (a camera zooms out of its tile)
	unfocused bool                          // the window isn't focused: selections go neutral
	sawFocus  bool                          // the system has reported the window focused
	switcher  switcherState                 // the quick switcher (Ctrl+K)
	stopCtx   context.Context               // cancelled by Stop: background reads end with the app
	stop      context.CancelFunc
	winSize   image.Point // the window, in pixels

	testLayout func(gtx layout.Context) layout.Dimensions // tests only: drawn instead of the screen
}

// NewUI builds the UI; call Start to begin.
func NewUI(d Deps) *UI {
	if d.Now == nil {
		d.Now = time.Now
	}
	stopCtx, stop := context.WithCancel(context.Background())
	if d.Settings == nil {
		d.Settings = LoadSettings("")
	}
	if d.SnapshotDir == "" {
		home, _ := os.UserHomeDir()
		d.SnapshotDir = picturesDir(runtime.GOOS, home, os.ReadFile, os.Getenv)
	}
	u := &UI{d: d, th: newTheme(), onEnter: map[Screen]func(){}, onLeave: map[Screen]func(){}, stopCtx: stopCtx, stop: stop}
	u.signin.init()
	u.live.search.SingleLine = true
	u.onEnter[ScreenSignIn] = func() {
		u.signin.focused = false // focus again each time
		u.forgetEvents()         // the next account mustn't see this one's
	}
	u.connectRefresher()
	u.initCameras()
	u.initCamera()
	u.initGrid()
	u.initEvents()
	return u
}

// Screen is the current screen.
func (u *UI) Screen() Screen { return u.screen }

// Layout draws the whole window.
func (u *UI) Layout(gtx layout.Context) layout.Dimensions {
	gtx.Metric = u.scaled(gtx.Metric)
	u.winW = widthDp(gtx)
	u.winSize = gtx.Constraints.Max
	u.lastDraw.Store(u.d.Now().UnixNano())
	u.frameNo++
	u.applyPending()
	u.applyAppearance()
	u.beginInput(gtx)
	u.shellKeys(gtx)
	u.searchKeys(gtx)
	u.handleKeys(gtx)
	fill(gtx, colBg)
	screen := gtx
	if u.modal() {
		screen = gtx.Disabled() // a dialog is open: the screen takes no input
	}
	u.layoutScreen(screen)
	if u.prefs.open && u.dlg.d != nil {
		u.layoutPrefs(gtx.Disabled()) // a dialog over Preferences: it waits too
	} else {
		u.layoutPrefs(gtx)
	}
	u.dropOrphanMenu()
	u.layoutMenuCatcher(gtx)
	u.layoutDialog(gtx)
	u.layoutSwitcher(gtx)
	// After the screen and any dialog: a focused control (tabs, slider,
	// menu, a dialog's field) takes its own keys first; Gio gives each key
	// to the first who asks. Never while a dialog is open.
	switch {
	case u.modal():
	case u.screen == ScreenCamera:
		u.cameraKeys(gtx)
		u.zoomKeys(gtx)
	case u.screen == ScreenEvent, u.screen == ScreenEvents && u.ev.clip != nil:
		u.playerKeys(gtx)
	}
	if !u.modal() && (u.screen == ScreenEvent || u.screen == ScreenEvents) {
		u.eventStepKeys(gtx)
	}
	u.layoutToast(gtx)
	u.endInput(gtx)
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

func (u *UI) layoutScreen(gtx layout.Context) {
	if u.testLayout != nil {
		u.testLayout(gtx)
		return
	}
	switch u.screen {
	case ScreenStarting:
		u.layoutStarting(gtx)
	case ScreenSignIn:
		u.layoutSignIn(gtx)
	case ScreenNoFFmpeg:
		u.layoutNoFFmpeg(gtx)
	case ScreenOffline:
		u.layoutOffline(gtx)
	default:
		u.layoutMain(gtx)
	}
}

func (u *UI) handleKeys(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			u.escape()
		}
	}
}

// cameraKeyNames are the camera view's single-key shortcuts.
var cameraKeyNames = []key.Name{"F", "M", "S", "Q", "I", "P", "[", "]", "1", "2", "3", "4", "5", "6", "7", "8", "9",
	key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow}

// cameraKeyFilters and cameraArrows are made once (cameraKeys runs every frame).
var (
	cameraKeyFilters = func() []event.Filter {
		fs := make([]event.Filter, len(cameraKeyNames))
		for i, n := range cameraKeyNames {
			fs[i] = key.Filter{Name: n}
		}
		return fs
	}()
	cameraArrows = map[key.Name]int{key.NameLeftArrow: dirLeft, key.NameRightArrow: dirRight, key.NameUpArrow: dirUp, key.NameDownArrow: dirDown}
)

// cameraKeys: arrows pan/tilt (held), 1–9 saved positions, F fullscreen,
// M listen, S snapshot, Q quality, I panel, [ and ] previous/next camera.
func (u *UI) cameraKeys(gtx layout.Context) {
	fs, arrow := cameraKeyFilters, cameraArrows
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			return
		}
		e, ok := ev.(key.Event)
		if !ok {
			continue
		}
		if dir, isArrow := arrow[e.Name]; isArrow {
			if e.State == key.Release {
				u.ptzUpdate(dir, false) // a release always stops
				continue
			}
			if u.singleKeysOn() && u.ptzVisible() {
				u.pointerMoved()
				u.ptzUpdate(dir, true)
			}
			continue
		}
		if e.State != key.Press || !u.singleKeysOn() {
			continue
		}
		u.pointerMoved()
		switch e.Name {
		case "F":
			u.setFullscreen(!u.fullscreen)
		case "M":
			u.toggleListen()
		case "S":
			u.snapshot()
		case "Q":
			u.toggleQuality()
		case "I":
			u.togglePanel()
		case "P":
			if u.ptzVisible() {
				u.cam.pad = !u.cam.pad
			}
		case "[":
			u.nextCamera(-1)
		case "]":
			u.nextCamera(1)
		default:
			if n := int(e.Name[0]) - '1'; len(e.Name) == 1 && n >= 0 && n < 9 && u.ptzVisible() && n < len(u.cam.ctl.presets) {
				u.gotoPreset(u.cam.ctl.presets[n].ID)
			}
		}
	}
}

func (u *UI) escape() {
	switch {
	case u.dismissTip():
	case u.closeMenu():
	case u.closeSwitcher():
	case u.closeDialog():
	case u.closePrefs():
	case u.closeSidebarOverlay():
	case u.screen == ScreenCamera && (u.cam.sheetShown || u.cam.panelFloat) && (u.cam.panelOpen && !u.fullscreen || u.fullscreen && u.cam.fullPanel):
		u.togglePanel()
	case u.fullscreen:
		u.setFullscreen(false)
	default:
		u.Back()
	}
}

// Stop ends the UI's background reads (the window is closing).
func (u *UI) Stop() { u.stop() }

func (u *UI) setFullscreen(on bool) {
	u.fullscreen = on
	if !on {
		u.ev.full = false
	}
	u.cam.fullPanel = false
	if u.d.Fullscreen != nil {
		u.d.Fullscreen(on)
	}
	u.redraw()
}

func (u *UI) layoutStarting(gtx layout.Context) {
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return appMark(gtx, 48) }),
			layout.Rigid(layout.Spacer{Height: gap6}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.activity(gtx, 32, colTextSecondary) }),
			layout.Rigid(layout.Spacer{Height: gap4}.Layout),
			layout.Rigid(u.text(tsBody, colTextSecondary, "Connecting to Tapo…").Layout),
		)
	})
}

// layoutMain is the sidebar shell around the current screen (over a
// fullscreen camera the sidebar only slides in when asked for); a
// fullscreen clip has the window to itself.
func (u *UI) layoutMain(gtx layout.Context) {
	if (u.screen == ScreenEvent || u.screen == ScreenEvents) && u.fullscreen && u.ev.full && u.ev.clip != nil {
		// A fullscreen clip: the player alone.
		u.navRects = u.navRects[:0]
		u.ev.paneOrigin, u.ev.videoWin = image.Point{}, image.Rectangle{Max: gtx.Constraints.Max}
		u.layoutEvent(gtx)
		return
	}
	u.layoutShell(gtx, func(gtx layout.Context) layout.Dimensions {
		switch u.screen {
		case ScreenCamera:
			return u.layoutCamera(gtx)
		case ScreenEvent:
			return u.layoutEventDetail(gtx, true)
		case ScreenGrid:
			return u.layoutGrid(gtx)
		case ScreenEvents:
			return u.layoutEvents(gtx)
		}
		return u.layoutCameras(gtx)
	})
}

// connectRefresher lets the refresher pause while the window isn't drawn
// (minimised or hidden): the cameras screen redraws at least every 30 s.
func (u *UI) connectRefresher() {
	if r, ok := u.d.Refresher.(interface{ SetActive(func() bool) }); ok {
		r.SetActive(u.drawnRecently)
	}
}

// drawnRecently reports a frame drawn in the last minute (any goroutine).
func (u *UI) drawnRecently() bool {
	return u.d.Now().Sub(time.Unix(0, u.lastDraw.Load())) < time.Minute
}

// runAccount runs account work (restore, sign-in, sign-out) in the
// background strictly in the order asked, so a sign-out still finishing
// can't undo a sign-in that came after it.
func (u *UI) runAccount(work func() func()) { u.runChained(&u.acctTail, work) }

// runChained runs work in the background after the previous work queued on
// the same tail (UI goroutine only).
func (u *UI) runChained(tail *chan struct{}, work func() func()) {
	prev, done := *tail, make(chan struct{})
	*tail = done
	u.run(func() func() {
		if prev != nil {
			<-prev
		}
		defer close(done)
		return work()
	})
}
