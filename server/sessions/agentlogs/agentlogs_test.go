package agentlogs_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/elentok/gx/server/sessions/agentlogs"
)

func TestKeepPruned_CallsThePruneDaily(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		calls := make(chan time.Time)
		last := time.Now()
		go agentlogs.New("", nil, nil, nil).KeepPruned(ctx, func(now time.Time) { calls <- now })

		// The bubble's clock jumps to the next tick while this blocks.
		for range 2 {
			now := <-calls
			if gap := now.Sub(last); gap != 24*time.Hour {
				t.Errorf("prune call after %v, want one a day", gap)
			}
			last = now
		}
	})
}
