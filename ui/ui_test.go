package ui

import (
	"syscall/js"
	"testing"

	"github.com/ewaldhorn/godom/dom"
	"github.com/ewaldhorn/godom/webgl"
	"github.com/ewaldhorn/godom/webgl/atlas"
	"github.com/ewaldhorn/godom/webgl/quads"
)

type mockMeasurer struct{}

func (mockMeasurer) MeasureText(font, text string, dpr float64) (w, h float32) {
	return float32(len(text)) * 8, 16
}

func TestTwoPassFlexLayout(t *testing.T) {
	f := NewFrame(32)

	var header, leftPanel, rightPanel View
	root := f.Div().Fill().Children(
		func() View {
			header = f.Div().H(48)
			return header
		}(),
		f.Div().Row().Grow(1).Pad(12).Gap(10).Children(
			func() View {
				leftPanel = f.Div().Grow(1)
				return leftPanel
			}(),
			func() View {
				rightPanel = f.Div().Grow(2)
				return rightPanel
			}(),
		),
	)
	_ = root

	// Root size: 334 x 200 -> header is 48px high; row is 152px high.
	// Row inner width: 334 - 24 = 310; minus Gap(10) = 300; Grow(1) gets 100, Grow(2) gets 200.
	f.Layout(334, 200, 1.0, mockMeasurer{})

	hn := f.NodeAt(header.ID())
	if hn.OutX != 0 || hn.OutY != 0 || hn.OutW != 334 || hn.OutH != 48 {
		t.Fatalf("unexpected header bounds: (%v, %v, %v, %v)", hn.OutX, hn.OutY, hn.OutW, hn.OutH)
	}

	ln := f.NodeAt(leftPanel.ID())
	if ln.OutX != 12 || ln.OutY != 60 || ln.OutW != 100 || ln.OutH != 128 {
		t.Fatalf("unexpected leftPanel bounds: (%v, %v, %v, %v)", ln.OutX, ln.OutY, ln.OutW, ln.OutH)
	}

	rn := f.NodeAt(rightPanel.ID())
	if rn.OutX != 122 || rn.OutY != 60 || rn.OutW != 200 || rn.OutH != 128 {
		t.Fatalf("unexpected rightPanel bounds: (%v, %v, %v, %v)", rn.OutX, rn.OutY, rn.OutW, rn.OutH)
	}
}

func TestHitTestClipAndScroll(t *testing.T) {
	f := NewFrame(32)

	clicks := 0
	wheelDelta := float32(0)

	var itemA, itemB, list View
	f.Div().Size(300, 200).Children(
		func() View {
			list = f.Div().Size(200, 60).Clip().ScrollY(20).OnWheel(func(dy float32) {
				wheelDelta = dy
			}).Children(
				func() View {
					itemA = f.Button("First").H(40).OnClick(func() { clicks += 1 })
					return itemA
				}(),
				func() View {
					itemB = f.Button("Second").H(40).OnClick(func() { clicks += 10 })
					return itemB
				}(),
			)
			return list
		}(),
	)

	f.Layout(300, 200, 1.0, mockMeasurer{})

	// With ScrollY(20): itemA spans Y=[-20..20], itemB spans Y=[20..60].
	// Clicking at (50, 30) must hit itemB inside the clipped list.
	if !f.DispatchClick(50, 30) || clicks != 10 {
		t.Fatalf("expected click at (50, 30) to hit itemB (clicks=10), got clicks=%d", clicks)
	}

	// itemB extends to Y=60, which is outside list height 60. Clicking at (50, 70) must be clipped.
	if f.DispatchClick(50, 70) || clicks != 10 {
		t.Fatalf("expected click outside clipped list at (50, 70) to be ignored, got clicks=%d", clicks)
	}

	// Wheel event inside list must bubble up from itemB to list OnWheel.
	if !f.DispatchWheel(50, 30, 24) || wheelDelta != 24 {
		t.Fatalf("expected wheel at (50, 30) to deliver deltaY=24, got %v", wheelDelta)
	}
	_ = itemA
}

func TestHoverChangeDetection(t *testing.T) {
	f := NewFrame(16)

	var btn View
	f.Div().Size(200, 100).Pad(10).Children(
		func() View {
			btn = f.Button("Go").Size(80, 32).
				Bg([4]float32{0.2, 0.2, 0.2, 1}).
				HoverBg([4]float32{0.4, 0.4, 0.4, 1}).
				OnClick(func() {})
			return btn
		}(),
	)

	f.Layout(200, 100, 1.0, mockMeasurer{})

	// Moving over button triggers changed=true and pointerCursor=true.
	changed, ptr := f.UpdateHover(20, 20)
	if !changed || !ptr || !f.NodeAt(btn.ID()).Hovered {
		t.Fatalf("expected hover enter on button: changed=%v ptr=%v hovered=%v", changed, ptr, f.NodeAt(btn.ID()).Hovered)
	}

	// Moving inside the same button returns changed=false.
	changed2, ptr2 := f.UpdateHover(25, 25)
	if changed2 || !ptr2 {
		t.Fatalf("expected steady hover inside button: changed=%v ptr=%v", changed2, ptr2)
	}

	// Moving outside button triggers changed=true and pointerCursor=false.
	changed3, ptr3 := f.UpdateHover(180, 80)
	if !changed3 || ptr3 || f.NodeAt(btn.ID()).Hovered {
		t.Fatalf("expected hover leave: changed=%v ptr=%v hovered=%v", changed3, ptr3, f.NodeAt(btn.ID()).Hovered)
	}
}

func TestFrameZeroAllocReset(t *testing.T) {
	f := NewFrame(64)
	origCap := cap(f.nodes)

	for range 5 {
		f.Reset()
		f.Div().Children(
			f.Text("One"),
			f.Button("Two").OnClick(func() {}),
			f.Spacer(),
		)
		if f.NodeCount() != 4 {
			t.Fatalf("expected 4 nodes, got %d", f.NodeCount())
		}
	}

	if cap(f.nodes) != origCap {
		t.Fatalf("expected backing node arena cap to stay %d, got %d", origCap, cap(f.nodes))
	}
}

func TestMultilineWordWrap(t *testing.T) {
	f := NewFrame(16)
	var wrapped View
	var below View

	f.Div().W(120).Children(
		func() View {
			// At 8px per char, "alpha beta gamma delta" = 22*8 = 176px -> wraps across 2+ lines inside 120px.
			wrapped = f.Text("alpha beta gamma delta").Wrap()
			return wrapped
		}(),
		func() View {
			below = f.Div().H(20)
			return below
		}(),
	)

	f.Layout(120, 200, 1.0, mockMeasurer{})

	wn := f.NodeAt(wrapped.ID())
	if wn.LineCount < 2 {
		t.Fatalf("expected wrapped text to span at least 2 lines, got %d", wn.LineCount)
	}
	bn := f.NodeAt(below.ID())
	if bn.OutY < wn.OutY+wn.OutH {
		t.Fatalf("expected sibling below wrapped text (OutY=%v) to sit at or below %v", bn.OutY, wn.OutY+wn.OutH)
	}
}

func TestKeyboardFocusAndTextInput(t *testing.T) {
	f := NewFrame(16)
	val := ""
	submitted := ""

	var inputA, inputB View
	f.Div().Size(300, 150).Gap(8).Children(
		func() View {
			inputA = f.TextInput("inputA", &val, "Type here", func(s string) {
				submitted = s
			})
			return inputA
		}(),
		func() View {
			second := "B"
			inputB = f.TextInput("inputB", &second, "Second", nil)
			return inputB
		}(),
	)

	f.Layout(300, 150, 1.0, mockMeasurer{})

	if got := f.FocusTargetAt(20, 10); got != "inputA" {
		t.Fatalf("expected FocusTargetAt(20, 10) = 'inputA', got %q", got)
	}
	f.SetFocusedKey("inputA")

	f.DispatchKey("inputA", "H")
	f.DispatchKey("inputA", "i")
	f.DispatchKey("inputA", "!")
	if val != "Hi!" {
		t.Fatalf("expected value 'Hi!', got %q", val)
	}
	f.DispatchKey("inputA", "Backspace")
	if val != "Hi" {
		t.Fatalf("expected value 'Hi' after Backspace, got %q", val)
	}

	// Test multi byte UTF8 rune deletion.
	f.DispatchKey("inputA", "é")
	f.DispatchKey("inputA", "Backspace")
	if val != "Hi" {
		t.Fatalf("expected value 'Hi' after Unicode Backspace, got %q", val)
	}

	f.DispatchKey("inputA", "Enter")
	if submitted != "Hi" {
		t.Fatalf("expected submitted 'Hi', got %q", submitted)
	}

	if next := f.CycleFocus(false); next != "inputB" {
		t.Fatalf("expected CycleFocus(false) = 'inputB', got %q", next)
	}
	f.SetFocusedKey("inputB")
	if prev := f.CycleFocus(true); prev != "inputA" {
		t.Fatalf("expected CycleFocus(true) = 'inputA', got %q", prev)
	}
	_ = inputB
}

func TestToggleAndSliderDrag(t *testing.T) {
	f := NewFrame(32)
	checked := false
	sliderVal := float32(10)
	accent := [4]float32{0.2, 0.7, 0.9, 1}

	var toggleV, sliderV View
	f.Div().Size(220, 120).Children(
		func() View {
			toggleV = f.Toggle("Dense", &checked, accent)
			return toggleV
		}(),
		func() View {
			sliderV = f.Slider(&sliderVal, 0, 100, accent)
			return sliderV
		}(),
	)

	f.Layout(220, 120, 1.0, mockMeasurer{})

	tn := f.NodeAt(toggleV.ID())
	if !f.DispatchClick(tn.OutX+10, tn.OutY+10) || !checked {
		t.Fatalf("expected Toggle click to set checked=true, got %v", checked)
	}

	sn := f.NodeAt(sliderV.ID())
	dragID, ok := f.StartDrag(sn.OutX+sn.OutW*0.5, sn.OutY+sn.OutH*0.5)
	if !ok || sliderVal < 49 || sliderVal > 51 {
		t.Fatalf("expected midpoint StartDrag to set sliderVal ~50, got ok=%v val=%v", ok, sliderVal)
	}
	f.DispatchDrag(dragID, sn.OutX-50, sn.OutY)
	if sliderVal != 0 {
		t.Fatalf("expected clamped left drag to set sliderVal=0, got %v", sliderVal)
	}
	f.DispatchDrag(dragID, sn.OutX+sn.OutW+50, sn.OutY)
	if sliderVal != 100 {
		t.Fatalf("expected clamped right drag to set sliderVal=100, got %v", sliderVal)
	}
}

func TestBindScrollClamping(t *testing.T) {
	f := NewFrame(32)
	scrollY := float32(0)

	var list View
	f.Div().Size(200, 100).Children(
		func() View {
			list = f.Div().Size(200, 100).BindScroll(&scrollY).Children(
				f.Div().H(80),
				f.Div().H(80),
				f.Div().H(80),
			)
			return list
		}(),
	)

	f.Layout(200, 100, 1.0, mockMeasurer{})
	ln := f.NodeAt(list.ID())
	if ln.contentH != 240 {
		t.Fatalf("expected contentH=240, got %v", ln.contentH)
	}

	// Scroll down past bottom (maxScroll = 240 - 100 = 140).
	f.DispatchWheel(50, 50, 1000)
	if scrollY != 140 {
		t.Fatalf("expected scrollY clamped to 140, got %v", scrollY)
	}

	// Scroll up past top.
	f.DispatchWheel(50, 50, -1000)
	if scrollY != 0 {
		t.Fatalf("expected scrollY clamped to 0, got %v", scrollY)
	}
}

func TestHardenedWrapFlexScrollAndFocus(t *testing.T) {
	// 1. Nested card wrapped text, DirRow wrapped text, AlignStart wrapped text, and \r\n + blank lines.
	f := NewFrame(64)
	var card, rowWrap, alignColTxt, siblingCard View
	f.Div().Size(160, 400).Children(
		func() View {
			card = f.Div().Pad(8).Children(
				func() View {
					alignColTxt = f.Text("One two three four five six").Wrap()
					return alignColTxt
				}(),
			)
			return card
		}(),
		func() View {
			rowWrap = f.Div().Row().Gap(8).Children(
				f.Div().Size(32, 16),
				f.Text("Alpha beta gamma delta").Wrap().Grow(1),
			)
			return rowWrap
		}(),
		func() View {
			siblingCard = f.Div().H(20)
			return siblingCard
		}(),
	)
	f.Layout(160, 400, 1.0, mockMeasurer{})
	if cn := f.NodeAt(card.ID()); cn.OutH <= 32 {
		t.Fatalf("expected nested card height > 32 with wrapped text, got %v", cn.OutH)
	}
	if rn := f.NodeAt(rowWrap.ID()); rn.OutH <= 16 {
		t.Fatalf("expected row height > 16 with growing wrapped text, got %v", rn.OutH)
	}
	if an := f.NodeAt(alignColTxt.ID()); an.OutW > 144 {
		t.Fatalf("expected wrapped text width <= 144 inside card, got %v", an.OutW)
	}
	if sn := f.NodeAt(siblingCard.ID()); sn.OutY < f.NodeAt(rowWrap.ID()).OutY+f.NodeAt(rowWrap.ID()).OutH {
		t.Fatalf("expected siblingCard placed cleanly below rowWrap")
	}

	// Verify \r\n and whitespace only line preservation.
	fCRLF := NewFrame(8)
	crlfText := fCRLF.Text("ab\r\n   \ncd").Wrap()
	fCRLF.Div().Size(100, 100).Child(crlfText)
	fCRLF.Layout(100, 100, 1.0, mockMeasurer{})
	if fCRLF.NodeAt(crlfText.ID()).LineCount != 3 {
		t.Fatalf("expected 3 lines for 'ab\\r\\n   \\ncd', got %d", fCRLF.NodeAt(crlfText.ID()).LineCount)
	}

	// 2. Flex grow clamping redistribution and JustifyEnd contentH excluding leading offset.
	fFlex := NewFrame(16)
	var g1, g2, jCol View
	fFlex.Div().Size(200, 200).Children(
		fFlex.Div().Row().H(30).Children(
			func() View { g1 = fFlex.Div().Grow(1).MaxW(50); return g1 }(),
			func() View { g2 = fFlex.Div().Grow(1); return g2 }(),
		),
		func() View {
			jCol = fFlex.Div().Size(100, 100).Justify(JustifyEnd).Child(fFlex.Div().H(25))
			return jCol
		}(),
	)
	fFlex.Layout(200, 200, 1.0, mockMeasurer{})
	if fFlex.NodeAt(g1.ID()).OutW != 50 || fFlex.NodeAt(g2.ID()).OutW != 150 {
		t.Fatalf("expected capped g1=50 and redistributed g2=150, got (%v, %v)", fFlex.NodeAt(g1.ID()).OutW, fFlex.NodeAt(g2.ID()).OutW)
	}
	if fFlex.NodeAt(jCol.ID()).contentH != 25 {
		t.Fatalf("expected JustifyEnd contentH=25, got %v", fFlex.NodeAt(jCol.ID()).contentH)
	}

	// 3. Scroll shrink immediate update and nested BindScroll bubbling.
	outerScroll := float32(0)
	innerScroll := float32(100)
	fScroll := NewFrame(16)
	var firstChild, innerBox View
	fScroll.Div().Size(200, 100).BindScroll(&outerScroll).Children(
		func() View {
			innerBox = fScroll.Div().Size(200, 120).BindScroll(&innerScroll).Children(
				func() View { firstChild = fScroll.Div().H(40); return firstChild }(),
			)
			return innerBox
		}(),
		fScroll.Div().H(120),
	)
	fScroll.Layout(200, 100, 1.0, mockMeasurer{})
	// Content height in innerBox is 40 < 120 -> innerScroll must immediately clamp to 0 and shift firstChild to OutY=0.
	if innerScroll != 0 || fScroll.NodeAt(innerBox.ID()).ScrollY != 0 || fScroll.NodeAt(firstChild.ID()).OutY != 0 {
		t.Fatalf("expected immediate scroll clamp to 0 and child OutY=0, got scroll=%v childY=%v", innerScroll, fScroll.NodeAt(firstChild.ID()).OutY)
	}
	// Wheel at top of innerBox cannot scroll inner up -> bubbles to outerScroll (maxScroll=140).
	if !fScroll.DispatchWheel(50, 20, 50) || outerScroll == 0 {
		t.Fatalf("expected wheel at inner boundary to bubble to outerScroll, got outerScroll=%v", outerScroll)
	}

	// 4. Tree order CycleFocus and View.Child duplicate/cycle guards.
	fTree := NewFrame(16)
	firstField := fTree.TextInput("first", nil, "", nil)
	secondField := fTree.TextInput("second", nil, "", nil)
	// Attach secondField BEFORE firstField even though firstField was allocated earlier.
	orphan := fTree.TextInput("orphan", nil, "", nil)
	_ = orphan
	root := fTree.Div().Children(secondField, firstField)
	// Duplicate attach and self cycle must safely no op without corrupting sibling links.
	root.Child(secondField)
	secondField.Child(root)
	fTree.SetRoot(root)
	if next := fTree.CycleFocus(false); next != "second" {
		t.Fatalf("expected tree order first focus 'second', got %q", next)
	}
	fTree.SetFocusedKey("second")
	if next := fTree.CycleFocus(false); next != "first" {
		t.Fatalf("expected tree order second focus 'first', got %q (skipped orphan)", next)
	}
}

func setupUIDOMAndGL(t *testing.T) (canvasHandle dom.Handle, mockGL js.Value) {
	t.Helper()
	prevDoc := js.Global().Get("document")
	prevWin := js.Global().Get("window")
	prevRAF := js.Global().Get("requestAnimationFrame")
	prevCAF := js.Global().Get("cancelAnimationFrame")
	prevDPR := js.Global().Get("devicePixelRatio")

	js.Global().Get("eval").Invoke(`
		globalThis.__uiListeners = {};
		globalThis.__winListeners = {};
		globalThis.__inputListeners = {};
		globalThis.__mockInput = null;
		const ctx2d = {
			font: "", fillStyle: "", textAlign: "", textBaseline: "",
			save() {}, restore() {}, beginPath() {}, rect() {}, clip() {},
			setTransform() {}, clearRect() {}, fillText() {},
			measureText(txt) {
				return { width: txt.length * 8, actualBoundingBoxAscent: 12, actualBoundingBoxDescent: 4 };
			}
		};
		const glObj = (() => {
			let next = 1;
			return {
				calls: [],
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
				viewport() {}, clearColor() {}, clear() {}, enable() {}, disable() {},
				blendFunc() {}, blendFuncSeparate() {}, bindBuffer() {}, bufferData() {},
				bufferSubData() {}, bindVertexArray() {}, enableVertexAttribArray() {},
				vertexAttribPointer() {}, vertexAttribDivisor() {}, useProgram() {},
				uniform2f() {}, uniform1i() {}, activeTexture() {}, bindTexture() {},
				texParameteri() {}, texImage2D() {}, texSubImage2D() {},
				drawElementsInstanced(m, c, t, o, ic) { this.calls.push(ic); },
				getError() { return 0; }
			};
		})();
		globalThis.__mockGL = glObj;
		globalThis.__mockCanvas = {
			width: 400, height: 300, clientWidth: 400, clientHeight: 300,
			style: { cursor: "default" },
			getBoundingClientRect() { return { left: 0, top: 0, width: 400, height: 300 }; },
			getContext(kind) { return kind === "webgl2" ? glObj : ctx2d; },
			addEventListener(ev, fn) { (globalThis.__uiListeners[ev] = globalThis.__uiListeners[ev] || []).push(fn); },
			removeEventListener(ev, fn) {
				const arr = globalThis.__uiListeners[ev] || [];
				const idx = arr.indexOf(fn);
				if (idx >= 0) arr.splice(idx, 1);
			}
		};
		globalThis.document = {
			createElement(tag) {
				if (tag === "canvas") {
					return { tagName: "canvas", width: 0, height: 0, getContext(k) { return k === "2d" ? ctx2d : null; } };
				}
				if (tag === "input") {
					const inp = {
						tagName: "INPUT",
						type: "",
						value: "",
						focused: false,
						removed: false,
						parentNode: null,
						style: {},
						focus() { this.focused = true; },
						blur() { this.focused = false; },
						remove() { this.removed = true; },
						addEventListener(ev, fn) { (globalThis.__inputListeners[ev] = globalThis.__inputListeners[ev] || []).push(fn); },
						removeEventListener(ev, fn) {
							const arr = globalThis.__inputListeners[ev] || [];
							const idx = arr.indexOf(fn);
							if (idx >= 0) arr.splice(idx, 1);
						}
					};
					globalThis.__mockInput = inp;
					return inp;
				}
				return { style: {} };
			},
			body: {
				children: [],
				appendChild(el) {
					el.parentNode = this;
					this.children.push(el);
					return el;
				},
				removeChild(el) {
					const idx = this.children.indexOf(el);
					if (idx >= 0) this.children.splice(idx, 1);
					el.removed = true;
				}
			},
			head: {}
		};
		const winObj = {
			addEventListener(ev, fn) { (globalThis.__winListeners[ev] = globalThis.__winListeners[ev] || []).push(fn); },
			removeEventListener(ev, fn) {
				const arr = globalThis.__winListeners[ev] || [];
				const idx = arr.indexOf(fn);
				if (idx >= 0) arr.splice(idx, 1);
			},
			document: globalThis.document,
			requestAnimationFrame() { return 1; },
			cancelAnimationFrame() {},
			devicePixelRatio: 1.0
		};
		globalThis.addEventListener = winObj.addEventListener;
		globalThis.removeEventListener = winObj.removeEventListener;
		globalThis.requestAnimationFrame = winObj.requestAnimationFrame;
		globalThis.cancelAnimationFrame = winObj.cancelAnimationFrame;
		globalThis.devicePixelRatio = 1.0;
	`)

	t.Cleanup(func() {
		js.Global().Set("document", prevDoc)
		js.Global().Set("window", prevWin)
		js.Global().Set("requestAnimationFrame", prevRAF)
		js.Global().Set("cancelAnimationFrame", prevCAF)
		js.Global().Set("devicePixelRatio", prevDPR)
	})

	dom.Init()
	return dom.Handle(js.Global().Get("__mockCanvas")), js.Global().Get("__mockGL")
}

func TestFrameRenderClipCaretScrollbarAndSubDPR(t *testing.T) {
	_, glVal := setupUIDOMAndGL(t)
	gl := webgl.NewContext(dom.Handle(glVal))
	cmd := webgl.NewCommandBuffer()
	renderer, err := quads.NewRenderer(gl, cmd, 64)
	if err != nil {
		t.Fatalf("NewRenderer failed: %v", err)
	}
	textAtlas := atlas.New(gl, cmd, 256, 256)
	cmd.Flush(gl)

	f := NewFrame(32)
	scrollY := float32(50)
	f.SetFocusedKey("emptyIn")
	f.Div().Size(300, 120).Children(
		f.TextInput("emptyIn", nil, "", nil).W(140),
		f.Div().Size(140, 16).BindScroll(&scrollY).Child(f.Div().H(80)),
	)

	// Render at sub 1.0 DPR (0.5).
	f.Layout(300, 120, 0.5, atlasMeasurer{textAtlas})
	renderer.Begin(150, 60)
	f.Render(renderer, textAtlas, 0.5)
	if renderer.Count() < 4 {
		t.Fatalf("expected input box + caret + scrollbar track/thumb quads rendered, got %d", renderer.Count())
	}

	textAtlas.Destroy(gl, cmd)
	renderer.Destroy(cmd)
	cmd.Flush(gl)
}

func TestAppLifecycleInputAndClose(t *testing.T) {
	canvas, _ := setupUIDOMAndGL(t)
	val := ""
	submitted := ""

	app, err := NewApp(canvas, func(f *Frame) {
		f.Div().Fill().Children(
			f.TextInput("k1", &val, "type", func(s string) { submitted = s }).H(36),
			f.TextInput("k2", &val, "second", nil).H(36),
		)
	})
	if err != nil {
		t.Fatalf("NewApp failed: %v", err)
	}

	if !app.Step() || app.RenderedFrames() != 1 {
		t.Fatal("expected initial Step to render frame 1")
	}
	if app.Step() || app.RenderedFrames() != 1 {
		t.Fatal("expected clean Step to skip frame completely")
	}

	// Pressing Tab when unfocused focuses k1 immediately.
	tabEvt := map[string]any{"key": "Tab", "shiftKey": false, "ctrlKey": false, "metaKey": false, "preventDefault": js.FuncOf(func(js.Value, []js.Value) any { return nil })}
	_ = tabEvt
	js.Global().Get("eval").Invoke(`((k) => {
		for (const fn of (globalThis.__winListeners.keydown || [])) {
			fn({ key: k, shiftKey: false, ctrlKey: false, metaKey: false, altKey: false, preventDefault() {} });
		}
	})`).Invoke("Tab")
	if app.FocusedKey() != "k1" || app.frame.FocusedKey() != "k1" {
		t.Fatalf("expected Tab from unfocused to focus k1 synchronously, got %q / %q", app.FocusedKey(), app.frame.FocusedKey())
	}

	// Option/Alt character entry (altKey=true) must still insert '@'.
	js.Global().Get("eval").Invoke(`(() => {
		for (const fn of (globalThis.__winListeners.keydown || [])) {
			fn({ key: "@", shiftKey: false, ctrlKey: false, metaKey: false, altKey: true, preventDefault() {} });
		}
	})()`)
	if val != "@" {
		t.Fatalf("expected altKey '@' character accepted, got %q", val)
	}

	// Submitting Enter runs callback.
	js.Global().Get("eval").Invoke(`(() => {
		for (const fn of (globalThis.__winListeners.keydown || [])) {
			fn({ key: "Enter", shiftKey: false, ctrlKey: false, metaKey: false, altKey: false, preventDefault() {} });
		}
	})()`)
	if submitted != "@" {
		t.Fatalf("expected Enter submit '@', got %q", submitted)
	}

	app.Close()
	if app.Step() {
		t.Fatal("expected closed App.Step to return false")
	}
	if len(app.stopFns) != 0 {
		t.Fatal("expected listeners cleared on Close")
	}
}

type sampleCustomComp struct {
	text string
}

func (s *sampleCustomComp) Render(f *Frame) View {
	th := f.Theme()
	return f.Div().Pad(8).Bg(th.Surface).Child(f.Text(s.text).Color(th.Accent))
}

func TestThemeComponentPaintOverlayAndPointerEvents(t *testing.T) {
	_, glVal := setupUIDOMAndGL(t)
	gl := webgl.NewContext(dom.Handle(glVal))
	cmd := webgl.NewCommandBuffer()
	renderer, err := quads.NewRenderer(gl, cmd, 128)
	if err != nil {
		t.Fatalf("NewRenderer failed: %v", err)
	}
	textAtlas := atlas.New(gl, cmd, 512, 512)
	cmd.Flush(gl)
	defer func() {
		textAtlas.Destroy(gl, cmd)
		renderer.Destroy(cmd)
		cmd.Flush(gl)
	}()

	f := NewFrame(32)
	f.SetTheme(LightTheme())
	if f.Theme().Background[0] < 0.9 {
		t.Fatalf("expected LightTheme bright background, got %v", f.Theme().Background)
	}

	var moveX, moveY, clickX, clickY float32
	left := false
	painted := false
	baseClicked := false
	overlayClicked := false

	var paintBox, overlayBox View
	f.Div().Size(400, 300).Children(
		f.Mount(&sampleCustomComp{text: "Custom"}),
		func() View {
			paintBox = f.Div().Size(120, 80).
				OnPaint(func(ctx PaintContext) {
					painted = true
					ctx.FillRect(4, 4, 20, 10, 2, ctx.Theme.Accent)
					ctx.DrawLine(0, 0, 50, 40, 2, ctx.Theme.Success)
					ctx.DrawCircle(60, 40, 8, ctx.Theme.Warning)
					ctx.DrawText(ctx.Theme.FontBody, "Ok", 10, 10, ctx.Theme.Text)
				}).
				OnPointerMove(func(lx, ly float32) {
					moveX, moveY = lx, ly
				}).
				OnPointerLeave(func() {
					left = true
				}).
				OnClickAt(func(lx, ly float32) {
					clickX, clickY = lx, ly
				}).
				OnClick(func() {
					baseClicked = true
				})
			return paintBox
		}(),
	)

	// Positioned overlay positioned over bottom half of paintBox.
	overlayBox = f.Overlay(
		f.Div().Pos(50, 60).Size(100, 60).OnClick(func() {
			overlayClicked = true
		}),
	)
	_ = overlayBox

	f.Layout(400, 300, 1.0, atlasMeasurer{textAtlas})
	pn := f.NodeAt(paintBox.ID())

	// Pointer move & leave & clickAt on unoccluded top portion of paintBox.
	if changed, _ := f.UpdateHover(pn.OutX+12, pn.OutY+10); !changed || moveX != 12 || moveY != 10 {
		t.Fatalf("expected local move (12, 10), got changed=%v (%v, %v)", changed, moveX, moveY)
	}
	if !f.DispatchClick(pn.OutX+14, pn.OutY+12) || clickX != 14 || clickY != 12 || !baseClicked {
		t.Fatalf("expected ClickAt (14, 12) and OnClick fired, got (%v, %v, %v)", clickX, clickY, baseClicked)
	}
	if changed, _ := f.UpdateHover(-10, -10); !changed || !left {
		t.Fatalf("expected OnPointerLeave on exit, got changed=%v left=%v", changed, left)
	}

	// Overlapping coordinate inside overlay (60, 80) must hit overlay instead of paintBox behind it.
	if !f.DispatchClick(60, 80) || !overlayClicked {
		t.Fatalf("expected overlay hit priority over main tree, overlayClicked=%v", overlayClicked)
	}

	// Render should invoke OnPaint and emit PaintContext lines/circles/text quads.
	renderer.Begin(400, 300)
	f.Render(renderer, textAtlas, 1.0)
	if !painted || renderer.Count() < 4 {
		t.Fatalf("expected OnPaint callback to run and emit quads, painted=%v count=%d", painted, renderer.Count())
	}

	// Overlay created BEFORE main root (including children inside overlay) must not hijack f.root,
	// ClampToViewport must keep it inside viewport bounds, and CycleFocus must reach overlay inputs.
	fPre := NewFrame(32)
	var preOverlay, overlayInput View
	val := ""
	preOverlay = fPre.Overlay(
		fPre.Div().Pos(380, 290).ClampToViewport().Size(100, 80).Children(
			func() View {
				overlayInput = fPre.TextInput("ovIn", &val, "", nil).Size(80, 32)
				return overlayInput
			}(),
		),
	)
	mainRoot := fPre.Div().Fill().Child(fPre.Text("Main UI"))
	if fPre.Root() != mainRoot.ID() {
		t.Fatalf("expected mainRoot (%d) to stay Frame.Root, got %d", mainRoot.ID(), fPre.Root())
	}
	fPre.Layout(400, 300, 1.0, atlasMeasurer{textAtlas})
	on := fPre.NodeAt(preOverlay.ID())
	if on.OutX != 296 || on.OutY != 216 {
		t.Fatalf("expected ClampToViewport to place overlay at (296, 216), got (%v, %v)", on.OutX, on.OutY)
	}
	if next := fPre.CycleFocus(false); next != "ovIn" {
		t.Fatalf("expected CycleFocus to reach overlay input 'ovIn', got %q", next)
	}
	if !fPre.DispatchKey("ovIn", "Z") || val != "Z" {
		t.Fatalf("expected DispatchKey to reach overlay input, val=%q", val)
	}
}

func TestViewportBreakpointAndFlexWrap(t *testing.T) {
	f := NewFrame(32)
	if f.Breakpoint() != BreakpointWide {
		t.Fatalf("expected unset viewport (0) to default to BreakpointWide, got %d", f.Breakpoint())
	}
	f.SetViewport(360, 640)
	if f.ViewportW() != 360 || f.ViewportH() != 640 || f.Breakpoint() != BreakpointCompact {
		t.Fatalf("expected 360x640 BreakpointCompact, got %vx%v bp=%d", f.ViewportW(), f.ViewportH(), f.Breakpoint())
	}
	f.SetViewport(768, 1024)
	if f.Breakpoint() != BreakpointMedium {
		t.Fatalf("expected 768x1024 BreakpointMedium, got %d", f.Breakpoint())
	}
	f.SetViewport(1280, 720)
	if f.Breakpoint() != BreakpointWide {
		t.Fatalf("expected 1280x720 BreakpointWide, got %d", f.Breakpoint())
	}

	var items [4]View
	var wrapRow, sibling View
	f.Div().Size(200, 300).Gap(10).Children(
		func() View {
			wrapRow = f.Div().Row().FlexWrap().Gap(10).Children(
				func() View { items[0] = f.Div().Size(80, 30); return items[0] }(),
				func() View { items[1] = f.Div().Size(80, 30); return items[1] }(),
				func() View { items[2] = f.Div().Size(80, 30); return items[2] }(),
				func() View { items[3] = f.Div().Size(80, 30); return items[3] }(),
			)
			return wrapRow
		}(),
		func() View {
			sibling = f.Div().Size(100, 20)
			return sibling
		}(),
	)

	f.Layout(200, 300, 1.0, nil)

	n0, n1 := f.NodeAt(items[0].ID()), f.NodeAt(items[1].ID())
	n2, n3 := f.NodeAt(items[2].ID()), f.NodeAt(items[3].ID())
	if n0.OutX != 0 || n0.OutY != 0 || n1.OutX != 90 || n1.OutY != 0 {
		t.Fatalf("expected line 1 at (0,0) and (90,0), got (%v,%v) (%v,%v)", n0.OutX, n0.OutY, n1.OutX, n1.OutY)
	}
	if n2.OutX != 0 || n2.OutY != 40 || n3.OutX != 90 || n3.OutY != 40 {
		t.Fatalf("expected line 2 at (0,40) and (90,40), got (%v,%v) (%v,%v)", n2.OutX, n2.OutY, n3.OutX, n3.OutY)
	}

	rn := f.NodeAt(wrapRow.ID())
	if rn.OutH != 70 || rn.contentH != 70 {
		t.Fatalf("expected wrapped row OutH=70 contentH=70, got OutH=%v contentH=%v", rn.OutH, rn.contentH)
	}
	sn := f.NodeAt(sibling.ID())
	if sn.OutY != 80 {
		t.Fatalf("expected DirCol sibling placed below wrapped row at y=80, got %v", sn.OutY)
	}
}

func TestPointerTouchDragPanScrollAndMobileKeyboard(t *testing.T) {
	canvas, _ := setupUIDOMAndGL(t)
	val := ""
	sliderVal := float32(0.0)
	scrollY := float32(0)
	listClicks := 0
	var seenVPW float32

	app, err := NewApp(canvas, func(f *Frame) {
		seenVPW = f.ViewportW()
		f.Div().Fill().Pad(10).Gap(10).Children(
			f.TextInput("mobIn", &val, "type", nil).H(40),
			f.Slider(&sliderVal, 0, 100, [4]float32{0.2, 0.7, 1, 1}),
			f.Div().H(120).BindScroll(&scrollY).Gap(8).Children(
				f.Button("Item 1").H(80).OnClick(func() { listClicks++ }),
				f.Div().H(160),
			),
		)
	})
	if err != nil {
		t.Fatalf("NewApp failed: %v", err)
	}
	defer app.Close()

	if touchAction := js.Value(canvas).Get("style").Get("touchAction").String(); touchAction != "none" {
		t.Fatalf("expected canvas style.touchAction='none', got %q", touchAction)
	}
	if !app.Step() || seenVPW != 400 {
		t.Fatalf("expected Step to set ViewportW=400 before renderFn, got %v", seenVPW)
	}

	dispatchPtr := func(target, ev string, id int, pt string, x, y float32) {
		js.Global().Get("eval").Invoke(`((tgt, ev, pid, pt, x, y) => {
			const map = tgt === "canvas" ? globalThis.__uiListeners : globalThis.__winListeners;
			for (const fn of (map[ev] || [])) {
				fn({ pointerId: pid, pointerType: pt, button: 0, clientX: x, clientY: y, offsetX: x, offsetY: y, preventDefault() {} });
			}
		})`).Invoke(target, ev, id, pt, x, y)
	}

	// Touch drag on Slider updates value immediately and continuously.
	dispatchPtr("canvas", "pointerdown", 11, "touch", 200, 72)
	dispatchPtr("window", "pointermove", 11, "touch", 300, 72)
	dispatchPtr("window", "pointerup", 11, "touch", 300, 72)
	if sliderVal <= 65 {
		t.Fatalf("expected touch drag on slider to advance past 65, got %v", sliderVal)
	}

	// Touch swipe inside BindScroll scrolls without triggering Item 1 OnClick.
	dispatchPtr("canvas", "pointerdown", 12, "touch", 100, 140)
	dispatchPtr("window", "pointermove", 12, "touch", 100, 90)
	dispatchPtr("window", "pointerup", 12, "touch", 100, 90)
	if scrollY <= 0 || listClicks != 0 {
		t.Fatalf("expected touch pan to scroll (%v) and suppress click (%d)", scrollY, listClicks)
	}

	// Short touch tap inside BindScroll below deadzone fires OnClick cleanly.
	dispatchPtr("canvas", "pointerdown", 13, "touch", 100, 120)
	dispatchPtr("window", "pointerup", 13, "touch", 100, 120)
	if listClicks != 1 {
		t.Fatalf("expected short touch tap to fire OnClick once, got %d", listClicks)
	}

	// Tapping TextInput focuses hidden DOM input and forwards mobile input events cleanly.
	dispatchPtr("canvas", "pointerdown", 14, "touch", 50, 25)
	dispatchPtr("window", "pointerup", 14, "touch", 50, 25)
	if app.FocusedKey() != "mobIn" {
		t.Fatalf("expected tap on TextInput to focus 'mobIn', got %q", app.FocusedKey())
	}
	if !js.Global().Get("__mockInput").Get("focused").Bool() {
		t.Fatal("expected hidden mobile <input> focused when TextInput receives focus")
	}

	js.Global().Get("eval").Invoke(`(() => {
		const inp = globalThis.__mockInput;
		inp.value = "hi";
		for (const fn of (globalThis.__inputListeners.input || [])) {
			fn({ target: inp, inputType: "insertText" });
		}
		// keydown from hidden input for printable key must be ignored (no duplicate 'a').
		for (const fn of (globalThis.__winListeners.keydown || [])) {
			fn({ target: inp, key: "a", ctrlKey: false, metaKey: false, shiftKey: false, preventDefault() {} });
		}
		// Backspace keydown followed by input deleteContentBackward deletes only once.
		for (const fn of (globalThis.__winListeners.keydown || [])) {
			fn({ target: inp, key: "Backspace", ctrlKey: false, metaKey: false, shiftKey: false, preventDefault() {} });
		}
		for (const fn of (globalThis.__inputListeners.input || [])) {
			fn({ target: inp, inputType: "deleteContentBackward" });
		}
	})()`)

	if val != "h" {
		t.Fatalf("expected mobile bridge value 'h', got %q", val)
	}
	if v := js.Global().Get("__mockInput").Get("value").String(); v != "" {
		t.Fatalf("expected hidden input cleared after processing, got %q", v)
	}

	app.Close()
	if !js.Global().Get("__mockInput").Get("removed").Bool() {
		t.Fatal("expected hidden mobile <input> removed on Close()")
	}
}
