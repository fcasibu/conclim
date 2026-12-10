package conclim

type latencyWindow struct {
	samples        []histogram
	cumulativeHist histogram
}

func (lw *latencyWindow) rollingHist() *histogram {
	var hist histogram

	for i := range lw.samples {
		for j := range lw.samples[i].buckets {
			v := lw.samples[i].buckets[j].Load()
			hist.buckets[j].Add(v)
		}
	}

	return &hist
}
