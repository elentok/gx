package dailyrun

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/check"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/tickets"
)

// GreenWindowDays is how old the last green run may be before the ticket stops
// listing epics.
const GreenWindowDays = 30

// MergedEpic is an epic that merged into trunk. An epic with no merge time is
// never one.
type MergedEpic struct {
	Name     string
	MergedAt time.Time
}

// EpicsSince is the "epics merged since" part of a red run's ticket.
type EpicsSince struct {
	Epics []MergedEpic
	// Records are the project's check records, oldest first; only those of an
	// --affected run count.
	Records []check.Record
	// Packages are the packages of the failing tests.
	Packages []string
	Since    time.Time
	// Missing, when set, is printed instead of a list: no epics are listed.
	Missing string
}

// GreenSince is where the epics of a new red run start: the commit time of the
// last green run's trunk commit. Missing is set when there is no usable green
// run.
func GreenSince(prev Record, greenCommitTime, now time.Time) (since time.Time, missing string) {
	switch {
	case prev.LastGreenCommit == "":
		return time.Time{}, "no earlier green run"
	case now.Sub(prev.LastGreenAt) > GreenWindowDays*24*time.Hour:
		return time.Time{}, "no record"
	}
	return greenCommitTime, ""
}

// RedSince is where the epics of a repeat start: the previous red run's
// stored time.
func RedSince(prev Record) (since time.Time, missing string) {
	if prev.LastRedAt.IsZero() {
		return time.Time{}, "no earlier red run"
	}
	return prev.LastRedAt, ""
}

// MergedEpics lists the project's impl epics that have a merge time. A map
// epic copies the time of its impl epic and holds no code, so it is left out.
func MergedEpics(root string) []MergedEpic {
	epics, err := tickets.Load(root)
	if err != nil {
		return nil
	}
	var out []MergedEpic
	for _, e := range epics {
		if !e.MergedAt.IsZero() && !e.IsMap {
			out = append(out, MergedEpic{Name: e.Name, MergedAt: e.MergedAt})
		}
	}
	return out
}

// GreenCommitTime is the commit time of the last green run's trunk commit; a
// commit git no longer knows reads as the green run's own time (the green age
// check still bounds it).
func GreenCommitTime(dir string, prev Record) time.Time {
	if prev.LastGreenCommit == "" {
		return time.Time{}
	}
	at, err := git.CommitTime(dir, prev.LastGreenCommit)
	if err != nil {
		return prev.LastGreenAt
	}
	return at
}

// Section is a markdown paragraph under heading: the epics merged after Since,
// each marked when its newest --affected record before it left out a failing
// package.
func (e EpicsSince) Section(heading string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: ", heading)
	if e.Missing != "" {
		fmt.Fprintf(&b, "%s.\n", e.Missing)
		return b.String()
	}
	var later []MergedEpic
	for _, ep := range e.Epics {
		if ep.MergedAt.After(e.Since) {
			later = append(later, ep)
		}
	}
	if len(later) == 0 {
		b.WriteString("none.\n")
		return b.String()
	}
	slices.SortFunc(later, func(a, b MergedEpic) int { return a.MergedAt.Compare(b.MergedAt) })
	b.WriteString("\n\n")
	for _, ep := range later {
		fmt.Fprintf(&b, "- `%s` (merged %s)%s\n", ep.Name, ep.MergedAt.UTC().Format(time.DateOnly), e.skipNote(ep))
	}
	return b.String()
}

// skipNote is the note of an epic whose newest --affected record before its
// merge left out failing packages; no record or a picked package gives none.
func (e EpicsSince) skipNote(ep MergedEpic) string {
	rec := e.newestBefore(ep.MergedAt)
	if rec == nil || rec.Fallback != nil {
		return ""
	}
	var skipped []string
	for _, pkg := range e.Packages {
		if !slices.ContainsFunc(rec.Picked, func(p string) bool { return pickedCovers(p, pkg) }) {
			skipped = append(skipped, pkg)
		}
	}
	if len(skipped) == 0 {
		return ""
	}
	return " — skipped this package: " + strings.Join(skipped, ", ")
}

func (e EpicsSince) newestBefore(at time.Time) *check.AffectedRecord {
	var best *check.AffectedRecord
	var bestAt time.Time
	for _, r := range e.Records {
		t, err := time.Parse(time.RFC3339, r.Time)
		if r.Affected == nil || err != nil || !t.Before(at) || t.Before(bestAt) {
			continue
		}
		best, bestAt = r.Affected, t
	}
	return best
}

// pickedCovers reports whether a picked entry (a Go package dir, or a vitest
// file) covers the failing package pkg (an import path, or a folder).
func pickedCovers(picked, pkg string) bool {
	if slices.Contains([]string{".ts", ".tsx", ".js", ".jsx", ".mts", ".cts", ".mjs", ".cjs"}, path.Ext(picked)) {
		picked = path.Dir(picked)
	}
	return pkg == picked || strings.HasSuffix(pkg, "/"+picked)
}

// Packages are the packages of the failing tests: the Go package of a Go test,
// the folder of the test file for vitest and Playwright.
func (r RedRun) Packages() []string {
	var pkgs []string
	for _, k := range r.Kinds {
		for _, run := range k.Runs {
			_, isGo := run.Tool.(brief.GoTest)
			for _, name := range run.Failed {
				loc, test := run.Tool.SplitTestName(name)
				if test == "" {
					continue
				}
				if !isGo {
					loc = path.Dir(loc)
				}
				pkgs = append(pkgs, loc)
			}
		}
	}
	slices.Sort(pkgs)
	return slices.Compact(pkgs)
}
