// Package prflows holds the web flows of an epic's pull request.
package prflows

import (
	"os"
	"testing"

	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
)

// running is a started fixture; the flow helpers in this package are methods on it.
type running struct{ *fixturetest.Running }

func start(t *testing.T, scenario string) *running {
	t.Helper()
	return &running{fixturetest.Start(t, scenario)}
}

func TestMain(m *testing.M) {
	os.Exit(fixturetest.Run(m, nil))
}
