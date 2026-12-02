package main

import (
	"math"
	"strconv"
	"syscall/js"

	"github.com/ewaldhorn/godom/colour"
	"github.com/ewaldhorn/godom/dom"
	"github.com/ewaldhorn/godom/webgl"
	"github.com/ewaldhorn/godom/webgl/atlas"
	"github.com/ewaldhorn/godom/webgl/quads"
)

func drawText(renderer *quads.Renderer, textAtlas *atlas.Atlas, font, text string, x, y float32, dpr float64, col [4]float32) {
	entry, ok := textAtlas.EnsureText(font, text, dpr)
	if !ok || entry.PixelW <= 0 || entry.PixelH <= 0 {
		return
	}
	renderer.AddTextMask(x, y, entry.PixelW, entry.PixelH, entry.U0, entry.V0, entry.U1, entry.V1, col)
}

func main() {
	dom.Init()

	parent := dom.GetElementByID("app")
	canvas := dom.CreateElement("canvas")
	dom.AddElementTo(parent, canvas)

	w, h, _ := dom.CanvasResizeToDisplaySize(canvas)
	if w <= 0 || h <= 0 {
		w, h = 960, 640
		canvas.Set("width", w)
		canvas.Set("height", h)
	}

	glHandle := dom.CanvasGetWebGL2Context(canvas, dom.DefaultWebGLContextOptions())
	if !glHandle.IsValid() {
		hud := dom.GetElementByID("hud")
		if hud.IsValid() {
			hud.SetInnerText("WebGL2 is not supported in this browser.")
		}
		select {}
	}

	gl := webgl.NewContext(glHandle)
	cmd := webgl.NewCommandBuffer()

	renderer, err := quads.NewRenderer(gl, cmd)
	if err != nil {
		hud := dom.GetElementByID("hud")
		if hud.IsValid() {
			hud.SetInnerText("Shader error: " + err.Error())
		}
		select {}
	}
	textAtlas := atlas.New(gl, cmd, atlas.DefaultSize, atlas.DefaultSize)
	cmd.Flush(gl)

	cardAccents := [4]colour.Colour{
		{R: 56, G: 189, B: 248, A: 255},
		{R: 168, G: 85, B: 247, A: 255},
		{R: 52, G: 211, B: 153, A: 255},
		{R: 251, G: 191, B: 36, A: 255},
	}
	cardTitles := [4]string{
		"SDF Quads",
		"Glyph Atlas",
		"Clip Stack",
		"Single Flush",
	}
	cardSubtitles := [4]string{
		"Rounded borders and shadows",
		"Canvas2D native font shaping",
		"Nested scroll clipping",
		"One WASM to JS crossing",
	}

	var rowLabels [24]string
	for i := range rowLabels {
		rowLabels[i] = "Row " + strconv.Itoa(i+1) + ": Batched list item inside clipped viewport"
	}

	hud := dom.GetElementByID("hud")
	perf := js.Global().Get("performance")
	startMs := perf.Call("now").Float()
	frameCount := 0

	panelBg := quads.ColorFromColour(colour.Colour{R: 20, G: 26, B: 42, A: 255})
	panelBorder := quads.ColorFromColour(colour.Colour{R: 51, G: 65, B: 85, A: 255})
	cardBg := quads.ColorFromColour(colour.Colour{R: 27, G: 35, B: 56, A: 255})
	rowBgEven := quads.ColorFromColour(colour.Colour{R: 24, G: 31, B: 50, A: 255})
	rowBgOdd := quads.ColorFromColour(colour.Colour{R: 30, G: 39, B: 61, A: 255})
	textPrimary := [4]float32{0.95, 0.97, 1.0, 1.0}
	textMuted := [4]float32{0.62, 0.70, 0.82, 1.0}
	shadowCol := [4]float32{0.0, 0.0, 0.0, 0.45}

	dom.StartLoop(func() {
		curW, curH, _ := dom.CanvasResizeToDisplaySize(canvas)
		if curW <= 0 || curH <= 0 {
			return
		}
		dpr := dom.DevicePixelRatio()
		s := float32(dpr)
		t := (perf.Call("now").Float() - startMs) * 0.001

		textAtlas.ResetIfFull()
		renderer.Begin(float32(curW), float32(curH))

		pad := 24 * s
		usableW := max(float32(curW)-pad*2, 200*s)

		// Header card with directional shadow.
		headerH := 74 * s
		headerY := 52 * s
		renderer.AddShadow(pad+4*s, headerY+6*s, usableW, headerH, 12*s, 14*s, shadowCol)
		renderer.AddBox(quads.Box{
			X:            pad,
			Y:            headerY,
			W:            usableW,
			H:            headerH,
			Bg:           panelBg,
			Border:       panelBorder,
			BorderWidth:  1.5 * s,
			CornerRadius: 12 * s,
		})
		drawText(renderer, textAtlas, "600 20px sans-serif", "Godom WebGL2 Cards and Glyph Atlas", pad+18*s, headerY+14*s, dpr, textPrimary)
		drawText(renderer, textAtlas, "13px sans-serif", "Instanced signed distance field quads, native text atlas, and per instance clip stack", pad+18*s, headerY+44*s, dpr, textMuted)

		// Four animated feature cards.
		cardsY := headerY + headerH + 20*s
		cardGap := 14 * s
		cardW := max((usableW-cardGap*3)/4, 60*s)
		cardH := 104 * s

		for i := range 4 {
			cx := pad + float32(i)*(cardW+cardGap)
			pulse := float32(0.5 + 0.5*math.Sin(t*2.2+float64(i)*0.9))
			lift := pulse * 4 * s
			accent := quads.ColorFromColour(cardAccents[i])

			renderer.AddShadow(cx+3*s, cardsY-lift+8*s, cardW, cardH, 12*s, (10+pulse*6)*s, shadowCol)
			renderer.AddBox(quads.Box{
				X:            cx,
				Y:            cardsY - lift,
				W:            cardW,
				H:            cardH,
				Bg:           cardBg,
				Border:       accent,
				BorderWidth:  (1.5 + pulse*1.0) * s,
				CornerRadius: 12 * s,
			})
			renderer.AddBox(quads.Box{
				X:            cx + 14*s,
				Y:            cardsY - lift + 16*s,
				W:            28 * s,
				H:            6 * s,
				Bg:           accent,
				CornerRadius: 3 * s,
			})
			drawText(renderer, textAtlas, "600 15px sans-serif", cardTitles[i], cx+14*s, cardsY-lift+34*s, dpr, textPrimary)
			drawText(renderer, textAtlas, "12px sans-serif", cardSubtitles[i], cx+14*s, cardsY-lift+60*s, dpr, textMuted)
		}

		// Clipped scrolling list panel sharing the exact same instanced draw call.
		listY := cardsY + cardH + 22*s
		listH := max(float32(curH)-listY-pad, 120*s)
		renderer.AddShadow(pad+4*s, listY+6*s, usableW, listH, 12*s, 14*s, shadowCol)
		renderer.AddBox(quads.Box{
			X:            pad,
			Y:            listY,
			W:            usableW,
			H:            listH,
			Bg:           panelBg,
			Border:       panelBorder,
			BorderWidth:  1.5 * s,
			CornerRadius: 12 * s,
		})
		drawText(renderer, textAtlas, "600 14px sans-serif", "Clipped Scroll Viewport (Zero State Breaks)", pad+16*s, listY+14*s, dpr, textPrimary)

		innerX := pad + 12*s
		innerY := listY + 42*s
		innerW := usableW - 24*s
		innerH := max(listH-54*s, 20*s)

		renderer.PushClip(innerX, innerY, innerW, innerH)
		rowH := 36 * s
		rowGap := 6 * s
		pitch := rowH + rowGap
		totalH := float32(len(rowLabels)) * pitch
		scrollOffset := float32(math.Mod(t*36.0*float64(s), float64(totalH)))

		for i, label := range rowLabels {
			ry := innerY + float32(i)*pitch - scrollOffset
			if ry+rowH < innerY {
				ry += totalH
			}
			bg := rowBgEven
			if i%2 == 1 {
				bg = rowBgOdd
			}
			accent := quads.ColorFromColour(cardAccents[i%4])
			renderer.AddBox(quads.Box{
				X:            innerX,
				Y:            ry,
				W:            innerW,
				H:            rowH,
				Bg:           bg,
				CornerRadius: 6 * s,
			})
			renderer.AddBox(quads.Box{
				X:            innerX + 10*s,
				Y:            ry + 10*s,
				W:            6 * s,
				H:            rowH - 20*s,
				Bg:           accent,
				CornerRadius: 3 * s,
			})
			drawText(renderer, textAtlas, "13px sans-serif", label, innerX+26*s, ry+10*s, dpr, textPrimary)
		}
		renderer.PopClip()

		cmd.Reset()
		cmd.Viewport(0, 0, int32(curW), int32(curH))
		cmd.ClearColor(0.04, 0.05, 0.09, 1.0)
		cmd.Clear(webgl.COLOR_BUFFER_BIT)
		textAtlas.UploadIfDirty(cmd)
		renderer.Flush(cmd, textAtlas.Texture())

		ops := cmd.OpCount()
		bytes := cmd.Len()
		quadCount := renderer.Count()
		cmd.Flush(gl)

		frameCount++
		if hud.IsValid() && frameCount%10 == 1 {
			hud.SetInnerText(
				strconv.Itoa(quadCount) + " quads (1 draw call) | " +
					strconv.Itoa(textAtlas.Count()) + " cached strings | " +
					strconv.Itoa(ops) + " WebGL2 ops (" +
					strconv.Itoa(bytes) + " bytes) in 1 flush",
			)
		}
	})

	select {}
}
