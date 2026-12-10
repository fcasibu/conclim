package conclim

import (
	"errors"
	"math"
	"testing"
	"time"
)

func TestNewValidatesConfig(t *testing.T) {
	for _, tt := range []struct {
		name   string
		config LimConfig
		want   error
	}{
		{"defaults", DefaultConfig(), nil},
		{"one interval", LimConfig{Limit: 1, SamplingInterval: time.Second, Window: time.Second}, nil},
		{"zero limit", LimConfig{Limit: 0, SamplingInterval: time.Second, Window: time.Second}, ErrConfigInvalidLimit},
		{"limit overflow", LimConfig{Limit: math.MaxInt64 + 1, SamplingInterval: time.Second, Window: time.Second}, ErrConfigInvalidLimit},
		{"zero sampling interval", LimConfig{Limit: 1, SamplingInterval: 0, Window: time.Second}, ErrConfigInvalidSamplingInterval},
		{"negative sampling interval", LimConfig{Limit: 1, SamplingInterval: -time.Second, Window: time.Second}, ErrConfigInvalidSamplingInterval},
		{"short window", LimConfig{Limit: 1, SamplingInterval: time.Second, Window: time.Millisecond}, ErrConfigInvalidWindow},
	} {
		t.Run(tt.name, func(t *testing.T) {
			lim, err := New(tt.config)
			if lim != nil {
				defer lim.Close()
			}
			if !errors.Is(err, tt.want) {
				t.Fatalf("New error = %v, want %v", err, tt.want)
			}
			wantLimiter := tt.want == nil
			if got := lim != nil; got != wantLimiter {
				t.Errorf("New returned a limiter = %t, want %t", got, wantLimiter)
			}
		})
	}
}
