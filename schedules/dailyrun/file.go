package dailyrun

import (
	"path/filepath"
	"time"

	"github.com/elentok/gx/server/recovery"
	"github.com/elentok/gx/server/ticketwrite"
)

// testHealthEpic is the epic of a project that holds its flaky and failing tests.
const testHealthEpic = "test-health"

// FileTicket files t into the project's test-health epic under root, or adds
// note to the open ticket with the same key. fix is the suggested fix.
func FileTicket(root, schedule string, t HealthTicket, fix, note string) error {
	_, err := recovery.FileKeyed(filepath.Join(root, testHealthEpic), ticketwrite.FollowUp{
		Slug: t.Slug, Title: t.Title, Source: "The daily run of Schedule " + schedule + ".", Problem: t.Problem,
		SuggestedFix: fix, Key: t.Key,
	}, note)
	return err
}

// NewGreenSince is where the epics of a new run start: GreenSince of the
// commit time of prev's green commit in dir.
func NewGreenSince(prev Record, dir string, now time.Time) (since time.Time, missing string) {
	return GreenSince(prev, GreenCommitTime(dir, prev), now)
}
