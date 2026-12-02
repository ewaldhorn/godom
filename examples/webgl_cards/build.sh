#!/bin/bash
# build.sh: Build the WebGL2 cards and glyph atlas example into dist/

set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$SCRIPT_DIR"

mkdir -p dist

echo "==> Copying wasm_exec.js from GOROOT ..."
if [ -f "$(go env GOROOT)/lib/wasm/wasm_exec.js" ]; then
    cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" dist/
else
    cp "$(go env GOROOT)/misc/wasm/wasm_exec.js" dist/
fi

cp index.html dist/

echo "==> Building dist/app.wasm ..."
GOOS=js GOARCH=wasm go build -trimpath -buildvcs=false -ldflags="-s -w" -o dist/app.wasm main.go

echo "==> Done. Serve examples/webgl_cards/dist with any static HTTP server."
