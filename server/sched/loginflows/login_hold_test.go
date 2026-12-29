package loginflows_test

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/claudefake"
)

// apiSaveRefused is a login error with no HTTP status.
const apiSaveRefused = `{"type":"assistant","uuid":"s1","isApiErrorMessage":true,"error":"invalid_request","apiError":"oauth_refresh_store_refused","timestamp":"2026-01-01T10:00:00Z"}`

const heldAddress = "proj:" + servertest.SchedEpic + "/01"

// heldTicket is a queue agent that commits and ends its turn with line. Every
// "continue" it receives reports on continued, then finishes the ticket.
func heldTicket(t *testing.T, fake *claudefake.Fake, line string, opts ...func(*server.Config)) (f *servertest.SchedFixture, continued chan claudeauth.Snapshot) {
	t.Helper()
	continued = make(chan claudeauth.Snapshot, 8)
	f = servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}},
		func(f *servertest.SchedFixture, p *servertest.Turn, _ string) {
			if p.Text != "continue" {
				servertest.CommitWork(t, p, "01")
				rigs.EndTurnWith(t, f.H, p, line)
				return
			}
			continued <- f.H.Server.ClaudeLogin().Snapshot()
			p.Transcript("done")
			rigs.ReportFinished(t, f, "01")
		}, append([]func(*server.Config){rigs.WatchLogin(fake)}, opts...)...)
	rigs.WaitLoginKnown(t, f.H)
	rigs.HangTests(fake)
	return f, continued
}

// loginEvents is the run log's Login hold events and stall nudges, in order.
func loginEvents(t *testing.T, h *servertest.Harness, epic string) (types []string) {
	t.Helper()
	log, _, err := runlog.ReadEvents(filepath.Join(h.TicketStore, "proj"), epic)
	if err != nil {
		t.Fatalf("run log: %v", err)
	}
	for _, e := range log {
		switch events.Type(e.Type) {
		case events.LoginHeld, events.Resumed, events.PromptNudged:
			types = append(types, e.Type)
		}
	}
	return types
}

// assertHeld checks the ticket at ticketPath waits in a Login hold for the error
// named name, unpaused and with no stall nudge.
func assertHeld(t *testing.T, h *servertest.Harness, address, ticketPath, name string) {
	t.Helper()
	run, ok := h.Server.Registry().Tracked(address)
	if !ok || run.LoginHold == nil || run.LoginHold.Error != name {
		t.Fatalf("registry run %s = %v, hold %+v; want a hold for %s", address, ok, run.LoginHold, name)
	}
	if body := servertest.ReadFile(t, ticketPath); !strings.Contains(body, "status: claimed") {
		t.Fatalf("held ticket is not claimed:\n%s", body)
	}
	epic, _, _ := strings.Cut(strings.TrimPrefix(address, "proj:"), "/")
	if got, want := loginEvents(t, h, epic), []string{string(events.LoginHeld)}; !slices.Equal(got, want) {
		t.Fatalf("run log = %v, want %v", got, want)
	}
}

func assertUnmerged(t *testing.T, f *servertest.SchedFixture) {
	t.Helper()
	if files := f.Git(t, "ls-tree", "--name-only", servertest.SchedEpic); strings.Contains(files, "01.txt") {
		t.Fatalf("held work is on the feature branch:\n%s", files)
	}
	if branches := f.Git(t, "branch", "--list", "ralph-loop/*"); strings.TrimSpace(branches) == "" {
		t.Fatal("the held ticket's branch is gone")
	}
}

// failThenKeepHeld ends the held test request with failing, waits for want, then
// runs one more test that gets no clear answer.
func failThenKeepHeld(ctx context.Context, t *testing.T, h *servertest.Harness, fake *claudefake.Fake, failing string, want claudelogin.State) {
	t.Helper()
	// The report that starts the hang follows the login-held event's cause, so
	// wait for the request before changing what it returns.
	servertest.WaitState(t, rigs.DetectWait, "the first test request", func() (bool, string) {
		return rigs.TestRequests(fake) == 1, ""
	})
	fake.Update(func(s *claudefake.State) { s.API = failing })
	servertest.WaitState(t, rigs.DetectWait, string(want), func() (bool, string) {
		s := h.Server.ClaudeLogin().Status().State
		return s == want, string(s)
	})
	fake.Update(func(s *claudefake.State) { s.API = claudefake.APIUnreach })
	if out, err := h.Server.ClaudeLogin().CheckAgain(ctx); err != nil || out != claudelogin.OutcomeUnknown {
		t.Fatalf("unclear test = %q, %v", out, err)
	}
}

func succeedTest(ctx context.Context, t *testing.T, h *servertest.Harness, fake *claudefake.Fake) {
	t.Helper()
	fake.Update(func(s *claudefake.State) { s.API = claudefake.APIOK })
	// A check can join one begun while the fake was still logged out, so ask until it passes.
	servertest.WaitState(t, rigs.DetectWait, "a successful login test", func() (bool, string) {
		out, err := h.Server.ClaudeLogin().CheckAgain(ctx)
		return err == nil && out == claudelogin.OutcomeOK, fmt.Sprintf("successful test = %q, %v", out, err)
	})
}

// assertContinuedOnce checks the one "continue" came after the login's release.
func assertContinuedOnce(t *testing.T, continued chan claudeauth.Snapshot) {
	t.Helper()
	if n := len(continued); n != 1 {
		t.Fatalf("continue prompts = %d, want 1", n)
	}
	if s := <-continued; s.Releases == 0 || s.Blocking {
		t.Fatalf("continue sent before the login worked: %+v", s)
	}
}

// Large: held work could be merged before the login works, or "continue" sent early or twice; only the real
// scheduler has a merge to run after the turn.
func TestClaudeLoginHoldKeepsAQueueAgentUntilTheLoginWorks(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, line, errName, failing string
		state                        claudelogin.State
		goos                         string
	}{
		{"blocking", apiSaveRefused, "invalid_request", claudefake.APISaveRefuse, claudelogin.StateLoggedOut, "darwin"},
		{"unclear", rigs.APIError401, "authentication_error", claudefake.APIRefresh401, claudelogin.StateUnclear, "linux"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fake := claudefake.New(t)
			f, continued := heldTicket(t, fake, tc.line, func(c *server.Config) { c.ClaudeLogin.GOOS = tc.goos })
			ctx, cancel := context.WithTimeout(context.Background(), rigs.DetectWait)
			defer cancel()
			evs := f.QueueEpic(ctx, t, "01")
			rigs.WaitHolds(t, f, events.LoginHeld, 1)

			failThenKeepHeld(ctx, t, f.H, fake, tc.failing, tc.state)

			assertHeld(t, f.H, heldAddress, f.TicketFile(t, "01"), tc.errName)
			assertUnmerged(t, f)
			if n := len(continued); n != 0 {
				t.Fatalf("continue prompts during the hold = %d", n)
			}

			succeedTest(ctx, t, f.H, fake)

			servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "")
			f.AssertMerged(t, "01")
			assertContinuedOnce(t, continued)
			want := []string{string(events.LoginHeld), string(events.Resumed)}
			if got := loginEvents(t, f.H, servertest.SchedEpic); !slices.Equal(got, want) {
				t.Fatalf("run log = %v, want %v", got, want)
			}
		})
	}
}

// Large: a report sent during a hold could leave the finished work unmerged until the login works; only the
// real scheduler merges from a hold that just ended.
func TestClaudeLoginHoldEndsWhenTheHeldAgentReportsFinished(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	f, continued := heldTicket(t, fake, rigs.APIError401)
	ctx, cancel := context.WithTimeout(context.Background(), rigs.DetectWait)
	defer cancel()
	evs := f.QueueEpic(ctx, t, "01")
	rigs.WaitHolds(t, f, events.LoginHeld, 1)

	rigs.ReportFinished(t, f, "01")

	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "")
	f.AssertMerged(t, "01")
	if n := len(continued); n != 0 {
		t.Fatalf("continue prompts = %d, want none", n)
	}
	want := []string{string(events.LoginHeld), string(events.Resumed)}
	if got := loginEvents(t, f.H, servertest.SchedEpic); !slices.Equal(got, want) {
		t.Fatalf("run log = %v, want %v", got, want)
	}
}

// Large: a held one-off could be settled as failed, or never finish after "continue"; only a real server runs
// its commitless launch in the one-offs root.
func TestClaudeLoginHoldKeepsAOneOff(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	h, repo := rigs.StartOneOffHarness(t, rigs.WatchLogin(fake))
	glob := filepath.Join(h.TicketStore, "proj", "one-offs", "issues", "01-*.md")
	oneOffTicket := func() string {
		matches, err := filepath.Glob(glob)
		if err != nil || len(matches) != 1 {
			t.Errorf("one-off tickets = %v, %v; want one", matches, err)
			return ""
		}
		return matches[0]
	}
	continued := make(chan claudeauth.Snapshot, 8)
	h.OnTurn(func(p *servertest.Turn) {
		if p.Text != "continue" {
			rigs.EndTurnWith(t, h, p, rigs.APIError401)
			return
		}
		continued <- h.Server.ClaudeLogin().Snapshot()
		p.Transcript("done")
		servertest.ReportIteration(t, oneOffTicket(), "finished\ncommitless: true")
	})
	rigs.WaitLoginKnown(t, h)
	rigs.HangTests(fake)
	ctx, cancel := context.WithTimeout(context.Background(), rigs.DetectWait)
	defer cancel()
	res, err := h.Client.Queue.OneOff(ctx, wire.OneOffRequest{Prompt: "fix it", Cwd: repo})
	if err != nil || res.Refused {
		t.Fatalf("one-off: %+v, %v", res, err)
	}
	if _, err := h.Client.Queue.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	servertest.WaitState(t, rigs.DetectWait, "a Login hold", func() (bool, string) {
		run, _ := h.Server.Registry().Tracked("proj:one-offs/01")
		return run.LoginHold != nil, ""
	})

	failThenKeepHeld(ctx, t, h, fake, claudefake.APILoggedOut, claudelogin.StateLoggedOut)

	assertHeld(t, h, "proj:one-offs/01", oneOffTicket(), "authentication_error")

	succeedTest(ctx, t, h, fake)

	rigs.WaitFileHas(t, glob, "status: done")
	assertContinuedOnce(t, continued)
}

// Large: a login error after a finished report could hold done work instead of merging it; only the real
// scheduler goes from that turn to the merge.
func TestClaudeLoginHoldNotStartedAfterAFinishedReport(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}},
		rigs.CommitAndEndWith(t, rigs.APIError401), rigs.WatchLogin(fake))
	rigs.WaitLoginKnown(t, f.H)
	rigs.HangTests(fake)
	ctx, cancel := context.WithTimeout(context.Background(), rigs.DetectWait)
	defer cancel()
	evs := f.QueueEpic(ctx, t, "01")

	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "")

	f.AssertMerged(t, "01")
	if got := loginEvents(t, f.H, servertest.SchedEpic); len(got) != 0 {
		t.Fatalf("run log = %v, want no Login hold", got)
	}
}

// Large: a locked keychain could hold or pause an agent that still works; only a real run sees the login turn
// blocked between its start and its finish.
func TestClaudeLoginLockedKeychainHoldsNoHealthyAgent(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}},
		func(f *servertest.SchedFixture, p *servertest.Turn, id string) {
			fake.Update(func(s *claudefake.State) { s.KeychainExit = 36 })
			if s := f.H.Server.ClaudeLogin().Check(context.Background()); s.State != claudelogin.StateLocked {
				t.Errorf("login = %s, want a locked keychain", s.State)
			}
			servertest.CommitWork(t, p, id)
			rigs.ReportFinished(t, f, id)
			p.Transcript("done")
		}, rigs.WatchLogin(fake))
	rigs.WaitLoginKnown(t, f.H)

	f.RunEpic(t, wire.EventRootCompleted)

	f.AssertMerged(t, "01")
	if got := loginEvents(t, f.H, servertest.SchedEpic); len(got) != 0 {
		t.Fatalf("run log = %v, want no Login hold", got)
	}
}

// Large: a server stop could pause or merge held work as the hold breaks off; only the real stop path settles
// the run that way.
func TestClaudeLoginHoldPausesAndMergesNothingOnAServerStop(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	f, continued := heldTicket(t, fake, rigs.APIError401)
	ctx, cancel := context.WithTimeout(context.Background(), rigs.DetectWait)
	defer cancel()
	f.QueueEpic(ctx, t, "01")
	rigs.WaitHolds(t, f, events.LoginHeld, 1)

	if err := f.H.Stop(); err != nil {
		t.Fatal(err)
	}
	if !f.H.Server.WaitSettled(10 * time.Second) {
		t.Fatal("the held run did not end with the server")
	}

	assertHeld(t, f.H, heldAddress, f.TicketFile(t, "01"), "authentication_error")
	assertUnmerged(t, f)
	if n := len(continued); n != 0 {
		t.Fatalf("continue prompts = %d, want none", n)
	}
}
