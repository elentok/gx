package dailyrun

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/check"
)

// Labels of a red run's ticket: what the one rerun of the failing tests showed.
const (
	LabelFlake       = "flake"
	LabelRealFailure = "real failure"
	LabelNotRerun    = "not rerun"
)

// FailedRun is one brief call of the red check that had failing tests.
type FailedRun struct {
	Tool brief.Tool
	Args []string
	Dir  string
	// Failed are the index names of its failing tests; Units are its parsed
	// failures, which carry the failure lines.
	Failed []string
	Units  []brief.Unit
}

// RedKind is one failed kind of the red check.
type RedKind struct {
	Kind string
	Runs []FailedRun
}

// RedRun is what the verb knows of a red check.
type RedRun struct {
	Schedule, Commit, Output string
	Exit                     int
	Kinds                    []RedKind
	// Green is the epics-since-last-green section the ticket body ends with.
	Green string
	// Rerun runs the tool again with args and reports whether it passed. It is
	// a field so tests never start a real tool.
	Rerun func(tool brief.Tool, args []string, dir string) bool
}

// HealthTicket is the test-health ticket a daily run files; Key is its dedupe key.
type HealthTicket struct {
	Slug, Title, Problem, Key, Label string
}

// BuildRedTicket reruns the failing tests once, only when every red kind names
// them and its tool can rerun them, and builds the labelled ticket.
func BuildRedTicket(r RedRun) HealthTicket {
	reran := r.plan() // nil when no run has failing tests or one cannot be rerun
	t := HealthTicket{Slug: "daily-run-red", Label: r.rerunLabel(reran)}
	var b strings.Builder
	fmt.Fprintf(&b, "The daily run of Schedule %s was red. Label: **%s**.\n\n", r.Schedule, t.Label)
	fmt.Fprintf(&b, "- Trunk commit tested: %s\n- Output of the run: %s\n\n", r.Commit, cmp.Or(r.Output, "not saved"))
	if reran == nil {
		r.notRerunTicket(&t, &b)
	} else {
		r.rerunTicket(&t, &b)
	}
	if r.Green != "" {
		fmt.Fprintf(&b, "\n%s", r.Green)
	}
	t.Problem = b.String()
	return t
}

// rerunLabel reruns the planned tests and says what that showed.
func (r RedRun) rerunLabel(reran []rerun) string {
	if reran == nil {
		return LabelNotRerun
	}
	label := LabelFlake
	for _, p := range reran {
		if !r.Rerun(p.run.Tool, p.args, p.run.Dir) {
			label = LabelRealFailure
		}
	}
	return label
}

func (r RedRun) notRerunTicket(t *HealthTicket, b *strings.Builder) {
	kinds := r.kindNames()
	t.Key = fmt.Sprintf("%s|%s|exit %d", r.Schedule, strings.Join(kinds, ","), r.Exit)
	t.Title = fmt.Sprintf("Daily run red, not rerun: %s (%s)", strings.Join(kinds, ", "), r.Schedule)
	fmt.Fprintf(b, "Nothing was rerun: the project's command does not name failing tests (failed kinds: %s, exit %d).\n", strings.Join(kinds, ", "), r.Exit)
}

func (r RedRun) rerunTicket(t *HealthTicket, b *strings.Builder) {
	names := r.failedNames()
	t.Key = r.Schedule + "|" + strings.Join(names, "|")
	t.Title = fmt.Sprintf("Daily run red, %s: %d failing tests (%s)", t.Label, len(names), r.Schedule)
	b.WriteString("Failing tests, with the first failure line of each:\n\n")
	for _, n := range names {
		fmt.Fprintf(b, "- `%s`: %s\n", n, r.firstLine(n))
	}
}

// Note is the paragraph a repeat of the ticket adds.
func (t HealthTicket) Note(commit, day string) string {
	return fmt.Sprintf("Seen again on %s at trunk commit %s (%s).", day, commit, t.Label)
}

type rerun struct {
	run  FailedRun
	args []string
}

// plan builds the rerun of every run with failing tests, nil when any of them
// cannot be rerun on its own.
func (r RedRun) plan() []rerun {
	var out []rerun
	for _, k := range r.Kinds {
		for _, run := range k.Runs {
			var failing []brief.Unit
			for _, u := range run.Units {
				if slices.ContainsFunc(run.Failed, func(n string) bool { return unitNamed(run.Tool, u, n) }) {
					failing = append(failing, u)
				}
			}
			args := run.Tool.RerunArgs(run.Args, failing)
			if len(failing) == 0 || args == nil {
				return nil
			}
			out = append(out, rerun{run, args})
		}
	}
	return out
}

// unitNamed reports whether failure u is the test the index name names.
func unitNamed(tool brief.Tool, u brief.Unit, name string) bool {
	loc, test := tool.SplitTestName(name)
	return test != "" && u.Name == test && (loc == u.Location || strings.HasSuffix(u.Location, loc))
}

func (r RedRun) failedNames() []string {
	var names []string
	for _, k := range r.Kinds {
		for _, run := range k.Runs {
			names = append(names, run.Failed...)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func (r RedRun) kindNames() []string {
	var kinds []string
	for _, k := range r.Kinds {
		kinds = append(kinds, k.Kind)
	}
	slices.Sort(kinds)
	return slices.Compact(kinds)
}

// firstLine is the first failure line of the test named name.
func (r RedRun) firstLine(name string) string {
	for _, k := range r.Kinds {
		for _, run := range k.Runs {
			for _, u := range run.Units {
				if !unitNamed(run.Tool, u, name) {
					continue
				}
				if u.FailLine != "" {
					return u.FailLine
				}
				for line := range strings.SplitSeq(u.Text, "\n") {
					if line = strings.TrimSpace(line); line != "" {
						return line
					}
				}
			}
		}
	}
	return "no failure line in the saved output"
}

// LoadRedKinds reads the red kinds of the newest red record of the commit in
// recs: the failing names of each kind (Slow ones left out), and, from the
// brief index, the calls that failed and their parsed failures.
func LoadRedKinds(dataDir string, recs []check.Record, commit string) (kinds []RedKind, exit int, err error) {
	var rec check.Record
	found := false
	for i := len(recs) - 1; i >= 0 && !found; i-- {
		rec, found = recs[i], recs[i].Head == commit && recs[i].Exit != 0
	}
	if !found {
		return nil, 0, fmt.Errorf("no red check record for %s", commit)
	}
	for _, k := range rec.Kinds {
		if k.Status != check.StatusFail {
			continue
		}
		kind := RedKind{Kind: k.Kind}
		err := brief.ScanIndex(dataDir, rec.Run, func(l brief.IndexEntry) {
			if l.CheckRun != rec.Run || l.CheckKind != k.Kind || len(l.Failed) == 0 {
				return
			}
			tool, ok := brief.ToolByName(l.Tool)
			if !ok {
				return
			}
			run := FailedRun{Tool: tool, Args: l.Args, Dir: l.Dir, Failed: slices.DeleteFunc(slices.Clone(l.Failed), func(n string) bool { return slices.Contains(k.Slow, n) })}
			if out, err := os.ReadFile(l.Log); err == nil {
				run.Units = tool.Parse(out, brief.ExitFail).Failures
			}
			kind.Runs = append(kind.Runs, run)
		})
		if err != nil {
			return nil, 0, err
		}
		kinds = append(kinds, kind)
	}
	return kinds, rec.Exit, nil
}
