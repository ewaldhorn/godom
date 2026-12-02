# Developer Guide — godom

Welcome to the `godom` developer guide! This document covers the package architecture, API reference details, and workflow for building, running, and testing the library.

> **Audience note:** This guide is primarily aimed at **contributors** to this repository and developers who want a deeper understanding of the internals. If you just want to use `godom` in your own project, start with [README.md](README.md) for installation, basic usage, and compilation instructions.

---

## Technical Overview

`godom` is a pure Go package with no external dependencies that wraps the browser DOM, Canvas 2D, and WebGL2 APIs alongside a hybrid GPU UI layer, designed to avoid per frame allocations.
- **Target**: `GOOS=js GOARCH=wasm`
- **Compiler**: Go 1.27 or later
- **Bridge Layer**: `syscall/js` (standard library)

---

## Keeping the Program Alive (`select {}`)

When Go compiles to WebAssembly, the runtime exits as soon as `main()` returns — this tears down all event listeners, animation callbacks, and goroutines. To prevent this, block the main goroutine indefinitely:

```go
func main() {
    dom.Init()
    // ... set up your UI and event handlers ...
    select {} // block forever; keeps WASM runtime and all callbacks alive
}
```

This is a standard pattern for Go WASM programs. Without it, any event handlers or `requestAnimationFrame` callbacks registered after `main()` returns will be silently dropped.

---

## Codebase Architecture & Packages

### 1. `dom`

The [`dom`](dom/dom.go) package manages global reference handles to JS objects (e.g. `document`, `body`, `head`) and provides simple wrapper functions for DOM CRUD operations, visibility (`Hide`/`Show`), events (`AddEventListener`), and focus handling.

#### The `Handle` type

`dom.Handle` is the core bridge type used throughout `godom`. It is a thin wrapper around `js.Value` and represents a live reference to any JavaScript object in the browser:

```go
type Handle js.Value
```

Key methods on `Handle`:

| Method | Description |
|---|---|
| `IsValid() bool` | Returns `true` if the handle is non-null and non-undefined |
| `Get(key string) string` | Reads a JS property as a string; returns `""` if the property is undefined or null |
| `Set(key string, value any)` | Writes an arbitrary value to a JS property |
| `SetInnerText(text string)` | Sets `innerText` on the element |
| `SetInnerHTML(html string)` | Sets `innerHTML` on the element |
| `AddClassTo(class string)` | Adds a CSS class via `classList.add` |
| `RemoveClassFrom(class string)` | Removes a CSS class via `classList.remove` |
| `ReplaceClasses(classes []string)` | Replaces all classes on the element |
| `On(event string, fn func()) (off func())` | Registers a plain Go callback on the handle and returns a removal function |
| `OnEvent(event string, fn func(Event)) (off func())` | Registers a Go callback receiving an `Event` wrapper and returns a removal function |
| `OnClick(fn func()) (off func())` | Shorthand for `On("click", fn)` |

`Handle` is the glue between the `html` and `dom` packages — `html.Element.Build()` returns a `Handle`, and `html.Element.Child()` / `AppendTo()` both accept one.

#### Notable standalone functions

**Element lookup & creation**

| Function | Description |
|---|---|
| `GetElementByID(id string) Handle` | Looks up an element; returns `Invalid` if not found |
| `CreateElement(tag string) Handle` | Creates a new element of the given tag |
| `WrapElementWithNewDiv(element Handle, classes []string) Handle` | Wraps an existing element in a new `<div>` with the given CSS classes |

**DOM tree manipulation**

| Function | Description |
|---|---|
| `AddElementTo(target, elem Handle)` | Appends a child element to a target element |
| `AddToBody(elem Handle)` | Appends an element directly to `document.body` |
| `RemoveAllChildElementsFrom(target Handle)` | Removes all children from an element |

**Visibility & focus**

| Function | Description |
|---|---|
| `Hide(id string)` | Sets `display: none` on the element with the given ID |
| `Show(id string)` | Sets `display: block` on the element with the given ID |
| `SetFocus(id string)` | Calls `focus()` on the element with the given ID |

**Property access (by ID)**

| Function | Description |
|---|---|
| `GetString(elemID, key string) string` | Reads a string property from an element by ID; returns `""` if the element or the property is missing |
| `SetValue(elemID, key, value string)` | Writes a string property on an element by ID |

**CSS classes (by ID)**

| Function | Description |
|---|---|
| `AddClass(elemID, class string)` | Adds a CSS class to an element looked up by ID |
| `RemoveClass(elemID, class string)` | Removes a CSS class from an element looked up by ID |
| `AddNewStyleElement(css string)` | Injects a `<style>` block with raw CSS into `<head>` at runtime |

**Events**

| Function | Description |
|---|---|
| `OnByID(id, event string, fn func()) (off func())` | Registers a Go callback on an element looked up by ID |
| `OnEventByID(id, event string, fn func(Event)) (off func())` | Registers a Go callback receiving `Event` on an element looked up by ID |
| `OnClickByID(id string, fn func()) (off func())` | Registers a `"click"` Go callback on an element looked up by ID |
| `AddEventListener(elem Handle, event string, cb js.Value)` | Registers a raw `js.Value` event listener on a handle |
| `AddEventListenerByID(id, event string, cb js.Value)` | Registers a raw `js.Value` event listener on an element looked up by ID |

**Logging & dialogs**

| Function | Description |
|---|---|
| `Log(messages ...string)` | Logs messages to the browser developer console |
| `Alert(msg string)` | Shows a browser alert dialog |

**Animation**

| Function | Description |
|---|---|
| `StartLoop(fn func()) (stop func())` | Drives a 60 FPS render loop via `requestAnimationFrame` using a plain Go callback |
| `StartAnimationLoop(cb js.Value) (stop func())` | Drives a 60 FPS render loop via `requestAnimationFrame` using a raw `js.Value` callback |

**WebGL2 & HiDPI**

| Function | Description |
|---|---|
| `DefaultWebGLContextOptions() WebGLContextOptions` | Returns default WebGL2 context attributes (`Alpha`, `Antialias`, `Depth`, `PremultipliedAlpha`) |
| `CanvasGetWebGL2Context(canvas Handle, opts ...WebGLContextOptions) Handle` | Acquires a `"webgl2"` rendering context, returning `Invalid` if unavailable |
| `DevicePixelRatio() float64` | Returns `window.devicePixelRatio`, defaulting to `1.0` |
| `CanvasResizeToDisplaySize(canvas Handle) (width, height int, resized bool)` | Resizes a canvas backing bitmap to match its CSS dimensions scaled by DPR |

#### `Context2D`

`dom` also exports a `Context2D` struct that wraps the HTML5 canvas 2D rendering context for direct JS canvas API calls:

```go
type Context2D struct {
    Ctx Handle
}
```

Methods on `Context2D`:

| Method | Description |
|---|---|
| `BeginPath()` | Calls `beginPath()` on the context |
| `Fill()` | Fills the current path |
| `Arc(x, y, radius, startAngle, endAngle float64, ccw bool)` | Draws a circular arc |
| `FillStyle(style string)` | Sets the `fillStyle` property |

Obtain a `Context2D` from a `canvas.Canvas` instance via `canvas.GetContext2D()`.

---

### 2. `html`

The [`html`](html/html.go) package implements a fluent tag builder around the `Element` struct. It provides chainable tag constructors for most common HTML elements (e.g., `Div()`, `Span()`, `Button()`, `Table()`). For a tag without a named constructor, use `html.Init(tag)` directly.

Chainable methods on `Element`:

| Method | Description |
|---|---|
| `.ID(val string)` | Sets the element's `id` attribute |
| `.Class(val string)` | Adds a CSS class name |
| `.Text(val string)` | Sets `innerText` |
| `.HTML(val string)` | Sets `innerHTML` |
| `.Attr(key, val string)` | Sets an arbitrary attribute |
| `.Child(childHandle dom.Handle)` | Appends a child element (accepts the result of `.Build()`) |
| `.AppendTo(parent dom.Handle)` | Appends this element to a parent handle |
| `.OnClick(fn func())` | Registers a plain Go `"click"` listener |
| `.OnEvent(event string, fn func(dom.Event))` | Registers a Go listener receiving `dom.Event` |
| `.On(event string, cb js.Value)` | Registers a raw `js.Value` event listener |
| `.Build()` | Returns the underlying `dom.Handle` |

---

### 3. `canvas`

The [`canvas`](canvas/canvas.go) package is built for fast rendering loops.
- Avoids garbage collector overhead by pre-allocating JS objects (`Uint8ClampedArray`, `ImageData`).
- Provides drawing routines implemented in Go (Bresenham line and circle algorithms, rectangles, triangles, and pixel manipulation).
- Double-buffered updates: draw to the `pixels []byte` slice you passed into `NewCanvas`, then call `.Render()` to blit changes to JavaScript in one shot.

#### `Point`

Many drawing methods accept a `Point` struct instead of raw coordinates:

```go
type Point struct {
    X, Y int32
}
```

#### Drawing primitives

Each primitive has two forms:
- A **plain** form that uses the currently active colour set via `SetColour`.
- A **`Colour*`** form that accepts a `colour.Colour` argument, letting you pass a colour inline without a separate `SetColour` call.

| Plain | Colour variant | Description |
|---|---|---|
| `PutPixel(x, y int32)` | `ColourPutPixel(x, y int32, col Colour)` | Draw a single pixel |
| `GetPixel(x, y int32) (Colour, bool)` | — | Read a pixel's colour; `false` if out of bounds |
| `Line(x1, y1, x2, y2 int32)` | `ColourLine(...)` | Bresenham line |
| `LinePoint(p1, p2 Point)` | `ColourLinePoint(...)` | Line between two `Point` values |
| `Circle(midX, midY, radius int32)` | `ColourCircle(...)` | Outline circle |
| `FilledCircle(midX, midY, radius int32)` | `ColourFilledCircle(...)` | Filled circle |
| `BorderCircle(midX, midY, radius, borderWidth int32)` | `ColourBorderCircle(...)` | Ring / annulus |
| `Rectangle(xStart, yStart, w, h, thickness int32)` | `ColourRectangle(...)` | Outline rectangle |
| `FilledRectangle(xStart, yStart, w, h int32)` | `ColourFilledRectangle(...)` | Filled rectangle |
| `Triangle(p1, p2, p3 Point)` | — | Wireframe triangle |

Other key methods:

| Method | Description |
|---|---|
| `NewCanvas(width, height int, pixels []byte, parentID string) *Canvas` | Creates and attaches a canvas to the DOM element with the given ID |
| `NewOffscreenCanvas(width, height int, pixels []byte) *Canvas` | Creates a pixel-buffer-only canvas with no DOM attachment; `Render()` is a no-op. Useful for tests and benchmarks. |
| `Width() int` | Returns the canvas width in pixels |
| `Height() int` | Returns the canvas height in pixels |
| `Pixels() []byte` | Returns the pixel buffer slice (shared reference — writes are reflected immediately) |
| `CanvasHandle() dom.Handle` | Returns the DOM handle for the underlying `<canvas>` element |
| `ClearScreen(col colour.Colour)` | Fills the entire pixel buffer with one colour via exponential copy doubling (O(log n) passes, O(n) total bytes copied) |
| `SetColour(col colour.Colour)` | Sets the active drawing colour |
| `GetColour() colour.Colour` | Returns the active drawing colour |
| `Render()` | Blits the pixel buffer to JavaScript via `CopyBytesToJS` + `putImageData`; no-op on an offscreen canvas |
| `GetContext2D() dom.Context2D` | Returns a `Context2D` wrapper for the underlying JS canvas context |

---

### 4. `colour`

The [`colour`](colour/colour.go) package provides standard RGBA structures, color constants, grayscale conversion, and a seedable Xorshift64 PRNG to generate random colors without external imports.

```go
type Colour struct {
    R, G, B, A uint8
}
```

Predefined constants: `White`, `Black`, `Empty` (fully transparent).

| Function / Method | Description |
|---|---|
| `IsEmpty() bool` | Returns `true` if all RGBA components are zero (fully transparent) |
| `ConvertToGrayscale()` | Converts the colour in-place to grayscale using luminance weighting (`0.299R + 0.587G + 0.114B`) |
| `RandomColour() Colour` | Returns a random fully-opaque colour |
| `Seed(s uint64)` | Re-seeds the PRNG; a zero value is silently ignored |

---

### 5. `sound`

The [`sound`](sound/sound.go) package synthesizes audio samples in memory for playback in the browser.

| Function | Description |
|---|---|
| `FillClick(buf []float32)` | Fills a buffer with a 50ms triangle-wave click (2kHz→600Hz sweep with exponential decay) |

The sample rate constant `sound.SampleRate` is `44100.0`. Allocate a `[]float32` of the desired length, call `FillClick`, then hand the buffer to the Web Audio API from JavaScript.

---

### 6. `canvas_cmd`

The [`canvas_cmd`](canvas_cmd/canvas_cmd.go) package records full frame Canvas2D operations into a fixed capacity 1 MiB byte arena (`Buffer`) and replays them in JS with a single call to `domCanvasCmdFlush` in `docs/app.js`.

| Method | Description |
|---|---|
| `NewBuffer() *Buffer` | Allocates a reusable 1 MiB command arena |
| `Reset()` | Rewinds the buffer, `OpCount()`, and `Overflowed()` flag at frame start |
| `OpCount() int` / `Overflowed() bool` | Reports recorded command count and whether capacity was exceeded |
| `Flush(ctx dom.Handle)` | Copies recorded bytes to JS and replays them onto `ctx` (no op if empty or overflowed) |
| `BakeBegin` / `BakeEnd` / `DrawSprite` | Renders static artwork once into offscreen sprite canvases and blits them cheaply each frame |

---

### 7. `webgl`, `webgl/glmath`, `webgl/quads`, and `webgl/atlas`

#### `webgl`

The [`webgl`](webgl/buffer.go) package provides a standalone batched WebGL2 command buffer with an embedded JS dispatcher ([`dispatcher.js`](webgl/dispatcher.js)) and per context `WeakMap` resource tables.

* **Strongly typed handles ([`handles.go`](webgl/handles.go))**: `BufferID`, `VertexArrayID`, `ProgramID`, `TextureID`, `FramebufferID`, `RenderbufferID`, `UniformID`, `CanvasSourceID`.
* **Context & synchronous setup ([`context.go`](webgl/context.go))**: `NewContext(gl dom.Handle)` installs the embedded JS dispatcher automatically (apps with strict CSP headers can also include `webgl/dispatcher.js` via `<script>`). `CompileProgram(vertSrc, fragSrc)` compiles, detaches, and links shaders synchronously and returns full shader or program info logs on failure. `RegisterSource(src)` registers a DOM canvas, image, or video handle for batched texture uploads, and `GetUniformBlockIndex(prog, name)` resolves UBO block indices for `UniformBlockBinding`.
* **Async image textures ([`texture.go`](webgl/texture.go))**: `LoadImageTexture(src, opts, onReady)` immediately binds a 1x1 white placeholder texture (preserving existing GL texture and unpack flip state) so draw calls remain valid while the browser `Image` loads, then uploads the decoded image via `RegisterSource` and `TexImage2DSource`, applies `TextureOptions` filtering and wrapping, and optionally generates mipmaps.
* **3D math ([`webgl/glmath`](webgl/glmath/glmath.go))**: Standalone `float32` vectors (`Vec2`, `Vec3`, `Vec4`) and column major `Mat4` transforms, `Perspective`, `Ortho`, `Ortho2D`, and `LookAt` matrices matching `UniformMatrix4fv`.
* **Command arena ([`buffer.go`](webgl/buffer.go))**: `NewCommandBuffer(capacity ...int)` defaults to 2 MiB (`DefaultCapacity`), short circuits cleanly on overflow (emitting a console warning when `ctx.Debug()` is true), supports `BufferSubDataFloats`/`BufferSubDataU16`/`BufferSubDataU32`, and caches both the persistent JS `Uint8Array` transfer buffer and dispatcher handle across `Flush(ctx)` calls so frames submit without per frame allocations.

#### `webgl/quads`

The [`webgl/quads`](webgl/quads/quads.go) package layers a unified GLSL ES 3.00 instanced signed distance field renderer (`Renderer`) over `webgl`. Each `QuadInstance` is 96 bytes (`24` `float32` fields) and supports solid rounded boxes with Porter Duff composited borders (`ModeSolid`), alpha tinted text masks (`ModeTextMask`), RGBA textured quads (`ModeTexture`), directional blurred drop shadows (`ModeShadow`), rounded cap capsule lines and circles (`ModeLine`, `AddLine`, `AddCircle`), nested per instance clipping (`PushClip` / `PopClip`), automatic GPU buffer growth, and `Destroy(cmd)` cleanup.

#### `webgl/atlas`

The [`webgl/atlas`](webgl/atlas/atlas.go) package rasterizes glyphs and text runs on demand into an offscreen Canvas2D surface clipped per cell using native browser font shaping, shelf packs them into an RGBA8 atlas texture, emits a `TexSubImage2DSource` upload via `UploadIfDirty(cmd)` whenever new glyphs are cached (`EnsureGlyph`, `MeasureTextRun`, `EnsureText`, `ResetIfFull`), and frees resources via `Destroy(gl, cmd)`.

---

### 8. `ui`

The [`ui`](ui/tree.go) package builds a hybrid retained state and immediate mode layout layer reusing a flat arena on top of `webgl/quads` and `webgl/atlas`.

* **Reusable arena, themes, and custom components ([`tree.go`](ui/tree.go), [`theme.go`](ui/theme.go))**: `Frame` holds a flat `[]Node` slice cleared and rewound each rendered frame (`Reset()`). Value type `View` builders, `Component` structs mounted via `f.Mount(c)`, `Theme` presets (`DarkTheme`, `LightTheme`), responsive queries (`ViewportW`, `ViewportH`, `Breakpoint`: `BreakpointCompact` < 640px, `BreakpointMedium` 640px..1023px, `BreakpointWide` >= 1024px), `FlexWrap()` multi line horizontal containers, floating `f.Overlay(v)` layers positioned via `.Pos(x, y)`, and custom `.OnPaint(func(PaintContext))` callbacks mutate and render cleanly.
* **Two pass layout, focus, and hit testing ([`layout.go`](ui/layout.go))**: `Layout` runs bottom up intrinsic measurement followed by recursive wrapped text and `FlexWrap` row sizing, Flexbox placement, and overlay layout. `HitTest`, `UpdateHover`, `DispatchClick`, `DispatchWheel`, `StartDrag`, `DispatchDrag`, `CycleFocus`, and `DispatchKey` route pointer, local `.OnClickAt` / `.OnPointerMove` / `.OnPointerLeave`, wheel, drag, and keyboard events across overlays first and then the main tree while respecting `Clip` bounds and scroll offsets.
* **Dirty tracked lifecycle, touch support, and mobile keyboard bridge ([`app.go`](ui/app.go))**: `NewApp(canvas, renderFn)` configures `touch-action: none` on the canvas, wires unified Pointer Events (`pointerdown`, `pointermove`, `pointerleave`, `pointerup`, `pointercancel`) supporting slider drag, vertical touch pan scrolling inside `BindScroll` areas (suppressing accidental taps during swipes), and chart touch scrubbing, attaches an offscreen DOM `<input>` bridge so mobile soft keyboards drive focused `TextInput` fields cleanly, and handles desktop keyboard shortcuts (`Tab`, `Shift+Tab`, `Escape`) and resize events inside `dom.StartLoop`. Clean idle frames skip layout, vertex generation, and WebGL2 flush completely; `Close()` removes listeners, tears down the hidden input element, and destroys GPU/atlas resources.

---

### 9. `ui/components`

The [`ui/components`](ui/components/button.go) package provides standard themed widgets built exclusively on public `ui` APIs (so custom user components enjoy identical capabilities):

* **Display & actions ([`button.go`](ui/components/button.go), [`card.go`](ui/components/card.go))**: `Button` (`VariantPrimary`, `VariantSecondary`, `VariantGhost`, `VariantDanger`), `Badge`, `Divider`, `Card`, `StatCard`, and `ProgressBar`.
* **Forms & overlays ([`controls.go`](ui/components/controls.go))**: `Checkbox`, `InputField`, `Tabs`, `Select` (dropdown menu via `Overlay` + `ClampToViewport`), and `Modal` (centered dialog over dimmed backdrop).
* **Interactive charts ([`chart.go`](ui/components/chart.go))**: `LineChart` and `BarChart` (`NewLineChart`, `NewBarChart`) rendered via `OnPaint` and `ModeLine` strokes with hover crosshairs, click selection, and inline value readouts.

#### Authoring Custom UI Components & Best Practices

Any plain Go function returning `ui.View` (stateless component) or Go struct implementing `ui.Component` (`Render(f *ui.Frame) ui.View`, stateful component) integrates seamlessly with layout, clipping, theming, overlays, and single flush WebGL2 rendering.

**Stateless function component:**
```go
func PillButton(f *ui.Frame, label string, onClick func()) ui.View {
    th := f.Theme()
    return f.Button(label).
        Font(th.FontBold).
        Color(th.OnAccent).
        Bg(th.Accent).HoverBg(th.AccentHover).
        Radius(999).
        OnClick(onClick)
}
```

**Stateful component with custom GPU drawing (`OnPaint`) and local input (`OnClickAt`):**
```go
type SparkMeter struct {
    Value    float32
    OnChange func(float32)
}

func (m *SparkMeter) Render(f *ui.Frame) ui.View {
    th := f.Theme()
    v := f.Div().Size(140, 28).Radius(th.Radius).Bg(th.SurfaceAlt).
        OnPaint(func(ctx ui.PaintContext) {
            ctx.DrawLine(8, ctx.H*0.5, ctx.W-8, ctx.H*0.5, 4, th.Border)
            ctx.DrawLine(8, ctx.H*0.5, 8+(ctx.W-16)*m.Value, ctx.H*0.5, 4, th.Accent)
        })
    if m.OnChange != nil {
        v.OnClickAt(func(lx, _ float32) {
            if n := f.NodeAt(v.ID()); n != nil && n.OutW > 16 {
                m.OnChange(min(max((lx-8)/(n.OutW-16), 0), 1))
            }
        })
    }
    return v
}
```

**Best practices:**
* **Keep state in your own Go structs**: Store persistent values (`Select`, `LineChart`, `Modal`, form state) outside `renderFn` and mutate them in callbacks (`OnClick`, `OnClickAt`, `OnKey`); `App.Step()` skips idle frames automatically until an input event or `MarkDirty()` triggers a rebuild.
* **Read styles from `f.Theme()`**: Default colors, border radii, and fonts to `f.Theme()` tokens (`Surface`, `Border`, `Text`, `Accent`, `FontBody`) so custom widgets switch cleanly between `DarkTheme()` and `LightTheme()` via `app.SetTheme(...)`.
* **Read post layout bounds inside event handlers via `f.NodeAt(view.ID())`**: Event handlers fire on the already laid out `Frame`. Look up `n.OutW` and `n.OutH` via `f.NodeAt(view.ID())` instead of caching widths only during `OnPaint`, so clicks on frame 1 or after window resizes use exact bounds.
* **Keep overlays clean and viewport safe**: Use `f.Overlay(v)` for dropdowns, tooltips, and dialogs so they escape parent `.Clip()` containers, combine `.Pos(x, y).ClampToViewport()` for anchored menus, and return `ui.View{}` from overlay only components (such as `Modal.Render`) so they never allocate stray nodes in layout containers.
* **Use `PaintContext` local coordinates and `ModeLine` strokes**: Draw shapes inside `.OnPaint` using local coordinates relative to `(ctx.X, ctx.Y)`. `DrawLine` and `DrawCircle` render inside the exact same instanced draw call as boxes and text.
* **Assign unique, stable `FocusKey` strings and call `app.Close()` on teardown**: Stable `FocusKey` values preserve focus and pointer dragging across UI rebuilds; calling `app.Close()` removes DOM listeners, cleans up the hidden mobile keyboard `<input>`, and frees GPU/atlas resources cleanly.
* **Design for touch and responsive viewports**: Use `f.Breakpoint()` and `f.ViewportW()` to stack wide rows into columns on compact phones (< 640px), clamp floating overlay widths (`Select`, `Modal`) to `f.ViewportW()`, apply `.FlexWrap()` to chip or button bars, give interactive touch targets at least `40px` of height on `BreakpointCompact`, and wrap tall forms inside `.BindScroll(&scrollY)` so smaller viewports can swipe scroll cleanly.
* **Test components without a browser**: Because `ui.Frame.Layout`, `SetViewport`, `UpdateHover`, `DispatchClick`, `DispatchKey`, and `CycleFocus` run purely on the arena, unit test custom components across desktop and compact phone viewports directly in Go with a simple `TextMeasurer` mock.

---

## Development Workflow

### Compiling the Demo
To compile the WebAssembly module:
```bash
./build.sh
```
This copies the required JS bridge (`wasm_exec.js`) and outputs the compiled binary to `docs/godom.wasm`.

### Running Locally
To launch a development server and try the included synthwave physics and sequencer demo:
```bash
./run.sh
```
Then open your browser and navigate to `http://localhost:9000`.

---

## Testing & Benchmarks

### Running Unit Tests
Since this library interacts directly with WebAssembly globals, tests must run under a WebAssembly environment (using Node.js).
Run the test runner:
```bash
./test.sh
```
The script locates `wasm_exec_node.js` inside your `GOROOT` and runs Go tests under `GOOS=js GOARCH=wasm`.

#### How Mocks Work
Because Node.js does not natively have browser DOM APIs, packages like `dom`, `canvas`, and `html` bootstrap minimal JS DOM mocks inside `init()` in their respective `*_test.go` files:
- Mocks simulate `document.createElement`, `classList`, `appendChild`, and event listeners in a minimal JS environment.
- At the end of asynchronous tests (e.g. `TestAnimationLoop`), remember to clean up timers/callbacks (e.g., setting `stopRAF = true`) to avoid memory leaks or panics.

### Running Benchmarks

Use the provided script from the project root (it handles the `wasm_exec_node.js` path differences between Go versions automatically):

```bash
./run_benchmarks.sh
```

Or run the command manually:

```bash
GOOS=js GOARCH=wasm go test -exec="node $(go env GOROOT)/lib/wasm/wasm_exec_node.js" -bench=. -benchmem ./benchmarks/...
```

**Command flags explained:**
- `GOOS=js GOARCH=wasm` — targets the WebAssembly runtime
- `-exec="node ..."` — uses Node.js + the Go WASM wrapper to execute the compiled test binary
- `-bench=.` — runs all benchmarks
- `-benchmem` — includes memory allocation statistics in the output

#### ClearScreen benchmark results

Clearing a `1920×1080` pixel buffer:

| Approach | Time/op | Notes |
|---|---|---|
| Naive byte-by-byte loop | ~3.45 ms | Sets each RGBA pixel individually |
| Optimised exponential copy | ~0.15 ms | **~22× faster** — used in `ClearScreen()` |

#### WebGL2 batching benchmark results

Issuing 100 WebGL2 operations per frame against a mock `WebGL2RenderingContext`:

| Approach | Time/op | Allocs/op | Notes |
|---|---|---|---|
| Direct `syscall/js` calls (`BenchmarkWebGLDirectCalls`) | ~39.3 µs | 0 | 100 individual WASM to JS crossings |
| Batched `webgl.CommandBuffer` (`BenchmarkWebGLBatchedCmd`) | ~5.5 µs | 1 | **~7× faster** using 1 crossing and a reused JS `Uint8Array` |

Results will vary by CPU and Node.js version. These were captured on a standard developer laptop under Node.js with WASM.

#### Adding your own benchmarks

Add a `_test.go` file to the `benchmarks/` package following the standard Go benchmark signature:

```go
func BenchmarkMyOperation(b *testing.B) {
    // setup ...
    for b.Loop() {
        // operation under test
    }
}
```

Then run `./run_benchmarks.sh` to include it.
