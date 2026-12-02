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

	mouseX              float32
	mouseY              float32
	hasMouse            bool
	focusedKey          string
	dragNodeID          int
	dragKey             string
	lastCursor          string
	activePointerID     int
	pointerDown         bool
	pointerIsTouch      bool
	panStartX           float32
	panStartY           float32
	panLastY            float32
	panScrolling        bool
	pendingTap          bool
	pendingTapX         float32
	pendingTapY         float32
	hiddenInput         dom.Handle
	lastKeyWasBackspace bool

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
	a.syncHiddenInputFocus(key)
}

func (a *App) syncHiddenInputFocus(key string) {
	if !a.hiddenInput.IsValid() {
		return
	}
	inp := js.Value(a.hiddenInput)
	if !inp.Truthy() {
		return
	}
	if key != "" && a.frame != nil && a.frame.IsTextInputKey(key) {
		if inp.Get("focus").Type() == js.TypeFunction {
			inp.Call("focus")
		}
		return
	}
	if inp.Get("blur").Type() == js.TypeFunction {
		inp.Call("blur")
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

func eventPointerInfo(e dom.Event) (pointerID int, pointerType string) {
	pointerType = "mouse"
	raw := e.Raw()
	if !raw.Truthy() {
		return 0, pointerType
	}
	if raw.Get("pointerId").Type() == js.TypeNumber {
		pointerID = raw.Get("pointerId").Int()
	}
	if raw.Get("pointerType").Type() == js.TypeString {
		if pt := raw.Get("pointerType").String(); pt != "" {
			pointerType = pt
		}
	}
	return pointerID, pointerType
}

func (a *App) eventLocalCoords(e dom.Event) (float32, float32) {
	raw := e.Raw()
	cv := js.Value(a.canvas)
	if raw.Truthy() && raw.Get("clientX").Type() == js.TypeNumber && raw.Get("clientY").Type() == js.TypeNumber &&
		cv.Truthy() && cv.Get("getBoundingClientRect").Type() == js.TypeFunction {
		rect := cv.Call("getBoundingClientRect")
		if rect.Truthy() {
			return float32(float64(e.ClientX()) - rect.Get("left").Float()),
				float32(float64(e.ClientY()) - rect.Get("top").Float())
		}
	}
	return float32(e.OffsetX()), float32(e.OffsetY())
}

func (a *App) finishPointer(e dom.Event, cancelled bool) {
	if !a.pointerDown {
		return
	}
	pointerID, _ := eventPointerInfo(e)
	if pointerID != a.activePointerID {
		return
	}

	wasDrag := a.dragNodeID >= 0
	wasTouch := a.pointerIsTouch
	doTap := !cancelled && a.pendingTap && !a.panScrolling && !wasDrag
	tapX, tapY := a.pendingTapX, a.pendingTapY

	a.pointerDown = false
	a.activePointerID = -1
	a.pointerIsTouch = false
	a.panScrolling = false
	a.pendingTap = false
	a.dragNodeID = -1
	a.dragKey = ""

	if doTap {
		if a.frame.DispatchClick(tapX, tapY) {
			a.MarkDirty()
		}
	}

	if wasTouch {
		changed, _ := a.frame.UpdateHover(-1, -1)
		a.setCursor("default")
		if changed {
			a.MarkDirty()
		}
		return
	}
	if wasDrag {
		if a.hasMouse {
			changed, _ := a.frame.UpdateHover(a.mouseX, a.mouseY)
			a.setCursor(a.frame.CursorAt(a.mouseX, a.mouseY))
			if changed {
				a.MarkDirty()
			}
		} else {
			a.frame.UpdateHover(-1, -1)
			a.setCursor("default")
		}
	}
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
		canvas:          canvas,
		gl:              gl,
		cmd:             cmd,
		renderer:        renderer,
		atlas:           textAtlas,
		frame:           NewFrame(),
		theme:           theme,
		clearColor:      theme.Background,
		renderFn:        renderFn,
		dirty:           true,
		dragNodeID:      -1,
		activePointerID: -1,
		stopFns:         make([]func(), 0, 10),
	}

	if st := js.Value(canvas).Get("style"); st.Truthy() {
		st.Set("touchAction", "none")
	}

	if dom.Document.IsValid() {
		doc := js.Value(dom.Document)
		if doc.Truthy() && doc.Get("createElement").Type() == js.TypeFunction {
			body := doc.Get("body")
			if body.Truthy() && body.Get("appendChild").Type() == js.TypeFunction {
				inp := doc.Call("createElement", "input")
				if inp.Truthy() {
					inp.Set("type", "text")
					inp.Set("autocomplete", "off")
					inp.Set("autocapitalize", "off")
					inp.Set("spellcheck", false)
					inp.Set("tabIndex", -1)
					if st := inp.Get("style"); st.Truthy() {
						st.Set("position", "fixed")
						st.Set("left", "-9999px")
						st.Set("top", "0px")
						st.Set("width", "1px")
						st.Set("height", "1px")
						st.Set("opacity", "0")
						st.Set("fontSize", "16px")
						st.Set("pointerEvents", "none")
					}
					body.Call("appendChild", inp)
					app.hiddenInput = dom.Handle(inp)
					app.stopFns = append(app.stopFns, app.hiddenInput.OnEvent("input", func(e dom.Event) {
						if app.focusedKey == "" {
							inp.Set("value", "")
							return
						}
						val := inp.Get("value").String()
						inp.Set("value", "")
						if val != "" {
							for _, r := range val {
								app.frame.DispatchKey(app.focusedKey, string(r))
							}
							app.lastKeyWasBackspace = false
							app.MarkDirty()
							return
						}
						raw := e.Raw()
						if raw.Truthy() && raw.Get("inputType").Type() == js.TypeString && raw.Get("inputType").String() == "deleteContentBackward" {
							if app.lastKeyWasBackspace {
								app.lastKeyWasBackspace = false
								return
							}
							if app.frame.DispatchKey(app.focusedKey, "Backspace") {
								app.MarkDirty()
							}
						}
					}))
				}
			}
		}
	}

	app.stopFns = append(app.stopFns,
		canvas.OnEvent("pointermove", func(e dom.Event) {
			if app.pointerDown {
				return
			}
			_, pointerType := eventPointerInfo(e)
			if pointerType == "touch" {
				return
			}
			app.mouseX, app.mouseY = app.eventLocalCoords(e)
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
		canvas.OnEvent("pointerleave", func(e dom.Event) {
			app.hasMouse = false
			if app.dragNodeID >= 0 || app.panScrolling {
				return
			}
			changed, _ := app.frame.UpdateHover(-1, -1)
			app.setCursor("default")
			if changed {
				app.MarkDirty()
			}
		}),
		canvas.OnEvent("pointerdown", func(e dom.Event) {
			pointerID, pointerType := eventPointerInfo(e)
			if pointerType == "mouse" && e.Button() != 0 {
				return
			}
			if app.pointerDown && app.activePointerID != pointerID {
				return
			}
			x, y := app.eventLocalCoords(e)
			app.mouseX = x
			app.mouseY = y
			app.hasMouse = pointerType != "touch"

			nextFocus := app.frame.FocusTargetAt(x, y)
			if nextFocus != app.focusedKey {
				app.syncFocus(nextFocus)
				app.MarkDirty()
			} else if nextFocus != "" {
				app.syncHiddenInputFocus(nextFocus)
			}

			app.pointerDown = true
			app.activePointerID = pointerID
			app.pointerIsTouch = pointerType == "touch"
			app.panScrolling = false
			app.pendingTap = false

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

			if app.pointerIsTouch {
				app.panStartX = x
				app.panStartY = y
				app.panLastY = y
				app.pendingTap = true
				app.pendingTapX = x
				app.pendingTapY = y
				if changed, _ := app.frame.UpdateHover(x, y); changed {
					app.MarkDirty()
				}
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
			x, y := app.eventLocalCoords(e)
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
			dom.Window.OnEvent("pointermove", func(e dom.Event) {
				if !app.pointerDown {
					return
				}
				pointerID, _ := eventPointerInfo(e)
				if pointerID != app.activePointerID {
					return
				}
				cx, cy := app.eventLocalCoords(e)
				app.mouseX = cx
				app.mouseY = cy

				if app.dragNodeID >= 0 {
					if id := app.activeDragNodeID(); id >= 0 {
						if app.frame.DispatchDrag(id, cx, cy) {
							app.MarkDirty()
						}
					}
					return
				}

				if app.pointerIsTouch {
					dx := cx - app.panStartX
					dy := cy - app.panStartY
					distSq := dx*dx + dy*dy
					if !app.panScrolling {
						if distSq >= 64 {
							absDX := dx
							if absDX < 0 {
								absDX = -absDX
							}
							absDY := dy
							if absDY < 0 {
								absDY = -absDY
							}
							if absDY >= absDX && app.frame.HasScrollTargetAt(app.panStartX, app.panStartY) {
								app.panScrolling = true
								app.pendingTap = false
								app.frame.UpdateHover(-1, -1)
								deltaY := app.panStartY - cy
								app.panLastY = cy
								if app.frame.DispatchWheel(app.panStartX, app.panStartY, deltaY) {
									app.MarkDirty()
								}
								return
							}
							if distSq >= 196 {
								app.pendingTap = false
							}
						}
						if changed, _ := app.frame.UpdateHover(cx, cy); changed {
							app.MarkDirty()
						}
						return
					}
					deltaY := app.panLastY - cy
					app.panLastY = cy
					if deltaY != 0 && app.frame.DispatchWheel(app.panStartX, app.panStartY, deltaY) {
						app.MarkDirty()
					}
				}
			}),
			dom.Window.OnEvent("pointerup", func(e dom.Event) {
				app.finishPointer(e, false)
			}),
			dom.Window.OnEvent("pointercancel", func(e dom.Event) {
				app.finishPointer(e, true)
			}),
			dom.Window.OnEvent("keydown", func(e dom.Event) {
				raw := e.Raw()
				if raw.Truthy() && (raw.Get("ctrlKey").Bool() || raw.Get("metaKey").Bool()) {
					return
				}
				fromHidden := app.hiddenInput.IsValid() && raw.Truthy() && raw.Get("target").Equal(js.Value(app.hiddenInput))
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
					if fromHidden && key != "Backspace" && key != "Enter" {
						return
					}
					if app.focusedKey == "" {
						return
					}
					if fromHidden && key == "Backspace" {
						app.lastKeyWasBackspace = true
					} else {
						app.lastKeyWasBackspace = false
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

	dpr := dom.DevicePixelRatio()
	cssW := float32(w) / float32(dpr)
	cssH := float32(h) / float32(dpr)
	a.frame.SetViewport(cssW, cssH)

	a.renderFn(a.frame)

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
	if a.hiddenInput.IsValid() {
		inp := js.Value(a.hiddenInput)
		if inp.Truthy() {
			if inp.Get("remove").Type() == js.TypeFunction {
				inp.Call("remove")
			} else if parent := inp.Get("parentNode"); parent.Truthy() && parent.Get("removeChild").Type() == js.TypeFunction {
				parent.Call("removeChild", inp)
			}
		}
		a.hiddenInput = dom.Handle(js.Undefined())
	}
	if a.cmd != nil && a.gl != nil {
		a.cmd.Reset()
		a.renderer.Destroy(a.cmd)
		a.atlas.Destroy(a.gl, a.cmd)
		a.cmd.Flush(a.gl)
	}
}
