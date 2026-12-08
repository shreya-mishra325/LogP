<p align="center">
  <img src="docs/assets/banner.png" alt="LogP" width="100%">
</p>

# LogP

**Adaptive browser-based distributed computing.**

*Every browser is a potential compute node.*

> **Status: Milestone 4 prototype.** LogP renders Mandelbrot images and runs seeded Monte Carlo estimates of π on consenting browser workers, local WebAssembly slots, or both. LogP is a provisional name. The measurements use a single host, and multi-device evaluation remains pending.

## Overview

LogP is a self-hosted distributed computing prototype that lets consenting devices join a temporary compute cluster through a browser. An operator starts a lightweight Go coordinator, shares its worker page with trusted participants, submits a partitionable workload, and receives the assembled result.

Workers require no separately installed agent, container runtime or SSH setup. They execute approved CPU-bound tasks in dedicated browser workers. The coordinator tracks availability, assigns independent work units, handles interrupted execution and combines completed results.

The central research question is not simply whether computation can run in browsers. It is **when distributing computation is worth the cost**. A small job may complete faster locally than across several devices. A larger job may benefit from additional compute capacity, provided communication and scheduling overhead do not dominate. LogP aims to make this choice dynamically and evaluate it experimentally.

## Why LogP?

The working name is inspired by **LogP**, the parallel computation model introduced by David Culler and colleagues in *LogP: Towards a Realistic Model of Parallel Computation* (ACM PPoPP, 1993). Its parameters describe communication latency (**L**), processor overhead (**o**), the gap between consecutive message sends or receives (**g**), and the number of processors (**P**).

These ideas motivate our central question: when does additional computing capacity justify the cost of communication? The proposed runtime's scheduling model also accounts for heterogeneous worker speeds, queueing, payload sizes and module loading. It is inspired by LogP, not a formal implementation of the original mathematical model. The project name is provisional and does not imply affiliation with the authors.

## Motivation

Personal computers often have spare compute capacity, but pooling it typically requires installing software and configuring a shared environment. Browsers provide a widely available execution environment with worker threads and portable WebAssembly modules. At the same time, browsers are volatile workers: performance differs across devices, tabs can freeze or close, networks fluctuate, and a participant can leave at any moment.

LogP explores a narrow alternative for short-lived, trusted clusters. It is not a replacement for cloud computing, a dedicated HPC cluster, or a general-purpose distributed operating system. It is intended for independent, compute-heavy tasks with relatively small inputs and outputs.

## Intended applications

| Domain | Example workload | Scope |
|---|---|---|
| Scientific computing | Parameter sweeps, Monte Carlo simulations | Monte Carlo planned for v0.1 |
| Graphics | Tile-based fractal or image rendering | Mandelbrot is the first milestone |
| Media processing | Independent image transformations | Future candidate |
| Education | Parallel computing labs on existing devices | Initial deployment context |
| Data analysis | Independent numerical partitions | Future candidate |
| ML infrastructure | Independent small-model CPU inference | Exploratory, not part of v0.1 |

Suitable workloads can be partitioned without frequent inter-task communication, are deterministic or reproducibly seeded, and can be safely retried. Sensitive inputs, tightly coupled simulations and arbitrary stateful applications are outside the first release.

## Design principles

- **Zero-install participation:** a worker joins through a browser link; the operator runs one coordinator executable.
- **Explicit consent:** no computation or performance calibration before Join. Participants control concurrency and session duration and can stop immediately.
- **Elastic participation:** browser sessions can join and leave during a job; abandoned work becomes available again.
- **Correctness before speed:** server-owned leases, bounded retries and one accepted output per logical task in a coordinator lifetime.
- **Cost-aware execution:** compare local and hybrid execution instead of distributing every job indiscriminately.
- **Portable computation:** the same approved WebAssembly module runs in the browser and on the coordinator.
- **Small operational footprint:** no external database, message broker, Kubernetes or worker installation required for the planned first release.
- **Evidence over claims:** reproducible tests and benchmark data determine whether the proposed scheduling policy is useful.

## Architecture

```mermaid
flowchart TD
    OP[Operator CLI / web interface] -->|Authenticated HTTP| API[Go coordinator]
    API --> E[Single-owner execution engine]
    E --> J[Job registry and partitioner]
    E --> S[Scheduler and ready queue]
    E --> R[Lease and recovery manager]
    P[Performance profiler - M3] --> S
    S <-->|JSON v1 over WebSocket| B1[Browser session A]
    S <-->|JSON v1 over WebSocket| B2[Browser session B]
    B1 --> W1[Dedicated worker pool]
    B2 --> W2[Dedicated worker pool]
    W1 --> K1[Approved JS / WASM kernel]
    W2 --> K2[Approved JS / WASM kernel]
    S -->|M2 fixed local mode| L[Local WASM executor]
    L --> A
    K1 --> A[Result acceptance and aggregation]
    K2 --> A
    L --> A
    A --> O[Final output / live progress]
```

The original fixed pull modes remain available. Adaptive mode measures WebAssembly lease completions and decides whether to add browser slots to the local executor.

| Component | Responsibility |
|---|---|
| Coordinator | HTTP API, browser assets, job admission, worker session management |
| Partitioner | Convert input into deterministic, independently executable tasks |
| Scheduler | Match available worker slots to ready tasks; later estimate local/remote cost |
| Transport | Authenticated, bounded WebSocket messages, heartbeats, backpressure |
| Browser runtime | Dedicated Worker pool, explicit resource controls, deadlines, cancellation |
| Recovery manager | Track task leases, detect expired or disconnected workers, requeue safely |
| Aggregator | Validate task identity and result shape, accept once, reconstruct output |
| Profiler (M3) | Track WebAssembly lease duration and effective throughput, including transport overhead |

The Go coordinator uses a single goroutine to own mutable scheduling state. Network readers and writers communicate with this engine through bounded commands and events. Expensive computation and socket I/O must not block the state loop. This provides a straightforward consistency model without introducing distributed consensus. The coordinator remains a single failure domain.

## Execution lifecycle

1. Start the coordinator on the operator's machine and obtain separate operator and worker credentials.
2. Open the worker page on trusted devices. Choose resource limits and explicitly join.
3. Submit a supported job. The partitioner creates deterministic work units and places them in a bounded queue.
4. Workers announce their available slots. The scheduler issues tasks with a unique lease and deadline.
5. Dedicated Workers execute the approved kernel and return their result to the coordinator.
6. The coordinator checks the live lease, worker session, task identity and result structure before committing the output.
7. If a worker disconnects, pauses or exceeds its lease, unfinished tasks are retried within the job's attempt and time limits.
8. Accepted outputs are assembled into the final artifact and reflected in the operator interface.

```mermaid
stateDiagram-v2
    [*] --> Pending
    Pending --> Leased: assign current lease
    Leased --> Completed: accept valid live result
    Leased --> Pending: expiry / disconnect / error
    Leased --> Failed: retry budget exhausted
    Pending --> Cancelled: job cancelled
    Leased --> Cancelled: revoke lease
    Completed --> [*]
    Failed --> [*]
    Cancelled --> [*]
```

Execution attempts can occur more than once. Result acceptance is at most once per logical task within the lifetime of the coordinator. This is not exactly-once execution and does not survive a coordinator restart. Kernels must be pure and safe to retry. Structural result validation cannot establish that an untrusted worker performed the computation correctly.

## Communication protocol

Browser workers use versioned JSON text frames over WebSockets. The HTTP operator API is separate from the worker transport. Each worker session has a server-issued identity; each assignment has an independent lease ID.

```json
{
  "v": 1,
  "type": "ready",
  "request_id": "example-request",
  "payload": { "available_slots": 2 }
}
```

| Message | Purpose |
|---|---|
| `hello`, `welcome` | Authenticate and negotiate worker capacity and time limits |
| `ready`, `assign` | Announce available slots and issue work |
| `heartbeat` | Monitor session liveness; does not renew a task lease |
| `result`, `result_ack` | Submit and acknowledge accepted, stale or invalid output |
| `task_error`, `cancel` | Report failure or revoke an assignment |
| `pause`, `resume`, `leave` | Control participation explicitly |
| `error` | Report bounded protocol diagnostics |

The protocol rejects expired, duplicate and wrong-session results. Message sizes, worker slots, queues, retained results and retries are bounded. The proposed defaults and exact payload contracts are defined in [SPEC.md](SPEC.md).

## Scheduling research

### M1: availability-driven execution

A pull scheduler assigns pending tasks to connected workers that declare free slots. It provides a simple baseline and naturally accommodates variable worker completion rates. Each assignment is leased and may be reissued when it expires. No adaptive performance claim is made for this stage.

### M2: portable kernels

The browser WebAssembly API and the local Go runtime (wazero) execute the same pinned Mandelbrot module. Both use a 64-byte little-endian tile ABI. A browser session keeps the compiled module in memory after the first successful tile, and the coordinator-local runtime compiles once per coordinator instance. Dedicated Workers provide cancellation boundaries in the browser. The Go executor uses context cancellation and a one-page memory limit.

### M3: adaptive placement and partitioning

For a candidate worker `i`, the initial cost model is:

```text
T_i = Q_i + L_i + D_i / B_i + W / R_i + M_i
```

| Term | Interpretation |
|---|---|
| `Q_i` | Estimated queue/slot waiting time |
| `L_i` | Fixed communication and assignment overhead |
| `D_i / B_i` | Estimated input/output transfer time |
| `W / R_i` | Work estimate divided by measured per-kernel throughput |
| `M_i` | Module loading cost on a cache miss |

The prototype estimates queue delay from work already assigned to each slot. It uses the coordinator's measured lease wall time to estimate an effective service rate that includes compute, dispatch and transport. Initial browser assignments can include module loading, so the first measurement is reported separately and a second successful tile supplies the first warm rate. Browser profiling uses tiles of a sufficiently large submitted job after explicit consent.

The scheduler compares estimated completion time for the remaining work under local-only and hybrid placement. It admits extra browser work when the predicted saving exceeds the configured margin (default 10%). Partitioning is complete when the decision is made. Final PNG assembly is shared by the two modes. Faster workers can receive larger batches of existing tiles, up to eight under one lease and deadline. The operator can inspect the current decision and accepted tile counts in the dashboard and the underlying estimates and sample counts through `status`.

Offloading, heterogeneous scheduling and dynamic partitioning are established research topics. The experiment is whether this approach improves completion time on temporary, small browser clusters.

## Flagship workload: Mandelbrot rendering

Mandelbrot rendering offers a deterministic parallel workload with a visual correctness check. Each tile covers a rectangular region of the image. A worker computes escape iteration counts using the same coordinate mapping and iteration limit as the reference implementation. Results are returned as little-endian 16-bit iteration counts in row-major order. The coordinator validates bounds and assembles the image using a deterministic palette.

The demonstration and its planned extensions:

- Submit a rendering job and watch accepted tiles appear on a live canvas.
- Join another consenting device and observe actual task assignments and worker throughput.
- Disconnect a worker with unfinished tasks; observe recovery and reassignment.
- Compare the final image with a reference implementation.
- In M3, vary the workload or network conditions to show why local execution can outperform distribution for small jobs.

The operator view polls the coordinator for real accepted tiles, retries, elapsed time and worker status. The live canvas and PNG use the same palette. Pixels reaching the iteration cap are black. Escaped pixels use RGB values `(9n, 5n, 13n) mod 256` for iteration count `n`.

## Second workload: estimating π

The Monte Carlo job gives each worker an independent range of pseudorandom points. The seed and sample index determine each point, so a retry visits exactly the same points. Workers return integer counts of hits inside a quarter circle. The coordinator adds the counts and reports an estimate of π and a 95% Wilson interval. With the example seed of 42, two million points yield **1,571,210 hits** and **π ≈ 3.14242**. [NIST Wilson interval](https://www.itl.nist.gov/div898/handbook/prc/section2/prc241.htm)

![LogP dashboard showing a completed Monte Carlo estimate, its uncertainty interval and the accepted sample ranges](docs/montecarlo-m4.png)

The completed canvas and server-reported counts below come from the Chromium integration test.

![Coordinator showing completed Mandelbrot tiles and worker session status](docs/coordinator-m1.png)

## Technology stack

| Layer | Selected technology |
|---|---|
| Coordinator, CLI, scheduler | Go, standard library, goroutines and channels |
| Worker transport | `github.com/coder/websocket` (pinned dependency) |
| Browser runtime | Strict TypeScript, Go-rendered HTML, CSS, Dedicated Workers |
| Portable kernels (M2) | Freestanding C compiled to WebAssembly with an explicit bounded ABI |
| Local execution (M2) | wazero v1.12.0 |
| Visualization | Canvas; embedded static assets |
| Testing | Go tests, race detector, Playwright for browser integration |
| Initial state | In-memory, bounded |

The primary language is Go. The browser uses native web APIs, with TypeScript as a build-time check for the frontend.

## Repository structure and planned additions

```text
cmd/coordinator/          CLI entry point
internal/server/       HTTP API, auth, WebSocket transport
internal/engine/       scheduler, state machine, registry, leases
internal/protocol/     typed envelopes and validation
internal/workload/     partitioners, reference kernels, aggregation
internal/web/          embedded pages, styles and generated JavaScript
frontend/              TypeScript sources and browser message types
internal/identity/     display identity and CLI label
internal/wasm/         pinned module loader and wazero executor
kernels/               freestanding Mandelbrot source and build script
browser/               development-only Chromium integration tests
examples/              sample job inputs and walkthroughs
benchmarks/            methodology, scripts, measured results
research/              related work and experiments
docs/                  architecture decisions and limitations
README.md
SPEC.md
```

The benchmark directory contains measurements and instructions to reproduce them. The research references are listed below.

## Getting started

The source entry point and protocol identifiers are intentionally independent of the product name. The executable can be named `logp` for now (`logp.exe` on Windows).

Use Go 1.25 or newer and a browser with Dedicated Workers and WebSockets. The coordinator embeds all runtime web assets. Start it from an interactive terminal to see the generated credentials, or provide both credential environment variables for unattended runs. The default address is `http://127.0.0.1:8080`.

```sh
go run ./cmd/coordinator serve
```

In a second terminal, load the displayed operator credential into the CLI environment without placing it in shell history. This example works in Bash and Zsh.

```sh
printf 'Operator credential: '
IFS= read -rs BROWSER_COMPUTE_OPERATOR_TOKEN
printf '\n'
export BROWSER_COMPUTE_OPERATOR_TOKEN
go run ./cmd/coordinator submit --file examples/mandelbrot.json
```

Copy the returned `id` into `JOB_ID`. Before joining a worker, `status` should show `QUEUED` and zero accepted tiles. Open the operator view at `http://127.0.0.1:8080/`, enter the operator credential and job ID, then choose **Watch**. Open `http://127.0.0.1:8080/worker` in a separate window, enter the worker credential, choose a slot count, and select **Join**. Keep the worker page visible. The operator canvas fills as tiles arrive.

```sh
JOB_ID='paste-the-returned-job-id-here'
go run ./cmd/coordinator status --job "$JOB_ID"
```

After the job reaches `SUCCEEDED`, save the PNG to a new path.

```sh
go run ./cmd/coordinator result --job "$JOB_ID" --out output.png
```

To cancel a queued or running job, set `JOB_ID` to that job and run the cancel command.

```sh
go run ./cmd/coordinator cancel --job "$JOB_ID"
```

For a second laptop on a trusted private LAN, stop the loopback instance and start the coordinator with:

```sh
go run ./cmd/coordinator serve --listen 0.0.0.0:8080
```

Reload the newly issued operator credential in the terminal and dashboard after restarting. Open `http://<coordinator-LAN-IP>:8080/worker` on the second laptop. Enter the new worker credential and select **Join**. Keep both worker pages visible while submitting the example again from the coordinator host. The dashboard lists both sessions. For a longer recovery exercise, submit a larger fixture after the first job ends.

```sh
sed -e 's/"width":1024/"width":2048/' -e 's/"height":768/"height":2048/' \
    -e 's/"max_iter":512/"max_iter":2048/' -e 's/"tile_size":32/"tile_size":64/' \
    examples/mandelbrot.json > /tmp/mandelbrot-recovery.json
go run ./cmd/coordinator submit --file /tmp/mandelbrot-recovery.json
```

Watch the new job ID and close one worker while its active tile count is positive. The dashboard should show the lost session and a retry while the other worker continues. Test **Pause**, **Resume** and **Stop** on the worker page. Switching away from a worker tab should pause it until explicit Resume. Plain HTTP exposes traffic on the LAN. Use non-sensitive inputs and keep the coordinator off the public internet.

### Run the portable kernel

Go remains the coordinator build tool. To enable the optional WebAssembly kernel, first generate the ignored module file with the Clang from [WASI SDK 34](https://github.com/WebAssembly/wasi-sdk/releases/tag/wasi-sdk-34). The build targets freestanding WebAssembly and uses no WASI imports.

```sh
WASM_CLANG=/path/to/wasi-sdk-34/bin/clang sh kernels/build.sh
go run ./cmd/coordinator serve --wasm-kernel kernels/mandelbrot.v2.wasm
```

In browser mode, open `/worker` and select **Join** as above. In a second terminal, load the operator credential and submit the WebAssembly sample.

```sh
go run ./cmd/coordinator submit --file examples/mandelbrot-wasm.json
```

For coordinator-local execution, stop the server and restart it with a fixed slot count.

```sh
go run ./cmd/coordinator serve --wasm-kernel kernels/mandelbrot.v2.wasm --local-slots 2
```

Reload the operator credential and submit the same sample. The coordinator executes v2 tiles without a joined browser. To compare the modes, download each completed job to a different path and run `cmp browser.png local.png`. The v1 sample still uses JavaScript in a consenting browser. The runtime never automatically changes a job's kernel.

### Run adaptive placement

Build the portable kernel as above. Start the coordinator with local slots and adaptive mode enabled.

```sh
go run ./cmd/coordinator serve --wasm-kernel kernels/mandelbrot.v2.wasm --local-slots 2 --adaptive
```

Join a browser worker at `/worker`, then submit `examples/mandelbrot-wasm.json`. Use the same operator credential and job ID to watch progress at `/` or through `go run ./cmd/coordinator status --job "$JOB_ID"`. Small jobs can finish entirely on the coordinator. On larger jobs the dashboard reports whether browser assistance was selected and how many tiles each side completed. Set `--hybrid-margin 0.20` to require a predicted improvement above 20%.

### Run the Monte Carlo example

After building the pinned modules, start the coordinator with a local slot for the numerical job.

```sh
go run ./cmd/coordinator serve --monte-carlo-kernel kernels/montecarlo.pi.v1.wasm --local-slots 1
```

Load the displayed operator credential in a second terminal as above, then submit the example.

```sh
go run ./cmd/coordinator submit --file examples/montecarlo-pi.json
```

Check the returned job ID in the dashboard or with the CLI. Once the job succeeds, save its JSON report.

```sh
JOB_ID='paste-the-returned-job-id-here'
go run ./cmd/coordinator status --job "$JOB_ID"
go run ./cmd/coordinator result --job "$JOB_ID" --out pi-result.json
```

For browser-only execution, omit `--local-slots 1` and join a visible Worker page. Supply both `--wasm-kernel` and `--monte-carlo-kernel` to enable both workloads on one coordinator. Monte Carlo uses fixed-size pull scheduling. Mandelbrot continues to support adaptive placement and variable batch sizes.

### Build a local bundle

Use the same Go and WASI SDK toolchains to reproduce the bundle. The output includes the coordinator, both pinned modules, sample jobs, quick-start instructions and dependency notices.

```sh
WASM_CLANG=/path/to/wasi-sdk-34/bin/clang sh scripts/package.sh /tmp/logp-local
```

Choose a new output directory. See [bundle usage](docs/install.md) to run the executable from that directory.

### Develop the frontend

Edit the TypeScript in `frontend/`. The dashboard and worker page share types for job status, leases and results. Dedicated Workers have a separate compiler configuration with worker-specific browser APIs. The pages and styles live in `internal/web/`.

```sh
npm --prefix browser ci
npm --prefix browser run build:frontend
npm --prefix browser run check:frontend
```

Commit the generated files in `internal/web/` with any TypeScript changes. Go embeds those files, so running or packaging the coordinator from a checkout still uses the Go build alone. The browser test command verifies that the embedded scripts match their source before running Playwright.

## Safety, privacy and resource limits

- No hidden background computation, anonymous public workers, cryptomining or automatic participation.
- No arbitrary uploaded scripts or WASM in v0.1. Only known, versioned and approved kernels.
- Default one worker slot, maximum four per session, capped by reported capability; default 15-minute session. Participant controls may pause, resume or stop work. Visibility loss pauses computation by default, with explicit resume.
- Separate operator and worker credentials, strict same-origin WebSocket checks, no permissive CORS, no credential URLs or persistent browser storage. Loopback binding by default.
- Bound task duration, retry attempts, job size, worker count, queues and retained data. Reject excessive requests rather than allocate indefinitely.
- Workers can see the inputs they receive. Trust the participants and avoid confidential data. Structural checks are not protection from fabricated mathematical outputs.
- Browser freezing, power management, thermal throttling and network loss can interrupt work; leases let the coordinator reject stale results and reassign tasks. No guarantee of mobile performance.
- In-memory coordination means a coordinator crash loses current jobs. Durable recovery, coordinator redundancy and public security hardening are separate future work.

See [SPEC.md](SPEC.md) for the detailed trust model, protocol limits, error handling and cancellation semantics.

## Evaluation plan

The aim is to demonstrate real usefulness, not merely successful distribution. Compare the following under equivalent kernels, workload and declared concurrency:

| Baseline | Question |
|---|---|
| Optimized local multithreading | Is distributed execution worthwhile at all? |
| Distributed round-robin | Does a simple static policy suffice? |
| Distributed fixed-size pull | Does availability alone provide good balancing? |
| Adaptive hybrid scheduling | Does cost-aware placement and batch sizing improve outcomes? |

Test different worker counts, mixed device capabilities, workload sizes, computation-to-transfer ratios, cold and warm module caches, latency and worker loss. Record end-to-end latency, median and p95 completion time, spread, throughput, actual network bytes, worker busy time, retry counts, recovery time and scheduling overhead. Define speedup as local baseline duration divided by policy duration. Report hardware, browser versions, topology, repetitions (target at least ten per configuration when feasible), warm-up, raw results and failures. A browser-context test on a single host demonstrates the protocol, not multi-device speedup. Compare against an optimized local implementation using the same WASM module in M3.

**Current benchmark status:** same-host timings for fixed local, fixed browser and adaptive Mandelbrot execution, plus fixed local and browser Monte Carlo execution. Multi-device trials, the round-robin comparison and the full benchmark matrix remain open. See the [benchmark methodology and results](benchmarks/README.md).

### Testing gates

```sh
go test ./...
go test -race ./...
go vet ./...
go build -o logp ./cmd/coordinator
```

Run the browser suite after building the coordinator. Node.js and Playwright are development dependencies.

```sh
npm --prefix browser ci
(cd browser && npx playwright install chromium)
npm --prefix browser test
```

To use a locally installed Google Chrome, set the browser channel.

```sh
BROWSER_CHANNEL=chrome npm --prefix browser test
```

To exercise the WebAssembly and adaptive browser paths, generate the module before running the Go tests and then select the artifact for Playwright. If the artifact is absent the Go suite skips its module-dependent tests explicitly.

```sh
go test ./...
BROWSER_COMPUTE_TEST_WASM="$PWD/kernels/mandelbrot.v2.wasm" \
  BROWSER_COMPUTE_TEST_MONTE_CARLO_WASM="$PWD/kernels/montecarlo.pi.v1.wasm" npm --prefix browser test
```

The Go tests exercise lease expiry, stale and duplicate results, bounded retries, cancellation, resource caps, transport validation and PNG assembly. The Playwright suite uses two independent Chromium browser contexts and checks consent, real tile execution, disconnect recovery, the full iteration buffer, PNG pixels, the dashboard canvas and worker controls. The Go test, race, vet and build commands passed on macOS arm64 with Go 1.25.11. The M1 Playwright run passed with Node.js 24.22.0 and Chrome 158.0.8127.37 on one host. For M2, the Go test, race, vet and build commands passed on macOS arm64 with Go 1.27.4. All three WebAssembly Playwright tests passed with Node.js 24.22.0 and Chrome 158.0.8127.108 on one host. They compare the browser and local iteration buffers and PNG bytes, check compiled-module reuse after the first tile, and verify that changed module bytes are rejected. The M3 WebAssembly suite passed all five tests, including small-job local placement, bounded profiling on a larger job, and packed browser results. The Go tests, race detector, vet and build passed on the same Go 1.27.4 host. The M4 suite checks seeded counts across Chromium and wazero after a worker disconnect and verifies the numeric dashboard and CLI JSON download. A separate physical-device LAN test is still pending. See [implementation notes](docs/decisions.md).

## Roadmap

| Milestone | Deliverable | Status |
|---|---|---|
| M1 — Foundation | Go coordinator, browser JS worker pool, fixed tiles, pull scheduling, leases, real Mandelbrot output and recovery | Prototype implemented |
| M2 — Portable execution | Approved WASM kernel, module caching, matching local executor | Prototype implemented |
| M3 — Adaptive scheduling | Worker profiling, cost-aware local/hybrid choice, dynamic batches, comparative experiments | Prototype implemented, same-host measurements recorded |
| M4 — Evaluation and release | Seeded Monte Carlo workload, raw benchmark data, documentation, local bundle | Prototype implemented, multi-device evaluation and publication pending |

The v0.1 target includes all four milestones. WebRTC/P2P, decentralized coordination, GPU acceleration, arbitrary-code execution, public volunteer networks, financial incentives, distributed storage and general DAG orchestration are not part of this target. They require separate design and safety decisions.

## Related work and research foundations

LogP is an independent project proposal in an established research area. Browser-based volunteer computing, WebAssembly offloading and adaptive scheduling are not new. The purpose of this project is to investigate a focused implementation and publish reproducible evidence of its trade-offs, rather than claim to have invented browser computing.

| Research / system | Relevance |
|---|---|
| Culler et al., *LogP: Towards a Realistic Model of Parallel Computation*, ACM PPoPP 1993 | Foundational communication-cost model inspiring the working name and cost-aware research direction |
| [Pando: Personal Volunteer Computing in Browsers](https://arxiv.org/abs/1803.08426), Lavoie et al., ACM Middleware 2019 ([code](https://github.com/elavoie/pando-computing)) | Personal browser-based parallel computation, dynamic participation and workloads including image processing |
| [Wasimoff: Distributed Computation Offloading Using WebAssembly in the Browser](https://www.fdr.uni-hamburg.de/record/14052), University of Hamburg, 2024 ([code](https://github.com/wasimoff/wasimoff)) | Closest architectural precedent: portable task execution and heterogeneous browser resources |
| [Opportunistic Distributed Computation Offloading using WebAssembly](https://www.inf.uni-hamburg.de/en/inst/ab/dos/teaching/theses/abschlussarbeitenprofile/2023/ma-anton-semjonov.html), Anton Semjonov, University of Hamburg, 2023 | Thesis underlying Wasimoff; future-work questions on context-aware scheduling and dynamic offloading |
| [Kuack](https://github.com/kuack-io/kuack) | Kubernetes integration with browser-based WASM workers |
| [WASMHive](https://github.com/WASMHive/WASMHive-Runtime) | Browser MapReduce using WebAssembly and WebRTC |
| [SwarmCompute](https://github.com/itsoumya-d/swarmcompute) | Related Go and browser-based WASM compute mesh |

Our intended emphasis is the explicit choice between local and hybrid execution, measured in temporary trusted clusters with a small self-contained coordinator. This is a design distinction to investigate, not an exhaustive novelty finding or a verified performance advantage. No affiliation with the above research institutions is implied.

Technical references: [MDN Web Workers](https://developer.mozilla.org/en-US/docs/Web/API/Web_Workers_API), [Page Visibility API](https://developer.mozilla.org/en-US/docs/Web/API/Page_Visibility_API), [Chrome Page Lifecycle](https://developer.chrome.com/docs/web-platform/page-lifecycle-api), [wazero](https://wazero.io/), [coder/websocket](https://github.com/coder/websocket).

## Documentation and licence

[Technical specification](SPEC.md) defines the detailed architecture, protocol, state machine, workload contract, security model and test criteria. Implementation decisions and any changes to that contract should be documented as work progresses.

Apache-2.0 is the proposed licence, pending maintainer approval and inclusion of the licence text. The project is not yet released under that licence. Third-party dependencies and research remain subject to their respective licences and attribution requirements.
