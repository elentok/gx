package tokenpolltests

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tokenledger"
)

// A Codex judge runs in a home of its own and outside the iteration worktree, so
// its rollout is only found there.
func TestJudgeTokenPoll_CodexTotalComesFromTheJudgeHome(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicketWith(t, store, "proj", tickets.OneOffsEpic, "01", "judge", servertest.TicketOpts{Status: "claimed"})
	servertest.SetProjectRepo(t, store, "proj", t.TempDir())
	h := servertest.StartWithStore(t, store, servertest.WithRunner(runnerfake.NewRunner()),
		func(c *server.Config) { c.TokenPollInterval = time.Hour })

	judge := tickets.Address{Project: "proj", Epic: tickets.OneOffsEpic, ID: "01"}
	person := filepath.Join(h.Env("HOME"), ".codex")
	writeFile(t, filepath.Join(person, "auth.json"), "{}")
	j := judges.New(judges.Deps{StateDir: h.StateDir})
	if err := j.Create(judge, tickets.Address{Project: "proj", Epic: "follow-ups", ID: "02"}, ""); err != nil {
		t.Fatal(err)
	}
	home, err := j.Records.PrepareCodexHome(judge, person)
	if err != nil {
		t.Fatal(err)
	}

	label := worktree.IterationLabel(judge.Epic, judge.ID)
	dir := filepath.Join(nativerunner.AgentsRoot(h.StateDir, "proj"), label)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cwd := t.TempDir()
	if err := nativerunner.WriteMeta(dir, nativerunner.Meta{Runner: "pty", Harness: harness.Codex, Label: label, Epic: judge.Epic, Cwd: cwd}); err != nil {
		t.Fatal(err)
	}
	const id = "judge-conv-1"
	writeFile(t, filepath.Join(dir, harness.CodexSessionFile), `{"session_id":"`+id+`"}`)
	rollout := filepath.Join(home, "sessions", "rollout-"+id+".jsonl")
	total := func(n int) {
		t.Helper()
		now := time.Now().Format(time.RFC3339Nano)
		writeFile(t, rollout, fmt.Sprintf(`{"type":"session_meta","timestamp":%q,"payload":{"id":%q,"cwd":%q,"source":"cli","timestamp":%q}}
{"type":"event_msg","timestamp":%q,"payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":10},"total_token_usage":{"total_tokens":%d}}}}
`, now, id, cwd, now, now, n))
	}
	wantTokens := func(n int64) {
		t.Helper()
		l, err := tokenledger.Open(h.StateDir)
		if err != nil {
			t.Fatal(err)
		}
		rows, err := l.Day(pollDay1.Format(tokenledger.DayLayout))
		if err != nil {
			t.Fatal(err)
		}
		wantRow(t, rows, tokenledger.GroupOneOff, "codex", n, 0)
	}

	// The poll reads the ticket index, so wait for it to hold the claimed judge.
	waitClaimed := func() {
		t.Helper()
		servertest.WaitFor(t, 10*time.Second, "the claimed judge in the snapshot", func() bool {
			snap, err := h.Client.Snapshot(context.Background())
			return err == nil && slices.ContainsFunc(snap.Tickets, func(tk wire.TicketInfo) bool {
				return tk.Address == judge.String() && tk.Status == "claimed"
			})
		})
	}

	total(500)
	waitClaimed()
	h.Server.Limits().PollTokensAt(pollDay1) // first seen
	total(8000)
	h.Server.Limits().PollTokensAt(pollDay1)
	wantTokens(7500)

	h.Restart(t)
	waitClaimed()
	h.Server.Limits().PollTokensAt(pollDay1) // the same total again
	wantTokens(7500)
	total(90000)
	h.Server.Limits().PollTokensAt(pollDay1)
	wantTokens(89500)

	entries, err := os.ReadDir(person)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "auth.json" {
		t.Errorf("the person's home holds %v, want only auth.json", entries)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
