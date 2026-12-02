// Package components provides reusable themed UI widgets, overlays, and charts
// built on top of the public godom ui API.
package components

import "github.com/ewaldhorn/godom/ui"

// ButtonVariant selects the visual hierarchy of a Button component.
type ButtonVariant uint8

const (
	VariantPrimary ButtonVariant = iota
	VariantSecondary
	VariantGhost
	VariantDanger
)

// Button creates a themed clickable button using the active Frame Theme.
func Button(f *ui.Frame, label string, variant ButtonVariant, onClick func()) ui.View {
	th := f.Theme()
	bg := th.Accent
	hoverBg := th.AccentHover
	border := th.Accent
	fg := th.OnAccent
	borderW := float32(1)

	switch variant {
	case VariantSecondary:
		bg = th.SurfaceAlt
		hoverBg = th.SurfaceHover
		border = th.Border
		fg = th.Text
	case VariantGhost:
		bg = [4]float32{}
		hoverBg = th.SurfaceAlt
		border = [4]float32{}
		fg = th.Text
		borderW = 0
	case VariantDanger:
		bg = th.Danger
		hoverBg = [4]float32{min(th.Danger[0]+0.08, 1), min(th.Danger[1]+0.08, 1), min(th.Danger[2]+0.08, 1), th.Danger[3]}
		border = th.Danger
		fg = [4]float32{1, 1, 1, 1}
	}

	v := f.Button(label).
		Font(th.FontBold).
		Color(fg).
		Bg(bg).
		HoverBg(hoverBg).
		Border(borderW, border).
		Radius(max(th.Radius-2, 4))
	if f.Breakpoint() == ui.BreakpointCompact {
		v.MinH(40)
	}
	if onClick != nil {
		v.OnClick(onClick)
	}
	return v
}

// Badge creates a compact status pill tinted around accent.
func Badge(f *ui.Frame, label string, accent [4]float32) ui.View {
	th := f.Theme()
	if accent[3] == 0 {
		accent = th.Accent
	}
	bg := [4]float32{accent[0], accent[1], accent[2], 0.16}
	return f.Div().Row().AlignCenter().PadXY(8, 3).Radius(999).
		Bg(bg).Border(1, [4]float32{accent[0], accent[1], accent[2], 0.5}).
		Child(f.Text(label).Font(th.FontSmall).Color(accent))
}

// Divider returns a 1px horizontal rule matching the active Theme border color.
func Divider(f *ui.Frame) ui.View {
	th := f.Theme()
	return f.Div().FillW().H(1).Bg(th.Border)
}
