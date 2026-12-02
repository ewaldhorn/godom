package webgl

import (
	"bytes"
	"encoding/binary"
	"math"
	"syscall/js"
	"testing"

	"github.com/ewaldhorn/godom/dom"
)

func newMockWebGL2() js.Value {
	return js.Global().Get("eval").Invoke(`(() => {
		let nextObj = 1;
		return {
			calls: [],
			failCompile: false,
			createBuffer() { const o = { kind: "buf", id: nextObj++ }; this.calls.push(["createBuffer", o.id]); return o; },
			deleteBuffer(o) { this.calls.push(["deleteBuffer", o ? o.id : 0]); },
			createVertexArray() { const o = { kind: "vao", id: nextObj++ }; this.calls.push(["createVertexArray", o.id]); return o; },
			deleteVertexArray(o) { this.calls.push(["deleteVertexArray", o ? o.id : 0]); },
			createTexture() { const o = { kind: "tex", id: nextObj++ }; this.calls.push(["createTexture", o.id]); return o; },
			deleteTexture(o) { this.calls.push(["deleteTexture", o ? o.id : 0]); },
			createFramebuffer() { const o = { kind: "fbo", id: nextObj++ }; return o; },
			deleteFramebuffer(o) {},
			createRenderbuffer() { const o = { kind: "rbo", id: nextObj++ }; return o; },
			deleteRenderbuffer(o) {},
			createShader(t) { return { kind: "shader", type: t, id: nextObj++ }; },
			shaderSource(s, src) { s.src = src; },
			compileShader(s) { s.ok = !this.failCompile; },
			getShaderParameter(s, p) { return !!s.ok; },
			getShaderInfoLog(s) { return s.ok ? "" : "mock syntax error"; },
			deleteShader(s) { s.deleted = true; },
			createProgram() { return { kind: "program", id: nextObj++ }; },
			attachShader(p, s) {},
			linkProgram(p) { p.ok = true; },
			getProgramParameter(p, param) { return !!p.ok; },
			getProgramInfoLog(p) { return ""; },
			deleteProgram(p) { this.calls.push(["deleteProgram", p ? p.id : 0]); },
			getUniformLocation(p, name) { return { kind: "uniform", prog: p.id, name: name }; },
			viewport(x, y, w, h) { this.calls.push(["viewport", x, y, w, h]); },
			scissor(x, y, w, h) { this.calls.push(["scissor", x, y, w, h]); },
			clearColor(r, g, b, a) { this.calls.push(["clearColor", r, g, b, a]); },
			clearDepth(d) { this.calls.push(["clearDepth", d]); },
			clear(m) { this.calls.push(["clear", m]); },
			enable(c) { this.calls.push(["enable", c]); },
			disable(c) { this.calls.push(["disable", c]); },
			blendFunc(s, d) { this.calls.push(["blendFunc", s, d]); },
			blendFuncSeparate(a, b, c, d) { this.calls.push(["blendFuncSeparate", a, b, c, d]); },
			blendEquation(m) { this.calls.push(["blendEquation", m]); },
			depthFunc(f) { this.calls.push(["depthFunc", f]); },
			depthMask(f) { this.calls.push(["depthMask", f]); },
			cullFace(m) { this.calls.push(["cullFace", m]); },
			frontFace(m) { this.calls.push(["frontFace", m]); },
			colorMask(r, g, b, a) { this.calls.push(["colorMask", r, g, b, a]); },
			pixelStorei(p, v) { this.calls.push(["pixelStorei", p, v]); },
			bindBuffer(t, o) { this.calls.push(["bindBuffer", t, o ? o.id : 0]); },
			bindBufferBase(t, idx, o) { this.calls.push(["bindBufferBase", t, idx, o ? o.id : 0]); },
			bufferData(t, dataOrLen, usage, srcOff, len) {
				if (typeof dataOrLen === "number") {
					this.calls.push(["bufferDataLen", t, dataOrLen, usage]);
				} else {
					const slice = Array.from(dataOrLen.subarray(srcOff, srcOff + len));
					this.calls.push(["bufferDataSlice", t, usage, slice]);
				}
			},
			bufferSubData(t, dstOff, data, srcOff, len) {
				const slice = Array.from(data.subarray(srcOff, srcOff + len));
				this.calls.push(["bufferSubData", t, dstOff, slice]);
			},
			bindVertexArray(o) { this.calls.push(["bindVertexArray", o ? o.id : 0]); },
			enableVertexAttribArray(i) { this.calls.push(["enableVertexAttribArray", i]); },
			disableVertexAttribArray(i) { this.calls.push(["disableVertexAttribArray", i]); },
			vertexAttribPointer(i, sz, typ, norm, st, off) { this.calls.push(["vertexAttribPointer", i, sz, typ, norm, st, off]); },
			vertexAttribIPointer(i, sz, typ, st, off) { this.calls.push(["vertexAttribIPointer", i, sz, typ, st, off]); },
			vertexAttribDivisor(i, d) { this.calls.push(["vertexAttribDivisor", i, d]); },
			useProgram(p) { this.calls.push(["useProgram", p ? p.id : 0]); },
			uniform1i(l, x) { this.calls.push(["uniform1i", l.name, x]); },
			uniform1f(l, x) { this.calls.push(["uniform1f", l.name, x]); },
			uniform2f(l, x, y) { this.calls.push(["uniform2f", l.name, x, y]); },
			uniform3f(l, x, y, z) { this.calls.push(["uniform3f", l.name, x, y, z]); },
			uniform4f(l, x, y, z, w) { this.calls.push(["uniform4f", l.name, x, y, z, w]); },
			uniformMatrix3fv(l, tr, m) { this.calls.push(["uniformMatrix3fv", l.name, tr, Array.from(m)]); },
			uniformMatrix4fv(l, tr, m) { this.calls.push(["uniformMatrix4fv", l.name, tr, Array.from(m)]); },
			uniformBlockBinding(p, b, idx) { this.calls.push(["uniformBlockBinding", p.id, b, idx]); },
			activeTexture(u) { this.calls.push(["activeTexture", u]); },
			bindTexture(t, o) { this.calls.push(["bindTexture", t, o ? o.id : 0]); },
			texParameteri(t, p, v) { this.calls.push(["texParameteri", t, p, v]); },
			texImage2D(...args) { this.calls.push(["texImage2D", args.length, args[0], args[args.length - 1]]); },
			texSubImage2D(...args) { this.calls.push(["texSubImage2D", args.length, args[0], args[2], args[3], args[args.length - 1]]); },
			generateMipmap(t) { this.calls.push(["generateMipmap", t]); },
			bindFramebuffer(t, o) {},
			framebufferTexture2D() {},
			bindRenderbuffer(t, o) {},
			renderbufferStorage() {},
			framebufferRenderbuffer() {},
			drawArrays(m, f, c) { this.calls.push(["drawArrays", m, f, c]); },
			drawElements(m, c, t, o) { this.calls.push(["drawElements", m, c, t, o]); },
			drawArraysInstanced(m, f, c, ic) { this.calls.push(["drawArraysInstanced", m, f, c, ic]); },
			drawElementsInstanced(m, c, t, o, ic) { this.calls.push(["drawElementsInstanced", m, c, t, o, ic]); },
			getError() { return 0; },
			checkFramebufferStatus() { return 0x8CD5; },
			getParameter(p) { return 42; }
		};
	})()`)
}

func TestWireLayoutBasicOps(t *testing.T) {
	b := NewCommandBuffer(1024)
	b.Viewport(10, 20, 800, 600)
	b.ClearColor(0.25, 0.5, 0.75, 1.0)
	b.Clear(COLOR_BUFFER_BIT | DEPTH_BUFFER_BIT)
	b.Enable(BLEND)
	b.CacheUniformLocation(7, 3, "uRes")
	b.DrawElementsInstanced(TRIANGLES, 6, UNSIGNED_SHORT, 0, 128)

	var want bytes.Buffer
	want.WriteByte(OpViewport)
	_ = binary.Write(&want, binary.LittleEndian, [4]int32{10, 20, 800, 600})

	want.WriteByte(OpClearColor)
	_ = binary.Write(&want, binary.LittleEndian, [4]float32{0.25, 0.5, 0.75, 1.0})

	want.WriteByte(OpClear)
	_ = binary.Write(&want, binary.LittleEndian, COLOR_BUFFER_BIT|DEPTH_BUFFER_BIT)

	want.WriteByte(OpEnable)
	_ = binary.Write(&want, binary.LittleEndian, BLEND)

	want.WriteByte(OpCacheUniform)
	_ = binary.Write(&want, binary.LittleEndian, uint32(7))
	_ = binary.Write(&want, binary.LittleEndian, uint32(3))
	_ = binary.Write(&want, binary.LittleEndian, uint16(4))
	want.WriteString("uRes")

	want.WriteByte(OpDrawElementsInstanced)
	_ = binary.Write(&want, binary.LittleEndian, TRIANGLES)
	_ = binary.Write(&want, binary.LittleEndian, int32(6))
	_ = binary.Write(&want, binary.LittleEndian, UNSIGNED_SHORT)
	_ = binary.Write(&want, binary.LittleEndian, int32(0))
	_ = binary.Write(&want, binary.LittleEndian, int32(128))

	if !bytes.Equal(b.data, want.Bytes()) {
		t.Fatalf("wire layout mismatch:\n got: % x\nwant: % x", b.data, want.Bytes())
	}
	if b.OpCount() != 6 {
		t.Fatalf("OpCount = %d, want 6", b.OpCount())
	}
}

func TestWireLayoutBuffersAndMatrix(t *testing.T) {
	b := NewCommandBuffer(1024)
	floats := []float32{1.5, -2.5}
	b.BufferDataFloats(ARRAY_BUFFER, floats, STATIC_DRAW)
	b.BufferSubDataFloats(ARRAY_BUFFER, 16, floats)
	b.BufferDataU16(ELEMENT_ARRAY_BUFFER, []uint16{0, 1, 2}, STATIC_DRAW)

	var mat [16]float32
	mat[0], mat[5], mat[10], mat[15] = 1, 1, 1, 1
	b.UniformMatrix4fv(2, false, mat)

	var want bytes.Buffer
	want.WriteByte(OpBufferDataBytes)
	_ = binary.Write(&want, binary.LittleEndian, ARRAY_BUFFER)
	_ = binary.Write(&want, binary.LittleEndian, STATIC_DRAW)
	_ = binary.Write(&want, binary.LittleEndian, uint32(8))
	_ = binary.Write(&want, binary.LittleEndian, math.Float32bits(1.5))
	_ = binary.Write(&want, binary.LittleEndian, math.Float32bits(-2.5))

	want.WriteByte(OpBufferSubDataBytes)
	_ = binary.Write(&want, binary.LittleEndian, ARRAY_BUFFER)
	_ = binary.Write(&want, binary.LittleEndian, uint32(16))
	_ = binary.Write(&want, binary.LittleEndian, uint32(8))
	_ = binary.Write(&want, binary.LittleEndian, math.Float32bits(1.5))
	_ = binary.Write(&want, binary.LittleEndian, math.Float32bits(-2.5))

	want.WriteByte(OpBufferDataBytes)
	_ = binary.Write(&want, binary.LittleEndian, ELEMENT_ARRAY_BUFFER)
	_ = binary.Write(&want, binary.LittleEndian, STATIC_DRAW)
	_ = binary.Write(&want, binary.LittleEndian, uint32(6))
	_ = binary.Write(&want, binary.LittleEndian, [3]uint16{0, 1, 2})

	want.WriteByte(OpUniformMatrix4fv)
	_ = binary.Write(&want, binary.LittleEndian, uint32(2))
	want.WriteByte(0)
	_ = binary.Write(&want, binary.LittleEndian, mat)

	if !bytes.Equal(b.data, want.Bytes()) {
		t.Fatalf("buffer/matrix wire layout mismatch:\n got: % x\nwant: % x", b.data, want.Bytes())
	}
}

func TestResetAndOpCount(t *testing.T) {
	b := NewCommandBuffer(256)
	if b.Cap() != 256 || b.Len() != 0 || b.OpCount() != 0 {
		t.Fatalf("unexpected initial state: cap=%d len=%d ops=%d", b.Cap(), b.Len(), b.OpCount())
	}
	b.Enable(BLEND)
	b.Clear(COLOR_BUFFER_BIT)
	if b.OpCount() != 2 || b.Len() != 10 {
		t.Fatalf("before Reset: ops=%d len=%d, want 2 and 10", b.OpCount(), b.Len())
	}
	b.Reset()
	if b.OpCount() != 0 || b.Len() != 0 || b.Overflowed() {
		t.Fatalf("after Reset: ops=%d len=%d overflowed=%v", b.OpCount(), b.Len(), b.Overflowed())
	}
}

func TestOverflowShortCircuit(t *testing.T) {
	b := NewCommandBuffer(24)
	b.Viewport(0, 0, 100, 100) // 1 + 16 = 17 bytes
	if b.Overflowed() {
		t.Fatal("should not overflow after 17 bytes in 24 byte buffer")
	}
	b.ClearColor(1, 0, 0, 1) // needs 17 bytes, only 7 remain
	if !b.Overflowed() {
		t.Fatal("expected overflow after exceeding 24 byte capacity")
	}
	lenAfterOverflow := b.Len()
	opsAfterOverflow := b.OpCount()

	// Subsequent 5 byte op must be ignored even though 6 bytes may remain.
	b.Enable(BLEND)
	if b.Len() != lenAfterOverflow || b.OpCount() != opsAfterOverflow {
		t.Fatalf("writes continued after overflow: len %d -> %d, ops %d -> %d",
			lenAfterOverflow, b.Len(), opsAfterOverflow, b.OpCount())
	}

	// Overflowed Flush must be a no op.
	mockGL := newMockWebGL2()
	ctx := NewContext(dom.Handle(mockGL))
	b.Flush(ctx)
	if mockGL.Get("calls").Length() != 0 {
		t.Fatalf("expected Flush on overflowed buffer to emit 0 calls, got %d", mockGL.Get("calls").Length())
	}

	b.Reset()
	if b.Overflowed() || b.Len() != 0 || b.OpCount() != 0 {
		t.Fatal("Reset did not clear overflowed state")
	}
}

func TestDispatcherReplayAndIsolation(t *testing.T) {
	mockGL := newMockWebGL2()
	ctx := NewContext(dom.Handle(mockGL))
	ctx.SetDebug(true)

	// Synchronous compile failure check.
	mockGL.Set("failCompile", true)
	if _, err := ctx.CompileProgram("bad", "bad"); err == nil {
		t.Fatal("expected CompileProgram error when shader compile fails")
	}
	mockGL.Set("failCompile", false)

	prog, err := ctx.CompileProgram("void main(){}", "void main(){}")
	if err != nil {
		t.Fatalf("CompileProgram failed: %v", err)
	}
	if prog == 0 {
		t.Fatal("expected nonzero ProgramID")
	}

	if got := ctx.GetError(); got != NO_ERROR {
		t.Fatalf("GetError = %d, want 0", got)
	}
	if got := ctx.CheckFramebufferStatus(FRAMEBUFFER); got != FRAMEBUFFER_COMPLETE {
		t.Fatalf("CheckFramebufferStatus = %#x, want FRAMEBUFFER_COMPLETE", got)
	}
	if got := ctx.GetParameterInt(0x0D33); got != 42 {
		t.Fatalf("GetParameterInt = %d, want 42", got)
	}

	cmd := NewCommandBuffer(4096)
	vao := ctx.AllocVertexArray()
	vbo := ctx.AllocBuffer()
	tex := ctx.AllocTexture()
	uRes := ctx.AllocUniform()
	uMat := ctx.AllocUniform()

	srcCanvas := js.Global().Get("eval").Invoke(`({ tagName: "CANVAS", width: 64, height: 64 })`)
	srcID := ctx.RegisterSource(dom.Handle(srcCanvas))

	cmd.CreateVertexArray(vao)
	cmd.BindVertexArray(vao)
	cmd.CreateBuffer(vbo)
	cmd.BindBuffer(ARRAY_BUFFER, vbo)
	cmd.BufferDataFloats(ARRAY_BUFFER, []float32{1, 2}, STATIC_DRAW)
	cmd.BufferSubDataFloats(ARRAY_BUFFER, 0, []float32{3, 4})
	cmd.BufferDataFloats(ARRAY_BUFFER, nil, STATIC_DRAW) // empty slice must use size 0 overload
	cmd.BufferSubDataFloats(ARRAY_BUFFER, 0, nil)        // empty subdata must skip call
	cmd.EnableVertexAttribArray(0)
	cmd.VertexAttribPointer(0, 2, FLOAT, false, 8, 0)
	cmd.VertexAttribDivisor(0, 1)
	cmd.CacheUniformLocation(uRes, prog, "uRes")
	cmd.CacheUniformLocation(uMat, prog, "uMat")
	cmd.UseProgram(prog)
	cmd.Uniform2f(uRes, 800, 600)
	var m4 [16]float32
	m4[0], m4[5], m4[10], m4[15] = 1, 1, 1, 1
	cmd.UniformMatrix4fv(uMat, false, m4)
	cmd.CreateTexture(tex)
	cmd.BindTexture(TEXTURE_2D, tex)
	cmd.TexSubImage2DSource(TEXTURE_2D, 0, 4, 8, RGBA, UNSIGNED_BYTE, srcID)
	cmd.DrawElementsInstanced(TRIANGLES, 6, UNSIGNED_SHORT, 0, 10)
	cmd.Flush(ctx)

	firstJSBuf := cmd.jsBuf

	calls := mockGL.Get("calls")
	if calls.Length() == 0 {
		t.Fatal("expected mock WebGL2 calls after Flush")
	}

	// Verify key calls in sequence.
	findCall := func(name string) (js.Value, bool) {
		for i := range calls.Length() {
			c := calls.Index(i)
			if c.Index(0).String() == name {
				return c, true
			}
		}
		return js.Undefined(), false
	}

	if c, ok := findCall("bufferDataLen"); !ok || c.Index(2).Int() != 0 {
		t.Fatalf("expected empty BufferDataFloats to call bufferData(target, 0, usage), got %v", c)
	}
	if c, ok := findCall("uniform2f"); !ok || c.Index(1).String() != "uRes" || c.Index(2).Float() != 800 || c.Index(3).Float() != 600 {
		t.Fatalf("unexpected uniform2f call: %v", c)
	}
	if c, ok := findCall("texSubImage2D"); !ok || c.Index(1).Int() != 7 || c.Index(3).Int() != 4 || c.Index(4).Int() != 8 {
		t.Fatalf("unexpected texSubImage2D call from source: %v", c)
	}
	if c, ok := findCall("drawElementsInstanced"); !ok || c.Index(2).Int() != 6 || c.Index(5).Int() != 10 {
		t.Fatalf("unexpected drawElementsInstanced call: %v", c)
	}

	// Verify persistent JS Uint8Array reuse across flushes.
	cmd.Reset()
	cmd.Viewport(0, 0, 640, 480)
	cmd.Flush(ctx)
	if !cmd.jsBuf.Equal(firstJSBuf) {
		t.Fatal("expected CommandBuffer to reuse the same JS Uint8Array across flushes")
	}

	// Verify second WebGL2 context has an isolated WeakMap table (ID 1 does not collide).
	mockGL2 := newMockWebGL2()
	ctx2 := NewContext(dom.Handle(mockGL2))
	cmd.Reset()
	b2 := ctx2.AllocBuffer()
	cmd.CreateBuffer(b2)
	cmd.BindBuffer(ARRAY_BUFFER, b2)
	cmd.Flush(ctx2)
	calls2 := mockGL2.Get("calls")
	if calls2.Length() != 2 || calls2.Index(0).Index(0).String() != "createBuffer" || calls2.Index(1).Index(0).String() != "bindBuffer" {
		t.Fatalf("unexpected calls on second isolated context: length=%d", calls2.Length())
	}

	ctx.UnregisterSource(srcID)
}
