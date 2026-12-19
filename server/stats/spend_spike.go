package stats

import (
	"math"
	"sort"

	"github.com/elentok/gx/server/wire/statsspend"
)

// minSpikeBars is how many non-empty bars a window needs before any bar can be
// a spike.
const minSpikeBars = 6

// markSpikes flags the bars far above the rest of the window and sets the
// usual bar. It runs once per filled window, on the filtered bars, whatever the
// card kind. Partial bars (still filling, or cut by the window) are neither
// marked nor part of the baseline. A spike is above the mean plus two
// population standard deviations of the baseline.
func markSpikes(win *statsspend.Window) {
	var base []float64
	for _, b := range win.Bars {
		if !b.Partial && b.Dollars > 0 {
			base = append(base, b.Dollars)
		}
	}
	win.UsualBar = 0
	if len(base) < minSpikeBars {
		return
	}
	var sum float64
	for _, d := range base {
		sum += d
	}
	mean := sum / float64(len(base))
	var sq float64
	for _, d := range base {
		sq += (d - mean) * (d - mean)
	}
	limit := mean + 2*math.Sqrt(sq/float64(len(base)))
	for i := range win.Bars {
		b := &win.Bars[i]
		b.Spike = !b.Partial && b.Dollars > limit
	}
	sort.Float64s(base)
	n := len(base)
	win.UsualBar = base[n/2]
	if n%2 == 0 {
		win.UsualBar = (base[n/2-1] + base[n/2]) / 2
	}
}
