package conclim

import (
	"testing"
	"time"
)

func TestGradient2AdjustsLimitWithLatency(t *testing.T) {
	const initialLimit = 100
	g := newGradient2(initialLimit)
	healthy := Sample{rtt: 10 * time.Millisecond, count: 1, inflight: initialLimit}
	slow := Sample{rtt: 100 * time.Millisecond, count: 1, inflight: initialLimit}

	g.Update(healthy)
	raised := g.Update(healthy)
	if raised <= initialLimit {
		t.Fatalf("limit at steady latency = %d, want greater than %d", raised, initialLimit)
	}

	lowered := g.Update(slow)
	if lowered >= raised {
		t.Fatalf("limit after latency spike = %d, want less than %d", lowered, raised)
	}

	g.Update(healthy)
	recovered := g.Update(healthy)
	if recovered <= lowered {
		t.Fatalf("limit after latency recovers = %d, want greater than %d", recovered, lowered)
	}
}

func TestGradient2KeepsLimitWithoutUsableLoad(t *testing.T) {
	const initialLimit = 100
	for _, tt := range []struct {
		name   string
		sample Sample
	}{
		{name: "empty sample", sample: Sample{rtt: 10 * time.Millisecond, inflight: initialLimit}},
		{name: "zero latency", sample: Sample{count: 1, inflight: initialLimit}},
		{name: "low utilization", sample: Sample{rtt: 10 * time.Millisecond, count: 1, inflight: 10}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			g := newGradient2(initialLimit)
			for range 2 {
				if got := g.Update(tt.sample); got != initialLimit {
					t.Fatalf("limit = %d, want %d", got, initialLimit)
				}
			}
		})
	}
}
