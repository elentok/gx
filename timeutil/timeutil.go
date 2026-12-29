// Package timeutil holds small helpers on time.Time.
package timeutil

import "time"

// Later returns the later of a and b, and a when they are the same instant.
func Later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// Earlier returns the earlier of a and b, and a when they are the same instant.
func Earlier(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}
