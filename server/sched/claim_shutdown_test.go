package sched_test

import (
	"context"
	"testing"

	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/sched"
)

// A stop during the migrations ends the start-up steps too, so both channels are
// ready at once. The nil deps panic if the loop starts anyway.
func TestKeepClaiming_StoppedDuringStartupClaimsNothing(t *testing.T) {
	t.Parallel()
	migrator := projects.NewMigrator(nil, nil, nil)
	migrator.EndStartup()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s := sched.NewScheduler(sched.SchedulerDeps{Migrator: migrator})
	// Many calls: select picks between two ready channels at random.
	for range 100 {
		s.KeepClaiming(ctx)
	}
}
