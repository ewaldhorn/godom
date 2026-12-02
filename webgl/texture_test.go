package webgl

import (
	"syscall/js"
	"testing"

	"github.com/ewaldhorn/godom/dom"
)

func installMockImage(t *testing.T, script string) {
	t.Helper()
	prev := js.Global().Get("Image")
	js.Global().Get("eval").Invoke(script)
	t.Cleanup(func() {
		js.Global().Set("Image", prev)
	})
}

func TestLoadImageTextureSuccess(t *testing.T) {
	installMockImage(t, `
		globalThis.__mockImages = [];
		globalThis.Image = function() {
			const img = {
				naturalWidth: 64,
				naturalHeight: 32,
				onload: null,
				onerror: null,
				_src: "",
				set src(v) {
					this._src = v;
					globalThis.__mockImages.push(this);
				},
				get src() { return this._src; }
			};
			return img;
		};
	`)

	gl := newMockWebGL2()
	ctx := NewContext(dom.Handle(gl))

	var (
		gotTex TextureID
		gotW   int
		gotH   int
		gotErr error
		called int
	)

	texID := ctx.LoadImageTexture("data:image/png;base64,AAA", nil, func(tex TextureID, width, height int, err error) {
		called++
		gotTex = tex
		gotW = width
		gotH = height
		gotErr = err
	})

	if texID == 0 {
		t.Fatal("expected non zero TextureID")
	}

	// Placeholder upload should already have occurred before onload fires.
	calls := gl.Get("calls")
	if calls.Length() < 3 {
		t.Fatalf("expected placeholder texture calls immediately, got %d", calls.Length())
	}

	imgs := js.Global().Get("__mockImages")
	if imgs.Length() != 1 {
		t.Fatalf("expected 1 mock Image created, got %d", imgs.Length())
	}
	mockImg := imgs.Index(0)
	mockImg.Get("onload").Invoke()
	if cb := mockImg.Get("onload"); !cb.IsNull() && !cb.IsUndefined() {
		t.Fatal("expected onload handler cleared after completion")
	}

	if called != 1 {
		t.Fatalf("expected onReady called once, got %d", called)
	}
	if gotErr != nil {
		t.Fatalf("unexpected error: %v", gotErr)
	}
	if gotTex != texID || gotW != 64 || gotH != 32 {
		t.Fatalf("got (%v, %d, %d), want (%v, 64, 32)", gotTex, gotW, gotH, texID)
	}

	// Verify UNPACK_FLIP_Y_WEBGL=1, texImage2D with image source, generateMipmap, and reset flip.
	var sawFlip1, sawFlip0, sawMipmap, sawSourceUpload bool
	for i := 0; i < calls.Length(); i++ {
		c := calls.Index(i)
		fn := c.Index(0).String()
		switch fn {
		case "pixelStorei":
			if uint32(c.Index(1).Int()) == UNPACK_FLIP_Y_WEBGL {
				if c.Index(2).Int() == 1 {
					sawFlip1 = true
				}
				if c.Index(2).Int() == 0 {
					sawFlip0 = true
				}
			}
		case "texImage2D":
			if c.Index(1).Int() == 6 {
				sawSourceUpload = true
			}
		case "generateMipmap":
			sawMipmap = true
		}
	}
	if !sawFlip1 || !sawFlip0 {
		t.Fatalf("expected UNPACK_FLIP_Y_WEBGL toggled to 1 and restored to 0 (got flip1=%v flip0=%v)", sawFlip1, sawFlip0)
	}
	if !sawSourceUpload {
		t.Fatal("expected 6 arg texImage2D source upload after onload")
	}
	if !sawMipmap {
		t.Fatal("expected generateMipmap call after onload")
	}
}

func TestLoadImageTextureError(t *testing.T) {
	installMockImage(t, `
		globalThis.__mockErrImages = [];
		globalThis.Image = function() {
			const img = {
				onload: null,
				onerror: null,
				set src(v) {
					this._src = v;
					globalThis.__mockErrImages.push(this);
				}
			};
			return img;
		};
	`)

	gl := newMockWebGL2()
	ctx := NewContext(dom.Handle(gl))

	var (
		gotErr error
		called int
	)
	opts := &TextureOptions{
		MinFilter:      NEAREST,
		MagFilter:      NEAREST,
		WrapS:          CLAMP_TO_EDGE,
		WrapT:          CLAMP_TO_EDGE,
		FlipY:          false,
		GenerateMipmap: false,
	}

	texID := ctx.LoadImageTexture("missing.png", opts, func(tex TextureID, width, height int, err error) {
		called++
		gotErr = err
	})
	if texID == 0 {
		t.Fatal("expected placeholder TextureID even when image will fail")
	}

	imgs := js.Global().Get("__mockErrImages")
	mockImg := imgs.Index(0)
	mockImg.Get("onerror").Invoke()

	if called != 1 {
		t.Fatalf("expected onReady called once on error, got %d", called)
	}
	if gotErr == nil {
		t.Fatal("expected non nil error from onerror")
	}
	if cb := mockImg.Get("onerror"); !cb.IsNull() && !cb.IsUndefined() {
		t.Fatal("expected onerror handler cleared after failure")
	}
}

func TestLoadImageTextureEdgeCasesAndStateRestore(t *testing.T) {
	// Invalid context returns 0 and reports error.
	var invalidErr error
	invalidCtx := NewContext(dom.Invalid)
	if id := invalidCtx.LoadImageTexture("a.png", nil, func(_ TextureID, _, _ int, err error) {
		invalidErr = err
	}); id != 0 || invalidErr == nil {
		t.Fatalf("expected id=0 and error for invalid context, got id=%d err=%v", id, invalidErr)
	}

	installMockImage(t, `
		globalThis.__edgeImages = [];
		globalThis.Image = function() {
			const img = {
				width: 48,
				height: 24,
				crossOrigin: "",
				onload: null,
				onerror: null,
				set src(v) {
					this._src = v;
					globalThis.__edgeImages.push(this);
				},
				get src() { return this._src; }
			};
			return img;
		};
	`)

	gl := newMockWebGL2()
	// Customize getParameter to simulate pre bound texture and active FLIP_Y state.
	js.Global().Get("eval").Invoke(`((gl) => {
		const prev = { kind: "tex", id: 99 };
		gl._prevTex = prev;
		gl.getParameter = function(p) {
			if (p === 0x8069) return prev;
			if (p === 0x9240) return true;
			return 0;
		};
	})`).Invoke(gl)
	ctx := NewContext(dom.Handle(gl))

	// Empty src returns placeholder ID and calls onReady with error.
	var emptyErr error
	if id := ctx.LoadImageTexture("", nil, func(_ TextureID, _, _ int, err error) {
		emptyErr = err
	}); id == 0 || emptyErr == nil {
		t.Fatalf("expected placeholder ID and error on empty src, got id=%d err=%v", id, emptyErr)
	}

	// Custom options: CrossOrigin, FlipY: false, GenerateMipmap: false, fallback width/height.
	opts := &TextureOptions{
		CrossOrigin:    "anonymous",
		FlipY:          false,
		GenerateMipmap: false,
	}
	var readyW, readyH int
	var readyErr error
	texID := ctx.LoadImageTexture("sprite.png", opts, func(_ TextureID, w, h int, err error) {
		readyW, readyH, readyErr = w, h, err
	})
	imgs := js.Global().Get("__edgeImages")
	mockImg := imgs.Index(0)
	if mockImg.Get("crossOrigin").String() != "anonymous" {
		t.Fatalf("expected crossOrigin anonymous, got %q", mockImg.Get("crossOrigin").String())
	}
	savedOnload := mockImg.Get("onload")
	savedOnload.Invoke()
	// Second invocation on already released/settled handler must be ignored if captured before cleanup.
	// Note: handler is released after first invocation, so check callback ran once with fallback dims.
	if readyErr != nil || readyW != 48 || readyH != 24 {
		t.Fatalf("expected (48, 24, nil), got (%d, %d, %v)", readyW, readyH, readyErr)
	}

	// Verify state restoration bound previous texture 99 and UNPACK_FLIP_Y_WEBGL=true.
	calls := gl.Get("calls")
	lastCall := calls.Index(calls.Length() - 1)
	if lastCall.Index(0).String() != "pixelStorei" || !lastCall.Index(2).Truthy() {
		t.Fatalf("expected final call to restore UNPACK_FLIP_Y_WEBGL=true, got %v", lastCall)
	}

	// Deleted texture before onload fires returns error and skips upload.
	var deletedErr error
	tex2 := ctx.LoadImageTexture("late.png", nil, func(_ TextureID, _, _ int, err error) {
		deletedErr = err
	})
	delCmd := NewCommandBuffer(128)
	delCmd.DeleteTexture(tex2)
	delCmd.Flush(ctx)
	imgs.Index(1).Get("onload").Invoke()
	if deletedErr == nil {
		t.Fatalf("expected error when texture %d was deleted before onload", tex2)
	}
	_ = texID
}
