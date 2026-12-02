package webgl

import (
	_ "embed"
	"errors"
	"syscall/js"

	"github.com/ewaldhorn/godom/dom"
)

//go:embed dispatcher.js
var dispatcherJS string

func ensureDispatcher() {
	if !js.Global().Get("godomWebGLFlush").IsUndefined() {
		return
	}
	js.Global().Get("Function").New(dispatcherJS).Invoke()
}

// Context manages WebGL2 resource handle allocation, synchronous shader compilation, and
// diagnostic queries for a live WebGL2RenderingContext handle.
type Context struct {
	gl    dom.Handle
	debug bool

	nextBuf  uint32
	nextVAO  uint32
	nextProg uint32
	nextTex  uint32
	nextFBO  uint32
	nextRBO  uint32
	nextUni  uint32
	nextSrc  uint32
}

// NewContext wraps a WebGL2RenderingContext handle and installs the embedded JS dispatcher if needed.
func NewContext(gl dom.Handle) *Context {
	ensureDispatcher()
	return &Context{gl: gl}
}

// Handle returns the underlying dom.Handle for the WebGL2RenderingContext.
func (c *Context) Handle() dom.Handle {
	return c.gl
}

// SetDebug enables or disables per opcode gl.getError() checks inside godomWebGLFlush.
func (c *Context) SetDebug(enabled bool) {
	c.debug = enabled
}

// Debug reports whether per opcode error checking is enabled.
func (c *Context) Debug() bool {
	return c.debug
}

// AllocBuffer allocates a new BufferID.
func (c *Context) AllocBuffer() BufferID {
	c.nextBuf++
	return BufferID(c.nextBuf)
}

// AllocVertexArray allocates a new VertexArrayID.
func (c *Context) AllocVertexArray() VertexArrayID {
	c.nextVAO++
	return VertexArrayID(c.nextVAO)
}

// AllocTexture allocates a new TextureID.
func (c *Context) AllocTexture() TextureID {
	c.nextTex++
	return TextureID(c.nextTex)
}

// AllocFramebuffer allocates a new FramebufferID.
func (c *Context) AllocFramebuffer() FramebufferID {
	c.nextFBO++
	return FramebufferID(c.nextFBO)
}

// AllocRenderbuffer allocates a new RenderbufferID.
func (c *Context) AllocRenderbuffer() RenderbufferID {
	c.nextRBO++
	return RenderbufferID(c.nextRBO)
}

// AllocUniform allocates a new UniformID for batched uniform lookup and updates.
func (c *Context) AllocUniform() UniformID {
	c.nextUni++
	return UniformID(c.nextUni)
}

// RegisterSource associates a DOM canvas, image, or video handle with a CanvasSourceID for
// batched texture uploads via TexImage2DSource or TexSubImage2DSource.
func (c *Context) RegisterSource(src dom.Handle) CanvasSourceID {
	c.nextSrc++
	id := CanvasSourceID(c.nextSrc)
	js.Global().Get("godomWebGLRegisterSource").Invoke(js.Value(c.gl), uint32(id), js.Value(src))
	return id
}

// UnregisterSource removes a previously registered CanvasSourceID from the JS source table.
func (c *Context) UnregisterSource(id CanvasSourceID) {
	js.Global().Get("godomWebGLUnregisterSource").Invoke(js.Value(c.gl), uint32(id))
}

// CompileProgram synchronously compiles vertex and fragment shaders, links a WebGLProgram, and
// registers it under a new ProgramID. Temporary shader objects are detached and deleted before return.
func (c *Context) CompileProgram(vertSrc, fragSrc string) (ProgramID, error) {
	if c == nil || !c.gl.IsValid() {
		return 0, errors.New("webgl: invalid WebGL2 context")
	}
	gl := js.Value(c.gl)

	vs, err := compileShader(gl, VERTEX_SHADER, vertSrc, "vertex")
	if err != nil {
		return 0, err
	}
	defer gl.Call("deleteShader", vs)

	fs, err := compileShader(gl, FRAGMENT_SHADER, fragSrc, "fragment")
	if err != nil {
		return 0, err
	}
	defer gl.Call("deleteShader", fs)

	prog := gl.Call("createProgram")
	if !prog.Truthy() {
		return 0, errors.New("webgl: createProgram returned null")
	}
	gl.Call("attachShader", prog, vs)
	gl.Call("attachShader", prog, fs)
	gl.Call("linkProgram", prog)

	linked := gl.Call("getProgramParameter", prog, LINK_STATUS).Truthy()
	if gl.Get("detachShader").Type() == js.TypeFunction {
		gl.Call("detachShader", prog, vs)
		gl.Call("detachShader", prog, fs)
	}
	if !linked {
		info := ""
		if v := gl.Call("getProgramInfoLog", prog); v.Type() == js.TypeString {
			info = v.String()
		}
		gl.Call("deleteProgram", prog)
		return 0, errors.New("webgl: program link failed: " + info)
	}

	c.nextProg++
	id := ProgramID(c.nextProg)
	js.Global().Get("godomWebGLRegisterProgram").Invoke(gl, uint32(id), prog)
	return id, nil
}

func compileShader(gl js.Value, shaderType uint32, src, label string) (js.Value, error) {
	sh := gl.Call("createShader", shaderType)
	if !sh.Truthy() {
		return js.Undefined(), errors.New("webgl: createShader returned null for " + label)
	}
	gl.Call("shaderSource", sh, src)
	gl.Call("compileShader", sh)
	if !gl.Call("getShaderParameter", sh, COMPILE_STATUS).Truthy() {
		info := ""
		if v := gl.Call("getShaderInfoLog", sh); v.Type() == js.TypeString {
			info = v.String()
		}
		gl.Call("deleteShader", sh)
		return js.Undefined(), errors.New("webgl: " + label + " shader compile failed: " + info)
	}
	return sh, nil
}

// GetUniformBlockIndex queries gl.getUniformBlockIndex(prog, name) synchronously for UniformBlockBinding.
func (c *Context) GetUniformBlockIndex(prog ProgramID, name string) uint32 {
	if c == nil || !c.gl.IsValid() || prog == 0 {
		return INVALID_INDEX
	}
	fn := js.Global().Get("godomWebGLGetUniformBlockIndex")
	if fn.Type() != js.TypeFunction {
		return INVALID_INDEX
	}
	v := fn.Invoke(js.Value(c.gl), uint32(prog), name)
	if v.Type() != js.TypeNumber {
		return INVALID_INDEX
	}
	return uint32(v.Int())
}

// GetError queries gl.getError() synchronously.
func (c *Context) GetError() uint32 {
	if c == nil || !c.gl.IsValid() {
		return INVALID_OPERATION
	}
	v := js.Value(c.gl).Call("getError")
	if v.Type() != js.TypeNumber {
		return INVALID_OPERATION
	}
	return uint32(v.Int())
}

// CheckFramebufferStatus queries gl.checkFramebufferStatus(target) synchronously.
func (c *Context) CheckFramebufferStatus(target uint32) uint32 {
	if c == nil || !c.gl.IsValid() {
		return 0
	}
	v := js.Value(c.gl).Call("checkFramebufferStatus", target)
	if v.Type() != js.TypeNumber {
		return 0
	}
	return uint32(v.Int())
}

// GetParameterInt queries an integer WebGL parameter synchronously via gl.getParameter(pname).
func (c *Context) GetParameterInt(pname uint32) int {
	if c == nil || !c.gl.IsValid() {
		return 0
	}
	v := js.Value(c.gl).Call("getParameter", pname)
	if v.Type() != js.TypeNumber {
		return 0
	}
	return v.Int()
}
