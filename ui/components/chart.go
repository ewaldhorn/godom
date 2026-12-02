package components

import (
	"fmt"

	"github.com/ewaldhorn/godom/ui"
)

func seriesRange(vals []float32, zeroFloor bool) (minV, maxV float32) {
	if len(vals) == 0 {
		return 0, 1
	}
	minV, maxV = vals[0], vals[0]
	for _, v := range vals[1:] {
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
	}
	if zeroFloor {
		if minV > 0 {
			minV = 0
		}
		if maxV < 0 {
			maxV = 0
		}
	}
	if maxV-minV < 1e-4 {
		maxV = minV + 1
	}
	return minV, maxV
}

func formatCompactNumber(v float32) string {
	av := v
	if av < 0 {
		av = -av
	}
	if av >= 100 || av == float32(int(v)) {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.1f", v)
}

// LineChart is an interactive GPU line graph rendered with ModeLine capsule strokes and point markers.
// Hovering highlights the nearest sample with a vertical crosshair and readout pill; clicking selects it.
type LineChart struct {
	Title       string
	Series      []float32
	Labels      []string
	Accent      [4]float32
	Height      float32
	SelectedIdx int
	OnSelect    func(index int)

	hoverActive bool
	hoverIdx    int
	lastW       float32
	lastH       float32
}

// NewLineChart constructs a LineChart with no initial selection (SelectedIdx = -1).
func NewLineChart(title string, series []float32, labels []string) *LineChart {
	return &LineChart{
		Title:       title,
		Series:      series,
		Labels:      labels,
		SelectedIdx: -1,
	}
}

// HoverIndex returns the currently hovered data index, or -1 if no point is hovered.
func (c *LineChart) HoverIndex() int {
	if !c.hoverActive {
		return -1
	}
	return c.hoverIdx
}

func (c *LineChart) plotArea(w, h float32) (px, py, pw, ph float32) {
	px = 42
	py = 14
	pw = max(w-px-16, 1)
	ph = max(h-py-28, 1)
	return px, py, pw, ph
}

func (c *LineChart) resolvedSize(f *ui.Frame, plotID int, fallbackH float32) (w, h float32) {
	if n := f.NodeAt(plotID); n != nil && n.OutW > 0 && n.OutH > 0 {
		return n.OutW, n.OutH
	}
	if c.lastW > 0 && c.lastH > 0 {
		return c.lastW, c.lastH
	}
	return 300, fallbackH
}

func (c *LineChart) nearestIndex(localX, w, h float32) int {
	n := len(c.Series)
	if n == 0 {
		return -1
	}
	if n == 1 {
		return 0
	}
	px, _, pw, _ := c.plotArea(w, h)
	t := min(max((localX-px)/pw, 0), 1)
	idx := int(t*float32(n-1) + 0.5)
	return min(max(idx, 0), n-1)
}

// Render builds the interactive chart view inside f.
func (c *LineChart) Render(f *ui.Frame) ui.View {
	th := f.Theme()
	accent := c.Accent
	if accent[3] == 0 {
		accent = th.Accent
	}
	chartH := c.Height
	if chartH <= 0 {
		chartH = 190
	}

	var plot ui.View
	plot = f.Div().FillW().H(chartH).Clip().Bg(th.SurfaceAlt).Radius(max(th.Radius-2, 4)).
		OnPaint(func(ctx ui.PaintContext) {
			c.lastW, c.lastH = ctx.W, ctx.H
			px, py, pw, ph := c.plotArea(ctx.W, ctx.H)
			minV, maxV := seriesRange(c.Series, false)
			span := maxV - minV

			gridCol := [4]float32{th.Border[0], th.Border[1], th.Border[2], 0.45}
			for step := range 4 {
				frac := float32(step) / 3.0
				gy := py + ph*(1.0-frac)
				ctx.DrawLine(px, gy, px+pw, gy, 1, gridCol)
				valLabel := formatCompactNumber(minV + span*frac)
				lw, lh := ctx.MeasureText(th.FontSmall, valLabel)
				ctx.DrawText(th.FontSmall, valLabel, max(px-lw-6, 4), gy-lh*0.5, th.TextMuted)
			}

			n := len(c.Series)
			if n == 0 {
				msg := "No data"
				mw, mh := ctx.MeasureText(th.FontBody, msg)
				ctx.DrawText(th.FontBody, msg, px+(pw-mw)*0.5, py+(ph-mh)*0.5, th.TextMuted)
				return
			}

			ptX := func(i int) float32 {
				if n == 1 {
					return px + pw*0.5
				}
				return px + (float32(i)/float32(n-1))*pw
			}
			ptY := func(i int) float32 {
				norm := (c.Series[i] - minV) / span
				return py + ph*(1.0-norm)
			}

			if c.hoverActive && c.hoverIdx >= 0 && c.hoverIdx < n {
				hx := ptX(c.hoverIdx)
				ctx.DrawLine(hx, py, hx, py+ph, 1, [4]float32{accent[0], accent[1], accent[2], 0.5})
			}

			for i := 0; i < n-1; i++ {
				ctx.DrawLine(ptX(i), ptY(i), ptX(i+1), ptY(i+1), 2.5, accent)
			}

			for i := range n {
				cx, cy := ptX(i), ptY(i)
				r := float32(3.5)
				if i == c.SelectedIdx {
					r = 5.5
					ctx.DrawCircle(cx, cy, r+2.5, [4]float32{accent[0], accent[1], accent[2], 0.28})
				}
				if c.hoverActive && i == c.hoverIdx {
					r = 6
					ctx.DrawCircle(cx, cy, r+2, th.Text)
				}
				ctx.DrawCircle(cx, cy, r, accent)
			}

			// Draw first, middle, and last X axis labels if available.
			if len(c.Labels) > 0 {
				labelIndices := [3]int{0, n / 2, n - 1}
				prevEnd := float32(-1e9)
				for _, li := range labelIndices {
					if li < 0 || li >= len(c.Labels) {
						continue
					}
					txt := c.Labels[li]
					tw, _ := ctx.MeasureText(th.FontSmall, txt)
					lx := min(max(ptX(li)-tw*0.5, px), px+pw-tw)
					if lx > prevEnd+8 {
						ctx.DrawText(th.FontSmall, txt, lx, py+ph+6, th.TextMuted)
						prevEnd = lx + tw
					}
				}
			}

			if c.hoverActive && c.hoverIdx >= 0 && c.hoverIdx < n {
				lbl := fmt.Sprintf("#%d", c.hoverIdx+1)
				if c.hoverIdx < len(c.Labels) && c.Labels[c.hoverIdx] != "" {
					lbl = c.Labels[c.hoverIdx]
				}
				tip := fmt.Sprintf("%s: %s", lbl, formatCompactNumber(c.Series[c.hoverIdx]))
				tw, thh := ctx.MeasureText(th.FontSmall, tip)
				boxW := tw + 14
				boxH := thh + 8
				tx := min(max(ptX(c.hoverIdx)-boxW*0.5, px), px+pw-boxW)
				ty := max(ptY(c.hoverIdx)-boxH-10, 4)
				ctx.StrokeRect(tx, ty, boxW, boxH, 5, 1, th.Surface, accent)
				ctx.DrawText(th.FontSmall, tip, tx+7, ty+4, th.Text)
			}
		}).
		OnPointerMove(func(lx, ly float32) {
			w, h := c.resolvedSize(f, plot.ID(), chartH)
			idx := c.nearestIndex(lx, w, h)
			if idx >= 0 {
				c.hoverActive = true
				c.hoverIdx = idx
			}
		}).
		OnPointerLeave(func() {
			c.hoverActive = false
		}).
		OnClickAt(func(lx, ly float32) {
			w, h := c.resolvedSize(f, plot.ID(), chartH)
			idx := c.nearestIndex(lx, w, h)
			if idx >= 0 {
				c.SelectedIdx = idx
				if c.OnSelect != nil {
					c.OnSelect(idx)
				}
			}
		})

	if c.Title == "" {
		return plot
	}
	return Card(f, c.Title, plot)
}

// BarChart is an interactive GPU vertical bar chart built with OnPaint and local pointer events.
type BarChart struct {
	Title       string
	Values      []float32
	Labels      []string
	Accent      [4]float32
	Height      float32
	SelectedIdx int
	OnSelect    func(index int)

	hoverActive bool
	hoverIdx    int
	lastW       float32
	lastH       float32
}

// NewBarChart constructs a BarChart with no initial selection (SelectedIdx = -1).
func NewBarChart(title string, values []float32, labels []string) *BarChart {
	return &BarChart{
		Title:       title,
		Values:      values,
		Labels:      labels,
		SelectedIdx: -1,
	}
}

// HoverIndex returns the currently hovered bar index, or -1 if none is hovered.
func (b *BarChart) HoverIndex() int {
	if !b.hoverActive {
		return -1
	}
	return b.hoverIdx
}

func (b *BarChart) plotArea(w, h float32) (px, py, pw, ph float32) {
	px = 40
	py = 14
	pw = max(w-px-14, 1)
	ph = max(h-py-28, 1)
	return px, py, pw, ph
}

func (b *BarChart) resolvedSize(f *ui.Frame, plotID int, fallbackH float32) (w, h float32) {
	if n := f.NodeAt(plotID); n != nil && n.OutW > 0 && n.OutH > 0 {
		return n.OutW, n.OutH
	}
	if b.lastW > 0 && b.lastH > 0 {
		return b.lastW, b.lastH
	}
	return 300, fallbackH
}

func (b *BarChart) barAt(localX, w, h float32) int {
	n := len(b.Values)
	if n == 0 {
		return -1
	}
	px, _, pw, _ := b.plotArea(w, h)
	slot := pw / float32(n)
	idx := int((localX - px) / max(slot, 1))
	return min(max(idx, 0), n-1)
}

// Render builds the interactive bar chart inside f.
func (b *BarChart) Render(f *ui.Frame) ui.View {
	th := f.Theme()
	accent := b.Accent
	if accent[3] == 0 {
		accent = th.Accent
	}
	chartH := b.Height
	if chartH <= 0 {
		chartH = 190
	}

	var plot ui.View
	plot = f.Div().FillW().H(chartH).Clip().Bg(th.SurfaceAlt).Radius(max(th.Radius-2, 4)).
		OnPaint(func(ctx ui.PaintContext) {
			b.lastW, b.lastH = ctx.W, ctx.H
			px, py, pw, ph := b.plotArea(ctx.W, ctx.H)
			minV, maxV := seriesRange(b.Values, true)
			span := maxV - minV

			gridCol := [4]float32{th.Border[0], th.Border[1], th.Border[2], 0.45}
			for step := range 4 {
				frac := float32(step) / 3.0
				gy := py + ph*(1.0-frac)
				ctx.DrawLine(px, gy, px+pw, gy, 1, gridCol)
				lbl := formatCompactNumber(minV + span*frac)
				lw, lh := ctx.MeasureText(th.FontSmall, lbl)
				ctx.DrawText(th.FontSmall, lbl, max(px-lw-6, 4), gy-lh*0.5, th.TextMuted)
			}

			n := len(b.Values)
			if n == 0 {
				msg := "No data"
				mw, mh := ctx.MeasureText(th.FontBody, msg)
				ctx.DrawText(th.FontBody, msg, px+(pw-mw)*0.5, py+(ph-mh)*0.5, th.TextMuted)
				return
			}
			zeroY := py + ph*(1.0-(0-minV)/span)
			slot := pw / float32(n)
			barW := max(slot*0.62, 4)

			for i, val := range b.Values {
				normY := py + ph*(1.0-min(max((val-minV)/span, 0), 1))
				by := min(normY, zeroY)
				bh := max(max(normY, zeroY)-by, 2)
				bx := px + float32(i)*slot + (slot-barW)*0.5

				col := accent
				if b.hoverActive && i == b.hoverIdx {
					col = th.AccentHover
				} else if i == b.SelectedIdx {
					col = th.Success
				}
				ctx.FillRect(bx, by, barW, bh, min(4, barW*0.5), col)

				if i < len(b.Labels) && b.Labels[i] != "" {
					tw, _ := ctx.MeasureText(th.FontSmall, b.Labels[i])
					ctx.DrawText(th.FontSmall, b.Labels[i], bx+(barW-tw)*0.5, py+ph+6, th.TextMuted)
				}
			}

			if b.hoverActive && b.hoverIdx >= 0 && b.hoverIdx < n {
				val := b.Values[b.hoverIdx]
				lbl := fmt.Sprintf("#%d", b.hoverIdx+1)
				if b.hoverIdx < len(b.Labels) && b.Labels[b.hoverIdx] != "" {
					lbl = b.Labels[b.hoverIdx]
				}
				tip := fmt.Sprintf("%s: %s", lbl, formatCompactNumber(val))
				tw, thh := ctx.MeasureText(th.FontSmall, tip)
				boxW := tw + 14
				boxH := thh + 8
				cx := px + float32(b.hoverIdx)*slot + slot*0.5
				tx := min(max(cx-boxW*0.5, px), px+pw-boxW)
				ty := float32(4)
				ctx.StrokeRect(tx, ty, boxW, boxH, 5, 1, th.Surface, accent)
				ctx.DrawText(th.FontSmall, tip, tx+7, ty+4, th.Text)
			}
		}).
		OnPointerMove(func(lx, ly float32) {
			w, h := b.resolvedSize(f, plot.ID(), chartH)
			idx := b.barAt(lx, w, h)
			if idx >= 0 {
				b.hoverActive = true
				b.hoverIdx = idx
			}
		}).
		OnPointerLeave(func() {
			b.hoverActive = false
		}).
		OnClickAt(func(lx, ly float32) {
			w, h := b.resolvedSize(f, plot.ID(), chartH)
			idx := b.barAt(lx, w, h)
			if idx >= 0 {
				b.SelectedIdx = idx
				if b.OnSelect != nil {
					b.OnSelect(idx)
				}
			}
		})

	if b.Title == "" {
		return plot
	}
	return Card(f, b.Title, plot)
}
