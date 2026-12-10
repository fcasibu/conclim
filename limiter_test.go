package conclim

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func newSingleSlotLimiter(t *testing.T) *Lim {
	t.Helper()
	config := DefaultConfig()
	config.Limit = 1
	return newTestLimiter(t, config)
}

func newTestLimiter(t testing.TB, config LimConfig) *Lim {
	t.Helper()
	lim, err := New(config)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(lim.Close)
	return lim
}

func acquireSlot(t *testing.T, lim *Lim) Permit {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	permit, err := lim.Acquire(ctx)
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	return permit
}

func startWaitingAcquire(t *testing.T, lim *Lim, ctx context.Context) <-chan error {
	t.Helper()
	result := make(chan error, 1)
	go func() {
		permit, err := lim.Acquire(ctx)
		if err == nil {
			permit.Release()
		}
		result <- err
	}()

	synctest.Wait()
	select {
	case err := <-result:
		t.Fatalf("Acquire returned while the limiter was full: %v", err)
	default:
	}
	return result
}

func TestAcquireWaitsForRelease(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		lim := newSingleSlotLimiter(t)
		permit := acquireSlot(t, lim)

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		result := startWaitingAcquire(t, lim, ctx)

		permit.Release()
		if err := <-result; err != nil {
			t.Fatalf("waiting Acquire after Release: %v", err)
		}
	})
}

func TestAcquireDeadlineWhileFull(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		lim := newSingleSlotLimiter(t)
		permit := acquireSlot(t, lim)
		defer permit.Release()

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if _, err := lim.Acquire(ctx); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Acquire when full = %v, want DeadlineExceeded", err)
		}
		if ctx.Err() == nil {
			t.Error("Acquire returned before the deadline")
		}
	})
}

func TestAcquireCanceledWhileWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		lim := newSingleSlotLimiter(t)
		permit := acquireSlot(t, lim)
		defer permit.Release()

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		result := startWaitingAcquire(t, lim, ctx)

		cancel()
		if err := <-result; !errors.Is(err, context.Canceled) {
			t.Fatalf("waiting Acquire after cancellation = %v, want Canceled", err)
		}
	})
}

func TestCanceledContextDoesNotTakeAvailableSlot(t *testing.T) {
	lim := newSingleSlotLimiter(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := lim.Acquire(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Acquire with a canceled context = %v, want Canceled", err)
	}
	permit := acquireSlot(t, lim)
	permit.Release()
}

func TestTryAcquire(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		config := DefaultConfig()
		config.Limit = 2
		lim := newTestLimiter(t, config)

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		first, err := lim.TryAcquire(ctx)
		if err != nil {
			t.Fatalf("TryAcquire first slot: %v", err)
		}
		second, err := lim.TryAcquire(ctx)
		if err != nil {
			t.Fatalf("TryAcquire second slot: %v", err)
		}
		defer second.Release()

		if _, err := lim.TryAcquire(ctx); !errors.Is(err, ErrLimitReached) {
			t.Fatalf("TryAcquire when full = %v, want ErrLimitReached", err)
		}
		if got := lim.stats.shed.Load(); got != 1 {
			t.Errorf("shed count = %d, want 1", got)
		}

		first.Release()
		reacquired, err := lim.TryAcquire(ctx)
		if err != nil {
			t.Fatalf("TryAcquire after release: %v", err)
		}
		reacquired.Release()
	})
}

func TestPermitOutcomes(t *testing.T) {
	for _, tt := range []struct {
		name    string
		finish  func(*Permit)
		samples uint64
		dropped int64
	}{
		{name: "Release", finish: (*Permit).Release, samples: 1},
		{name: "Drop", finish: (*Permit).Drop, dropped: 1},
		{name: "Ignore", finish: (*Permit).Ignore},
	} {
		t.Run(tt.name, func(t *testing.T) {
			lim := newSingleSlotLimiter(t)
			permit := acquireSlot(t, lim)
			tt.finish(&permit)

			if got := lim.latWindow.cumulativeHist.count(); got != tt.samples {
				t.Errorf("latency samples = %d, want %d", got, tt.samples)
			}
			if got := lim.stats.dropped.Load(); got != tt.dropped {
				t.Errorf("dropped = %d, want %d", got, tt.dropped)
			}
			permit = acquireSlot(t, lim)
			permit.Release()
		})
	}
}

func TestPermitCanOnlyBeFinishedOnce(t *testing.T) {
	lim := newSingleSlotLimiter(t)
	permit := acquireSlot(t, lim)
	copied := permit

	permit.Release()
	copied.Drop()

	if got := lim.stats.inflight.Load(); got != 0 {
		t.Errorf("in-flight after finishing twice = %d, want 0", got)
	}
	if got := lim.stats.dropped.Load(); got != 0 {
		t.Errorf("dropped after finishing twice = %d, want 0", got)
	}
}

func TestDeferredReleaseReturnsSlotAfterPanic(t *testing.T) {
	lim := newSingleSlotLimiter(t)
	permit := acquireSlot(t, lim)

	handlerPanic := errors.New("handler panic")
	func() {
		defer func() {
			if got := recover(); got != handlerPanic {
				t.Fatalf("recovered %v, want %v", got, handlerPanic)
			}
		}()
		defer permit.Release()
		panic(handlerPanic)
	}()

	next := acquireSlot(t, lim)
	next.Release()
}

func TestCloseRejectsNewAcquisitions(t *testing.T) {
	lim := newSingleSlotLimiter(t)
	lim.Close()

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if _, err := lim.Acquire(ctx); !errors.Is(err, ErrClosed) {
		t.Errorf("Acquire after Close = %v, want ErrClosed", err)
	}
}

func TestCloseUnblocksWaitingAcquire(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		lim := newSingleSlotLimiter(t)
		permit := acquireSlot(t, lim)
		defer permit.Release()

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		result := startWaitingAcquire(t, lim, ctx)

		lim.Close()
		if err := <-result; !errors.Is(err, ErrClosed) {
			t.Errorf("waiting Acquire during Close = %v, want ErrClosed", err)
		}
	})
}

func TestCloseWaitsForSampler(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		lim := newSingleSlotLimiter(t)
		held := acquireSlot(t, lim)
		defer held.Release()

		lim.Close()
		select {
		case _, open := <-lim.samplerDone:
			if open {
				t.Fatal("sampler sent a value instead of closing samplerDone")
			}
		default:
			t.Fatal("Close returned before the sampler finished")
		}

		lim.Close()
	})
}

func BenchmarkAcquireRelease(b *testing.B) {
	lim := newTestLimiter(b, DefaultConfig())

	ctx := context.Background()
	b.ReportAllocs()
	for b.Loop() {
		permit, err := lim.Acquire(ctx)
		if err != nil {
			b.Fatalf("Acquire: %v", err)
		}
		permit.Release()
	}
}
