package gui

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestSettings_RoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tapo-go", "settings.json")
	s := LoadSettings(path)
	if len(s.Grid) != 0 {
		t.Fatalf("defaults = %+v", s)
	}
	if s.GridLayout != 4 {
		t.Fatalf("default layout = %d, want 4", s.GridLayout)
	}
	s.Grid = []string{"a", "b", "c", "d"}
	s.GridLayout = 9
	s.Quality = map[string]string{"D1": "HD"}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	if got := LoadSettings(path); !slices.Equal(got.Grid, s.Grid) || got.GridLayout != 9 || got.Quality["D1"] != "HD" {
		t.Fatalf("loaded %+v", got)
	}
	if err := os.WriteFile(path, []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := LoadSettings(path); len(got.Grid) != 0 {
		t.Fatalf("broken file gave %+v, want defaults", got)
	}
}

func TestSettings_InvalidQuality(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	_ = os.WriteFile(path, []byte(`{"quality": {"D1": "4K", "D2": "VGA", "D3": "HD"}}`), 0o600)
	s := LoadSettings(path)
	if _, ok := s.Quality["D1"]; ok || s.Quality["D2"] != "VGA" || s.Quality["D3"] != "HD" {
		t.Fatalf("quality %v: unknown values must be dropped (HD is used), known kept", s.Quality)
	}
}
