package merge

import (
	"path/filepath"
	"testing"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/ralphloop/internal/fakes"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
)

func TestTicketIDIn_AcceptsEveryEpicName(t *testing.T) {
	names := EpicNames(tickets.Epic{Name: "new", BranchName: "mid", ListedBranch: "listed"})
	for _, epic := range []string{"new", "mid", "listed", "proj:new", "proj:mid", "proj:listed"} {
		if id, ok := TicketIDIn(epic+"/03", names); !ok || id != "03" {
			t.Errorf("TicketIDIn(%s/03) = %q, %v, want 03", epic, id, ok)
		}
	}
	if id, ok := TicketIDIn("proj:other/03", names); ok {
		t.Errorf("TicketIDIn of another epic = %q, want nothing", id)
	}
}

func TestMergeTicket_TicketInTrackerLayout_StampsCanonicalAddress(t *testing.T) {
	dir, lp := mergeFixture(t, false)
	lp.TicketPath = filepath.Join(t.TempDir(), "proj", "main", "issues", "03-x.md")

	res, err := MergeTicket(MergeDepsOf(fakes.TestDeps()), lp)
	if err != nil {
		t.Fatalf("MergeTicket: %v", err)
	}
	if want := "proj:main/03"; res.TrailerValue != want {
		t.Errorf("TrailerValue = %q, want %q", res.TrailerValue, want)
	}
	if found, err := history.TrailerCommitExists(dir, "HEAD", TicketTrailerKey, "proj:main/03"); err != nil || !found {
		t.Errorf("merged commit missing address trailer (found=%v err=%v)", found, err)
	}
}

// An earlier epic with the same slug left ticket 03's trailer on trunk, behind
// the iteration base. That trailer must not make the new ticket 03 ambiguous.
func TestMergeTicket_ReusedAddressTrailerBehindBase_Merges(t *testing.T) {
	dir := testutil.TempRepo(t)
	testutil.WriteFile(t, dir, "old.txt", "old run\n")
	testutil.CommitAll(t, dir, "old run of ticket 03")
	if err := history.AppendTrailer(dir, TicketTrailerKey, "proj:main/03"); err != nil {
		t.Fatalf("AppendTrailer: %v", err)
	}
	base, _ := git.RevParse(dir, "HEAD")
	testutil.MustGitExported(t, dir, "checkout", "-b", "iter", base)
	testutil.WriteFile(t, dir, "new.txt", "new run\n")
	testutil.CommitAll(t, dir, "new run of ticket 03")
	tip, _ := git.RevParse(dir, "HEAD")
	testutil.MustGitExported(t, dir, "checkout", "main")

	res, err := MergeTicket(MergeDepsOf(fakes.TestDeps()), MergeParams{
		FeatureWorktree: dir,
		FeatureBranch:   "main",
		TicketID:        "03",
		SourceRange:     SourceRange{Base: base, Tip: tip},
	})
	if err != nil || res.Outcome != Merged {
		t.Fatalf("MergeTicket = (%+v, %v), want Merged", res, err)
	}
}

func TestMergedTicketsSince_SkipsTrailersReachableFromBase(t *testing.T) {
	dir := testutil.TempRepo(t)
	testutil.WriteFile(t, dir, "f.txt", "a")
	testutil.CommitAll(t, dir, "old")
	if err := history.AppendTrailer(dir, TicketTrailerKey, "proj:main/01"); err != nil {
		t.Fatalf("AppendTrailer: %v", err)
	}
	base, _ := git.RevParse(dir, "HEAD")
	testutil.WriteFile(t, dir, "f.txt", "b")
	testutil.CommitAll(t, dir, "new")
	if err := history.AppendTrailer(dir, TicketTrailerKey, "proj:main/02"); err != nil {
		t.Fatalf("AppendTrailer: %v", err)
	}

	got, err := MergedTicketsSince(dir, base, "main", []string{"main"})
	if err != nil {
		t.Fatalf("MergedTicketsSince: %v", err)
	}
	if len(got) != 1 || !got["02"] {
		t.Errorf("MergedTicketsSince = %v, want exactly 02", got)
	}
}

// After a squash the ticket lines are the only evidence, and a renamed epic's
// lines name the folder while the lookup reads the branch.
func TestMergedTickets_CountsTheEpicsOtherNames(t *testing.T) {
	dir := testutil.TempRepo(t)
	testutil.WriteFile(t, dir, "f.txt", "a")
	testutil.CommitAll(t, dir, "squashed\n\n"+
		"Ralph-Loop-Ticket: main/01\nRalph-Loop-Ticket: proj:folder/02\n"+
		"Ralph-Loop-Ticket: listed/03\nRalph-Loop-Ticket: proj:other/04")

	got, err := MergedTickets(dir, "main", []string{"main", "folder", "listed"})
	if err != nil {
		t.Fatalf("MergedTickets: %v", err)
	}
	if len(got) != 3 || !got["01"] || !got["02"] || !got["03"] {
		t.Errorf("MergedTickets = %v, want exactly 01, 02 and 03", got)
	}
}

func TestMergedTickets_ReadsOldAndNewTrailerForms(t *testing.T) {
	dir := testutil.TempRepo(t)
	for i, value := range []string{
		"main/01",       // legacy <featureBranch>/<id>
		"proj:main/02",  // canonical address
		"proj:other/03", // another epic
		"other/04",      // another epic, legacy
		"not-a-trailer", // unparsable
	} {
		testutil.WriteFile(t, dir, "f.txt", value)
		testutil.CommitAll(t, dir, "c"+string(rune('a'+i)))
		if err := history.AppendTrailer(dir, TicketTrailerKey, value); err != nil {
			t.Fatalf("AppendTrailer: %v", err)
		}
	}

	got, err := MergedTickets(dir, "main", []string{"main"})
	if err != nil {
		t.Fatalf("MergedTickets: %v", err)
	}
	if len(got) != 2 || !got["01"] || !got["02"] {
		t.Errorf("MergedTickets = %v, want exactly 01 and 02", got)
	}
}
