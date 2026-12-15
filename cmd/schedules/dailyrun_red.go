package schedules

import (
	"context"
	"io"
	"time"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/check"
	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/schedules/dailyrun"
)

// onRed reruns the failing tests of the red check once and files the labelled
// ticket into the project's test-health epic, or notes a repeat of it.
func onRed(d Deps, dir, project, slug, output string, now func() time.Time) func(context.Context, string, dailyrun.Record) error {
	return func(_ context.Context, tip string, prev dailyrun.Record) error {
		dataDir, err := d.Dirs().DataDir()
		if err != nil {
			return err
		}
		stateDir, err := d.Dirs().StateDir()
		if err != nil {
			return err
		}
		checkProject, err := check.ResolveProject(d.Dirs(), dir)
		if err != nil {
			return err
		}
		records, err := check.ReadRecords(dataDir, checkProject)
		if err != nil {
			return err
		}
		kinds, exit, err := dailyrun.LoadRedKinds(dataDir, records, tip)
		if err != nil {
			return err
		}
		root, _, err := ticketref.ResolveProject(d.Env, project)
		if err != nil {
			return err
		}
		short, err := git.ShortHash(dir, tip)
		if err != nil {
			short = tip
		}
		red := dailyrun.RedRun{
			Schedule: slug, Commit: short, Output: output, Exit: exit, Kinds: kinds,
			Rerun: func(tool brief.Tool, args []string, rerunDir string) bool {
				code, _ := brief.RunOutcome(tool, brief.Options{Dir: rerunDir, Args: args, DataDir: dataDir, StateDir: stateDir, Out: io.Discard, Env: d.Env.Env})
				return code == brief.ExitPass
			},
		}
		since := dailyrun.EpicsSince{Epics: dailyrun.MergedEpics(root), Records: records, Packages: red.Packages()}
		green := since
		green.Since, green.Missing = dailyrun.NewGreenSince(prev, dir, now())
		red.Green = green.Section("Epics merged since the last green run")
		repeat := since
		repeat.Since, repeat.Missing = dailyrun.RedSince(prev)
		t := dailyrun.BuildRedTicket(red)
		return dailyrun.FileTicket(root, slug, t,
			"Fix the failing tests, or close this ticket when the label says flake and the test is steady.",
			t.Note(short, now().Format(time.DateOnly))+"\n\n"+repeat.Section("Epics merged since the previous red run"))
	}
}
