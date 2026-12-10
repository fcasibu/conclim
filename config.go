package conclim

import "time"

type LimConfig struct {
	Limit            uint64
	SamplingInterval time.Duration
	Window           time.Duration

	controller func(initialLimit int64) Controller
}

// TODO(fcasibu): config validator
func DefaultConfig() LimConfig {
	return LimConfig{
		Limit:            8,
		Window:           5 * time.Second,
		SamplingInterval: time.Second,
	}
}
