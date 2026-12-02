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

	// Trigger onload asynchronously via the mock Image instance.
	imgs := js.Global().Get("__mockImages")
	if imgs.Length() != 1 {
		t.Fatalf("expected 1 mock Image created, got %d", imgs.Length())
	}
	mockImg := imgs.Index(0)
	mockImg.Get("onload").Invoke()

	// Invoking onload a second time must be ignored by settled guard.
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
