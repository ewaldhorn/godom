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
