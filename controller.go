package conclim

import "time"

// Sample summarizes the latest sampling interval and the current in-flight count.
type Sample struct {
	// MeanLatency is the estimated mean latency for the latest interval.
	MeanLatency time.Duration
	// LatencySamples is the number of successful operations sampled in that interval.
	LatencySamples uint64
	// InFlight is the number of occupied slots when the sampler ran.
	InFlight int64
}

// Controller calculates the concurrency limit from periodic samples.
type Controller interface {
	// Update returns the positive limit to use after processing the sample.
	Update(Sample) int64
}

type gradient2 struct {
	ewma           *ewma
	estimatedLimit float64

	minLimit  float64
	maxLimit  float64
	tolerance float64
	smoothing float64
	queueSize float64
}

// Gradient2 returns a copy of config that adapts the limit to observed latency.
func Gradient2(config LimConfig) LimConfig {
	return WithController(config, func(limit int64) Controller {
		return newGradient2(limit)
	})
}

func (g *gradient2) Update(sample Sample) int64 {
	if sample.LatencySamples == 0 || sample.MeanLatency <= 0 {
		return int64(g.estimatedLimit)
	}

	shortRTT := float64(sample.MeanLatency)
	longRTT := g.ewma.update(shortRTT)

	// Avoid increasing the limit when underutilized.
	if float64(sample.InFlight) < g.estimatedLimit*0.5 {
		return int64(g.estimatedLimit)
	}

	gradient := max(0.5, min(1.0,
		g.tolerance*longRTT/shortRTT,
	))

	candidate := g.estimatedLimit*gradient + g.queueSize

	// Smooth the adjustment.
	next := g.estimatedLimit +
		g.smoothing*(candidate-g.estimatedLimit)

	// Enforce concurrency bounds.
	g.estimatedLimit = max(g.minLimit, min(g.maxLimit, next))

	return int64(g.estimatedLimit)
}

type aimd struct {
	limit    int64
	maxLimit int64
	target   time.Duration
}

func (a *aimd) Update(s Sample) int64 {
	switch {
	case s.LatencySamples == 0:
		return a.limit
	case s.MeanLatency > a.target:
		a.limit = max(1, int64(float64(a.limit)*0.8))
	case a.limit < a.maxLimit && s.InFlight >= a.limit-a.limit/2:
		a.limit++
	}
	return a.limit
}

func AIMD(config LimConfig, target time.Duration) LimConfig {
	return WithController(config, func(initialLimit int64) Controller {
		return &aimd{
			limit:    initialLimit,
			maxLimit: max(initialLimit, 1000),
			target:   target,
		}
	})
}

type ewma struct {
	alpha       float64
	value       float64
	initialized bool
}

func newEWMA(alpha float64) *ewma {
	return &ewma{
		alpha: alpha,
	}
}

func (e *ewma) update(sample float64) float64 {
	if !e.initialized {
		e.value = sample
		e.initialized = true
	} else {
		e.value = e.alpha*sample + (1-e.alpha)*e.value
	}

	return e.value
}

func newGradient2(initialLimit int64) *gradient2 {
	return &gradient2{
		ewma:           newEWMA(2.0 / (600 + 1)),
		estimatedLimit: float64(initialLimit),
		minLimit:       1,
		maxLimit:       1000,
		tolerance:      1.5,
		smoothing:      0.2,
		queueSize:      4,
	}
}
