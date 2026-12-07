package wasm

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"browsercompute.local/runtime/internal/workload"
)

func TestLoadRejectsUnknownAndOversizedModules(t *testing.T) {
	artifact := filepath.Join(t.TempDir(), "unapproved.wasm")
	for _, data := range [][]byte{{0, 'a', 's', 'm', 1, 0, 0, 0}, make([]byte, maxModuleSize+1)} {
		if err := os.WriteFile(artifact, data, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(artifact); err == nil {
			t.Fatal("accepted an unapproved module")
		}
	}
}

func TestPinnedModuleABIAndRender(t *testing.T) {
	module, err := Load(filepath.Join("..", "..", "kernels", "mandelbrot.v2.wasm"))
	if errors.Is(err, os.ErrNotExist) {
		t.Skip("build the pinned module with sh kernels/build.sh")
	}
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	executor, err := NewExecutor(ctx, module)
	if err != nil {
		t.Fatal(err)
	}
	defer executor.Close(context.Background())
	compiled := executor.compiled
	if len(compiled.ImportedFunctions()) != 0 || len(compiled.ImportedMemories()) != 0 {
		t.Fatal("kernel has function or memory imports")
	}
	mem := compiled.ExportedMemories()["memory"]
	if mem == nil {
		t.Fatal("kernel must export memory")
	}
	if max, bounded := mem.Max(); mem.Min() != 1 || !bounded || max != 1 {
		t.Fatal("kernel must have exactly one fixed memory page")
	}
	for _, name := range []string{"alloc", "dealloc", "run"} {
		if compiled.ExportedFunctions()[name] == nil {
			t.Fatalf("kernel missing %s", name)
		}
	}
	input := workload.Input{
		Kernel: workload.WasmKernel, Width: 65, Height: 49, MaxIter: 512, TileSize: 16,
		XMin: -2.2, XMax: 0.8, YMin: -1.2, YMax: 1.2,
	}
	for _, rect := range input.Partition() {
		params := workload.Params{Input: input, Rect: rect}
		got, err := executor.Render(ctx, params)
		if err != nil || !bytes.Equal(got, workload.Reference(params)) {
			t.Fatalf("incorrect iteration buffer for %+v: %v", rect, err)
		}
	}
	params := workload.Params{Input: input, Rect: input.Partition()[0]}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := executor.Render(cancelled, params); !errors.Is(err, context.Canceled) {
		t.Fatalf("want cancelled context, got %v", err)
	}
	params.W = 65
	if _, err := executor.Render(ctx, params); err == nil {
		t.Fatal("accepted an out-of-bounds tile")
	}
}
