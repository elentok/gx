// Package testcount counts the tests a check run's test step ran, from the
// step's brief index lines.
package testcount

import (
	"slices"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/brief/failname"
	"github.com/elentok/gx/brief/rantests"
)

// Count adds up the tests of the lines. The zero value is ready to use.
type Count struct {
	tests                  int
	lineFailed, incomplete bool
}

// Add takes one index line of the test kind.
func (c *Count) Add(l brief.IndexEntry) {
	if l.Exit != 0 {
		c.lineFailed = true
		// Such a line may stand for tests that never ran.
		notTest := func(name string) bool { return !failname.IsTest(name) }
		if len(l.Failed) == 0 || slices.ContainsFunc(l.Failed, notTest) {
			c.incomplete = true
		}
	}
	if rantests.ListsAll(l.Tool) {
		c.tests += len(rantests.Names(l.Tool, l.Tests, l.TestDurations))
	}
}

// Total is the count, or 0 when the run is incomplete. cmdFailed says that the
// test command itself exited non-zero.
func (c Count) Total(cmdFailed bool) int {
	if c.incomplete || (cmdFailed && !c.lineFailed) {
		return 0
	}
	return c.tests
}
