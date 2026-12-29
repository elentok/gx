package main

import (
	"os"
	"testing"

	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
)

// running is a started fixture; the scenario helpers in this package's test
// files are methods on it.
type running struct{ *fixturetest.Running }

// web is a client of the fixture's web server.
type web = fixturetest.Web

func start(t *testing.T, scenario string) *running {
	t.Helper()
	return &running{fixturetest.Start(t, scenario)}
}

// reopened reports whether the ticket's history holds a claim-reopened event.
// A failed read counts as no: the polls run while the server restarts.
func (r *running) reopened(addr string) bool {
	h, err := r.TryHistory(addr)
	if err != nil {
		return false
	}
	for _, ev := range h.Events {
		if ev.Type == "claim-reopened" {
			return true
		}
	}
	return false
}

func startWith(t *testing.T, scenario string, env []string, flags ...string) *running {
	t.Helper()
	return &running{fixturetest.StartWith(t, scenario, env, flags...)}
}

// launch is startWith with the kill cleanup handed to register, for a fixture
// that outlives one test.
func launch(t *testing.T, register func(func()), scenario string, env []string, flags ...string) *running {
	t.Helper()
	return &running{fixturetest.Launch(t, register, scenario, env, flags...)}
}

// sharedComposer is the composer-states fixture shared by the tests that only
// read it.
func sharedComposer(t *testing.T) *fixturetest.View {
	t.Helper()
	return fixturetest.SharedView(t, "composer-states")
}

func TestMain(m *testing.M) {
	os.Exit(fixturetest.Run(m, func() (func(), error) {
		// The seed is slow, so it starts here, outside every test's time
		// limit. A -run that skips its tests skips the start.
		names, err := fixturetest.TestNames("TestComposerStates")
		if err != nil {
			return nil, err
		}
		return nil, fixturetest.PrestartShared("composer-states", names...)
	}))
}
