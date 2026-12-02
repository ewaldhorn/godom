package main

import (
	"math"
	"strconv"
	"syscall/js"

	"github.com/ewaldhorn/godom/dom"
	"github.com/ewaldhorn/godom/webgl"
)

const numQuads = 256

const vertSrc = `#version 300 es
layout(location = 0) in vec2 aUnitPos;
layout(location = 1) in vec4 aRect;
layout(location = 2) in vec2 aRotRadius;
layout(location = 3) in vec4 aColor;

uniform vec2 uResolution;

out vec2 vLocalPos;
out vec2 vHalfSize;
out float vRadius;
out vec4 vColor;

void main() {
	vec2 halfSize = aRect.zw * 0.5;
	vec2 local = aUnitPos * (aRect.zw + vec2(2.0));
	float c = cos(aRotRadius.x);
	float s = sin(aRotRadius.x);
	vec2 rotated = vec2(local.x * c - local.y * s, local.x * s + local.y * c);
	vec2 pixelPos = aRect.xy + rotated;
	vec2 ndc = (pixelPos / uResolution) * 2.0 - 1.0;
	ndc.y = -ndc.y;
	gl_Position = vec4(ndc, 0.0, 1.0);
	vLocalPos = local;
	vHalfSize = halfSize;
	vRadius = aRotRadius.y;
	vColor = aColor;
}
`

const fragSrc = `#version 300 es
precision highp float;

in vec2 vLocalPos;
in vec2 vHalfSize;
in float vRadius;
in vec4 vColor;

out vec4 fragColor;

void main() {
	float r = min(vRadius, min(vHalfSize.x, vHalfSize.y));
	vec2 q = abs(vLocalPos) - (vHalfSize - vec2(r));
	float dist = length(max(q, 0.0)) + min(max(q.x, q.y), 0.0) - r;
	float alpha = 1.0 - smoothstep(-0.75, 0.75, dist);
	if (alpha <= 0.0) {
		discard;
	}
	fragColor = vec4(vColor.rgb, vColor.a * alpha);
}
`

var instanceData [numQuads * 10]float32

func hslToRGB(h, s, l float64) (float32, float32, float32) {
	c := (1.0 - math.Abs(2.0*l-1.0)) * s
	x := c * (1.0 - math.Abs(math.Mod(h*6.0, 2.0)-1.0))
	m := l - c*0.5
	var r, g, b float64
	switch int(h*6.0) % 6 {
	case 0:
		r, g, b = c, x, 0
	case 1:
		r, g, b = x, c, 0
	case 2:
		r, g, b = 0, c, x
	case 3:
		r, g, b = 0, x, c
	case 4:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return float32(r + m), float32(g + m), float32(b + m)
}

func main() {
	dom.Init()

	parent := dom.GetElementByID("app")
	canvas := dom.CreateElement("canvas")
	dom.AddElementTo(parent, canvas)

	w, h, _ := dom.CanvasResizeToDisplaySize(canvas)
	if w <= 0 || h <= 0 {
		w, h = 800, 600
		canvas.Set("width", w)
		canvas.Set("height", h)
	}

	glHandle := dom.CanvasGetWebGL2Context(canvas, dom.DefaultWebGLContextOptions())
	if !glHandle.IsValid() {
		hud := dom.GetElementByID("hud")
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
		hud := dom.GetElementByID("hud")
		if hud.IsValid() {
			hud.SetInnerText("Shader error: " + err.Error())
		}
		select {}
	}

	vao := gl.AllocVertexArray()
	quadVBO := gl.AllocBuffer()
	quadEBO := gl.AllocBuffer()
	instVBO := gl.AllocBuffer()
	uRes := gl.AllocUniform()

	unitVerts := []float32{
		-0.5, -0.5,
		0.5, -0.5,
		0.5, 0.5,
		-0.5, 0.5,
	}
	indices := []uint16{0, 1, 2, 0, 2, 3}

	// Setup static geometry, instanced attributes, and blend state in one startup flush.
	cmd.CreateVertexArray(vao)
	cmd.BindVertexArray(vao)

	cmd.CreateBuffer(quadVBO)
	cmd.BindBuffer(webgl.ARRAY_BUFFER, quadVBO)
	cmd.BufferDataFloats(webgl.ARRAY_BUFFER, unitVerts, webgl.STATIC_DRAW)
	cmd.EnableVertexAttribArray(0)
	cmd.VertexAttribPointer(0, 2, webgl.FLOAT, false, 8, 0)

	cmd.CreateBuffer(quadEBO)
	cmd.BindBuffer(webgl.ELEMENT_ARRAY_BUFFER, quadEBO)
	cmd.BufferDataU16(webgl.ELEMENT_ARRAY_BUFFER, indices, webgl.STATIC_DRAW)

	cmd.CreateBuffer(instVBO)
	cmd.BindBuffer(webgl.ARRAY_BUFFER, instVBO)
	cmd.BufferDataAlloc(webgl.ARRAY_BUFFER, uint32(len(instanceData)*4), webgl.DYNAMIC_DRAW)

	const stride = 40
	cmd.EnableVertexAttribArray(1)
	cmd.VertexAttribPointer(1, 4, webgl.FLOAT, false, stride, 0)
	cmd.VertexAttribDivisor(1, 1)

	cmd.EnableVertexAttribArray(2)
	cmd.VertexAttribPointer(2, 2, webgl.FLOAT, false, stride, 16)
	cmd.VertexAttribDivisor(2, 1)

	cmd.EnableVertexAttribArray(3)
	cmd.VertexAttribPointer(3, 4, webgl.FLOAT, false, stride, 24)
	cmd.VertexAttribDivisor(3, 1)

	cmd.CacheUniformLocation(uRes, prog, "uResolution")
	cmd.Enable(webgl.BLEND)
	cmd.BlendFuncSeparate(webgl.SRC_ALPHA, webgl.ONE_MINUS_SRC_ALPHA, webgl.ONE, webgl.ONE_MINUS_SRC_ALPHA)
	cmd.Flush(gl)

	hud := dom.GetElementByID("hud")
	perf := js.Global().Get("performance")
	startMs := perf.Call("now").Float()
	frameCount := 0

	dom.StartLoop(func() {
		curW, curH, _ := dom.CanvasResizeToDisplaySize(canvas)
		if curW <= 0 || curH <= 0 {
			return
		}
		dpr := float32(dom.DevicePixelRatio())
		t := (perf.Call("now").Float() - startMs) * 0.001

		fw := float32(curW)
		fh := float32(curH)
		cx := fw * 0.5
		cy := fh * 0.5
		maxR := min(fw, fh) * 0.42

		for i := range numQuads {
			fi := float64(i)
			frac := fi / float64(numQuads)
			angle := t*(0.35+frac*0.8) + fi*0.24
			ring := (0.12 + 0.88*frac) * float64(maxR)
			px := cx + float32(math.Cos(angle)*ring)
			py := cy + float32(math.Sin(angle*1.15)*ring*0.82)
			size := (16.0 + 18.0*float32(0.5+0.5*math.Sin(t*2.0+fi*0.15))) * dpr
			rot := float32(angle + t*1.2)
			radius := size * float32(0.15+0.35*(0.5+0.5*math.Cos(t*1.5+fi*0.1)))
			r, g, b := hslToRGB(math.Mod(frac+t*0.05, 1.0), 0.78, 0.58)

			base := i * 10
			instanceData[base+0] = px
			instanceData[base+1] = py
			instanceData[base+2] = size
			instanceData[base+3] = size
			instanceData[base+4] = rot
			instanceData[base+5] = radius
			instanceData[base+6] = r
			instanceData[base+7] = g
			instanceData[base+8] = b
			instanceData[base+9] = 0.86
		}

		cmd.Reset()
		cmd.Viewport(0, 0, int32(curW), int32(curH))
		cmd.ClearColor(0.04, 0.05, 0.09, 1.0)
		cmd.Clear(webgl.COLOR_BUFFER_BIT)
		cmd.UseProgram(prog)
		cmd.Uniform2f(uRes, fw, fh)
		cmd.BindVertexArray(vao)
		cmd.BindBuffer(webgl.ARRAY_BUFFER, instVBO)
		cmd.BufferSubDataFloats(webgl.ARRAY_BUFFER, 0, instanceData[:])
		cmd.DrawElementsInstanced(webgl.TRIANGLES, 6, webgl.UNSIGNED_SHORT, 0, numQuads)

		ops := cmd.OpCount()
		bytes := cmd.Len()
		cmd.Flush(gl)

		frameCount++
		if hud.IsValid() && frameCount%10 == 1 {
			hud.SetInnerText(
				strconv.Itoa(numQuads) + " instanced quads | " +
					strconv.Itoa(ops) + " WebGL2 commands (" +
					strconv.Itoa(bytes) + " bytes) batched into 1 WASM to JS call",
			)
		}
	})

	select {}
}
