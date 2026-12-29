package storeseed

import (
	"os"
	"path/filepath"
	"time"

	"github.com/elentok/gx/schedules"
	"github.com/elentok/gx/schedules/dailyrun"
	serverschedules "github.com/elentok/gx/server/schedules"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

// SeedSchedules writes the scenario's Schedule files with the schedules store and
// their switch, baseline and skip log with the server's state API, so the server
// reads what its own writes would have made. The machine id is fixed first so the
// seeded One-offs' Dedupe keys match the server's.
func SeedSchedules(stateDir, storeDir string, sc spec.Scenario, now time.Time) error {
	if len(sc.Schedules) == 0 {
		return nil
	}
	state, err := serverschedules.OpenWithID(stateDir, spec.SchedulesMachineID)
	if err != nil {
		return err
	}
	store := schedules.NewStore(storeDir)
	for _, s := range sc.Schedules {
		// A folder without project.json is a project the server does not know.
		if err := os.MkdirAll(filepath.Join(storeDir, s.Project), 0o755); err != nil {
			return err
		}
		// An edit never starts a run for a time before the save, so a seeded overdue set time needs a
		// save time that is not after its baseline.
		if !s.Baseline.IsZero() {
			at := s.Baseline
			store.WithClock(func() time.Time { return at })
		}
		made, err := store.Create(s.Project, schedules.Schedule{Name: s.Name, Prompt: s.Prompt, Action: schedules.Action(s.Action), Days: s.Days, Times: s.Times, LateLimitHours: s.LateLimitHours})
		if err != nil {
			return err
		}
		key := serverschedules.Key{Project: s.Project, Slug: made.Slug}
		if s.On {
			baseline := s.Baseline
			if baseline.IsZero() {
				baseline = now
			}
			if err := state.Enable(key, baseline); err != nil {
				return err
			}
		}
		if g := s.Green; g != nil {
			out := state.OutputPath(g.RunID)
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(out, []byte(g.Output), 0o644); err != nil {
				return err
			}
			rec := dailyrun.Record{LastGreenCommit: g.Commit, LastGreenAt: g.At, OutputLink: out}
			if err := dailyrun.WriteRecord(stateDir, s.Project, made.Slug, rec); err != nil {
				return err
			}
		}
		for _, r := range s.ShellRuns {
			code := dailyrun.SkipExitCode
			run := serverschedules.ShellRun{Key: key, SetTime: r.SetTime, Status: serverschedules.RunSkipped, Reason: r.Reason, Finished: r.SetTime.Add(time.Minute), ExitCode: &code}
			if _, err := state.ShellRuns().Create(run); err != nil {
				return err
			}
		}
		for _, sk := range s.Skips {
			if err := state.AppendSkip(key, sk); err != nil {
				return err
			}
		}
	}
	return nil
}
