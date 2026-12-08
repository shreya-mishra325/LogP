package wasm

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"

	"browsercompute.local/runtime/internal/workload"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

type Executor struct {
	runtime  wazero.Runtime
	compiled wazero.CompiledModule
	kernel   string
}

func NewExecutor(ctx context.Context, module *Module) (*Executor, error) {
	config := wazero.NewRuntimeConfig().WithMemoryLimitPages(1).WithCloseOnContextDone(true)
	runtime := wazero.NewRuntimeWithConfig(ctx, config)
	compiled, err := runtime.CompileModule(ctx, module.data)
	if err != nil {
		_ = runtime.Close(ctx)
		return nil, fmt.Errorf("compile %s WebAssembly: %w", module.Kernel(), err)
	}
	return &Executor{runtime: runtime, compiled: compiled, kernel: module.Kernel()}, nil
}

func (e *Executor) Close(ctx context.Context) error { return e.runtime.Close(ctx) }

func (e *Executor) Render(ctx context.Context, p workload.Params) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p.Kernel != e.kernel {
		return nil, errors.New("WebAssembly kernel does not match assignment")
	}
	if p.Kernel == workload.MonteCarloKernel {
		if !p.SampleRange.Valid() {
			return nil, errors.New("invalid WebAssembly sample range")
		}
		var input [12]byte
		binary.LittleEndian.PutUint32(input[:], p.Seed)
		binary.LittleEndian.PutUint32(input[4:], p.Start)
		binary.LittleEndian.PutUint32(input[8:], p.Count)
		return e.run(ctx, input[:], 4)
	}
	if p.Input.Validate() != nil || p.W < 1 || p.W > 64 || p.H < 1 || p.H > 64 ||
		p.X < 0 || p.X > p.Width-p.W || p.Y < 0 || p.Y > p.Height-p.H {
		return nil, errors.New("invalid WebAssembly tile parameters")
	}
	input := encode(p)
	return e.run(ctx, input[:], uint32(2*p.W*p.H))
}

func (e *Executor) run(ctx context.Context, input []byte, n uint32) ([]byte, error) {
	instance, err := e.runtime.InstantiateModule(ctx, e.compiled, wazero.NewModuleConfig().WithName("").WithStartFunctions())
	if err != nil {
		return nil, err
	}
	defer instance.Close(context.Background())
	mem := instance.Memory()
	if mem == nil {
		return nil, errors.New("WebAssembly memory export missing")
	}
	inputLength := uint32(len(input))
	alloc := instance.ExportedFunction("alloc")
	in, err := allocate(ctx, alloc, inputLength)
	if err != nil {
		return nil, err
	}
	out, err := allocate(ctx, alloc, n)
	if err != nil {
		return nil, err
	}
	if !mem.Write(in, input) {
		return nil, errors.New("WebAssembly input allocation out of bounds")
	}
	run := instance.ExportedFunction("run")
	written, err := run.Call(ctx, uint64(in), uint64(inputLength), uint64(out), uint64(n))
	if err != nil {
		return nil, err
	}
	data, ok := mem.Read(out, n)
	if !ok || len(written) != 1 || written[0] != uint64(n) {
		return nil, errors.New("WebAssembly returned an invalid output length")
	}
	result := bytes.Clone(data)
	free := instance.ExportedFunction("dealloc")
	if _, err := free.Call(ctx, uint64(out), uint64(n)); err != nil {
		return nil, err
	}
	if _, err := free.Call(ctx, uint64(in), uint64(inputLength)); err != nil {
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
		return 0, errors.New("WebAssembly allocation failed")
	}
	return uint32(ptr[0]), nil
}
