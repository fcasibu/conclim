package conclim

import (
	"sync/atomic"
	"time"
)

type stats struct {
	currentLimit atomic.Int64
	inflight     atomic.Int64
	shed         atomic.Int64
	dropped      atomic.Int64
}

type Metrics struct {
	// CurrentLimit is the maximum number of slots the limiter currently admits.
	CurrentLimit int64
	// InFlight is the number of slots currently held.
	InFlight int64
	// Shed counts attempts rejected by TryAcquire because the limiter was full.
	Shed int64
	// Dropped counts permits finished with Drop.
	Dropped int64

	// LatencyP50, LatencyP95, and LatencyP99 are histogram estimates from
	// completed sampling intervals in the rolling window. They are zero if no
	// successful operations were sampled in the window.
	LatencyP50 time.Duration
	LatencyP95 time.Duration
	LatencyP99 time.Duration
}

func (l *Lim) Stats() Metrics {
	hist := l.latWindow.rollingHist()

	return Metrics{
		CurrentLimit: l.stats.currentLimit.Load(),
		InFlight:     l.stats.inflight.Load(),
		Shed:         l.stats.shed.Load(),
		Dropped:      l.stats.dropped.Load(),

		LatencyP50: hist.percentile(50),
		LatencyP95: hist.percentile(95),
		LatencyP99: hist.percentile(99),
	}
}
