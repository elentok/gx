package envflows

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
)

// waitLaunches polls the env log until it holds n launches, and returns them.
func (r *running) waitLaunches(t *testing.T, n int) []agentfake.EnvLaunch {
	t.Helper()
	path := filepath.Join(r.Root(), "env-launches.jsonl")
	var got []agentfake.EnvLaunch
	testutil.WaitFor(t, 15*time.Second, fmt.Sprintf("%d launches in the env log", n), func() bool {
		if _, err := os.Stat(path); err != nil {
			return false
		}
		var err error
		if got, err = agentfake.ReadEnvLaunches(path); err != nil {
			t.Fatal(err)
		}
		return len(got) >= n
	})
	return got
}

// Large: the judge launch could lose the env, harness, cwd or argv, which needs the live server and a real launch.
func TestEnvVars_FollowUpJudgeLeavesARecord(t *testing.T) {
	t.Parallel()
	for _, harness := range []string{"claude", "codex"} {
		t.Run(harness, func(t *testing.T) {
			t.Parallel()
			r := start(t)
			if harness == "codex" {
				r.Gx(t, "server", "settings-set", "--project", "web-app", "--set", "agents.default-harness=codex")
			}
			body := "---\ncategory: bug\n---\n\n## Source\n\nthe fixture\n\n## Problem\n\nExport misbehaves.\n\njudge: close fixed\n\n## Suggested fix\n\nGuard it.\n\n## Evidence\n\nSeen in the fixture.\n"
			r.Gx(t, "tickets", "follow-up", "add", "web-app:follow-ups", "--body", body)
			got := r.waitLaunches(t, 1)
			if got[0].Harness != harness || got[0].Cwd == "" || len(got[0].Args) == 0 {
				t.Errorf("launch = %+v, want a %s Judge with a cwd and argv", got[0], harness)
			}
		})
	}
}

// Large: queue and chat launches could lose the env, which needs the live server and real launches.
func TestEnvVars_QueueTicketAndChatEachLeaveARecord(t *testing.T) {
	t.Parallel()
	for _, harness := range []string{"claude", "codex"} {
		t.Run(harness, func(t *testing.T) {
			t.Parallel()
			r := start(t)
			r.Gx(t, "server", "queue", "add", "web-app:build-"+harness, "--agent", harness)
			r.waitLaunches(t, 1)
			r.Gx(t, "agents", "create", "--project", "web-app", "--harness", harness, "--prompt", "hello")
			got := r.waitLaunches(t, 2)
			if len(got) != 2 {
				t.Fatalf("env log holds %d launches, want 2 (one queue ticket, one chat)", len(got))
			}
			for _, l := range got {
				if l.Harness != harness || l.Cwd == "" || len(l.Args) == 0 || l.Env["HOME"] == "" {
					t.Errorf("launch = %+v, want harness %s with a cwd, argv and env", l, harness)
				}
			}
		})
	}
}
