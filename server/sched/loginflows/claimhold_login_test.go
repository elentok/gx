package loginflows_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server"
	harnesschoice "github.com/elentok/gx/server/harness"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/sched"
	"github.com/elentok/gx/server/sched/answered"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/claudefake"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketlog"
)

type fixedLogin claudeauth.State

func (f fixedLogin) Snapshot() claudeauth.Snapshot {
	s := claudeauth.State(f)
	return claudeauth.Snapshot{State: s, Blocking: s.Blocking()}
}

// answeredTicket is a ticket whose latest question has an answer.
func answeredTicket(t *testing.T) tickets.Ticket {
	t.Helper()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "e", "01", "first", "")
	path := filepath.Join(store, "proj", "e", "issues", "01-first.md")
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	withSession := strings.Replace(string(body), "type: implement\n", "type: implement\nsession_ids: [\"sess-old\"]\n", 1)
	if err := os.WriteFile(path, []byte(withSession), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, ev := range []ticketlog.LogEvent{
		{Type: ticketlog.EventPauseQuestion, By: "agent", Summary: "which one?", Handoff: "half done"},
		{Type: ticketlog.EventPauseAnswer, Question: 1, Source: "web", Choice: "a"},
	} {
		if _, err := ticketlog.AppendLog(path, ev); err != nil {
			t.Fatal(err)
		}
	}
	ticket := tickets.Ticket{Path: path}
	if answered.Session(ticket) == "" {
		t.Fatal("the ticket does not read as answered")
	}
	return ticket
}

// fillUsage puts Claude over its 5-hour usage gate.
func fillUsage(t *testing.T, h *servertest.Harness) {
	t.Helper()
	now := time.Now()
	dir := filepath.Join(nativerunner.AgentsRoot(h.StateDir, "proj"), "a")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(nativerunner.UsageRecord{
		SeenAt:   now,
		FiveHour: &nativerunner.UsageWindow{UsedPercentage: 99, ResetsAt: now.Add(time.Hour).Unix()},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, nativerunner.UsageFile), data, 0o644); err != nil {
		t.Fatal(err)
	}
	h.Server.Limits().ScanUsage()
}

func TestClaudeLoginClaimHold(t *testing.T) {
	t.Parallel()
	loggedOut := wire.VerdictClaudeLoggedOut
	tests := map[string]struct {
		state                                   claudeauth.State
		agent                                   agent.AgentKind
		answered, noClaude, rateLimited, usedUp bool
		want                                    string // prefix; "" is not held
	}{
		"logged out":                  {state: claudeauth.StateLoggedOut, want: loggedOut},
		"keychain locked":             {state: claudeauth.StateLocked, want: wire.VerdictClaudeKeychainLocked},
		"unclear":                     {state: claudeauth.StateUnclear},
		"logged in":                   {state: claudeauth.StateLoggedIn},
		"codex":                       {state: claudeauth.StateLoggedOut, agent: agent.AgentCodex},
		"answered":                    {state: claudeauth.StateLoggedOut, answered: true, want: loggedOut},
		"harness missing outranks it": {state: claudeauth.StateLoggedOut, noClaude: true, want: wire.VerdictHarnessMissing},
		"outranks the rate limit":     {state: claudeauth.StateLoggedOut, rateLimited: true, want: loggedOut},
		"outranks the usage limit":    {state: claudeauth.StateLoggedOut, usedUp: true, want: loggedOut},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := t.TempDir()
			if err := os.MkdirAll(filepath.Join(store, "proj"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(store, "proj", "project.json"), []byte("{}"), 0o644); err != nil {
				t.Fatal(err)
			}
			lookPath := func(file string) (string, error) {
				if tt.noClaude && file == "claude" {
					return "", os.ErrNotExist
				}
				return "/fake/bin/" + file, nil
			}
			h := servertest.StartWithStore(t, store, func(c *server.Config) { c.LookPath = lookPath })
			x := sched.NewExplainer(sched.ExplainerDeps{
				Harness: h.Server.Harness(), Limits: h.Server.Limits(), Registry: h.Server.Registry(),
				ClaudeLogin: fixedLogin(tt.state),
			})
			if tt.rateLimited {
				h.Server.Registry().Put(runs.TrackedRun{Run: runs.Run{Address: "proj:e/02", Agent: string(agent.AgentClaude)}})
				h.Server.Registry().MarkRateLimit("proj:e/02", true, time.Now().Add(time.Hour))
			}
			if tt.usedUp {
				fillUsage(t, h)
			}
			var ticket tickets.Ticket
			if tt.answered {
				ticket = answeredTicket(t)
			}
			kind := tt.agent
			if kind == "" {
				kind = agent.AgentClaude
			}

			hold, held := x.ClaimHold("proj", ticket, harnesschoice.ResolvedHarness{Harness: kind})

			if held != (tt.want != "") || hold.Verdict != tt.want {
				t.Fatalf("hold = %+v, %v; want verdict %q", hold, held, tt.want)
			}
			if tt.want != wire.VerdictHarnessMissing && hold.Reason != "" {
				t.Errorf("reason = %q, want none", hold.Reason)
			}
		})
	}
}

// blockedLogins are the two ways to block a fake's Claude login.
var blockedLogins = map[string]struct {
	state   claudeauth.State
	verdict string
	block   func(*claudefake.State)
}{
	"logged out": {claudeauth.StateLoggedOut, wire.VerdictClaudeLoggedOut, func(s *claudefake.State) {
		s.LoggedIn, s.API = false, claudefake.APILoggedOut
	}},
	"keychain locked": {claudeauth.StateLocked, wire.VerdictClaudeKeychainLocked, func(s *claudefake.State) {
		s.KeychainExit = 36
	}},
}

type loginRig struct {
	h     *servertest.Harness
	fake  *claudefake.Fake
	pty   rigs.NamedFake
	store string
	repo  string
	ctx   context.Context
}

// startLoginRig starts a server with a Claude ticket (epic-a/01) and a Codex
// one (epic-b/01), neither queued, and waits for the login to reach state.
func startLoginRig(t *testing.T, state claudeauth.State, block func(*claudefake.State), opts ...func(*server.Config)) loginRig {
	t.Helper()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.WriteTicket(t, store, "proj", "epic-b", "01", "second", "")
	servertest.SetProjectRepo(t, store, "proj", repo)
	fake := claudefake.New(t)
	pty := rigs.NewNamedFake(runnerfake.NewRunner(), "pty")
	h := servertest.StartWithStore(t, store, append([]func(*server.Config){
		servertest.WithClaudeLogin(fake),
		servertest.WithRunnerFor(pty, func(string, string) agentrunner.Runner { return pty }),
		func(c *server.Config) { c.MaxAgents = 4 },
	}, opts...)...)
	t.Cleanup(func() { pty.Finish("epic-a-iter-01"); pty.Finish("epic-b-iter-01") })
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	waitLogin(t, h, claudeauth.StateLoggedIn)
	fake.Update(block)
	waitLogin(t, h, state)
	return loginRig{h: h, fake: fake, pty: pty, store: store, repo: repo, ctx: ctx}
}

func waitLogin(t *testing.T, h *servertest.Harness, want claudeauth.State) {
	t.Helper()
	servertest.WaitState(t, 10*time.Second, "login state "+string(want), func() (bool, string) {
		s := h.Server.ClaudeLogin().Status()
		return s.Known && s.State == want, string(s.State)
	})
}

func (r loginRig) queue(t *testing.T, address, harness string) {
	t.Helper()
	if res, err := r.h.Client.Queue.Add(r.ctx, address, harness); err != nil || res.Refused {
		t.Fatalf("add %s: %+v, %v", address, res, err)
	}
}

func (r loginRig) waitVerdict(t *testing.T, address, verdict string) {
	t.Helper()
	servertest.WaitState(t, 10*time.Second, address+" explains "+verdict, func() (bool, string) {
		ex, err := r.h.Client.Reads.Explain(r.ctx, address)
		return err == nil && ex.Verdict == verdict && ex.Reason == "", ex.Verdict + " " + ex.Reason
	})
}

func (r loginRig) assertNoClaim(t *testing.T, label string) {
	t.Helper()
	// negative wait: a claim would show within a few ticks
	if servertest.Poll(300*time.Millisecond, func() bool { return len(r.pty.Prompts(label)) > 0 }) {
		t.Fatalf("%s started during a blocked login: %q", label, r.pty.Prompts(label))
	}
}

func (r loginRig) waitClaim(t *testing.T, label string) {
	t.Helper()
	servertest.WaitFor(t, 10*time.Second, label+" starts", func() bool { return len(r.pty.Prompts(label)) > 0 })
}

// A blocked login holds Claude tickets and one-offs, lets Codex claim, and
// releases them by itself once the login works.
// Large: a login that works again could leave held tickets waiting for the next poll; only the real claim loop
// shows that the login's own kick claims them.
func TestClaudeLoginHoldsClaudeClaimsUntilItWorks(t *testing.T) {
	t.Parallel()
	for name, tt := range blockedLogins {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// No tick in reach, so only the login's own kick can claim again.
			r := startLoginRig(t, tt.state, tt.block, func(c *server.Config) { c.PollInterval = time.Hour })

			r.queue(t, "proj:epic-a/01", "claude")
			r.queue(t, "proj:epic-b/01", "codex")
			oneOff, err := r.h.Client.Queue.OneOff(r.ctx, wire.OneOffRequest{Prompt: "say hello", Cwd: r.repo})
			if err != nil || oneOff.Refused {
				t.Fatalf("one-off: %+v, %v", oneOff, err)
			}

			r.waitClaim(t, "epic-b-iter-01")
			r.waitVerdict(t, "proj:epic-a/01", tt.verdict)
			r.waitVerdict(t, oneOff.Address, tt.verdict)
			r.assertNoClaim(t, "epic-a-iter-01")
			snap, err := r.h.Client.Snapshot(r.ctx)
			if err != nil {
				t.Fatal(err)
			}
			pending := map[string]string{}
			for _, row := range snap.Pending {
				pending[row.Address] = row.Verdict
			}
			for _, address := range []string{"proj:epic-a/01", oneOff.Address} {
				if pending[address] != tt.verdict {
					t.Errorf("pending %s = %q, want %q (rows %v)", address, pending[address], tt.verdict, pending)
				}
			}

			r.fake.Update(func(s *claudefake.State) {
				s.LoggedIn, s.API, s.KeychainExit = true, claudefake.APIOK, 0
			})
			r.waitClaim(t, "epic-a-iter-01")
		})
	}
}

func TestClaudeLoginHoldGivesEveryReadyTicketOfAQueuedEpicARow(t *testing.T) {
	t.Parallel()
	queued := map[string][]string{
		"whole epic":              {"proj:epic-a"},
		"next ticket also alone":  {"proj:epic-a/01", "proj:epic-a"},
		"later ticket also alone": {"proj:epic-a/02", "proj:epic-a"},
	}
	for login, tt := range blockedLogins {
		for name, addresses := range queued {
			t.Run(login+"/"+name, func(t *testing.T) {
				t.Parallel()
				r := startLoginRig(t, tt.state, tt.block)
				servertest.WriteTicket(t, r.store, "proj", "epic-a", "02", "later", "")
				servertest.WriteTicketWith(t, r.store, "proj", "epic-a", "03", "judge", servertest.TicketOpts{Type: "judge"})
				// The server reads the new files on its own time.
				for _, address := range []string{"proj:epic-a/02", "proj:epic-a/03"} {
					servertest.WaitState(t, 10*time.Second, address+" is known", func() (bool, string) {
						_, err := r.h.Client.Reads.Explain(r.ctx, address)
						return err == nil, fmt.Sprint(err)
					})
				}
				for _, address := range addresses {
					r.queue(t, address, "claude")
				}
				want := []string{"proj:epic-a/01 " + tt.verdict, "proj:epic-a/02 " + tt.verdict, "proj:epic-a/03 " + tt.verdict}

				servertest.WaitState(t, 10*time.Second, "one login row per ready ticket", func() (bool, string) {
					snap, err := r.h.Client.Snapshot(r.ctx)
					if err != nil {
						return false, err.Error()
					}
					var got []string
					for _, row := range snap.Pending {
						got = append(got, row.Address+" "+row.Verdict)
					}
					slices.Sort(got)
					return slices.Equal(got, want), fmt.Sprint(got)
				})
			})
		}
	}
}

func TestClaudeLoginHoldSurvivesARestart(t *testing.T) {
	t.Parallel()
	for name, tt := range blockedLogins {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := startLoginRig(t, tt.state, tt.block)
			r.queue(t, "proj:epic-a/01", "claude")
			r.waitVerdict(t, "proj:epic-a/01", tt.verdict)

			r.h.Restart(t)

			r.waitVerdict(t, "proj:epic-a/01", tt.verdict)
			r.assertNoClaim(t, "epic-a-iter-01")
		})
	}
}

// Large: the claim hold could swallow a person's Retry of a ticket that never started; only the real claim loop
// shows that an agent starts.
func TestClaudeLoginHoldLetsAPersonRetry(t *testing.T) {
	t.Parallel()
	tt := blockedLogins["logged out"]
	r := startLoginRig(t, tt.state, tt.block)
	r.queue(t, "proj:epic-a/01", "claude")
	r.waitVerdict(t, "proj:epic-a/01", tt.verdict)
	r.assertNoClaim(t, "epic-a-iter-01")

	if res, err := r.h.Client.Tickets.Retry(r.ctx, "proj:epic-a/01", false); err != nil || res.Refused {
		t.Fatalf("retry: %+v, %v", res, err)
	}

	r.waitClaim(t, "epic-a-iter-01")
}
