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
	// Option 2 ("South") sits inside the menu below the trigger (~y = 135).
	f.DispatchClick(40, 130)
	if sel.Selected == 0 || sel.Open {
		t.Fatalf("expected option click to change Selected and close menu, sel=(%d, open=%v)", sel.Selected, sel.Open)
	}

	// Open modal and verify backdrop dismisses it.
	modal.Open = true
	f.Reset()
	f.Div().Size(500, 400).Child(modal.Render(f, f.Text("Hello")))
	f.Layout(500, 400, 1.0, testMeasurer{})
	if !f.DispatchClick(10, 10) || modal.Open {
		t.Fatalf("expected backdrop click to dismiss Modal, open=%v", modal.Open)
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
	renderer.Begin(640, 480)
	f.Render(renderer, textAtlas, 1.0)
	if renderer.Count() < 10 {
		t.Fatalf("expected chart gridlines, segments, circles, and bars rendered, got %d quads", renderer.Count())
	}

	// Hover and click on third sample/bar horizontally inside LineChart and BarChart.
	lcPlotX := float32(42 + (600-58)*0.67)
	f.UpdateHover(lcPlotX, 100)
	if lc.HoverIndex() < 0 {
		t.Fatalf("expected LineChart HoverIndex >= 0 on hover, got %d", lc.HoverIndex())
	}
	if !f.DispatchClick(lcPlotX, 100) || lc.SelectedIdx < 0 {
		t.Fatalf("expected LineChart click to update SelectedIdx, got %d", lc.SelectedIdx)
	}

	f.UpdateHover(320, 350)
	if bc.HoverIndex() < 0 {
		t.Fatalf("expected BarChart HoverIndex >= 0 on hover, got %d", bc.HoverIndex())
	}
	if !f.DispatchClick(320, 350) || bc.SelectedIdx < 0 {
		t.Fatalf("expected BarChart click to update SelectedIdx, got %d", bc.SelectedIdx)
	}

	// Hovering outside charts triggers OnPointerLeave and clears HoverIndex.
	f.UpdateHover(-5, -5)
	if lc.HoverIndex() != -1 || bc.HoverIndex() != -1 {
		t.Fatalf("expected HoverIndex=-1 after leave, got (%d, %d)", lc.HoverIndex(), bc.HoverIndex())
	}
}
