package conclim

import "time"

type LimConfig struct {
	Limit            uint64
	SamplingInterval time.Duration
	Window           time.Duration

	strategy func(initialLimit int64) Strategy
}

// TODO(fcasibu): config validator
func DefaultConfig() LimConfig {
	return LimConfig{
		Limit:            8,
		Window:           5 * time.Second,
		SamplingInterval: time.Second,
	}
}
