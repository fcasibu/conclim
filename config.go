package conclim

import "time"

// LimConfig configures a limiter. Start with [DefaultConfig] and override
// the settings you need.
type LimConfig struct {
	// Limit is the fixed concurrency limit, or the starting limit with [Gradient2].
	Limit uint64

	// SamplingInterval is how often the limiter samples latency and updates the
	// adaptive limit, if enabled. It must be positive.
	SamplingInterval time.Duration

	// Window is the rolling latency history used by [Lim.Stats]. It must cover
	// at least one SamplingInterval. Use a whole multiple of SamplingInterval;
	// any remainder is ignored. Gradient2 uses only the latest interval.
	Window time.Duration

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
