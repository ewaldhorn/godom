package ui

import "testing"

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
