package ui

import (
	"errors"
	"syscall/js"

	"github.com/ewaldhorn/godom/dom"
	"github.com/ewaldhorn/godom/webgl"
	"github.com/ewaldhorn/godom/webgl/atlas"
	"github.com/ewaldhorn/godom/webgl/quads"
)

// App coordinates retained application state dirty tracking, pointer and keyboard routing,
// two pass layout, and single flush WebGL2 rendering for a canvas element.
type App struct {
	canvas   dom.Handle
	gl       *webgl.Context
	cmd      *webgl.CommandBuffer
	renderer *quads.Renderer
	atlas    *atlas.Atlas
	frame    *Frame

	clearColor [4]float32
	renderFn   func(*Frame)
	dirty      bool

	mouseX     float32
	mouseY     float32
	hasMouse   bool
	focusedKey string
	dragNodeID int

	renderedFrames int
	lastQuads      int
	lastOps        int
	lastBytes      int

	stopFns []func()
}

// NewApp initializes a WebGL2 quad renderer, glyph atlas, and DOM input listeners for canvas.
func NewApp(canvas dom.Handle, renderFn func(*Frame)) (*App, error) {
	glHandle := dom.CanvasGetWebGL2Context(canvas, dom.DefaultWebGLContextOptions())
	if !glHandle.IsValid() {
		return nil, errors.New("ui: WebGL2 is not supported in this browser")
	}

	gl := webgl.NewContext(glHandle)
	cmd := webgl.NewCommandBuffer()

	renderer, err := quads.NewRenderer(gl, cmd)
	if err != nil {
		return nil, err
	}
	textAtlas := atlas.New(gl, cmd, atlas.DefaultSize, atlas.DefaultSize)
	cmd.Flush(gl)

	app := &App{
		canvas:     canvas,
		gl:         gl,
		cmd:        cmd,
		renderer:   renderer,
		atlas:      textAtlas,
		frame:      NewFrame(),
		clearColor: [4]float32{0.04, 0.05, 0.09, 1.0},
		renderFn:   renderFn,
		dirty:      true,
		dragNodeID: -1,
		stopFns:    make([]func(), 0, 7),
	}

	app.stopFns = append(app.stopFns,
		canvas.OnEvent("mousemove", func(e dom.Event) {
			app.mouseX = float32(e.OffsetX())
			app.mouseY = float32(e.OffsetY())
			app.hasMouse = true
			if app.dragNodeID >= 0 {
				if app.frame.DispatchDrag(app.dragNodeID, app.mouseX, app.mouseY) {
					app.MarkDirty()
				}
				return
			}
			changed, _ := app.frame.UpdateHover(app.mouseX, app.mouseY)
			cursor := app.frame.CursorAt(app.mouseX, app.mouseY)
			js.Value(app.canvas).Get("style").Set("cursor", cursor)
			if changed {
				app.MarkDirty()
			}
		}),
		canvas.OnEvent("mouseleave", func(e dom.Event) {
			app.hasMouse = false
			changed, _ := app.frame.UpdateHover(-1, -1)
			js.Value(app.canvas).Get("style").Set("cursor", "default")
			if changed {
				app.MarkDirty()
			}
		}),
		canvas.OnEvent("mousedown", func(e dom.Event) {
			if e.Button() != 0 {
				return
			}
			x, y := float32(e.OffsetX()), float32(e.OffsetY())
			nextFocus := app.frame.FocusTargetAt(x, y)
			if nextFocus != app.focusedKey {
				app.focusedKey = nextFocus
				app.MarkDirty()
			}
			if dragID, dragging := app.frame.StartDrag(x, y); dragging {
				app.dragNodeID = dragID
				app.MarkDirty()
				return
			}
			if app.frame.DispatchClick(x, y) {
				app.MarkDirty()
			}
		}),
		canvas.OnEvent("wheel", func(e dom.Event) {
			x, y := float32(e.OffsetX()), float32(e.OffsetY())
			deltaY := float32(e.Raw().Get("deltaY").Float())
			if app.frame.DispatchWheel(x, y, deltaY) {
				e.PreventDefault()
				app.MarkDirty()
			}
		}),
		dom.Window.On("mouseup", func() {
			app.dragNodeID = -1
		}),
		dom.Window.OnEvent("keydown", func(e dom.Event) {
			if app.focusedKey == "" {
				return
			}
			raw := e.Raw()
			if raw.Truthy() && (raw.Get("ctrlKey").Bool() || raw.Get("metaKey").Bool() || raw.Get("altKey").Bool()) {
				return
			}
			key := e.Key()
			switch key {
			case "":
				return
			case "Escape":
				app.focusedKey = ""
				app.MarkDirty()
			case "Tab":
				e.PreventDefault()
				shift := raw.Truthy() && raw.Get("shiftKey").Bool()
				if next := app.frame.CycleFocus(shift); next != "" {
					app.focusedKey = next
					app.MarkDirty()
				}
			default:
				if app.frame.DispatchKey(app.focusedKey, key) {
					if key == "Backspace" || key == " " || key == "Enter" {
						e.PreventDefault()
					}
					app.MarkDirty()
				}
			}
		}),
		dom.Window.On("resize", func() {
			app.MarkDirty()
		}),
	)

	return app, nil
}

// SetClearColor sets the framebuffer background RGBA color cleared before each rendered frame.
func (a *App) SetClearColor(r, g, b, alpha float32) {
	a.clearColor = [4]float32{r, g, b, alpha}
	a.MarkDirty()
}

// MarkDirty schedules a layout and WebGL2 render pass on the next animation frame.
func (a *App) MarkDirty() {
	a.dirty = true
}

// FocusedKey returns the FocusKey of the currently focused view, or "".
func (a *App) FocusedKey() string { return a.focusedKey }

// SetFocusedKey updates keyboard focus programmatically and marks the frame dirty.
func (a *App) SetFocusedKey(key string) {
	if key != a.focusedKey {
		a.focusedKey = key
		a.MarkDirty()
	}
}

// RenderedFrames returns the total number of frames that actually executed layout and GPU draw.
func (a *App) RenderedFrames() int { return a.renderedFrames }

// LastQuadCount returns the number of quad instances submitted on the last rendered frame.
func (a *App) LastQuadCount() int { return a.lastQuads }

// LastOpCount returns the number of batched WebGL2 commands recorded on the last rendered frame.
func (a *App) LastOpCount() int { return a.lastOps }

// LastByteCount returns the number of packed command bytes flushed on the last rendered frame.
func (a *App) LastByteCount() int { return a.lastBytes }

// AtlasCount returns the number of cached glyph runs stored in the text atlas.
func (a *App) AtlasCount() int { return a.atlas.Count() }

// Step executes one dirty checked frame tick and reports whether a render pass occurred.
// Clean idle frames skip layout, vertex generation, and WebGL2 flush completely.
func (a *App) Step() bool {
	w, h, resized := dom.CanvasResizeToDisplaySize(a.canvas)
	if w <= 0 || h <= 0 {
		return false
	}
	if resized {
		a.dirty = true
	}
	if !a.dirty || a.renderFn == nil {
		return false
	}

	a.dirty = false
	a.atlas.ResetIfFull()
	a.frame.Reset()
	a.frame.SetFocusedKey(a.focusedKey)
	a.renderFn(a.frame)

	dpr := dom.DevicePixelRatio()
	cssW := float32(w) / float32(dpr)
	cssH := float32(h) / float32(dpr)

	a.frame.Layout(cssW, cssH, dpr, atlasMeasurer{a.atlas})
	if a.atlas.Full() {
		a.atlas.Clear()
		a.frame.Layout(cssW, cssH, dpr, atlasMeasurer{a.atlas})
	}
	if a.hasMouse {
		a.frame.UpdateHover(a.mouseX, a.mouseY)
		cursor := a.frame.CursorAt(a.mouseX, a.mouseY)
		js.Value(a.canvas).Get("style").Set("cursor", cursor)
	}

	a.renderer.Begin(float32(w), float32(h))
	a.frame.Render(a.renderer, a.atlas, dpr)

	a.cmd.Reset()
	a.cmd.Viewport(0, 0, int32(w), int32(h))
	a.cmd.ClearColor(a.clearColor[0], a.clearColor[1], a.clearColor[2], a.clearColor[3])
	a.cmd.Clear(webgl.COLOR_BUFFER_BIT)
	a.atlas.UploadIfDirty(a.cmd)
	a.renderer.Flush(a.cmd, a.atlas.Texture())

	a.lastQuads = a.renderer.Count()
	a.lastOps = a.cmd.OpCount()
	a.lastBytes = a.cmd.Len()
	a.cmd.Flush(a.gl)
	a.renderedFrames++
	return true
}

// Start begins the requestAnimationFrame loop and returns a stop function that halts the loop
// and unregisters all DOM event listeners.
func (a *App) Start() (stop func()) {
	stopLoop := dom.StartLoop(func() {
		a.Step()
	})
	return func() {
		stopLoop()
		for _, fn := range a.stopFns {
			fn()
		}
		a.stopFns = nil
	}
}
