package tokenpolltests

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/migrations"
	"github.com/elentok/gx/spendcollect"
	"github.com/elentok/gx/transcript"
)

// collectSpy counts the Codex evidence builds and records every Claude
// collection's Unchanged flag.
type collectSpy struct {
	mu        sync.Mutex
	evidence  int
	unchanged []bool
	full      []bool
}

func (c *collectSpy) install(f *tokenFixture) {
	l := f.h.Server.Limits()
	l.SetCodexEvidence(func(d config.Dirs, roots []string) (map[string]string, spendcollect.ProjectEvidence) {
		c.mu.Lock()
		c.evidence++
		c.mu.Unlock()
		return migrations.CodexSpendEvidence(d, roots)
	})
	l.SetClaudeCollect(func(cc migrations.ClaudeCollect) (migrations.ClaudeCollectResult, error) {
		c.mu.Lock()
		c.unchanged = append(c.unchanged, cc.Unchanged)
		c.full = append(c.full, cc.Full)
		c.mu.Unlock()
		return migrations.CollectClaude(cc)
	})
}

func (c *collectSpy) counts() (evidence, claude int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.evidence, len(c.unchanged)
}

func TestTokenPoll_IdleTickSkipsTheCollections(t *testing.T) {
	t.Parallel()
	f := newTokenFixture(t, "epic-a")
	var spy collectSpy
	spy.install(f)
	path := filepath.Join(f.h.Env("HOME"), ".codex", "sessions", "2026", "10", "06", "rollout-x.jsonl")
	writeRollout(t, path, rollout("x", "", 100))
	poll := f.h.Server.Limits()

	poll.PollTokensAt(pollDay1)
	if ev, _ := spy.counts(); ev != 1 {
		t.Fatalf("first tick built the evidence %d times, want 1 (the recovery scan)", ev)
	}
	if !spy.full[0] || spy.unchanged[0] {
		t.Fatalf("first claude tick full=%v unchanged=%v, want a full scan", spy.full[0], spy.unchanged[0])
	}
	for range 3 {
		poll.PollTokensAt(pollDay1)
	}
	if ev, n := spy.counts(); ev != 1 || n != 4 {
		t.Fatalf("after 3 idle ticks: evidence builds = %d (want 1), claude ticks = %d (want 4)", ev, n)
	}
	for i, u := range spy.unchanged[1:] {
		if !u {
			t.Errorf("idle claude tick %d was not marked unchanged", i+1)
		}
	}
}

func TestTokenPoll_ChangedRolloutIsCollectedAgain(t *testing.T) {
	t.Parallel()
	f := newTokenFixture(t, "epic-a")
	var spy collectSpy
	spy.install(f)
	path := filepath.Join(f.h.Env("HOME"), ".codex", "sessions", "2026", "10", "06", "rollout-x.jsonl")
	writeRollout(t, path, rollout("x", "", 100))
	poll := f.h.Server.Limits()
	poll.PollTokensAt(pollDay1)
	poll.PollTokensAt(pollDay1)

	writeRollout(t, path, rollout("x", "", 100, 50, 40))
	poll.PollTokensAt(pollDay1)
	if ev, _ := spy.counts(); ev != 1 {
		t.Fatalf("evidence builds = %d, want 1 after the rollout grew", ev)
	}
	if n, _ := spendStore(t, f.h.StateDir).Count(); n != 3 {
		t.Fatalf("records = %d, want 3", n)
	}
}

// editTicket rewrites one ticket file of epic-a.
func editTicket(t *testing.T, f *tokenFixture, edit func(string) string) {
	t.Helper()
	for _, p := range storeFiles(t, f.store) {
		if strings.HasSuffix(p, ".md") && strings.Contains(p, "epic-a") && filepath.Base(filepath.Dir(p)) == "issues" {
			body, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(edit(string(body))), 0o644); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatal("no ticket file in the store")
}

// addSessionID changes an input of the attribution.
func addSessionID(t *testing.T, f *tokenFixture) {
	t.Helper()
	editTicket(t, f, func(s string) string { return strings.Replace(s, "---\n", "---\nsession_ids: [late]\n", 1) })
}

func TestTokenPoll_OnlyAChangedAttributionInputRebuildsTheEvidence(t *testing.T) {
	t.Parallel()
	f := newTokenFixture(t, "epic-a")
	var spy collectSpy
	spy.install(f)
	poll := f.h.Server.Limits()
	poll.PollTokensAt(pollDay1)

	editTicket(t, f, func(s string) string { return s + "\n\nnote\n" })
	poll.PollTokensAt(pollDay1)
	if ev, _ := spy.counts(); ev != 1 {
		t.Fatalf("evidence builds = %d, want 1 after a ticket body note", ev)
	}
	addSessionID(t, f)
	poll.PollTokensAt(pollDay1)
	if ev, _ := spy.counts(); ev != 2 {
		t.Fatalf("evidence builds = %d, want 2 after the ticket gained a session id", ev)
	}
}

func TestTokenPoll_GrownRolloutKeepsTheCachedEvidenceAndSkipsTheRewrites(t *testing.T) {
	t.Parallel()
	f := newTokenFixture(t, "epic-a")
	l := f.h.Server.Limits()
	var mu sync.Mutex
	builds := 0
	l.SetCodexEvidence(func(d config.Dirs, roots []string) (map[string]string, spendcollect.ProjectEvidence) {
		mu.Lock()
		builds++
		mu.Unlock()
		return map[string]string{"x": "grp-a", "y": "grp-b"}, spendcollect.ProjectEvidence{Roots: map[string]string{"x": "proj-a", "y": "proj-b"}}
	})
	px := filepath.Join(f.h.Env("HOME"), ".codex", "sessions", "2026", "10", "06", "rollout-x.jsonl")
	py := filepath.Join(f.h.Env("HOME"), ".codex", "sessions", "2026", "10", "06", "rollout-y.jsonl")
	writeRollout(t, px, rollout("x", "", 100))
	l.PollTokensAt(pollDay1)

	// A stored record's project is changed behind the poll's back; a rewrite would restore it.
	st := spendStore(t, f.h.StateDir)
	if _, err := st.RewriteProject("x", "edited"); err != nil {
		t.Fatal(err)
	}
	writeRollout(t, py, rollout("y", "", 70))
	l.PollTokensAt(pollDay1)

	mu.Lock()
	n := builds
	mu.Unlock()
	if n != 1 {
		t.Fatalf("evidence builds = %d, want 1", n)
	}
	if g, p, ok, err := st.RootGroup("y"); err != nil || !ok || g != "grp-b" || p != "proj-b" {
		t.Fatalf("new rollout group %q project %q ok %v err %v, want grp-b and proj-b", g, p, ok, err)
	}
	if _, p, ok, err := st.RootGroup("x"); err != nil || !ok || p != "edited" {
		t.Fatalf("stored record project %q ok %v err %v, want it left alone", p, ok, err)
	}
}

func TestTokenPoll_FailedRewriteRetriesTheEvidenceNextTick(t *testing.T) {
	t.Parallel()
	f := newTokenFixture(t, "epic-a")
	var spy collectSpy
	spy.install(f)
	path := filepath.Join(f.h.Env("HOME"), ".codex", "sessions", "2026", "10", "06", "rollout-x.jsonl")
	writeRollout(t, path, rollout("x", "", 100))
	poll := f.h.Server.Limits()
	poll.PollTokensAt(pollDay1)

	// The evidence input changes while the project list cannot be read.
	addSessionID(t, f)
	if err := os.Chmod(f.store, 0); err != nil {
		t.Fatal(err)
	}
	poll.PollTokensAt(pollDay1)
	if err := os.Chmod(f.store, 0o755); err != nil {
		t.Fatal(err)
	}
	if ev, _ := spy.counts(); ev != 1 {
		t.Fatalf("evidence builds = %d after the failed tick, want 1", ev)
	}
	poll.PollTokensAt(pollDay1)
	if ev, _ := spy.counts(); ev != 2 {
		t.Fatalf("evidence builds = %d after the retry, want 2", ev)
	}
}

func TestTokenPoll_ChangedTicketFileIsCollectedAgain(t *testing.T) {
	t.Parallel()
	f := newTokenFixture(t, "epic-a")
	var spy collectSpy
	spy.install(f)
	path := filepath.Join(f.h.Env("HOME"), ".codex", "sessions", "2026", "10", "06", "rollout-x.jsonl")
	writeRollout(t, path, rollout("x", "", 100))
	poll := f.h.Server.Limits()
	poll.PollTokensAt(pollDay1)
	poll.PollTokensAt(pollDay1)

	// An attribution input changes; the rollout does not.
	addSessionID(t, f)
	poll.PollTokensAt(pollDay1)
	if ev, _ := spy.counts(); ev != 2 {
		t.Fatalf("evidence builds = %d, want 2 after a ticket file changed", ev)
	}
}

func TestTokenPoll_LateStepEvidenceStepsStoredCodexRecords(t *testing.T) {
	t.Parallel()
	f := newTokenFixture(t, "epic-a")
	var steps sync.Map // root -> step key, the evidence a ticket gives
	l := f.h.Server.Limits()
	l.SetCodexEvidence(func(d config.Dirs, roots []string) (map[string]string, spendcollect.ProjectEvidence) {
		g, p := migrations.CodexSpendEvidence(d, roots)
		p.Steps = map[string]string{}
		steps.Range(func(k, v any) bool { p.Steps[k.(string)] = v.(string); return true })
		return g, p
	})
	path := filepath.Join(f.h.Env("HOME"), ".codex", "sessions", "2026", "10", "06", "rollout-x.jsonl")
	writeRollout(t, path, rollout("x", "", 100))
	l.PollTokensAt(pollDay1)
	recs, err := spendStore(t, f.h.StateDir).RootRecords("x")
	if err != nil || len(recs) != 1 || recs[0].Step != "" {
		t.Fatalf("first tick records = %+v, err %v, want one with no step", recs, err)
	}

	steps.Store("x", "implementation")
	addSessionID(t, f)
	l.PollTokensAt(pollDay1)
	recs, err = spendStore(t, f.h.StateDir).RootRecords("x")
	if err != nil || len(recs) != 1 || recs[0].Step != "implementation" {
		t.Fatalf("after the evidence changed records = %+v, err %v, want step implementation", recs, err)
	}
}

func TestTokenPoll_ChangedTranscriptIsReadAgain(t *testing.T) {
	t.Parallel()
	f := newTokenFixture(t, "epic-a")
	var spy collectSpy
	spy.install(f)
	poll := f.h.Server.Limits()
	poll.PollTokensAt(pollDay1)
	poll.PollTokensAt(pollDay1)

	root := transcript.PathIn(f.h.Env("HOME"), "/work/r1", "r1")
	turn := fmt.Sprintf(`{"type":"assistant","timestamp":%q,"requestId":"req_a","message":{"id":"msg_a","model":"claude-sonnet-4-5","usage":{"input_tokens":1000,"output_tokens":10}}}`+"\n",
		pollDay1.UTC().Format(time.RFC3339))
	if err := os.MkdirAll(filepath.Dir(root), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root, []byte(turn), 0o644); err != nil {
		t.Fatal(err)
	}
	poll.PollTokensAt(pollDay1)
	if last := spy.unchanged[len(spy.unchanged)-1]; last {
		t.Fatal("a new transcript was marked unchanged")
	}
	if n, _ := spendStore(t, f.h.StateDir).Count(); n != 1 {
		t.Fatalf("records = %d, want 1", n)
	}
}
