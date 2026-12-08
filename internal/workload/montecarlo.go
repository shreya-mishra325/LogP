package workload

import "math"

const (
	MonteCarloKernel = "montecarlo.pi.v1"
	MaxSamples       = 100_000_000
	SamplesPerRange  = 250_000
)

type SampleRange struct {
	Start uint32 `json:"start"`
	Count uint32 `json:"count"`
}

func (r SampleRange) Valid() bool {
	return r.Start < MaxSamples && r.Count > 0 && r.Count <= SamplesPerRange && r.Count <= MaxSamples-r.Start
}

func (in Input) SampleRanges() []SampleRange {
	count := (in.Samples + SamplesPerRange - 1) / SamplesPerRange
	ranges := make([]SampleRange, 0, count)
	for start := uint32(0); start < in.Samples; start += SamplesPerRange {
		ranges = append(ranges, SampleRange{Start: start, Count: min(SamplesPerRange, in.Samples-start)})
	}
	return ranges
}

func CountInside(seed uint32, r SampleRange) uint32 {
	var inside uint32
	for i := r.Start; i < r.Start+r.Count; i++ {
		z := uint64(seed)<<32 | uint64(i)
		z += 0x9e3779b97f4a7c15
		z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
		z = (z ^ (z >> 27)) * 0x94d049bb133111eb
		z ^= z >> 31
		x, y := z>>33, z&0x7fffffff
		if x*x+y*y <= uint64(1)<<62 {
			inside++
		}
	}
	return inside
}

type PiResult struct {
	Kernel       string     `json:"kernel"`
	Seed         uint32     `json:"seed"`
	Samples      uint32     `json:"samples"`
	Inside       uint32     `json:"inside"`
	Pi           float64    `json:"pi"`
	Confidence95 [2]float64 `json:"confidence_95"`
}

func EstimatePi(in Input, inside uint32) PiResult {
	const z = 1.959963984540054
	n := float64(in.Samples)
	p := float64(inside) / n
	z2 := z * z
	scale := 1 + z2/n
	center := (p + z2/(2*n)) / scale
	radius := z * math.Sqrt(p*(1-p)/n+z2/(4*n*n)) / scale
	return PiResult{
		Kernel: in.Kernel, Seed: in.Seed, Samples: in.Samples, Inside: inside, Pi: 4 * p,
		Confidence95: [2]float64{max(0, 4*(center-radius)), min(4, 4*(center+radius))},
	}
}
