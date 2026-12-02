// Canvas Five: Neon Prism Field (800x500, interactive 3D instanced cubes).
//
// Unlike canvases one to three (CPU pixel blitting) and canvas four (batched
// Canvas2D commands), canvas five renders a 3D synthwave grid of 64 cubes
// through godom/webgl and godom/webgl/glmath in one batched WebGL2 flush per frame.

package main

import (
	"math"
	"strconv"

	"github.com/ewaldhorn/godom/dom"
	"github.com/ewaldhorn/godom/webgl"
	"github.com/ewaldhorn/godom/webgl/glmath"
)

const (
	CanvasFiveW             = 800
	CanvasFiveH             = 500
	canvasFiveGrid          = 8
	canvasFiveCubes         = canvasFiveGrid * canvasFiveGrid
	canvasFiveFloatsPerInst = 20
	canvasFiveMaxWaves      = 6
	canvasFiveWaveLifetime  = 1.6
)

const canvasFiveVertSrc = `#version 300 es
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

const canvasFiveFragSrc = `#version 300 es
precision highp float;

in vec3 vNormal;
in vec2 vUV;
in vec4 vColor;

uniform vec3 uLightDir;

out vec4 fragColor;

void main() {
	vec3 n = normalize(vNormal);
	float diff = max(dot(n, normalize(uLightDir)), 0.0);
	float edgeDist = min(min(vUV.x, 1.0 - vUV.x), min(vUV.y, 1.0 - vUV.y));
	float edge = 1.0 - smoothstep(0.03, 0.14, edgeDist);
	float pulse = vColor.a;

	vec3 base = vColor.rgb * (0.28 + 0.72 * diff);
	vec3 edgeGlow = mix(vec3(0.0, 0.94, 0.86), vec3(1.0, 0.92, 0.25), pulse) * (0.45 + 0.85 * pulse);
	vec3 col = base + edge * edgeGlow + vColor.rgb * (0.35 * pulse);
	fragColor = vec4(col, 1.0);
}
`

type canvasFiveWave struct {
	X, Z float32
	Age  float32
}

var (
	canvasFiveGL        *webgl.Context
	canvasFiveCmd       = webgl.NewCommandBuffer(65536)
	canvasFiveReady     bool
	canvasFiveProg      webgl.ProgramID
	canvasFiveVAO       webgl.VertexArrayID
	canvasFiveInstVBO   webgl.BufferID
	canvasFiveUViewProj webgl.UniformID
	canvasFiveULightDir webgl.UniformID
	canvasFiveTime      float32
	canvasFiveOpCount   int
	canvasFiveHudSet    bool
	canvasFiveInstances [canvasFiveCubes * canvasFiveFloatsPerInst]float32
	canvasFiveWaves     [canvasFiveMaxWaves]canvasFiveWave
)

func canvasFiveCubeGeometry() ([]float32, []uint16) {
	// Per vertex layout: pos(3), normal(3), uv(2) with outward CCW winding.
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

func initCanvasFive() {
	parent := dom.GetElementByID("canvasFiveDiv")
	if !parent.IsValid() {
		return
	}

	canvas := dom.CanvasCreate(parent, CanvasFiveW, CanvasFiveH)
	opts := dom.DefaultWebGLContextOptions()
	opts.Depth = true
	opts.Antialias = true
	glHandle := dom.CanvasGetWebGL2Context(canvas, opts)
	if !glHandle.IsValid() {
		hud := dom.GetElementByID("canvasFiveHud")
		if hud.IsValid() {
			hud.SetInnerText("WebGL2 is not supported in this browser.")
		}
		return
	}

	canvasFiveGL = webgl.NewContext(glHandle)
	prog, err := canvasFiveGL.CompileProgram(canvasFiveVertSrc, canvasFiveFragSrc)
	if err != nil {
		dom.Log("Canvas Five shader error:", err.Error())
		hud := dom.GetElementByID("canvasFiveHud")
		if hud.IsValid() {
			hud.SetInnerText("WebGL2 shader error: " + err.Error())
		}
		return
	}

	canvasFiveProg = prog
	canvasFiveVAO = canvasFiveGL.AllocVertexArray()
	vbo := canvasFiveGL.AllocBuffer()
	ebo := canvasFiveGL.AllocBuffer()
	canvasFiveInstVBO = canvasFiveGL.AllocBuffer()
	canvasFiveUViewProj = canvasFiveGL.AllocUniform()
	canvasFiveULightDir = canvasFiveGL.AllocUniform()

	verts, indices := canvasFiveCubeGeometry()

	cmd := canvasFiveCmd
	cmd.Reset()
	cmd.CreateVertexArray(canvasFiveVAO)
	cmd.BindVertexArray(canvasFiveVAO)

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

	cmd.CreateBuffer(canvasFiveInstVBO)
	cmd.BindBuffer(webgl.ARRAY_BUFFER, canvasFiveInstVBO)
	cmd.BufferDataAlloc(webgl.ARRAY_BUFFER, uint32(len(canvasFiveInstances)*4), webgl.DYNAMIC_DRAW)

	const instStride = canvasFiveFloatsPerInst * 4
	for col := uint32(0); col < 4; col++ {
		loc := 3 + col
		cmd.EnableVertexAttribArray(loc)
		cmd.VertexAttribPointer(loc, 4, webgl.FLOAT, false, instStride, int32(col*16))
		cmd.VertexAttribDivisor(loc, 1)
	}
	cmd.EnableVertexAttribArray(7)
	cmd.VertexAttribPointer(7, 4, webgl.FLOAT, false, instStride, 64)
	cmd.VertexAttribDivisor(7, 1)

	cmd.CacheUniformLocation(canvasFiveUViewProj, canvasFiveProg, "uViewProj")
	cmd.CacheUniformLocation(canvasFiveULightDir, canvasFiveProg, "uLightDir")

	cmd.Enable(webgl.DEPTH_TEST)
	cmd.Enable(webgl.CULL_FACE)
	cmd.CullFace(webgl.BACK)
	cmd.Viewport(0, 0, CanvasFiveW, CanvasFiveH)
	cmd.Flush(canvasFiveGL)

	for i := range canvasFiveWaves {
		canvasFiveWaves[i].Age = -1
	}
	canvasFiveReady = true
}

func updateCanvasFive() {
	if !isReady || !canvasFiveReady {
		return
	}

	dt := float32(1.0 / 60.0)
	canvasFiveTime += dt

	for i := range canvasFiveWaves {
		w := &canvasFiveWaves[i]
		if w.Age < 0 {
			continue
		}
		w.Age += dt
		if w.Age > canvasFiveWaveLifetime {
			w.Age = -1
		}
	}

	aspect := float32(CanvasFiveW) / float32(CanvasFiveH)
	proj := glmath.Perspective(glmath.DegToRad(45), aspect, 0.1, 100.0)
	yaw := float64(canvasFiveTime) * 0.25
	camPos := glmath.Vec3{
		X: float32(math.Sin(yaw)) * 11.5,
		Y: 7.2 + float32(math.Sin(float64(canvasFiveTime)*0.4))*0.7,
		Z: float32(math.Cos(yaw)) * 11.5,
	}
	view := glmath.LookAt(camPos, glmath.Vec3{}, glmath.Vec3{X: 0, Y: 1, Z: 0})
	viewProj := proj.Mul(view)
	lightDir := glmath.Vec3{X: 0.45, Y: 0.85, Z: 0.55}.Normalize()

	const spacing = float32(1.35)
	halfSpan := float32(canvasFiveGrid-1) * 0.5 * spacing

	idx := 0
	for gx := 0; gx < canvasFiveGrid; gx++ {
		for gz := 0; gz < canvasFiveGrid; gz++ {
			wx := float32(gx)*spacing - halfSpan
			wz := float32(gz)*spacing - halfSpan
			distFromCenter := float64(wx*wx + wz*wz)

			wy := float32(math.Sin(float64(canvasFiveTime)*2.2-distFromCenter*0.18)) * 0.45
			tilt := float32(0)
			pulse := float32(0)

			for i := range canvasFiveWaves {
				w := canvasFiveWaves[i]
				if w.Age < 0 {
					continue
				}
				dx := wx - w.X
				dz := wz - w.Z
				dist := float32(math.Sqrt(float64(dx*dx + dz*dz)))
				ringRadius := w.Age * 7.5
				delta := dist - ringRadius
				envelope := float32(math.Exp(float64(-delta * delta * 0.9)))
				fade := 1.0 - w.Age/canvasFiveWaveLifetime
				strength := envelope * fade
				wy += strength * 1.45
				tilt += strength * 0.95
				if strength > pulse {
					pulse = strength
				}
			}
			if pulse > 1.0 {
				pulse = 1.0
			}

			phase := float32(gx*3+gz*5) * 0.2
			scale := float32(0.84) + pulse*0.26
			model := glmath.Translate(wx, wy, wz).
				Mul(glmath.RotateY(canvasFiveTime*0.7 + phase + tilt)).
				Mul(glmath.RotateX(float32(math.Sin(float64(canvasFiveTime+phase)))*0.22 + tilt*0.5)).
				Mul(glmath.Scale(scale, scale, scale))

			base := idx * canvasFiveFloatsPerInst
			copy(canvasFiveInstances[base:base+16], model[:])

			// Blend synthwave palette across the grid (cyan, violet, magenta).
			u := float32(gx) / float32(canvasFiveGrid-1)
			v := float32(gz) / float32(canvasFiveGrid-1)
			r := 0.08 + u*0.86 + (1.0-u)*v*0.52
			g := 0.14 + (1.0-u)*(1.0-v)*0.78
			b := 0.88 + v*0.10 - u*0.15
			if r > 1.0 {
				r = 1.0
			}
			if b < 0.0 {
				b = 0.0
			}

			canvasFiveInstances[base+16] = r
			canvasFiveInstances[base+17] = g
			canvasFiveInstances[base+18] = b
			canvasFiveInstances[base+19] = pulse
			idx++
		}
	}

	cmd := canvasFiveCmd
	cmd.Reset()
	cmd.ClearColor(0.02, 0.02, 0.06, 1.0)
	cmd.Clear(webgl.COLOR_BUFFER_BIT | webgl.DEPTH_BUFFER_BIT)
	cmd.UseProgram(canvasFiveProg)
	cmd.UniformMatrix4fv(canvasFiveUViewProj, false, viewProj.Array())
	cmd.Uniform3f(canvasFiveULightDir, lightDir.X, lightDir.Y, lightDir.Z)

	cmd.BindVertexArray(canvasFiveVAO)
	cmd.BindBuffer(webgl.ARRAY_BUFFER, canvasFiveInstVBO)
	cmd.BufferSubDataFloats(webgl.ARRAY_BUFFER, 0, canvasFiveInstances[:])
	cmd.DrawElementsInstanced(webgl.TRIANGLES, 36, webgl.UNSIGNED_SHORT, 0, canvasFiveCubes)

	ops := cmd.OpCount()
	cmd.Flush(canvasFiveGL)

	if !canvasFiveHudSet || ops != canvasFiveOpCount {
		canvasFiveOpCount = ops
		canvasFiveHudSet = true
		hud := dom.GetElementByID("canvasFiveHud")
		if hud.IsValid() {
			hud.SetInnerText("64 instanced 3D cubes rendered via 1 batched WebGL2 flush (" + strconv.Itoa(ops) + " GL commands in 1 WASM to JS call)")
		}
	}
}

func spawnCanvasFiveWave(wx, wz float32) {
	for i := range canvasFiveWaves {
		if canvasFiveWaves[i].Age < 0 {
			canvasFiveWaves[i] = canvasFiveWave{X: wx, Z: wz, Age: 0}
			return
		}
	}
	oldest := 0
	oldestAge := float32(-1)
	for i := range canvasFiveWaves {
		if canvasFiveWaves[i].Age > oldestAge {
			oldestAge = canvasFiveWaves[i].Age
			oldest = i
		}
	}
	canvasFiveWaves[oldest] = canvasFiveWave{X: wx, Z: wz, Age: 0}
}

func onCanvasFiveInteraction() {
	if !isReady || !canvasFiveReady {
		return
	}
	if interactX < 0 || interactY < 0 {
		return
	}

	nx := (float32(interactX)/float32(CanvasFiveW))*2.0 - 1.0
	ny := (float32(interactY)/float32(CanvasFiveH))*2.0 - 1.0
	interactX = -1
	interactY = -1

	// Rotate normalized screen coordinates by current camera yaw so clicks track the grid orientation.
	yaw := float64(canvasFiveTime) * 0.25
	c := float32(math.Cos(yaw))
	s := float32(math.Sin(yaw))
	lx := nx * 5.2
	lz := ny * 5.2
	wx := lx*c + lz*s
	wz := -lx*s + lz*c
	spawnCanvasFiveWave(wx, wz)
}
