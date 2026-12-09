package lim

import (
	"context"
	"errors"
	"sync"
)

var (
	ErrLimitReached = errors.New("limit reached")
	ErrClosed       = errors.New("limiter already closed")
)

type LimConfig struct {
	Limit uint16
}

type Lim struct {
	config     LimConfig
	slots      chan struct{}
	done       chan struct{}
	closedOnce sync.Once
}

func (l *Lim) Close() {
	l.closedOnce.Do(func() {
		close(l.done)
	})
}

func (l *Lim) Acquire(ctx context.Context) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	select {
	case <-l.done:
		return ErrClosed
	default:
	}

	select {
	case <-l.done:
		return ErrClosed
	case l.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (l *Lim) TryAcquire(ctx context.Context) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	select {
	case <-l.done:
		return ErrClosed
	default:
	}

	select {
	case <-l.done:
		return ErrClosed
	case l.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	default:
		return ErrLimitReached
	}
}

func (l *Lim) Release() {
	<-l.slots
}

func New(config LimConfig) *Lim {
	return &Lim{
		config: config,
		slots:  make(chan struct{}, config.Limit),
		done:   make(chan struct{}, 1),
	}
}

func DefaultConfig() LimConfig {
	return LimConfig{
		Limit: 20,
	}
}
