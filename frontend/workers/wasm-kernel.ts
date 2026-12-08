const mandelbrotInputSize = 64;
const wasmWorker = self as DedicatedWorkerGlobalScope;

interface KernelExports {
  memory: WebAssembly.Memory;
  alloc(size: number): number;
  dealloc(pointer: number, size: number): void;
  run(inputPointer: number, inputSize: number, outputPointer: number, outputSize: number): number;
}

function reply(data: WasmReply, transfer: Transferable[] = []) {
  wasmWorker.postMessage(data, transfer);
}

function encode(p: MandelbrotTile, memory: WebAssembly.Memory, ptr: number) {
  const input = new DataView(memory.buffer, ptr, mandelbrotInputSize);
  const integers = [p.width, p.height, p.max_iter, p.x, p.y, p.w, p.h, 0];
  integers.forEach((value, i) => input.setUint32(i * 4, value, true));
  [p.xmin, p.xmax, p.ymin, p.ymax].forEach((value, i) => input.setFloat64(32 + i * 8, value, true));
}

wasmWorker.onmessage = async ({data: request}: MessageEvent<WasmRequest>) => {
  const {path, integrity, module} = request;
  try {
    let compiled = module;
    if (!compiled) {
      if (!/^\/kernels\/[a-f0-9]{64}\.wasm$/.test(path)) throw new Error("Invalid module path");
      compiled = await WebAssembly.compileStreaming(fetch(path, {
        mode: "same-origin", redirect: "error", credentials: "omit", integrity,
      }));
    }
    const {exports} = await WebAssembly.instantiate(compiled);
    const {memory, alloc, dealloc, run} = exports as unknown as KernelExports;
    const sampling = request.kernel === "montecarlo.pi.v1";
    const extraTiles = request.extraTiles ?? [];
    if (sampling && extraTiles.length) throw new Error("Unexpected sample batch");
    const tiles = sampling ? [] : [request.params, ...extraTiles];
    if (tiles.length > 8) throw new Error("Too many tiles");
    const tileBytes = (tile: Rect) => 2 * tile.w * tile.h;
    const bytes = new Uint8Array(sampling ? 4 : tiles.reduce((total, tile) => total + tileBytes(tile), 0));
    const inputSize = sampling ? 12 : mandelbrotInputSize;
    const inputPtr = alloc(inputSize);
    if (!inputPtr) throw new Error("Could not allocate input");
    let offset = 0;
    const unitCount = sampling ? 1 : tiles.length;
    for (let unit = 0; unit < unitCount; unit++) {
      const size = sampling ? 4 : tileBytes(tiles[unit]);
      const outputPtr = alloc(size);
      if (!outputPtr) throw new Error("Could not allocate output");
      if (sampling) {
        const input = new DataView(memory.buffer, inputPtr, inputSize);
        [request.params.seed, request.params.start, request.params.count].forEach((value, i) => input.setUint32(4 * i, value, true));
      } else {
        encode({...request.params, ...tiles[unit]}, memory, inputPtr);
      }
      if (run(inputPtr, inputSize, outputPtr, size) !== size) throw new Error("Invalid output length");
      bytes.set(new Uint8Array(memory.buffer, outputPtr, size), offset);
      offset += size;
      dealloc(outputPtr, size);
    }
    dealloc(inputPtr, inputSize);
    reply({bytes: bytes.buffer, module: module ? undefined : compiled}, [bytes.buffer]);
  } catch {
    reply({error: true});
  }
};
