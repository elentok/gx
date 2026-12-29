package ticketsreview

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/git"
)

// addRangeTickets files the tickets that make the epic two ranges. With 01 and
// 03 from the setup, range 1 ends at 13 and range 2 holds 14 and 15. Ticket 16
// is a verify ticket, in no digest.
func addRangeTickets(t *testing.T, scratch string) {
	t.Helper()
	for i := 4; i <= 16; i++ {
		typ := "implement"
		if i == 16 {
			typ = "verify"
		}
		fm := fmt.Sprintf("---\nid: \"%02d\"\nstatus: done\ntype: %s\n---\n\n# Title\n", i, typ)
		cmdtest.WriteEpicTicket(t, scratch, "epic", fmt.Sprintf("%02d-t.md", i), fm)
	}
}

// twoRangeRepo is a two-range epic whose branch has no commit yet. trunk files
// are older than the review range.
func twoRangeRepo(t *testing.T, trunk map[string]string) string {
	t.Helper()
	repo, store := reviewBundleRepo(t, nil)
	addRangeTickets(t, filepath.Join(store, "proj"))
	onTrunk(t, repo, trunk)
	return repo
}

// rangeText joins the diff files of range n.
func rangeText(t *testing.T, out, n string) string {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(out, "range-"+n+"-*.diff"))
	if err != nil {
		t.Fatal(err)
	}
	var all strings.Builder
	for _, name := range names {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		all.Write(data)
	}
	return all.String()
}

func checkHolds(t *testing.T, label, text string, has, lacks []string) {
	t.Helper()
	for _, s := range has {
		if !strings.Contains(text, s) {
			t.Errorf("%s lacks %q:\n%s", label, s, text)
		}
	}
	for _, s := range lacks {
		if strings.Contains(text, s) {
			t.Errorf("%s holds %q:\n%s", label, s, text)
		}
	}
}

func TestExecute_TicketsReviewBundle_SharedFileShowsEachRangesOwnCommits(t *testing.T) {
	t.Parallel()
	const spec = "docs/specs/epic.md"
	base := numberedLines("line")
	repo := twoRangeRepo(t, map[string]string{"pkg/shared.go": base, "pkg/own.go": base, "docs/x.md": "x\n"})
	writeRepoFiles(t, repo, map[string]string{spec: ""})
	edit := func(ticket, file, content string) {
		commitForTicket(t, repo, "epic/"+ticket, map[string]string{file: content})
	}
	edit("04", spec, "SPEC-ONE\n")
	edit("04", "pkg/shared.go", "FIRST\n"+base)
	edit("04", "pkg/own.go", "OWN-DRAFT\n"+base)
	edit("05", "pkg/own.go", "OWN-FINAL\n"+base)
	edit("14", "pkg/shared.go", "FIRST\n"+base+"SECOND\n")
	edit("14", spec, "SPEC-ONE\nSPEC-TWO\n")
	edit("16", "pkg/shared.go", "FIRST\n"+base+"SECOND\nVERIFY\n")

	_, out, _ := rangeBundle(t, repo)

	one, two := rangeText(t, out, "1"), rangeText(t, out, "2")
	checkHolds(t, "range 1", one, []string{"\n+FIRST\n", "\n+OWN-FINAL\n"}, []string{"+SECOND", "+VERIFY", "OWN-DRAFT", "SPEC-"})
	checkHolds(t, "range 2", two, []string{"\n+SECOND\n", "\n+VERIFY\n"}, []string{"+FIRST", "OWN-", "SPEC-"})
	if strings.Index(two, "\n+SECOND\n") > strings.Index(two, "\n+VERIFY\n") {
		t.Errorf("range 2 does not list its commits oldest first:\n%s", two)
	}
	whole, err := os.ReadFile(filepath.Join(out, "diff-go-1.diff"))
	if err != nil {
		t.Fatal(err)
	}
	// A file of one range keeps its whole-epic section.
	_, own, _ := strings.Cut(string(whole), "diff --git a/pkg/own.go ")
	own, _, _ = strings.Cut(own, "diff --git ")
	checkHolds(t, "range 1", one, []string{"diff --git a/pkg/own.go " + own}, nil)
	checkHolds(t, "whole diff", string(whole), []string{"\n+FIRST\n", "\n+SECOND\n", "\n+VERIFY\n"}, nil)
}

func TestExecute_TicketsReviewBundle_MergeResolutionIsTheLastRanges(t *testing.T) {
	t.Parallel()
	repo := twoRangeRepo(t, map[string]string{"pkg/shared.go": "start\n"})
	gitIn(t, repo, "branch", "side")
	commitForTicket(t, repo, "epic/04", map[string]string{"pkg/shared.go": "OURS\n"})
	gitIn(t, repo, "checkout", "side")
	commitForTicket(t, repo, "epic/05", map[string]string{"pkg/shared.go": "THEIRS\n"})
	gitIn(t, repo, "checkout", "ralph-loop/epic")
	if _, _, err := git.Run(repo, cmdtest.EnvFor(t), "merge", "side"); err == nil {
		t.Fatal("merge side: want a conflict")
	}
	writeRepoFiles(t, repo, map[string]string{"pkg/shared.go": "RESOLVED\n"})
	gitIn(t, repo, "commit", "-am", "merge side")

	_, out, _ := rangeBundle(t, repo)

	checkHolds(t, "range 1", rangeText(t, out, "1"), []string{"\n+OURS\n", "\n+THEIRS\n"}, []string{"+RESOLVED"})
	checkHolds(t, "range 2", rangeText(t, out, "2"), []string{"\n+RESOLVED\n"}, nil)
}

func TestExecute_TicketsReviewBundle_RangesOfAMovedFile(t *testing.T) {
	t.Parallel()
	base := numberedLines("line")
	repo := twoRangeRepo(t, map[string]string{"pkg/old.go": base})
	commitForTicket(t, repo, "epic/04", map[string]string{"pkg/old.go": "EDITED\n" + base})
	gitIn(t, repo, "mv", "pkg/old.go", "pkg/new.go")
	gitIn(t, repo, "commit", "-m", "work\n\nRalph-Loop-Ticket: epic/14")

	_, out, _ := rangeBundle(t, repo)

	one, two := rangeText(t, out, "1"), rangeText(t, out, "2")
	checkHolds(t, "range 1", one, []string{"diff --git a/pkg/old.go b/pkg/old.go\n", "\n+EDITED\n"}, []string{"rename to"})
	checkHolds(t, "range 2", two, []string{"rename from pkg/old.go\nrename to pkg/new.go\n"}, []string{"+EDITED", "a/pkg/old.go b/pkg/old.go"})
	if n := strings.Count(two, "diff --git "); n != 1 {
		t.Errorf("range 2 holds %d diff sections, want 1:\n%s", n, two)
	}
}

func TestExecute_TicketsReviewBundle_MoveOfOneRangeIsOneRenameDiff(t *testing.T) {
	t.Parallel()
	repo := twoRangeRepo(t, map[string]string{"pkg/old.go": numberedLines("line")})
	gitIn(t, repo, "mv", "pkg/old.go", "pkg/new.go")
	gitIn(t, repo, "commit", "-m", "work\n\nRalph-Loop-Ticket: epic/04")

	_, out, _ := rangeBundle(t, repo)

	want := "diff --git a/pkg/old.go b/pkg/new.go\nsimilarity index 100%\nrename from pkg/old.go\nrename to pkg/new.go\n"
	if got := rangeText(t, out, "1"); got != want {
		t.Errorf("range 1 = %q, want %q", got, want)
	}
	if got := rangeText(t, out, "2"); got != "" {
		t.Errorf("range 2 = %q, want nothing", got)
	}
}

// checkDiffPerRange builds a two-range epic whose ticket lines name epicName.
// entry, when set, is the epic's own frontmatter.
func checkDiffPerRange(t *testing.T, entry, epicName string) {
	t.Helper()
	// The setup commit of pkg/a.go has no ticket line.
	repo, store := reviewBundleRepo(t, map[string]string{"pkg/a.go": "package pkg\n"})
	scratch := filepath.Join(store, "proj")
	if entry != "" {
		if err := os.WriteFile(filepath.Join(scratch, "epic", "ticket.md"), []byte(entry), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	addRangeTickets(t, scratch)
	commit := func(id string, files map[string]string) {
		commitForTicket(t, repo, epicName+"/"+id, files)
	}
	commit("04", map[string]string{"pkg/t04.go": "package pkg\n", "pkg/t04_test.go": "package pkg\n"})
	commit("05", map[string]string{"pkg/shared.go": "package pkg\n"})
	commit("14", map[string]string{"pkg/t14.go": "package pkg\n"})
	commit("15", map[string]string{"pkg/shared.go": "package pkg\n\nvar x int\n"})
	commit("16", map[string]string{"pkg/verify.go": "package pkg\n"})

	index, out, ranges := rangeBundle(t, repo)

	checkLineCounts(t, index, out, "whole diff:\nwc -l DIR/diff-go-1.diff DIR/diff-tests-1.diff\n\n"+
		"range 1 (tickets-1.md):\nwc -l DIR/range-1-go-1.diff DIR/range-1-tests-1.diff\n\n"+
		"range 2 (tickets-2.md):\nwc -l DIR/range-2-go-1.diff")

	// A file with no digest ticket goes to the last range.
	for n, want := range map[string][]string{
		"1": {"pkg/shared.go", "pkg/t04.go", "pkg/t04_test.go"},
		"2": {"pkg/a.go", "pkg/shared.go", "pkg/t14.go", "pkg/verify.go"},
	} {
		if !slices.Equal(ranges[n], want) {
			t.Errorf("range %s files = %v, want %v", n, ranges[n], want)
		}
	}
	for _, want := range []string{
		"- range 1 (tickets-1.md): range-1-go-1.diff, range-1-tests-1.diff\n",
		"- range 2 (tickets-2.md): range-2-go-1.diff\n",
		"- pkg/t04.go: go, diff-go-1.diff\n",
	} {
		if !strings.Contains(index, want) {
			t.Errorf("index.md missing %q:\n%s", want, index)
		}
	}
}

func TestExecute_TicketsReviewBundle_DiffPerRange(t *testing.T) {
	t.Parallel()
	checkDiffPerRange(t, "", "epic")
}

func TestExecute_TicketsReviewBundle_DiffPerRangeOfARenamedBranch(t *testing.T) {
	t.Parallel()
	checkDiffPerRange(t, "---\nstatus: open\nbranch_name: renamed\n---\n", "renamed")
}

// checkOneRange builds a one-range epic that changed only file.
func checkOneRange(t *testing.T, file string, wantFiles []string, wantLine, wantCounts string) {
	t.Helper()
	repo, _ := reviewBundleRepo(t, map[string]string{file: "x\n"})

	index, out, ranges := rangeBundle(t, repo)

	checkLineCounts(t, index, out, wantCounts)

	if !slices.Equal(ranges["1"], wantFiles) || len(ranges) > 1 {
		t.Errorf("range files = %v, want only range 1 with %v", ranges, wantFiles)
	}
	if !strings.Contains(index, wantLine) {
		t.Errorf("index.md missing %q:\n%s", wantLine, index)
	}
}

func TestExecute_TicketsReviewBundle_OneRange(t *testing.T) {
	t.Parallel()
	checkOneRange(t, "pkg/a.go", []string{"pkg/a.go"}, "- range 1 (tickets-1.md): range-1-go-1.diff\n",
		"whole diff:\nwc -l DIR/diff-go-1.diff\n\nrange 1 (tickets-1.md):\nwc -l DIR/range-1-go-1.diff")
}

func TestExecute_TicketsReviewBundle_RangeWithNoDiffFileSaysSo(t *testing.T) {
	t.Parallel()
	checkOneRange(t, "go.sum", nil, "- range 1 (tickets-1.md): no diff file\n", "none")
}

func TestExecute_TicketsReviewBundle_LateTicketsHoldNoDeviations(t *testing.T) {
	t.Parallel()
	repo, store := reviewBundleRepo(t, map[string]string{"pkg/a.go": "package pkg\n"})
	fm := "---\nid: \"03\"\nstatus: open\ntype: implement\n---\n\n# Late fix\n\n## Spec deviations\n\n- late deviation\n"
	cmdtest.WriteEpicTicket(t, filepath.Join(store, "proj"), "epic", "03-late.md", fm)
	out := filepath.Join(t.TempDir(), "bundle")
	if _, err := runIn(t, repo, "tickets", "review-bundle", "proj:epic", "--out", out); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	late := read("late-tickets.md")
	if !strings.Contains(late, "- proj:epic/03 Late fix (open)\n") || strings.Contains(late, "deviation") {
		t.Errorf("late-tickets.md wants the late ticket and no deviation:\n%s", late)
	}
	if index := read("index.md"); !strings.Contains(index, "late-tickets.md") {
		t.Errorf("index.md does not name late-tickets.md:\n%s", index)
	}
	if dev := read("deviations.md"); !strings.Contains(dev, "- late deviation\n") {
		t.Errorf("deviations.md lost the late ticket's deviation:\n%s", dev)
	}
}
