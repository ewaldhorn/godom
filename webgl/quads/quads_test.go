package quads

import (
	"syscall/js"
	"testing"
	"unsafe"

	"github.com/ewaldhorn/godom/colour"
	"github.com/ewaldhorn/godom/dom"
	"github.com/ewaldhorn/godom/webgl"
)

func newMockGL() js.Value {
	return js.Global().Get("eval").Invoke(`(() => {
		let nextObj = 1;
		return {
			calls: [],
			allCalls: [],
			createBuffer() { const o = { id: nextObj++ }; this.allCalls.push(["createBuffer", o.id]); return o; },
			deleteBuffer(o) { this.allCalls.push(["deleteBuffer", o ? o.id : 0]); },
			createVertexArray() { const o = { id: nextObj++ }; this.allCalls.push(["createVertexArray", o.id]); return o; },
			deleteVertexArray(o) { this.allCalls.push(["deleteVertexArray", o ? o.id : 0]); },
			createTexture() { const o = { id: nextObj++ }; this.allCalls.push(["createTexture", o.id]); return o; },
			deleteTexture(o) { this.allCalls.push(["deleteTexture", o ? o.id : 0]); },
			createShader() { return { id: nextObj++ }; },
			shaderSource() {},
			compileShader() {},
			getShaderParameter() { return true; },
			getShaderInfoLog() { return ""; },
			deleteShader() {},
			createProgram() { return { id: nextObj++ }; },
			attachShader() {},
			linkProgram() {},
			getProgramParameter() { return true; },
			getProgramInfoLog() { return ""; },
			deleteProgram(p) { this.allCalls.push(["deleteProgram", p ? p.id : 0]); },
			getUniformLocation(p, n) { return { name: n }; },
			enable(c) { this.allCalls.push(["enable", c]); },
			disable(c) { this.allCalls.push(["disable", c]); },
			blendFunc() {},
			blendFuncSeparate(a, b, c, d) { this.allCalls.push(["blendFuncSeparate", a, b, c, d]); },
			bindBuffer() {},
			bufferData(t, dataOrLen, usage) {
				if (typeof dataOrLen === "number") {
					this.allCalls.push(["bufferDataLen", t, dataOrLen, usage]);
				}
			},
			bufferSubData(t, off, data, srcOff, len) { this.calls.push(["bufferSubData", off, len]); },
			bindVertexArray() {},
			enableVertexAttribArray() {},
			vertexAttribPointer() {},
			vertexAttribDivisor() {},
			useProgram() {},
			uniform2f() {},
			uniform1i() {},
			activeTexture() {},
			bindTexture() {},
			texParameteri() {},
			texImage2D() {},
			drawElementsInstanced(m, c, t, o, ic) { this.calls.push(["drawElementsInstanced", c, ic]); },
			getError() { return 0; }
		};
	})()`)
}

func TestQuadInstanceSizeAndColor(t *testing.T) {
	if got := unsafe.Sizeof(QuadInstance{}); got != 96 {
		t.Fatalf("QuadInstance size = %d, want 96", got)
	}
	c := ColorFromColour(colour.Colour{R: 255, G: 0, B: 255, A: 255})
	if c[0] != 1.0 || c[1] != 0.0 || c[2] != 1.0 || c[3] != 1.0 {
		t.Fatalf("unexpected ColorFromColour output: %v", c)
	}
}

func TestClipStackAndCulling(t *testing.T) {
	r := &Renderer{
		instances: make([]QuadInstance, 0, 16),
		clipStack: make([]Rect, 0, 8),
	}
	r.Begin(800, 600)
	r.PushClip(100, 100, 200, 200)
	r.PushClip(250, 150, 200, 200) // Intersection: [250..300, 150..300]

	clip, ok := r.currentClip()
	if !ok || clip.X != 250 || clip.Y != 150 || clip.W != 50 || clip.H != 150 {
		t.Fatalf("unexpected intersected clip: %+v (ok=%v)", clip, ok)
	}

	// Out of clip quad must be culled.
	r.AddBox(Box{X: 10, Y: 10, W: 40, H: 40, Bg: [4]float32{1, 1, 1, 1}})
	if r.Count() != 0 {
		t.Fatalf("expected out of clip box to be culled, got count=%d", r.Count())
	}

	// Overlapping quad must be retained with intersected clip.
	r.AddBox(Box{X: 260, Y: 160, W: 40, H: 40, Bg: [4]float32{1, 1, 1, 1}})
	if r.Count() != 1 || r.instances[0].ClipX != 250 || r.instances[0].ClipW != 50 {
		t.Fatalf("expected clipped box with ClipX=250 ClipW=50, got %+v", r.instances)
	}

	// Empty nested clip must reject everything inside it.
	r.PushClip(0, 0, 10, 10)
	r.AddBox(Box{X: 0, Y: 0, W: 500, H: 500, Bg: [4]float32{1, 1, 1, 1}})
	if r.Count() != 1 {
		t.Fatalf("expected box inside empty clip intersection to be culled, got count=%d", r.Count())
	}
	r.PopClip()

	r.PopClip()
	r.PopClip()
	clipFull, okFull := r.currentClip()
	if !okFull || clipFull.W != 800 || clipFull.H != 600 {
		t.Fatalf("expected full viewport clip after PopClip, got %+v", clipFull)
	}
}

func TestRendererSetupAndFlush(t *testing.T) {
	mockGL := newMockGL()
	ctx := webgl.NewContext(dom.Handle(mockGL))
	cmd := webgl.NewCommandBuffer(65536)

	r, err := NewRenderer(ctx, cmd, 8)
	if err != nil {
		t.Fatalf("NewRenderer failed: %v", err)
	}
	cmd.Flush(ctx)

	r.Begin(800, 600)
	r.AddShadow(10, 14, 120, 80, 8, 12, [4]float32{0, 0, 0, 0.5})
	r.AddBox(Box{X: 10, Y: 10, W: 120, H: 80, CornerRadius: 8, Bg: [4]float32{0.2, 0.3, 0.4, 1}})
	r.AddTextMask(20, 20, 60, 16, 0, 0, 0.1, 0.1, [4]float32{1, 1, 1, 1})
	r.AddTextured(20, 40, 24, 24, 0, 0, 0.2, 0.2, [4]float32{1, 1, 1, 1})

	if r.Count() != 4 {
		t.Fatalf("expected 4 queued quads, got %d", r.Count())
	}

	cmd.Reset()
	r.Flush(cmd, 0)
	cmd.Flush(ctx)

	calls := mockGL.Get("calls")
	if calls.Length() != 2 {
		t.Fatalf("expected 2 recorded frame calls (bufferSubData + drawElementsInstanced), got %d", calls.Length())
	}
	sub := calls.Index(0)
	if sub.Index(0).String() != "bufferSubData" || sub.Index(2).Int() != 4*96 {
		t.Fatalf("unexpected bufferSubData call: %v %v", sub.Index(0), sub.Index(2))
	}
	draw := calls.Index(1)
	if draw.Index(0).String() != "drawElementsInstanced" || draw.Index(1).Int() != 6 || draw.Index(2).Int() != 4 {
		t.Fatalf("unexpected drawElementsInstanced call: %v %v %v", draw.Index(0), draw.Index(1), draw.Index(2))
	}

	r.Begin(800, 600)
	if r.Count() != 0 {
		t.Fatalf("expected Begin to reset count to 0, got %d", r.Count())
	}
}

func TestHardenedQuadsResizeOverflowClipAndDestroy(t *testing.T) {
	mockGL := newMockGL()
	ctx := webgl.NewContext(dom.Handle(mockGL))
	cmd := webgl.NewCommandBuffer(65536)

	r, err := NewRenderer(ctx, cmd, 2)
	if err != nil {
		t.Fatalf("NewRenderer failed: %v", err)
	}
	cmd.Flush(ctx)

	// Overflow test: queuing more data than tinyCmd capacity must NOT advance gpuCap.
	r.Begin(800, 600)
	for i := range 6 {
		r.AddBox(Box{X: float32(i * 10), Y: 0, W: 8, H: 8, Bg: [4]float32{1, 1, 1, 1}})
	}
	tinyCmd := webgl.NewCommandBuffer(128)
	r.Flush(tinyCmd, 0)
	if !tinyCmd.Overflowed() {
		t.Fatal("expected tinyCmd overflow")
	}
	if r.gpuCap != 2 {
		t.Fatalf("expected gpuCap to stay 2 when cmd overflowed, got %d", r.gpuCap)
	}

	// Now flush with full command buffer -> should reallocate GPU buffer to 8 (8*96 = 768).
	cmd.Reset()
	r.Flush(cmd, 0)
	if r.gpuCap != 8 {
		t.Fatalf("expected gpuCap grown to 8, got %d", r.gpuCap)
	}
	cmd.Flush(ctx)

	allCalls := mockGL.Get("allCalls")
	var sawResize768, sawBlendSep bool
	for i := range allCalls.Length() {
		c := allCalls.Index(i)
		switch c.Index(0).String() {
		case "bufferDataLen":
			if c.Index(2).Int() == 8*96 {
				sawResize768 = true
			}
		case "blendFuncSeparate":
			if uint32(c.Index(1).Int()) == webgl.SRC_ALPHA && uint32(c.Index(3).Int()) == webgl.ONE {
				sawBlendSep = true
			}
		}
	}
	if !sawResize768 || !sawBlendSep {
		t.Fatalf("expected resize768=%v and blendFuncSeparate=%v", sawResize768, sawBlendSep)
	}

	// Test AddInstance auto clip, explicit clip, and PopClip underflow.
	r.PopClip() // safe underflow no op
	r.Begin(400, 300)
	r.PushClip(10, 10, 50, 50)
	r.AddInstance(QuadInstance{X: 15, Y: 15, W: 20, H: 20})
	r.AddInstance(QuadInstance{X: 15, Y: 15, W: 0, H: 20}) // skipped
	if r.Count() != 1 || r.instances[0].ClipW != 50 {
		t.Fatalf("unexpected AddInstance state: count=%d instances=%+v", r.Count(), r.instances)
	}
	r.PopClip()

	// Test Destroy deletes all 6 GPU resources.
	cmd.Reset()
	r.Destroy(cmd)
	cmd.Flush(ctx)
	deleted := 0
	for i := range allCalls.Length() {
		fn := allCalls.Index(i).Index(0).String()
		if fn == "deleteBuffer" || fn == "deleteVertexArray" || fn == "deleteTexture" || fn == "deleteProgram" {
			deleted++
		}
	}
	if deleted != 6 {
		t.Fatalf("expected 6 resources deleted on Destroy, got %d", deleted)
	}
}

func TestAddLineAndCircle(t *testing.T) {
	if got := unsafe.Sizeof(QuadInstance{}); got != 96 {
		t.Fatalf("QuadInstance size changed to %d, want 96", got)
	}

	r := &Renderer{
		width:     400,
		height:    300,
		instances: make([]QuadInstance, 0, 8),
		clipStack: make([]Rect, 0, 4),
	}
	r.Begin(400, 300)
	r.PushClip(0, 0, 200, 200)
	r.AddLine(10, 20, 110, 80, 4, [4]float32{0.2, 0.8, 1.0, 1.0})
	r.AddCircle(50, 60, 12, [4]float32{1.0, 0.5, 0.0, 1.0})
	// Out of clip line should be culled.
	r.AddLine(250, 250, 300, 300, 3, [4]float32{1, 1, 1, 1})
	// Zero alpha or zero radius should be skipped.
	r.AddLine(10, 10, 50, 50, 2, [4]float32{1, 1, 1, 0})
	r.AddCircle(50, 50, 0, [4]float32{1, 1, 1, 1})

	if r.Count() != 2 {
		t.Fatalf("expected 2 clipped line/circle instances, got %d", r.Count())
	}
	line := r.instances[0]
	if line.Mode != ModeLine || line.BorderWidth != 4 || line.U0 != 10 || line.V0 != 20 || line.U1 != 110 || line.V1 != 80 {
		t.Fatalf("unexpected line instance fields: %+v", line)
	}
	circ := r.instances[1]
	if circ.Mode != ModeLine || circ.BorderWidth != 24 || circ.U0 != 50 || circ.V0 != 60 || circ.U1 != 50 || circ.V1 != 60 {
		t.Fatalf("unexpected circle instance fields: %+v", circ)
	}
}
