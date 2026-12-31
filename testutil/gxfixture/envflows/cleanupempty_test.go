// The cleanup-list seed checks live here: webflows is at its size limit.
package envflows

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
)

// scannedCleanup reads the cleanup list once no project is still scanning.
func scannedCleanup(t *testing.T, r *fixturetest.Running) (list ops.CleanupList, projects []string) {
	t.Helper()
	if !testutil.Poll(30*time.Second, 50*time.Millisecond, func() bool {
		list = ops.CleanupList{}
		r.Web(t).Get(t, "/v1/cleanup", &list)
		projects = nil
		done := true
		for _, p := range list.Projects {
			projects = append(projects, p.Project)
			done = done && p.State == ops.CleanupStateDone
		}
		return done && len(projects) > 0
	}) {
		t.Fatalf("projects = %+v, want every scan done", list.Projects)
	}
	return list, projects
}

func TestCleanupListScenario_IdleProjectHasNoRows(t *testing.T) {
	t.Parallel()
	list, projects := scannedCleanup(t, fixturetest.Start(t, "cleanup-list"))
	if !slices.Contains(projects, "idle") {
		t.Fatalf("projects = %v, want idle among them", projects)
	}
	for _, row := range list.Rows {
		if row.Project == "idle" {
			t.Errorf("idle has row %q", row.ID)
		}
	}
}

func TestCleanupListScenario_KeptEpicsStayOnOneDirtyWorktree(t *testing.T) {
	t.Parallel()
	list, _ := scannedCleanup(t, fixturetest.Start(t, "cleanup-list"))
	type kept struct{ dir, stays string }
	want := map[string]kept{
		"kept:epic:polished-epic": {"queue-polish-impl-03", "Uncommitted changes in 3 files"},
		"kept:epic:tuned-epic":    {"chat-scroll-impl-03", "Uncommitted changes in 1 file"},
	}
	for _, row := range list.Rows {
		wt, ok := want[row.ID]
		if !ok {
			if row.Project == "kept" {
				t.Errorf("kept has another row %q", row.ID)
			}
			continue
		}
		delete(want, row.ID)
		var stays []ops.CleanupPart
		for _, part := range row.Parts {
			if part.Stays != "" {
				stays = append(stays, part)
			}
		}
		if row.Verdict != ops.CleanupVerdictSafe || len(stays) != 1 {
			t.Errorf("%s = %s, stays %+v, want safe with one part that stays", row.ID, row.Verdict, stays)
			continue
		}
		if p := stays[0]; p.Kind != ops.CleanupKindWorktree || filepath.Base(p.Name) != wt.dir ||
			p.Stays != wt.stays || p.Ticked || p.Untickable {
			t.Errorf("%s keeps %+v, want its dirty iteration worktree, open to a tick", row.ID, p)
		}
	}
	if len(want) > 0 {
		t.Errorf("no rows for %v", want)
	}
}

func TestCleanupListScenario_RetroBlockedEpicAndStarredChat(t *testing.T) {
	t.Parallel()
	list, _ := scannedCleanup(t, fixturetest.Start(t, "cleanup-list"))
	rows := map[string]ops.CleanupRow{}
	for _, row := range list.Rows {
		if row.Project == "retro" {
			rows[row.Kind] = row
		}
	}
	epic := rows[ops.CleanupKindEpic]
	const message = "the Retro retro:one-offs/01 of tidy-epic is not finished; wait for it or cancel it"
	if epic.Verdict != ops.CleanupVerdictYourCall || !epic.Untickable ||
		epic.RetroAddress != "retro:one-offs/01" || epic.Reason != message {
		t.Errorf("epic row = %+v, want a Retro-blocked Your call row", epic)
	}
	chat := rows[ops.CleanupKindChat]
	if chat.Name != "starred-chat" || chat.Verdict != ops.CleanupVerdictYourCall || chat.Reason != "Starred" ||
		slices.ContainsFunc(chat.Parts, func(p ops.CleanupPart) bool { return p.Ticked }) {
		t.Errorf("chat row = %+v, want starred-chat starred and unticked", chat)
	}
}

func TestCleanupListScenario_EmptyShapeHasNoRows(t *testing.T) {
	t.Parallel()
	list, projects := scannedCleanup(t, fixturetest.StartWith(t, "cleanup-list", nil, "--shape", "empty"))
	if !slices.Contains(projects, "idle") || !slices.Contains(projects, "second") {
		t.Errorf("projects = %v, want the same projects as the full list", projects)
	}
	for _, row := range list.Rows {
		t.Errorf("empty shape has row %q", row.ID)
	}
}
