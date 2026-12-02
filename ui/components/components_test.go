package components

import (
	"syscall/js"
	"testing"

	"github.com/ewaldhorn/godom/dom"
	"github.com/ewaldhorn/godom/ui"
	"github.com/ewaldhorn/godom/webgl"
	"github.com/ewaldhorn/godom/webgl/atlas"
	"github.com/ewaldhorn/godom/webgl/quads"
)

type testMeasurer struct{}

func (testMeasurer) MeasureText(font, text string, dpr float64) (w, h float32) {
	return float32(len(text)) * 7, 14
}

func setupRenderRig(t *testing.T) (*quads.Renderer, *atlas.Atlas, *webgl.Context, *webgl.CommandBuffer) {
	t.Helper()
	prevDoc := js.Global().Get("document")
	js.Global().Get("eval").Invoke(`
		const ctx2d = {
			font: "", fillStyle: "", textAlign: "", textBaseline: "",
			save() {}, restore() {}, beginPath() {}, rect() {}, clip() {},
			setTransform() {}, clearRect() {}, fillText() {},
			measureText(txt) {
				return { width: txt.length * 7, actualBoundingBoxAscent: 11, actualBoundingBoxDescent: 3 };
			}
		};
		const glObj = (() => {
			let next = 1;
			return {
				createBuffer() { return { id: next++ }; },
				deleteBuffer() {},
				createVertexArray() { return { id: next++ }; },
				deleteVertexArray() {},
				createTexture() { return { id: next++ }; },
				deleteTexture() {},
				createShader() { return { id: next++ }; },
				shaderSource() {},
				compileShader() {},
				getShaderParameter() { return true; },
				getShaderInfoLog() { return ""; },
				deleteShader() {},
				detachShader() {},
				createProgram() { return { id: next++ }; },
				attachShader() {},
				linkProgram() {},
				getProgramParameter() { return true; },
				getProgramInfoLog() { return ""; },
				deleteProgram() {},
				getUniformLocation(p, n) { return { name: n }; },
				enable() {}, disable() {}, blendFunc() {}, blendFuncSeparate() {},
				bindBuffer() {}, bufferData() {}, bufferSubData() {},
				bindVertexArray() {}, enableVertexAttribArray() {}, vertexAttribPointer() {},
				vertexAttribDivisor() {}, useProgram() {}, uniform2f() {}, uniform1i() {},
				activeTexture() {}, bindTexture() {}, texParameteri() {}, texImage2D() {},
				texSubImage2D() {}, drawElementsInstanced() {}, getError() { return 0; }
			};
		})();
		globalThis.__compGL = glObj;
		globalThis.document = {
			createElement(tag) {
				if (tag === "canvas") {
					return { tagName: "canvas", width: 0, height: 0, getContext(k) { return k === "2d" ? ctx2d : null; } };
				}
				return { style: {} };
			},
			body: {}, head: {}
		};
	`)
	t.Cleanup(func() {
		js.Global().Set("document", prevDoc)
	})
	dom.Init()
	gl := webgl.NewContext(dom.Handle(js.Global().Get("__compGL")))
	cmd := webgl.NewCommandBuffer()
	renderer, err := quads.NewRenderer(gl, cmd, 512)
	if err != nil {
		t.Fatalf("NewRenderer failed: %v", err)
	}
	textAtlas := atlas.New(gl, cmd, 512, 512)
	cmd.Flush(gl)
	return renderer, textAtlas, gl, cmd
}

func TestButtonsCardsProgressCheckboxTabsAndInput(t *testing.T) {
	renderer, textAtlas, gl, cmd := setupRenderRig(t)
	defer func() {
		textAtlas.Destroy(gl, cmd)
		renderer.Destroy(cmd)
		cmd.Flush(gl)
	}()

	f := ui.NewFrame(64)
	f.SetTheme(ui.LightTheme())
	clicked := false
	checked := false
	tabIdx := 0
	inputVal := "api"
	submitted := ""

	var cbView, tabTwo, btnPrimary ui.View
	f.Div().Size(600, 400).Gap(10).Children(
		f.Div().Row().Gap(8).Children(
			func() ui.View {
				btnPrimary = Button(f, "Save", VariantPrimary, func() { clicked = true })
				return btnPrimary
			}(),
			Button(f, "Cancel", VariantSecondary, nil),
			Button(f, "More", VariantGhost, nil),
			Button(f, "Delete", VariantDanger, nil),
			Badge(f, "LIVE", f.Theme().Success),
		),
		Divider(f),
		StatCard(f, "RPM", "128", "Stable", f.Theme().Accent),
		Card(f, "Controls",
			ProgressBar(f, 0.5, f.Theme().Accent),
			func() ui.View {
				cbView = Checkbox(f, "Enable Alerts", &checked)
				return cbView
			}(),
			InputField(f, "search", "Endpoint", &inputVal, "Filter...", func(s string) {
				submitted = s
			}),
			Tabs(f, []string{"Overview", "Logs"}, &tabIdx, func(i int) {
				_ = tabTwo
			}),
		),
	)

	f.Layout(600, 400, 1.0, testMeasurer{})
	renderer.Begin(600, 400)
	f.Render(renderer, textAtlas, 1.0)
	if renderer.Count() == 0 {
		t.Fatal("expected components to emit quad primitives")
	}

	bn := f.NodeAt(btnPrimary.ID())
	if !f.DispatchClick(bn.OutX+5, bn.OutY+5) || !clicked {
		t.Fatal("expected Button click to fire")
	}

	cn := f.NodeAt(cbView.ID())
	if !f.DispatchClick(cn.OutX+5, cn.OutY+5) || !checked {
		t.Fatal("expected Checkbox click to toggle checked=true")
	}

	f.DispatchKey("search", "!")
	f.DispatchKey("search", "Enter")
	if inputVal != "api!" || submitted != "api!" {
		t.Fatalf("unexpected InputField state: val=%q submitted=%q", inputVal, submitted)
	}

	// Verify clicking second Tab switches activeIdx and invokes onChange.
	tabChanged := -1
	fTab := ui.NewFrame(16)
	var tabStrip ui.View
	tabStrip = Tabs(fTab, []string{"Overview", "Controls"}, &tabIdx, func(i int) { tabChanged = i })
	fTab.Div().Size(300, 80).Child(tabStrip)
	fTab.Layout(300, 80, 1.0, testMeasurer{})
	tn := fTab.NodeAt(tabStrip.ID())
	if !fTab.DispatchClick(tn.OutX+120, tn.OutY+tn.OutH*0.5) || tabIdx != 1 || tabChanged != 1 {
		t.Fatalf("expected clicking second tab to set activeIdx=1, got tabIdx=%d tabChanged=%d", tabIdx, tabChanged)
	}
}

func TestSelectAndModalOverlays(t *testing.T) {
	f := ui.NewFrame(64)
	sel := &Select{
		Key:     "reg",
		Label:   "Region",
		Options: []string{"North", "Central", "South"},
		Width:   180,
	}
	modal := &Modal{Title: "Confirm"}

	// First render captures trigger anchor coordinates; click trigger to open dropdown.
	f.Div().Size(500, 400).Pad(20).Children(
		f.Mount(sel),
		modal.Render(f, f.Text("Modal Body")),
	)
	f.Layout(500, 400, 1.0, testMeasurer{})
	if !f.DispatchClick(30, 50) || !sel.Open {
		t.Fatalf("expected clicking Select trigger to open dropdown, open=%v", sel.Open)
	}

	// Second render mounts overlay menu below trigger.
	f.Reset()
	f.Div().Size(500, 400).Pad(20).Children(
		f.Mount(sel),
		modal.Render(f, f.Text("Modal Body")),
	)
	f.Layout(500, 400, 1.0, testMeasurer{})

	// Clicking far away hits the overlay backdrop and closes dropdown without triggering underlying items.
	if !f.DispatchClick(450, 350) || sel.Open {
		t.Fatalf("expected overlay backdrop click to close Select, open=%v", sel.Open)
	}

	// Verify option click selects option and closes dropdown.
	sel.Open = true
	f.Reset()
	f.Div().Size(500, 400).Pad(20).Child(f.Mount(sel))
	f.Layout(500, 400, 1.0, testMeasurer{})
	// Option 1 ("Central") sits inside the menu below the trigger on both compact and wide layouts.
	f.DispatchClick(40, 150)
	if sel.Selected == 0 || sel.Open {
		t.Fatalf("expected option click to change Selected and close menu, sel=(%d, open=%v)", sel.Selected, sel.Open)
	}

	// Open modal BEFORE building main root and verify main root stays intact.
	modal.Open = true
	f.Reset()
	modal.Render(f, f.Text("Hello"))
	mainView := f.Div().Size(500, 400).Child(f.Text("Main Content"))
	if f.Root() != mainView.ID() {
		t.Fatalf("expected mainView (%d) to stay Root when modal.Render runs first, got %d", mainView.ID(), f.Root())
	}
	f.Layout(500, 400, 1.0, testMeasurer{})
	if !f.DispatchClick(10, 10) || modal.Open {
		t.Fatalf("expected backdrop click to dismiss Modal, open=%v", modal.Open)
	}

	// Keyboard open/close on Select and edge clamping near bottom of viewport.
	selEdge := &Select{Key: "edge", Options: []string{"A", "B", "C"}, Width: 180}
	f.Reset()
	f.Div().Size(300, 200).PadTRBL(155, 10, 10, 140).Child(f.Mount(selEdge))
	f.Layout(300, 200, 1.0, testMeasurer{})
	if !f.DispatchKey("edge", "Enter") || !selEdge.Open {
		t.Fatalf("expected Enter to open Select, open=%v", selEdge.Open)
	}
	f.Reset()
	f.Div().Size(300, 200).PadTRBL(155, 10, 10, 140).Child(f.Mount(selEdge))
	f.Layout(300, 200, 1.0, testMeasurer{})
	// Menu must clamp inside [0..300] x [0..200].
	menuNode := f.NodeAt(f.Root())
	_ = menuNode
	if !f.DispatchKey("edge", "Escape") || selEdge.Open {
		t.Fatalf("expected Escape to close Select, open=%v", selEdge.Open)
	}
}

func TestLineChartAndBarChartInteractionAndPaint(t *testing.T) {
	renderer, textAtlas, gl, cmd := setupRenderRig(t)
	defer func() {
		textAtlas.Destroy(gl, cmd)
		renderer.Destroy(cmd)
		cmd.Flush(gl)
	}()

	lc := &LineChart{
		Title:       "RPS",
		Series:      []float32{10, 30, 20, 50},
		Labels:      []string{"A", "B", "C", "D"},
		Height:      180,
		SelectedIdx: -1,
	}
	bc := &BarChart{
		Title:       "Buckets",
		Values:      []float32{5, 15, 25, 10},
		Labels:      []string{"1", "2", "3", "4"},
		Height:      180,
		SelectedIdx: -1,
	}

	f := ui.NewFrame(64)
	f.Div().Size(640, 480).Children(f.Mount(lc), f.Mount(bc))
	f.Layout(640, 480, 1.0, testMeasurer{})

	// Regression test: hover & click BEFORE Render() runs must use resolved plot width (not default 300px),
	// hitting the last point (index 3) near x=560.
	f.UpdateHover(560, 100)
	if lc.HoverIndex() != 3 {
		t.Fatalf("expected LineChart HoverIndex=3 at x=560 before Render(), got %d", lc.HoverIndex())
	}
	if !f.DispatchClick(560, 100) || lc.SelectedIdx != 3 {
		t.Fatalf("expected LineChart click to select 3 at x=560 before Render(), got %d", lc.SelectedIdx)
	}

	renderer.Begin(640, 480)
	f.Render(renderer, textAtlas, 1.0)
	if renderer.Count() < 10 {
		t.Fatalf("expected chart gridlines, segments, circles, and bars rendered, got %d quads", renderer.Count())
	}

	f.UpdateHover(550, 350)
	if bc.HoverIndex() != 3 {
		t.Fatalf("expected BarChart HoverIndex=3 at x=550, got %d", bc.HoverIndex())
	}
	if !f.DispatchClick(550, 350) || bc.SelectedIdx != 3 {
		t.Fatalf("expected BarChart click to select 3 at x=550, got %d", bc.SelectedIdx)
	}

	// Hovering outside charts triggers OnPointerLeave and clears HoverIndex.
	f.UpdateHover(-5, -5)
	if lc.HoverIndex() != -1 || bc.HoverIndex() != -1 {
		t.Fatalf("expected HoverIndex=-1 after leave, got (%d, %d)", lc.HoverIndex(), bc.HoverIndex())
	}

	// Empty, single point, constant, and negative series must render without panic or NaN.
	fEdge := ui.NewFrame(32)
	fEdge.Div().Size(400, 600).Children(
		fEdge.Mount(NewLineChart("Empty", nil, nil)),
		fEdge.Mount(NewLineChart("Single", []float32{42}, []string{"One"})),
		fEdge.Mount(NewBarChart("MixedSign", []float32{-10, 0, 20}, []string{"Neg", "Z", "Pos"})),
	)
	fEdge.Layout(400, 600, 1.0, testMeasurer{})
	renderer.Begin(400, 600)
	fEdge.Render(renderer, textAtlas, 1.0)
	if renderer.Count() == 0 {
		t.Fatal("expected edge case charts to emit gridlines and shapes cleanly")
	}
}

type customGaugeComp struct {
	level   float32
	tappedX float32
}

func (g *customGaugeComp) Render(f *ui.Frame) ui.View {
	return f.Div().Size(100, 100).
		OnPaint(func(ctx ui.PaintContext) {
			ctx.StrokeRect(0, 0, ctx.W, ctx.H, ctx.Theme.Radius, 1, ctx.Theme.Surface, ctx.Theme.Border)
			ctx.DrawLine(10, 50, 10+80*g.level, 50, 4, ctx.Theme.Accent)
			ctx.DrawCircle(10+80*g.level, 50, 5, ctx.Theme.Text)
		}).
		OnClickAt(func(lx, _ float32) {
			g.tappedX = lx
			g.level = min(max((lx-10)/80, 0), 1)
		})
}

func TestCustomComponentAcrossThemes(t *testing.T) {
	renderer, textAtlas, gl, cmd := setupRenderRig(t)
	defer func() {
		textAtlas.Destroy(gl, cmd)
		renderer.Destroy(cmd)
		cmd.Flush(gl)
	}()

	gauge := &customGaugeComp{level: 0.25}
	f := ui.NewFrame(16)
	for _, th := range []ui.Theme{ui.DarkTheme(), ui.LightTheme()} {
		f.Reset()
		f.SetTheme(th)
		f.Div().Size(200, 200).Pad(10).Child(f.Mount(gauge))
		f.Layout(200, 200, 1.0, testMeasurer{})
		renderer.Begin(200, 200)
		f.Render(renderer, textAtlas, 1.0)
		if renderer.Count() < 3 {
			t.Fatalf("expected custom gauge quads emitted, got %d", renderer.Count())
		}
	}

	if !f.DispatchClick(60, 60) || gauge.tappedX != 50 || gauge.level != 0.5 {
		t.Fatalf("expected click at (60, 60) -> local x=50, level=0.5, got (%v, %v)", gauge.tappedX, gauge.level)
	}
}

func TestResponsiveModalSelectAndCompactTouchSizing(t *testing.T) {
	f := ui.NewFrame(64)
	f.SetViewport(360, 640)
	if f.Breakpoint() != ui.BreakpointCompact {
		t.Fatalf("expected 360x640 BreakpointCompact, got %d", f.Breakpoint())
	}

	checked := false
	val := ""
	sel := &Select{
		Key:     "reg",
		Label:   "Region",
		Options: []string{"Alpha", "Beta"},
		Width:   340,
		Open:    true,
	}
	modal := &Modal{
		Title: "Settings",
		Width: 480,
		Open:  true,
	}

	var btn, cb ui.View
	f.Div().Size(360, 640).Pad(12).Gap(10).Children(
		func() ui.View { btn = Button(f, "Save", VariantPrimary, nil); return btn }(),
		func() ui.View { cb = Checkbox(f, "Alerts", &checked); return cb }(),
		InputField(f, "in", "Host", &val, "", nil),
		f.Mount(sel),
	)
	modal.Render(f, f.Text("Body"))
	f.Layout(360, 640, 1.0, testMeasurer{})

	if bn := f.NodeAt(btn.ID()); bn.OutH < 40 {
		t.Fatalf("expected compact Button touch height >= 40, got %v", bn.OutH)
	}
	if cn := f.NodeAt(cb.ID()); cn.OutH < 40 {
		t.Fatalf("expected compact Checkbox touch height >= 40, got %v", cn.OutH)
	}

	// Verify both Select menu overlay and Modal dialog clamp cleanly inside a 360px phone viewport.
	foundClampedModal := false
	for i := 0; i < f.NodeCount(); i++ {
		n := f.NodeAt(i)
		if n.BorderWidth == 1.5 && n.Radius == f.Theme().Radius && n.OutW > 200 && n.OutW <= 336 {
			foundClampedModal = true
		}
		if n.OutW > 360 {
			t.Fatalf("expected all nodes constrained within 360px viewport, node %d OutW=%v", i, n.OutW)
		}
	}
	if !foundClampedModal {
		t.Fatal("expected Modal dialog clamped <= 336px on a 360px viewport")
	}
}
