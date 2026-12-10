package conclim

import "net/http"

type statusRecorder struct {
	http.ResponseWriter
	statusCode int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.statusCode = code
	sr.ResponseWriter.WriteHeader(code)
}

// Middleware limits concurrent requests to next. It returns HTTP 503 without
// waiting when no slot is available. Responses with status codes 200–399
// contribute latency samples.
func (l *Lim) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		permit, err := l.TryAcquire(req.Context())
		if err != nil {
			if req.Context().Err() != nil {
				return
			}

			http.Error(w, "service unavailable", http.StatusServiceUnavailable)
			return
		}
		// NOTE(fcasibu): incase of panic
		defer permit.Ignore()

		sr := &statusRecorder{w, http.StatusOK}
		next.ServeHTTP(sr, req)

		status := sr.statusCode
		switch {
		case status >= 200 && status < 400:
			permit.Release()

		case status == 404,
			status == 409,
			status == 410,
			status == 412,
			status == 422:
			permit.Drop()

		case status == 429,
			status == 502,
			status == 503,
			status == 504:
			permit.Ignore()

		default:
			permit.Ignore()
		}

	})
}
