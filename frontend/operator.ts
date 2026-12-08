export {};

const el = <T extends HTMLElement = HTMLElement>(id: string) => document.getElementById(id) as T;
const tokenField = el<HTMLInputElement>("token");
const jobField = el<HTMLInputElement>("job");
const cancelButton = el<HTMLButtonElement>("cancel");
const downloadButton = el<HTMLButtonElement>("download");

interface Watch {
  token: string;
  path: string;
  cursor: number;
  controller: AbortController;
  timer?: number;
  initialized?: boolean;
  report?: PiReport;
}

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}
const canvas = el<HTMLCanvasElement>("image");
const context = canvas.getContext("2d")!;
let watch: Watch | undefined;

async function api(current: Watch, path: string, method = "GET") {
  const response = await fetch(path, {
    method, headers: {Authorization: "Bearer " + current.token},
    signal: AbortSignal.any([current.controller.signal, AbortSignal.timeout(10000)])
  });
  if (!response.ok) {
    const error = await response.json() as {error: string};
    throw new Error(error.error);
  }
  return response;
}

function paint(tile: ResultTile, maxIter: number) {
  const image = context.createImageData(tile.w, tile.h);
  const data = atob(tile.data_b64);
  for (let i = 0; i < data.length / 2; i++) {
    const n = data.charCodeAt(i * 2) + 256 * data.charCodeAt(i * 2 + 1);
    if (n !== maxIter) {
      image.data[4 * i] = 9 * n % 256;
      image.data[4 * i + 1] = 5 * n % 256;
      image.data[4 * i + 2] = 13 * n % 256;
    }
    image.data[4 * i + 3] = 255;
  }
  context.putImageData(image, tile.x, tile.y);
}

async function poll(current: Watch) {
  try {
    const workers = await (await api(current, "/api/v1/workers")).json() as WorkerStatus[];
    if (current !== watch) return;
    const counts = {active: 0, idle: 0, paused: 0, lost: 0};
    el("workers").replaceChildren(...workers.map(worker => {
      counts[worker.state]++;
      const li = document.createElement("li");
      li.textContent = (worker.local ? "coordinator" : worker.session_id) + " · " + worker.state + " · " + worker.active + "/" + worker.slots;
      return li;
    }));
    el("counts").textContent = Object.entries(counts).map(([name, count]) => count + " " + name).join(" · ");
    if (!current.path) { el("status").textContent = "Watching worker sessions"; return; }
    const job = await (await api(current, current.path)).json() as JobStatus;
    if (current !== watch) return;
    const input = job.input;
    const simulation = input.kernel === "montecarlo.pi.v1";
    el("accepted-label").textContent = simulation ? "Accepted sample ranges" : "Accepted tiles";
    if (!current.initialized && !simulation) {
      canvas.width = input.width;
      canvas.height = input.height;
      canvas.hidden = false;
      current.initialized = true;
    }
    el("status").textContent = job.reason ? job.state + " · " + job.reason : job.state;
    el("accepted").textContent = job.accepted + "/" + job.total;
    const p = job.placement;
    el("placement").hidden = !p;
    if (p) {
      el("placement").textContent = p.mode + " · " + p.reason +
        " · " + (job.local_tiles || 0) + " local / " + (job.browser_tiles || 0) + " browser tiles";
    }
    el("retries").textContent = String(job.retries);
    el("elapsed").textContent = (job.elapsed_ms / 1000).toFixed(1) + " s";
    cancelButton.disabled = !["QUEUED","RUNNING"].includes(job.state);
    downloadButton.disabled = job.state !== "SUCCEEDED";
    if (simulation) {
      if (job.state === "SUCCEEDED" && !current.report) {
        const report = await (await api(current, current.path + "/result")).json() as PiReport;
        if (current !== watch) return;
        current.report = report;
        const [lower, upper] = report.confidence_95;
        el("simulation-result").textContent = "π ≈ " + report.pi.toFixed(6) +
          " · 95% interval " + lower.toFixed(6) + "–" + upper.toFixed(6) +
          " · " + report.inside + " / " + report.samples + " inside";
        el("simulation-result").hidden = false;
      }
      return;
    }
    for (let batch = 0; batch < 8 && current.cursor < job.accepted; batch++) {
      const page = await (await api(current, current.path + "/tiles?cursor=" + current.cursor)).json() as TilePage;
      if (current !== watch) return;
      for (const tile of page.tiles) paint(tile, input.max_iter);
      current.cursor = page.next_cursor;
    }
  } catch (error) {
    if (current === watch) el("status").textContent = errorMessage(error);
  } finally {
    if (current === watch) current.timer = setTimeout(() => poll(current), 1000);
  }
}

el("watch").onclick = () => {
  const token = tokenField.value || watch?.token;
  if (!token) { el("status").textContent = "Enter an operator credential."; return; }
  if (watch) { clearTimeout(watch.timer); watch.controller.abort(); }
  tokenField.value = "";
  const id = jobField.value.trim();
  watch = {token, path: id ? "/api/v1/jobs/" + encodeURIComponent(id) : "", cursor: 0, controller: new AbortController()};
  canvas.hidden = true;
  el("simulation-result").hidden = true;
  el("placement").hidden = true;
  for (const id of ["accepted", "elapsed", "retries"]) el(id).textContent = "—";
  cancelButton.disabled = downloadButton.disabled = true;
  poll(watch);
};
cancelButton.onclick = async () => {
  const current = watch;
  if (!current?.path) return;
  try { await api(current, current.path + "/cancel", "POST"); }
  catch (error) { if (current === watch) el("status").textContent = errorMessage(error); }
};
downloadButton.onclick = async () => {
  const current = watch;
  if (!current?.path) return;
  try {
    const blob = await (await api(current, current.path + "/result")).blob();
    if (current !== watch) return;
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = blob.type === "application/json" ? "montecarlo-pi.json" : "mandelbrot.png";
    a.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  } catch (error) { if (current === watch) el("status").textContent = errorMessage(error); }
};
