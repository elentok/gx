package spendlimit_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server"
	harnesschoice "github.com/elentok/gx/server/harness"
	"github.com/elentok/gx/server/limits/spendlimit"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/sched"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketlog"
)

const (
	prefix       = wire.VerdictUsagePrefixClaude
	reached      = "Spend limit: $250.00 / $250 spent (100%)"
	reachedReset = "Spend limit: $250.00 / $250 spent this month (100%) · resets Jan 1, 2099 at 12am (UTC)"
	over         = "Spend limit: $260.00 / $250 spent (104%)"
	room         = "Spend limit: $100.00 / $250 spent (40%)"
)

var reset2099 = time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)

func TestHoldOn(t *testing.T) {
	tests := []struct {
		name  string
		limit *spendlimit.Limit
		now   time.Time
		want  string // "" means the hold is off
	}{
		{"reached, no reset", lim(250, 250, time.Time{}), t0, prefix + "100% of the spend limit"},
		{"reached with a reset", lim(250, 250, reset1), t0, prefix + "100% of the spend limit, resets 2027-02-01T00:00:00Z"},
		{"used above the limit prints 100", lim(260, 250, reset1), t0, prefix + "100% of the spend limit, resets 2027-02-01T00:00:00Z"},
		{"below the limit", lim(100, 250, reset1), t0, ""},
		{"past the reset", lim(250, 250, reset1), reset1, ""},
		{"removed limit", nil, t0, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := spendlimit.OpenStore(t.TempDir())
			apply(t, s, tc.limit)
			b, on := s.HoldOn(tc.now)
			if got := tc.want != ""; on != got {
				t.Fatalf("hold on = %v, want %v", on, got)
			}
			if on {
				if v := spendlimit.HoldVerdict(prefix, b); v != tc.want {
					t.Errorf("verdict = %q, want %q", v, tc.want)
				}
			}
		})
	}
	t.Run("nothing stored", func(t *testing.T) {
		if _, on := spendlimit.OpenStore(t.TempDir()).HoldOn(t0); on {
			t.Error("hold on with no reading")
		}
	})
}

// gateRig is a gateway with a Claude ticket, a Codex ticket and a PTY fake.
type gateRig struct {
	*gateway
	pty rigs.NamedFake
	ctx context.Context
}

func startGateRig(t *testing.T, extra ...func(*server.Config)) *gateRig {
	t.Helper()
	store := t.TempDir()
	for _, epic := range []string{"epic-a", "epic-b"} {
		servertest.WriteTicket(t, store, "proj", epic, "01", epic, "")
	}
	servertest.SetProjectRepo(t, store, "proj", testutil.TempRepo(t))
	pty := rigs.NewNamedFake(runnerfake.NewRunner(), "pty")
	g := startGatewayAt(t, store, append([]func(*server.Config){servertest.WithRunnerFor(pty, func(string, string) agentrunner.Runner { return pty })}, extra...)...)
	t.Cleanup(func() {
		for _, label := range []string{"epic-a-iter-01", "epic-b-iter-01"} {
			pty.Finish(label)
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return &gateRig{gateway: g, pty: pty, ctx: ctx}
}

func (r *gateRig) queue(t *testing.T, address, harness string) {
	t.Helper()
	if res, err := r.Client.Queue.Add(r.ctx, address, harness); err != nil || res.Refused {
		t.Fatalf("add %s: %+v, %v", address, res, err)
	}
}

func (r *gateRig) waitVerdict(t *testing.T, want string) {
	t.Helper()
	servertest.WaitState(t, 10*time.Second, "the claude ticket explains "+want, func() (bool, string) {
		ex, err := r.Client.Reads.Explain(r.ctx, "proj:epic-a/01")
		return err == nil && ex.Verdict == want, "verdict: " + ex.Verdict
	})
}

func (r *gateRig) claimed() bool { return len(r.pty.Prompts("epic-a-iter-01")) > 0 }

func TestSpendHold_HoldsClaudeClaimsOnly(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, text, want string }{
		{"no reset", reached, prefix + "100% of the spend limit"},
		{"with a reset", reachedReset, prefix + "100% of the spend limit, resets " + reset2099.Format(time.RFC3339)},
		{"over the limit", over, prefix + "100% of the spend limit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := startGateRig(t)
			r.say(t, noReport, tc.text)
			r.refresh(t)
			r.queue(t, "proj:epic-a/01", "claude")
			r.queue(t, "proj:epic-b/01", "codex")
			servertest.WaitFor(t, 10*time.Second, "the codex ticket claims", func() bool { return len(r.pty.Prompts("epic-b-iter-01")) > 0 })
			r.waitVerdict(t, tc.want)
			if r.claimed() {
				t.Error("the claude ticket got a prompt while held")
			}
		})
	}
}

func TestSpendHold_EndsOnRoomAndFailedReadingKeepsIt(t *testing.T) {
	t.Parallel()
	r := startGateRig(t)
	r.say(t, noReport, reached)
	r.refresh(t)
	r.queue(t, "proj:epic-a/01", "claude")
	r.waitVerdict(t, prefix+"100% of the spend limit")

	r.say(t, noReport, "no spend line in this text")
	r.refresh(t)
	r.waitVerdict(t, prefix+"100% of the spend limit")
	if r.claimed() {
		t.Fatal("a failed reading ended the hold")
	}

	r.say(t, noReport, room)
	r.refresh(t)
	servertest.WaitFor(t, 10*time.Second, "the claude ticket claims", r.claimed)
}

func TestSpendHold_NothingHeldBeforeAReading(t *testing.T) {
	t.Parallel()
	r := startGateRig(t)
	r.queue(t, "proj:epic-a/01", "claude")
	servertest.WaitFor(t, 10*time.Second, "the claude ticket claims", r.claimed)
}

func TestSpendHold_ComesBeforeRateLimited(t *testing.T) {
	t.Parallel()
	g := startGateway(t)
	g.say(t, noReport, reached)
	g.refresh(t)
	x := sched.NewExplainer(sched.ExplainerDeps{Harness: g.Server.Harness(), Limits: g.Server.Limits(), Registry: g.Server.Registry()})
	rh := harnesschoice.ResolvedHarness{Harness: agent.AgentClaude}

	reset := time.Now().Add(2 * time.Hour)
	g.Server.Registry().Put(runs.TrackedRun{Run: runs.Run{Address: "proj:e/01", Agent: string(agent.AgentClaude)}})
	g.Server.Registry().MarkRateLimit("proj:e/01", true, reset)
	hold, held := x.ClaimHold("proj", tickets.Ticket{}, rh)
	if want := prefix + "100% of the spend limit"; !held || hold.Verdict != want {
		t.Fatalf("hold = %+v, %v; want %q", hold, held, want)
	}

	answered := answeredTicket(t)
	if hold, held := x.ClaimHold("proj", answered, rh); !held || hold.Verdict != sched.RateLimitVerdict(reset) {
		t.Errorf("answered ticket hold = %+v, %v; want the rate-limit verdict", hold, held)
	}

	g.say(t, noReport, room)
	g.refresh(t)
	if hold, held := x.ClaimHold("proj", tickets.Ticket{}, rh); !held || hold.Verdict != sched.RateLimitVerdict(reset) {
		t.Errorf("hold after room = %+v, %v; want the rate-limit verdict", hold, held)
	}
}

func TestSpendHold_RefusesAGxRelaunchNotAPersons(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicketWith(t, store, "proj", "epic-a", "01", "first", servertest.TicketOpts{Type: "implement"})
	servertest.WriteTicketWith(t, store, "proj", "epic-a", "02", "probe", servertest.TicketOpts{Type: "investigate", Parent: "01"})
	servertest.SetProjectRepo(t, store, "proj", testutil.TempRepo(t))
	g := startGatewayAt(t, store, servertest.WithDefaultHarness("claude"))
	servertest.RegisterTurn(g.Harness)
	g.say(t, noReport, reached)
	g.refresh(t)
	if err := g.Server.PauseAs("proj:epic-a/01", events.IterationError, "boom"); err != nil {
		t.Fatal(err)
	}
	res := servertest.RetryAs(t, g.Harness, servertest.InvestigateAddr)
	if !res.Refused || res.Reason != wire.ReasonUsageLimit || res.Message != prefix+"100% of the spend limit" {
		t.Errorf("gx relaunch = %+v, want the spend refusal", res)
	}
	person, err := g.Client.Tickets.Relaunch(context.Background(), "proj:epic-a/01", false)
	if err != nil || person.Refused {
		t.Errorf("person relaunch = %+v, %v; want it let through", person, err)
	}
}

// answeredTicket is a ticket whose last question has an answer.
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
	return tickets.Ticket{Path: path}
}
