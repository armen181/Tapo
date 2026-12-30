package gui

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"sync"
	"time"

	"github.com/armen181/Tapo/internal/camctl"

	"github.com/armen181/Tapo/internal/account"
	"github.com/armen181/Tapo/internal/relay"
	"github.com/armen181/Tapo/internal/store"
	"github.com/armen181/Tapo/internal/tapo"
	"github.com/armen181/Tapo/internal/video"
)

// fakeAccount is a programmable Account; the password is "pw".
type fakeAccount struct {
	mu           sync.Mutex
	restoreErr   error
	restoreErrs  []error // returned first, one per Restore call
	signInDelay  time.Duration
	signOutDelay time.Duration
	signOutErr   error
	saved        bool
	signedIn     bool
	email        string
	cams         []tapo.Device
	onRefresh    []tapo.Device // cameras that appear at the next Refresh
	lastEmail    string        // the saved (maybe expired) session's email
	refreshHook  func()        // runs inside Refresh (e.g. to block it)
	refreshErr   error         // Refresh fails with it
	calls        []string
}

func newFakeAccount(cams int) *fakeAccount {
	a := &fakeAccount{restoreErr: store.ErrSignedOut, saved: true}
	names := []string{"Padest", "ners", "avto", "varot", "hayat", "dem_aj", "dur_dzax", "verev_aj", "mejtex", "varot_durs", "garage", "bak"}
	models := []string{"C100", "C100", "C216", "C100", "C100", "C120", "C120", "C216", "C216", "C120", "C210", "C200"}
	for i := 0; i < cams; i++ {
		a.cams = append(a.cams, tapo.Device{DeviceID: names[i] + "-id", DeviceType: "SMART.IPCAMERA", Alias: names[i], Model: models[i]})
	}
	return a
}

func (a *fakeAccount) log(s string) {
	a.mu.Lock()
	a.calls = append(a.calls, s)
	a.mu.Unlock()
}

func (a *fakeAccount) Status() account.Status {
	a.mu.Lock()
	defer a.mu.Unlock()
	return account.Status{SignedIn: a.signedIn, Email: a.email, Saved: a.saved}
}

func (a *fakeAccount) Restore(context.Context) error {
	a.log("restore")
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.restoreErrs) > 0 {
		err := a.restoreErrs[0]
		a.restoreErrs = a.restoreErrs[1:]
		return err
	}
	if a.restoreErr == nil {
		a.signedIn, a.email = true, "me@x"
	}
	return a.restoreErr
}

func (a *fakeAccount) SignIn(_ context.Context, email, pass string, remember bool) error {
	a.log("signin " + email + " " + map[bool]string{true: "remember", false: "once"}[remember])
	time.Sleep(a.signInDelay)
	if pass != "pw" {
		return &tapo.APIError{Where: "login", Code: -20601, Msg: "Incorrect email or password"}
	}
	a.mu.Lock()
	a.signedIn, a.email = true, email
	a.mu.Unlock()
	return nil
}

func (a *fakeAccount) SignOut() error {
	a.log("signout")
	time.Sleep(a.signOutDelay)
	a.mu.Lock()
	a.signedIn = false
	a.mu.Unlock()
	return a.signOutErr
}

func (a *fakeAccount) LastEmail() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lastEmail
}

func (a *fakeAccount) Refresh(context.Context) error {
	a.log("refresh")
	if h := a.refreshHook; h != nil {
		h()
	}
	if a.refreshErr != nil {
		return a.refreshErr
	}
	a.mu.Lock()
	a.cams, a.onRefresh = append(a.cams, a.onRefresh...), nil
	a.mu.Unlock()
	return nil
}

func (a *fakeAccount) Cameras() []tapo.Device {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.signedIn {
		return nil
	}
	return append([]tapo.Device(nil), a.cams...)
}

// fakeFeed is a Feed with a fixed picture and state.
type fakeFeed struct {
	mu          sync.Mutex
	qualities   []relay.Quality
	acquired    int
	released    int
	releasedNow int // releases that asked to stop at once (also counted in released)
	frame       *image.RGBA
	thumb       image.Image
	thumbAt     time.Time
	avail       video.Availability
	availAt     time.Time
	fps         float64
	status      video.Status
	canRetry    bool // Get returns it with RetryNow (Try now)
	retries     int
}

// retryingFeed is a fake feed that supports Try now.
type retryingFeed struct{ *fakeFeed }

func (r retryingFeed) RetryNow() { r.mu.Lock(); r.retries++; r.mu.Unlock() }

func (f *fakeFeed) Acquire() { f.mu.Lock(); f.acquired++; f.mu.Unlock() }
func (f *fakeFeed) Release() { f.mu.Lock(); f.released++; f.mu.Unlock() }
func (f *fakeFeed) ReleaseNow() {
	f.mu.Lock()
	f.released++
	f.releasedNow++
	f.mu.Unlock()
}
func (f *fakeFeed) Frame() *image.RGBA {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.frame
}
func (f *fakeFeed) Thumbnail() image.Image {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.frame != nil {
		return f.frame
	}
	return f.thumb
}
func (f *fakeFeed) Status() video.Status {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status
}
func (f *fakeFeed) ThumbTime() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.thumbAt
}
func (f *fakeFeed) Availability() (video.Availability, time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.avail, f.availAt
}
func (f *fakeFeed) FrameRate() float64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.fps
}
func (f *fakeFeed) counts() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.acquired, f.released
}

type fakeFeeds struct {
	mu         sync.Mutex
	m          map[string]*fakeFeed
	perQuality bool // one feed per camera and quality (feedQ); else per camera
	cleared    int  // ClearThumbs calls
}

func newFakeFeeds() *fakeFeeds { return &fakeFeeds{m: map[string]*fakeFeed{}} }

// ClearThumbs records that the pictures were cleared (signing out).
func (fs *fakeFeeds) ClearThumbs() {
	fs.mu.Lock()
	fs.cleared++
	fs.mu.Unlock()
}

// Get ignores the quality for counting (tests look feeds up by camera) but
// records which qualities were asked for.
func (fs *fakeFeeds) Get(d tapo.Device, q relay.Quality) Feed {
	f := fs.feed(d.DeviceID)
	if fs.perQuality {
		f = fs.feedQ(d.DeviceID, q)
	}
	f.mu.Lock()
	f.qualities = append(f.qualities, q)
	retry := f.canRetry
	f.mu.Unlock()
	if retry {
		return retryingFeed{f}
	}
	return f
}

func (fs *fakeFeeds) feedQ(id string, q relay.Quality) *fakeFeed {
	return fs.feed(id + "|" + string(q))
}

func (fs *fakeFeeds) feed(id string) *fakeFeed {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	f, ok := fs.m[id]
	if !ok {
		f = &fakeFeed{status: video.Status{State: video.Connecting}}
		fs.m[id] = f
	}
	return f
}

// testPicture is a 16:9 gradient standing in for a camera frame.
func testPicture(w, h int, tint color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{uint8(int(tint.R) * x / w), uint8(int(tint.G) * y / h), tint.B, 255})
		}
	}
	return img
}

var errOffline = &relay.StatusError{Code: 500, ErrorCode: -1007, Reason: "device offline"}

func colorRGBA(r, g, b uint8) color.RGBA { return color.RGBA{r, g, b, 255} }

// fakeControls is a programmable camera control client.
type fakeControls struct {
	mu      sync.Mutex
	status  map[string]camctl.Status // per device id
	statusN map[string]int
	calls   []string
	failSet error
	block   chan struct{} // setters wait on it when set
	ptz     bool
	presets []camctl.Preset
	moves   []string
}

func newFakeControls() *fakeControls {
	return &fakeControls{status: map[string]camctl.Status{}, statusN: map[string]int{}}
}

func (c *fakeControls) record(s string) {
	c.mu.Lock()
	c.calls = append(c.calls, s)
	c.mu.Unlock()
}

func (c *fakeControls) log() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.calls...)
}

func (c *fakeControls) Status(_ context.Context, d tapo.Device) (camctl.Status, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.statusN[d.DeviceID]++
	st, ok := c.status[d.DeviceID]
	if !ok {
		st = camctl.Status{LED: true, Motion: true, Sensitivity: "medium", Night: "auto", WiFiSSID: "TEAM-5", WiFiDBm: -71, SD: "none",
			Known: map[string]bool{"led": true, "privacy": true, "motion": true, "night": true, "wifi": true, "sd": true}}
	}
	return st, nil
}

func (c *fakeControls) set(s string) error {
	c.mu.Lock()
	block, err := c.block, c.failSet
	c.mu.Unlock()
	if block != nil {
		<-block
	}
	c.record(s)
	return err
}

func (c *fakeControls) SetLED(_ context.Context, d tapo.Device, on bool) error {
	return c.set("led " + d.DeviceID + " " + map[bool]string{true: "on", false: "off"}[on])
}
func (c *fakeControls) SetPrivacy(_ context.Context, d tapo.Device, on bool) error {
	return c.set("privacy " + map[bool]string{true: "on", false: "off"}[on])
}
func (c *fakeControls) SetMotion(_ context.Context, d tapo.Device, on bool, s string) error {
	return c.set("motion " + map[bool]string{true: "on", false: "off"}[on] + " " + s)
}
func (c *fakeControls) SetNight(_ context.Context, d tapo.Device, mode string) error {
	return c.set("night " + mode)
}
func (c *fakeControls) Reboot(_ context.Context, d tapo.Device) error {
	return c.set("reboot " + d.DeviceID)
}
func (c *fakeControls) PTZ(_ context.Context, d tapo.Device) ([]camctl.Preset, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.presets, c.ptz, nil
}
func (c *fakeControls) wait() {
	c.mu.Lock()
	block := c.block
	c.mu.Unlock()
	if block != nil {
		<-block
	}
}

func (c *fakeControls) Move(_ context.Context, d tapo.Device, dx, dy int) error {
	c.wait()
	c.mu.Lock()
	c.moves = append(c.moves, fmt.Sprintf("move %d,%d", dx, dy))
	c.mu.Unlock()
	return nil
}
func (c *fakeControls) StopMove(_ context.Context, d tapo.Device) error {
	c.wait()
	c.mu.Lock()
	c.moves = append(c.moves, "stop")
	c.mu.Unlock()
	return nil
}
func (c *fakeControls) GotoPreset(_ context.Context, d tapo.Device, id string) error {
	return c.set("goto " + id)
}
func (c *fakeControls) SavePreset(_ context.Context, d tapo.Device, name string) error {
	return c.set("save " + name)
}

// fakeEvents serves events (newest first) and pictures.
type fakeEvents struct {
	mu        sync.Mutex
	events    []tapo.Event
	lists     [][]string // cameras asked for
	befores   []time.Time
	snaps     []string
	snapGate  chan struct{}
	inflight  int
	maxFlight int
}

func (f *fakeEvents) List(_ context.Context, cams []string, before time.Time, n int) ([]tapo.Event, time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lists = append(f.lists, cams)
	f.befores = append(f.befores, before)
	var out []tapo.Event
	for _, e := range f.events {
		if (before.IsZero() || e.Time.Before(before)) && (len(cams) == 0 || cams[0] == e.DeviceID) {
			out = append(out, e)
		}
		if len(out) == n {
			break
		}
	}
	if len(out) == 0 {
		return nil, time.Time{}, nil
	}
	return out, out[len(out)-1].Time, nil
}

func (f *fakeEvents) Snapshot(_ context.Context, e tapo.Event) (image.Image, error) {
	f.mu.Lock()
	f.snaps = append(f.snaps, e.ID)
	f.inflight++
	f.maxFlight = max(f.maxFlight, f.inflight)
	gate := f.snapGate
	f.mu.Unlock()
	if gate != nil {
		<-gate
	}
	f.mu.Lock()
	f.inflight--
	f.mu.Unlock()
	return testPicture(320, 180, color.RGBA{200, 120, 60, 255}), nil
}

// fakeClip is a clip player that records what it was told.
type fakeClip struct {
	mu            sync.Mutex
	plays, closes int
	state         video.ClipState
	frame         *image.RGBA
	pos, dur      time.Duration
	err           error // why it failed (with ClipFailed)
}

func (c *fakeClip) Play()  { c.mu.Lock(); c.plays++; c.state = video.ClipPlaying; c.mu.Unlock() }
func (c *fakeClip) Pause() { c.mu.Lock(); c.state = video.ClipPaused; c.mu.Unlock() }
func (c *fakeClip) Seek(t time.Duration) {
	c.mu.Lock()
	c.pos = t
	c.mu.Unlock()
}
func (c *fakeClip) Close()                  { c.mu.Lock(); c.closes++; c.mu.Unlock() }
func (c *fakeClip) Frame() *image.RGBA      { c.mu.Lock(); defer c.mu.Unlock(); return c.frame }
func (c *fakeClip) State() video.ClipState  { c.mu.Lock(); defer c.mu.Unlock(); return c.state }
func (c *fakeClip) Err() error              { c.mu.Lock(); defer c.mu.Unlock(); return c.err }
func (c *fakeClip) Duration() time.Duration { return c.dur }
func (c *fakeClip) Position() time.Duration { c.mu.Lock(); defer c.mu.Unlock(); return c.pos }
