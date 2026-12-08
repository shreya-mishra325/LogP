package workload

import "testing"

func TestSampleRangesAndSeededEstimate(t *testing.T) {
	in := Input{Kernel: MonteCarloKernel, Seed: 42, Samples: 2_000_000}
	if err := in.Validate(); err != nil {
		t.Fatal(err)
	}
	var offset, inside uint32
	for _, r := range in.SampleRanges() {
		if !r.Valid() || r.Start != offset {
			t.Fatalf("non-contiguous range: %+v", r)
		}
		offset += r.Count
		inside += CountInside(in.Seed, r)
	}
	if offset != in.Samples || inside != 1_571_210 {
		t.Fatalf("samples = %d, inside = %d", offset, inside)
	}
	report := EstimatePi(in, inside)
	if report.Pi != 3.14242 || report.Confidence95[0] >= report.Pi || report.Confidence95[1] <= report.Pi {
		t.Fatal(report)
	}

	in.Samples++
	ranges := in.SampleRanges()
	if end := ranges[len(ranges)-1]; end != (SampleRange{Start: 2_000_000, Count: 1}) {
		t.Fatal(end)
	}
	if (SampleRange{Start: MaxSamples - 1, Count: 2}).Valid() {
		t.Fatal("accepted an index above the cap")
	}
}
