package fakes

import (
	"time"

	"github.com/elentok/gx/ralphloop/deps"
)

// Slept is the time sleeps add up to.
func Slept(sleeps []time.Duration) (total time.Duration) {
	for _, s := range sleeps {
		total += s
	}
	return total
}

// OnSlept runs hook once d.Sleep has slept full in total.
func OnSlept(d *deps.Deps, full time.Duration, hook func()) {
	sleep := d.Sleep
	var total time.Duration
	d.Sleep = func(dur time.Duration) {
		sleep(dur)
		if total += dur; total == full {
			hook()
		}
	}
}
