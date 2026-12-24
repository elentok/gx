package sched

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/server/merge"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/settings"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketgit"
)

// rootRefsFixture is a repo with trunk develop and branches a (a stacked
// blocker's feature branch) and release-1.2, under an on-done project.
func rootRefsFixture(t *testing.T) (*Scheduler, string) {
	t.Helper()
	repo := testutil.TempRepo(t)
	for _, b := range []string{"develop", "a", "release-1.2"} {
		runGit(t, repo, "branch", b)
	}
	runGit(t, repo, "checkout", "-q", "a")
	runGit(t, repo, "commit", "-q", "--allow-empty", "-m", "blocker work")
	runGit(t, repo, "checkout", "-q", "main")
	store := t.TempDir()
	if err := os.MkdirAll(filepath.Join(store, "proj"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"name":"proj","repo":"` + repo + `","trunk":"develop","landing":"on-done"}`
	if err := os.WriteFile(filepath.Join(store, "proj", "project.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	s := &Scheduler{SchedulerDeps: SchedulerDeps{Log: slog.New(slog.NewTextHandler(io.Discard, nil)), TicketStore: store}}
	s.Projects = projects.NewRegistry(func() projects.Env { return projects.Env{TicketStore: store} }, s.Log, nil, &settings.Holder{}, nil, nil, nil)
	buildMerger(s)
	return s, repo
}

// mergeHost is the merge.Host the Merger asks for the base rules; it leaves
// the methods these tests never reach unset.
type mergeHost struct {
	merge.Host
	s *Scheduler
}

func (h mergeHost) RootRefs(project string, epics []tickets.Epic, epic string, t tickets.Ticket, repo string) (string, string, error) {
	return h.s.RootRefs(project, epics, epic, t, repo)
}

func (h mergeHost) MergeTarget(addr tickets.Address) (string, error) { return h.s.MergeTarget(addr) }

// buildMerger gives s a Merger that asks s for its refs. It copies s.Index.
func buildMerger(s *Scheduler) {
	s.Rec, _, s.Merger = merge.New(merge.Deps{
		Host: mergeHost{s: s}, Log: s.Log, Dirs: merge.Dirs{TicketStore: s.TicketStore},
		Idx: s.Index, Projects: s.Projects, Settings: &settings.Holder{},
	})
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestRootRefs(t *testing.T) {
	t.Parallel()
	stacked := func(base string) []tickets.Epic {
		return []tickets.Epic{
			{Name: "a", Tickets: []tickets.Ticket{{Number: 1, Identifier: "01", Status: "done"}}},
			{Name: "b", BlockedBy: []string{"a"}, Tickets: []tickets.Ticket{{Number: 1, Identifier: "01", Status: "open", Base: base}}},
		}
	}
	for name, tc := range map[string]struct {
		epics               []tickets.Epic
		mergeBlocker        bool
		wantBase, wantMerge string
	}{
		"no base starts from and lands on trunk": {
			epics: []tickets.Epic{{Name: "b", Tickets: []tickets.Ticket{{Number: 1, Identifier: "01", Status: "open"}}}}, wantBase: "develop", wantMerge: "develop",
		},
		"commitless ref is trunk": {
			epics: []tickets.Epic{{Name: "b", Tickets: []tickets.Ticket{{Number: 1, Identifier: "01", Status: "open", Commitless: true}}}}, wantBase: "develop", wantMerge: "develop",
		},
		"explicit base moves only the start":             {epics: stacked("release-1.2"), wantBase: "release-1.2", wantMerge: "develop"},
		"stacked root targets its unlanded blocker":      {epics: stacked(""), wantBase: "a", wantMerge: "a"},
		"stacked root targets trunk once blocker landed": {epics: stacked(""), mergeBlocker: true, wantBase: "develop", wantMerge: "develop"},
	} {
		t.Run(name, func(t *testing.T) {
			s, repo := rootRefsFixture(t)
			if tc.mergeBlocker {
				runGit(t, repo, "branch", "-f", "develop", "a")
			}
			e := tc.epics[len(tc.epics)-1]
			base, target, err := s.RootRefs("proj", tc.epics, e.Name, e.Tickets[0], repo)
			if err != nil || base != tc.wantBase || target != tc.wantMerge {
				t.Errorf("got (%q, %q, %v), want (%q, %q)", base, target, err, tc.wantBase, tc.wantMerge)
			}
		})
	}
}

func TestCommitlessRef_MockReviewReadsTheFeatureBranch(t *testing.T) {
	t.Parallel()
	s, repo := rootRefsFixture(t)
	// Branch a is one commit ahead of trunk; epic b has no branch.
	for name, tc := range map[string]struct {
		epic, ticketType, want string
	}{
		"mock review reads the branch tip": {"a", "mock-review", revParse(t, repo, "a")},
		"mock review with no branch":       {"b", "mock-review", revParse(t, repo, "develop")},
		"other ticket keeps the base":      {"a", "code-review", revParse(t, repo, "develop")},
	} {
		t.Run(name, func(t *testing.T) {
			ticket := tickets.Ticket{Number: 1, Identifier: "01", Status: "open", Type: tc.ticketType, Commitless: true}
			epics := []tickets.Epic{{Name: tc.epic, Tickets: []tickets.Ticket{ticket}}}
			ref, err := s.CommitlessRef(tickets.Address{Project: "proj", Epic: tc.epic, ID: "01"}, ticket, repo, epics)
			if err != nil {
				t.Fatal(err)
			}
			if got := revParse(t, repo, ref); got != tc.want {
				t.Errorf("CommitlessRef(%s, %s) = %q at %s, want %s", tc.epic, tc.ticketType, ref, got, tc.want)
			}
		})
	}
}

func TestRootRefs_MergedBlockerWithDeletedBranchTargetsTrunk(t *testing.T) {
	t.Parallel()
	s, repo := rootRefsFixture(t)
	runGit(t, repo, "branch", "-m", "a", "c")
	blocker := tickets.Epic{Name: "a", MergedAt: time.Now(), Tickets: []tickets.Ticket{{Number: 1, Identifier: "01", Status: "done"}}}
	other := tickets.Epic{Name: "c", Tickets: []tickets.Ticket{{Number: 1, Identifier: "01", Status: "done"}}}
	for name, tc := range map[string]struct {
		dependent           tickets.Ticket
		epicBlockers        []string
		epics               []tickets.Epic
		wantBase, wantMerge string
	}{
		"derived from a merged blocker":   {tickets.Ticket{Number: 1, Identifier: "01", Status: "open"}, []string{"a"}, []tickets.Epic{blocker}, "develop", "develop"},
		"explicit base on merged blocker": {tickets.Ticket{Number: 1, Identifier: "01", Status: "open", Base: "a/01"}, nil, []tickets.Epic{blocker}, "develop", "develop"},
		"merged blocker is not ambiguous": {tickets.Ticket{Number: 1, Identifier: "01", Status: "open"}, []string{"a", "c"}, []tickets.Epic{blocker, other}, "c", "c"},
	} {
		t.Run(name, func(t *testing.T) {
			dependent := tickets.Epic{Name: "b", BlockedBy: tc.epicBlockers, Tickets: []tickets.Ticket{tc.dependent}}
			base, target, err := s.RootRefs("proj", append(tc.epics, dependent), "b", tc.dependent, repo)
			if err != nil || base != tc.wantBase || target != tc.wantMerge {
				t.Errorf("got (%q, %q, %v), want (%q, %q)", base, target, err, tc.wantBase, tc.wantMerge)
			}
		})
	}
}

// rootLowestEpics is epic b whose file order and finish order both differ
// from its numbers: the cancelled 01, stacked on a, is the Root ticket; 02
// and 03 carry a base: of their own that targets trunk.
func rootLowestEpics() []tickets.Epic {
	return []tickets.Epic{
		{Name: "a", Tickets: []tickets.Ticket{{Number: 1, Identifier: "01", Status: "done"}}},
		{Name: "b", BlockedBy: []string{"a"}, Tickets: []tickets.Ticket{
			{Number: 3, Identifier: "03", Status: "done", Base: "release-1.2"},
			{Number: 1, Identifier: "01", Status: "cancelled"},
			{Number: 2, Identifier: "02", Status: "open", Base: "release-1.2"},
		}},
	}
}

func TestEpicRefs_EveryCallerUsesTheLowestTicket(t *testing.T) {
	t.Parallel()
	s, repo := rootRefsFixture(t)
	epics := rootLowestEpics()
	finished, claimed := epics[1].Tickets[0], epics[1].Tickets[2]

	root, base, target, err := s.Merger.EpicRefs("proj", epics, "b", repo)
	if err != nil || root.Identifier != "01" || base != "a" || target != "a" {
		t.Fatalf("epicRefs = (%s, %q, %q, %v), want (01, a, a)", root.Identifier, base, target, err)
	}
	ref, stamp, _, err := s.ResolveBase(tickets.Address{Project: "proj", Epic: "b", ID: "02"}, claimed, repo, epics)
	if want := "a@" + revParse(t, repo, "a"); err != nil || ref != "a" || stamp != want {
		t.Errorf("ResolveBase =(%q, %q, %v), want (a, %s)", ref, stamp, err, want)
	}
	// b holds only a's work: landed on the root's target a, not on trunk.
	runGit(t, repo, "branch", "b", "a")
	if !s.Merger.NothingToMerge("proj", epics, ralphloop.OneIteration{Epic: "b", Ticket: finished}, repo) {
		t.Errorf("nothingToMerge = false, want b already on its target a")
	}
}

func TestResolveBase_ExistingFeatureBranchKeepsItsBase(t *testing.T) {
	t.Parallel()
	s, repo := rootRefsFixture(t)
	runGit(t, repo, "branch", "b", "main")
	epics := rootLowestEpics()
	_, stamp, _, err := s.ResolveBase(tickets.Address{Project: "proj", Epic: "b", ID: "02"}, epics[1].Tickets[2], repo, epics)
	if want := "a@" + revParse(t, repo, "main"); err != nil || stamp != want {
		t.Errorf("stamp = %q, %v, want %s", stamp, err, want)
	}
}

func revParse(t *testing.T, repo, ref string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", repo, "rev-parse", ref).Output()
	if err != nil {
		t.Fatalf("rev-parse %s: %v", ref, err)
	}
	return strings.TrimSpace(string(out))
}

func TestRootRefs_MissingTrunkFailsOnlyARootTargetingTrunk(t *testing.T) {
	t.Parallel()
	s, repo := rootRefsFixture(t)
	runGit(t, repo, "branch", "-D", "develop")
	blocker := tickets.Epic{Name: "a", Tickets: []tickets.Ticket{{Number: 1, Identifier: "01", Status: "done"}}}
	stacked := tickets.Epic{Name: "b", BlockedBy: []string{"a"}, Tickets: []tickets.Ticket{{Number: 1, Identifier: "01", Status: "open"}}}
	if base, target, err := s.RootRefs("proj", []tickets.Epic{blocker, stacked}, "b", stacked.Tickets[0], repo); err != nil || base != "a" || target != "a" {
		t.Errorf("stacked root = (%q, %q, %v), want (a, a)", base, target, err)
	}
	var missing *ticketgit.ErrTrunkMissing
	if _, _, err := s.RootRefs("proj", []tickets.Epic{blocker}, "a", blocker.Tickets[0], repo); !errors.As(err, &missing) {
		t.Errorf("top-level root err = %v, want ErrTrunkMissing", err)
	}
}
