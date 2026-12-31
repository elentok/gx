package envflows

import (
	"fmt"
	"maps"
	"testing"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
)

func TestCleanupListScenario_VerdictOfEverySeededBranchAndWorktree(t *testing.T) {
	t.Parallel()
	r := fixturetest.Start(t, "cleanup-list")
	var list ops.CleanupList
	r.Web(t).Get(t, "/v1/cleanup", &list)
	for _, p := range list.Projects { // The report waits for its project's scan; the list does not.
		r.Web(t).Get(t, "/v1/cleanup?project="+p.Project, &ops.CleanupReport{})
	}
	r.Web(t).Get(t, "/v1/cleanup", &list)
	for _, p := range list.Projects {
		if p.Error != "" {
			t.Errorf("%s: %s", p.Project, p.Error)
		}
	}
	// A chat's ID is random, so its name stands in. Work with no row here, such as recent-work, is not listed.
	got := map[string]string{}
	quietChat := ""
	for _, row := range list.Rows {
		id := row.ID
		if row.Kind == ops.CleanupKindChat {
			id = row.Project + ":chat:" + row.Name
		}
		if row.Name == "quiet-chat" {
			quietChat = row.Parts[0].Name
		}
		got[id] = row.Verdict + ": " + row.Reason
	}
	want := map[string]string{
		"demo:chat:quiet-chat":         "safe: Exited",
		"notes:chat:notes-chat":        "safe: Exited",
		"demo:chat:dirty-chat":         "your-call: Linked worktree has uncommitted changes",
		"demo:epic:landed-epic":        "safe: Finished, work is on main",
		"demo:branch:local-only":       "unclear: 1 commit only on this Mac",
		"demo:branch:prototype/sketch": "your-call: Prototype, only on this Mac",
		"demo:worktree:idle-wt":        "safe: Clean",
		"demo:worktree:dirty-wt":       "unclear: Uncommitted changes in 1 file",
		"demo:worktree:gone-wt":        "safe: Folder is gone",
		"second:branch:merged-fix":     "safe: Merged into main",
		"second:branch:local-only":     "unclear: 1 commit only on this Mac",
		"second:epic:shipped-epic":     "unclear: Finished, not merged, no pull request",
		"kept:epic:polished-epic":      "safe: Finished, work is on main",
		"kept:epic:tuned-epic":         "safe: Finished, work is on main",
		"retro:chat:starred-chat":      "your-call: Starred",
		"retro:epic:tidy-epic":         "your-call: the Retro retro:one-offs/01 of tidy-epic is not finished; wait for it or cancel it",
	}
	for i := 1; i <= 9; i++ {
		want[fmt.Sprintf("demo:branch:merged-%02d", i)] = "safe: Merged into main"
	}
	for i := 2; i <= 9; i++ {
		want[fmt.Sprintf("demo:epic:landed-epic-%02d", i)] = "safe: Finished, work is on main"
		want[fmt.Sprintf("demo:branch:prototype/sketch-%02d", i)] = "your-call: Prototype, only on this Mac"
	}
	if !maps.Equal(got, want) {
		t.Fatalf("rows = %v, want %v", got, want)
	}
	r.Web(t).Post(t, "/v1/workspaces/star", wire.WorkspaceRequest{Targets: []string{quietChat}})
	r.Web(t).Get(t, "/v1/cleanup", &list)
	for _, row := range list.Rows {
		if row.Name == "quiet-chat" && (row.Verdict != ops.CleanupVerdictYourCall || row.Reason != "Starred") {
			t.Errorf("starred chat = %s: %s", row.Verdict, row.Reason)
		}
	}
}
