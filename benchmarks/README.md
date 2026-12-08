# Same-host scheduling measurements

The coordinator, the browser and the operator client ran on the same Apple M5 Mac (10 logical CPUs, macOS 27.2 arm64). The build used Go 1.27.4 and the pinned Mandelbrot module. The client used Node.js 24.22.0 and Chrome 158.0.8127.108 with Playwright. The browser connected over IPv4 loopback. Each mode and workload had one fresh process run followed by ten repeated jobs in the same session. A fresh browser session had no cached compiled module. The local runtime compiled its module during coordinator startup, before the first timed submission.

- **Small:** 128 × 96 pixels, 12 tiles.
- **Sample:** 1024 × 768 pixels, 768 tiles.
- Both used the same bounds, 32-pixel tiles, 512 maximum iterations and the same WebAssembly bytes.
- The local and browser modes each had two slots. Adaptive mode had one local slot plus one browser slot and used the default 10% margin. A job the policy kept local could use one of those two configured slots.
- Coordinator time covers admission through the last accepted tile. Submit-to-PNG time includes HTTP polling (10 ms interval), PNG encoding and downloading the response. p95 uses the nearest rank.
- WebSocket payload bytes are observed application message payloads in both directions between submission and PNG download. They include encoded results and occasional heartbeats. HTTP responses, the module download, frame headers and TCP overhead are outside this counter.

Run the suite after generating the pinned module and installing the browser development dependencies.

```sh
go build -o logp ./cmd/coordinator
BROWSER_CHANNEL=chrome node browser/baseline.cjs > /tmp/logp-benchmark.csv
```

The [initial M2 baseline](same-host-m2.csv) records the two fixed modes before the adaptive implementation. The [M3 comparison](same-host-m3.csv) repeats the fixed modes and adds adaptive execution. Both preserve individual runs, including the first job of each configuration.

## M3 repeated-job results

| Workload | Mode | Coordinator median / p95 (ms) | Submit-to-PNG median / p95 (ms) | Median WebSocket payload bytes |
|---|---|---:|---:|---:|
| Small | Fixed local | 10 / 10 | 12.67 / 13.25 | 0 |
| Small | Fixed browser | 14 / 17 | 22.38 / 24.18 | 41,133 |
| Small | Adaptive | 19 / 20 | 23.66 / 24.31 | 0 |
| Sample | Fixed local | 618.5 / 635 | 645.16 / 657.18 | 0 |
| Sample | Fixed browser | 851.5 / 1,148 | 875.98 / 1,174.08 | 2,638,367.5 |
| Sample | Adaptive | 227 / 254 | 250.09 / 277.91 | 911,588.5 |

All runs produced the same PNG hash for a given workload and recorded zero retries. Adaptive left the small jobs on its single local slot. The fixed-local configuration could use both slots and finished those jobs faster. The repeated adaptive sample jobs completed 298–336 tiles in the browser. In a preliminary sweep with both profiling tiles drawn from the leading edge, the adaptive sample stayed local after profiling. This result is sensitive to which tiles provide the first estimates.

The timings cover this host, job input and configuration. A physical-device LAN comparison, round-robin baseline, injected network conditions, and complete measurements of network wire bytes and scheduler overhead remain open.

## M4 Monte Carlo results

The [raw M4 results](same-host-m4.csv) use the same Mac, toolchains, loopback connection, polling interval, warm-up procedure and two-slot budgets as the fixed M3 runs. The two workloads use seed 42 and 250,000 samples per range. The main measurement includes the final JSON download. The browser and local result hashes match for every run of each workload, with zero retries in the timed runs. Disconnect recovery is covered separately by the browser integration test.

| Samples | Mode | Coordinator median / p95 (ms) | Submit-to-JSON median / p95 (ms) | Median WebSocket payload bytes |
|---|---|---:|---:|---:|
| 2 million | Fixed local | 13 / 14 | 23.29 / 23.95 | 0 |
| 2 million | Fixed browser | 8 / 9 | 12.01 / 12.82 | 4,751 |
| 50 million | Fixed local | 339.5 / 340 | 344.28 / 349.41 | 0 |
| 50 million | Fixed browser | 217 / 223 | 222.04 / 233.63 | 119,731 |

Add `--monte-carlo` to repeat this matrix after building both kernels and the coordinator.

```sh
BROWSER_CHANNEL=chrome node browser/baseline.cjs --monte-carlo > /tmp/logp-monte-carlo.csv
```

Browser and coordinator times here reflect different runtimes on the same host. Separate-machine speedup remains unmeasured.
