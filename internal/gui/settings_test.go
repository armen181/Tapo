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
	s.Grid = []string{"a", "b", "c", "d"}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	if got := LoadSettings(path); !slices.Equal(got.Grid, s.Grid) {
		t.Fatalf("loaded %+v", got)
	}
	if err := os.WriteFile(path, []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := LoadSettings(path); len(got.Grid) != 0 {
		t.Fatalf("broken file gave %+v, want defaults", got)
	}
}
