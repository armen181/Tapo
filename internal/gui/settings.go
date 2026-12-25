package gui

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Settings persist between runs (spec: <UserConfigDir>/tapo-go/settings.json).
type Settings struct {
	Grid []string `json:"grid"` // device ids of the grid cells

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
	return s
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
