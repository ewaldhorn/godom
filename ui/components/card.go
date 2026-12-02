package components

import "github.com/ewaldhorn/godom/ui"

// Card renders a themed elevated panel container with an optional heading and children.
func Card(f *ui.Frame, title string, children ...ui.View) ui.View {
	th := f.Theme()
	box := f.Div().Pad(16).Gap(10).
		Bg(th.Surface).
		Border(1, th.Border).
		Radius(th.Radius).
		Shadow(0, 4, 12, th.Shadow)

	if title != "" {
		box.Child(f.Text(title).Font(th.FontHeading).Color(th.Text))
	}
	return box.Children(children...)
}

// StatCard renders a compact metric summary tile with an accent bar, value readout, and subtitle.
func StatCard(f *ui.Frame, label, value, subtitle string, accent [4]float32) ui.View {
	th := f.Theme()
	if accent[3] == 0 {
		accent = th.Accent
	}
	return f.Div().Grow(1).Pad(14).Gap(6).
		Bg(th.Surface).
		Border(1, th.Border).
		Radius(th.Radius).
		Shadow(0, 3, 10, th.Shadow).
		Children(
			f.Div().Row().AlignCenter().Gap(8).Children(
				f.Div().Size(8, 8).Radius(4).Bg(accent),
				f.Text(label).Font(th.FontSmall).Color(th.TextMuted),
			),
			f.Text(value).Font("700 22px sans-serif").Color(th.Text),
			f.Text(subtitle).Font(th.FontSmall).Color(th.TextMuted),
		)
}

// ProgressBar renders a horizontal progress track filled to progress in [0, 1].
func ProgressBar(f *ui.Frame, progress float32, accent [4]float32) ui.View {
	th := f.Theme()
	clamped := min(max(progress, 0), 1)
	if accent[3] == 0 {
		accent = th.Accent
	}
	return f.Div().FillW().H(10).Radius(5).Bg(th.SurfaceAlt).
		OnPaint(func(ctx ui.PaintContext) {
			if clamped <= 0 {
				return
			}
			fillW := ctx.W * clamped
			if fillW < 4 && clamped > 0 {
				fillW = min(4, ctx.W)
			}
			ctx.FillRect(0, 0, fillW, ctx.H, ctx.H*0.5, accent)
		})
}
