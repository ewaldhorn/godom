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
					setTransform() {},
					clearRect() { this.clearCalls++; },
					measureText(txt) {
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
			createTexture() { return { id: nextObj++ }; },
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
