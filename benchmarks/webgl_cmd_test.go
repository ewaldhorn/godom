package benchmarks

import (
	"syscall/js"
	"testing"
	"unsafe"

	"github.com/ewaldhorn/godom/dom"
	"github.com/ewaldhorn/godom/webgl"
)

func newNoopWebGL2() js.Value {
	return js.Global().Get("eval").Invoke(`(() => ({
		callCount: 0,
		createBuffer() { return {}; },
		bindBuffer() { this.callCount++; },
		bufferSubData() { this.callCount++; },
		createShader() { return {}; },
		shaderSource() {},
		compileShader() {},
		getShaderParameter() { return true; },
		getShaderInfoLog() { return ""; },
		deleteShader() {},
		createProgram() { return {}; },
		attachShader() {},
		linkProgram() {},
		getProgramParameter() { return true; },
		getProgramInfoLog() { return ""; },
		getUniformLocation() { return {}; },
		useProgram() { this.callCount++; },
		uniform4f() { this.callCount++; },
		drawElementsInstanced() { this.callCount++; },
		getError() { return 0; }
	}))()`)
}

// BenchmarkWebGLDirectCalls measures 100 individual syscall/js WebGL2 calls per frame.
func BenchmarkWebGLDirectCalls(b *testing.B) {
	gl := newNoopWebGL2()
	prog := gl.Call("createProgram")
	loc := gl.Call("getUniformLocation", prog, "uColor")

	b.ReportAllocs()
	for b.Loop() {
		gl.Call("useProgram", prog)
		for range 49 {
			gl.Call("uniform4f", loc, 0.25, 0.5, 0.75, 1.0)
			gl.Call("drawElementsInstanced", webgl.TRIANGLES, 6, webgl.UNSIGNED_SHORT, 0, 1)
		}
		gl.Call("useProgram", js.Null())
	}
	if gl.Get("callCount").Int() == 0 {
		b.Fatal("expected noop WebGL2 calls to execute")
	}
}

// BenchmarkWebGLBatchedCmd measures packing the identical 100 WebGL2 operations into a reusable
// CommandBuffer and flushing them in a single WASM to JS crossing.
func BenchmarkWebGLBatchedCmd(b *testing.B) {
	mockGL := newNoopWebGL2()
	ctx := webgl.NewContext(dom.Handle(mockGL))
	cmd := webgl.NewCommandBuffer()

	prog, err := ctx.CompileProgram("void main(){}", "void main(){}")
	if err != nil {
		b.Fatalf("CompileProgram failed: %v", err)
	}
	loc := ctx.AllocUniform()
	cmd.CacheUniformLocation(loc, prog, "uColor")
	cmd.Flush(ctx)

	b.ReportAllocs()
	for b.Loop() {
		cmd.Reset()
		cmd.UseProgram(prog)
		for range 49 {
			cmd.Uniform4f(loc, 0.25, 0.5, 0.75, 1.0)
			cmd.DrawElementsInstanced(webgl.TRIANGLES, 6, webgl.UNSIGNED_SHORT, 0, 1)
		}
		cmd.UseProgram(0)
		if cmd.Overflowed() || cmd.OpCount() != 100 {
			b.Fatalf("unexpected op count %d (overflow=%v)", cmd.OpCount(), cmd.Overflowed())
		}
		cmd.Flush(ctx)
	}
	if mockGL.Get("callCount").Int() == 0 {
		b.Fatal("expected batched WebGL2 calls to execute")
	}
}

// BenchmarkWebGLDirectBufferSubData measures uploading a 256 quad instance buffer (24 KiB) paired
// with uniform and draw setup via direct syscall/js calls.
func BenchmarkWebGLDirectBufferSubData(b *testing.B) {
	gl := newNoopWebGL2()
	prog := gl.Call("createProgram")
	buf := gl.Call("createBuffer")
	loc := gl.Call("getUniformLocation", prog, "uColor")

	var floats [256 * 24]float32
	for i := range floats {
		floats[i] = float32(i)
	}
	raw := unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(floats[:]))), len(floats)*4)
	jsBuf := js.Global().Get("Uint8Array").New(len(raw))

	b.ReportAllocs()
	for b.Loop() {
		js.CopyBytesToJS(jsBuf, raw)
		gl.Call("useProgram", prog)
		for range 12 {
			gl.Call("uniform4f", loc, 0.25, 0.5, 0.75, 1.0)
		}
		gl.Call("bindBuffer", webgl.ARRAY_BUFFER, buf)
		gl.Call("bufferSubData", webgl.ARRAY_BUFFER, 0, jsBuf)
		gl.Call("drawElementsInstanced", webgl.TRIANGLES, 6, webgl.UNSIGNED_SHORT, 0, 256)
	}
}

// BenchmarkWebGLBatchedBufferSubData measures packing a 256 quad instance upload (24 KiB) paired
// with uniform and draw setup into CommandBuffer and flushing once per frame.
func BenchmarkWebGLBatchedBufferSubData(b *testing.B) {
	mockGL := newNoopWebGL2()
	ctx := webgl.NewContext(dom.Handle(mockGL))
	cmd := webgl.NewCommandBuffer()

	prog, err := ctx.CompileProgram("void main(){}", "void main(){}")
	if err != nil {
		b.Fatalf("CompileProgram failed: %v", err)
	}
	buf := ctx.AllocBuffer()
	loc := ctx.AllocUniform()
	cmd.CreateBuffer(buf)
	cmd.CacheUniformLocation(loc, prog, "uColor")
	cmd.Flush(ctx)

	var floats [256 * 24]float32
	for i := range floats {
		floats[i] = float32(i)
	}

	b.ReportAllocs()
	for b.Loop() {
		cmd.Reset()
		cmd.UseProgram(prog)
		for range 12 {
			cmd.Uniform4f(loc, 0.25, 0.5, 0.75, 1.0)
		}
		cmd.BindBuffer(webgl.ARRAY_BUFFER, buf)
		cmd.BufferSubDataFloats(webgl.ARRAY_BUFFER, 0, floats[:])
		cmd.DrawElementsInstanced(webgl.TRIANGLES, 6, webgl.UNSIGNED_SHORT, 0, 256)
		if cmd.Overflowed() {
			b.Fatal("unexpected buffer overflow")
		}
		cmd.Flush(ctx)
	}
}
