// Package atlas rasterizes text runs on an offscreen Canvas2D surface and uploads them to a
// WebGL2 texture atlas with zero external font shaping dependencies.
package atlas

import (
	"math"
	"syscall/js"

	"github.com/ewaldhorn/godom/dom"
	"github.com/ewaldhorn/godom/webgl"
)

// DefaultSize is the default square dimension in pixels for an offscreen glyph atlas.
const DefaultSize = 1024

const defaultPadding = 2

// Key uniquely identifies a cached text run by font, string content, and scaled DPR.
type Key struct {
	Font string
	Text string
	DPR  int
}

// Entry stores the packed atlas UV coordinates and logical CSS metrics for a cached string.
type Entry struct {
	U0, V0, U1, V1 float32
	PixelW, PixelH float32
	Width, Height  float32
	Ascent         float32
	Descent        float32
}

// Atlas caches Canvas2D rendered text strings into a shared WebGL2 RGBA8 texture using shelf packing.
type Atlas struct {
	width   int
	height  int
	padding int
	cursorX int
	cursorY int
	shelfH  int

	canvas dom.Handle
	ctx2d  dom.Handle
	srcID  webgl.CanvasSourceID
	tex    webgl.TextureID

	entries map[Key]Entry
	dirty   bool
	full    bool
}

// New allocates an offscreen Canvas2D atlas surface and records WebGL2 texture initialization
// commands into cmd.
func New(gl *webgl.Context, cmd *webgl.CommandBuffer, width, height int) *Atlas {
	if width <= 0 {
		width = DefaultSize
	}
	if height <= 0 {
		height = DefaultSize
	}

	cv := dom.CreateElement("canvas")
	cv.Set("width", width)
	cv.Set("height", height)
	ctx2d := dom.CanvasGetContext(cv)

	tex := gl.AllocTexture()
	srcID := gl.RegisterSource(cv)

	cmd.CreateTexture(tex)
	cmd.BindTexture(webgl.TEXTURE_2D, tex)
	cmd.TexParameteri(webgl.TEXTURE_2D, webgl.TEXTURE_MIN_FILTER, int32(webgl.LINEAR))
	cmd.TexParameteri(webgl.TEXTURE_2D, webgl.TEXTURE_MAG_FILTER, int32(webgl.LINEAR))
	cmd.TexParameteri(webgl.TEXTURE_2D, webgl.TEXTURE_WRAP_S, int32(webgl.CLAMP_TO_EDGE))
	cmd.TexParameteri(webgl.TEXTURE_2D, webgl.TEXTURE_WRAP_T, int32(webgl.CLAMP_TO_EDGE))
	cmd.TexImage2DBytes(webgl.TEXTURE_2D, 0, int32(webgl.RGBA8), int32(width), int32(height), 0, webgl.RGBA, webgl.UNSIGNED_BYTE, nil)

	return &Atlas{
		width:   width,
		height:  height,
		padding: defaultPadding,
		cursorX: defaultPadding,
		cursorY: defaultPadding,
		canvas:  cv,
		ctx2d:   ctx2d,
		srcID:   srcID,
		tex:     tex,
		entries: make(map[Key]Entry, 256),
	}
}

// Texture returns the WebGL2 TextureID backed by this atlas.
func (a *Atlas) Texture() webgl.TextureID { return a.tex }

// Width returns the backing pixel width of the atlas.
func (a *Atlas) Width() int { return a.width }

// Height returns the backing pixel height of the atlas.
func (a *Atlas) Height() int { return a.height }

// Count returns the number of cached entries currently in the atlas.
func (a *Atlas) Count() int { return len(a.entries) }

// Dirty reports whether new glyphs have been drawn since the last UploadIfDirty call.
func (a *Atlas) Dirty() bool { return a.dirty }

// Full reports whether an allocation failed because the atlas ran out of shelf space.
func (a *Atlas) Full() bool { return a.full }

func readMetric(metrics js.Value, name string, fallback float64) float64 {
	v := metrics.Get(name)
	if v.IsUndefined() || v.IsNull() {
		return fallback
	}
	f := v.Float()
	if f <= 0 {
		return fallback
	}
	return f
}

func (a *Atlas) allocRect(w, h int) (x, y int, ok bool) {
	if w+a.padding*2 > a.width || h+a.padding*2 > a.height {
		return 0, 0, false
	}
	if a.cursorX+w+a.padding > a.width {
		a.cursorX = a.padding
		a.cursorY += a.shelfH + a.padding
		a.shelfH = 0
	}
	if a.cursorY+h+a.padding > a.height {
		return 0, 0, false
	}
	x = a.cursorX
	y = a.cursorY
	a.cursorX += w + a.padding
	if h > a.shelfH {
		a.shelfH = h
	}
	return x, y, true
}

// EnsureText returns cached UV coordinates and CSS layout dimensions for (font, text, dpr),
// rasterizing the string onto the offscreen Canvas2D surface on a cache miss.
func (a *Atlas) EnsureText(font, text string, dpr float64) (Entry, bool) {
	if text == "" {
		return Entry{}, true
	}
	dpr = max(dpr, 1.0)
	key := Key{Font: font, Text: text, DPR: int(dpr*100 + 0.5)}
	if e, ok := a.entries[key]; ok {
		return e, true
	}

	c := js.Value(a.ctx2d)
	c.Set("font", font)
	metrics := c.Call("measureText", text)
	cssW := readMetric(metrics, "width", float64(len(text))*8.0)
	ascent := readMetric(metrics, "actualBoundingBoxAscent", 14.0)
	descent := readMetric(metrics, "actualBoundingBoxDescent", 4.0)

	const marginPx = 2
	pw := max(int(math.Ceil(cssW*dpr))+marginPx*2, 1)
	ph := max(int(math.Ceil((ascent+descent)*dpr))+marginPx*2, 1)

	px, py, ok := a.allocRect(pw, ph)
	if !ok {
		a.full = true
		return Entry{}, false
	}

	c.Call("save")
	c.Call("setTransform", dpr, 0, 0, dpr, 0, 0)
	c.Set("font", font)
	c.Set("fillStyle", "#ffffff")
	c.Set("textBaseline", "alphabetic")
	c.Call("fillText", text, float64(px+marginPx)/dpr, float64(py+marginPx)/dpr+ascent)
	c.Call("restore")

	invW := float32(1.0) / float32(a.width)
	invH := float32(1.0) / float32(a.height)
	entry := Entry{
		U0:      float32(px) * invW,
		V0:      float32(py) * invH,
		U1:      float32(px+pw) * invW,
		V1:      float32(py+ph) * invH,
		PixelW:  float32(pw),
		PixelH:  float32(ph),
		Width:   float32(pw) / float32(dpr),
		Height:  float32(ph) / float32(dpr),
		Ascent:  float32(ascent),
		Descent: float32(descent),
	}
	a.entries[key] = entry
	a.dirty = true
	return entry, true
}

// UploadIfDirty emits a single TexSubImage2DSource command if new glyphs were rasterized.
func (a *Atlas) UploadIfDirty(cmd *webgl.CommandBuffer) {
	if !a.dirty {
		return
	}
	cmd.BindTexture(webgl.TEXTURE_2D, a.tex)
	cmd.TexSubImage2DSource(webgl.TEXTURE_2D, 0, 0, 0, webgl.RGBA, webgl.UNSIGNED_BYTE, a.srcID)
	a.dirty = false
}

// Clear resets the shelf packer, empties the cache, and clears the offscreen Canvas2D surface.
func (a *Atlas) Clear() {
	clear(a.entries)
	a.cursorX = a.padding
	a.cursorY = a.padding
	a.shelfH = 0
	a.full = false
	a.dirty = true
	js.Value(a.ctx2d).Call("clearRect", 0, 0, a.width, a.height)
}

// ResetIfFull clears the atlas when Full is true and returns whether a reset occurred.
func (a *Atlas) ResetIfFull() bool {
	if !a.full {
		return false
	}
	a.Clear()
	return true
}
