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

// FontKey uniquely identifies cached font line metrics by CSS font and scaled DPR.
type FontKey struct {
	Font string
	DPR  int
}

// FontMetrics stores font ascent and descent in logical CSS pixels.
type FontMetrics struct {
	Ascent  float64
	Descent float64
}

// GlyphKey uniquely identifies a cached individual rune glyph by font, rune, and scaled DPR.
type GlyphKey struct {
	Font string
	Rune rune
	DPR  int
}

// GlyphEntry stores the packed atlas UV coordinates and layout metrics for a single rune glyph.
type GlyphEntry struct {
	U0, V0, U1, V1 float32
	PixelW, PixelH float32
	Width, Height  float32
	Advance        float32
	OffsetX        float32
	LineHeight     float32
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

	entries     map[Key]Entry
	glyphs      map[GlyphKey]GlyphEntry
	fontMetrics map[FontKey]FontMetrics
	dirty       bool
	full        bool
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
		width:       width,
		height:      height,
		padding:     defaultPadding,
		cursorX:     defaultPadding,
		cursorY:     defaultPadding,
		canvas:      cv,
		ctx2d:       ctx2d,
		srcID:       srcID,
		tex:         tex,
		entries:     make(map[Key]Entry, 256),
		glyphs:      make(map[GlyphKey]GlyphEntry, 512),
		fontMetrics: make(map[FontKey]FontMetrics, 16),
	}
}

// Texture returns the WebGL2 TextureID backed by this atlas.
func (a *Atlas) Texture() webgl.TextureID { return a.tex }

// Width returns the backing pixel width of the atlas.
func (a *Atlas) Width() int { return a.width }

// Height returns the backing pixel height of the atlas.
func (a *Atlas) Height() int { return a.height }

// Count returns the number of cached entries and glyphs currently in the atlas.
func (a *Atlas) Count() int { return len(a.entries) + len(a.glyphs) }

// Dirty reports whether new glyphs have been drawn since the last UploadIfDirty call.
func (a *Atlas) Dirty() bool { return a.dirty }

// Full reports whether an allocation failed because the atlas ran out of shelf space.
func (a *Atlas) Full() bool { return a.full }

func normalizeDPR(dpr float64) float64 {
	if !(dpr > 0) || math.IsInf(dpr, 0) {
		return 1.0
	}
	return dpr
}

func readPosMetric(metrics js.Value, name string, fallback float64) float64 {
	v := metrics.Get(name)
	if v.Type() != js.TypeNumber {
		return fallback
	}
	f := v.Float()
	if math.IsNaN(f) || math.IsInf(f, 0) || f <= 0 {
		return fallback
	}
	return f
}

func readBoxMetric(metrics js.Value, name string, fallback float64) float64 {
	v := metrics.Get(name)
	if v.Type() != js.TypeNumber {
		return fallback
	}
	f := v.Float()
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return fallback
	}
	return f
}

func clipAndPrepCell(c js.Value, font string, dpr float64, px, py, pw, ph int) {
	c.Call("save")
	if c.Get("clip").Type() == js.TypeFunction {
		c.Call("setTransform", 1, 0, 0, 1, 0, 0)
		c.Call("beginPath")
		c.Call("rect", px, py, pw, ph)
		c.Call("clip")
	}
	c.Call("setTransform", dpr, 0, 0, dpr, 0, 0)
	c.Set("font", font)
	c.Set("fillStyle", "#ffffff")
	c.Set("textAlign", "left")
	c.Set("textBaseline", "alphabetic")
}

func (a *Atlas) getFontMetrics(font string, dpr float64) FontMetrics {
	key := FontKey{Font: font, DPR: int(dpr*100 + 0.5)}
	if fm, ok := a.fontMetrics[key]; ok {
		return fm
	}
	c := js.Value(a.ctx2d)
	c.Set("font", font)
	m := c.Call("measureText", "Hgypq")
	ascent := readPosMetric(m, "fontBoundingBoxAscent", readPosMetric(m, "actualBoundingBoxAscent", 14.0))
	descent := readPosMetric(m, "fontBoundingBoxDescent", readPosMetric(m, "actualBoundingBoxDescent", 4.0))
	fm := FontMetrics{Ascent: ascent, Descent: descent}
	a.fontMetrics[key] = fm
	return fm
}

func (a *Atlas) allocRect(w, h int) (x, y int, ok bool, oversized bool) {
	if w+a.padding*2 > a.width || h+a.padding*2 > a.height {
		return 0, 0, false, true
	}
	nx := a.cursorX
	ny := a.cursorY
	nShelfH := a.shelfH
	if nx+w+a.padding > a.width {
		nx = a.padding
		ny += nShelfH + a.padding
		nShelfH = 0
	}
	if ny+h+a.padding > a.height {
		return 0, 0, false, false
	}
	x = nx
	y = ny
	a.cursorX = nx + w + a.padding
	a.cursorY = ny
	if h > nShelfH {
		nShelfH = h
	}
	a.shelfH = nShelfH
	return x, y, true, false
}

// EnsureText returns cached UV coordinates and CSS layout dimensions for (font, text, dpr),
// rasterizing the string onto the offscreen Canvas2D surface on a cache miss.
func (a *Atlas) EnsureText(font, text string, dpr float64) (Entry, bool) {
	if text == "" {
		return Entry{}, true
	}
	dpr = normalizeDPR(dpr)
	key := Key{Font: font, Text: text, DPR: int(dpr*100 + 0.5)}
	if e, ok := a.entries[key]; ok {
		return e, true
	}

	c := js.Value(a.ctx2d)
	c.Set("font", font)
	metrics := c.Call("measureText", text)
	cssW := readPosMetric(metrics, "width", float64(len(text))*8.0)
	ascent := max(readBoxMetric(metrics, "actualBoundingBoxAscent", 14.0), 0.0)
	descent := max(readBoxMetric(metrics, "actualBoundingBoxDescent", 4.0), 0.0)
	if ascent+descent <= 0 {
		ascent = 14.0
		descent = 4.0
	}
	leftBearing := max(readBoxMetric(metrics, "actualBoundingBoxLeft", 0.0), 0.0)
	rightBearing := max(readBoxMetric(metrics, "actualBoundingBoxRight", cssW), 0.0)
	runCSSW := max(cssW, leftBearing+rightBearing)

	const marginPx = 2
	pw := max(int(math.Ceil(runCSSW*dpr))+marginPx*2, 1)
	ph := max(int(math.Ceil((ascent+descent)*dpr))+marginPx*2, 1)

	px, py, ok, oversized := a.allocRect(pw, ph)
	if !ok {
		if !oversized {
			a.full = true
		}
		return Entry{}, false
	}

	clipAndPrepCell(c, font, dpr, px, py, pw, ph)
	c.Call("fillText", text, float64(px+marginPx)/dpr+leftBearing, float64(py+marginPx)/dpr+ascent)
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

// EnsureGlyph returns cached UV coordinates and glyph metrics for a single rune, rasterizing
// it onto the offscreen Canvas2D surface on a cache miss.
func (a *Atlas) EnsureGlyph(font string, r rune, dpr float64) (GlyphEntry, bool) {
	dpr = normalizeDPR(dpr)
	key := GlyphKey{Font: font, Rune: r, DPR: int(dpr*100 + 0.5)}
	if g, ok := a.glyphs[key]; ok {
		return g, true
	}

	fm := a.getFontMetrics(font, dpr)
	const marginPx = 2
	ph := max(int(math.Ceil((fm.Ascent+fm.Descent)*dpr))+marginPx*2, 1)
	lineH := float32(ph) / float32(dpr)

	ch := string(r)
	c := js.Value(a.ctx2d)
	c.Set("font", font)
	m := c.Call("measureText", ch)
	advance := readPosMetric(m, "width", 8.0)

	if r == ' ' || r == '\t' {
		entry := GlyphEntry{
			Advance:    float32(advance),
			LineHeight: lineH,
		}
		a.glyphs[key] = entry
		return entry, true
	}

	leftBearing := max(readBoxMetric(m, "actualBoundingBoxLeft", 0.0), 0.0)
	rightBearing := max(readBoxMetric(m, "actualBoundingBoxRight", advance), 0.0)
	glyphCSSW := max(advance, leftBearing+rightBearing)
	pw := max(int(math.Ceil(glyphCSSW*dpr))+marginPx*2, 1)

	px, py, ok, oversized := a.allocRect(pw, ph)
	if !ok {
		if !oversized {
			a.full = true
		}
		return GlyphEntry{}, false
	}

	clipAndPrepCell(c, font, dpr, px, py, pw, ph)
	c.Call("fillText", ch, float64(px+marginPx)/dpr+leftBearing, float64(py+marginPx)/dpr+fm.Ascent)
	c.Call("restore")

	invW := float32(1.0) / float32(a.width)
	invH := float32(1.0) / float32(a.height)
	entry := GlyphEntry{
		U0:         float32(px) * invW,
		V0:         float32(py) * invH,
		U1:         float32(px+pw) * invW,
		V1:         float32(py+ph) * invH,
		PixelW:     float32(pw),
		PixelH:     float32(ph),
		Width:      float32(pw) / float32(dpr),
		Height:     lineH,
		Advance:    float32(advance),
		OffsetX:    -float32(marginPx)/float32(dpr) - float32(leftBearing),
		LineHeight: lineH,
	}
	a.glyphs[key] = entry
	a.dirty = true
	return entry, true
}

// MeasureTextRun caches all glyphs in text and returns the total logical width and line height.
func (a *Atlas) MeasureTextRun(font, text string, dpr float64) (w, h float32) {
	if text == "" {
		return 0, 0
	}
	dpr = normalizeDPR(dpr)
	for _, r := range text {
		g, ok := a.EnsureGlyph(font, r, dpr)
		if ok {
			w += g.Advance
			h = max(h, g.LineHeight)
		}
	}
	if h == 0 {
		fm := a.getFontMetrics(font, dpr)
		const marginPx = 2
		ph := max(int(math.Ceil((fm.Ascent+fm.Descent)*dpr))+marginPx*2, 1)
		h = float32(ph) / float32(dpr)
	}
	return w, h
}

// UploadIfDirty emits a single TexSubImage2DSource command if new glyphs were rasterized.
func (a *Atlas) UploadIfDirty(cmd *webgl.CommandBuffer) {
	if !a.dirty || cmd == nil || cmd.Overflowed() {
		return
	}
	cmd.ActiveTexture(webgl.TEXTURE0)
	cmd.BindTexture(webgl.TEXTURE_2D, a.tex)
	cmd.TexSubImage2DSource(webgl.TEXTURE_2D, 0, 0, 0, webgl.RGBA, webgl.UNSIGNED_BYTE, a.srcID)
	if !cmd.Overflowed() {
		a.dirty = false
	}
}

// Clear resets the shelf packer, empties the cache, and clears the offscreen Canvas2D surface.
func (a *Atlas) Clear() {
	clear(a.entries)
	clear(a.glyphs)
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

// Destroy releases the atlas WebGL2 texture and unregisters its offscreen canvas source.
func (a *Atlas) Destroy(gl *webgl.Context, cmd *webgl.CommandBuffer) {
	if a == nil {
		return
	}
	if gl != nil && a.srcID != 0 {
		gl.UnregisterSource(a.srcID)
		a.srcID = 0
	}
	if cmd != nil && a.tex != 0 {
		cmd.DeleteTexture(a.tex)
		a.tex = 0
	}
	clear(a.entries)
	clear(a.glyphs)
	clear(a.fontMetrics)
	a.dirty = false
}
