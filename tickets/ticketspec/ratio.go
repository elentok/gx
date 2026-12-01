package ticketspec

import (
	"math"
	"slices"
	"sort"

	"github.com/elentok/gx/tickets"
)

// CountedWork is the work of a done implement ticket that counts toward a
// ratio: not commitless, with an actual context window and work above zero.
func CountedWork(t tickets.Ticket) (work int, approximate, ok bool) {
	if t.Status != "done" || t.Type != "implement" || t.Commitless || t.ActualContextWindow <= 0 {
		return 0, false, false
	}
	work, approximate = Work(t)
	return work, approximate, work > 0
}

// Median is the middle of xs, the mean of the two middle ones for an even count,
// and 0 for none. It leaves xs as it was.
func Median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := slices.Clone(xs)
	sort.Float64s(s)
	mid := len(s) / 2
	if len(s)%2 == 0 {
		return (s[mid-1] + s[mid]) / 2
	}
	return s[mid]
}

const (
	// RatioSamples is how many finished judged tickets a harness's ratio reads.
	RatioSamples = 50
	// RatioMinSamples is the fewest samples a measured ratio needs.
	RatioMinSamples = 10
)

// StartRatio is the ratio of a harness with fewer than RatioMinSamples samples.
func StartRatio(harness string) float64 {
	if harness == "codex" {
		return 2.05
	}
	return 1.49
}

// JudgeRatio is the median of work to plain estimate over the last RatioSamples
// finished judged tickets of harness, newest by done_at, across all of them.
func JudgeRatio(all []tickets.Ticket, harness string) float64 {
	var samples []tickets.Ticket
	for _, t := range all {
		if t.JudgeHarness != harness || t.PlainEstimate <= 0 {
			continue
		}
		if _, _, ok := CountedWork(t); ok {
			samples = append(samples, t)
		}
	}
	slices.SortStableFunc(samples, func(a, b tickets.Ticket) int { return b.DoneAt.Compare(a.DoneAt) })
	if len(samples) > RatioSamples {
		samples = samples[:RatioSamples]
	}
	if len(samples) < RatioMinSamples {
		return StartRatio(harness)
	}
	ratios := make([]float64, len(samples))
	for i, t := range samples {
		work, _, _ := CountedWork(t)
		ratios[i] = float64(work) / float64(t.PlainEstimate)
	}
	return Median(ratios)
}

// RealWork converts a plain estimate to real work at ratio, rounded.
func RealWork(plain int, ratio float64) int {
	return int(math.Round(float64(plain) * ratio))
}

// MaxPartPlain is the largest plain estimate whose real work stays within
// SplitLimitTokens at ratio, rounded down.
func MaxPartPlain(ratio float64) int {
	return int(math.Floor(SplitLimitTokens / ratio))
}
