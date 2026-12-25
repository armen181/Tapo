package gui

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Settings persist between runs (spec: <UserConfigDir>/tapo-go/settings.json).
type Settings struct {
	Grid       []string          `json:"grid"`              // device ids of the grid cells
	GridLayout int               `json:"gridLayout"`        // 1, 4 or 9 cells
	Quality    map[string]string `json:"quality,omitempty"` // device id → "HD" / "VGA"
	Vol        *float64          `json:"volume,omitempty"`  // listening volume 0..1 (nil: full)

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
