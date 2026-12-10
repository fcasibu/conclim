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
	CurrentLimit int64
	InFlight     int64
	Shed         int64
	Dropped      int64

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
