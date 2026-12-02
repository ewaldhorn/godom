// Package webgl provides a zero dependency batched WebGL2 command buffer for Go/WASM.
package webgl

// Strongly typed WebGL2 resource identifiers. Zero represents null or unbound.
type (
	BufferID       uint32
	VertexArrayID  uint32
	ProgramID      uint32
	TextureID      uint32
	FramebufferID  uint32
	RenderbufferID uint32
	UniformID      uint32
	CanvasSourceID uint32
)
