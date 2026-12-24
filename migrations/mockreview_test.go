package migrations

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/mockresults"
	"github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/schema"
)

func TestDefault_StoreFromBeforeMockReviewReadsUnchanged(t *testing.T) {
	root := t.TempDir()
	result := mockresults.Result{File: "01.html", State: "down", Width: "390", Part: "pill", Verdict: "fail",
		Binding: "web:abc", MockHash: "def", Note: "pill border-radius"}
	ticket := "---\nid: \"02\"\nstatus: done\ntype: implement\n---\n# T\n\n## Mock results\n\n" + result.Line() + "\n"
	testutil.WriteFile(t, root, "e/ticket.md", "---\nkind: loop\nstatus: open\ncreated_at: 2026-01-02T03:04:05Z\n---\n# E\n")
	testutil.WriteFile(t, root, "e/issues/02-t.md", ticket)
	// The store has every earlier step behind it.
	older := slices.DeleteFunc(Default.Names(), func(n string) bool { return n == "mock-review" })
	applied := filepath.Join(t.TempDir(), AppliedFile)
	testutil.WriteFile(t, filepath.Dir(applied), AppliedFile, strings.Join(older, "\n")+"\n")
	env := Env{Dirs: config.DirsFrom([]string{"HOME=" + t.TempDir()}), Root: root, LookupRoot: root, AppliedPath: applied, SkipApplied: true}

	if _, _, err := Default.Run(env); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(readLines(t, applied), "mock-review") {
		t.Fatalf("mock-review did not run: %v", readLines(t, applied))
	}

	path := filepath.Join(root, "e", "issues", "02-t.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != ticket {
		t.Errorf("ticket changed:\n%s", raw)
	}
	parsed, err := schema.ParseTicket(path)
	if err != nil || parsed.Status != schema.StatusDone || parsed.BehaviourChanged != "" {
		t.Errorf("ticket = %+v, %v; want done with behaviour_changed unset", parsed, err)
	}
	if got, ok := mockresults.ParseLine(result.Line()); !ok || got != result {
		t.Errorf("mock result = %+v, %v; want %+v", got, ok, result)
	}
	data, err := mockreview.Load(filepath.Join(root, "e"))
	if err != nil || !reflect.DeepEqual(data, mockreview.Data{}) {
		t.Errorf("review data = %+v, %v; want empty", data, err)
	}
}
