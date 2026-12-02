package atlas

import (
	"syscall/js"
	"testing"

	"github.com/ewaldhorn/godom/dom"
	"github.com/ewaldhorn/godom/webgl"
)

func init() {
	js.Global().Get("eval").Invoke(`
		globalThis.document = {
			createElement(tag) {
				const ctx2d = {
					font: "",
					fillStyle: "",
					textBaseline: "",
					fillCalls: 0,
					clearCalls: 0,
					save() {},
					restore() {},
					beginPath() {},
					rect() {},
					clip() {},
					setTransform() {},
					clearRect() { this.clearCalls++; },
					measureText(txt) {
						if (txt === "ZERO_DESCENT") {
							return {
								width: 40,
								actualBoundingBoxAscent: 12,
								actualBoundingBoxDescent: 0,
								actualBoundingBoxLeft: 1,
								actualBoundingBoxRight: 39
							};
						}
						return {
							width: txt.length * 10,
							actualBoundingBoxAscent: 12,
							actualBoundingBoxDescent: 4
						};
					},
					fillText() { this.fillCalls++; }
				};
				return {
					tagName: tag,
					width: 0,
					height: 0,
					_ctx2d: ctx2d,
					getContext(kind) {
						if (kind === "2d") return ctx2d;
						return null;
					}
				};
			}
		};
	`)
}

func newMockGL() js.Value {
	return js.Global().Get("eval").Invoke(`(() => {
		let nextObj = 1;
		return {
			calls: [],
			activeTexture() {},
			createTexture() { return { id: nextObj++ }; },
			deleteTexture(o) { this.calls.push(["deleteTexture", o ? o.id : 0]); },
			bindTexture(t, o) { this.calls.push(["bindTexture", o ? o.id : 0]); },
			texParameteri() {},
			texImage2D() { this.calls.push(["texImage2D"]); },
			texSubImage2D(t, lvl, x, y, fmt, typ, src) { this.calls.push(["texSubImage2D", x, y, src.tagName]); },
			getError() { return 0; }
		};
	})()`)
}

func TestAtlasCacheAndUpload(t *testing.T) {
	mockGL := newMockGL()
	ctx := webgl.NewContext(dom.Handle(mockGL))
	cmd := webgl.NewCommandBuffer(4096)

	a := New(ctx, cmd, 256, 256)
	cmd.Flush(ctx)

	if a.Width() != 256 || a.Height() != 256 || a.Count() != 0 || a.Dirty() || a.Full() {
		t.Fatalf("unexpected initial atlas state: w=%d h=%d count=%d dirty=%v full=%v",
			a.Width(), a.Height(), a.Count(), a.Dirty(), a.Full())
	}

	e1, ok := a.EnsureText("14px sans-serif", "Hello", 2.0)
	if !ok {
		t.Fatal("expected EnsureText to succeed")
	}
	if !a.Dirty() || a.Count() != 1 {
		t.Fatalf("expected Dirty=true and Count=1 after miss, got dirty=%v count=%d", a.Dirty(), a.Count())
	}
	// 5 chars * 10 = 50px CSS * 2 DPR + 4 margin = 104 backing px -> 52 logical px.
	if e1.PixelW != 104 || e1.Width != 52 {
		t.Fatalf("expected PixelW=104 Width=52 at 2x DPR, got PixelW=%v Width=%v", e1.PixelW, e1.Width)
	}

	ctx2d := js.Value(a.ctx2d)
	if ctx2d.Get("fillCalls").Int() != 1 {
		t.Fatalf("expected 1 fillText call, got %d", ctx2d.Get("fillCalls").Int())
	}

	cmd.Reset()
	a.UploadIfDirty(cmd)
	cmd.Flush(ctx)
	if a.Dirty() {
		t.Fatal("expected Dirty=false after UploadIfDirty")
	}

	calls := mockGL.Get("calls")
	last := calls.Index(calls.Length() - 1)
	if last.Index(0).String() != "texSubImage2D" || last.Index(3).String() != "canvas" {
		t.Fatalf("expected texSubImage2D from canvas source, got %v", last)
	}

	// Second lookup with same key must be a pure cache hit.
	e2, ok2 := a.EnsureText("14px sans-serif", "Hello", 2.0)
	if !ok2 || e2 != e1 {
		t.Fatalf("expected identical cached entry, got %+v vs %+v", e2, e1)
	}
	if a.Dirty() || ctx2d.Get("fillCalls").Int() != 1 {
		t.Fatal("cache hit must not mark atlas dirty or invoke fillText")
	}

	// Empty text returns ok without modifying state.
	if empty, okEmpty := a.EnsureText("14px sans-serif", "", 1.0); !okEmpty || empty.Width != 0 {
		t.Fatalf("unexpected empty text result: %+v ok=%v", empty, okEmpty)
	}
}

func TestAtlasShelfWrappingAndFull(t *testing.T) {
	mockGL := newMockGL()
	ctx := webgl.NewContext(dom.Handle(mockGL))
	cmd := webgl.NewCommandBuffer(4096)

	// 64x64 atlas: each 3 char string is 3*10 + 4 = 34px wide, 16 + 4 = 20px tall.
	// Shelf 1 fits 1 item (34px wide), Shelf 2 wraps to y=24 and fits 1 item, Shelf 3 at y=46 overflows 64.
	a := New(ctx, cmd, 64, 64)

	if _, ok := a.EnsureText("14px sans-serif", "One", 1.0); !ok {
		t.Fatal("expected first entry to fit")
	}
	if _, ok := a.EnsureText("14px sans-serif", "Two", 1.0); !ok {
		t.Fatal("expected second entry to wrap to next shelf and fit")
	}
	if _, ok := a.EnsureText("14px sans-serif", "Six", 1.0); ok {
		t.Fatal("expected third entry to fail when 64x64 atlas is full")
	}
	if !a.Full() || a.Count() != 2 {
		t.Fatalf("expected Full=true and Count=2, got full=%v count=%d", a.Full(), a.Count())
	}

	if !a.ResetIfFull() {
		t.Fatal("expected ResetIfFull to return true")
	}
	if a.Full() || a.Count() != 0 || !a.Dirty() {
		t.Fatalf("unexpected state after ResetIfFull: full=%v count=%d dirty=%v", a.Full(), a.Count(), a.Dirty())
	}
	if _, ok := a.EnsureText("14px sans-serif", "New", 1.0); !ok {
		t.Fatal("expected allocation to succeed after ResetIfFull")
	}
}

func TestAtlasGlyphCacheAndBaseline(t *testing.T) {
	mockGL := newMockGL()
	ctx := webgl.NewContext(dom.Handle(mockGL))
	cmd := webgl.NewCommandBuffer(4096)

	a := New(ctx, cmd, 512, 512)
	cmd.Flush(ctx)

	w1, h1 := a.MeasureTextRun("14px sans-serif", "Frames: 1", 2.0)
	if w1 <= 0 || h1 <= 0 {
		t.Fatalf("expected positive run dimensions, got (%v, %v)", w1, h1)
	}
	if !a.Dirty() {
		t.Fatal("expected Dirty=true after first MeasureTextRun")
	}

	// "Frames: 1" has 9 runes, 1 of which is space ' ', so fillText must only run 8 times.
	ctx2d := js.Value(a.ctx2d)
	if got := ctx2d.Get("fillCalls").Int(); got != 8 {
		t.Fatalf("expected 8 fillText calls (skipping space), got %d", got)
	}

	cmd.Reset()
	a.UploadIfDirty(cmd)
	cmd.Flush(ctx)
	if a.Dirty() {
		t.Fatal("expected Dirty=false after UploadIfDirty")
	}

	// Adding digit '2' should draw exactly 1 new glyph.
	w2, h2 := a.MeasureTextRun("14px sans-serif", "Frames: 2", 2.0)
	if h2 != h1 || w2 != w1 {
		t.Fatalf("expected consistent line height and width, got (%v, %v) vs (%v, %v)", w2, h2, w1, h1)
	}
	if got := ctx2d.Get("fillCalls").Int(); got != 9 {
		t.Fatalf("expected 9 total fillText calls after '2', got %d", got)
	}

	cmd.Reset()
	a.UploadIfDirty(cmd)
	cmd.Flush(ctx)

	// "Frames: 12" uses only already cached runes, so 0 new fillText calls and Dirty stays false.
	w3, h3 := a.MeasureTextRun("14px sans-serif", "Frames: 12", 2.0)
	if h3 != h1 || w3 <= w1 {
		t.Fatalf("unexpected run dimensions for 'Frames: 12': (%v, %v)", w3, h3)
	}
	if a.Dirty() || ctx2d.Get("fillCalls").Int() != 9 {
		t.Fatalf("expected zero new rasterizations for cached runes, dirty=%v fillCalls=%d", a.Dirty(), ctx2d.Get("fillCalls").Int())
	}

	// Verify all non-space glyphs share identical LineHeight.
	gF, okF := a.EnsureGlyph("14px sans-serif", 'F', 2.0)
	g1, ok1 := a.EnsureGlyph("14px sans-serif", '1', 2.0)
	if !okF || !ok1 || gF.LineHeight != g1.LineHeight {
		t.Fatalf("expected uniform LineHeight across glyphs, got %v vs %v", gF.LineHeight, g1.LineHeight)
	}
}

func TestHardenedAtlasPackerSubDPROversizeAndDestroy(t *testing.T) {
	mockGL := newMockGL()
	ctx := webgl.NewContext(dom.Handle(mockGL))
	cmd := webgl.NewCommandBuffer(8192)

	a := New(ctx, cmd, 64, 64)
	cmd.Flush(ctx)

	// Sub 1.0 DPR should scale PixelW cleanly instead of clamping up to 1.0.
	eSub, ok := a.EnsureText("14px sans-serif", "AB", 0.5)
	if !ok || eSub.PixelW != 14 { // ceil(20*0.5) + 4 = 14
		t.Fatalf("expected PixelW=14 at DPR 0.5, got ok=%v PixelW=%v", ok, eSub.PixelW)
	}

	// Zero descent must remain 0 rather than falling back to hardcoded 4.0.
	eZero, ok := a.EnsureText("14px sans-serif", "ZERO_DESCENT", 0.5)
	if !ok || eZero.Descent != 0 {
		t.Fatalf("expected Descent=0 preserved, got ok=%v Descent=%v", ok, eZero.Descent)
	}

	// An oversized string (> 64px wide) must fail without marking the atlas full.
	if _, ok := a.EnsureText("14px sans-serif", "THIS_STRING_EXCEEDS_ATLAS_WIDTH", 1.0); ok || a.Full() {
		t.Fatalf("expected oversized string to return ok=false without setting Full=true (full=%v)", a.Full())
	}

	// Failed allocRect must not corrupt remaining space on the current shelf.
	if _, _, ok, _ := a.allocRect(20, 20); !ok {
		t.Fatal("expected medium rect on fresh shelf to succeed")
	}
	if _, _, ok, oversized := a.allocRect(50, 50); ok || oversized {
		t.Fatalf("expected shelf wrapping 50x50 rect to fail without oversized flag, got ok=%v oversized=%v", ok, oversized)
	}
	if _, _, ok, _ := a.allocRect(8, 8); !ok {
		t.Fatal("expected small rect to still fit on previous shelf after failed vertical alloc")
	}

	// Overflowed UploadIfDirty must preserve Dirty=true.
	tiny := webgl.NewCommandBuffer(4)
	a.UploadIfDirty(tiny)
	if !tiny.Overflowed() || !a.Dirty() {
		t.Fatalf("expected Dirty=true preserved on overflowed upload (overflow=%v dirty=%v)", tiny.Overflowed(), a.Dirty())
	}

	// Clear must keep cached fontMetrics intact.
	a.getFontMetrics("16px sans-serif", 1.0)
	a.Clear()
	if len(a.fontMetrics) != 1 {
		t.Fatalf("expected fontMetrics preserved across Clear, got len=%d", len(a.fontMetrics))
	}

	// Destroy releases texture.
	cmd.Reset()
	a.Destroy(ctx, cmd)
	cmd.Flush(ctx)
	calls := mockGL.Get("calls")
	sawDel := false
	for i := range calls.Length() {
		if calls.Index(i).Index(0).String() == "deleteTexture" {
			sawDel = true
		}
	}
	if !sawDel {
		t.Fatal("expected deleteTexture on Atlas.Destroy")
	}
}
