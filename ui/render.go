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

	if bg[3] > 0 || (n.BorderWidth > 0 && n.Border[3] > 0) {
		renderer.AddBox(quads.Box{
			X:            n.OutX * scale,
			Y:            n.OutY * scale,
			W:            n.OutW * scale,
			H:            n.OutH * scale,
			Bg:           bg,
			Border:       n.Border,
			BorderWidth:  n.BorderWidth * scale,
			CornerRadius: n.Radius * scale,
		})
	}

	if n.Text != "" && textAtlas != nil {
		innerX := n.OutX + n.PadLeft
		innerY := n.OutY + n.PadTop
		innerW := max(n.OutW-n.PadLeft-n.PadRight, 0)
		innerH := max(n.OutH-n.PadTop-n.PadBottom, 0)

		tx := innerX
		if n.TextCenter {
			tx += (innerW - n.textW) * 0.5
		}
		ty := innerY + (innerH-n.textH)*0.5

		penX := tx
		for _, r := range n.Text {
			g, ok := textAtlas.EnsureGlyph(n.Font, r, dpr)
			if ok && g.PixelW > 0 && g.PixelH > 0 {
				renderer.AddTextMask(
					(penX+g.OffsetX)*scale,
					ty*scale,
					g.PixelW,
					g.PixelH,
					g.U0,
					g.V0,
					g.U1,
					g.V1,
					n.TextColor,
				)
			}
			penX += g.Advance
		}
	}

	if n.Clip {
		renderer.PushClip(n.OutX*scale, n.OutY*scale, n.OutW*scale, n.OutH*scale)
		for cid := n.FirstChild; cid != -1; cid = f.nodes[cid].NextSibling {
			f.renderNode(cid, renderer, textAtlas, dpr, scale)
		}
		renderer.PopClip()
		return
	}

	for cid := n.FirstChild; cid != -1; cid = f.nodes[cid].NextSibling {
		f.renderNode(cid, renderer, textAtlas, dpr, scale)
	}
}
