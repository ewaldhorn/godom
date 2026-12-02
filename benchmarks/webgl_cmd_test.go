package benchmarks

import (
	"syscall/js"
	"testing"

	"github.com/ewaldhorn/godom/dom"
	"github.com/ewaldhorn/godom/webgl"
)

func newNoopWebGL2() js.Value {
	return js.Global().Get("eval").Invoke(`(() => ({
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
		useProgram() {},
		uniform4f() {},
		drawElementsInstanced() {},
		getError() { return 0; }
	}))()`)
}

// BenchmarkWebGLDirectCalls measures 100 individual syscall/js WebGL2 calls per frame.
func BenchmarkWebGLDirectCalls(b *testing.B) {
	gl := newNoopWebGL2()
	prog := gl.Call("createProgram")
	loc := gl.Call("getUniformLocation", prog, "uColor")

	for b.Loop() {
		gl.Call("useProgram", prog)
		for range 49 {
			gl.Call("uniform4f", loc, 0.25, 0.5, 0.75, 1.0)
			gl.Call("drawElementsInstanced", webgl.TRIANGLES, 6, webgl.UNSIGNED_SHORT, 0, 1)
		}
		gl.Call("useProgram", js.Null())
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

	for b.Loop() {
		cmd.Reset()
		cmd.UseProgram(prog)
		for range 49 {
			cmd.Uniform4f(loc, 0.25, 0.5, 0.75, 1.0)
			cmd.DrawElementsInstanced(webgl.TRIANGLES, 6, webgl.UNSIGNED_SHORT, 0, 1)
		}
		cmd.UseProgram(0)
		cmd.Flush(ctx)
	}
}
