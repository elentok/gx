package launchtest_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/tickets/ticketlog"
)

// claimOpen puts ticket 01 in the queue as a ticket that has run before
// (session sess-old) and was paused, then waits for its next claim to launch.
// answered says whether the pause ended with a person's answer or a plain resume.
// rollout says whether Codex holds a rollout for sess-old in the claim's worktree.
func claimOpen(t *testing.T, runner string, agent string, answered, rollout bool, fake *runnerfake.Runner) []runlog.Event {
	t.Helper()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	codexHome := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.SetProjectRepo(t, store, "proj", repo)
	path := filepath.Join(store, "proj", "epic-a", "issues", "01-first.md")
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	withSession := strings.Replace(string(body), "type: implement\n", "type: implement\nsession_ids: [\"sess-old\"]\n", 1)
	if err := os.WriteFile(path, []byte(withSession), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ticketlog.AppendLog(path, ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion, By: "agent", Summary: "which one?", Handoff: "half done"}); err != nil {
		t.Fatal(err)
	}
	end := ticketlog.LogEvent{Type: ticketlog.EventPauseClosed, Question: 1, Reason: "resume"}
	if answered {
		end = ticketlog.LogEvent{Type: ticketlog.EventPauseAnswer, Question: 1, Source: "web", Choice: "a"}
	}
	if _, err := ticketlog.AppendLog(path, end); err != nil {
		t.Fatal(err)
	}

	h := servertest.StartWithStore(t, store, servertest.WithRunner(rigs.NewNamedFake(fake, runner)), servertest.WithEnv("CODEX_HOME="+codexHome))
	if rollout {
		_, _, wt := worktree.IterationIdentity("epic-a", "01", h.Server.WorktreeDir("proj"))
		meta := `{"type":"session_meta","payload":{"id":"sess-old","cwd":` + strconv.Quote(wt) + `}}` + "\n"
		dir := filepath.Join(codexHome, "sessions", "2026", "10", "30")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "rollout-2026-10-30T00-00-00-sess-old.jsonl"), []byte(meta), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	snap, err := h.Client.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	evs, err := h.Client.Events(ctx, snap.Seq)
	if err != nil {
		t.Fatal(err)
	}
	if res, err := h.Client.Queue.Add(ctx, "proj:epic-a/01", agent); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	for ev := range evs {
		if ev.Type == wire.EventIterationStarted {
			break
		}
	}
	t.Cleanup(func() { fake.Finish(rigs.ResumeLabel) })
	logged, _, err := runlog.ReadEvents(filepath.Join(store, "proj"), "epic-a")
	if err != nil {
		t.Fatal(err)
	}
	return slices.DeleteFunc(logged, func(ev runlog.Event) bool { return ev.Type != string(events.IterationStarted) })
}

func TestClaim_ResumesOrColdStarts(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		runner    string
		agent     string
		answered  bool
		rollout   bool
		resumeErr error
		wantIDs   []string
		wantPath  string
	}{
		{"answered pty resumes", "pty", "claude", true, false, nil, []string{"sess-old"}, "resumed"},
		{"failed resume falls back cold", "pty", "claude", true, false, errors.New("no conversation found"), []string{"sess-old", ""}, "cold-start"},
		{"plain resume cold-starts", "pty", "claude", false, false, nil, []string{""}, "cold-start"},
		{"answered headless resumes", "headless", "claude", true, false, nil, []string{"sess-old"}, "resumed"},
		{"headless failed resume falls back cold", "headless", "claude", true, false, errors.New("no conversation found"), []string{"sess-old", ""}, "cold-start"},
		{"headless plain resume cold-starts", "headless", "claude", false, false, nil, []string{""}, "cold-start"},
		{"codex on headless cold-starts", "headless", "codex", true, true, nil, []string{""}, "cold-start"},
		{"codex resumes", "pty", "codex", true, true, nil, []string{"sess-old"}, "resumed"},
		{"codex without rollout cold-starts", "pty", "codex", true, false, nil, []string{""}, "cold-start"},
		{"codex plain resume cold-starts", "pty", "codex", false, true, nil, []string{""}, "cold-start"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fake := runnerfake.NewRunner()
			fake.ResumeErr = c.resumeErr
			logged := claimOpen(t, c.runner, c.agent, c.answered, c.rollout, fake)
			if got := fake.ResumeIDs(rigs.ResumeLabel); !slices.Equal(got, c.wantIDs) {
				t.Errorf("start attempts carried resume ids %q, want %q", got, c.wantIDs)
			}
			if len(logged) != 1 || logged[0].Path != c.wantPath {
				t.Errorf("iteration-started events = %+v, want one with path %q", logged, c.wantPath)
			}
			// A cold start carries no conversation: the skill command names the ticket,
			// and the agent reads the Handoff from it.
			if c.wantPath == "cold-start" {
				if got := fake.Prompts(rigs.ResumeLabel); len(got) == 0 || !strings.Contains(got[0], "proj:epic-a/01") {
					t.Errorf("cold-start prompts = %q, want the first to name the ticket", got)
				}
			}
		})
	}
}
