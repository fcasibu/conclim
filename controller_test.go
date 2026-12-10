package conclim

import (
	"testing"
	"time"
)

func TestGradient2AdjustsLimitWithLatency(t *testing.T) {
	const initialLimit = 100
	g := newGradient2(initialLimit)
	healthy := Sample{MeanLatency: 10 * time.Millisecond, LatencySamples: 1, InFlight: initialLimit}
	slow := Sample{MeanLatency: 100 * time.Millisecond, LatencySamples: 1, InFlight: initialLimit}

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
		{name: "empty sample", sample: Sample{MeanLatency: 10 * time.Millisecond, InFlight: initialLimit}},
		{name: "zero latency", sample: Sample{LatencySamples: 1, InFlight: initialLimit}},
		{name: "low utilization", sample: Sample{MeanLatency: 10 * time.Millisecond, LatencySamples: 1, InFlight: 10}},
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

func TestAIMDAdjustsLimit(t *testing.T) {
	const target = 50 * time.Millisecond
	config := AIMD(DefaultConfig(), target)
	controller := config.controller(10)

	for _, step := range []struct {
		name   string
		sample Sample
		want   int64
	}{
		{name: "busy at target", sample: Sample{MeanLatency: target, LatencySamples: 1, InFlight: 5}, want: 11},
		{name: "underutilized", sample: Sample{MeanLatency: target, LatencySamples: 1, InFlight: 5}, want: 11},
		{name: "no latency samples", sample: Sample{MeanLatency: 2 * target, InFlight: 11}, want: 11},
		{name: "over target", sample: Sample{MeanLatency: 2 * target, LatencySamples: 1}, want: 8},
		{name: "healthy again", sample: Sample{MeanLatency: target / 2, LatencySamples: 1, InFlight: 4}, want: 9},
	} {
		if got := controller.Update(step.sample); got != step.want {
			t.Fatalf("%s: limit = %d, want %d", step.name, got, step.want)
		}
	}
}

func TestAIMDKeepsLimitWithinBounds(t *testing.T) {
	const target = 50 * time.Millisecond
	config := AIMD(DefaultConfig(), target)

	floor := config.controller(1)
	if got := floor.Update(Sample{MeanLatency: 2 * target, LatencySamples: 1}); got != 1 {
		t.Errorf("limit after congestion at the floor = %d, want 1", got)
	}

	ceiling := config.controller(1000)
	if got := ceiling.Update(Sample{MeanLatency: target, LatencySamples: 1, InFlight: 1000}); got != 1000 {
		t.Errorf("limit under healthy load at the ceiling = %d, want 1000", got)
	}
}
