type MandelbrotKernel = "mandelbrot.v1" | "mandelbrot.v2";
type WasmKernel = "mandelbrot.v2" | "montecarlo.pi.v1";
type Kernel = MandelbrotKernel | WasmKernel;

interface Rect {
  x: number;
  y: number;
  w: number;
  h: number;
}

interface MandelbrotInput {
  kernel: MandelbrotKernel;
  width: number;
  height: number;
  max_iter: number;
  xmin: number;
  xmax: number;
  ymin: number;
  ymax: number;
  tile_size: number;
}

interface MonteCarloInput {
  kernel: "montecarlo.pi.v1";
  seed: number;
  samples: number;
}

type MandelbrotTile = MandelbrotInput & Rect;

interface SampleRange {
  seed: number;
  start: number;
  count: number;
}

interface Lease {
  job_id: string;
  task_id: string;
  lease_id: string;
}

type Assignment = Lease & {deadline_ms: number} & (
  | {kernel: "mandelbrot.v1"; kernel_version: 1; params: MandelbrotTile; extra_tiles?: never}
  | {kernel: "mandelbrot.v2"; kernel_version: 2; params: MandelbrotTile; extra_tiles?: Rect[]}
  | {kernel: "montecarlo.pi.v1"; kernel_version: 1; params: SampleRange; extra_tiles?: never}
);

interface Hello {
  worker_token: string;
  slots: number;
  supported_kernels: Kernel[];
  batch_tiles?: boolean;
}

interface CoordinatorCommands {
  hello: Hello;
  ready: {available_slots: number};
  heartbeat: Record<string, never>;
  pause: Record<string, never>;
  resume: Record<string, never>;
  leave: Record<string, never>;
  result: Lease & {data_b64: string};
  task_error: Lease & {code: string; message: string};
}

type CoordinatorMessage =
  | {type: "welcome"; payload: {heartbeat_ms: number}}
  | {type: "assign"; payload: Assignment}
  | {type: "cancel"; payload: {lease_id: string}}
  | {type: "error"; payload: {message: string}}
  | {type: "result_ack"; payload: {lease_id: string; disposition: "accepted" | "stale" | "invalid"}};

type WasmRequest = {path: string; integrity: string; module?: WebAssembly.Module} & (
  | {kernel?: "mandelbrot.v2"; params: MandelbrotTile; extraTiles?: Rect[]}
  | {kernel: "montecarlo.pi.v1"; params: SampleRange; extraTiles?: never}
);

type WasmReply = {bytes: ArrayBuffer; module?: WebAssembly.Module} | {error: true};

interface PiReport {
  pi: number;
  confidence_95: [number, number];
  inside: number;
  samples: number;
}

interface JobStatus {
  input: MandelbrotInput | MonteCarloInput;
  state: "QUEUED" | "RUNNING" | "SUCCEEDED" | "FAILED" | "CANCELLED";
  reason?: string;
  total: number;
  accepted: number;
  elapsed_ms: number;
  retries: number;
  placement?: {mode: "local" | "hybrid" | "browser"; reason: string};
  local_tiles?: number;
  browser_tiles?: number;
}

interface WorkerStatus {
  session_id: string;
  state: "idle" | "active" | "paused" | "lost";
  local?: boolean;
  active: number;
  slots: number;
}

type ResultTile = Rect & {data_b64: string};
interface TilePage {
  tiles: ResultTile[];
  next_cursor: number;
}
