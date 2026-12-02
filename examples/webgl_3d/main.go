package main

import (
	"fmt"
	"math"
	"syscall/js"

	"github.com/ewaldhorn/godom/dom"
	"github.com/ewaldhorn/godom/webgl"
	"github.com/ewaldhorn/godom/webgl/glmath"
)

const (
	gridDim       = 3
	cubeCount     = gridDim * gridDim * gridDim
	floatsPerInst = 20
)

const vertSrc = `#version 300 es
layout(location = 0) in vec3 aPos;
layout(location = 1) in vec3 aNormal;
layout(location = 2) in vec2 aUV;
layout(location = 3) in vec4 aModel0;
layout(location = 4) in vec4 aModel1;
layout(location = 5) in vec4 aModel2;
layout(location = 6) in vec4 aModel3;
layout(location = 7) in vec4 aColor;

uniform mat4 uViewProj;

out vec3 vNormal;
out vec2 vUV;
out vec4 vColor;

void main() {
	mat4 model = mat4(aModel0, aModel1, aModel2, aModel3);
	vec4 worldPos = model * vec4(aPos, 1.0);
	gl_Position = uViewProj * worldPos;
	vNormal = mat3(model) * aNormal;
	vUV = aUV;
	vColor = aColor;
}
`

const fragSrc = `#version 300 es
precision highp float;

in vec3 vNormal;
in vec2 vUV;
in vec4 vColor;

uniform sampler2D uTex;
uniform vec3 uLightDir;

out vec4 fragColor;

void main() {
	vec3 n = normalize(vNormal);
	float diff = max(dot(n, normalize(uLightDir)), 0.0);
	vec4 texel = texture(uTex, vUV);
	vec3 lit = texel.rgb * vColor.rgb * (0.28 + 0.72 * diff);
	fragColor = vec4(lit, texel.a * vColor.a);
}
`

const checkerSVGDataURL = `data:image/svg+xml;utf8,` +
	`<svg xmlns="http://www.w3.org/2000/svg" width="128" height="128" viewBox="0 0 128 128">` +
	`<rect width="128" height="128" fill="%23f1f5f9"/>` +
	`<rect width="64" height="64" fill="%233b82f6"/>` +
	`<rect x="64" y="64" width="64" height="64" fill="%233b82f6"/>` +
	`<rect x="8" y="8" width="48" height="48" fill="none" stroke="%23bfdbfe" stroke-width="4"/>` +
	`<rect x="72" y="72" width="48" height="48" fill="none" stroke="%23bfdbfe" stroke-width="4"/>` +
	`</svg>`

var instanceData [cubeCount * floatsPerInst]float32

func cubeGeometry() ([]float32, []uint16) {
	// Per vertex: pos(3), normal(3), uv(2) with outward CCW winding.
	verts := []float32{
		// Front (+Z)
		-0.5, -0.5, 0.5, 0, 0, 1, 0, 0,
		0.5, -0.5, 0.5, 0, 0, 1, 1, 0,
		0.5, 0.5, 0.5, 0, 0, 1, 1, 1,
		-0.5, 0.5, 0.5, 0, 0, 1, 0, 1,
		// Back (-Z)
		0.5, -0.5, -0.5, 0, 0, -1, 0, 0,
		-0.5, -0.5, -0.5, 0, 0, -1, 1, 0,
		-0.5, 0.5, -0.5, 0, 0, -1, 1, 1,
		0.5, 0.5, -0.5, 0, 0, -1, 0, 1,
		// Right (+X)
		0.5, -0.5, 0.5, 1, 0, 0, 0, 0,
		0.5, -0.5, -0.5, 1, 0, 0, 1, 0,
		0.5, 0.5, -0.5, 1, 0, 0, 1, 1,
		0.5, 0.5, 0.5, 1, 0, 0, 0, 1,
		// Left (-X)
		-0.5, -0.5, -0.5, -1, 0, 0, 0, 0,
		-0.5, -0.5, 0.5, -1, 0, 0, 1, 0,
		-0.5, 0.5, 0.5, -1, 0, 0, 1, 1,
		-0.5, 0.5, -0.5, -1, 0, 0, 0, 1,
		// Top (+Y)
		-0.5, 0.5, 0.5, 0, 1, 0, 0, 0,
		0.5, 0.5, 0.5, 0, 1, 0, 1, 0,
		0.5, 0.5, -0.5, 0, 1, 0, 1, 1,
		-0.5, 0.5, -0.5, 0, 1, 0, 0, 1,
		// Bottom (-Y)
		-0.5, -0.5, -0.5, 0, -1, 0, 0, 0,
		0.5, -0.5, -0.5, 0, -1, 0, 1, 0,
		0.5, -0.5, 0.5, 0, -1, 0, 1, 1,
		-0.5, -0.5, 0.5, 0, -1, 0, 0, 1,
	}

	indices := make([]uint16, 0, 36)
	for face := 0; face < 6; face++ {
		base := uint16(face * 4)
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}
	return verts, indices
}

func nowMillis() float64 {
	return js.Global().Get("performance").Call("now").Float()
}

func main() {
	dom.Init()

	parent := dom.GetElementByID("app")
	canvas := dom.CreateElement("canvas")
	dom.AddElementTo(parent, canvas)
	hud := dom.GetElementByID("hud")

	w, h, _ := dom.CanvasResizeToDisplaySize(canvas)
	if w <= 0 || h <= 0 {
		w, h = 800, 600
		canvas.Set("width", w)
		canvas.Set("height", h)
	}

	opts := dom.DefaultWebGLContextOptions()
	opts.Depth = true
	glHandle := dom.CanvasGetWebGL2Context(canvas, opts)
	if !glHandle.IsValid() {
		if hud.IsValid() {
			hud.SetInnerText("WebGL2 is not supported in this browser.")
		}
		select {}
	}

	gl := webgl.NewContext(glHandle)
	cmd := webgl.NewCommandBuffer()

	prog, err := gl.CompileProgram(vertSrc, fragSrc)
	if err != nil {
		dom.Log("CompileProgram failed:", err.Error())
		if hud.IsValid() {
			hud.SetInnerText("Shader compile failed: " + err.Error())
		}
		select {}
	}

	texStatus := "placeholder (loading checkerboard)"
	texID := gl.LoadImageTexture(checkerSVGDataURL, nil, func(_ webgl.TextureID, tw, th int, texErr error) {
		if texErr != nil {
			texStatus = "texture error: " + texErr.Error()
			return
		}
		texStatus = fmt.Sprintf("checkerboard SVG ready (%dx%d)", tw, th)
	})

	vao := gl.AllocVertexArray()
	vbo := gl.AllocBuffer()
	ebo := gl.AllocBuffer()
	instVBO := gl.AllocBuffer()
	uViewProj := gl.AllocUniform()
	uTex := gl.AllocUniform()
	uLightDir := gl.AllocUniform()

	verts, indices := cubeGeometry()

	cmd.CreateVertexArray(vao)
	cmd.BindVertexArray(vao)

	cmd.CreateBuffer(vbo)
	cmd.BindBuffer(webgl.ARRAY_BUFFER, vbo)
	cmd.BufferDataFloats(webgl.ARRAY_BUFFER, verts, webgl.STATIC_DRAW)

	const vertStride = 32
	cmd.EnableVertexAttribArray(0)
	cmd.VertexAttribPointer(0, 3, webgl.FLOAT, false, vertStride, 0)
	cmd.EnableVertexAttribArray(1)
	cmd.VertexAttribPointer(1, 3, webgl.FLOAT, false, vertStride, 12)
	cmd.EnableVertexAttribArray(2)
	cmd.VertexAttribPointer(2, 2, webgl.FLOAT, false, vertStride, 24)

	cmd.CreateBuffer(ebo)
	cmd.BindBuffer(webgl.ELEMENT_ARRAY_BUFFER, ebo)
	cmd.BufferDataU16(webgl.ELEMENT_ARRAY_BUFFER, indices, webgl.STATIC_DRAW)

	cmd.CreateBuffer(instVBO)
	cmd.BindBuffer(webgl.ARRAY_BUFFER, instVBO)
	cmd.BufferDataAlloc(webgl.ARRAY_BUFFER, uint32(len(instanceData)*4), webgl.DYNAMIC_DRAW)

	const instStride = floatsPerInst * 4
	for col := uint32(0); col < 4; col++ {
		loc := 3 + col
		cmd.EnableVertexAttribArray(loc)
		cmd.VertexAttribPointer(loc, 4, webgl.FLOAT, false, instStride, int32(col*16))
		cmd.VertexAttribDivisor(loc, 1)
	}
	cmd.EnableVertexAttribArray(7)
	cmd.VertexAttribPointer(7, 4, webgl.FLOAT, false, instStride, 64)
	cmd.VertexAttribDivisor(7, 1)

	cmd.CacheUniformLocation(uViewProj, prog, "uViewProj")
	cmd.CacheUniformLocation(uTex, prog, "uTex")
	cmd.CacheUniformLocation(uLightDir, prog, "uLightDir")

	cmd.Enable(webgl.DEPTH_TEST)
	cmd.Enable(webgl.CULL_FACE)
	cmd.CullFace(webgl.BACK)
	cmd.Flush(gl)

	startTime := nowMillis()
	fpsStart := startTime
	frameCount := 0
	lastFPS := 0.0
	hudInitialized := false

	lightDir := glmath.Vec3{X: 0.55, Y: 0.85, Z: 0.65}.Normalize()
	target := glmath.Vec3{X: 0, Y: 0, Z: 0}
	up := glmath.Vec3{X: 0, Y: 1, Z: 0}

	dom.StartLoop(func() {
		nw, nh, resized := dom.CanvasResizeToDisplaySize(canvas)
		if resized && nw > 0 && nh > 0 {
			w, h = nw, nh
		}

		now := nowMillis()
		t := float32((now - startTime) * 0.001)
		frameCount++
		if !hudInitialized || now-fpsStart >= 500 {
			if hudInitialized {
				lastFPS = float64(frameCount) * 1000.0 / (now - fpsStart)
				fpsStart = now
				frameCount = 0
			} else {
				hudInitialized = true
			}
			if hud.IsValid() {
				hud.SetInnerText(fmt.Sprintf(
					"WebGL2 3D Instanced Cubes: %d cubes | %.1f FPS | %s",
					cubeCount, lastFPS, texStatus,
				))
			}
		}

		aspect := float32(w) / float32(max(h, 1))
		proj := glmath.Perspective(glmath.DegToRad(48), aspect, 0.1, 100.0)
		camPos := glmath.Vec3{
			X: float32(math.Sin(float64(t)*0.35)) * 7.2,
			Y: 2.6 + float32(math.Sin(float64(t)*0.5))*0.9,
			Z: float32(math.Cos(float64(t)*0.35)) * 7.2,
		}
		view := glmath.LookAt(camPos, target, up)
		viewProj := proj.Mul(view)

		idx := 0
		for gx := 0; gx < gridDim; gx++ {
			for gy := 0; gy < gridDim; gy++ {
				for gz := 0; gz < gridDim; gz++ {
					px := float32(gx-1) * 1.65
					py := float32(gy-1) * 1.65
					pz := float32(gz-1) * 1.65
					phase := float32(gx*3+gy*5+gz*7) * 0.25

					model := glmath.Translate(px, py, pz).
						Mul(glmath.RotateY(t*0.9 + phase)).
						Mul(glmath.RotateX(t*0.6 + phase*0.5)).
						Mul(glmath.Scale(0.85, 0.85, 0.85))

					base := idx * floatsPerInst
					copy(instanceData[base:base+16], model[:])
					instanceData[base+16] = 0.45 + 0.25*float32(gx)
					instanceData[base+17] = 0.50 + 0.22*float32(gy)
					instanceData[base+18] = 0.55 + 0.20*float32(gz)
					instanceData[base+19] = 1.0
					idx++
				}
			}
		}

		cmd.Reset()
		cmd.Viewport(0, 0, int32(w), int32(h))
		cmd.ClearColor(0.043, 0.063, 0.125, 1.0)
		cmd.Clear(webgl.COLOR_BUFFER_BIT | webgl.DEPTH_BUFFER_BIT)

		cmd.UseProgram(prog)
		cmd.UniformMatrix4fv(uViewProj, false, viewProj.Array())
		cmd.Uniform3f(uLightDir, lightDir.X, lightDir.Y, lightDir.Z)

		cmd.ActiveTexture(webgl.TEXTURE0)
		cmd.BindTexture(webgl.TEXTURE_2D, texID)
		cmd.Uniform1i(uTex, 0)

		cmd.BindVertexArray(vao)
		cmd.BindBuffer(webgl.ARRAY_BUFFER, instVBO)
		cmd.BufferSubDataFloats(webgl.ARRAY_BUFFER, 0, instanceData[:])
		cmd.DrawElementsInstanced(webgl.TRIANGLES, 36, webgl.UNSIGNED_SHORT, 0, cubeCount)
		cmd.Flush(gl)
	})

	select {}
}
