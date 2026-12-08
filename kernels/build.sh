#!/bin/sh
set -eu

cd "$(dirname "$0")"
compiler=${WASM_CLANG:-clang}

build_kernel() {
    "$compiler" --target=wasm32-unknown-unknown -std=c11 -Oz -ffreestanding -nostdlib \
        -fno-fast-math -ffp-contract=off -Wall -Wextra -Werror \
        -Wl,--no-entry,--strip-all,--export-memory,--export=alloc,--export=dealloc,--export=run \
        -Wl,-z,stack-size=16384,--initial-memory=65536,--max-memory=65536 \
        "$1" -o "$2"
}

build_kernel mandelbrot.c mandelbrot.v2.wasm
build_kernel montecarlo.c montecarlo.pi.v1.wasm
