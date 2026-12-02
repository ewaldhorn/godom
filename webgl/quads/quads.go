// Package quads provides an instanced signed distance field quad renderer on top of webgl.
package quads

import (
	"unsafe"

	"github.com/ewaldhorn/godom/colour"
	"github.com/ewaldhorn/godom/webgl"
)

// DefaultMaxQuads is the initial GPU instance buffer capacity in quads.
const DefaultMaxQuads = 4096

// Quad rendering modes stored in QuadInstance.Mode.
const (
	ModeSolid    float32 = 0
	ModeTextMask float32 = 1
	ModeTexture  float32 = 2
	ModeShadow   float32 = 3
	ModeLine     float32 = 4
)

// QuadInstance is a tightly packed 96 byte per instance vertex payload (24 float32 values).
type QuadInstance struct {
	X, Y, W, H          float32
	BgR, BgG, BgB, BgA  float32
	BorderR, BorderG    float32
	BorderB, BorderA    float32
	BorderWidth         float32
	CornerRadius        float32
	ShadowBlur          float32
	Mode                float32
	U0, V0, U1, V1      float32
	ClipX, ClipY, ClipW float32
	ClipH               float32
}

// Rect represents a 2D pixel bounding rectangle used for clipping.
type Rect struct {
	X, Y, W, H float32
}

// Box describes a rounded UI rectangle with optional border and outer shadow.
type Box struct {
	X, Y, W, H   float32
	Bg           [4]float32
	Border       [4]float32
	BorderWidth  float32
	CornerRadius float32
	ShadowBlur   float32
}

// ColorFromColour converts a godom colour.Colour into normalized RGBA floats in [0, 1].
func ColorFromColour(c colour.Colour) [4]float32 {
	const inv = float32(1.0 / 255.0)
	return [4]float32{
		float32(c.R) * inv,
		float32(c.G) * inv,
		float32(c.B) * inv,
		float32(c.A) * inv,
	}
}

const quadVertSrc = `#version 300 es
layout(location = 0) in vec2 aUnitPos;
layout(location = 1) in vec4 aBounds;
layout(location = 2) in vec4 aBgColor;
layout(location = 3) in vec4 aBorderColor;
layout(location = 4) in vec4 aStyle;
layout(location = 5) in vec4 aUV;
layout(location = 6) in vec4 aClip;

uniform vec2 uResolution;

flat out vec4 vBounds;
flat out vec4 vBgColor;
flat out vec4 vBorderColor;
flat out vec4 vStyle;
out vec2 vUV;
flat out vec4 vEnds;
flat out vec4 vClip;
out vec2 vPixelPos;

void main() {
	float mode = aStyle.w;
	float pad = (mode < 0.5 || (mode >= 2.5 && mode < 3.5)) ? max(1.0, aStyle.z * 2.0) : 0.0;
	vec2 localPos = aUnitPos * (aBounds.zw + vec2(pad * 2.0));
	vec2 center = aBounds.xy + aBounds.zw * 0.5;
	vPixelPos = center + localPos;

	vec2 ndc = (vPixelPos / uResolution) * 2.0 - 1.0;
	ndc.y = -ndc.y;
	gl_Position = vec4(ndc, 0.0, 1.0);

	vBounds = aBounds;
	vBgColor = aBgColor;
	vBorderColor = aBorderColor;
	vStyle = aStyle;
	vUV = mix(aUV.xy, aUV.zw, aUnitPos + vec2(0.5));
	vEnds = aUV;
	vClip = aClip;
}
`

const quadFragSrc = `#version 300 es
precision highp float;

uniform sampler2D uAtlas;

flat in vec4 vBounds;
flat in vec4 vBgColor;
flat in vec4 vBorderColor;
flat in vec4 vStyle;
in vec2 vUV;
flat in vec4 vEnds;
flat in vec4 vClip;
in vec2 vPixelPos;

out vec4 fragColor;

float roundedBoxSDF(vec2 p, vec2 halfSize, float radius) {
	float r = clamp(radius, 0.0, min(halfSize.x, halfSize.y));
	vec2 q = abs(p) - (halfSize - vec2(r));
	return length(max(q, 0.0)) + min(max(q.x, q.y), 0.0) - r;
}

void main() {
	if (vPixelPos.x < vClip.x || vPixelPos.y < vClip.y ||
		vPixelPos.x >= vClip.x + vClip.z || vPixelPos.y >= vClip.y + vClip.w) {
		discard;
	}

	float mode = vStyle.w;
	if (mode > 0.5 && mode < 1.5) {
		float mask = texture(uAtlas, vUV).a;
		float a = vBgColor.a * mask;
		if (a <= 0.001) discard;
		fragColor = vec4(vBgColor.rgb, a);
		return;
	}

	if (mode >= 1.5 && mode < 2.5) {
		vec4 tex = texture(uAtlas, vUV) * vBgColor;
		if (tex.a <= 0.001) discard;
		fragColor = tex;
		return;
	}

	if (mode >= 3.5) {
		vec2 pa = vPixelPos - vEnds.xy;
		vec2 ba = vEnds.zw - vEnds.xy;
		float denom = dot(ba, ba);
		float h = denom > 0.0001 ? clamp(dot(pa, ba) / denom, 0.0, 1.0) : 0.0;
		float d = length(pa - ba * h) - max(vStyle.x * 0.5, 0.5);
		float a = (1.0 - smoothstep(-0.6, 0.6, d)) * vBgColor.a;
		if (a <= 0.001) discard;
		fragColor = vec4(vBgColor.rgb, a);
		return;
	}

	vec2 halfSize = vBounds.zw * 0.5;
	vec2 localPos = vPixelPos - (vBounds.xy + halfSize);
	float dist = roundedBoxSDF(localPos, halfSize, vStyle.y);

	if (mode >= 2.5) {
		float blur = max(vStyle.z, 1.0);
		float a = (1.0 - smoothstep(-blur, blur, dist)) * vBgColor.a;
		if (a <= 0.001) discard;
		fragColor = vec4(vBgColor.rgb, a);
		return;
	}

	float bodyAlpha = 1.0 - smoothstep(-0.5, 0.5, dist);
	vec4 fillCol = vBgColor;
	if (vStyle.x > 0.0 && vBorderColor.a > 0.0) {
		float innerDist = dist + vStyle.x;
		float borderMix = smoothstep(-0.5, 0.5, innerDist);
		float ba = vBorderColor.a * borderMix;
		float compA = ba + vBgColor.a * (1.0 - ba);
		vec3 compRGB = compA > 0.0001
			? (vBorderColor.rgb * ba + vBgColor.rgb * vBgColor.a * (1.0 - ba)) / compA
			: vec3(0.0);
		fillCol = vec4(compRGB, compA);
	}

	vec4 outCol = vec4(fillCol.rgb, fillCol.a * bodyAlpha);
	if (vStyle.z > 0.0) {
		float baseAlpha = max(vBgColor.a, vBorderColor.a);
		float shadowAlpha = (1.0 - smoothstep(0.0, vStyle.z * 1.5, dist)) * 0.45 * baseAlpha;
		float outA = outCol.a + shadowAlpha * (1.0 - outCol.a);
		vec3 outRGB = outA > 0.0001 ? (outCol.rgb * outCol.a) / outA : vec3(0.0);
		outCol = vec4(outRGB, outA);
	}

	if (outCol.a <= 0.001) discard;
	fragColor = outCol;
}
`

// Renderer batches solid SDF boxes, shadows, and textured atlas quads into one instanced draw call.
type Renderer struct {
	prog        webgl.ProgramID
	vao         webgl.VertexArrayID
	quadVBO     webgl.BufferID
	quadEBO     webgl.BufferID
	instVBO     webgl.BufferID
	fallbackTex webgl.TextureID
	uRes        webgl.UniformID
	uAtlas      webgl.UniformID

	gpuCap    int
	instances []QuadInstance
	clipStack []Rect
	width     float32
	height    float32
}

// NewRenderer compiles the instanced quad shader and records GPU buffer, VAO, and fallback
// texture setup into cmd. The caller should call cmd.Flush(ctx) before drawing frames.
func NewRenderer(ctx *webgl.Context, cmd *webgl.CommandBuffer, maxQuads ...int) (*Renderer, error) {
	prog, err := ctx.CompileProgram(quadVertSrc, quadFragSrc)
	if err != nil {
		return nil, err
	}

	capacity := DefaultMaxQuads
	if len(maxQuads) > 0 && maxQuads[0] > 0 {
		capacity = maxQuads[0]
	}

	r := &Renderer{
		prog:        prog,
		vao:         ctx.AllocVertexArray(),
		quadVBO:     ctx.AllocBuffer(),
		quadEBO:     ctx.AllocBuffer(),
		instVBO:     ctx.AllocBuffer(),
		fallbackTex: ctx.AllocTexture(),
		uRes:        ctx.AllocUniform(),
		uAtlas:      ctx.AllocUniform(),
		gpuCap:      capacity,
		instances:   make([]QuadInstance, 0, capacity),
		clipStack:   make([]Rect, 0, 8),
	}

	unitVerts := []float32{
		-0.5, -0.5,
		0.5, -0.5,
		0.5, 0.5,
		-0.5, 0.5,
	}
	// CCW winding in NDC after vertex shader Y flip.
	indices := []uint16{0, 3, 2, 0, 2, 1}

	cmd.CreateVertexArray(r.vao)
	cmd.BindVertexArray(r.vao)

	cmd.CreateBuffer(r.quadVBO)
	cmd.BindBuffer(webgl.ARRAY_BUFFER, r.quadVBO)
	cmd.BufferDataFloats(webgl.ARRAY_BUFFER, unitVerts, webgl.STATIC_DRAW)
	cmd.EnableVertexAttribArray(0)
	cmd.VertexAttribPointer(0, 2, webgl.FLOAT, false, 8, 0)

	cmd.CreateBuffer(r.quadEBO)
	cmd.BindBuffer(webgl.ELEMENT_ARRAY_BUFFER, r.quadEBO)
	cmd.BufferDataU16(webgl.ELEMENT_ARRAY_BUFFER, indices, webgl.STATIC_DRAW)

	const stride = 96
	cmd.CreateBuffer(r.instVBO)
	cmd.BindBuffer(webgl.ARRAY_BUFFER, r.instVBO)
	cmd.BufferDataAlloc(webgl.ARRAY_BUFFER, uint32(r.gpuCap*stride), webgl.DYNAMIC_DRAW)

	for attr := range uint32(6) {
		loc := attr + 1
		cmd.EnableVertexAttribArray(loc)
		cmd.VertexAttribPointer(loc, 4, webgl.FLOAT, false, stride, int32(attr*16))
		cmd.VertexAttribDivisor(loc, 1)
	}
	cmd.BindVertexArray(0)

	cmd.CreateTexture(r.fallbackTex)
	cmd.BindTexture(webgl.TEXTURE_2D, r.fallbackTex)
	cmd.TexParameteri(webgl.TEXTURE_2D, webgl.TEXTURE_MIN_FILTER, int32(webgl.NEAREST))
	cmd.TexParameteri(webgl.TEXTURE_2D, webgl.TEXTURE_MAG_FILTER, int32(webgl.NEAREST))
	cmd.TexImage2DBytes(webgl.TEXTURE_2D, 0, int32(webgl.RGBA8), 1, 1, 0, webgl.RGBA, webgl.UNSIGNED_BYTE, []byte{255, 255, 255, 255})

	cmd.CacheUniformLocation(r.uRes, r.prog, "uResolution")
	cmd.CacheUniformLocation(r.uAtlas, r.prog, "uAtlas")
	cmd.Enable(webgl.BLEND)
	cmd.BlendFuncSeparate(webgl.SRC_ALPHA, webgl.ONE_MINUS_SRC_ALPHA, webgl.ONE, webgl.ONE_MINUS_SRC_ALPHA)

	return r, nil
}

// Begin starts a new frame for the given pixel dimensions and rewinds the instance arena.
func (r *Renderer) Begin(width, height float32) {
	r.width = width
	r.height = height
	r.instances = r.instances[:0]
	r.clipStack = r.clipStack[:0]
}

// PushClip pushes a pixel scissor rectangle intersected with the active clip rectangle.
func (r *Renderer) PushClip(x, y, w, h float32) {
	cur, ok := r.currentClip()
	if !ok {
		r.clipStack = append(r.clipStack, Rect{})
		return
	}
	nx0 := max(cur.X, x)
	ny0 := max(cur.Y, y)
	nx1 := min(cur.X+cur.W, x+w)
	ny1 := min(cur.Y+cur.H, y+h)
	if nx1 <= nx0 || ny1 <= ny0 {
		r.clipStack = append(r.clipStack, Rect{})
		return
	}
	r.clipStack = append(r.clipStack, Rect{X: nx0, Y: ny0, W: nx1 - nx0, H: ny1 - ny0})
}

// PopClip restores the previous clip rectangle from the clip stack.
func (r *Renderer) PopClip() {
	if len(r.clipStack) > 0 {
		r.clipStack = r.clipStack[:len(r.clipStack)-1]
	}
}

func (r *Renderer) currentClip() (Rect, bool) {
	if len(r.clipStack) == 0 {
		if r.width <= 0 || r.height <= 0 {
			return Rect{}, false
		}
		return Rect{X: 0, Y: 0, W: r.width, H: r.height}, true
	}
	top := r.clipStack[len(r.clipStack)-1]
	if top.W <= 0 || top.H <= 0 {
		return Rect{}, false
	}
	return top, true
}

func intersectsPad(clip Rect, x, y, w, h, pad float32) bool {
	return x+w+pad > clip.X && x-pad < clip.X+clip.W && y+h+pad > clip.Y && y-pad < clip.Y+clip.H
}

// AddBox appends a rounded solid box with optional border and outer halo.
func (r *Renderer) AddBox(b Box) {
	if b.W <= 0 || b.H <= 0 {
		return
	}
	clip, ok := r.currentClip()
	if !ok {
		return
	}
	pad := max(float32(1.0), b.ShadowBlur*2.0)
	if !intersectsPad(clip, b.X, b.Y, b.W, b.H, pad) {
		return
	}
	r.instances = append(r.instances, QuadInstance{
		X: b.X, Y: b.Y, W: b.W, H: b.H,
		BgR: b.Bg[0], BgG: b.Bg[1], BgB: b.Bg[2], BgA: b.Bg[3],
		BorderR: b.Border[0], BorderG: b.Border[1], BorderB: b.Border[2], BorderA: b.Border[3],
		BorderWidth: b.BorderWidth, CornerRadius: b.CornerRadius, ShadowBlur: b.ShadowBlur, Mode: ModeSolid,
		ClipX: clip.X, ClipY: clip.Y, ClipW: clip.W, ClipH: clip.H,
	})
}

// AddShadow appends a smooth blurred rounded drop shadow quad.
func (r *Renderer) AddShadow(x, y, w, h, radius, blur float32, col [4]float32) {
	if w <= 0 || h <= 0 {
		return
	}
	clip, ok := r.currentClip()
	if !ok {
		return
	}
	pad := max(float32(1.0), blur*2.0)
	if !intersectsPad(clip, x, y, w, h, pad) {
		return
	}
	r.instances = append(r.instances, QuadInstance{
		X: x, Y: y, W: w, H: h,
		BgR: col[0], BgG: col[1], BgB: col[2], BgA: col[3],
		CornerRadius: radius, ShadowBlur: blur, Mode: ModeShadow,
		ClipX: clip.X, ClipY: clip.Y, ClipW: clip.W, ClipH: clip.H,
	})
}

// AddTextMask appends a quad that samples the alpha channel of the bound atlas texture and tints
// it with col.
func (r *Renderer) AddTextMask(x, y, w, h, u0, v0, u1, v1 float32, col [4]float32) {
	if w <= 0 || h <= 0 {
		return
	}
	clip, ok := r.currentClip()
	if !ok || !intersectsPad(clip, x, y, w, h, 0) {
		return
	}
	r.instances = append(r.instances, QuadInstance{
		X: x, Y: y, W: w, H: h,
		BgR: col[0], BgG: col[1], BgB: col[2], BgA: col[3],
		Mode: ModeTextMask,
		U0:   u0, V0: v0, U1: u1, V1: v1,
		ClipX: clip.X, ClipY: clip.Y, ClipW: clip.W, ClipH: clip.H,
	})
}

// AddTextured appends a quad that samples full RGBA from the bound texture tinted by tint.
func (r *Renderer) AddTextured(x, y, w, h, u0, v0, u1, v1 float32, tint [4]float32) {
	if w <= 0 || h <= 0 {
		return
	}
	clip, ok := r.currentClip()
	if !ok || !intersectsPad(clip, x, y, w, h, 0) {
		return
	}
	r.instances = append(r.instances, QuadInstance{
		X: x, Y: y, W: w, H: h,
		BgR: tint[0], BgG: tint[1], BgB: tint[2], BgA: tint[3],
		Mode: ModeTexture,
		U0:   u0, V0: v0, U1: u1, V1: v1,
		ClipX: clip.X, ClipY: clip.Y, ClipW: clip.W, ClipH: clip.H,
	})
}

// AddLine appends an anti aliased rounded cap line segment from (x1, y1) to (x2, y2).
func (r *Renderer) AddLine(x1, y1, x2, y2, thickness float32, col [4]float32) {
	if col[3] <= 0 {
		return
	}
	clip, ok := r.currentClip()
	if !ok {
		return
	}
	half := max(thickness*0.5, 0.5) + 1.0
	minX := min(x1, x2) - half
	minY := min(y1, y2) - half
	maxX := max(x1, x2) + half
	maxY := max(y1, y2) + half
	w := maxX - minX
	h := maxY - minY
	if w <= 0 || h <= 0 || !intersectsPad(clip, minX, minY, w, h, 0) {
		return
	}
	r.instances = append(r.instances, QuadInstance{
		X: minX, Y: minY, W: w, H: h,
		BgR: col[0], BgG: col[1], BgB: col[2], BgA: col[3],
		BorderWidth: thickness,
		Mode:        ModeLine,
		U0:          x1, V0: y1, U1: x2, V1: y2,
		ClipX: clip.X, ClipY: clip.Y, ClipW: clip.W, ClipH: clip.H,
	})
}

// AddCircle appends an anti aliased filled circle centered at (cx, cy).
func (r *Renderer) AddCircle(cx, cy, radius float32, col [4]float32) {
	if radius <= 0 {
		return
	}
	r.AddLine(cx, cy, cx, cy, radius*2, col)
}

// AddInstance appends a raw QuadInstance, automatically populating the active clip rectangle if
// q.ClipW or q.ClipH is nonpositive.
func (r *Renderer) AddInstance(q QuadInstance) {
	if q.W <= 0 || q.H <= 0 {
		return
	}
	if q.ClipW <= 0 || q.ClipH <= 0 {
		clip, ok := r.currentClip()
		if !ok {
			return
		}
		q.ClipX, q.ClipY, q.ClipW, q.ClipH = clip.X, clip.Y, clip.W, clip.H
	}
	r.instances = append(r.instances, q)
}

// Count returns the number of queued quad instances in the current frame.
func (r *Renderer) Count() int {
	return len(r.instances)
}

// Flush records GPU upload and instanced draw commands for all queued quads into cmd.
func (r *Renderer) Flush(cmd *webgl.CommandBuffer, atlasTex webgl.TextureID) {
	if len(r.instances) == 0 || cmd == nil || cmd.Overflowed() {
		return
	}

	const stride = 96
	nextCap := r.gpuCap
	if len(r.instances) > nextCap {
		if nextCap <= 0 {
			nextCap = DefaultMaxQuads
		}
		for nextCap < len(r.instances) {
			nextCap *= 2
		}
	}

	cmd.BindVertexArray(r.vao)
	cmd.BindBuffer(webgl.ARRAY_BUFFER, r.instVBO)
	if nextCap > r.gpuCap {
		cmd.BufferDataAlloc(webgl.ARRAY_BUFFER, uint32(nextCap*stride), webgl.DYNAMIC_DRAW)
	}

	tex := atlasTex
	if tex == 0 {
		tex = r.fallbackTex
	}

	floatSlice := unsafe.Slice((*float32)(unsafe.Pointer(unsafe.SliceData(r.instances))), len(r.instances)*24)

	cmd.Disable(webgl.DEPTH_TEST)
	cmd.Disable(webgl.CULL_FACE)
	cmd.Enable(webgl.BLEND)
	cmd.BlendFuncSeparate(webgl.SRC_ALPHA, webgl.ONE_MINUS_SRC_ALPHA, webgl.ONE, webgl.ONE_MINUS_SRC_ALPHA)
	cmd.UseProgram(r.prog)
	cmd.Uniform2f(r.uRes, r.width, r.height)
	cmd.ActiveTexture(webgl.TEXTURE0)
	cmd.BindTexture(webgl.TEXTURE_2D, tex)
	cmd.Uniform1i(r.uAtlas, 0)
	cmd.BufferSubDataFloats(webgl.ARRAY_BUFFER, 0, floatSlice)
	cmd.DrawElementsInstanced(webgl.TRIANGLES, 6, webgl.UNSIGNED_SHORT, 0, int32(len(r.instances)))

	if !cmd.Overflowed() && nextCap > r.gpuCap {
		r.gpuCap = nextCap
	}
}

// Destroy releases the shader program, GPU buffers, VAO, and fallback texture owned by Renderer.
func (r *Renderer) Destroy(cmd *webgl.CommandBuffer) {
	if r == nil || cmd == nil {
		return
	}
	if r.instVBO != 0 {
		cmd.DeleteBuffer(r.instVBO)
		r.instVBO = 0
	}
	if r.quadEBO != 0 {
		cmd.DeleteBuffer(r.quadEBO)
		r.quadEBO = 0
	}
	if r.quadVBO != 0 {
		cmd.DeleteBuffer(r.quadVBO)
		r.quadVBO = 0
	}
	if r.vao != 0 {
		cmd.DeleteVertexArray(r.vao)
		r.vao = 0
	}
	if r.fallbackTex != 0 {
		cmd.DeleteTexture(r.fallbackTex)
		r.fallbackTex = 0
	}
	if r.prog != 0 {
		cmd.DeleteProgram(r.prog)
		r.prog = 0
	}
}
