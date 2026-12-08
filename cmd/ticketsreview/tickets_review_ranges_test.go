package ticketsreview

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdtest"
)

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
	// With 01 and 03 from the setup: range 1 ends at 13, range 2 holds 14 and 15.
	for i := 4; i <= 16; i++ {
		typ := "implement"
		if i == 16 {
			typ = "verify" // in no digest
		}
		fm := fmt.Sprintf("---\nid: \"%02d\"\nstatus: done\ntype: %s\n---\n\n# Title\n", i, typ)
		cmdtest.WriteEpicTicket(t, scratch, "epic", fmt.Sprintf("%02d-t.md", i), fm)
	}
	commit := func(id string, files map[string]string) {
		commitForTicket(t, repo, epicName+"/"+id, files)
	}
	commit("04", map[string]string{"pkg/t04.go": "package pkg\n", "pkg/t04_test.go": "package pkg\n"})
	commit("05", map[string]string{"pkg/shared.go": "package pkg\n"})
	commit("14", map[string]string{"pkg/t14.go": "package pkg\n"})
	commit("15", map[string]string{"pkg/shared.go": "package pkg\n\nvar x int\n"})
	commit("16", map[string]string{"pkg/verify.go": "package pkg\n"})

	index, ranges := rangeBundle(t, repo)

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
func checkOneRange(t *testing.T, file string, wantFiles []string, wantLine string) {
	t.Helper()
	repo, _ := reviewBundleRepo(t, map[string]string{file: "x\n"})

	index, ranges := rangeBundle(t, repo)

	if !slices.Equal(ranges["1"], wantFiles) || len(ranges) > 1 {
		t.Errorf("range files = %v, want only range 1 with %v", ranges, wantFiles)
	}
	if !strings.Contains(index, wantLine) {
		t.Errorf("index.md missing %q:\n%s", wantLine, index)
	}
}

func TestExecute_TicketsReviewBundle_OneRange(t *testing.T) {
	t.Parallel()
	checkOneRange(t, "pkg/a.go", []string{"pkg/a.go"}, "- range 1 (tickets-1.md): range-1-go-1.diff\n")
}

func TestExecute_TicketsReviewBundle_RangeWithNoDiffFileSaysSo(t *testing.T) {
	t.Parallel()
	checkOneRange(t, "go.sum", nil, "- range 1 (tickets-1.md): no diff file\n")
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
