package conclim

import (
	"errors"
	"math"
	"time"
)

var (
	ErrConfigInvalidLimit            = errors.New("limit must be positive and fit in an int64")
	ErrConfigInvalidSamplingInterval = errors.New("sampling interval must be positive")
	ErrConfigInvalidWindow           = errors.New("window must cover at least one full sampling interval")
)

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

func DefaultConfig() LimConfig {
	return LimConfig{
		Limit:            8,
		Window:           5 * time.Second,
		SamplingInterval: time.Second,
	}
}

func (c LimConfig) validate() error {
	var errs []error

	if c.Limit == 0 || c.Limit > math.MaxInt64 {
		errs = append(errs, ErrConfigInvalidLimit)
	}

	if c.SamplingInterval <= 0 {
		errs = append(errs, ErrConfigInvalidSamplingInterval)
	}

	if c.Window < c.SamplingInterval {
		errs = append(errs, ErrConfigInvalidWindow)
	}

	return errors.Join(errs...)
}
