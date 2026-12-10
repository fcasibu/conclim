package conclim

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func TestStats(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		config := DefaultConfig()
		config.Limit = 1
		config.SamplingInterval = time.Second
		config.Window = 2 * time.Second
		lim := New(config)
		defer lim.Close()

		for range 18 {
			p := acquireSlot(t, lim)
			time.Sleep(4 * time.Nanosecond)
			p.Release()
		}
		time.Sleep(config.SamplingInterval)
		for _, latency := range []time.Duration{8 * time.Nanosecond, 16 * time.Nanosecond} {
			p := acquireSlot(t, lim)
			time.Sleep(latency)
			p.Release()
		}
		time.Sleep(config.SamplingInterval)

		dropped := acquireSlot(t, lim)
		dropped.Drop()
		held := acquireSlot(t, lim)
		defer held.Ignore()

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if _, err := lim.TryAcquire(ctx); !errors.Is(err, ErrLimitReached) {
			t.Fatalf("TryAcquire when full = %v, want ErrLimitReached", err)
		}

		want := Metrics{
			CurrentLimit: 1,
			InFlight:     1,
			Shed:         1,
			Dropped:      1,
			LatencyP50:   7 * time.Nanosecond,
			LatencyP95:   15 * time.Nanosecond,
			LatencyP99:   31 * time.Nanosecond,
		}
		if got := lim.Stats(); got != want {
			t.Errorf("Stats() = %+v, want %+v", got, want)
		}
	})
}
