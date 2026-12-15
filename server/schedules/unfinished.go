package schedules

import (
	"path/filepath"
	"time"

	schedrec "github.com/elentok/gx/schedules"
	"github.com/elentok/gx/schedules/dailyrun"
)

// Sweep marks the shell runs a restart left at waiting or running as
// interrupted. A Daily full check run among them also loses its worktree and
// files its ticket. The server calls it once at start, before any run begins.
func (sc *Scheduler) Sweep(now time.Time) error {
	active := sc.State.ShellRuns().Active()
	if err := sc.State.ShellRuns().InterruptActive(now); err != nil {
		return err
	}
	for _, r := range active {
		sc.unfinished(r.Key, dailyrun.Interrupted, r.OutputPath, now)
	}
	return nil
}

// unfinished handles a Daily full check run that ended without a result: it
// removes the run's worktree and files, or notes, one test-health ticket keyed
// by the Schedule and word. Any other Schedule is left alone.
func (sc *Scheduler) unfinished(k Key, word dailyrun.Ending, output string, now time.Time) {
	item, err := sc.Store.Get(k.Project, k.Slug)
	if err != nil || !isDaily(item.Schedule) {
		return
	}
	s := item.Schedule
	dir, _ := sc.projectDir(k.Project) // unknown: the worktree is only deleted
	dailyrun.RemoveTree(dir, sc.State.Dir(), k.Project, k.Slug)
	if err := sc.fileUnfinished(s, dir, word, output, now); err != nil {
		sc.Log.Warn("filing the unfinished daily run ticket failed", "schedule", k.String(), "err", err)
	}
}

func (sc *Scheduler) fileUnfinished(s schedrec.Schedule, dir string, word dailyrun.Ending, output string, now time.Time) error {
	root := filepath.Join(sc.TicketStore, s.Project)
	prev, err := dailyrun.ReadRecord(sc.State.Dir(), s.Project, s.Slug)
	if err != nil {
		return err
	}
	since := dailyrun.EpicsSince{Epics: dailyrun.MergedEpics(root)}
	since.Since, since.Missing = dailyrun.NewGreenSince(prev, dir, now)
	t := dailyrun.BuildUnfinishedTicket(s.Slug, word, output, since.Section("Epics merged since the last green run"))
	return dailyrun.FileTicket(root, s.Slug, t,
		"Find out why the daily run did not finish, or close this ticket when it was a one-off.",
		dailyrun.UnfinishedNote(word, now.Format(time.DateOnly)))
}
