package webgl

import (
	"math"
	"syscall/js"
	"unsafe"
)

// DefaultCapacity is the default command buffer size in bytes (2 MiB).
const DefaultCapacity = 2 << 20

// Command opcodes matching webgl/dispatcher.js.
const (
	OpCreateBuffer       uint8 = 0x01
	OpDeleteBuffer       uint8 = 0x02
	OpCreateVertexArray  uint8 = 0x03
	OpDeleteVertexArray  uint8 = 0x04
	OpCreateTexture      uint8 = 0x05
	OpDeleteTexture      uint8 = 0x06
	OpCreateFramebuffer  uint8 = 0x07
	OpDeleteFramebuffer  uint8 = 0x08
	OpCreateRenderbuffer uint8 = 0x09
	OpDeleteRenderbuffer uint8 = 0x0A
	OpDeleteProgram      uint8 = 0x0B
	OpCacheUniform       uint8 = 0x0C

	OpViewport          uint8 = 0x10
	OpScissor           uint8 = 0x11
	OpClearColor        uint8 = 0x12
	OpClearDepth        uint8 = 0x13
	OpClear             uint8 = 0x14
	OpEnable            uint8 = 0x15
	OpDisable           uint8 = 0x16
	OpBlendFunc         uint8 = 0x17
	OpBlendFuncSeparate uint8 = 0x18
	OpBlendEquation     uint8 = 0x19
	OpDepthFunc         uint8 = 0x1A
	OpDepthMask         uint8 = 0x1B
	OpCullFace          uint8 = 0x1C
	OpFrontFace         uint8 = 0x1D
	OpColorMask         uint8 = 0x1E
	OpPixelStorei       uint8 = 0x1F

	OpBindBuffer               uint8 = 0x20
	OpBindBufferBase           uint8 = 0x21
	OpBufferDataAlloc          uint8 = 0x22
	OpBufferDataBytes          uint8 = 0x23
	OpBufferSubDataBytes       uint8 = 0x24
	OpBindVertexArray          uint8 = 0x25
	OpEnableVertexAttribArray  uint8 = 0x26
	OpDisableVertexAttribArray uint8 = 0x27
	OpVertexAttribPointer      uint8 = 0x28
	OpVertexAttribIPointer     uint8 = 0x29
	OpVertexAttribDivisor      uint8 = 0x2A

	OpUseProgram          uint8 = 0x30
	OpUniform1i           uint8 = 0x31
	OpUniform1f           uint8 = 0x32
	OpUniform2f           uint8 = 0x33
	OpUniform3f           uint8 = 0x34
	OpUniform4f           uint8 = 0x35
	OpUniformMatrix3fv    uint8 = 0x36
	OpUniformMatrix4fv    uint8 = 0x37
	OpUniformBlockBinding uint8 = 0x38

	OpActiveTexture           uint8 = 0x40
	OpBindTexture             uint8 = 0x41
	OpTexParameteri           uint8 = 0x42
	OpTexImage2DBytes         uint8 = 0x43
	OpTexSubImage2DBytes      uint8 = 0x44
	OpTexImage2DSource        uint8 = 0x45
	OpTexSubImage2DSource     uint8 = 0x46
	OpGenerateMipmap          uint8 = 0x47
	OpBindFramebuffer         uint8 = 0x48
	OpFramebufferTexture2D    uint8 = 0x49
	OpBindRenderbuffer        uint8 = 0x4A
	OpRenderbufferStorage     uint8 = 0x4B
	OpFramebufferRenderbuffer uint8 = 0x4C

	OpDrawArrays            uint8 = 0x50
	OpDrawElements          uint8 = 0x51
	OpDrawArraysInstanced   uint8 = 0x52
	OpDrawElementsInstanced uint8 = 0x53
)

// CommandBuffer is a fixed capacity binary command arena reused across frames.
type CommandBuffer struct {
	data       []byte
	capacity   int
	opCount    int
	overflowed bool
	jsBuf      js.Value
	flushFn    js.Value
}

// NewCommandBuffer allocates a reusable CommandBuffer. If capacity is omitted or nonpositive,
// DefaultCapacity is used.
func NewCommandBuffer(capacity ...int) *CommandBuffer {
	capBytes := DefaultCapacity
	if len(capacity) > 0 && capacity[0] > 0 {
		capBytes = capacity[0]
	}
	return &CommandBuffer{
		data:     make([]byte, 0, capBytes),
		capacity: capBytes,
	}
}

// Reset rewinds the buffer for the next frame without releasing its backing array.
func (b *CommandBuffer) Reset() {
	b.data = b.data[:0]
	b.opCount = 0
	b.overflowed = false
}

// Len returns the number of recorded bytes currently in the buffer.
func (b *CommandBuffer) Len() int { return len(b.data) }

// Cap returns the fixed byte capacity of the buffer.
func (b *CommandBuffer) Cap() int { return b.capacity }

// OpCount returns the number of recorded WebGL2 commands in the buffer.
func (b *CommandBuffer) OpCount() int { return b.opCount }

// Overflowed reports whether recording exceeded Cap.
func (b *CommandBuffer) Overflowed() bool { return b.overflowed }

// Flush copies the recorded command stream into a persistent JS Uint8Array and replays it onto
// ctx in a single WASM to JS call. No op if empty, overflowed, or ctx is invalid.
func (b *CommandBuffer) Flush(ctx *Context) {
	if b.overflowed {
		if ctx != nil && ctx.debug {
			if con := js.Global().Get("console"); con.Truthy() {
				con.Call("warn", "webgl.CommandBuffer.Flush: buffer overflowed; dropping frame")
			}
		}
		return
	}
	if len(b.data) == 0 || ctx == nil || !ctx.gl.IsValid() {
		return
	}
	if b.jsBuf.IsUndefined() {
		b.jsBuf = js.Global().Get("Uint8Array").New(b.capacity)
	}
	if !b.flushFn.Truthy() {
		b.flushFn = js.Global().Get("godomWebGLFlush")
	}
	if !b.flushFn.Truthy() {
		return
	}
	js.CopyBytesToJS(b.jsBuf, b.data)
	b.flushFn.Invoke(js.Value(ctx.gl), b.jsBuf, len(b.data), ctx.debug)
}

// Low level little endian encoders.

func (b *CommandBuffer) putOp(op uint8) {
	if b.overflowed || len(b.data)+1 > b.capacity {
		b.overflowed = true
		return
	}
	b.opCount++
	b.data = append(b.data, op)
}

func (b *CommandBuffer) putU8(v uint8) {
	if b.overflowed || len(b.data)+1 > b.capacity {
		b.overflowed = true
		return
	}
	b.data = append(b.data, v)
}

func (b *CommandBuffer) putBool(v bool) {
	if v {
		b.putU8(1)
	} else {
		b.putU8(0)
	}
}

func (b *CommandBuffer) putU16(v uint16) {
	if b.overflowed || len(b.data)+2 > b.capacity {
		b.overflowed = true
		return
	}
	b.data = append(b.data, uint8(v), uint8(v>>8))
}

func (b *CommandBuffer) putU32(v uint32) {
	if b.overflowed || len(b.data)+4 > b.capacity {
		b.overflowed = true
		return
	}
	b.data = append(b.data, uint8(v), uint8(v>>8), uint8(v>>16), uint8(v>>24))
}

func (b *CommandBuffer) putI32(v int32) {
	b.putU32(uint32(v))
}

func (b *CommandBuffer) putF32(v float32) {
	b.putU32(math.Float32bits(v))
}

func (b *CommandBuffer) putStr(s string) {
	n := min(len(s), 0xFFFF)
	if b.overflowed || len(b.data)+2+n > b.capacity {
		b.overflowed = true
		return
	}
	b.putU16(uint16(n))
	b.data = append(b.data, s[:n]...)
}

func (b *CommandBuffer) putBytes(p []byte) {
	if b.overflowed || len(p) > b.capacity-4-len(b.data) {
		b.overflowed = true
		return
	}
	n := uint32(len(p))
	b.data = append(b.data, uint8(n), uint8(n>>8), uint8(n>>16), uint8(n>>24))
	if len(p) > 0 {
		b.data = append(b.data, p...)
	}
}

// Resource lifecycle commands.

func (b *CommandBuffer) CreateBuffer(id BufferID) { b.putOp(OpCreateBuffer); b.putU32(uint32(id)) }
func (b *CommandBuffer) DeleteBuffer(id BufferID) { b.putOp(OpDeleteBuffer); b.putU32(uint32(id)) }
func (b *CommandBuffer) CreateVertexArray(id VertexArrayID) {
	b.putOp(OpCreateVertexArray)
	b.putU32(uint32(id))
}
func (b *CommandBuffer) DeleteVertexArray(id VertexArrayID) {
	b.putOp(OpDeleteVertexArray)
	b.putU32(uint32(id))
}
func (b *CommandBuffer) CreateTexture(id TextureID) { b.putOp(OpCreateTexture); b.putU32(uint32(id)) }
func (b *CommandBuffer) DeleteTexture(id TextureID) { b.putOp(OpDeleteTexture); b.putU32(uint32(id)) }
func (b *CommandBuffer) CreateFramebuffer(id FramebufferID) {
	b.putOp(OpCreateFramebuffer)
	b.putU32(uint32(id))
}
func (b *CommandBuffer) DeleteFramebuffer(id FramebufferID) {
	b.putOp(OpDeleteFramebuffer)
	b.putU32(uint32(id))
}
func (b *CommandBuffer) CreateRenderbuffer(id RenderbufferID) {
	b.putOp(OpCreateRenderbuffer)
	b.putU32(uint32(id))
}
func (b *CommandBuffer) DeleteRenderbuffer(id RenderbufferID) {
	b.putOp(OpDeleteRenderbuffer)
	b.putU32(uint32(id))
}
func (b *CommandBuffer) DeleteProgram(id ProgramID) { b.putOp(OpDeleteProgram); b.putU32(uint32(id)) }

func (b *CommandBuffer) CacheUniformLocation(id UniformID, prog ProgramID, name string) {
	b.putOp(OpCacheUniform)
	b.putU32(uint32(id))
	b.putU32(uint32(prog))
	b.putStr(name)
}

// State and framebuffer clear commands.

func (b *CommandBuffer) Viewport(x, y, w, h int32) {
	b.putOp(OpViewport)
	b.putI32(x)
	b.putI32(y)
	b.putI32(w)
	b.putI32(h)
}

func (b *CommandBuffer) Scissor(x, y, w, h int32) {
	b.putOp(OpScissor)
	b.putI32(x)
	b.putI32(y)
	b.putI32(w)
	b.putI32(h)
}

func (b *CommandBuffer) ClearColor(r, g, bl, a float32) {
	b.putOp(OpClearColor)
	b.putF32(r)
	b.putF32(g)
	b.putF32(bl)
	b.putF32(a)
}

func (b *CommandBuffer) ClearDepth(d float32) {
	b.putOp(OpClearDepth)
	b.putF32(d)
}

func (b *CommandBuffer) Clear(mask uint32)      { b.putOp(OpClear); b.putU32(mask) }
func (b *CommandBuffer) Enable(cap uint32)      { b.putOp(OpEnable); b.putU32(cap) }
func (b *CommandBuffer) Disable(cap uint32)     { b.putOp(OpDisable); b.putU32(cap) }
func (b *CommandBuffer) BlendEquation(m uint32) { b.putOp(OpBlendEquation); b.putU32(m) }
func (b *CommandBuffer) DepthFunc(fn uint32)    { b.putOp(OpDepthFunc); b.putU32(fn) }
func (b *CommandBuffer) DepthMask(flag bool)    { b.putOp(OpDepthMask); b.putBool(flag) }
func (b *CommandBuffer) CullFace(mode uint32)   { b.putOp(OpCullFace); b.putU32(mode) }
func (b *CommandBuffer) FrontFace(mode uint32)  { b.putOp(OpFrontFace); b.putU32(mode) }

func (b *CommandBuffer) BlendFunc(sfactor, dfactor uint32) {
	b.putOp(OpBlendFunc)
	b.putU32(sfactor)
	b.putU32(dfactor)
}

func (b *CommandBuffer) BlendFuncSeparate(srcRGB, dstRGB, srcAlpha, dstAlpha uint32) {
	b.putOp(OpBlendFuncSeparate)
	b.putU32(srcRGB)
	b.putU32(dstRGB)
	b.putU32(srcAlpha)
	b.putU32(dstAlpha)
}

func (b *CommandBuffer) ColorMask(r, g, bl, a bool) {
	b.putOp(OpColorMask)
	b.putBool(r)
	b.putBool(g)
	b.putBool(bl)
	b.putBool(a)
}

func (b *CommandBuffer) PixelStorei(pname uint32, param int32) {
	b.putOp(OpPixelStorei)
	b.putU32(pname)
	b.putI32(param)
}

// Buffer and vertex array commands.

func (b *CommandBuffer) BindBuffer(target uint32, id BufferID) {
	b.putOp(OpBindBuffer)
	b.putU32(target)
	b.putU32(uint32(id))
}

func (b *CommandBuffer) BindBufferBase(target, index uint32, id BufferID) {
	b.putOp(OpBindBufferBase)
	b.putU32(target)
	b.putU32(index)
	b.putU32(uint32(id))
}

func (b *CommandBuffer) BufferDataAlloc(target, byteLen, usage uint32) {
	b.putOp(OpBufferDataAlloc)
	b.putU32(target)
	b.putU32(byteLen)
	b.putU32(usage)
}

func (b *CommandBuffer) BufferDataBytes(target uint32, data []byte, usage uint32) {
	b.putOp(OpBufferDataBytes)
	b.putU32(target)
	b.putU32(usage)
	b.putBytes(data)
}

func (b *CommandBuffer) BufferDataFloats(target uint32, data []float32, usage uint32) {
	var raw []byte
	if len(data) > 0 {
		raw = unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(data))), len(data)*4)
	}
	b.BufferDataBytes(target, raw, usage)
}

func (b *CommandBuffer) BufferDataU16(target uint32, data []uint16, usage uint32) {
	var raw []byte
	if len(data) > 0 {
		raw = unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(data))), len(data)*2)
	}
	b.BufferDataBytes(target, raw, usage)
}

func (b *CommandBuffer) BufferDataU32(target uint32, data []uint32, usage uint32) {
	var raw []byte
	if len(data) > 0 {
		raw = unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(data))), len(data)*4)
	}
	b.BufferDataBytes(target, raw, usage)
}

func (b *CommandBuffer) BufferSubDataBytes(target, dstByteOffset uint32, data []byte) {
	b.putOp(OpBufferSubDataBytes)
	b.putU32(target)
	b.putU32(dstByteOffset)
	b.putBytes(data)
}

func (b *CommandBuffer) BufferSubDataFloats(target, dstByteOffset uint32, data []float32) {
	var raw []byte
	if len(data) > 0 {
		raw = unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(data))), len(data)*4)
	}
	b.BufferSubDataBytes(target, dstByteOffset, raw)
}

func (b *CommandBuffer) BufferSubDataU16(target, dstByteOffset uint32, data []uint16) {
	var raw []byte
	if len(data) > 0 {
		raw = unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(data))), len(data)*2)
	}
	b.BufferSubDataBytes(target, dstByteOffset, raw)
}

func (b *CommandBuffer) BufferSubDataU32(target, dstByteOffset uint32, data []uint32) {
	var raw []byte
	if len(data) > 0 {
		raw = unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(data))), len(data)*4)
	}
	b.BufferSubDataBytes(target, dstByteOffset, raw)
}

func (b *CommandBuffer) BindVertexArray(id VertexArrayID) {
	b.putOp(OpBindVertexArray)
	b.putU32(uint32(id))
}

func (b *CommandBuffer) EnableVertexAttribArray(index uint32) {
	b.putOp(OpEnableVertexAttribArray)
	b.putU32(index)
}

func (b *CommandBuffer) DisableVertexAttribArray(index uint32) {
	b.putOp(OpDisableVertexAttribArray)
	b.putU32(index)
}

func (b *CommandBuffer) VertexAttribPointer(index uint32, size int32, typ uint32, normalized bool, stride, offset int32) {
	b.putOp(OpVertexAttribPointer)
	b.putU32(index)
	b.putI32(size)
	b.putU32(typ)
	b.putBool(normalized)
	b.putI32(stride)
	b.putI32(offset)
}

func (b *CommandBuffer) VertexAttribIPointer(index uint32, size int32, typ uint32, stride, offset int32) {
	b.putOp(OpVertexAttribIPointer)
	b.putU32(index)
	b.putI32(size)
	b.putU32(typ)
	b.putI32(stride)
	b.putI32(offset)
}

func (b *CommandBuffer) VertexAttribDivisor(index, divisor uint32) {
	b.putOp(OpVertexAttribDivisor)
	b.putU32(index)
	b.putU32(divisor)
}

// Program and uniform commands.

func (b *CommandBuffer) UseProgram(id ProgramID) {
	b.putOp(OpUseProgram)
	b.putU32(uint32(id))
}

func (b *CommandBuffer) Uniform1i(loc UniformID, x int32) {
	b.putOp(OpUniform1i)
	b.putU32(uint32(loc))
	b.putI32(x)
}

func (b *CommandBuffer) Uniform1f(loc UniformID, x float32) {
	b.putOp(OpUniform1f)
	b.putU32(uint32(loc))
	b.putF32(x)
}

func (b *CommandBuffer) Uniform2f(loc UniformID, x, y float32) {
	b.putOp(OpUniform2f)
	b.putU32(uint32(loc))
	b.putF32(x)
	b.putF32(y)
}

func (b *CommandBuffer) Uniform3f(loc UniformID, x, y, z float32) {
	b.putOp(OpUniform3f)
	b.putU32(uint32(loc))
	b.putF32(x)
	b.putF32(y)
	b.putF32(z)
}

func (b *CommandBuffer) Uniform4f(loc UniformID, x, y, z, w float32) {
	b.putOp(OpUniform4f)
	b.putU32(uint32(loc))
	b.putF32(x)
	b.putF32(y)
	b.putF32(z)
	b.putF32(w)
}

func (b *CommandBuffer) UniformMatrix3fv(loc UniformID, transpose bool, m [9]float32) {
	b.putOp(OpUniformMatrix3fv)
	b.putU32(uint32(loc))
	b.putBool(transpose)
	for _, v := range m {
		b.putF32(v)
	}
}

func (b *CommandBuffer) UniformMatrix4fv(loc UniformID, transpose bool, m [16]float32) {
	b.putOp(OpUniformMatrix4fv)
	b.putU32(uint32(loc))
	b.putBool(transpose)
	for _, v := range m {
		b.putF32(v)
	}
}

func (b *CommandBuffer) UniformBlockBinding(prog ProgramID, blockIndex, binding uint32) {
	b.putOp(OpUniformBlockBinding)
	b.putU32(uint32(prog))
	b.putU32(blockIndex)
	b.putU32(binding)
}

// Texture and framebuffer commands.

func (b *CommandBuffer) ActiveTexture(unit uint32) {
	b.putOp(OpActiveTexture)
	b.putU32(unit)
}

func (b *CommandBuffer) BindTexture(target uint32, id TextureID) {
	b.putOp(OpBindTexture)
	b.putU32(target)
	b.putU32(uint32(id))
}

func (b *CommandBuffer) TexParameteri(target, pname uint32, param int32) {
	b.putOp(OpTexParameteri)
	b.putU32(target)
	b.putU32(pname)
	b.putI32(param)
}

func (b *CommandBuffer) TexImage2DBytes(target uint32, level, internalFormat, width, height, border int32, format, typ uint32, data []byte) {
	b.putOp(OpTexImage2DBytes)
	b.putU32(target)
	b.putI32(level)
	b.putI32(internalFormat)
	b.putI32(width)
	b.putI32(height)
	b.putI32(border)
	b.putU32(format)
	b.putU32(typ)
	b.putBytes(data)
}

func (b *CommandBuffer) TexSubImage2DBytes(target uint32, level, xoffset, yoffset, width, height int32, format, typ uint32, data []byte) {
	b.putOp(OpTexSubImage2DBytes)
	b.putU32(target)
	b.putI32(level)
	b.putI32(xoffset)
	b.putI32(yoffset)
	b.putI32(width)
	b.putI32(height)
	b.putU32(format)
	b.putU32(typ)
	b.putBytes(data)
}

func (b *CommandBuffer) TexImage2DSource(target uint32, level, internalFormat int32, format, typ uint32, src CanvasSourceID) {
	b.putOp(OpTexImage2DSource)
	b.putU32(target)
	b.putI32(level)
	b.putI32(internalFormat)
	b.putU32(format)
	b.putU32(typ)
	b.putU32(uint32(src))
}

func (b *CommandBuffer) TexSubImage2DSource(target uint32, level, xoffset, yoffset int32, format, typ uint32, src CanvasSourceID) {
	b.putOp(OpTexSubImage2DSource)
	b.putU32(target)
	b.putI32(level)
	b.putI32(xoffset)
	b.putI32(yoffset)
	b.putU32(format)
	b.putU32(typ)
	b.putU32(uint32(src))
}

func (b *CommandBuffer) GenerateMipmap(target uint32) {
	b.putOp(OpGenerateMipmap)
	b.putU32(target)
}

func (b *CommandBuffer) BindFramebuffer(target uint32, id FramebufferID) {
	b.putOp(OpBindFramebuffer)
	b.putU32(target)
	b.putU32(uint32(id))
}

func (b *CommandBuffer) FramebufferTexture2D(target, attachment, textarget uint32, tex TextureID, level int32) {
	b.putOp(OpFramebufferTexture2D)
	b.putU32(target)
	b.putU32(attachment)
	b.putU32(textarget)
	b.putU32(uint32(tex))
	b.putI32(level)
}

func (b *CommandBuffer) BindRenderbuffer(target uint32, id RenderbufferID) {
	b.putOp(OpBindRenderbuffer)
	b.putU32(target)
	b.putU32(uint32(id))
}

func (b *CommandBuffer) RenderbufferStorage(target, internalFormat uint32, width, height int32) {
	b.putOp(OpRenderbufferStorage)
	b.putU32(target)
	b.putU32(internalFormat)
	b.putI32(width)
	b.putI32(height)
}

func (b *CommandBuffer) FramebufferRenderbuffer(target, attachment, rbTarget uint32, rb RenderbufferID) {
	b.putOp(OpFramebufferRenderbuffer)
	b.putU32(target)
	b.putU32(attachment)
	b.putU32(rbTarget)
	b.putU32(uint32(rb))
}

// Draw commands.

func (b *CommandBuffer) DrawArrays(mode uint32, first, count int32) {
	b.putOp(OpDrawArrays)
	b.putU32(mode)
	b.putI32(first)
	b.putI32(count)
}

func (b *CommandBuffer) DrawElements(mode uint32, count int32, typ uint32, offset int32) {
	b.putOp(OpDrawElements)
	b.putU32(mode)
	b.putI32(count)
	b.putU32(typ)
	b.putI32(offset)
}

func (b *CommandBuffer) DrawArraysInstanced(mode uint32, first, count, instanceCount int32) {
	b.putOp(OpDrawArraysInstanced)
	b.putU32(mode)
	b.putI32(first)
	b.putI32(count)
	b.putI32(instanceCount)
}

func (b *CommandBuffer) DrawElementsInstanced(mode uint32, count int32, typ uint32, offset, instanceCount int32) {
	b.putOp(OpDrawElementsInstanced)
	b.putU32(mode)
	b.putI32(count)
	b.putU32(typ)
	b.putI32(offset)
	b.putI32(instanceCount)
}
