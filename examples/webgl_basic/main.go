// A barebones WebGL2 demo for godom
// The classic rotating triangle.
package main

import (
	"time"

	"github.com/ewaldhorn/godom/dom"
	"github.com/ewaldhorn/godom/webgl"
)

// Look ma, it's a vertex shader!
const vertexShader = `#version 300 es
layout(location = 0) in vec2 aPos;
layout(location = 1) in vec3 aColor;

uniform float uAngle;

out vec3 vColor;

void main() {
	float c = cos(uAngle);
	float s = sin(uAngle);
	vec2 p = vec2(aPos.x * c - aPos.y * s, aPos.x * s + aPos.y * c);
	gl_Position = vec4(p, 0.0, 1.0);
	vColor = aColor;
}
`

// And by golly gosh, it's a fragment shader!
const fragmentShader = `#version 300 es
precision highp float;

in vec3 vColor;
out vec4 outColor;

void main() {
	outColor = vec4(vColor, 1.0);
}
`

func main() {
	dom.Init()

	// 1. Add a canvas to the page.
	app := dom.GetElementByID("app")
	canvas := dom.CreateElement("canvas")
	dom.AddElementTo(app, canvas)

	glHandle := dom.CanvasGetWebGL2Context(canvas, dom.DefaultWebGLContextOptions())
	if !glHandle.IsValid() {
		app.SetInnerText("WebGL2 is not available in this browser.")
		return
	}

	// 2. Wrap the context. All WebGL calls are recorded into cmd sent to the browser with cmd.Flush.
	gl := webgl.NewContext(glHandle)
	cmd := webgl.NewCommandBuffer(4096) // don't need a massive buffer, save the memory

	prog, err := gl.CompileProgram(vertexShader, fragmentShader)
	if err != nil {
		dom.Log("shader error:", err.Error())
		return
	}

	vao := gl.AllocVertexArray()
	vbo := gl.AllocBuffer()
	uAngle := gl.AllocUniform()

	vertices := []float32{
		// x, y, r, g, b
		0.0, 0.65, 1, 0, 0,
		-0.65, -0.45, 0, 1, 0,
		0.65, -0.45, 0, 0, 1,
	}

	// This is the normal WebGL commands, in the correct order. We stack them in the buffer, which
	// gets flushed to the browser and then executed in sequence.
	cmd.CreateVertexArray(vao)
	cmd.BindVertexArray(vao)
	cmd.CreateBuffer(vbo)
	cmd.BindBuffer(webgl.ARRAY_BUFFER, vbo)
	cmd.BufferDataFloats(webgl.ARRAY_BUFFER, vertices, webgl.STATIC_DRAW)
	cmd.EnableVertexAttribArray(0)
	cmd.VertexAttribPointer(0, 2, webgl.FLOAT, false, 5*4, 0)
	cmd.EnableVertexAttribArray(1)
	cmd.VertexAttribPointer(1, 3, webgl.FLOAT, false, 5*4, 2*4)
	cmd.CacheUniformLocation(uAngle, prog, "uAngle")
	cmd.Flush(gl)

	var w, h int
	needsResize := true
	dom.Window.On("resize", func() {
		needsResize = true
	})

	start := time.Now()

	// 3. StartLoop is requestAnimationFrame. Record and flush one frame per tick.
	dom.StartLoop(func() {
		if needsResize {
			w, h, _ = dom.CanvasResizeToDisplaySize(canvas)
			if w > 0 && h > 0 {
				needsResize = false
			}
		}
		if w <= 0 || h <= 0 {
			return
		}

		cmd.Reset()
		cmd.Viewport(0, 0, int32(w), int32(h))
		cmd.ClearColor(0.05, 0.06, 0.09, 1)
		cmd.Clear(webgl.COLOR_BUFFER_BIT)
		cmd.UseProgram(prog)
		cmd.BindVertexArray(vao)
		cmd.Uniform1f(uAngle, float32(time.Since(start).Seconds()))
		cmd.DrawArrays(webgl.TRIANGLES, 0, 3)
		cmd.Flush(gl)
	})

	// Keep the WASM runtime alive so the animation loop keeps running.
	select {}
}
