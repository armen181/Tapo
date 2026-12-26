package main

import (
	"slices"
	"testing"
)

func TestOpenFolderCmd(t *testing.T) {
	for _, c := range []struct {
		goos, path, name string
		args             []string
	}{
		{"linux", "/home/a/Pictures/Tapo/padest.png", "xdg-open", []string{"/home/a/Pictures/Tapo"}},
		{"freebsd", "/home/a/p.png", "xdg-open", []string{"/home/a"}},
		{"darwin", "/Users/a/Pictures/padest.png", "open", []string{"-R", "/Users/a/Pictures/padest.png"}},
		{"windows", `C:\Users\a b\Pictures\padest.png`, "explorer", []string{"/select,", `C:\Users\a b\Pictures\padest.png`}},
	} {
		name, args := openFolderCmd(c.goos, c.path)
		if name != c.name || !slices.Equal(args, c.args) {
			t.Errorf("%s: %s %q, want %s %q", c.goos, name, args, c.name, c.args)
		}
	}
}
