package engine

import (
	"testing"
	"time"

	"browsercompute.local/runtime/internal/protocol"
	"browsercompute.local/runtime/internal/workload"
)

func TestMakespanAccountsForBusySlots(t *testing.T) {
	for _, tc := range []struct {
		name  string
		slots []lane
		want  float64
	}{
		{"local alone", []lane{{rate: 10}}, 10},
		{"available helper", []lane{{rate: 10}, {rate: 10}}, 5},
		{"busy helper", []lane{{rate: 10}, {rate: 10, wait: 8}}, 9},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := makespan(100, tc.slots); got < tc.want || got > tc.want+0.001 {
				t.Fatalf("got %f, want %f", got, tc.want)
			}
		})
	}
}

func TestAdaptiveCalibrationAndAtomicBatch(t *testing.T) {
	f := setupPolicy(t, Policy{Adaptive: true, Margin: 0.10})
	local, browser := adaptiveWorkers(f)
	in := input()
	in.Kernel, in.Width, in.Height = workload.WasmKernel, 256, 128
	job, err := f.e.Submit(f.ctx, in)
	if err != nil {
		t.Fatal(err)
	}

	firstLocal := f.take(local, "assign").(protocol.Assignment)
	for i := 1; i <= 2; i++ {
		probe := f.take(browser, "assign").(protocol.Assignment)
		if len(probe.ExtraTiles) != 0 {
			t.Fatal("calibration must use one tile")
		}
		f.now.Store(int64(time.Duration(i) * time.Millisecond))
		f.result(browser, probe.Lease, make([]byte, 2*probe.Params.W*probe.Params.H), "accepted")
		f.send(browser, Update{Type: "ready", Slots: 1})
	}
	f.now.Store(int64(50 * time.Millisecond))
	f.result(local, firstLocal.Lease, make([]byte, 2*firstLocal.Params.W*firstLocal.Params.H), "accepted")

	assignment := f.take(browser, "assign").(protocol.Assignment)
	status, err := f.e.Status(f.ctx, job.ID)
	if err != nil || status.Placement.Mode != "hybrid" || status.Placement.Probes != 2 ||
		status.Placement.LocalMS <= status.Placement.HybridMS || status.LocalTiles != 1 || status.BrowserTiles != 2 {
		t.Fatalf("unexpected placement: %+v %+v %v", status, status.Placement, err)
	}
	if n := 1 + len(assignment.ExtraTiles); n < 2 || n > protocol.MaxBatchTiles {
		t.Fatalf("expected bounded multi-tile batch, got %d", n)
	}
	size := 2 * assignment.Params.W * assignment.Params.H
	for _, rect := range assignment.ExtraTiles {
		size += 2 * rect.W * rect.H
	}
	data := make([]byte, size)
	data[len(data)-1] = 255
	f.result(browser, assignment.Lease, data, "invalid")
	f.result(browser, assignment.Lease, make([]byte, size), "stale")
	status, err = f.e.Status(f.ctx, job.ID)
	if err != nil || status.Accepted != 3 || status.Retries != len(assignment.ExtraTiles)+1 {
		t.Fatalf("invalid batch changed accepted results: %+v %v", status, err)
	}
}

func TestAdaptiveSmallJobStaysLocal(t *testing.T) {
	f := setupPolicy(t, Policy{Adaptive: true, Margin: 0.10})
	local, browser := adaptiveWorkers(f)
	in := input()
	in.Kernel = workload.WasmKernel
	job, err := f.e.Submit(f.ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	a := f.take(local, "assign").(protocol.Assignment)
	f.result(local, a.Lease, []byte{0, 0}, "accepted")
	select {
	case unexpected := <-browser.Out:
		t.Fatalf("small job sent browser work: %+v", unexpected)
	default:
	}
	status, err := f.e.Status(f.ctx, job.ID)
	if err != nil || status.State != "SUCCEEDED" || status.Placement.Probes != 0 || status.LocalTiles != 1 {
		t.Fatalf("unexpected status: %+v %v", status, err)
	}
}

func adaptiveWorkers(f *fixture) (Session, Session) {
	f.t.Helper()
	join := func(options WorkerOptions) Session {
		s, err := f.e.Join(f.ctx, 1, "", options, workload.WasmKernel)
		if err != nil {
			f.t.Fatal(err)
		}
		f.take(s, "welcome")
		f.send(s, Update{Type: "ready", Slots: 1})
		return s
	}
	return join(WorkerOptions{Local: true}), join(WorkerOptions{BatchTiles: true})
}

func TestPlacementRequiresPredictedSavingAboveMargin(t *testing.T) {
	j := &job{Status: Status{Input: input()}, pendingPixels: 400, ready: []int{0, 1}}
	j.Input.Kernel = workload.WasmKernel
	host := &worker{WorkerStatus: WorkerStatus{Local: true, Slots: 1, Samples: 5, Rate: 100}, readySeen: true,
		kernels: []string{workload.WasmKernel}}
	browser := &worker{WorkerStatus: WorkerStatus{Slots: 1, Samples: 2, Rate: 10}, readySeen: true,
		kernels: []string{workload.WasmKernel}}
	s := state{policy: Policy{Adaptive: true, Margin: 0.10}, workers: []*worker{host, browser}}
	s.plan(j)
	if j.Placement.Mode != "local" || j.Placement.LocalMS <= j.Placement.HybridMS {
		t.Fatalf("a small predicted saving should stay local: %+v", j.Placement)
	}
	browser.Rate = 20
	s.plan(j)
	if j.Placement.Mode != "hybrid" {
		t.Fatalf("expected a saving above the margin: %+v", j.Placement)
	}
}
