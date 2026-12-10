package conclim

import "sync/atomic"

type stats struct {
	currentLimit atomic.Int64
	inflight     atomic.Int64
	shed         atomic.Int64
	dropped      atomic.Int64
}
