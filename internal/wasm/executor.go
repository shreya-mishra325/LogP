package wasm

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"browsercompute.local/runtime/internal/workload"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

// Executor owns one compiled module and creates an isolated instance per attempt.
type Executor struct {
	runtime  wazero.Runtime
	compiled wazero.CompiledModule
}

func NewExecutor(ctx context.Context, module *Module) (*Executor, error) {
	config := wazero.NewRuntimeConfig().WithMemoryLimitPages(1).WithCloseOnContextDone(true)
	runtime := wazero.NewRuntimeWithConfig(ctx, config)
	compiled, err := runtime.CompileModule(ctx, module.data)
	if err != nil {
		_ = runtime.Close(ctx)
		return nil, fmt.Errorf("compile Mandelbrot WebAssembly: %w", err)
	}
	return &Executor{runtime: runtime, compiled: compiled}, nil
}

func (e *Executor) Close(ctx context.Context) error { return e.runtime.Close(ctx) }

func (e *Executor) Render(ctx context.Context, p workload.Params) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p.Kernel != workload.WasmKernel || p.Input.Validate() != nil ||
		p.W < 1 || p.W > 64 || p.H < 1 || p.H > 64 ||
		p.X < 0 || p.X > p.Width-p.W || p.Y < 0 || p.Y > p.Height-p.H {
		return nil, errors.New("invalid WebAssembly tile parameters")
	}
	instance, err := e.runtime.InstantiateModule(ctx, e.compiled, wazero.NewModuleConfig().WithName("").WithStartFunctions())
	if err != nil {
		return nil, err
	}
	// Closing the instance also releases both arena allocations on every error path.
	defer instance.Close(context.Background())
	mem := instance.Memory()
	if mem == nil {
		return nil, errors.New("Mandelbrot memory export missing")
	}
	n := uint32(2 * p.W * p.H)
	alloc := instance.ExportedFunction("alloc")
	in, err := allocate(ctx, alloc, inputSize)
	if err != nil {
		return nil, err
	}
	out, err := allocate(ctx, alloc, n)
	if err != nil {
		return nil, err
	}
	input := encode(p)
	if !mem.Write(in, input[:]) {
		return nil, errors.New("Mandelbrot input allocation out of bounds")
	}
	run := instance.ExportedFunction("run")
	written, err := run.Call(ctx, uint64(in), inputSize, uint64(out), uint64(n))
	if err != nil {
		return nil, err
	}
	data, ok := mem.Read(out, n)
	if !ok || len(written) != 1 || written[0] != uint64(n) {
		return nil, errors.New("Mandelbrot WebAssembly returned an invalid output length")
	}
	result := bytes.Clone(data)
	free := instance.ExportedFunction("dealloc")
	if _, err := free.Call(ctx, uint64(out), uint64(n)); err != nil {
		return nil, err
	}
	if _, err := free.Call(ctx, uint64(in), inputSize); err != nil {
		return nil, err
	}
	return result, nil
}

func allocate(ctx context.Context, alloc api.Function, n uint32) (uint32, error) {
	ptr, err := alloc.Call(ctx, uint64(n))
	if err != nil {
		return 0, err
	}
	if len(ptr) != 1 || ptr[0] == 0 {
		return 0, errors.New("Mandelbrot WebAssembly allocation failed")
	}
	return uint32(ptr[0]), nil
}
