const el = (id) => document.getElementById(id);
const tokenField = el("token");
const slots = el("slots");
const durationField = el("minutes");
const joinButton = el("join");
const pauseButton = el("pause");
const resumeButton = el("resume");
const stopButton = el("stop");
const jsKernel = "mandelbrot.v1";
const wasmKernel = "mandelbrot.v2";
const monteCarloKernel = "montecarlo.pi.v1";
const { wasmPath, wasmIntegrity, monteCarloPath, monteCarloIntegrity, batchTiles } = document.body.dataset;
const wasmAssets = new Map();
if (typeof WebAssembly === "object") {
    if (wasmPath && wasmIntegrity)
        wasmAssets.set(wasmKernel, { path: wasmPath, integrity: wasmIntegrity, version: 2 });
    if (monteCarloPath && monteCarloIntegrity) {
        wasmAssets.set(monteCarloKernel, { path: monteCarloPath, integrity: monteCarloIntegrity, version: 1 });
    }
}
for (let i = 1; i <= Math.min(4, navigator.hardwareConcurrency || 1); i++) {
    slots.add(new Option(String(i), String(i)));
}
let session;
const running = new Map();
let state = "Disconnected";
function updateControls() {
    el("status").textContent = state;
    el("active").textContent = String(running.size);
    joinButton.disabled = !!session || document.hidden;
    pauseButton.disabled = state !== "Joined";
    resumeButton.disabled = state !== "Paused" || document.hidden;
    stopButton.disabled = !session;
    for (const input of [tokenField, slots, durationField])
        input.disabled = !!session;
    el("remaining").textContent = session ?
        Math.max(0, Math.ceil((session.ends - performance.now()) / 1000)) + " s" : "—";
}
function send(type, payload) {
    const socket = session?.socket;
    if (socket?.readyState !== WebSocket.OPEN)
        return;
    if (socket.bufferedAmount > 4 * 96 * 1024) {
        stop("Connection stalled. Join again to continue.");
        return;
    }
    socket.send(JSON.stringify({ v: 1, type, payload }));
}
function remove(lease) {
    const task = running.get(lease);
    if (!task)
        return;
    clearTimeout(task.timeout);
    task.thread.terminate();
    running.delete(lease);
    updateControls();
}
function terminateAll() {
    for (const lease of running.keys())
        remove(lease);
}
function stop(reason) {
    const previous = session;
    session = undefined;
    terminateAll();
    state = reason;
    if (previous) {
        clearInterval(previous.heartbeat);
        clearInterval(previous.countdown);
        clearTimeout(previous.joinTimeout);
        previous.socket.close();
    }
    updateControls();
}
function pause() {
    if (state !== "Joined")
        return;
    state = "Paused";
    terminateAll();
    send("pause", {});
    updateControls();
}
function ready() {
    if (session && state === "Joined" && !document.hidden) {
        send("ready", { available_slots: session.limit - running.size });
    }
}
function assign(p) {
    const current = session;
    if (!current || state !== "Joined" || document.hidden)
        return;
    const sessionEnds = current.ends;
    if (performance.now() >= sessionEnds) {
        stop("Session limit reached.");
        return;
    }
    const { job_id, task_id, lease_id } = p;
    const lease = { job_id, task_id, lease_id };
    const asset = p.kernel === jsKernel ? undefined : wasmAssets.get(p.kernel);
    const wasm = asset && p.kernel_version === asset.version;
    const js = p.kernel === jsKernel && p.kernel_version === 1;
    if ((!wasm && !js) || running.size >= current.limit || running.has(lease_id)) {
        stop("Unexpected assignment.");
        return;
    }
    let thread;
    try {
        thread = new Worker(wasm ? "/wasm-kernel.js" : "/kernel.js");
    }
    catch {
        send("task_error", { ...lease, code: "worker", message: "Worker unavailable" });
        ready();
        return;
    }
    function finish({ type, ...fields }) {
        if (running.get(lease_id)?.thread !== thread)
            return;
        if (document.hidden) {
            pause();
            return;
        }
        if (performance.now() >= sessionEnds) {
            stop("Session limit reached.");
            return;
        }
        remove(lease_id);
        send(type, { ...lease, ...fields });
        ready();
    }
    const timeout = setTimeout(() => finish({ type: "task_error", code: "deadline", message: "Task deadline reached" }), p.deadline_ms);
    running.set(lease_id, { thread, timeout });
    thread.onmessage = ({ data }) => {
        if (running.get(lease_id)?.thread !== thread)
            return;
        if ("error" in data) {
            finish({ type: "task_error", code: "kernel", message: "WebAssembly preparation or execution failed" });
            return;
        }
        if (!(data instanceof ArrayBuffer) && data.module && p.kernel !== jsKernel) {
            current.modules.set(p.kernel, data.module);
        }
        const bytes = data instanceof ArrayBuffer ? data : data.bytes;
        const raw = new Uint8Array(bytes);
        let binary = "";
        for (let offset = 0; offset < raw.length; offset += 8192) {
            binary += String.fromCharCode(...raw.subarray(offset, offset + 8192));
        }
        const data_b64 = btoa(binary);
        finish({ type: "result", data_b64 });
    };
    thread.onerror = event => {
        event.preventDefault();
        finish({ type: "task_error", code: "kernel", message: "Kernel execution failed" });
    };
    try {
        if (wasm && p.kernel !== jsKernel) {
            const moduleAsset = { path: asset.path, integrity: asset.integrity, module: current.modules.get(p.kernel) };
            const request = p.kernel === monteCarloKernel
                ? { ...moduleAsset, kernel: p.kernel, params: p.params }
                : { ...moduleAsset, kernel: p.kernel, params: p.params, extraTiles: p.extra_tiles };
            thread.postMessage(request);
        }
        else {
            thread.postMessage(p.params);
        }
    }
    catch {
        finish({ type: "task_error", code: "worker", message: "Could not start the tile" });
    }
    updateControls();
}
joinButton.onclick = () => {
    if (session || document.hidden)
        return;
    let token = tokenField.value;
    const minutes = Number(durationField.value);
    if (!token || !Number.isInteger(minutes) || minutes < 1 || minutes > 60) {
        state = "Enter a credential and a session limit from 1 to 60 minutes.";
        updateControls();
        return;
    }
    tokenField.value = "";
    const url = new URL("/ws/v1/worker", location.href);
    url.protocol = location.protocol === "https:" ? "wss:" : "ws:";
    const socket = new WebSocket(url);
    const current = { socket, limit: Number(slots.value), modules: new Map(), ends: performance.now() + minutes * 60000 };
    session = current;
    state = "Connecting";
    current.countdown = setInterval(() => {
        if (performance.now() >= current.ends)
            stop("Session limit reached.");
        else
            updateControls();
    }, 250);
    current.joinTimeout = setTimeout(() => stop("Join timed out."), 6000);
    socket.onopen = () => {
        if (session !== current)
            return;
        const hello = { worker_token: token, slots: current.limit, supported_kernels: [jsKernel, ...wasmAssets.keys()] };
        if (wasmAssets.has(wasmKernel) && batchTiles === "true")
            hello.batch_tiles = true;
        send("hello", hello);
        token = "";
    };
    socket.onclose = () => {
        token = "";
        if (session === current)
            stop("Disconnected. Join again to continue.");
    };
    socket.onmessage = ({ data }) => {
        if (session !== current)
            return;
        const { type, payload } = JSON.parse(data);
        switch (type) {
            case "welcome":
                clearTimeout(current.joinTimeout);
                current.heartbeat = setInterval(() => send("heartbeat", {}), payload.heartbeat_ms);
                state = "Joined";
                if (document.hidden)
                    pause();
                else
                    ready();
                break;
            case "assign":
                assign(payload);
                break;
            case "cancel":
                remove(payload.lease_id);
                ready();
                break;
            case "error":
                stop(payload.message);
                break;
        }
        updateControls();
    };
    updateControls();
};
pauseButton.onclick = pause;
resumeButton.onclick = () => {
    if (state !== "Paused" || document.hidden)
        return;
    state = "Joined";
    send("resume", {});
    ready();
    updateControls();
};
stopButton.onclick = () => stop("Stopped");
document.addEventListener("visibilitychange", () => {
    if (document.hidden)
        pause();
    updateControls();
});
window.addEventListener("pagehide", () => stop("Stopped"));
updateControls();
export {};
