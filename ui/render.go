package ui

import (
	"github.com/ewaldhorn/godom/webgl/atlas"
	"github.com/ewaldhorn/godom/webgl/quads"
)

type atlasMeasurer struct {
	atlas *atlas.Atlas
}

func (m atlasMeasurer) MeasureText(font, text string, dpr float64) (w, h float32) {
	return m.atlas.MeasureTextRun(font, text, dpr)
}

// Render emits instanced quad draw primitives for the laid out tree into renderer.
func (f *Frame) Render(renderer *quads.Renderer, textAtlas *atlas.Atlas, dpr float64) {
	if f.root < 0 || f.root >= len(f.nodes) {
		return
	}
	scale := float32(max(dpr, 1.0))
	f.renderNode(f.root, renderer, textAtlas, dpr, scale)
}

func (f *Frame) emitTextLine(renderer *quads.Renderer, textAtlas *atlas.Atlas, font, line string, x, y float32, dpr float64, scale float32, col [4]float32) float32 {
	penX := x
	for _, r := range line {
		g, ok := textAtlas.EnsureGlyph(font, r, dpr)
		if ok && g.PixelW > 0 && g.PixelH > 0 {
			renderer.AddTextMask(
				(penX+g.OffsetX)*scale,
				y*scale,
				g.PixelW,
				g.PixelH,
				g.U0,
				g.V0,
				g.U1,
				g.V1,
				col,
			)
		}
		penX += g.Advance
	}
	return penX
}

func (f *Frame) renderNode(id int, renderer *quads.Renderer, textAtlas *atlas.Atlas, dpr float64, scale float32) {
	n := &f.nodes[id]

	if n.ShadowBlur > 0 && n.ShadowColor[3] > 0 {
		renderer.AddShadow(
			(n.OutX+n.ShadowOffsetX)*scale,
			(n.OutY+n.ShadowOffsetY)*scale,
			n.OutW*scale,
			n.OutH*scale,
			n.Radius*scale,
			n.ShadowBlur*scale,
			n.ShadowColor,
		)
	}

	bg := n.Bg
	if n.Hovered && n.HasHoverBg {
		bg = n.HoverBg
	}

	border := n.Border
	borderW := n.BorderWidth
	if n.FocusKey != "" && n.FocusKey == f.focusedKey && n.HasFocusBorder {
		border = n.FocusBorder
		borderW = max(borderW, 2)
	}

	if bg[3] > 0 || (borderW > 0 && border[3] > 0) {
		renderer.AddBox(quads.Box{
			X:            n.OutX * scale,
			Y:            n.OutY * scale,
			W:            n.OutW * scale,
			H:            n.OutH * scale,
			Bg:           bg,
			Border:       border,
			BorderWidth:  borderW * scale,
			CornerRadius: n.Radius * scale,
		})
	}

	innerX := n.OutX + n.PadLeft
	innerY := n.OutY + n.PadTop
	innerW := max(n.OutW-n.PadLeft-n.PadRight, 0)
	innerH := max(n.OutH-n.PadTop-n.PadBottom, 0)

	if textAtlas != nil {
		switch {
		case n.LineCount > 0 && n.FirstLine >= 0 && n.FirstLine+n.LineCount <= len(f.lines):
			_, lineH := textAtlas.MeasureTextRun(n.Font, "Hg", dpr)
			if lineH <= 0 {
				lineH = 16
			}
			lineY := innerY
			for idx := n.FirstLine; idx < n.FirstLine+n.LineCount; idx++ {
				line := f.lines[idx]
				tx := innerX
				if n.TextCenter {
					tx += (innerW - line.width) * 0.5
				}
				f.emitTextLine(renderer, textAtlas, n.Font, n.Text[line.start:line.end], tx, lineY, dpr, scale, n.TextColor)
				lineY += lineH + n.LineGap
			}

		case n.Text != "":
			tx := innerX
			if n.TextCenter {
				tx += (innerW - n.textW) * 0.5
			}
			ty := innerY + (innerH-n.textH)*0.5
			endX := f.emitTextLine(renderer, textAtlas, n.Font, n.Text, tx, ty, dpr, scale, n.TextColor)
			if n.ShowCaret && n.FocusKey != "" && n.FocusKey == f.focusedKey {
				caretH := max(n.textH-4, 12)
				caretY := innerY + (innerH-caretH)*0.5
				renderer.AddBox(quads.Box{
					X:  (endX + 1) * scale,
					Y:  caretY * scale,
					W:  2 * scale,
					H:  caretH * scale,
					Bg: n.CaretColor,
				})
			}

		case n.Placeholder != "":
			tx := innerX
			if n.TextCenter {
				tx += (innerW - n.textW) * 0.5
			}
			ty := innerY + (innerH-n.textH)*0.5
			f.emitTextLine(renderer, textAtlas, n.Font, n.Placeholder, tx, ty, dpr, scale, n.PlaceholderColor)
			if n.ShowCaret && n.FocusKey != "" && n.FocusKey == f.focusedKey {
				caretH := max(n.textH-4, 12)
				caretY := innerY + (innerH-caretH)*0.5
				renderer.AddBox(quads.Box{
					X:  (innerX + 1) * scale,
					Y:  caretY * scale,
					W:  2 * scale,
					H:  caretH * scale,
					Bg: n.CaretColor,
				})
			}
		}
	}

	if n.Clip {
		renderer.PushClip(n.OutX*scale, n.OutY*scale, n.OutW*scale, n.OutH*scale)
		for cid := n.FirstChild; cid != -1; cid = f.nodes[cid].NextSibling {
			f.renderNode(cid, renderer, textAtlas, dpr, scale)
		}
		renderer.PopClip()
	} else {
		for cid := n.FirstChild; cid != -1; cid = f.nodes[cid].NextSibling {
			f.renderNode(cid, renderer, textAtlas, dpr, scale)
		}
	}

	if n.ShowScrollbar && n.contentH > innerH && innerH > 0 {
		const barW = float32(6)
		barX := n.OutX + n.OutW - barW - 3
		trackY := innerY
		trackH := innerH
		thumbH := max((innerH/n.contentH)*trackH, 24)
		maxScroll := max(n.contentH-innerH, 1)
		frac := min(max(n.ScrollY/maxScroll, 0), 1)
		thumbY := trackY + frac*(trackH-thumbH)

		renderer.AddBox(quads.Box{
			X:            barX * scale,
			Y:            trackY * scale,
			W:            barW * scale,
			H:            trackH * scale,
			Bg:           n.ScrollbarTrack,
			CornerRadius: (barW * 0.5) * scale,
		})
		renderer.AddBox(quads.Box{
			X:            barX * scale,
			Y:            thumbY * scale,
			W:            barW * scale,
			H:            thumbH * scale,
			Bg:           n.ScrollbarThumb,
			CornerRadius: (barW * 0.5) * scale,
		})
	}
}
