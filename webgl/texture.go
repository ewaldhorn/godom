package webgl

import (
	"errors"
	"fmt"
	"math"
	"sync/atomic"
	"syscall/js"

	"github.com/ewaldhorn/godom/dom"
)

// TextureOptions configures wrapping, filtering, orientation, and mipmap generation
// for LoadImageTexture. Zero valued enum fields fall back to DefaultTextureOptions.
type TextureOptions struct {
	MinFilter      uint32
	MagFilter      uint32
	WrapS          uint32
	WrapT          uint32
	FlipY          bool
	GenerateMipmap bool
	CrossOrigin    string
}

// DefaultTextureOptions returns standard linear filtering, repeat wrap, Y flip,
// and automatic mipmap generation settings suitable for 2D/3D image textures.
func DefaultTextureOptions() TextureOptions {
	return TextureOptions{
		MinFilter:      LINEAR_MIPMAP_LINEAR,
		MagFilter:      LINEAR,
		WrapS:          REPEAT,
		WrapT:          REPEAT,
		FlipY:          true,
		GenerateMipmap: true,
	}
}

func resolveTextureOptions(opts *TextureOptions) TextureOptions {
	if opts == nil {
		return DefaultTextureOptions()
	}
	cfg := *opts
	if cfg.MinFilter == 0 {
		if cfg.GenerateMipmap {
			cfg.MinFilter = LINEAR_MIPMAP_LINEAR
		} else {
			cfg.MinFilter = LINEAR
		}
	}
	if cfg.MagFilter == 0 {
		cfg.MagFilter = LINEAR
	}
	if cfg.WrapS == 0 {
		cfg.WrapS = REPEAT
	}
	if cfg.WrapT == 0 {
		cfg.WrapT = REPEAT
	}
	return cfg
}

func jsIntProp(v js.Value, key string) int {
	p := v.Get(key)
	if p.Type() != js.TypeNumber {
		return 0
	}
	f := p.Float()
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return int(f)
}

func saveAndRestoreTextureState(gl js.Value) func() {
	if gl.Get("getParameter").Type() != js.TypeFunction {
		return func() {}
	}
	prevTex := gl.Call("getParameter", TEXTURE_BINDING_2D)
	prevFlip := gl.Call("getParameter", UNPACK_FLIP_Y_WEBGL)
	return func() {
		if prevTex.IsUndefined() {
			gl.Call("bindTexture", TEXTURE_2D, js.Null())
		} else {
			gl.Call("bindTexture", TEXTURE_2D, prevTex)
		}
		if prevFlip.Type() == js.TypeBoolean || prevFlip.Type() == js.TypeNumber {
			gl.Call("pixelStorei", UNPACK_FLIP_Y_WEBGL, prevFlip)
		}
	}
}

// LoadImageTexture allocates a TextureID, immediately initializes it with a 1x1
// white RGBA placeholder so draw calls succeed right away, and asynchronously
// loads src via the browser Image constructor. Once loaded, the image pixels are
// uploaded via RegisterSource and TexImage2DSource, parameters and optional mipmaps
// are applied, and onReady is invoked on completion or failure.
func (c *Context) LoadImageTexture(src string, opts *TextureOptions, onReady func(tex TextureID, width, height int, err error)) TextureID {
	if c == nil || !c.gl.IsValid() {
		if onReady != nil {
			onReady(0, 0, 0, errors.New("webgl: invalid WebGL2 context"))
		}
		return 0
	}

	cfg := resolveTextureOptions(opts)
	texID := c.AllocTexture()
	glVal := js.Value(c.gl)

	restoreInit := saveAndRestoreTextureState(glVal)
	initCmd := NewCommandBuffer(256)
	initCmd.CreateTexture(texID)
	initCmd.BindTexture(TEXTURE_2D, texID)
	initCmd.TexImage2DBytes(TEXTURE_2D, 0, int32(RGBA), 1, 1, 0, RGBA, UNSIGNED_BYTE, []byte{255, 255, 255, 255})
	initCmd.TexParameteri(TEXTURE_2D, TEXTURE_WRAP_S, int32(cfg.WrapS))
	initCmd.TexParameteri(TEXTURE_2D, TEXTURE_WRAP_T, int32(cfg.WrapT))
	initCmd.TexParameteri(TEXTURE_2D, TEXTURE_MIN_FILTER, int32(LINEAR))
	initCmd.TexParameteri(TEXTURE_2D, TEXTURE_MAG_FILTER, int32(cfg.MagFilter))
	initCmd.Flush(c)
	restoreInit()

	if src == "" {
		if onReady != nil {
			onReady(texID, 0, 0, errors.New("webgl: empty image texture src"))
		}
		return texID
	}

	imgCtor := js.Global().Get("Image")
	if !imgCtor.Truthy() {
		if onReady != nil {
			onReady(texID, 0, 0, errors.New("webgl: global Image constructor is unavailable"))
		}
		return texID
	}

	img := imgCtor.New()
	if cfg.CrossOrigin != "" {
		img.Set("crossOrigin", cfg.CrossOrigin)
	}

	var settled atomic.Bool
	var onLoad js.Func
	var onError js.Func

	cleanup := func() {
		img.Set("onload", js.Null())
		img.Set("onerror", js.Null())
		onLoad.Release()
		onError.Release()
	}

	onLoad = js.FuncOf(func(this js.Value, args []js.Value) any {
		if !settled.CompareAndSwap(false, true) {
			return nil
		}
		cleanup()

		if hasFn := js.Global().Get("godomWebGLHasTexture"); hasFn.Type() == js.TypeFunction {
			if !hasFn.Invoke(glVal, uint32(texID)).Bool() {
				if onReady != nil {
					onReady(texID, 0, 0, errors.New("webgl: texture deleted before image loaded"))
				}
				return nil
			}
		}

		w := jsIntProp(img, "naturalWidth")
		if w == 0 {
			w = jsIntProp(img, "width")
		}
		h := jsIntProp(img, "naturalHeight")
		if h == 0 {
			h = jsIntProp(img, "height")
		}

		srcID := c.RegisterSource(dom.Handle(img))
		defer c.UnregisterSource(srcID)

		restoreUpload := saveAndRestoreTextureState(glVal)
		uploadCmd := NewCommandBuffer(512)
		uploadCmd.BindTexture(TEXTURE_2D, texID)
		if cfg.FlipY {
			uploadCmd.PixelStorei(UNPACK_FLIP_Y_WEBGL, 1)
		} else {
			uploadCmd.PixelStorei(UNPACK_FLIP_Y_WEBGL, 0)
		}
		uploadCmd.TexImage2DSource(TEXTURE_2D, 0, int32(RGBA), RGBA, UNSIGNED_BYTE, srcID)
		uploadCmd.TexParameteri(TEXTURE_2D, TEXTURE_WRAP_S, int32(cfg.WrapS))
		uploadCmd.TexParameteri(TEXTURE_2D, TEXTURE_WRAP_T, int32(cfg.WrapT))
		uploadCmd.TexParameteri(TEXTURE_2D, TEXTURE_MIN_FILTER, int32(cfg.MinFilter))
		uploadCmd.TexParameteri(TEXTURE_2D, TEXTURE_MAG_FILTER, int32(cfg.MagFilter))
		if cfg.GenerateMipmap {
			uploadCmd.GenerateMipmap(TEXTURE_2D)
		}
		if cfg.FlipY {
			uploadCmd.PixelStorei(UNPACK_FLIP_Y_WEBGL, 0)
		}
		uploadCmd.Flush(c)
		restoreUpload()

		if onReady != nil {
			onReady(texID, w, h, nil)
		}
		return nil
	})

	onError = js.FuncOf(func(this js.Value, args []js.Value) any {
		if !settled.CompareAndSwap(false, true) {
			return nil
		}
		cleanup()
		if onReady != nil {
			onReady(texID, 0, 0, fmt.Errorf("webgl: failed to load image %q", src))
		}
		return nil
	})

	img.Set("onload", onLoad)
	img.Set("onerror", onError)
	img.Set("src", src)
	return texID
}
