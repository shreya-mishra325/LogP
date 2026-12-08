const { chromium } = require("playwright");
const { spawn } = require("node:child_process");
const { createHash } = require("node:crypto");
const { once } = require("node:events");
const { setTimeout: delay } = require("node:timers/promises");
const readline = require("node:readline");
const path = require("node:path");

const root = path.resolve(__dirname, "..");
const binary = process.env.COORDINATOR_BINARY || path.join(root, process.platform === "win32" ? "logp.exe" : "logp");
const simulation = process.argv.includes("--monte-carlo");
const artifact = path.join(root, "kernels", simulation ? "montecarlo.pi.v1.wasm" : "mandelbrot.v2.wasm");
const operator = "baseline-only-operator";
const worker = "baseline-only-worker";
const reps = 10;
const sample = simulation ? require("../examples/montecarlo-pi.json") : require("../examples/mandelbrot-wasm.json");

async function run(mode, name, input) {
  const args = ["serve", "--listen", "127.0.0.1:0", simulation ? "--monte-carlo-kernel" : "--wasm-kernel", artifact];
  if (mode === "local") args.push("--local-slots", "2");
  if (mode === "adaptive") args.push("--local-slots", "1", "--adaptive");
  const child = spawn(binary, args, {
    env: { ...process.env, BROWSER_COMPUTE_OPERATOR_TOKEN: operator, BROWSER_COMPUTE_WORKER_TOKEN: worker },
    stdio: ["ignore", "pipe", "inherit"],
  });
  let browser;
  try {
    const lines = readline.createInterface({ input: child.stdout });
    const [line] = await Promise.race([
      once(lines, "line"),
      once(child, "exit").then(([code]) => { throw new Error("coordinator exited: " + code); }),
    ]);
    if (!/^Listening on 127\.0\.0\.1:\d+$/.test(line)) throw new Error("unexpected coordinator address");
    const origin = "http://" + line.slice("Listening on ".length);
    async function api(route, method = "GET") {
      const r = await fetch(origin + route, {
        method, headers: { Authorization: "Bearer " + operator, "Content-Type": "application/json" },
        body: method === "POST" ? JSON.stringify(input) : undefined,
        signal: AbortSignal.timeout(15000),
      });
      if (!r.ok) throw new Error(route + ": HTTP " + r.status);
      return r;
    }

    let websocketBytes = 0;
    if (mode !== "local") {
      browser = await chromium.launch({ channel: process.env.BROWSER_CHANNEL || undefined });
      const page = await browser.newPage();
      page.on("websocket", ws => {
        const count = ({payload}) => { websocketBytes += Buffer.byteLength(payload); };
        ws.on("framesent", count);
        ws.on("framereceived", count);
      });
      await page.goto(origin + "/worker");
      await page.getByLabel("Worker slots").selectOption(mode === "adaptive" ? "1" : "2");
      await page.getByLabel("Worker credential").fill(worker);
      await page.getByRole("button", { name: "Join", exact: true }).click();
      await page.getByText("Joined", { exact: true }).waitFor();
    }
    for (let rep = 0; rep <= reps; rep++) {
      const start = performance.now();
      const initialBytes = websocketBytes;
      const queued = await (await api("/api/v1/jobs", "POST")).json();
      const route = "/api/v1/jobs/" + queued.id;
      let status;
      do {
        status = await (await api(route)).json();
        if (performance.now() - start > 60000) throw new Error("job did not finish in 60 seconds");
        if (["QUEUED", "RUNNING"].includes(status.state)) await delay(10);
      } while (["QUEUED", "RUNNING"].includes(status.state));
      if (status.state !== "SUCCEEDED") throw new Error(JSON.stringify(status));
      const output = await (await api(route + "/result")).arrayBuffer();
      const elapsed = performance.now() - start;
      const sha = createHash("sha256").update(new Uint8Array(output)).digest("hex");
      process.stdout.write([name, mode, rep, rep === 0 ? "first-job" : "repeat",
        status.elapsed_ms, elapsed.toFixed(2), status.retries, sha, websocketBytes - initialBytes,
        status.local_tiles ?? status.local_ranges ?? (mode === "local" ? status.total : 0),
        status.browser_tiles ?? status.browser_ranges ?? (mode === "browser" ? status.total : 0),
        status.placement?.probes ?? 0].join(",") + "\n");
    }
  } finally {
    try {
      if (browser) await browser.close();
    } finally {
      if (child.pid && child.exitCode === null && child.signalCode === null) {
        const exited = once(child, "exit");
        child.kill("SIGTERM");
        const [code] = await exited;
        if (code !== 0) throw new Error("coordinator shutdown: " + code);
      }
    }
  }
}

(async () => {
  const outputFields = simulation ? "submit_to_json_ms,retries,json_sha256,ws_payload_bytes,local_ranges,browser_ranges"
    : "submit_to_png_ms,retries,png_sha256,ws_payload_bytes,local_tiles,browser_tiles";
  process.stdout.write("workload,mode,rep,phase,coordinator_ms," + outputFields + ",probes\n");
  const cases = simulation ? [["pi-sample", sample], ["pi-large", {...sample, samples: 50000000}]] : [
    ["small", { ...sample, width: 128, height: 96 }],
    ["sample", sample],
  ];
  const modes = simulation ? ["local", "browser"] : ["local", "browser", "adaptive"];
  for (const [name, input] of cases) {
    for (const mode of modes) await run(mode, name, input);
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
