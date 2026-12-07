const inputSize = 64;

function encode(p, memory, ptr) {
  const input = new DataView(memory.buffer, ptr, inputSize);
  const integers = [p.width, p.height, p.max_iter, p.x, p.y, p.w, p.h, 0];
  integers.forEach((value, i) => input.setUint32(i * 4, value, true));
  [p.xmin, p.xmax, p.ymin, p.ymax].forEach((value, i) => input.setFloat64(32 + i * 8, value, true));
}

self.onmessage = async ({data: {params, extraTiles = [], path, integrity, module}}) => {
  try {
    let compiled = module;
    if (!compiled) {
      if (!/^\/kernels\/[a-f0-9]{64}\.wasm$/.test(path)) throw new Error("Invalid module path");
      compiled = await WebAssembly.compileStreaming(fetch(path, {
        mode: "same-origin", redirect: "error", credentials: "omit", integrity,
      }));
    }
    const {exports} = await WebAssembly.instantiate(compiled);
    const {memory, alloc, dealloc, run} = exports;
    const tiles = [params, ...extraTiles];
    if (tiles.length > 8) throw new Error("Too many tiles");
    const bytes = new Uint8Array(tiles.reduce((total, tile) => total + 2 * tile.w * tile.h, 0));
    let offset = 0;
    const inputPtr = alloc(inputSize);
    if (!inputPtr) throw new Error("Could not allocate tile input");
    for (const tile of tiles) {
      const size = 2 * tile.w * tile.h;
      const outputPtr = alloc(size);
      if (!outputPtr) throw new Error("Could not allocate tile output");
      encode({...params, ...tile}, memory, inputPtr);
      if (run(inputPtr, inputSize, outputPtr, size) !== size) throw new Error("Invalid tile length");
      bytes.set(new Uint8Array(memory.buffer, outputPtr, size), offset);
      offset += size;
      dealloc(outputPtr, size);
    }
    dealloc(inputPtr, inputSize);
    self.postMessage({bytes: bytes.buffer, module: module ? undefined : compiled}, [bytes.buffer]);
  } catch {
    self.postMessage({error: true});
  }
};
