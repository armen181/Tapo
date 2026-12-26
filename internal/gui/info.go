package gui

import (
	"fmt"
	"io"
	"strings"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/widget"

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

// copyable is the Info rows whose value copies with a click.
var copyable = map[string]bool{"MAC": true, "Device ID": true, "IP": true}

// infoBody is the Info tab: the camera, its connection and the stream, as
// inset groups of label / value rows; MAC, IP and Device ID copy on a click.
func (u *UI) infoBody(gtx layout.Context) layout.Dimensions {
	d, _ := u.device(u.cameraID)
	all := infoRows(d, u.camFeed, u.cameraQuality(d.DeviceID))
	for _, r := range all {
		if b := u.cam.copyBtns[r.Label]; b != nil && b.Clicked(gtx) && r.Value != "—" {
			gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(r.Value))})
			u.toastFor("Copied", 2*time.Second)
		}
	}
	type section struct {
		title string
		rows  []infoRow
	}
	secs := []section{{"Camera", all[:len(all)-1]}}
	if u.cam.ctl.id == d.DeviceID {
		if rows := statusRows(u.cam.ctl.st); len(rows) > 0 {
			secs = append(secs, section{"Connection", rows})
		}
	}
	secs = append(secs, section{"Stream", all[len(all)-1:]})
	var items []layout.Widget
	for _, sec := range secs {
		sec := sec
		items = append(items, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: gap4 + gap1, Right: gap4, Top: gap4, Bottom: 6}.Layout(gtx, u.text(tsCallout, colTextSecondary, sec.title).Layout)
		})
		rows := make([]layout.Widget, len(sec.rows))
		for i, r := range sec.rows {
			rows[i] = u.infoRowView(r)
		}
		items = append(items, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: gap3, Right: gap3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.groupFill(gtx, panelGroupFill(), rows...)
			})
		})
	}
	items = append(items, layout.Spacer{Height: gap4}.Layout)
	return u.scrollList(gtx, &u.cam.infoList, len(items), func(gtx layout.Context, i int) layout.Dimensions { return items[i](gtx) })
}

// infoRowView is one label / value row; copyable values are a button.
func (u *UI) infoRowView(r infoRow) layout.Widget {
	value := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(240))
		l := u.text(tsBody, colTextSecondary, r.Value)
		l.MaxLines, l.Alignment = 2, text.End
		return l.Layout(gtx)
	}
	if !copyable[r.Label] || r.Value == "—" {
		return func(gtx layout.Context) layout.Dimensions { return u.formRow(gtx, r.Label, "", value) }
	}
	if u.cam.copyBtns == nil {
		u.cam.copyBtns = map[string]*widget.Clickable{}
	}
	b := u.cam.copyBtns[r.Label]
	if b == nil {
		b = new(widget.Clickable)
		u.cam.copyBtns[r.Label] = b
	}
	return func(gtx layout.Context) layout.Dimensions {
		a := u.anim(b)
		var hovered bool
		d := b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.Button.Add(gtx.Ops)
			semantic.LabelOp("Copy " + r.Label).Add(gtx.Ops)
			hovered = b.Hovered()
			a.Hover.set(hovered, gtx.Now)
			m := op.Record(gtx.Ops)
			d := u.formRow(gtx, r.Label, "", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(value),
					layout.Rigid(layout.Spacer{Width: gap1}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.icon(gtx, icCopy, 14, colTextTertiary, false) }),
				)
			})
			c := m.Stop()
			if hv := a.Hover.value(gtx, hoverDur, u.reduceMotion()); hv > 0 {
				paint.FillShape(gtx.Ops, colorAlpha(colControlHover, uint8(160*hv)), clip.Rect{Max: d.Size}.Op())
			}
			c.Add(gtx.Ops)
			u.focusRing(gtx, b, d.Size, 6)
			return d
		})
		u.tooltip(gtx, b, "Copy", TipLeft, d.Size)
		return d
	}
}
