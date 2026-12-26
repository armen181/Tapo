package gui

import (
	"fmt"

	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/widget/material"

	"tapo-go/internal/relay"
	"tapo-go/internal/tapo"
	"tapo-go/internal/video"
)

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

// infoBody is the Info tab: the camera, its connection and the stream,
// as label / value rows.
func (u *UI) infoBody(gtx layout.Context) layout.Dimensions {
	d, _ := u.device(u.cameraID)
	all := infoRows(d, u.camFeed, u.cameraQuality(d.DeviceID))
	type item struct {
		header string
		row    infoRow
	}
	var items []item
	items = append(items, item{header: "Camera"})
	for _, r := range all[:len(all)-1] {
		items = append(items, item{row: r})
	}
	if u.cam.ctl.id == d.DeviceID {
		if rows := statusRows(u.cam.ctl.st); len(rows) > 0 {
			items = append(items, item{header: "Connection"})
			for _, r := range rows {
				items = append(items, item{row: r})
			}
		}
	}
	items = append(items, item{header: "Stream"}, item{row: all[len(all)-1]})
	u.cam.infoList.Axis = layout.Vertical
	list := material.List(u.th, &u.cam.infoList)
	list.AnchorStrategy = material.Overlay
	return list.Layout(gtx, len(items), func(gtx layout.Context, i int) layout.Dimensions {
		it := items[i]
		if it.header != "" {
			return layout.Inset{Left: gap4, Right: gap4, Top: gap4, Bottom: gap1}.Layout(gtx, u.text(tsCallout, colTextSecondary, it.header).Layout)
		}
		return layout.Inset{Left: gap4, Right: gap4, Top: 5, Bottom: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(96), gtx.Dp(96)
					return u.text(tsCaption, colTextSecondary, it.row.Label).Layout(gtx)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.text(tsBody, colText, it.row.Value)
					l.MaxLines, l.Alignment = 3, text.Start
					return l.Layout(gtx)
				}),
			)
		})
	})
}
