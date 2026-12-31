#!/bin/sh
# Builds the browser reconciler served at /try/. Run before `npm run build`.
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
CGO_ENABLED=0 GOOS=js GOARCH=wasm go -C "$root/.." build -buildvcs=false -ldflags="-s -w" -o "$root/public/try/tract-reconcile.wasm" ./cmd/reconcile-wasm
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$root/public/try/"
