package conclim

import (
	"context"
	"errors"
	"sync"
	"time"
)

var (
	ErrLimitReached = errors.New("limit reached")
	ErrClosed       = errors.New("limiter already closed")
)

type Lim struct {
	wait        chan struct{}
	done        chan struct{}
	samplerDone chan struct{}
	once        sync.Once
	stats       stats
	latWindow   latencyWindow
}

func New(config LimConfig) (*Lim, error) {
	if err := config.validate(); err != nil {
		return nil, err
	}

	lim := &Lim{
		wait:        make(chan struct{}, 1),
		done:        make(chan struct{}),
		samplerDone: make(chan struct{}),
		latWindow: latencyWindow{
			samples: make([]histogram, int(config.Window/config.SamplingInterval)),
		},
	}

	lim.stats.currentLimit.Store(int64(config.Limit))
	var controller Controller

	if config.controller != nil {
		controller = config.controller(int64(config.Limit))
	}

	ticker(lim, config, controller)

	return lim, nil
}

func WithController(config LimConfig, factory func(initialLimit int64) Controller) LimConfig {
	config.controller = factory
	return config
}

func (l *Lim) Close() {
	l.once.Do(func() {
		close(l.done)
		<-l.samplerDone
	})
}

func (l *Lim) Acquire(ctx context.Context) (Permit, error) {
	if err := l.acquire(ctx); err != nil {
		return newPermit(nil), err
	}

	return newPermit(l), nil
}

func (l *Lim) TryAcquire(ctx context.Context) (Permit, error) {
	if err := l.tryAcquire(ctx); err != nil {
		if errors.Is(err, ErrLimitReached) {
			l.stats.shed.Add(1)
		}

		return newPermit(nil), err
	}

	return newPermit(l), nil
}

type outcome uint8

const (
	success outcome = iota
	dropped
	ignored
)

type Permit struct {
	limiter *Lim
	once    *sync.Once
	start   time.Time
}

// Release returns the slot and records the operation's latency.
func (p *Permit) Release() {
	p.release(success)
}

// Drop returns the slot and increments the dropped count without recording latency.
func (p *Permit) Drop() {
	p.release(dropped)
}

// Ignore returns the slot without recording latency or incrementing the dropped count.
func (p *Permit) Ignore() {
	p.release(ignored)
}

func newPermit(l *Lim) Permit {
	// TODO(fcasibu): zero allocation if possible
	var once sync.Once
	return Permit{
		limiter: l,
		once:    &once,
		start:   time.Now(),
	}
}

func (l *Lim) acquire(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			if l.stats.inflight.Load() < l.stats.currentLimit.Load() {
				l.notify()
			}
			return err
		}

		select {
		case <-l.done:
			return ErrClosed
		default:
		}

		v := l.stats.inflight.Load()
		limit := l.stats.currentLimit.Load()

		if v < limit {
			if !l.stats.inflight.CompareAndSwap(v, v+1) {
				continue
			}

			if v+1 < l.stats.currentLimit.Load() {
				l.notify()
			}

			return nil
		}

		select {
		case <-l.wait:
		case <-ctx.Done():
		case <-l.done:
			return ErrClosed
		}
	}
}

func (l *Lim) tryAcquire(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		select {
		case <-l.done:
			return ErrClosed
		default:
		}

		v := l.stats.inflight.Load()
		limit := l.stats.currentLimit.Load()

		if v < limit {
			if !l.stats.inflight.CompareAndSwap(v, v+1) {
				continue
			}

			if v+1 < l.stats.currentLimit.Load() {
				l.notify()
			}

			return nil
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-l.done:
			return ErrClosed
		default:
			return ErrLimitReached
		}
	}
}

func (l *Lim) notify() {
	select {
	case l.wait <- struct{}{}:
	default:
	}
}

func (p *Permit) release(result outcome) {
	if p.limiter == nil {
		return
	}

	p.once.Do(func() {
		l := p.limiter

		switch result {
		case success:
			l.latWindow.cumulativeHist.record(time.Since(p.start))
		case dropped:
			l.stats.dropped.Add(1)
		case ignored:
		}

		l.stats.inflight.Add(-1)
		l.notify()
	})
}

func ticker(lim *Lim, config LimConfig, controller Controller) {
	ticker := time.NewTicker(config.SamplingInterval)

	go func() {
		var previous [len(lim.latWindow.cumulativeHist.buckets)]uint64
		index := 0

		for {
			select {
			case <-lim.done:
				ticker.Stop()
				close(lim.samplerDone)
				return

			case <-ticker.C:
				hist := &lim.latWindow.samples[index]

				for i := range lim.latWindow.cumulativeHist.buckets {
					current := lim.latWindow.cumulativeHist.buckets[i].Load()

					hist.buckets[i].Store(current - previous[i])
					previous[i] = current
				}

				index = (index + 1) % len(lim.latWindow.samples)
				if config.controller == nil {
					continue
				}

				sample := Sample{
					MeanLatency:    hist.average(),
					LatencySamples: hist.count(),
					InFlight:       lim.stats.inflight.Load(),
				}

				next := controller.Update(sample)
				previousLimit := lim.stats.currentLimit.Swap(next)

				if next > previousLimit {
					lim.notify()
				}
			}
		}
	}()
}
