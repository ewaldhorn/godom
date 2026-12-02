package main

import (
	"strconv"

	"github.com/ewaldhorn/godom/colour"
	"github.com/ewaldhorn/godom/dom"
	"github.com/ewaldhorn/godom/html"
	"github.com/ewaldhorn/godom/ui"
	"github.com/ewaldhorn/godom/webgl/quads"
)

type AppState struct {
	Count      int
	AccentIdx  int
	ScrollY    float32
	DenseRows  bool
	CardRadius float32
	DraftItem  string
	Items      []string
}

func main() {
	dom.Init()

	parent := dom.GetElementByID("app")
	canvas := dom.CreateElement("canvas")
	dom.AddElementTo(parent, canvas)

	w, h, _ := dom.CanvasResizeToDisplaySize(canvas)
	if w <= 0 || h <= 0 {
		canvas.Set("width", 960)
		canvas.Set("height", 640)
	}

	accentNames := [4]string{"Cyan", "Violet", "Emerald", "Amber"}
	accentColours := [4]colour.Colour{
		{R: 56, G: 189, B: 248, A: 255},
		{R: 168, G: 85, B: 247, A: 255},
		{R: 52, G: 211, B: 153, A: 255},
		{R: 251, G: 191, B: 36, A: 255},
	}

	state := &AppState{
		CardRadius: 12,
		Items:      make([]string, 0, 32),
	}
	for i := range 14 {
		state.Items = append(state.Items, "Item "+strconv.Itoa(i+1)+": GPU accelerated row inside clipped scroll panel")
	}

	panelBg := quads.ColorFromColour(colour.Colour{R: 20, G: 26, B: 42, A: 255})
	panelBorder := quads.ColorFromColour(colour.Colour{R: 51, G: 65, B: 85, A: 255})
	cardBg := quads.ColorFromColour(colour.Colour{R: 27, G: 35, B: 56, A: 255})
	btnBg := quads.ColorFromColour(colour.Colour{R: 38, G: 50, B: 79, A: 255})
	btnHover := quads.ColorFromColour(colour.Colour{R: 56, G: 74, B: 115, A: 255})
	rowEven := quads.ColorFromColour(colour.Colour{R: 24, G: 31, B: 50, A: 255})
	rowOdd := quads.ColorFromColour(colour.Colour{R: 30, G: 39, B: 61, A: 255})
	shadowCol := [4]float32{0, 0, 0, 0.45}
	textPrimary := [4]float32{0.95, 0.97, 1.0, 1.0}
	textMuted := [4]float32{0.62, 0.70, 0.82, 1.0}

	addDraftItem := func() {
		if state.DraftItem == "" {
			n := len(state.Items) + 1
			state.Items = append(state.Items, "Item "+strconv.Itoa(n)+": Added from button click")
			return
		}
		n := len(state.Items) + 1
		state.Items = append(state.Items, "Item "+strconv.Itoa(n)+": "+state.DraftItem)
		state.DraftItem = ""
	}

	var app *ui.App
	var err error
	app, err = ui.NewApp(canvas, func(f *ui.Frame) {
		accent := quads.ColorFromColour(accentColours[state.AccentIdx])
		rad := state.CardRadius

		// Build header bar.
		statsText := "Rendered frames: " + strconv.Itoa(app.RenderedFrames()+1) +
			" (idle frames skip work) | Last quads: " + strconv.Itoa(app.LastQuadCount()) +
			" | Last ops: " + strconv.Itoa(app.LastOpCount())

		header := f.Div().Row().AlignCenter().PadXY(18, 14).Gap(12).
			Bg(panelBg).Border(1.5, panelBorder).Radius(rad).Shadow(3, 5, 12, shadowCol).
			Children(
				f.Div().Size(12, 28).Bg(accent).Radius(6),
				f.Div().Gap(2).Children(
					f.Text("Godom Hybrid WebGL2 UI").Font("600 18px sans-serif").Color(textPrimary),
					f.Text(statsText).Font("12px sans-serif").Color(textMuted),
				),
				f.Spacer(),
				f.Text("DPR "+strconv.FormatFloat(dom.DevicePixelRatio(), 'f', 1, 64)).Font("600 12px sans-serif").Color(accent),
			)

		// Build counter and controls row.
		counterCard := f.Div().Grow(1).Pad(16).Gap(10).
			Bg(cardBg).Border(1.5, accent).Radius(rad).Shadow(3, 6, 12, shadowCol).
			Children(
				f.Text("Counter State: "+strconv.Itoa(state.Count)).Font("600 16px sans-serif").Color(textPrimary),
				f.Text("Click buttons, toggle dense rows, or drag the corner radius slider below.").Font("12px sans-serif").Color(textMuted).Wrap(),
				f.Div().Row().Gap(8).Children(
					f.Button("Minus").Bg(btnBg).HoverBg(btnHover).Border(1, panelBorder).OnClick(func() {
						state.Count--
					}),
					f.Button("Plus").Bg(btnBg).HoverBg(btnHover).Border(1, accent).OnClick(func() {
						state.Count++
					}),
					f.Button("Reset").Bg(btnBg).HoverBg(btnHover).Border(1, panelBorder).OnClick(func() {
						state.Count = 0
					}),
				),
				f.Toggle("Dense list rows", &state.DenseRows, accent),
			)

		paletteButtons := make([]ui.View, 0, len(accentNames))
		for i, name := range accentNames {
			idx := i
			c := quads.ColorFromColour(accentColours[idx])
			bWidth := float32(1)
			bCol := panelBorder
			if idx == state.AccentIdx {
				bWidth = 2
				bCol = c
			}
			paletteButtons = append(paletteButtons,
				f.Button(name).Bg(btnBg).HoverBg(btnHover).Border(bWidth, bCol).OnClick(func() {
					state.AccentIdx = idx
				}),
			)
		}

		accentCard := f.Div().Grow(1).Pad(16).Gap(10).
			Bg(cardBg).Border(1.5, panelBorder).Radius(rad).Shadow(3, 6, 12, shadowCol).
			Children(
				f.Text("Theme and Corner Radius ("+strconv.Itoa(int(state.CardRadius+0.5))+"px)").Font("600 16px sans-serif").Color(textPrimary),
				f.Text("Zero allocation fluent builders layout into a flat arena and emit one instanced WebGL2 draw call.").Font("12px sans-serif").Color(textMuted).Wrap(),
				f.Div().Row().Gap(8).Children(paletteButtons...),
				f.Slider(&state.CardRadius, 0, 24, accent),
			)

		topRow := f.Div().Row().Gap(16).Children(counterCard, accentCard)

		// Build clipped scrolling list panel with live TextInput and scrollbar.
		rowH := float32(38)
		if state.DenseRows {
			rowH = 28
		}
		rowViews := make([]ui.View, 0, len(state.Items))
		for i, label := range state.Items {
			rowBg := rowEven
			if i%2 == 1 {
				rowBg = rowOdd
			}
			rowViews = append(rowViews,
				f.Div().Row().AlignCenter().H(rowH).PadXY(12, 4).Gap(10).Bg(rowBg).Radius(6).Children(
					f.Div().Size(6, rowH*0.48).Bg(accent).Radius(3),
					f.Text(label).Font("13px sans-serif").Color(textPrimary),
				),
			)
		}

		listViewport := f.Div().Grow(1).PadTRBL(8, 16, 8, 8).Gap(6).
			Bg([4]float32{0.05, 0.07, 0.12, 1}).Radius(8).
			BindScroll(&state.ScrollY).
			Children(rowViews...)

		listPanel := f.Div().Grow(1).Pad(16).Gap(12).
			Bg(panelBg).Border(1.5, panelBorder).Radius(rad).Shadow(3, 6, 12, shadowCol).
			Children(
				f.Div().Row().AlignCenter().Gap(10).Children(
					f.Text("Scrollable List ("+strconv.Itoa(len(state.Items))+" items)").Font("600 15px sans-serif").Color(textPrimary),
					f.TextInput("newItemInput", &state.DraftItem, "Type a new item and press Enter...", func(string) {
						addDraftItem()
					}).Grow(1).FocusBorder(accent),
					f.Button("Add Item").Bg(btnBg).HoverBg(btnHover).Border(1, accent).OnClick(addDraftItem),
				),
				listViewport,
			)

		// Root container fills viewport.
		f.Div().Fill().Pad(20).Gap(14).Children(header, topRow, listPanel)
	})
	if err != nil {
		dom.Log("ui.NewApp failed:", err.Error())
		html.P().Text("WebGL2 UI initialization failed: "+err.Error()).
			Attr("style", "color:#f87171;padding:24px;font:16px sans-serif").
			AppendTo(parent)
		select {}
	}

	app.Start()
	select {}
}
