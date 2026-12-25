package gui

import (
	"fmt"
	"image"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"tapo-go/internal/relay"
	"tapo-go/internal/tapo"
	"tapo-go/internal/video"
)

const infoWidth unit.Dp = 300

type infoRow struct{ Label, Value string }

// infoRows is what the info panel lists for a camera and its live stream.
func infoRows(d tapo.Device, f Feed, q relay.Quality) []infoRow {
	dash := func(s string) string {
		if s == "" {
			return "—"
		}
		return s
	}
	rows := []infoRow{
		{"Name", d.Name()},
		{"Model", dash(d.Model)},
		{"Firmware", dash(d.FwVersion)},
		{"Hardware", dash(d.HwVersion)},
		{"MAC", dash(d.MAC)},
		{"Device ID", dash(d.DeviceID)},
	}
	if d.IP != "" {
		rows = append(rows, infoRow{"IP", d.IP})
	}
	stream := "—"
	if f != nil && f.Status().State == video.Playing { // an old frame would mislead
		if img := f.Frame(); img != nil {
			b := img.Bounds()
			stream = fmt.Sprintf("%d×%d", b.Dx(), b.Dy())
			if fps := f.FrameRate(); fps > 0 {
				stream += fmt.Sprintf(" · %.0f fps", fps)
			}
			stream += " · " + qualityLabel(q)
		}
	}
	return append(rows, infoRow{"Stream", stream})
}

// qualityLabel is how a quality is called in the app.
func qualityLabel(q relay.Quality) string {
	if q == relay.QualityHD {
		return "HD"
	}
	return "SD"
}

// infoBeside: the info panel sits beside the video on wide windows; below
// that it is a bottom sheet, so the video keeps its room.
func infoBeside(w unit.Dp) bool { return sizeClass(w) == Wide }

// layoutInfoPanel is the info panel beside the video (wide windows).
func (u *UI) layoutInfoPanel(gtx layout.Context) layout.Dimensions {
	size := image.Pt(gtx.Dp(infoWidth), gtx.Constraints.Max.Y)
	gtx.Constraints = layout.Exact(size)
	paint.FillShape(gtx.Ops, colSurface, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, colBorder, clip.Rect{Max: image.Pt(gtx.Dp(1), size.Y)}.Op())
	gtx.Constraints.Min = image.Point{}
	layout.Inset{Left: 1}.Layout(gtx, u.infoContent)
	return layout.Dimensions{Size: size}
}

// layoutInfoSheet is the info panel as a bottom sheet (compact and medium).
func (u *UI) layoutInfoSheet(gtx layout.Context) {
	full := gtx.Constraints.Max
	c := gtx
	c.Constraints = layout.Constraints{Min: image.Pt(full.X, 0), Max: image.Pt(full.X, full.Y*6/10)}
	m := op.Record(gtx.Ops)
	dims := u.infoContent(c)
	call := m.Stop()
	h := dims.Size.Y
	defer op.Offset(image.Pt(0, full.Y-h)).Push(gtx.Ops).Pop()
	r := gtx.Dp(16)
	sheet := gtx
	sheet.Constraints = layout.Exact(image.Pt(full.X, h))
	// The sheet takes the pointer: clicks and the cursor never reach the video.
	u.cam.sheetPanel.Layout(sheet, func(gtx layout.Context) layout.Dimensions {
		pointer.CursorDefault.Add(gtx.Ops)
		paint.FillShape(gtx.Ops, colSurface, clip.RRect{Rect: image.Rect(0, 0, full.X, h+r), NW: r, NE: r}.Op(gtx.Ops))
		call.Add(gtx.Ops)
		return layout.Dimensions{Size: image.Pt(full.X, h)}
	})
}

// infoContent: header with a close button, then label / value rows.
func (u *UI) infoContent(gtx layout.Context) layout.Dimensions {
	if u.cam.closeInfo.Clicked(gtx) {
		u.cam.infoOpen = false
	}
	for i := range u.cam.tabs {
		if u.cam.tabs[i].Clicked(gtx) {
			u.cam.panelTab = i
		}
	}
	d, _ := u.device(u.cameraID)
	rows := infoRows(d, u.camFeed, u.cameraQuality(d.DeviceID))
	if u.cam.ctl.id == d.DeviceID {
		rows = append(rows, statusRows(u.cam.ctl.st)...)
	}
	u.cam.infoList.Axis = layout.Vertical
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Left: 20, Right: 8, Top: 8, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.segment(gtx, &u.cam.tabs[0], icInfo, "Info", u.cam.panelTab == 0, false)
					}),
					layout.Rigid(layout.Spacer{Width: 4}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.segment(gtx, &u.cam.tabs[1], icTune, "Controls", u.cam.panelTab == 1, false)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return iconButton(gtx, &u.cam.closeInfo, icClose, colTextDim, 20)
					}),
				)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if u.cam.panelTab == 1 {
				return u.layoutControlsTab(gtx)
			}
			list := material.List(u.th, &u.cam.infoList)
			list.AnchorStrategy = material.Overlay
			return list.Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
				return layout.Inset{Left: 20, Right: 20, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(88), gtx.Dp(20)))
							return u.label(unit.Sp(13), colTextDim, rows[i].Label).Layout(gtx)
						}),
						layout.Flexed(1, u.wrapLabel(unit.Sp(14), colText, rows[i].Value, text.Start).Layout),
					)
				})
			})
		}),
		layout.Rigid(layout.Spacer{Height: 12}.Layout),
	)
}
