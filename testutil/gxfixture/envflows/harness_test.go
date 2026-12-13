// Package envflows tests the env-vars fixture: its seeded lists and the env
// log its fake agents write.
package envflows

import (
	"os"
	"testing"

	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
)

func TestMain(m *testing.M) {
	os.Exit(fixturetest.Run(m, nil))
}

// running is a started fixture.
type running struct{ *fixturetest.Running }

func start(t *testing.T) *running {
	t.Helper()
	return &running{fixturetest.Start(t, "env-vars")}
}
