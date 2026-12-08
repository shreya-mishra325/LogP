# Run LogP locally

From the bundle directory, start the coordinator with both approved WebAssembly modules and two local slots.

```sh
./logp serve --wasm-kernel kernels/mandelbrot.v2.wasm --monte-carlo-kernel kernels/montecarlo.pi.v1.wasm --local-slots 2
```

Use `logp.exe` if your bundle contains that filename. Keep the server running. In a second Bash or Zsh terminal in the same directory, enter the operator credential when prompted.

```sh
printf 'Operator credential: '
IFS= read -rs BROWSER_COMPUTE_OPERATOR_TOKEN
printf '\n'
export BROWSER_COMPUTE_OPERATOR_TOKEN
./logp submit --file examples/montecarlo-pi.json
```

Use the returned job ID to check the status and download the report to a new path.

```sh
JOB_ID='paste-the-returned-id'
./logp status --job "$JOB_ID"
./logp result --job "$JOB_ID" --out pi-result.json
```

For browser-only execution, omit `--local-slots 2` and join at `http://127.0.0.1:8080/worker` with the separate worker credential. Keep the Worker page visible while the job runs. The dashboard at `http://127.0.0.1:8080/` accepts the operator credential and job ID. The server defaults to the loopback interface and keeps job history in memory.
