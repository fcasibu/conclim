package conclim

type latencyWindow struct {
	samples        []histogram
	cumulativeHist histogram
}
