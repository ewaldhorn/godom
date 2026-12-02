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

	theme      Theme
	clearColor [4]float32
	renderFn   func(*Frame)
	dirty      bool
	started    bool
	closed     bool

	mouseX     float32
	mouseY     float32
	hasMouse   bool
	focusedKey string
	dragNodeID int
	dragKey    string
	lastCursor string

	renderedFrames int
	lastQuads      int
	lastOps        int
	lastBytes      int

	stopLoop func()
	stopFns  []func()
}

func (a *App) setCursor(cursor string) {
	if cursor == a.lastCursor {
		return
	}
	a.lastCursor = cursor
	if !a.canvas.IsValid() {
		return
	}
	st := js.Value(a.canvas).Get("style")
	if st.Truthy() {
		st.Set("cursor", cursor)
	}
}

func (a *App) syncFocus(key string) {
	a.focusedKey = key
	if a.frame != nil {
		a.frame.SetFocusedKey(key)
	}
}

func (a *App) activeDragNodeID() int {
	if a.dragKey != "" {
		for i := range a.frame.nodes {
			n := &a.frame.nodes[i]
			if n.FocusKey == a.dragKey && n.DragIdx >= 0 {
				a.dragNodeID = i
				return i
			}
		}
	}
	return a.dragNodeID
}

func (a *App) canvasLocalCoords(e dom.Event) (float32, float32) {
	cv := js.Value(a.canvas)
	if cv.Truthy() && cv.Get("getBoundingClientRect").Type() == js.TypeFunction {
		rect := cv.Call("getBoundingClientRect")
		if rect.Truthy() {
			return float32(float64(e.ClientX()) - rect.Get("left").Float()),
				float32(float64(e.ClientY()) - rect.Get("top").Float())
		}
	}
	return float32(e.OffsetX()), float32(e.OffsetY())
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

	theme := DarkTheme()
	app := &App{
		canvas:     canvas,
		gl:         gl,
		cmd:        cmd,
		renderer:   renderer,
		atlas:      textAtlas,
		frame:      NewFrame(),
		theme:      theme,
		clearColor: theme.Background,
		renderFn:   renderFn,
		dirty:      true,
		dragNodeID: -1,
		stopFns:    make([]func(), 0, 8),
	}

	app.stopFns = append(app.stopFns,
		canvas.OnEvent("mousemove", func(e dom.Event) {
			app.mouseX = float32(e.OffsetX())
			app.mouseY = float32(e.OffsetY())
			app.hasMouse = true
			if app.dragNodeID >= 0 {
				return
			}
			changed, _ := app.frame.UpdateHover(app.mouseX, app.mouseY)
			app.setCursor(app.frame.CursorAt(app.mouseX, app.mouseY))
			if changed {
				app.MarkDirty()
			}
		}),
		canvas.OnEvent("mouseleave", func(e dom.Event) {
			app.hasMouse = false
			if app.dragNodeID >= 0 {
				return
			}
			changed, _ := app.frame.UpdateHover(-1, -1)
			app.setCursor("default")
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
				app.syncFocus(nextFocus)
				app.MarkDirty()
			}
			if dragID, dragging := app.frame.StartDrag(x, y); dragging {
				app.dragNodeID = dragID
				if n := app.frame.NodeAt(dragID); n != nil {
					app.dragKey = n.FocusKey
				} else {
					app.dragKey = ""
				}
				app.MarkDirty()
				return
			}
			if app.frame.DispatchClick(x, y) {
				app.MarkDirty()
			}
		}),
		canvas.OnEvent("wheel", func(e dom.Event) {
			raw := e.Raw()
			if !raw.Truthy() {
				return
			}
			x, y := float32(e.OffsetX()), float32(e.OffsetY())
			deltaY := float32(raw.Get("deltaY").Float())
			switch raw.Get("deltaMode").Int() {
			case 1:
				deltaY *= 20
			case 2:
				deltaY *= 400
			}
			if app.frame.DispatchWheel(x, y, deltaY) {
				e.PreventDefault()
				app.MarkDirty()
			}
		}),
	)

	if dom.Window.IsValid() {
		app.stopFns = append(app.stopFns,
			dom.Window.OnEvent("mousemove", func(e dom.Event) {
				if app.dragNodeID < 0 {
					return
				}
				cx, cy := app.canvasLocalCoords(e)
				if id := app.activeDragNodeID(); id >= 0 {
					if app.frame.DispatchDrag(id, cx, cy) {
						app.MarkDirty()
					}
				}
			}),
			dom.Window.On("mouseup", func() {
				if app.dragNodeID < 0 {
					return
				}
				app.dragNodeID = -1
				app.dragKey = ""
				if app.hasMouse {
					changed, _ := app.frame.UpdateHover(app.mouseX, app.mouseY)
					app.setCursor(app.frame.CursorAt(app.mouseX, app.mouseY))
					if changed {
						app.MarkDirty()
					}
				} else {
					app.frame.UpdateHover(-1, -1)
					app.setCursor("default")
				}
			}),
			dom.Window.OnEvent("keydown", func(e dom.Event) {
				raw := e.Raw()
				if raw.Truthy() && (raw.Get("ctrlKey").Bool() || raw.Get("metaKey").Bool()) {
					return
				}
				key := e.Key()
				switch key {
				case "", "Shift", "Control", "Alt", "Meta", "CapsLock":
					return
				case "Escape":
					if app.focusedKey != "" {
						app.syncFocus("")
						app.MarkDirty()
					}
				case "Tab":
					e.PreventDefault()
					shift := raw.Truthy() && raw.Get("shiftKey").Bool()
					if next := app.frame.CycleFocus(shift); next != "" {
						app.syncFocus(next)
						app.MarkDirty()
					}
				default:
					if app.focusedKey == "" {
						return
					}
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
	}

	return app, nil
}

// Theme returns the active Theme applied to each rendered Frame.
func (a *App) Theme() Theme { return a.theme }

// SetTheme updates the active Theme, syncs the framebuffer clear color, and marks the UI dirty.
func (a *App) SetTheme(t Theme) {
	a.theme = t
	a.clearColor = t.Background
	a.MarkDirty()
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
		a.syncFocus(key)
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
	if a.closed {
		return false
	}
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
	a.frame.SetTheme(a.theme)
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
		a.setCursor(a.frame.CursorAt(a.mouseX, a.mouseY))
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
// and unregisters all DOM event listeners. Calling Start multiple times is a no op.
func (a *App) Start() (stop func()) {
	if a.closed {
		return func() {}
	}
	if !a.started {
		a.started = true
		a.stopLoop = dom.StartLoop(func() {
			a.Step()
		})
	}
	return func() {
		a.Close()
	}
}

// Close halts the animation loop (if running), unregisters all DOM event listeners, and releases
// GPU and offscreen Canvas2D resources owned by App.
func (a *App) Close() {
	if a.closed {
		return
	}
	a.closed = true
	if a.stopLoop != nil {
		a.stopLoop()
		a.stopLoop = nil
	}
	for _, fn := range a.stopFns {
		if fn != nil {
			fn()
		}
	}
	a.stopFns = nil
	if a.cmd != nil && a.gl != nil {
		a.cmd.Reset()
		a.renderer.Destroy(a.cmd)
		a.atlas.Destroy(a.gl, a.cmd)
		a.cmd.Flush(a.gl)
	}
}
