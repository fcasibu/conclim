package lim

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func acquireSlot(t *testing.T, lim *Lim) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := lim.Acquire(ctx); err != nil {
		t.Fatalf("Acquire: %v", err)
	}
}

func assertFull(t *testing.T, lim *Lim) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := lim.TryAcquire(ctx); !errors.Is(err, ErrLimitReached) {
		t.Fatalf("TryAcquire when full = %v, want ErrLimitReached", err)
	}
}

func assertWaiting(t *testing.T, result <-chan error) {
	t.Helper()
	synctest.Wait()
	select {
	case err := <-result:
		t.Fatalf("Acquire returned while the limiter was full: %v", err)
	default:
	}
}

func TestAcquireWithDefaultConfig(t *testing.T) {
	lim := New(DefaultConfig())
	acquireSlot(t, lim)
	lim.Release()
}

func TestTryAcquireRespectsLimitAndReusesSlots(t *testing.T) {
	lim := New(LimConfig{Limit: 1})
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	if err := lim.TryAcquire(ctx); err != nil {
		t.Fatalf("TryAcquire with a free slot: %v", err)
	}
	assertFull(t, lim)

	lim.Release()
	if err := lim.TryAcquire(ctx); err != nil {
		t.Fatalf("TryAcquire after Release: %v", err)
	}
	lim.Release()
}

func TestAcquireWaitsForRelease(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		lim := New(LimConfig{Limit: 1})
		acquireSlot(t, lim)

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		result := make(chan error, 1)
		go func() { result <- lim.Acquire(ctx) }()
		assertWaiting(t, result)

		lim.Release()
		if err := <-result; err != nil {
			t.Fatalf("waiting Acquire after Release: %v", err)
		}
		assertFull(t, lim)
		lim.Release()
	})
}

func TestAcquireDeadlineWhileFull(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		lim := New(LimConfig{Limit: 1})
		acquireSlot(t, lim)

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if err := lim.Acquire(ctx); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Acquire when full = %v, want DeadlineExceeded", err)
		}
		if ctx.Err() == nil {
			t.Error("Acquire returned before the deadline")
		}
		assertFull(t, lim)
		lim.Release()
		acquireSlot(t, lim)
		lim.Release()
	})
}

func TestAcquireCanceledWhileWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		lim := New(LimConfig{Limit: 1})
		acquireSlot(t, lim)

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		result := make(chan error, 1)
		go func() { result <- lim.Acquire(ctx) }()
		assertWaiting(t, result)

		cancel()
		if err := <-result; !errors.Is(err, context.Canceled) {
			t.Fatalf("waiting Acquire after cancellation = %v, want Canceled", err)
		}
		assertFull(t, lim)
		lim.Release()
		acquireSlot(t, lim)
		lim.Release()
	})
}

func TestCanceledContextDoesNotTakeAvailableSlot(t *testing.T) {
	for _, tc := range []struct {
		name    string
		acquire func(*Lim, context.Context) error
	}{
		{name: "Acquire", acquire: (*Lim).Acquire},
		{name: "TryAcquire", acquire: (*Lim).TryAcquire},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lim := New(LimConfig{Limit: 1})
			ctx, cancel := context.WithCancel(t.Context())
			cancel()

			if err := tc.acquire(lim, ctx); !errors.Is(err, context.Canceled) {
				t.Fatalf("%s with a canceled context = %v, want Canceled", tc.name, err)
			}
			acquireSlot(t, lim)
			lim.Release()
		})
	}
}

func TestConcurrentTryAcquireReturnsWithoutWaitingForRelease(t *testing.T) {
	const (
		limit   = 3
		workers = 32
	)
	lim := New(LimConfig{Limit: limit})
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()

	start := make(chan struct{})
	results := make(chan error, workers)
	for range workers {
		go func() {
			<-start
			results <- lim.TryAcquire(ctx)
		}()
	}
	close(start)

	// Hold every acquired slot until all callers have returned.
	acquired := 0
	for i := range workers {
		select {
		case err := <-results:
			switch {
			case err == nil:
				acquired++
			case errors.Is(err, ErrLimitReached):
			default:
				t.Fatalf("concurrent TryAcquire = %v, want nil or ErrLimitReached", err)
			}
		case <-ctx.Done():
			t.Fatalf("only %d of %d TryAcquire calls returned without a Release", i, workers)
		}
	}
	if acquired != limit {
		t.Fatalf("%d concurrent TryAcquire calls succeeded, want %d", acquired, limit)
	}

	for range acquired {
		lim.Release()
	}
	for range limit {
		acquireSlot(t, lim)
	}
	for range limit {
		lim.Release()
	}
}

func TestConcurrentAcquireAndReleasePreserveCapacity(t *testing.T) {
	const (
		limit    = 3
		workers  = 16
		attempts = 50
	)
	lim := New(LimConfig{Limit: limit})
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()

	var workersDone sync.WaitGroup
	var inFlight atomic.Int32
	start := make(chan struct{})
	for range workers {
		workersDone.Go(func() {
			<-start
			for range attempts {
				if err := lim.Acquire(ctx); err != nil {
					t.Errorf("concurrent Acquire: %v", err)
					return
				}

				active := inFlight.Add(1)
				inFlight.Add(-1)
				lim.Release()
				if active > limit {
					t.Errorf("%d slots held at once, limit is %d", active, limit)
					return
				}
			}
		})
	}
	close(start)
	workersDone.Wait()

	for range limit {
		acquireSlot(t, lim)
	}
	assertFull(t, lim)
	for range limit {
		lim.Release()
	}
}

func TestDeferredReleaseReturnsSlotAfterPanic(t *testing.T) {
	lim := New(LimConfig{Limit: 1})
	acquireSlot(t, lim)

	handlerPanic := errors.New("handler panic")
	func() {
		defer func() {
			if got := recover(); got != handlerPanic {
				t.Fatalf("recovered %v, want %v", got, handlerPanic)
			}
		}()
		defer lim.Release()
		panic(handlerPanic)
	}()

	acquireSlot(t, lim)
	lim.Release()
}

func TestCloseRejectsNewAcquisitions(t *testing.T) {
	lim := New(LimConfig{Limit: 1})
	lim.Close()

	if err := lim.Acquire(t.Context()); !errors.Is(err, ErrClosed) {
		t.Errorf("Acquire after Close = %v, want ErrClosed", err)
	}
	if err := lim.TryAcquire(t.Context()); !errors.Is(err, ErrClosed) {
		t.Errorf("TryAcquire after Close = %v, want ErrClosed", err)
	}
}

func TestCloseUnblocksWaitingAcquire(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		lim := New(LimConfig{Limit: 1})
		acquireSlot(t, lim)

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		result := make(chan error, 1)
		go func() { result <- lim.Acquire(ctx) }()
		assertWaiting(t, result)

		closed := make(chan struct{})
		go func() {
			lim.Close()
			close(closed)
		}()
		if err := <-result; !errors.Is(err, ErrClosed) {
			t.Errorf("waiting Acquire during Close = %v, want ErrClosed", err)
		}
		lim.Release()
		<-closed
	})
}

func BenchmarkAcquireRelease(b *testing.B) {
	lim := New(DefaultConfig())
	defer lim.Close()

	ctx := context.Background()
	b.ReportAllocs()
	for b.Loop() {
		if err := lim.Acquire(ctx); err != nil {
			b.Fatalf("Acquire: %v", err)
		}
		lim.Release()
	}
}
