package envflows

import (
	"testing"
	"time"

	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
)

func TestCleanupListScenario_DemoListsABrokenWorktreeRecord(t *testing.T) {
	t.Parallel()
	r := fixturetest.Start(t, "cleanup-list")
	var report ops.CleanupReport
	r.Web(t).Get(t, "/v1/cleanup?project=demo", &report)
	for _, row := range report.Rows {
		if row.ID == "demo:worktree:gone-wt" {
			if row.Reason != "Folder is gone" {
				t.Errorf("broken record = %q, want its folder gone", row.Reason)
			}
			return
		}
	}
	t.Errorf("rows = %+v, want the broken worktree record", report.Rows)
}

// The mock check opens a state on a fresh fixture by the page address its mock
// stores, so that address alone has to bring the state on.
func TestCleanupListScenario_MockPagesBringOnTheirNotice(t *testing.T) {
	t.Parallel()
	for page, want := range map[string]string{
		"#/cleanup?variant=A&state=scanning": ops.CleanupStateScanning,
		"#/cleanup?variant=A&state=failed":   ops.CleanupStateFailed,
	} {
		t.Run(want, func(t *testing.T) {
			t.Parallel()
			r := fixturetest.Start(t, "cleanup-list")
			address, ok := r.Pages[page]
			if !ok {
				t.Fatalf("pages = %v, want one for %q", r.Pages, page)
			}
			if code := r.Get(t, address, true); code != 200 {
				t.Fatalf("GET %s = %d, want the built page", address, code)
			}
			var states map[string]string
			if !testutil.Poll(30*time.Second, 50*time.Millisecond, func() bool {
				var list ops.CleanupList
				r.Web(t).Get(t, "/v1/cleanup", &list)
				states = map[string]string{}
				for _, p := range list.Projects {
					states[p.Project] = p.State
				}
				return states["second"] == want && states["demo"] == ops.CleanupStateDone
			}) {
				t.Errorf("project states = %v, want second %s and demo done", states, want)
			}
		})
	}
}
