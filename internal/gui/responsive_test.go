package gui

import (
	"testing"

	"gioui.org/unit"
)

func TestSizeClass(t *testing.T) {
	for w, want := range map[unit.Dp]SizeClass{0: Compact, 599: Compact, 600: Medium, 999: Medium, 1000: Wide, 4000: Wide} {
		if got := sizeClass(w); got != want {
			t.Errorf("sizeClass(%v) = %v, want %v", w, got, want)
		}
	}
}

func TestCardColumns(t *testing.T) {
	for w, want := range map[unit.Dp]int{300: 1, 520: 2, 800: 3, 1300: 5, 3000: 5} {
		if got := cardColumns(w); got != want {
			t.Errorf("cardColumns(%v) = %d, want %d", w, got, want)
		}
	}
}
