package components

import "github.com/ewaldhorn/godom/ui"

// Checkbox renders a themed clickable checkbox and label, drawing a checkmark via OnPaint.
func Checkbox(f *ui.Frame, label string, checked *bool, onChange ...func(bool)) ui.View {
	th := f.Theme()
	isChecked := checked != nil && *checked

	boxBg := th.SurfaceAlt
	boxBorder := th.Border
	if isChecked {
		boxBg = th.Accent
		boxBorder = th.Accent
	}

	box := f.Div().Size(18, 18).Radius(4).Bg(boxBg).Border(1.5, boxBorder).
		OnPaint(func(ctx ui.PaintContext) {
			if !isChecked {
				return
			}
			ctx.DrawLine(ctx.W*0.24, ctx.H*0.52, ctx.W*0.44, ctx.H*0.72, 2.2, th.OnAccent)
			ctx.DrawLine(ctx.W*0.44, ctx.H*0.72, ctx.W*0.78, ctx.H*0.30, 2.2, th.OnAccent)
		})

	row := f.Div().Row().AlignCenter().Gap(8).PadXY(6, 4).Radius(6).
		HoverBg(th.SurfaceAlt).
		Children(
			box,
			f.Text(label).Font(th.FontBody).Color(th.Text),
		)
	if f.Breakpoint() == ui.BreakpointCompact {
		row.MinH(40)
	}

	return row.OnClick(func() {
		if checked == nil {
			return
		}
		*checked = !*checked
		for _, cb := range onChange {
			if cb != nil {
				cb(*checked)
			}
		}
	})
}

// InputField renders a labeled single line text input styled with the active Theme.
func InputField(f *ui.Frame, key, label string, value *string, placeholder string, onSubmit func(string)) ui.View {
	th := f.Theme()
	input := f.TextInput(key, value, placeholder, onSubmit).
		FillW().
		Font(th.FontBody).
		Color(th.Text).
		Bg(th.SurfaceAlt).
		Border(1.5, th.Border).
		FocusBorder(th.FocusBorder).
		Caret(th.Text).
		Radius(max(th.Radius-2, 4))
	if f.Breakpoint() == ui.BreakpointCompact {
		input.MinH(40)
	}

	if label == "" {
		return input
	}
	return f.Div().Gap(5).Children(
		f.Text(label).Font(th.FontSmall).Color(th.TextMuted),
		input,
	)
}

// Tabs renders a segmented horizontal tab strip bound to activeIdx.
func Tabs(f *ui.Frame, labels []string, activeIdx *int, onChange ...func(int)) ui.View {
	th := f.Theme()
	cur := 0
	if activeIdx != nil {
		cur = *activeIdx
	}

	compact := f.Breakpoint() == ui.BreakpointCompact
	bar := f.Div().Row().FlexWrap().AlignCenter().Pad(4).Gap(4).
		Bg(th.SurfaceAlt).Border(1, th.Border).Radius(th.Radius)

	for i, lbl := range labels {
		idx := i
		btn := f.Button(lbl).PadXY(14, 7).Radius(max(th.Radius-3, 4)).Font(th.FontBold)
		if compact {
			btn.MinH(38)
		}
		if idx == cur {
			btn.Bg(th.Accent).HoverBg(th.AccentHover).Color(th.OnAccent)
		} else {
			btn.Bg([4]float32{}).HoverBg(th.SurfaceHover).Color(th.TextMuted)
		}
		btn.OnClick(func() {
			if activeIdx != nil {
				*activeIdx = idx
			}
			for _, cb := range onChange {
				if cb != nil {
					cb(idx)
				}
			}
		})
		bar.Child(btn)
	}
	return bar
}

// Select is a stateful dropdown component using Overlay to render its option menu above clipping layers.
type Select struct {
	Key      string
	Label    string
	Options  []string
	Selected int
	Open     bool
	Width    float32
	OnChange func(index int)

	anchorX float32
	anchorY float32
	anchorW float32
	anchorH float32
}

// Render builds the dropdown trigger and, when Open, registers the backdrop and floating menu overlay.
func (s *Select) Render(f *ui.Frame) ui.View {
	th := f.Theme()
	curText := s.Label
	if s.Selected >= 0 && s.Selected < len(s.Options) {
		curText = s.Options[s.Selected]
	}
	if curText == "" {
		curText = "Select option"
	}

	borderCol := th.Border
	if s.Open {
		borderCol = th.FocusBorder
	}

	compact := f.Breakpoint() == ui.BreakpointCompact
	triggerMinH := float32(36)
	if compact {
		triggerMinH = 42
	}

	var trigger ui.View
	trigger = f.Div().Row().AlignCenter().Justify(ui.JustifySpaceBetween).
		PadXY(12, 8).Gap(10).MinH(triggerMinH).
		Bg(th.SurfaceAlt).HoverBg(th.SurfaceHover).
		Border(1.5, borderCol).Radius(max(th.Radius-2, 4)).
		FocusKey(s.Key).
		FocusBorder(th.FocusBorder).
		Children(
			f.Text(curText).Font(th.FontBody).Color(th.Text),
			f.Div().Size(12, 12).OnPaint(func(ctx ui.PaintContext) {
				if s.Open {
					ctx.DrawLine(2, ctx.H*0.65, ctx.W*0.5, ctx.H*0.30, 1.8, th.TextMuted)
					ctx.DrawLine(ctx.W*0.5, ctx.H*0.30, ctx.W-2, ctx.H*0.65, 1.8, th.TextMuted)
				} else {
					ctx.DrawLine(2, ctx.H*0.35, ctx.W*0.5, ctx.H*0.70, 1.8, th.TextMuted)
					ctx.DrawLine(ctx.W*0.5, ctx.H*0.70, ctx.W-2, ctx.H*0.35, 1.8, th.TextMuted)
				}
			}),
		).
		OnPaint(func(ctx ui.PaintContext) {
			s.anchorX = ctx.X
			s.anchorY = ctx.Y
			s.anchorW = ctx.W
			s.anchorH = ctx.H
		}).
		OnClick(func() {
			if n := f.NodeAt(trigger.ID()); n != nil && n.OutW > 0 {
				s.anchorX = n.OutX
				s.anchorY = n.OutY
				s.anchorW = n.OutW
				s.anchorH = n.OutH
			}
			s.Open = !s.Open
		}).
		OnKey(func(key string) {
			switch key {
			case "Enter", " ":
				if n := f.NodeAt(trigger.ID()); n != nil && n.OutW > 0 {
					s.anchorX = n.OutX
					s.anchorY = n.OutY
					s.anchorW = n.OutW
					s.anchorH = n.OutH
				}
				s.Open = !s.Open
			case "Escape":
				s.Open = false
			}
		})

	if s.Width > 0 {
		w := s.Width
		if vw := f.ViewportW(); vw > 0 {
			w = min(w, max(vw-32, 140))
		}
		trigger.W(w)
	}

	if s.Open && len(s.Options) > 0 {
		backdrop := f.Div().Fill().OnClick(func() {
			s.Open = false
		})
		f.Overlay(backdrop)

		menuW := s.anchorW
		if menuW <= 0 {
			menuW = max(s.Width, 180)
		}
		if vw := f.ViewportW(); vw > 0 {
			menuW = min(menuW, max(vw-16, 140))
		}
		menuX := s.anchorX
		menuY := s.anchorY + max(s.anchorH, triggerMinH) + 4

		menu := f.Div().Pos(menuX, menuY).ClampToViewport().W(menuW).Pad(4).Gap(2).
			Bg(th.Surface).Border(1.5, th.FocusBorder).Radius(th.Radius).
			Shadow(0, 8, 18, th.Shadow).
			OnClick(func() {})

		for i, opt := range s.Options {
			idx := i
			rowBg := [4]float32{}
			fg := th.Text
			if idx == s.Selected {
				rowBg = th.SurfaceAlt
				fg = th.Accent
			}
			item := f.Div().Row().AlignCenter().PadXY(10, 7).Radius(max(th.Radius-3, 4)).
				Bg(rowBg).HoverBg(th.SurfaceHover).
				Child(f.Text(opt).Font(th.FontBody).Color(fg)).
				OnClick(func() {
					s.Selected = idx
					s.Open = false
					if s.OnChange != nil {
						s.OnChange(idx)
					}
				})
			if compact {
				item.MinH(40)
			}
			menu.Child(item)
		}
		f.Overlay(menu)
	}

	if s.Label == "" {
		return trigger
	}
	return f.Div().Gap(5).Children(
		f.Text(s.Label).Font(th.FontSmall).Color(th.TextMuted),
		trigger,
	)
}

// Modal is a stateful overlay dialog wrapper. When Open is true, Render attaches a dimmed
// click away backdrop and centered card overlay to f.
type Modal struct {
	Title   string
	Width   float32
	Open    bool
	OnClose func()
}

// Render mounts the modal overlay when m.Open is true and returns an empty View.
func (m *Modal) Render(f *ui.Frame, body ...ui.View) ui.View {
	if !m.Open {
		return ui.View{}
	}
	th := f.Theme()
	dialogW := m.Width
	if dialogW <= 0 {
		dialogW = 420
	}
	if vw := f.ViewportW(); vw > 0 {
		dialogW = min(dialogW, max(vw-24, 200))
	}
	pad := float32(18)
	if f.Breakpoint() == ui.BreakpointCompact {
		pad = 14
	}

	closeModal := func() {
		m.Open = false
		if m.OnClose != nil {
			m.OnClose()
		}
	}

	dialog := f.Div().W(dialogW).Pad(pad).Gap(12).
		Bg(th.Surface).Border(1.5, th.Border).Radius(th.Radius).
		Shadow(0, 12, 28, th.Shadow).
		OnClick(func() {}).
		Children(
			f.Div().Row().FlexWrap().AlignCenter().Justify(ui.JustifySpaceBetween).Gap(8).Children(
				f.Text(m.Title).Font(th.FontHeading).Color(th.Text),
				Button(f, "Close", VariantGhost, closeModal),
			),
			Divider(f),
		).
		Children(body...)

	backdrop := f.Div().Fill().AlignCenter().Justify(ui.JustifyCenter).
		Bg([4]float32{0, 0, 0, 0.55}).
		OnClick(closeModal).
		Child(dialog)

	f.Overlay(backdrop)
	return ui.View{}
}
