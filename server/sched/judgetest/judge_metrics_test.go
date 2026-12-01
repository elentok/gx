package judgetest_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/tickets/schema"
)

// writeJudgeRollout writes the rollout of session into the judge's own home,
// with total tokens used.
func writeJudgeRollout(t *testing.T, start agentrunner.StartOptions, session string, total int) {
	t.Helper()
	dir := filepath.Join(harness.LookupEnv(start.Env, "CODEX_HOME"), "sessions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Format(time.RFC3339Nano)
	rollout := fmt.Sprintf(`{"type":"session_meta","timestamp":%q,"payload":{"id":%q,"cwd":%q,"source":"cli","timestamp":%q}}
{"type":"event_msg","timestamp":%q,"payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":10},"total_token_usage":{"total_tokens":%d}}}}
`, now, session, start.Cwd, now, now, total)
	if err := os.WriteFile(filepath.Join(dir, "rollout-"+session+".jsonl"), []byte(rollout), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A Codex judge runs in a home of its own, so its totals are only found there.
func TestJudgeMetrics_CodexTotalsComeFromTheJudgeHome(t *testing.T) {
	t.Parallel()
	for name, restart := range map[string]bool{"first server": false, "after a restart": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			login, setup := withCodexLogin(t, true)
			// The plain fake cannot reattach, so a restart would not reclaim the run.
			reattachable := func(f *runnerfake.Runner, c *server.Config) {
				live := servertest.NewHeadlessFake(nativerunner.VerdictLive)
				live.Runner = f
				servertest.WithRunner(live)(c)
			}
			h, fake, store := queueJudge(t, "codex", "unknown", setup, reattachable)
			awaitJudgeRun(t, h, fake, 1)
			session := h.Server.Runs()[0].Session.SessionID
			writeJudgeRollout(t, fake.StartOptions(judgeLabel)[0], session, 4321)
			path := filepath.Join(store, "proj", "epic-a", "issues", "01-judge.md")
			body := readJudgeTicket(t, store)
			reported := strings.Replace(body, stillClaimed, stillClaimed+"\niteration_status: finished\ncommitless: true", 1)
			if err := os.WriteFile(path, []byte(reported), 0o644); err != nil {
				t.Fatal(err)
			}
			if restart {
				// The new server settles a reported run at once. Finishing the agent
				// too would wake the old server's wait, which a real restart kills.
				h.Restart(t)
			} else {
				fake.Finish(judgeLabel)
			}
			var ticket schema.Ticket
			// No runs alone is not enough: a new server has none before it reclaims.
			servertest.WaitFor(t, 10*time.Second, "the run to settle", func() bool {
				var err error
				ticket, err = schema.ParseTicket(path)
				return err == nil && ticket.Status == schema.StatusDone && len(h.Server.Runs()) == 0
			})
			// gx prices no Codex session: had_codex marks the cost as partial.
			if ticket.TotalTokens == nil || *ticket.TotalTokens != 4321 || !ticket.HadCodex {
				t.Errorf("totals = %v, had_codex = %v; want 4321 from the judge home\n%s", ticket.TotalTokens, ticket.HadCodex, readJudgeTicket(t, store))
			}
			entries, err := os.ReadDir(login)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 1 || entries[0].Name() != "auth.json" {
				t.Errorf("the person's home holds %v, want only auth.json", entries)
			}
		})
	}
}
