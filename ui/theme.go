package ui

import (
	"github.com/ewaldhorn/godom/webgl/atlas"
	"github.com/ewaldhorn/godom/webgl/quads"
)

// Theme defines standard palette colors, spacing, and typography tokens read by
// UI components and user widgets via Frame.Theme().
type Theme struct {
	Background     [4]float32
	Surface        [4]float32
	SurfaceAlt     [4]float32
	SurfaceHover   [4]float32
	Border         [4]float32
	FocusBorder    [4]float32
	Text           [4]float32
	TextMuted      [4]float32
	OnAccent       [4]float32
	Accent         [4]float32
	AccentHover    [4]float32
	Success        [4]float32
	Warning        [4]float32
	Danger         [4]float32
	Shadow         [4]float32
	ScrollbarTrack [4]float32
	ScrollbarThumb [4]float32

	Radius      float32
	FontBody    string
	FontBold    string
	FontSmall   string
	FontHeading string
}

// DarkTheme returns the default slate dark color and typography preset.
func DarkTheme() Theme {
	return Theme{
		Background:     [4]float32{0.04, 0.05, 0.09, 1.0},
		Surface:        [4]float32{0.08, 0.10, 0.16, 1.0},
		SurfaceAlt:     [4]float32{0.11, 0.14, 0.22, 1.0},
		SurfaceHover:   [4]float32{0.16, 0.20, 0.31, 1.0},
		Border:         [4]float32{0.20, 0.25, 0.36, 1.0},
		FocusBorder:    [4]float32{0.22, 0.74, 0.97, 1.0},
		Text:           [4]float32{0.94, 0.96, 0.99, 1.0},
		TextMuted:      [4]float32{0.60, 0.68, 0.80, 1.0},
		OnAccent:       [4]float32{0.04, 0.07, 0.12, 1.0},
		Accent:         [4]float32{0.22, 0.74, 0.97, 1.0},
		AccentHover:    [4]float32{0.35, 0.82, 1.00, 1.0},
		Success:        [4]float32{0.20, 0.83, 0.60, 1.0},
		Warning:        [4]float32{0.98, 0.75, 0.14, 1.0},
		Danger:         [4]float32{0.94, 0.27, 0.27, 1.0},
		Shadow:         [4]float32{0.00, 0.00, 0.00, 0.45},
		ScrollbarTrack: [4]float32{1.00, 1.00, 1.00, 0.08},
		ScrollbarThumb: [4]float32{1.00, 1.00, 1.00, 0.32},
		Radius:         8,
		FontBody:       "13px sans-serif",
		FontBold:       "600 13px sans-serif",
		FontSmall:      "11px sans-serif",
		FontHeading:    "600 17px sans-serif",
	}
}

// LightTheme returns a clean high contrast light color and typography preset.
func LightTheme() Theme {
	return Theme{
		Background:     [4]float32{0.95, 0.96, 0.98, 1.0},
		Surface:        [4]float32{1.00, 1.00, 1.00, 1.0},
		SurfaceAlt:     [4]float32{0.92, 0.94, 0.97, 1.0},
		SurfaceHover:   [4]float32{0.86, 0.90, 0.95, 1.0},
		Border:         [4]float32{0.80, 0.84, 0.90, 1.0},
		FocusBorder:    [4]float32{0.02, 0.52, 0.82, 1.0},
		Text:           [4]float32{0.09, 0.12, 0.18, 1.0},
		TextMuted:      [4]float32{0.40, 0.46, 0.55, 1.0},
		OnAccent:       [4]float32{1.00, 1.00, 1.00, 1.0},
		Accent:         [4]float32{0.02, 0.52, 0.82, 1.0},
		AccentHover:    [4]float32{0.06, 0.62, 0.92, 1.0},
		Success:        [4]float32{0.06, 0.65, 0.45, 1.0},
		Warning:        [4]float32{0.85, 0.55, 0.05, 1.0},
		Danger:         [4]float32{0.84, 0.18, 0.22, 1.0},
		Shadow:         [4]float32{0.08, 0.12, 0.20, 0.16},
		ScrollbarTrack: [4]float32{0.00, 0.00, 0.00, 0.08},
		ScrollbarThumb: [4]float32{0.00, 0.00, 0.00, 0.30},
		Radius:         8,
		FontBody:       "13px sans-serif",
		FontBold:       "600 13px sans-serif",
		FontSmall:      "11px sans-serif",
		FontHeading:    "600 17px sans-serif",
	}
}

// Component is implemented by reusable UI widgets that render into a Frame.
type Component interface {
	Render(f *Frame) View
}

// PaintContext provides resolved layout bounds and drawing primitives for custom View.OnPaint callbacks.
// All coordinate helper methods accept local CSS pixels relative to (c.X, c.Y).
type PaintContext struct {
	X, Y, W, H       float32
	InnerX, InnerY   float32
	InnerW, InnerH   float32
	DPR              float64
	Scale            float32
	Hovered, Focused bool
	Theme            Theme
	Renderer         *quads.Renderer
	Atlas            *atlas.Atlas
}

// FillRect draws a filled rounded rectangle in local coordinates relative to (c.X, c.Y).
func (c PaintContext) FillRect(x, y, w, h, radius float32, col [4]float32) {
	if c.Renderer == nil || w <= 0 || h <= 0 || col[3] <= 0 {
		return
	}
	s := c.Scale
	c.Renderer.AddBox(quads.Box{
		X:            (c.X + x) * s,
		Y:            (c.Y + y) * s,
		W:            w * s,
		H:            h * s,
		Bg:           col,
		CornerRadius: radius * s,
	})
}

// StrokeRect draws a rounded rectangle with fill, border, and corner radius in local coordinates.
func (c PaintContext) StrokeRect(x, y, w, h, radius, borderW float32, fill, border [4]float32) {
	if c.Renderer == nil || w <= 0 || h <= 0 {
		return
	}
	s := c.Scale
	c.Renderer.AddBox(quads.Box{
		X:            (c.X + x) * s,
		Y:            (c.Y + y) * s,
		W:            w * s,
		H:            h * s,
		Bg:           fill,
		Border:       border,
		BorderWidth:  borderW * s,
		CornerRadius: radius * s,
	})
}

// DrawLine draws an anti aliased rounded cap line segment in local coordinates.
func (c PaintContext) DrawLine(x1, y1, x2, y2, thickness float32, col [4]float32) {
	if c.Renderer == nil || col[3] <= 0 {
		return
	}
	s := c.Scale
	c.Renderer.AddLine(
		(c.X+x1)*s,
		(c.Y+y1)*s,
		(c.X+x2)*s,
		(c.Y+y2)*s,
		thickness*s,
		col,
	)
}

// DrawCircle draws an anti aliased filled circle in local coordinates.
func (c PaintContext) DrawCircle(cx, cy, radius float32, col [4]float32) {
	if c.Renderer == nil || radius <= 0 || col[3] <= 0 {
		return
	}
	s := c.Scale
	c.Renderer.AddCircle((c.X+cx)*s, (c.Y+cy)*s, radius*s, col)
}

// MeasureText returns logical CSS pixel dimensions of text under font at the current DPR.
func (c PaintContext) MeasureText(font, text string) (w, h float32) {
	if c.Atlas == nil || text == "" {
		return 0, 0
	}
	return c.Atlas.MeasureTextRun(font, text, c.DPR)
}

// DrawText draws text at local top left position (x, y) and returns its CSS width and height.
func (c PaintContext) DrawText(font, text string, x, y float32, col [4]float32) (w, h float32) {
	if c.Renderer == nil || c.Atlas == nil || text == "" || col[3] <= 0 {
		return 0, 0
	}
	s := c.Scale
	penX := c.X + x
	baseY := c.Y + y
	for _, r := range text {
		g, ok := c.Atlas.EnsureGlyph(font, r, c.DPR)
		if ok && g.PixelW > 0 && g.PixelH > 0 {
			c.Renderer.AddTextMask(
				(penX+g.OffsetX)*s,
				baseY*s,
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
		h = max(h, g.LineHeight)
	}
	return penX - (c.X + x), h
}
