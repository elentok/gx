package ticketsdraft

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/cmdtest"
	ticketscmd "github.com/elentok/gx/cmd/tickets"
	"github.com/elentok/gx/cmd/ticketspublish"
	"github.com/elentok/gx/testutil"
	designslices "github.com/elentok/gx/tickets/slices"
	"github.com/elentok/gx/tickets/ticketspec"
)

// stopPublish kills a publish at its nth ticket write: a panic skips the
// rollback that a returned error would run.
func stopPublish(t *testing.T, d Deps, nth int) {
	t.Helper()
	calls := 0
	publish := ticketspublish.New(ticketspublish.Deps{
		Env:         d.Env,
		CommandTree: func() *cobra.Command { return &cobra.Command{Use: "gx"} },
		WriteFile: func(path string, data []byte, mode os.FileMode) error {
			if calls++; calls == nth {
				panic("killed")
			}
			return os.WriteFile(path, data, mode)
		},
	})
	defer func() {
		if r := recover(); r != "killed" {
			t.Fatalf("publish was not killed: %v", r)
		}
	}()
	err := cmdtest.Run(t, d.Env, []string{"tickets", "publish", "mine:demo-impl"}, ticketscmd.New(ticketscmd.Deps{Env: d.Env}, publish))
	t.Logf("publish: %v", err)
}

// forgetListed leaves epic as a run killed before the list entry leaves it.
func forgetListed(t *testing.T, drafts, epic string) {
	t.Helper()
	if err := designslices.Remove(filepath.Dir(drafts), epic); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(drafts, "manifest.yaml")
	record, err := ticketspec.ReadPublished(manifest)
	if err != nil {
		t.Fatal(err)
	}
	record.SetEpic("mine:"+epic, &ticketspec.PublishedEpic{Epic: "mine:" + epic})
	if err := ticketspec.WritePublished(manifest, record); err != nil {
		t.Fatal(err)
	}
}

// draftAndSubmit drafts the plan and hands in slugs. A redraft keeps what the
// writer filled in, so only the first run fills.
func draftAndSubmit(t *testing.T, d Deps, plan, drafts string, fill bool, slugs ...string) {
	t.Helper()
	if out, err := designDraft(t, d, plan); err != nil {
		t.Fatalf("draft: %v\n%s", err, out)
	}
	for _, slug := range slugs {
		if fill {
			fillBody(t, filepath.Join(drafts, "manifest.yaml"), slug)
		}
		if err := execute(t, []string{"tickets", "draft", "submit", "mine:demo-impl", slug}, d); err != nil {
			t.Fatalf("submit %s: %v", slug, err)
		}
	}
}

func TestTicketsDraft_AgainKeepsCreatedSlices(t *testing.T) {
	d, plan, drafts := splitSetup(t, sizedPlan(4, "")+twoSlices, splitSpec)
	slugs := []string{"t0", "t1", "t2", "t3"}
	draftAndSubmit(t, d, plan, drafts, true, slugs...)
	// The last write of the first Slice: the second is not created.
	stopPublish(t, d, 4)
	forgetListed(t, drafts, "demo-impl-1")
	cwd, _ := d.Getwd()
	testutil.MustGitExported(t, cwd, "branch", "demo-impl-2")
	err := execute(t, []string{"tickets", "publish", "mine:demo-impl"}, d)
	if err == nil || !strings.Contains(err.Error(), `branch "demo-impl-2" exists`) {
		t.Fatalf("publish err = %v, want the taken second name refused", err)
	}

	draftAndSubmit(t, d, plan, drafts, false, slugs...)
	if err = execute(t, []string{"tickets", "publish", "mine:demo-impl"}, d); err != nil {
		t.Fatalf("publish: %v", err)
	}
	project := filepath.Dir(filepath.Dir(drafts))
	for epic, want := range map[string]string{"demo-impl-1": "01-t0.md 02-t1.md", "demo-impl-3": "01-t2.md 02-t3.md"} {
		if got := strings.Join(cmdtest.IssueNames(t, project, epic), " "); got != want {
			t.Errorf("%s holds %q, want %q", epic, got, want)
		}
	}
}

func TestTicketsDraft_AgainKeepsTheOneSliceName(t *testing.T) {
	d, plan, drafts := splitSetup(t, sizedPlan(3, ""), splitSpec)
	draftAndSubmit(t, d, plan, drafts, true, "t0", "t1", "t2")
	stopPublish(t, d, 1)
	forgetListed(t, drafts, "demo-impl")

	if out, err := designDraft(t, d, plan); err != nil {
		t.Fatalf("draft again: %v\n%s", err, out)
	}
	if m := readFile(t, filepath.Join(drafts, "manifest.yaml")); !strings.Contains(m, "epic: demo-impl\n") {
		t.Errorf("manifest renamed the Slice:\n%s", m)
	}
}
