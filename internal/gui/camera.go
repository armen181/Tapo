package gui

import (
	"fmt"
	"gioui.org/io/event"
	"image"
	"math"
	"time"

	"gioui.org/gesture"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"tapo-go/internal/relay"
	"tapo-go/internal/video"
)

type cameraView struct {
	back, snap, full widget.Clickable
	qualitySeg       Segmented
	video            imgCache

	lastMove   time.Time       // last pointer movement over the video
	hoverTag   bool            // event tag for that movement (and the video's focus)
	videoClick gesture.Click   // click toggles the controls, double click → fullscreen
	videoRect  image.Rectangle // the video area in the window, last frame
	focusIn    bool            // keyboard focus was on a video control last frame

	panelOpen   bool
	fullPanel   bool // the panel shown over the fullscreen video
	panelInit   bool // the panel's starting state was decided for this visit
	panelTab    int
	panelBtn    widget.Clickable
	closePanel  widget.Clickable
	tabsW       Tabs
	panelSheet  sheetState
	sheetShown  bool // the panel was a bottom sheet last frame
	panelBeside bool // the panel was beside the video last frame
	infoList    widget.List

	listOpen  bool // the camera list drawer is open
	listBtn   widget.Clickable
	listSheet sheetState
	rows      map[string]*widget.Clickable // camera list rows by id
	sideList  widget.List

	ctl            ctlState
	ptz            ptzState
	arrowRects     [4]image.Rectangle // pan/tilt arrows, relative to the video area
	presetName     widget.Editor      // the save-position dialog's name
	presetFocus    bool               // focus the name on the next frame
	ev             camEvents          // the Events tab
	listening      bool
	listenStarting bool          // Start is on its way
	listenTail     chan struct{} // Start/Stop run in order
	volDragging    bool
	listenBtn      widget.Clickable
	volume         widget.Float
}

// Camera panel tabs.
const (
	tabControls = iota
	tabPTZ
	tabEvents
	tabInfo
)

var tabNames = [...]string{"controls", "ptz", "events", "info"}
var tabLabels = [...]string{"Controls", "Pan & tilt", "Events", "Info"}

func (u *UI) initCamera() {
	u.onEnter[ScreenCamera] = u.acquireCamFeed
	u.onLeave[ScreenCamera] = func() {
		u.releaseCamFeed()
		u.stopListening()
		u.cam.listOpen, u.cam.panelInit = false, false
		u.cam.ctl.id = "" // reload when the camera view opens again
		if u.fullscreen {
			u.setFullscreen(false)
		}
	}
}

// acquireCamFeed starts the current camera's feed at its quality.
func (u *UI) acquireCamFeed() {
	if u.cam.ctl.id != u.cameraID {
		u.loadControls()
	}
	if d, ok := u.device(u.cameraID); ok {
		u.camFeed = u.d.Feeds.Get(d, u.cameraQuality(d.DeviceID))
		u.camFeed.Acquire()
	}
}

func (u *UI) releaseCamFeed() {
	if u.camFeed != nil {
		u.camFeed.Release()
		u.camFeed = nil
	}
}

// releaseCamFeedNow stops the current feed at once (switching camera or
// quality): the old stream must not compete with the new one.
func (u *UI) releaseCamFeedNow() {
	if u.camFeed != nil {
		u.camFeed.ReleaseNow()
		u.camFeed = nil
	}
}

// camLayout is where the camera list and the panel go.
type camLayout struct{ list, panel, listDrawer, panelSheet bool }

// cameraLayout: ≥ 1600 dp the list (unless hidden) and the panel sit beside
// the video; 840–1599 dp the panel sits beside, the list is a drawer; below,
// the panel is a bottom sheet and the list a drawer.
func cameraLayout(w unit.Dp, panelOpen, listHidden bool) camLayout {
	var c camLayout
	switch {
	case w >= 1600:
		c.list, c.panel = !listHidden, panelOpen
	case w >= 840:
		c.panel = panelOpen
	default:
		c.panelSheet = panelOpen
	}
	c.listDrawer = !c.list
	return c
}

// initPanel decides the panel's starting state on the first frame of a
// visit: the saved state, else open on wide (≥ 1600 dp) windows.
func (u *UI) initPanel() {
	if u.cam.panelInit {
		return
	}
	u.cam.panelInit = true
	switch p := u.d.Settings.Panel; p {
	case "":
		u.cam.panelOpen, u.cam.panelTab = u.winW >= 1600, tabControls
	case "none":
		u.cam.panelOpen = false
	default:
		u.cam.panelOpen = true
		for t, n := range tabNames {
			if n == p {
				u.cam.panelTab = t
			}
		}
	}
	u.cam.panelSheet = sheetState{on: u.cam.panelOpen, wasOn: u.cam.panelOpen, f: fade{on: u.cam.panelOpen}}
}

// togglePanel shows or hides the camera panel (I) and remembers it.
func (u *UI) togglePanel() {
	u.initPanel()
	if u.fullscreen { // a sheet over the fullscreen video, not remembered
		u.cam.fullPanel = !u.cam.fullPanel
		u.cam.panelSheet.set(u.cam.fullPanel, u.d.Now())
		u.redraw()
		return
	}
	u.cam.panelOpen = !u.cam.panelOpen
	u.cam.panelSheet.set(u.cam.panelOpen, u.d.Now())
	u.savePanel()
	u.redraw()
}

// setPanelTab picks a panel tab and remembers it.
func (u *UI) setPanelTab(t int) {
	u.cam.panelTab = t
	if t == tabEvents && u.cam.ev.id != u.cameraID {
		u.loadCamEvents(u.cameraID)
	}
	u.savePanel()
	u.redraw()
}

func (u *UI) savePanel() {
	p := "none"
	if u.cam.panelOpen {
		p = tabNames[u.cam.panelTab]
	}
	if u.d.Settings.Panel != p {
		u.d.Settings.Panel = p
		u.saveSettings()
	}
}

// layoutCamera is the camera view: the camera list, the video with its
// controls, and the panel, placed by the window's width.
func (u *UI) layoutCamera(gtx layout.Context) layout.Dimensions {
	u.initPanel()
	if u.cam.listBtn.Clicked(gtx) {
		if u.camListBeside() {
			u.d.Settings.HideCamList = !u.d.Settings.HideCamList
			u.saveSettings()
		} else {
			u.cam.listOpen = !u.cam.listOpen
			u.cam.listSheet.set(u.cam.listOpen, gtx.Now)
		}
	}
	if u.cam.listSheet.scrim.tapped(gtx) {
		u.cam.listOpen = false
		u.cam.listSheet.set(false, gtx.Now)
	}
	if u.cam.panelSheet.scrim.tapped(gtx) {
		u.togglePanel()
	}
	cl := cameraLayout(u.winW, u.cam.panelOpen, u.d.Settings.HideCamList)
	if u.fullscreen { // immersive: the panel only when asked for here
		cl = camLayout{panelSheet: u.cam.fullPanel, listDrawer: true}
	}
	if !cl.listDrawer && u.cam.listOpen {
		u.cam.listOpen = false
		u.cam.listSheet = sheetState{}
	}
	u.cam.sheetShown, u.cam.panelBeside = cl.panelSheet, cl.panel
	sheet := u.cam.listOpen || cl.panelSheet
	main := gtx
	if sheet {
		main = gtx.Disabled() // under a sheet the view takes no input
	}
	listW := 0
	if cl.list {
		listW = gtx.Dp(camListWidth)
	}
	panelW := 0
	if cl.panel {
		panelW = min(gtx.Dp(360), gtx.Constraints.Max.X/2)
	}
	size := gtx.Constraints.Max
	videoW := size.X - listW - panelW
	u.cam.videoRect = image.Rectangle{Min: u.contentOrigin.Add(image.Pt(listW, 0)), Max: u.contentOrigin.Add(image.Pt(listW+videoW, size.Y))}
	if cl.list {
		g := main
		g.Constraints = layout.Exact(image.Pt(listW, size.Y))
		u.layoutCamList(g)
	}
	vo := op.Offset(image.Pt(listW, 0)).Push(gtx.Ops)
	vg := main
	vg.Constraints = layout.Exact(image.Pt(videoW, size.Y))
	u.layoutVideo(vg)
	vo.Pop()
	if cl.panel {
		po := op.Offset(image.Pt(listW+videoW, 0)).Push(gtx.Ops)
		pg := main
		pg.Constraints = layout.Exact(image.Pt(panelW, size.Y))
		paint.FillShape(gtx.Ops, colSidebar, clip.Rect{Max: pg.Constraints.Max}.Op())
		paint.FillShape(gtx.Ops, colSeparator, clip.Rect{Max: image.Pt(gtx.Dp(1), size.Y)}.Op())
		u.layoutPanel(pg)
		po.Pop()
	}
	if cl.panelSheet {
		u.cam.panelSheet.set(u.cam.panelOpen && !u.fullscreen || u.fullscreen && u.cam.fullPanel, gtx.Now)
		u.sheet(gtx, SheetBottom, &u.cam.panelSheet, u.panelFirstTag(), u.layoutPanel)
	}
	if cl.listDrawer {
		u.sheet(gtx, SheetLeft, &u.cam.listSheet, nil, u.layoutCamList)
	}
	u.followListener()
	return layout.Dimensions{Size: size}
}

// camListBeside reports whether the camera list sits beside the video
// (rather than being a drawer).
func (u *UI) camListBeside() bool { return u.winW >= 1600 && !u.fullscreen }

// layoutVideo is the live video, letterboxed, with its status overlay and
// the controls that hide while it plays.
func (u *UI) layoutVideo(gtx layout.Context) layout.Dimensions {
	fill(gtx, colBlack)
	size := gtx.Constraints.Max
	if u.camFeed == nil {
		return layout.Center.Layout(gtx, u.text(tsBody, colTextSecondary, "Camera not found").Layout)
	}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	u.handleVideoInput(gtx, size)
	img := u.camFeed.Frame()
	if img != nil {
		widget.Image{Src: u.cam.video.get(img), Fit: widget.Contain, Position: layout.Center}.Layout(gtx)
	}
	st := u.camFeed.Status()
	u.videoOverlay(gtx, st, img != nil, false)
	now := u.d.Now()
	visible := u.overlayVisible(now)
	u.cam.focusIn = false // set again below while the focus is on a control
	if gtx.Focused(&u.cam.hoverTag) {
		u.cam.focusIn = true
	}
	if !visible {
		pointer.CursorNone.Add(gtx.Ops)
		return layout.Dimensions{Size: size}
	}
	u.layoutControls(gtx)
	if u.camFeed != nil && u.camFeed.Status().State == video.Playing {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(u.cam.lastMove.Add(overlayHide).Sub(now))})
	}
	return layout.Dimensions{Size: size}
}

// videoOverlay shows connecting / failed states over a video area. small
// is used for grid cells.
func (u *UI) videoOverlay(gtx layout.Context, st video.Status, hasPicture, small bool) {
	if st.State == video.Playing {
		return
	}
	if hasPicture {
		paint.FillShape(gtx.Ops, colScrim, clip.Rect{Max: gtx.Constraints.Max}.Op())
	}
	textSize, spin := unit.Sp(15), unit.Dp(36)
	if small {
		textSize, spin = 13, 24
	}
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X-gtx.Dp(32), gtx.Dp(440))
		switch st.State {
		case video.Failed:
			now := u.d.Now()
			retry := "Retrying…"
			if wait := st.RetryAt.Sub(now); wait > 0 {
				retry = fmt.Sprintf("Retrying in %d s", int(math.Ceil(wait.Seconds())))
				gtx.Execute(op.InvalidateCmd{At: now.Add(time.Second)})
			}
			msg := "The camera stopped"
			if st.Err != nil {
				msg = friendly(st.Err)
			}
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(spin), gtx.Dp(spin)))
					return icWarning.Layout(gtx, colWarn)
				}),
				layout.Rigid(layout.Spacer{Height: 10}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.text(TypeStyle{textSize, textSize + 6, tsBody.Weight}, colText, msg)
					l.Alignment, l.MaxLines = text.Middle, 3
					return l.Layout(gtx)
				}),
				layout.Rigid(layout.Spacer{Height: 6}.Layout),
				layout.Rigid(u.text(TypeStyle{textSize - 1, textSize + 5, tsCaption.Weight}, colTextSecondary, retry).Layout),
			)
		default:
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.activity(gtx, spin, colTextSecondary) }),
				layout.Rigid(layout.Spacer{Height: 12}.Layout),
				layout.Rigid(u.text(TypeStyle{textSize, textSize + 6, tsBody.Weight}, colTextSecondary, "Connecting…").Layout),
			)
		}
	})
}

// cameraQuality is the camera view's quality for a camera (default HD).
func (u *UI) cameraQuality(id string) relay.Quality {
	if q := u.d.Settings.Quality[id]; q != "" {
		return relay.Quality(q)
	}
	if u.d.Settings.DefQuality == "VGA" { // Settings: quality for new cameras
		return relay.QualitySD
	}
	return relay.QualityHD
}

// panelFirstTag is the panel's first control (its selected tab), where the
// keyboard focus goes when the panel opens as a sheet.
func (u *UI) panelFirstTag() event.Tag {
	if len(u.cam.tabsW.btns) == 0 {
		return nil
	}
	sel := 0
	for i, t := range u.panelTabs() {
		if t == u.cam.panelTab && i < len(u.cam.tabsW.btns) {
			sel = i
		}
	}
	return &u.cam.tabsW.btns[sel]
}
