#!/bin/sh
set -eu

if [ "$#" -ne 1 ]; then
    printf 'usage: sh scripts/package.sh NEW_DIRECTORY\n' >&2
    exit 2
fi

parent=$(cd "$(dirname "$1")" && pwd)
destination="$parent/$(basename "$1")"
if [ -e "$destination" ] || [ -L "$destination" ]; then
    printf 'destination already exists: %s\n' "$destination" >&2
    exit 2
fi

stage=$(mktemp -d "$parent/.logp-package.XXXXXX")
trap 'rm -rf "$stage"' EXIT
bundle="$stage/logp"
mkdir -p "$bundle/kernels" "$bundle/examples" "$bundle/notices"

cd "$(dirname "$0")/.."
sh kernels/build.sh

binary=logp
if [ "$(go env GOOS)" = windows ]; then binary=logp.exe; fi
go build -trimpath -buildvcs=false -o "$bundle/$binary" ./cmd/coordinator
cp kernels/mandelbrot.v2.wasm kernels/montecarlo.pi.v1.wasm "$bundle/kernels/"
cp examples/mandelbrot.json examples/mandelbrot-wasm.json examples/montecarlo-pi.json "$bundle/examples/"
cp docs/install.md "$bundle/README.md"

websocket=$(go list -m -f '{{.Dir}}' github.com/coder/websocket)
wazero=$(go list -m -f '{{.Dir}}' github.com/tetratelabs/wazero)
sys=$(go list -m -f '{{.Dir}}' golang.org/x/sys)
goroot=$(go env GOROOT)
go_license="$goroot/LICENSE"
if [ ! -f "$go_license" ]; then go_license="$goroot/../LICENSE"; fi
cp "$go_license" "$bundle/notices/go-LICENSE"
cp "$websocket/LICENSE.txt" "$bundle/notices/coder-websocket-LICENSE"
cp "$wazero/LICENSE" "$bundle/notices/wazero-LICENSE"
cp "$wazero/NOTICE" "$bundle/notices/wazero-NOTICE"
cp "$sys/LICENSE" "$bundle/notices/x-sys-LICENSE"

mv "$bundle" "$destination"
printf 'built %s\n' "$destination"
