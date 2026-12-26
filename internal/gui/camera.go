package gui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/io/event"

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
	tryNow           widget.Clickable             // Try now on a failed or offline camera
	picRect          image.Rectangle              // the picture in the video area, last frame
	capTop, capBar   image.Rectangle              // the top-left and bottom capsules, last frame
	flashPending     bool                         // a snapshot was taken: flash at the next frame
	zoomRect         image.Rectangle              // where the picture is drawn (zooming in from a tile), last frame
	zoomFrom         image.Rectangle              // the tile it opened from, in the window; empty: no zoom
	zoomPending      bool                         // start the zoom at the next frame
	openZoom         spring                       // 0 at the tile → 1 filling the view
	panelRect        image.Rectangle              // the floating inspector, in the window, last frame (tests)
	zoom             zoomState                    // the digital zoom
	copyBtns         map[string]*widget.Clickable // Info rows that copy their value
	flashAt          time.Time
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
	panelSeg    Segmented
	panelSheet  sheetState
	sheetShown  bool // the panel was a bottom sheet last frame
	panelBeside bool // the panel was beside the video last frame
	panelFloat  bool // the panel floated over the video last frame
	panelTag    bool // a floating panel swallows the pointer
	infoList    widget.List

	floatW   int              // the floating inspector's width (and margins) over the video, last frame
	camsBtn  widget.Clickable // shows the sidebar (its cameras)
	padBtn   widget.Clickable // shows the pan & tilt pad
	pad      bool
	glass    backdrop // the blurred picture behind the controls
	ovFade   fade     // the controls showing or hiding
	ovV      float32  // how much they showed last frame (tests)
	ovDrift  int      // how far they drifted away last frame (tests)
	hud      string   // a camera's name, shown briefly after [ / ]
	hudUntil time.Time
	hudFade  fade
	prevOp   paint.ImageOp // the last camera's last frame, while the new one starts
	prevOK   bool
	prevFade fade
	newSeen  bool // the new camera's first frame arrived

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
var tabIcons = [...]*Icon{icTune, icPTZ, icBell, icInfo}

func (u *UI) initCamera() {
	u.onEnter[ScreenCamera] = func() {
		c := &u.cam
		c.zoomFrom, c.zoomPending, c.openZoom = image.Rectangle{}, false, spring{}
		if op, ok := u.posterFor(u.cameraID); ok { // its last picture until the first frame
			c.prevOp, c.prevOK, c.newSeen, c.prevFade = op, true, false, fade{}
		}
		u.acquireCamFeed()
	}
	u.onLeave[ScreenCamera] = func() {
		u.releaseCamFeed()
		u.stopListening()
		u.cam.panelInit, u.cam.prevOK, u.cam.hud = false, false, ""
		u.cam.zoom.reset()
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

// camLayout is where the panel goes: beside the video, floating over it,
// or as a bottom sheet.
type camLayout struct{ panel, panelFloat, panelSheet bool }

// cameraLayout places the open panel by the content's width: beside the
// video from 1100 dp, floating over it from 600 dp, a bottom sheet below.
func cameraLayout(w unit.Dp, panelOpen bool) camLayout {
	var c camLayout
	if !panelOpen {
		return c
	}
	switch {
	case w >= 1100:
		c.panel = true
	case w >= 600:
		c.panelFloat = true
	default:
		c.panelSheet = true
	}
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

// layoutCamera is the camera view: the video with its controls, and the
// inspector beside it, floating over it, or as a sheet.
func (u *UI) layoutCamera(gtx layout.Context) layout.Dimensions {
	u.initPanel()
	if u.cam.panelSheet.scrim.tapped(gtx) {
		u.togglePanel()
	}
	size := gtx.Constraints.Max
	w := unit.Dp(float32(size.X) / gtx.Metric.PxPerDp)
	cl := cameraLayout(w, u.cam.panelOpen)
	if u.fullscreen { // immersive: the panel only when asked for here
		cl = cameraLayout(w, u.cam.fullPanel)
		if cl.panel {
			cl = camLayout{panelFloat: true}
		}
	}
	u.cam.sheetShown, u.cam.panelBeside, u.cam.panelFloat = cl.panelSheet, cl.panel, cl.panelFloat
	main := gtx
	if cl.panelSheet {
		main = gtx.Disabled() // under a sheet the view takes no input
	}
	in := gtx.Dp(8)
	pw := min(gtx.Dp(320), size.X-2*in)
	videoW := size.X
	if cl.panel {
		videoW = size.X - pw - 2*in
	}
	u.cam.videoRect = image.Rectangle{Min: u.contentOrigin, Max: u.contentOrigin.Add(image.Pt(videoW, size.Y))}
	want := u.cam.panelOpen && !u.fullscreen || u.fullscreen && u.cam.fullPanel
	u.cam.floatW = 0
	if cl.panelFloat && want { // the controls keep out from under the panel
		u.cam.floatW = pw + 2*in
	}
	vg := main
	vg.Constraints = layout.Exact(image.Pt(videoW, size.Y))
	u.layoutVideo(vg)
	// The inspector: a floating glass panel (drawn on while it slides out).
	u.cam.panelRect = image.Rectangle{}
	if st := &u.cam.panelSheet; cl.panel || cl.panelFloat || !cl.panelSheet && (st.f.on || st.f.running(gtx.Now)) {
		if !cl.panelSheet {
			u.cam.panelSheet.set(want, gtx.Now)
		}
		u.floatingPanel(main, image.Rect(size.X-in-pw, in, size.X-in, size.Y-in), cl.panel)
	}
	if cl.panelSheet {
		u.cam.panelSheet.set(want, gtx.Now)
		u.sheet(gtx, SheetBottom, &u.cam.panelSheet, u.panelFirstTag(), u.layoutPanel)
	}
	u.layoutHUD(gtx, image.Pt(videoW, size.Y))
	u.followListener()
	return layout.Dimensions{Size: size}
}

// floatingPanel draws the inspector in rect: beside the video it is simply
// there; over the video it slides in from the right (and out, inert).
func (u *UI) floatingPanel(gtx layout.Context, rect image.Rectangle, beside bool) {
	st := &u.cam.panelSheet
	v := float32(1)
	if !beside || !st.on { // floating, or closing: it slides 24 dp and fades
		v = st.f.value(gtx, 180*time.Millisecond, u.reduceMotion())
		if v <= 0 {
			return
		}
	}
	closing := !st.on
	g := gtx
	if closing {
		g = gtx.Disabled()
	}
	dx := int((1 - v) * float32(gtx.Dp(24)))
	u.cam.panelRect = rect.Add(image.Pt(dx, 0)).Add(u.contentOrigin)
	off := op.Offset(rect.Min.Add(image.Pt(dx, 0))).Push(g.Ops)
	opa := paint.PushOpacity(g.Ops, v)
	u.shadow(g, rect.Size(), rPanel, u.shadowLg())
	u.panel(g, rect.Size(), rPanel)
	cl := clip.UniformRRect(image.Rectangle{Max: rect.Size()}, gtx.Dp(rPanel)).Push(g.Ops)
	pg := g
	pg.Constraints = layout.Exact(rect.Size())
	if closing {
		pp := pointer.PassOp{}.Push(g.Ops)
		u.layoutPanel(pg)
		pp.Pop()
	} else {
		area := clip.Rect{Max: rect.Size()}.Push(g.Ops)
		event.Op(g.Ops, &u.cam.panelTag)
		area.Pop()
		u.layoutPanel(pg)
	}
	cl.Pop()
	opa.Pop()
	off.Pop()
}

// switchCamera shows another camera in the camera view: the current feed is
// released and the new one starts at its saved quality; the last frame
// stays (dimmed) until the new camera's first frame cross-fades in.
func (u *UI) switchCamera(id string) {
	if id == u.cameraID || u.screen != ScreenCamera {
		return
	}
	if op, ok := u.posterFor(id); ok { // the new camera's last picture
		u.cam.prevOp, u.cam.prevOK, u.cam.newSeen = op, true, false
		u.cam.prevFade = fade{}
	} else if u.cam.video.src != nil { // else the old camera's frame, dimmed
		u.cam.prevOp, u.cam.prevOK, u.cam.newSeen = u.cam.video.op, true, false
		u.cam.prevFade = fade{}
	}
	u.cam.zoomFrom = image.Rectangle{}
	u.cam.zoom.reset()
	u.releaseCamFeedNow()
	u.stopListening()
	u.cameraID = id
	u.cam.video = imgCache{}
	u.cam.glass = backdrop{}
	u.acquireCamFeed()
	u.updateTitle()
	u.redraw()
}

// nextCamera moves to the previous (-1) or next (+1) camera, wrapping, and
// shows its name for a moment.
func (u *UI) nextCamera(step int) {
	cams := u.d.Account.Cameras()
	if len(cams) < 2 {
		return
	}
	at := 0
	for i, d := range cams {
		if d.DeviceID == u.cameraID {
			at = i
		}
	}
	d := cams[(at+step+len(cams))%len(cams)]
	u.switchCamera(d.DeviceID)
	u.cam.hud, u.cam.hudUntil = d.Name(), u.d.Now().Add(1200*time.Millisecond)
	u.cam.hudFade = fade{}
}

// layoutHUD shows the camera's name at the top centre after [ / ].
func (u *UI) layoutHUD(gtx layout.Context, area image.Point) {
	c := &u.cam
	if c.hud == "" {
		return
	}
	left := c.hudUntil.Sub(u.d.Now())
	c.hudFade.set(left > 0, gtx.Now)
	if left > 0 {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(left)})
	}
	v := c.hudFade.value(gtx, 200*time.Millisecond, u.reduceMotion())
	if v <= 0 && left <= 0 {
		c.hud = ""
		return
	}
	g := gtx
	g.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	d := layout.Inset{Left: gap5, Right: gap5, Top: 10, Bottom: 10}.Layout(g, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: gap2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.icon(gtx, icCamera, 18, rgb(0xFFFFFF), true)
				})
			}),
			layout.Rigid(u.text(tsHeadline, rgb(0xFFFFFF), c.hud).Layout),
		)
	})
	cm := m.Stop()
	at := image.Pt((area.X-d.Size.X)/2, gtx.Dp(64))
	off := op.Offset(at).Push(gtx.Ops)
	opa := paint.PushOpacity(gtx.Ops, v)
	u.videoGlass(gtx, &c.glass, image.Rectangle{}, image.Rectangle{Max: d.Size}, unit.Dp(float32(d.Size.Y)/2/gtx.Metric.PxPerDp))
	cm.Add(gtx.Ops)
	opa.Pop()
	off.Pop()
}

// layoutVideo is the live video, letterboxed, with its status overlay and
// the controls that hide while it plays.
func (u *UI) layoutVideo(gtx layout.Context) layout.Dimensions {
	size := gtx.Constraints.Max
	c := &u.cam
	// Opening from a tile, the picture zooms from the tile to the view
	// (in place of the screen's push) while the black comes up behind it.
	if c.zoomPending {
		c.zoomPending = false
		c.openZoom.snap(0)
		c.openZoom.set(1)
	}
	p := float32(1)
	if c.openZoom.init {
		p = min(max(c.openZoom.value(gtx, springSmooth, u.reduceMotion()), 0), 1)
	}
	full := image.Rectangle{Max: size}
	box := full
	if p < 1 && !c.zoomFrom.Empty() {
		box = lerpRect(c.zoomFrom.Sub(c.videoRect.Min), full, p)
	}
	c.zoomRect = box
	fill(gtx, colorAlpha(colBlack, uint8(255*p)))
	if u.camFeed == nil {
		return layout.Center.Layout(gtx, u.text(tsBody, rgb(0xAEAEB2), "Camera not found").Layout) // on black in both appearances
	}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	u.handleVideoInput(gtx, size)
	img := u.camFeed.Frame()
	inBox := func(src paint.ImageOp) {
		defer op.Offset(box.Min).Push(gtx.Ops).Pop()
		defer clip.UniformRRect(image.Rectangle{Max: box.Size()}, int((1-p)*float32(gtx.Dp(rGroup)))).Push(gtx.Ops).Pop()
		g := gtx
		g.Constraints = layout.Exact(box.Size())
		widget.Image{Src: src, Fit: widget.Contain, Position: layout.Center}.Layout(g)
	}
	st := u.camFeed.Status()
	av, since := u.camAvailability()
	offline := av == video.Offline && st.State != video.Playing && img == nil
	if c.prevOK && !offline { // the camera's last picture (or the last camera's frame) until the first frame cross-fades in
		if img != nil && !c.newSeen {
			c.newSeen = true
			c.prevFade.set(true, gtx.Now)
		}
		inBox(c.prevOp)
		if !c.newSeen && p >= 1 {
			paint.FillShape(gtx.Ops, color.NRGBA{A: 0x50}, clip.Rect{Max: size}.Op())
		}
	}
	if img != nil {
		v := float32(1)
		if c.prevOK {
			v = c.prevFade.value(gtx, 250*time.Millisecond, u.reduceMotion())
			if v >= 1 {
				c.prevOK = false
			}
		}
		opa := paint.PushOpacity(gtx.Ops, v)
		u.zoomFrame(gtx, c.video.get(img), img.Bounds(), box)
		opa.Pop()
	}
	picRect := image.Rectangle{Max: size}
	if img != nil {
		picRect = containRect(img.Bounds().Size(), size)
	}
	c.picRect = picRect
	u.layoutFlash(gtx, picRect)
	poster := img != nil || c.prevOK && !offline
	if offline {
		poster = u.grayPoster(gtx, u.cameraID) // the last picture, in grey
	}
	vs := videoState{st: st, avail: av, since: since, hasPic: poster, retryBtn: &c.tryNow}
	if r, ok := u.camFeed.(retrier); ok {
		vs.retry = r.RetryNow
	}
	u.videoOverlay(gtx, vs)
	now := u.d.Now()
	visible := u.overlayVisible(now)
	c.focusIn = false // set again below while the focus is on a control
	if gtx.Focused(&c.hoverTag) {
		c.focusIn = true
	}
	c.ovFade.set(visible, gtx.Now)
	v := c.ovFade.value(gtx, 180*time.Millisecond, u.reduceMotion())
	c.ovV = v
	// The toast keeps clear of the bottom capsule (where it is, or was).
	if !c.capBar.Empty() {
		u.toastLift = u.winSize.Y - (c.videoRect.Min.Y + c.capBar.Min.Y) + gtx.Dp(gap3)
	}
	defer u.layoutSnapCard(gtx, size)
	if img != nil {
		defer u.layoutLocator(gtx, size, c.video.get(img))
	}
	if v <= 0 {
		c.ovDrift = 0
		pointer.CursorNone.Add(gtx.Ops)
		return layout.Dimensions{Size: size}
	}
	if visible && img != nil && !u.d.Settings.ReduceTransparency {
		c.glass.update(img, gtx.Now)
	}
	g := gtx
	if !visible {
		g = gtx.Disabled()
	}
	c.ovDrift = int((1 - v) * float32(gtx.Dp(6)))
	opa := paint.PushOpacity(g.Ops, v)
	var pp pointer.PassStack
	if !visible {
		pp = pointer.PassOp{}.Push(g.Ops)
	}
	g.Constraints = layout.Exact(image.Pt(max(size.X-c.floatW, gtx.Dp(200)), size.Y))
	u.layoutControls(g, picRect, c.ovDrift)
	if !visible {
		pp.Pop()
	}
	opa.Pop()
	if visible && u.camFeed != nil && u.camFeed.Status().State == video.Playing {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(c.lastMove.Add(overlayHide).Sub(now))})
	}
	return layout.Dimensions{Size: size}
}

// videoState is what a video area's overlay shows while it isn't playing.
type videoState struct {
	st       video.Status
	avail    video.Availability
	since    time.Time
	hasPic   bool              // a picture is drawn below (the overlay dims it)
	small    bool              // a grid cell
	retryBtn *widget.Clickable // Try now (with retry); nil hides it
	retry    func()
}

// videoOverlay shows the offline, failed and connecting states over a video
// area, in dark-glass colours (video is dark in both appearances).
func (u *UI) videoOverlay(gtx layout.Context, vs videoState) {
	if vs.st.State == video.Playing {
		return
	}
	if vs.retryBtn != nil && vs.retry != nil && vs.retryBtn.Clicked(gtx) {
		vs.retry()
	}
	if vs.hasPic {
		paint.FillShape(gtx.Ops, colScrim, clip.Rect{Max: gtx.Constraints.Max}.Op())
	}
	textSize, glyph := unit.Sp(15), unit.Dp(36)
	if vs.small {
		textSize, glyph = 13, 24
	}
	big := TypeStyle{textSize, textSize + 6, tsBody.Weight}
	small := TypeStyle{textSize - 1, textSize + 5, tsCaption.Weight}
	offline := vs.avail == video.Offline
	tryNow := func(gtx layout.Context) layout.Dimensions {
		if vs.retryBtn == nil || vs.retry == nil || vs.st.State != video.Failed { // retrying now: nothing to cut short
			return layout.Dimensions{}
		}
		return layout.Inset{Top: gap3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.glassButton(gtx, vs.retryBtn, "Try now")
		})
	}
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X-gtx.Dp(32), gtx.Dp(440))
		centred := func(ts TypeStyle, c color.NRGBA, s string) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions {
				l := u.text(ts, c, s)
				l.Alignment, l.MaxLines = text.Middle, 3
				return l.Layout(gtx)
			}
		}
		icon := func(ic *Icon, c color.NRGBA) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(glyph), gtx.Dp(glyph)))
				return ic.Layout(gtx, c)
			}
		}
		switch {
		case offline:
			since := ""
			if !vs.since.IsZero() {
				since = sinceLabel(vs.since, u.d.Now())
			}
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(icon(icOffline, darkPalette.Offline)),
				layout.Rigid(layout.Spacer{Height: 10}.Layout),
				layout.Rigid(centred(big, rgb(0xFFFFFF), "Offline")),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if since == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Top: 4}.Layout(gtx, centred(small, darkPalette.TextSecondary, since))
				}),
				layout.Rigid(tryNow),
			)
		case vs.st.State == video.Failed:
			now := u.d.Now()
			retry := "Retrying…"
			if wait := vs.st.RetryAt.Sub(now); wait > 0 {
				retry = fmt.Sprintf("Retrying in %d s", int(math.Ceil(wait.Seconds())))
				gtx.Execute(op.InvalidateCmd{At: now.Add(time.Second)})
			}
			msg := "The camera stopped"
			if vs.st.Err != nil {
				msg = friendly(vs.st.Err)
			}
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(icon(icWarning, darkPalette.Warn)),
				layout.Rigid(layout.Spacer{Height: 10}.Layout),
				layout.Rigid(centred(big, rgb(0xFFFFFF), msg)),
				layout.Rigid(layout.Spacer{Height: 6}.Layout),
				layout.Rigid(centred(small, darkPalette.TextSecondary, retry)),
				layout.Rigid(tryNow),
			)
		default:
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.activity(gtx, glyph, darkPalette.TextSecondary) }),
				layout.Rigid(layout.Spacer{Height: 12}.Layout),
				layout.Rigid(centred(big, darkPalette.TextSecondary, "Connecting…")),
			)
		}
	})
}

// posterFor is a camera's last picture: what its tile showed, or its SD
// feed's thumbnail.
func (u *UI) posterFor(id string) (paint.ImageOp, bool) {
	t := u.tileCache(id)
	if t.cur == nil {
		d, ok := u.device(id)
		if !ok {
			return paint.ImageOp{}, false
		}
		img := u.d.Feeds.Get(d, relay.QualitySD).Thumbnail()
		if img == nil {
			return paint.ImageOp{}, false
		}
		t.picture(img)
	}
	return t.curOp, true
}

// tileRect is where a camera's tile was, in the window, and in which frame.
type tileRect struct {
	r     image.Rectangle
	frame int
}

func (u *UI) noteTileRect(id string, r image.Rectangle) {
	if u.tileRects == nil {
		u.tileRects = map[string]tileRect{}
	}
	u.tileRects[id] = tileRect{r, u.frameNo}
}

// tileRectOf is where a camera's tile or grid cell is on screen now.
func (u *UI) tileRectOf(id string) (image.Rectangle, bool) {
	if u.screen == ScreenGrid {
		g := &u.grid
		for i, d := range g.cells {
			if d.DeviceID == id && i < len(g.rects) {
				return g.rects[i].Add(g.origin), true
			}
		}
		return image.Rectangle{}, false
	}
	t, ok := u.tileRects[id]
	if !ok || u.frameNo-t.frame > 2 {
		return image.Rectangle{}, false
	}
	return t.r, true
}

// openCameraFrom opens a camera from its tile or grid cell: the picture
// zooms out of it (spec "Stage 7c: Motion").
func (u *UI) openCameraFrom(id string) {
	from, ok := u.tileRectOf(id)
	u.OpenCamera(id)
	if ok && u.screen == ScreenCamera && !u.reduceMotion() {
		u.cam.zoomFrom, u.cam.zoomPending = from, true
		u.trans = transition{} // the zoom replaces the push
	}
}

// grayPoster draws a camera's last picture in grey, contain-fit; false when
// it has none.
func (u *UI) grayPoster(gtx layout.Context, id string) bool {
	d, ok := u.device(id)
	if !ok {
		return false
	}
	thumb := u.d.Feeds.Get(d, relay.QualitySD).Thumbnail()
	if thumb == nil {
		return false
	}
	src, ok := u.grayFor(id, thumb)
	if !ok { // colour until the grey copy is made
		t := u.tileCache(id)
		t.picture(thumb)
		src = t.curOp
	}
	widget.Image{Src: src, Fit: widget.Contain, Position: layout.Center}.Layout(gtx)
	return true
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
	if len(u.cam.panelSeg.btns) == 0 {
		return nil
	}
	sel := 0
	for i, t := range u.panelTabs() {
		if t == u.cam.panelTab && i < len(u.cam.panelSeg.btns) {
			sel = i
		}
	}
	return &u.cam.panelSeg.btns[sel]
}
