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

// WidthClass is the window's width class (spec "Responsive rules", rev 5).
type WidthClass int

const (
	WCompact  WidthClass = iota // < 600 dp
	WMedium                     // 600–839 dp
	WExpanded                   // 840–1199 dp
	WLarge                      // 1200–1599 dp
	WXLarge                     // ≥ 1600 dp
)

func (c WidthClass) String() string {
	return [...]string{"compact", "medium", "expanded", "large", "extra-large"}[c]
}

func widthClass(w unit.Dp) WidthClass {
	switch {
	case w < 600:
		return WCompact
	case w < 840:
		return WMedium
	case w < 1200:
		return WExpanded
	case w < 1600:
		return WLarge
	}
	return WXLarge
}

// heightCompactDp: windows lower than this hide the recent events strip.
const heightCompactDp = 480

// tileColumns is clamp(width / 280 dp, 1, 6) camera tiles per row.
func tileColumns(w unit.Dp) int {
	return min(max(int(w/280), 1), 6)
}

// cardColumns is clamp(width / 260 dp, 1, 5).
func cardColumns(w unit.Dp) int {
	return min(max(int(w/260), 1), 5)
}

// widthDp is the available width in dp.
func widthDp(gtx layout.Context) unit.Dp {
	return unit.Dp(float32(gtx.Constraints.Max.X) / gtx.Metric.PxPerDp)
}
