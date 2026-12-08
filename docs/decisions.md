# Milestone 1 implementation notes

## Scheduling and recovery

One Go goroutine owns the mutable job and session registries. An HTTP request or socket reader submits a command to a 64-entry mailbox. Workers announce total free slots, and the engine subtracts outstanding reservations from negotiated capacity by clamping that announcement to the server's own count of remaining slots. Sending an assignment consumes one free slot. Heartbeats update session liveness, and a separate server clock governs task deadlines.

The ready queue contains tile indices and is bounded by the number of tiles. A lease is indexed by its random ID and is valid only for the matching job, task and live session. Expiry runs before each command and on a 100 ms tick. At the deadline a result is stale, even if it arrives before the next tick. Acceptance removes the lease and appends the validated tile in one state-loop command. Duplicate, expired, wrong-job, wrong-task and wrong-session submissions all receive a stale acknowledgement. Invalid data for a current lease consumes an attempt and triggers recovery. After the third unsuccessful attempt the whole job fails.

Pause revokes outstanding leases. A disconnect closes the session and requeues outstanding work. A stalled writer has a two-second write deadline, and a full 16-message outbound queue causes immediate session eviction. The server keeps up to 32 live sessions and the 32 most recent lost session summaries. A browser may close abruptly, so an eight-second heartbeat timeout covers connections that the transport still considers open.

Cancellation and job expiry revoke all leases and freeze the job state. The queue waits for consenting workers until the five-minute job deadline. A restart loses the in-memory registries.

## Admission and output

The coordinator admits one active job and up to 16 total jobs. It reserves the full raw iteration-buffer size at admission from a 64 MiB budget, including for terminal jobs, until eviction at 30 minutes. Metadata, transient HTTP responses and PNG encoding buffers sit outside that budget. The maximum tile count follows from the 2,048-pixel dimension cap and the 16-pixel minimum tile edge. API concurrency is capped at eight, and tile polling returns at most 32 accepted tiles per request. The engine exposes immutable accepted bytes for encoding outside the state loop.

The Go reference and browser use pixel centers and explicit double-precision multiplication steps. Admission also rejects finite coordinate endpoints whose span would overflow during pixel mapping. Floating-point differences near escape boundaries remain possible across runtimes. Pixels inside the iteration cap are black. Escaped pixels use RGB components `(9n, 5n, 13n) mod 256`, with opaque alpha. Structural checks verify byte length and iteration range. Trusted participants are still responsible for correct computation.

## Transport and consent

Operator HTTP requests use Bearer credentials. Worker sockets require an exact HTTP(S) origin match and a separate credential in the first frame within five seconds. Eight unauthenticated upgrades may be pending. The coordinator accepts only the bundled Mandelbrot kernel. The `supported_kernels` array uses versioned names such as `mandelbrot.v1`; assignments carry that name and integer `kernel_version: 1`. No-payload messages accept an omitted payload or an empty JSON object. Diagnostics are bounded and omit submitted data.

On Join the worker page opens a socket. Each assigned slot gets a fresh Dedicated Worker, which is terminated after result, error, cancellation or the watchdog deadline. Pause and Stop terminate all local threads immediately. Stop closes the socket directly so server disconnect handling recovers the leases. The client suppresses new work while hidden and requires manual Resume when visible. Session duration is a browser control, bounded to 1–60 minutes. The coordinator independently enforces heartbeat and job deadlines.

Milestone 1 uses fixed server limits. Loopback is the default. Binding beyond loopback is an explicit choice for trusted LAN experiments, where HTTP exposes credentials and input to anyone who can observe the traffic. Credentials generated at startup are shown only when the CLI detects an interactive terminal. For unattended runs both credentials must be provided via the environment. The result command creates a new file at the explicit output path and refuses to overwrite an existing one.

The only Go dependency is the pinned [coder/websocket module](https://pkg.go.dev/github.com/coder/websocket@v1.8.15), distributed under the ISC licence. Playwright is development-only. The product name comes from the display identity package, which also supplies both page templates and CLI help.

## Milestone 2 portable execution

The kernel source is freestanding C compiled by WASI SDK 34's Clang for `wasm32-unknown-unknown`. The build uses no syscalls, external imports or native libraries. The generated module is ignored by Git. The Go loader reads at most 64 KiB and refuses every SHA-256 except the pin in `internal/wasm/module.go`. Builds from a different compiler must reproduce the pin to run. The ABI and build flags are versioned with the source. [WASI SDK 34 release](https://github.com/WebAssembly/wasi-sdk/releases/tag/wasi-sdk-34).

A v1 job continues to require a JavaScript-capable browser worker. For v2 jobs, `--wasm-kernel` enables browser execution and `--local-slots 1–4` explicitly chooses coordinator-local execution. The scheduler checks each session's advertised kernels without changing the protocol envelope. The local executor uses the same ready, lease, result and cancel flow as browser workers. It waits for a cancelled attempt to exit before advertising that slot again. Only the engine can accept a result. Local placement is fixed at startup.

Browser mode serves one content-addressed module and verifies its integrity when a cold Dedicated Worker fetches it. The first successful tile returns the compiled module to the page so later worker threads can reuse it during the joined session. Concurrent cold slots may fetch and compile separately. Stopping the browser session terminates the threads and drops the in-memory cache. WASM compilation permission is limited to the kernel worker script, and JavaScript eval stays disabled.

Local mode compiles the module once and creates a new wazero instance for each attempt. The engine's cancellation messages and the local deadline cancel that attempt's context. The runtime limits linear memory to one page. The only new direct Go dependency is wazero v1.12.0, whose platform support adds a pinned indirect `golang.org/x/sys` dependency. Mode comparisons here verify output and cache behavior. Performance measurements remain later work. [wazero runtime configuration](https://pkg.go.dev/github.com/tetratelabs/wazero@v1.12.0).

## Milestone 3 adaptive placement

The existing fixed paths provide a baseline. Adaptive mode starts a local executor and enables compatible browser workers. Browser measurements come from bounded, real tile assignments after consent, with the first browser timing separated from its warm rate. The coordinator measures assignment-to-result wall time with its own clock. An effective rate folds in network and dispatch overhead because separately estimating bandwidth and latency from these samples would double-count the same time.

The scheduler estimates when each slot can finish pending work after its current lease. It compares the time for local slots alone with the time including browser slots. The model divides work approximately across slots, so it can be optimistic near the end of a job or when consecutive tiles have very different iteration counts. Shared PNG encoding and partitioning are outside the placement estimate. The status API reports estimated times and sample counts so operators can distinguish measurements from predictions.

A browser batch has one lease and contains the original tile rectangles. Its worker runs the shared module on those rectangles in order. The coordinator commits the whole result together. A malformed or stale batch contributes no tiles, and cancellation or disconnect returns all its pending tiles to the same bounded retry path. A compatible browser receives at most eight tiles per lease and 64 KiB of decoded results. The application logs neither credentials nor tile data.

## Milestone 4 seeded statistics

The new job leases contiguous sample index ranges through the same engine used for image tiles. The sample index and required seed are enough to reproduce a point. A browser can disappear mid-range, and the next attempt receives the same input. The coordinator validates the count against the range and sums it only after matching the current lease. This exact integer reduction is independent of result order. The coordinator retains only the aggregate and reports an estimate with an approximate confidence interval once every range succeeds.

Monte Carlo has its own pinned module because its input and output differ from Mandelbrot. Both use the same bounded allocator and WebAssembly execution path in each runtime. The Mandelbrot build still matches its original SHA-256. Local executors for both kernels share the same configured slot limit. Monte Carlo uses fixed-size pull scheduling. The Mandelbrot timing profile is specific to image work and is unavailable to numerical jobs.

Two builds of the local bundle with the same toolchains matched byte for byte. The package command includes upstream notices and never contacts a publishing service. Selecting terms and publishing remain the owner's decisions. The [benchmark report](../benchmarks/README.md) records the actual same-host comparison and its limits.

## Frontend toolchain

The coordinator and browser share an HTTP origin, including the worker socket and pinned kernel assets. The two application pages use strict TypeScript with native browser APIs. This keeps protocol and result contracts visible in the frontend source. The coordinator still validates untrusted input at runtime.

The compiler and tests use the existing development npm package. The build checks both the DOM and Dedicated Worker targets before copying emitted scripts into the Go embed directory. The JavaScript is checked in so the existing Go build and package script work from a checkout. The browser test command checks source-to-output parity. The change adds a compiler and keeps the served scripts compatible with the current script policy.
