package webgl

import (
	"errors"
	"fmt"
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

// LoadImageTexture allocates a TextureID, immediately initializes it with a 1x1
// white RGBA placeholder so draw calls succeed right away, and asynchronously
// loads src via the browser Image constructor. Once loaded, the image pixels are
// uploaded via RegisterSource and TexImage2DSource, parameters and optional mipmaps
// are applied, and onReady is invoked on completion or failure.
func (c *Context) LoadImageTexture(src string, opts *TextureOptions, onReady func(tex TextureID, width, height int, err error)) TextureID {
	cfg := resolveTextureOptions(opts)
	texID := c.AllocTexture()

	initCmd := NewCommandBuffer(256)
	initCmd.CreateTexture(texID)
	initCmd.BindTexture(TEXTURE_2D, texID)
	initCmd.TexImage2DBytes(TEXTURE_2D, 0, int32(RGBA), 1, 1, 0, RGBA, UNSIGNED_BYTE, []byte{255, 255, 255, 255})
	initCmd.TexParameteri(TEXTURE_2D, TEXTURE_WRAP_S, int32(cfg.WrapS))
	initCmd.TexParameteri(TEXTURE_2D, TEXTURE_WRAP_T, int32(cfg.WrapT))
	initCmd.TexParameteri(TEXTURE_2D, TEXTURE_MIN_FILTER, int32(LINEAR))
	initCmd.TexParameteri(TEXTURE_2D, TEXTURE_MAG_FILTER, int32(cfg.MagFilter))
	initCmd.Flush(c)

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

		w := img.Get("naturalWidth").Int()
		if w == 0 {
			w = img.Get("width").Int()
		}
		h := img.Get("naturalHeight").Int()
		if h == 0 {
			h = img.Get("height").Int()
		}

		srcID := c.RegisterSource(dom.Handle(img))
		defer c.UnregisterSource(srcID)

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
