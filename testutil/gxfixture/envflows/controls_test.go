package envflows

import (
	"os/exec"
	"strings"
	"testing"
)

// One fixture per harness: two merge-conflict agents at once would share a label.
// Large: the merge-conflict agent could start without the env or in the wrong worktree, which needs the live server and a real agent launch.
func TestEnvVars_MergeConflictAgentStartsAndTicketEndsDone(t *testing.T) {
	t.Parallel()
	for _, harness := range []string{"claude", "codex"} {
		t.Run(harness, func(t *testing.T) {
			t.Parallel()
			r := start(t)
			epic := "clash-" + harness
			r.Gx(t, "server", "queue", "add", "web-app:"+epic, "--agent", harness)
			r.WaitStatus(t, "web-app:"+epic+"/01", "done")
			var inFeature int
			for _, l := range r.waitLaunches(t, 2) {
				branch, err := exec.Command("git", "-C", l.Cwd, "symbolic-ref", "--short", "HEAD").Output()
				if err == nil && strings.TrimSpace(string(branch)) == epic {
					inFeature++
				}
			}
			if inFeature != 1 {
				t.Errorf("%d launches in the %s feature worktree, want 1 (the merge-conflict agent)", inFeature, epic)
			}
		})
	}
}
