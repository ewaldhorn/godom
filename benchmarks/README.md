# Benchmarks — What This Means for You

This directory contains benchmarking code used to validate the performance design decisions made inside `godom`.

You don't need to run any of this to use the library. The results are documented here so you understand **why** certain APIs are implemented the way they are.

---

## `ClearScreen` — Why It's Fast

The most common canvas operation in any game or animation loop is clearing the screen. A naive implementation iterates every pixel individually:

```go
// Naive: iterates every pixel — slow at 1920×1080
for j := 0; j < len(pixels); j += 4 {
    pixels[j]   = r
    pixels[j+1] = g
    pixels[j+2] = b
    pixels[j+3] = a
}
```

`godom`'s `ClearScreen()` instead uses an **exponential copy doubling** strategy — write 4 bytes once, then double the filled region on each pass using `copy()`:

```go
pixels[0..3] = colour   // seed the first pixel
copy(pixels[4:8],   pixels[0:4])   // 1 → 2 pixels
copy(pixels[8:16],  pixels[0:8])   // 2 → 4 pixels
// ... doubles until the full buffer is filled
```

### Benchmark results

Clearing a `1920×1080` pixel buffer (measured under Node.js / WebAssembly):

| Approach | Time/op | Relative speed |
|---|---|---|
| Naive byte-by-byte loop | ~3.45 ms | baseline |
| `ClearScreen()` exponential copy | ~0.15 ms | **~22× faster** |

### Practical takeaway

At 60 FPS you have ~16.7 ms per frame. A naive clear alone would consume ~21% of that budget. With `ClearScreen()` it drops to less than 1%. **Always use `ClearScreen()` rather than zeroing the `Pixels` slice manually.**

---

## Batched WebGL2 Commands: Why Batching Matters

Every `syscall/js` call crosses the WASM to JS boundary, boxes Go arguments, and performs dynamic method lookup in JavaScript. In a WebGL2 render loop that binds buffers, updates uniforms, and issues draw calls dozens or hundreds of times per frame, crossing the boundary per call adds significant overhead.

`webgl.CommandBuffer` packs fire and forget WebGL2 calls into a preallocated Go byte arena and transfers them once per frame through a single persistent JS `Uint8Array`, reducing an entire frame to one WASM to JS crossing.

### Benchmark results

Measured against a noop mock `WebGL2RenderingContext` under Node.js / WebAssembly (`./run_benchmarks.sh`):

| Approach | Time/op | Allocs/op | Relative speed |
|---|---|---|---|
| Direct `syscall/js` calls, 100 ops (`BenchmarkWebGLDirectCalls`) | ~37.6 µs | 0 | baseline |
| Batched `webgl.CommandBuffer`, 100 ops (`BenchmarkWebGLBatchedCmd`) | ~3.6 µs | 0 | **~10.6× faster** |
| Direct `bufferSubData` 24 KiB + 12 uniforms + draw (`BenchmarkWebGLDirectBufferSubData`) | ~6.3 µs | 0 | baseline |
| Batched `CommandBuffer` 24 KiB + 12 uniforms + draw (`BenchmarkWebGLBatchedBufferSubData`) | ~1.8 µs | 0 | **~3.6× faster** |

### Practical takeaway

Even against a noop mock context, batching cuts boundary overhead by ~3.6× to ~10.6× without allocating on the heap per frame. In real browsers where WebGL2 performs driver validation and dynamic UI scenes issue many uniform and buffer updates, pairing `webgl.CommandBuffer` with instanced rendering (`webgl/quads`) keeps full frame submissions fast and predictable.

---

## Running the Benchmarks Yourself

If you want to reproduce these results or benchmark your own usage, see the **Running Benchmarks** section in [DEVELOPER.md](../DEVELOPER.md).
