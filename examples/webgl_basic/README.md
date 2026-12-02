# WebGL Basic

The smallest useful godom WebGL2 example, the classic rotating, vertex-coloured triangle. I think
this might be the most common WebGL2 example in existence, right?

## Run

```bash
./build.sh
npx http-server dist -p 8080 -c-1
```

Then open <http://localhost:8080>. Any static file server works; the files must be
served over HTTP (not opened as `file://`).

## How it works

`main.go` does the basic four things needed:

1. `dom.Init()` and append a `<canvas>` to the page.
2. Get a WebGL2 context with `dom.CanvasGetWebGL2Context`.
3. Wrap it in `webgl.NewContext` with `webgl.NewCommandBuffer`, compile a shader, and upload static geometry.
4. Draw each frame in `dom.StartLoop` (`requestAnimationFrame`), recording commands into the buffer and calling `cmd.Flush(gl)` once to replay them.

The whole frame — clear, bind, uniform, draw — travels to JavaScript as one binary command buffer, so there is one WASM-to-JS crossing per frame. This is the trick: Build the buffer, then flush it, so the penalty for crossing the boundary doesn't stack up and create issues.
