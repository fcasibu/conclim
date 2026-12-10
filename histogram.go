package conclim

import (
	"math/bits"
	"sync/atomic"
	"time"
)

type histogram struct {
	buckets [64]atomic.Uint64
}

func (h *histogram) count() uint64 {
	var total uint64

	for i := range h.buckets {
		total += h.buckets[i].Load()
	}

	return total
}

func (h *histogram) record(t time.Duration) {
	index := bits.Len64(uint64(t.Nanoseconds()))
	h.buckets[min(index, len(h.buckets)-1)].Add(1)
}

func (h *histogram) average() time.Duration {
	var totalCount uint64
	var counts [len(h.buckets)]uint64

	for i := range h.buckets {
		v := h.buckets[i].Load()
		counts[i] = v
		totalCount += v
	}

	if totalCount == 0 {
		return 0
	}

	var totalNs uint64

	for i, c := range counts {
		if c == 0 {
			continue
		}

		var midpoint uint64

		switch i {
		case 0:
			midpoint = 0
		case 1:
			midpoint = 1
		default:
			midpoint = 1<<(i-1) + 1<<(i-2)
		}

		totalNs += midpoint * c
	}

	return time.Duration(totalNs / totalCount)
}

func (h *histogram) percentile(p int) time.Duration {
	total := h.count()
	if total == 0 || p < 1 || p > 100 {
		return 0
	}

	rank := (uint64(p)*total + 99) / 100
	var count uint64

	for i := range h.buckets {
		count += h.buckets[i].Load()
		if count >= rank {
			return time.Duration((uint64(1) << i) - 1)
		}
	}

	return 0
}
