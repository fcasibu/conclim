package conclim

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestMiddlewareServesRequest(t *testing.T) {
	lim := newSingleSlotLimiter(t)
	handler := lim.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusOK || rec.Body.String() != "ok" {
		t.Errorf("response = %d %q, want 200 %q", rec.Code, rec.Body.String(), "ok")
	}
	if got := lim.Stats().InFlight; got != 0 {
		t.Errorf("in-flight after request = %d, want 0", got)
	}
}

func TestMiddlewareShedsRequestWhenFull(t *testing.T) {
	lim := newSingleSlotLimiter(t)
	held := acquireSlot(t, lim)
	defer held.Release()

	handler := lim.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler called while the limiter was full")
	}))
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil))

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", rec.Code)
	}
	if got := lim.Stats().Shed; got != 1 {
		t.Errorf("shed = %d, want 1", got)
	}
}

func TestMiddlewareReturnsSlotAfterPanic(t *testing.T) {
	lim := newSingleSlotLimiter(t)
	const handlerPanic = "handler panic"
	handler := lim.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic(handlerPanic)
	}))

	func() {
		defer func() {
			if got := recover(); got != handlerPanic {
				t.Fatalf("recovered %v, want %q", got, handlerPanic)
			}
		}()
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	}()

	p, err := lim.TryAcquire(t.Context())
	if err != nil {
		t.Fatalf("TryAcquire after handler panic: %v", err)
	}
	p.Release()
}

func TestMiddlewareClassifiesHandlerStatus(t *testing.T) {
	for _, tt := range []struct {
		status  int
		dropped int64
	}{
		{status: http.StatusNotFound, dropped: 1},
		{status: http.StatusServiceUnavailable, dropped: 0},
	} {
		t.Run(http.StatusText(tt.status), func(t *testing.T) {
			lim := newSingleSlotLimiter(t)
			handler := lim.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
			}))
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

			if rec.Code != tt.status {
				t.Errorf("status = %d, want %d", rec.Code, tt.status)
			}
			if got := lim.Stats(); got.Dropped != tt.dropped || got.Shed != 0 {
				t.Errorf("dropped = %d, shed = %d; want dropped = %d, shed = 0", got.Dropped, got.Shed, tt.dropped)
			}
		})
	}
}
