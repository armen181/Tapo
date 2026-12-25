package gui

import (
	"gioui.org/layout"
	"gioui.org/unit"
)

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

// widthDp is the available width in dp.
func widthDp(gtx layout.Context) unit.Dp {
	return unit.Dp(float32(gtx.Constraints.Max.X) / gtx.Metric.PxPerDp)
}
