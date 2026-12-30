package sched

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/elentok/gx/check/checklock"
	"github.com/elentok/gx/claudeauth"
	agentkind "github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/disk"
	harnesschoice "github.com/elentok/gx/server/harness"
	"github.com/elentok/gx/server/judgepace"
	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/merge"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/sched/answered"
	"github.com/elentok/gx/server/settings"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/claudelogin"
	"github.com/elentok/gx/tickets"
)

// ExplainerDeps are the parts the explanation reads. Scheduler is the claim
// pass itself: it reads the same numbers, so a rule changed there explains the
// wait here.
type ExplainerDeps struct {
	Scheduler *Scheduler
	StateDir  string
	Settings  *settings.Holder
	Registry  *runs.Registry
	Guards    *runs.Guards
	Projects  *projects.Registry
	Harness   *harnesschoice.Harness
	Limits    *limits.Limits
	Rec       *merge.Reconciler
	Disks     *disk.Disk
	Queue     *queue.Queue
	Events    *broker.Broker
	Pace      *judgepace.Pace
	// ClaudeLogin is the Claude login state; nil holds nothing.
	ClaudeLogin interface{ Snapshot() claudeauth.Snapshot }
}

// Explainer says why a stored ticket is or is not claimable: the scheduler's
// own verdict, then the server's queue, slot and hold state. It also builds
// the pending rows, the claim holds and the check-lock label.
type Explainer struct {
	ExplainerDeps
	verdicts verdictLog
	answers  answered.Cache
}

// NewExplainer builds an Explainer over d.
func NewExplainer(d ExplainerDeps) *Explainer { return &Explainer{ExplainerDeps: d} }

// verdictLog remembers the verdict word last seen per queued ticket, to tell
// when one changed.
type verdictLog struct {
	mu   sync.Mutex
	seen map[string]string
	// pace is the Judge pace's answer last seen per harness; none means not held.
	pace map[agentkind.AgentKind]judgepace.Answer
}

// Handle serves GET /v1/tickets/explain.
func (x *Explainer) Handle(w http.ResponseWriter, r *http.Request) {
	addr, err := tickets.ParseAddress(r.URL.Query().Get("address"), tickets.AddressContext{})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	ex, err := x.explainTicket(addr)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(ex)
}

// explainTicket gives the stored ticket's verdict: the scheduler's own, then
// the server's queue and slot state for a ticket nothing else holds back.
func (x *Explainer) explainTicket(addr tickets.Address) (wire.Explanation, error) {
	epics, err := x.Projects.Epics(addr.Project)
	if err != nil {
		return wire.Explanation{}, err
	}
	return x.explainIn(epics, addr)
}

// explainIn is explainTicket's lookup inside one project's epics.
func (x *Explainer) explainIn(epics []tickets.Epic, addr tickets.Address) (wire.Explanation, error) {
	for _, e := range epics {
		if e.Name != addr.Epic {
			continue
		}
		for _, t := range e.Tickets {
			if t.DisplayNumber() == addr.ID {
				return x.verdictOf(e, t, addr), nil
			}
		}
	}
	return wire.Explanation{}, &tickets.AddressError{Code: tickets.CodeUnknownTicket, Msg: "no ticket " + addr.String()}
}

// Hold is why a ticket is held from claiming: the explain verdict and
// reason that name the wait.
type Hold struct {
	Verdict string
	Reason  string
}

// ClaimHold asks whether a ticket of agent in project is held from claiming.
// The claim pass and the schedule verdict both ask it, so a rule added here
// holds the ticket and explains the wait. The order picks whose reason wins:
// the login hold (no reset lifts it), then the spend hold, then a rate-limit hold, then the usage
// gate, then the Judge pace. A handoff restart (an answered ticket) skips the
// usage gate only, and a judge with SkipJudgePace skips the Judge pace only.
func (x *Explainer) ClaimHold(project string, t tickets.Ticket, rh harnesschoice.ResolvedHarness) (Hold, bool) {
	return x.ClaimHoldIn(nil, project, t, rh)
}

// ClaimHoldIn is ClaimHold with the PATH scans of one claim pass shared
// through memo.
func (x *Explainer) ClaimHoldIn(memo *harnesschoice.PathMemo, project string, t tickets.Ticket, rh harnesschoice.ResolvedHarness) (Hold, bool) {
	agent := rh.Harness
	if reason := x.Harness.QueueMissingReasonIn(memo, project, rh); reason != "" {
		return Hold{Verdict: wire.VerdictHarnessMissing, Reason: reason}, true
	}
	if agent == agentkind.AgentClaude && x.ClaudeLogin != nil {
		if login := x.ClaudeLogin.Snapshot(); login.Blocking {
			verdict := wire.VerdictClaudeLoggedOut
			if login.State == claudeauth.StateLocked {
				verdict = wire.VerdictClaudeKeychainLocked
			}
			return Hold{Verdict: verdict}, true
		}
	}
	// Asked at most once, and only when a hold that needs it is reached.
	var known, noSession bool
	unanswered := func() bool {
		if !known {
			noSession, known = x.answers.Session(t) == "", true
		}
		return noSession
	}
	if unanswered() {
		if v, held := x.Limits.SpendHold(agent, time.Now()); held {
			return Hold{Verdict: v}, true
		}
	}
	if limited, held := x.Registry.RateLimitHeld(string(agent)); held {
		return Hold{Verdict: RateLimitVerdict(limited.RateLimitReset)}, true
	}
	if unanswered() {
		if v, held := x.Limits.UsageGate(agent, time.Now()); held {
			return Hold{Verdict: v}, true
		}
	}
	if a := paceHold(t, func() judgepace.Answer { return x.Pace.Ask(agent) }); a.Held {
		verdict := wire.VerdictJudgePacePrefix + a.Why
		if !a.Next.IsZero() {
			verdict += ", next start " + a.Next.UTC().Format(time.RFC3339)
		}
		return Hold{Verdict: verdict}, true
	}
	return Hold{}, false
}

// LoginHold is why the ticket at address waits for the Claude login, or "" when
// it does not. It follows the login as it stands now, not the error the run
// stored.
func (x *Explainer) LoginHold(address string) claudelogin.LoginHold {
	if x.ClaudeLogin == nil || !x.waitsForLogin(address) {
		return ""
	}
	switch x.ClaudeLogin.Snapshot().State {
	case claudeauth.StateLoggedOut:
		return claudelogin.LoginHoldLoggedOut
	case claudeauth.StateLocked:
		return claudelogin.LoginHoldKeychainLocked
	}
	return claudelogin.LoginHoldError
}

// waitsForLogin lets a live run's own state win over a recovery's mark: a
// person may have retried the ticket while the login blocks.
func (x *Explainer) waitsForLogin(address string) bool {
	if t, ok := x.Registry.Tracked(address); ok {
		return t.LoginWaiting()
	}
	return x.Guards != nil && x.Guards.LoginWaits.Has(address)
}

// LoginLine is the verdict line of LoginHold.
func (x *Explainer) LoginLine(address string) (string, bool) {
	switch x.LoginHold(address) {
	case claudelogin.LoginHoldLoggedOut:
		return wire.VerdictClaudeLoggedOut, true
	case claudelogin.LoginHoldKeychainLocked:
		return wire.VerdictClaudeKeychainLocked, true
	case claudelogin.LoginHoldError:
		return wire.VerdictClaudeLoginError, true
	}
	return "", false
}

// paceHold is the Judge pace's own hold on t; ask answers for t's harness.
func paceHold(t tickets.Ticket, ask func() judgepace.Answer) judgepace.Answer {
	if !isJudge(t) || t.SkipJudgePace {
		return judgepace.Answer{}
	}
	return ask()
}

// JudgePacer asks for the pace's own hold, whatever else holds the judge. Each
// harness is asked once, so one read's judges of a harness cannot differ. The
// pacer owns one Labeler, so each run log is read once per pacer: a pacer is
// one pass, used from one goroutine, never kept or shared between reads.
func (x *Explainer) JudgePacer() judgepace.Asker {
	asked := map[agentkind.AgentKind]judgepace.Answer{}
	labeler := x.Harness.Labeler()
	return func(addr tickets.Address, t tickets.Ticket) judgepace.Answer {
		return paceHold(t, func() judgepace.Answer {
			kind := labeler.ResolveTicket(addr, t).Harness
			a, ok := asked[kind]
			if !ok {
				a = x.Pace.Ask(kind)
				asked[kind] = a
			}
			return a
		})
	}
}

// CheckWaitingLabel is the status label of a claimed ticket whose `gx check
// --full` waits for the check lock, or "". It is a label only: no pause kind,
// no status change.
//
// Mechanism: the waiting file the check writes names the worktree it checks
// (checklock.Waiting.Root); the ticket's tracked run knows its worktree (Cwd), so
// the two meet on that path. checklock.ReadWaiting drops a waiter whose process is
// gone, so a killed waiter never leaves a label, and a run with no tracked
// ticket matches nothing.
func (x *Explainer) CheckWaitingLabel(address string) string {
	t, ok := x.Registry.Tracked(address)
	if !ok || t.Cwd == "" {
		return ""
	}
	cwd := projects.CanonicalDir(t.Cwd)
	for _, w := range checklock.ReadWaiting(x.StateDir) {
		if w.Root == "" || projects.CanonicalDir(w.Root) != cwd {
			continue
		}
		if w.HeldBy == "" {
			return "waiting for the check lock"
		}
		return "waiting for the check lock, held by " + w.HeldBy
	}
	return ""
}
