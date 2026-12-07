package engine

import (
	"slices"

	"browsercompute.local/runtime/internal/protocol"
	"browsercompute.local/runtime/internal/workload"
)

const (
	probeMinTiles      = 32
	maxProbes          = 4
	batchTargetSeconds = 0.250
)

type Policy struct {
	Adaptive bool
	Margin   float64
}

type Placement struct {
	Mode           string  `json:"mode"`
	Reason         string  `json:"reason"`
	LocalMS        float64 `json:"local_ms,omitempty"`
	HybridMS       float64 `json:"hybrid_ms,omitempty"`
	LocalSamples   int     `json:"local_samples"`
	BrowserSamples int     `json:"browser_samples"`
	Probes         int     `json:"probes"`
}

type lane struct {
	rate, wait float64
}

func (s *state) adaptive(j *job) bool {
	return s.policy.Adaptive && j.Input.Kernel == workload.WasmKernel
}

func (j *job) work(pixels int) float64 {
	if j.acceptedPixels == 0 {
		return float64(pixels) * (1 + float64(j.Input.MaxIter))
	}
	return float64(pixels) * j.acceptedWork / float64(j.acceptedPixels)
}

func (s *state) plan(j *job) {
	p := &Placement{Mode: "local", Reason: "waiting for timing samples", Probes: j.probeCount}
	var local, hybrid []lane
	var hasLocal bool
	var currentBrowserTail float64
	for _, w := range s.workers {
		if w.State == "paused" || !slices.Contains(w.kernels, j.Input.Kernel) {
			continue
		}
		hasLocal = hasLocal || w.Local
		if !w.readySeen || w.Rate <= 0 || (!w.Local && w.Samples < 2) {
			continue
		}
		var lanes []lane
		var active int
		for _, l := range s.live {
			if l.owner != w {
				continue
			}
			prediction := l.work/w.Rate - s.now.Sub(l.sent).Seconds()
			lanes = append(lanes, lane{rate: w.Rate, wait: max(0, prediction)})
			if !w.Local {
				currentBrowserTail = max(currentBrowserTail, prediction)
			}
			active++
		}
		for i := active; i < w.Slots; i++ {
			lanes = append(lanes, lane{rate: w.Rate})
		}
		if w.Local {
			local = append(local, lanes...)
			p.LocalSamples += w.Samples
		} else {
			p.BrowserSamples += w.Samples
		}
		hybrid = append(hybrid, lanes...)
	}
	if !hasLocal {
		p.Mode, p.Reason = "browser", "local executor unavailable"
	} else if len(j.ready) < 2 {
		p.Reason = "only one tile remains unassigned"
	} else if len(local) != 0 && len(hybrid) > len(local) {
		work := j.work(j.pendingPixels)
		p.LocalMS = 1000 * max(currentBrowserTail, makespan(work, local))
		p.HybridMS = 1000 * makespan(work, hybrid)
		p.Reason = "expected saving below margin"
		if p.HybridMS < p.LocalMS*(1-s.policy.Margin) {
			p.Mode, p.Reason = "hybrid", "expected saving exceeds margin"
		}
	}
	j.Placement = p
}

func makespan(work float64, lanes []lane) float64 {
	if len(lanes) == 0 {
		return 0
	}
	high := lanes[0].wait + work/lanes[0].rate
	var low float64
	for _, slot := range lanes {
		low = max(low, slot.wait)
	}
	high = max(high, low)
	for range 20 {
		mid := (low + high) / 2
		var completed float64
		for _, slot := range lanes {
			completed += max(0, mid-slot.wait) * slot.rate
		}
		if completed >= work {
			high = mid
		} else {
			low = mid
		}
	}
	return high
}

func (s *state) batchSize(j *job, w *worker) int {
	if !s.adaptive(j) || !w.batch || w.Samples < 2 || w.Local {
		return 1
	}
	var pixels int
	for i, index := range j.ready[:min(len(j.ready), protocol.MaxBatchTiles)] {
		rect := j.tasks[index].rect
		pixels += rect.W * rect.H
		if j.work(pixels)/w.Rate > batchTargetSeconds {
			return max(1, i)
		}
	}
	return min(len(j.ready), protocol.MaxBatchTiles)
}
