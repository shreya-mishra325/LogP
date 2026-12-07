package server

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"browsercompute.local/runtime/internal/engine"
	"browsercompute.local/runtime/internal/identity"
	"browsercompute.local/runtime/internal/wasm"
	"browsercompute.local/runtime/internal/workload"
)

func TestLocalCancelReleasesSlot(t *testing.T) {
	module, err := wasm.Load(filepath.Join("..", "..", "kernels", "mandelbrot.v2.wasm"))
	if errors.Is(err, os.ErrNotExist) {
		t.Skip("build the pinned module with sh kernels/build.sh")
	}
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	app, err := New(ctx, "operator", "worker", identity.Default(), Config{Module: module, LocalSlots: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	in := workload.Input{
		Kernel: workload.WasmKernel, Width: 2048, Height: 2048, MaxIter: 2048, TileSize: 64,
		XMin: -0.01, XMax: 0.01, YMin: -0.01, YMax: 0.01,
	}
	first, err := app.engine.Submit(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	waitLocalStatus(t, ctx, app.engine, first.ID, "RUNNING")
	cancelled, err := app.engine.Cancel(ctx, first.ID)
	if err != nil || cancelled.State != "CANCELLED" {
		t.Fatalf("cancel local job: %+v %v", cancelled, err)
	}
	if _, _, err := app.engine.Result(ctx, first.ID); !errors.Is(err, engine.ErrConflict) {
		t.Fatalf("cancelled job exposed output: %v", err)
	}

	in.Width, in.Height = 17, 19
	next, err := app.engine.Submit(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	waitLocalStatus(t, ctx, app.engine, next.ID, "SUCCEEDED")
	if final, err := app.engine.Status(ctx, first.ID); err != nil || final != cancelled {
		t.Fatalf("cancelled job changed: %+v %v", final, err)
	}
}

func waitLocalStatus(t *testing.T, ctx context.Context, e *engine.Engine, id, want string) {
	t.Helper()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for {
		v, err := e.Status(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if v.State == want {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("expected state %s, last was %+v", want, v)
		case <-tick.C:
		}
	}
}
