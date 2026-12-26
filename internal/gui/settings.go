package gui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// Settings persist between runs (spec: <UserConfigDir>/tapo-go/settings.json).
type Settings struct {
	Grid               []string          `json:"grid"`                // device ids of the grid cells
	GridLayout         int               `json:"gridLayout"`          // 1, 4 or 9 cells
	Quality            map[string]string `json:"quality,omitempty"`   // device id → "HD" / "VGA"
	Vol                *float64          `json:"volume,omitempty"`    // listening volume 0..1 (nil: full)
	Alerts             map[string]bool   `json:"alerts,omitempty"`    // device id → false when alerts are off
	TextScale          float64           `json:"textScale,omitempty"` // one of textScales; 0 = 100 %
	ReduceMotion       bool              `json:"reduceMotion,omitempty"`
	DefQuality         string            `json:"defaultQuality,omitempty"`     // quality for cameras opened the first time: "" (HD) or "VGA"
	KeepControls       bool              `json:"keepControls,omitempty"`       // video controls never auto-hide
	NoSingleKeys       bool              `json:"noSingleKeys,omitempty"`       // single-key shortcuts turned off
	Panel              string            `json:"panel,omitempty"`              // camera panel: "" never set, "none" closed, else its tab
	LiveView           string            `json:"liveView,omitempty"`           // "" / "cameras" or "grid"
	Appearance         string            `json:"appearance,omitempty"`         // "" (follow the system), "light" or "dark"
	Accent             string            `json:"accent,omitempty"`             // "" (the system's) or an accent ID
	SidebarW           int               `json:"sidebarWidth,omitempty"`       // dp, 200–320; 0 = 232
	HideSidebar        bool              `json:"hideSidebar,omitempty"`        // the library screens' sidebar is hidden
	SidebarInCamera    bool              `json:"sidebarInCamera,omitempty"`    // the camera view shows the sidebar
	ReduceTransparency bool              `json:"reduceTransparency,omitempty"` // solid surfaces, no blur over video
	EventsSeenAt       time.Time         `json:"eventsSeenAt,omitzero"`        // the last visit to Events: newer rows get a dot
	LastScheme         string            `json:"lastScheme,omitempty"`         // the system's light/dark last read: the first frames use it

	path string
}

// LoadSettings reads path; a missing or broken file gives the defaults.
func LoadSettings(path string) *Settings {
	s := &Settings{path: path}
	if raw, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(raw, s) != nil {
			*s = Settings{path: path}
		}
	}
	if s.GridLayout != 1 && s.GridLayout != 4 && s.GridLayout != 9 {
		s.GridLayout = 4
	}
	if s.TextScale != 0 && !validTextScale(s.TextScale) {
		s.TextScale = 0
	}
	if s.DefQuality != "VGA" {
		s.DefQuality = ""
	}
	switch s.Panel {
	case "", "none", "controls", "ptz", "events", "info":
	default:
		s.Panel = ""
	}
	if s.LiveView != "cameras" && s.LiveView != "grid" {
		s.LiveView = ""
	}
	if s.SidebarW != 0 && (s.SidebarW < sidebarMinW || s.SidebarW > sidebarMaxW) {
		s.SidebarW = 0
	}
	if s.Appearance != "light" && s.Appearance != "dark" {
		s.Appearance = ""
	}
	if !validAccent(s.Accent) {
		s.Accent = ""
	}
	if s.Quality == nil {
		s.Quality = map[string]string{}
	}
	for id, q := range s.Quality {
		if q != "HD" && q != "VGA" {
			delete(s.Quality, id) // unknown (hand-edited): the default HD applies
		}
	}
	return s
}

// AlertOn reports whether a camera's events raise desktop alerts (on
// unless turned off).
func (s *Settings) AlertOn(id string) bool {
	on, set := s.Alerts[id]
	return !set || on
}

// SetAlert turns a camera's desktop alerts on or off.
func (s *Settings) SetAlert(id string, on bool) {
	if s.Alerts == nil {
		s.Alerts = map[string]bool{}
	}
	if on {
		delete(s.Alerts, id)
	} else {
		s.Alerts[id] = false
	}
}

// Volume is the listening volume (full until changed).
func (s *Settings) Volume() float64 {
	if s.Vol == nil {
		return 1
	}
	return *s.Vol
}

// SetVolume remembers the listening volume.
func (s *Settings) SetVolume(v float64) { s.Vol = &v }

// clone is a deep copy, safe to save from another goroutine.
func (s *Settings) clone() Settings {
	c := *s
	if s.Vol != nil {
		v := *s.Vol
		c.Vol = &v
	}
	c.Grid = append([]string(nil), s.Grid...)
	c.Quality = make(map[string]string, len(s.Quality))
	for k, v := range s.Quality {
		c.Quality[k] = v
	}
	c.Alerts = make(map[string]bool, len(s.Alerts))
	for k, v := range s.Alerts {
		c.Alerts[k] = v
	}
	return c
}

// Save writes the settings atomically (temp file + rename).
func (s *Settings) Save() error {
	if s.path == "" {
		return nil
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
