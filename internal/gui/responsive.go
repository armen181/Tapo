package gui

import (
	"gioui.org/layout"
	"gioui.org/unit"
)

// SizeClass is the window's width class (spec "Responsive rules").
type SizeClass int

const (
	Compact SizeClass = iota // < 600 dp
	Medium                   // 600–999 dp
	Wide                     // ≥ 1000 dp
)

func (s SizeClass) String() string { return [...]string{"compact", "medium", "wide"}[s] }

func sizeClass(w unit.Dp) SizeClass {
	switch {
	case w < 600:
		return Compact
	case w < 1000:
		return Medium
	}
	return Wide
}

// cardColumns is clamp(width / 260 dp, 1, 5).
func cardColumns(w unit.Dp) int {
	return min(max(int(w/260), 1), 5)
}

// widthDp is the available width in dp.
func widthDp(gtx layout.Context) unit.Dp {
	return unit.Dp(float32(gtx.Constraints.Max.X) / gtx.Metric.PxPerDp)
}
