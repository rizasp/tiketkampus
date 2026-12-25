#!/bin/sh
# Mengompilasi program pintu menjadi WebAssembly. wasm_exec.js harus dari
# versi Go yang sama, jadi keduanya selalu disalin bersama.
set -eu
cd "$(dirname "$0")/../server"
to=${1:-../web-react/src/gate}
GOOS=js GOARCH=wasm go build -trimpath -ldflags "-s -w" \
  -o "$to/gate.wasm" ./cmd/gate
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$to/"
