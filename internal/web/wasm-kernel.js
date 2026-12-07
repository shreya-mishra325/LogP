const inputSize = 64;

function encode(p, memory, ptr) {
  const input = new DataView(memory.buffer, ptr, inputSize);
  const integers = [p.width, p.height, p.max_iter, p.x, p.y, p.w, p.h, 0];
  integers.forEach((value, i) => input.setUint32(i * 4, value, true));
  [p.xmin, p.xmax, p.ymin, p.ymax].forEach((value, i) => input.setFloat64(32 + i * 8, value, true));
}

self.onmessage = async ({data: {params, path, integrity, module}}) => {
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
    const size = 2 * params.w * params.h;
    const inputPtr = alloc(inputSize);
    const outputPtr = alloc(size);
    if (!inputPtr || !outputPtr) throw new Error("Could not allocate tile memory");
    encode(params, memory, inputPtr);
    if (run(inputPtr, inputSize, outputPtr, size) !== size) throw new Error("Invalid tile length");
    const bytes = memory.buffer.slice(outputPtr, outputPtr + size);
    dealloc(outputPtr, size);
    dealloc(inputPtr, inputSize);
    self.postMessage({bytes, module: module ? undefined : compiled}, [bytes]);
  } catch {
    self.postMessage({error: true});
  }
};
