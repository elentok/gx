package mockreview

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/mockresults"
	reviewdata "github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/mockrun"
	"github.com/elentok/gx/tickets/schema"
)

// Outcome is what the check of an epic's mock states came to.
type Outcome string

const (
	Clean       Outcome = "clean"
	NeedsReview Outcome = "needs review"
	CannotRun   Outcome = "cannot run"
)

// Result is an Outcome, with the cause of a CannotRun.
type Result struct {
	Outcome Outcome
	Cause   error
	// Open is set on a NeedsReview with an open difference or a screen that did
	// not open, which an Agent sorts first. Repairs alone go to the Person.
	Open bool
}

// Union is every mock state the tickets of e list, each screen once, less what
// the Person removed. A state a ticket recorded as terminal has nothing to open
// in a browser and is left out, unless it was handed to the mock review and is
// not yet checked in the terminal.
func Union(e tickets.Epic) []mockmisses.Unit {
	return union(e, removalsOf(e))
}

func union(e tickets.Epic, removals mockapprovals.Removals) []mockmisses.Unit {
	units, _ := removals.Standing(listedUnits(e, removals), nil)
	return units
}

// removalsOf drops the load error: an unread source removes nothing, so its
// screens stay listed.
func removalsOf(e tickets.Epic) mockapprovals.Removals {
	r, _ := mockapprovals.LoadRemovals(e.Path, e.Tickets)
	return r
}

// notYetInMock holds the parts the Person kept as missing while the stored mock
// still has them: the run must measure them once more, or updateKept has no
// difference to update the mock from.
func notYetInMock(data reviewdata.Data) func(reviewdata.Screen, string) bool {
	return func(screen reviewdata.Screen, part string) bool {
		return slices.ContainsFunc(data.Measurements, func(m reviewdata.Measurement) bool {
			return m.Screen == screen && slices.ContainsFunc(m.Differences, func(d reviewdata.Difference) bool {
				return d.Part == part && partAbsent(d) && mockapprovals.Kept(data, screen, d)
			})
		})
	}
}

func partAbsent(d reviewdata.Difference) bool {
	return d.Property == "part" && d.BuiltValue == "absent"
}

func listedUnits(e tickets.Epic, removals mockapprovals.Removals) []mockmisses.Unit {
	projectDir := filepath.Dir(e.Path)
	var units []mockmisses.Unit
	terminal := map[reviewdata.Screen][]mockresults.Result{}
	handed := map[string]bool{}
	for _, t := range e.Tickets {
		units = append(units, mockmisses.Units(projectDir, t.Body)...)
		maps.Copy(handed, mockresults.HandedToReview(t.Body))
		for line := range strings.Lines(schema.Section(t.Body, mockresults.Heading)) {
			if r, ok := mockresults.ParseLine(line); ok && r.Terminal() {
				screen := reviewdata.Screen{File: r.File, State: r.State, Width: r.Width}
				terminal[screen] = append(terminal[screen], r)
			}
		}
	}
	// An unread review approves nothing, so its screens stay listed.
	data, _ := reviewdata.Load(e.Path)
	return slices.DeleteFunc(mockresults.MergeUnits(units), func(u mockmisses.Unit) bool {
		results := terminal[screenOf(u)]
		if len(results) == 0 {
			return false
		}
		return !handed[u.File+"|"+u.State] || checkedInTerminal(e, data, u, results, removals)
	})
}

// checkedInTerminal says whether every listed part of u that was not removed has
// a result, and each of those results settles it for the review. Unlike at a
// finish, an unchecked result never does, marked or not: the Person has to see
// that screen.
func checkedInTerminal(e tickets.Epic, data reviewdata.Data, u mockmisses.Unit, results []mockresults.Result, removals mockapprovals.Removals) bool {
	screen := screenOf(u)
	approve := func(_, _, _ string, d reviewdata.Difference) bool { return approved(e, data, screen, d) }
	for _, part := range u.Parts {
		if removals.Part(screen, part) {
			continue
		}
		found := false
		for _, r := range results {
			if r.Part != part {
				continue
			}
			status := mockresults.UnitStatus{
				File: u.File, State: u.State, Freshness: mockresults.Fresh, Terminal: true,
				Verdict: r.Verdict, Note: r.Note,
			}
			if r.Verdict == "unchecked" || !mockresults.PartChecked(status, "", approve) {
				return false
			}
			found = true
		}
		if !found {
			return false
		}
	}
	return true
}

func screenOf(u mockmisses.Unit) reviewdata.Screen {
	return reviewdata.Screen{File: u.File, State: u.State, Width: u.Width}
}

// Check runs the union of e's mock states in the worktree of browser, records
// the results on e's mock review ticket and says what they come to.
func Check(ctx context.Context, e tickets.Epic, browser mockcapture.Browser, out io.Writer, deps mockrun.Deps) Result {
	result, err := check(ctx, e, browser, out, deps)
	if err != nil {
		return Result{Outcome: CannotRun, Cause: err}
	}
	return result
}

func check(ctx context.Context, e tickets.Epic, browser mockcapture.Browser, out io.Writer, deps mockrun.Deps) (Result, error) {
	i := slices.IndexFunc(e.Tickets, tickets.Ticket.IsMockReview)
	if i < 0 {
		return Result{}, errors.New("the epic has no mock review ticket")
	}
	earlier, err := reviewdata.Load(e.Path)
	if err != nil {
		return Result{}, err
	}
	removals := removalsOf(e)
	units, _ := removals.Standing(listedUnits(e, removals), notYetInMock(earlier))
	var report mockrun.Report
	options := mockrun.Options{
		TicketPath: e.Tickets[i].FilePath(), ProjectDir: filepath.Dir(e.Path),
		Browser: browser, Out: out, Units: units, Report: &report,
	}
	// An empty union has nothing to run, and may still have repairs to show.
	if len(units) > 0 {
		err := mockrun.Run(ctx, options, deps)
		switch {
		case report.FixtureErr != nil:
			return Result{}, fmt.Errorf("the fixture did not start: %w", report.FixtureErr)
		case !report.Complete:
			return Result{}, err
		case report.CompareErr != nil:
			return Result{}, fmt.Errorf("the compare failed for every state: %w", report.CompareErr)
		case err != nil:
			// Recorded states stand: a failed one is counted in the report.
			fmt.Fprintln(out, err)
		}
	}
	data, err := reviewdata.Load(e.Path)
	if err != nil {
		return Result{}, err
	}
	ran := measuredScreens(units, report.Skipped, report.Unchecked)
	if err := approveKeptAbsences(e.Path, &data, ran); err != nil {
		return Result{}, err
	}
	// Judged before the update, which only takes approved differences away.
	open := needsLook(removals, report) || hasOpenDifference(e, data, units, report.Skipped)
	if err := updateKept(ctx, e, data, ran, options, deps); err != nil {
		return Result{}, err
	}
	unseen := slices.ContainsFunc(data.Repairs, func(r reviewdata.Repair) bool { return !data.Settled(r.ID) })
	if !open && !unseen {
		return Result{Outcome: Clean}, nil
	}
	if err := regroupAfterCheck(e); err != nil {
		return Result{}, err
	}
	return Result{Outcome: NeedsReview, Open: open}, nil
}

// needsLook says whether a screen was not compared for a reason the Person has
// not answered yet.
func needsLook(removals mockapprovals.Removals, report mockrun.Report) bool {
	return slices.ContainsFunc(report.Unchecked, func(u mockmisses.Unit) bool {
		unshowable := report.Unshowable[screenOf(u)]
		return len(unshowable) == 0 || slices.ContainsFunc(unshowable, func(part string) bool {
			return !removals.AnsweredUnshowable(part)
		})
	})
}

// hasOpenDifference looks only at the screens this run measured: a screen that
// was not run may still have an old measurement.
func hasOpenDifference(e tickets.Epic, data reviewdata.Data, units, skipped []mockmisses.Unit) bool {
	ran := measuredScreens(units, skipped)
	for _, m := range data.Measurements {
		if !ran[m.Screen] {
			continue
		}
		for _, d := range m.Differences {
			if !approved(e, data, m.Screen, d) {
				return true
			}
		}
	}
	return false
}

// approved says whether the review's data or any ticket of the epic holds the
// Person's approval of d.
func approved(e tickets.Epic, data reviewdata.Data, screen reviewdata.Screen, d reviewdata.Difference) bool {
	return mockapprovals.Kept(data, screen, d) || slices.ContainsFunc(e.Tickets, func(t tickets.Ticket) bool {
		return mockapprovals.Approver(t.FilePath())(t.Body, screen.File, screen.State, d)
	})
}
