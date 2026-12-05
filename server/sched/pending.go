package sched

import (
	"path/filepath"
	"slices"
	"strings"

	agentkind "github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/schedule"
	"github.com/elentok/gx/server/judgepace"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/wire"
	wirelist "github.com/elentok/gx/server/wire/followuplist"
	"github.com/elentok/gx/tickets"
)

// loadResult is one project's epics (or the error getting them) for a pass.
type loadResult struct {
	epics []tickets.Epic
	err   error
}

// explainQueued is explainTicket with the project lookup shared across a pass.
func (x *Explainer) explainQueued(addr tickets.Address, epicsOf func(project string) ([]tickets.Epic, error)) (wire.Explanation, error) {
	epics, err := epicsOf(addr.Project)
	if err != nil {
		// An unreadable project.json also fails the load; the Queue tab still
		// says why the project stopped.
		if reason, missing := x.Rec.TrunkMissing.Get(addr.Project); missing {
			return wire.Explanation{Address: addr.String(), Verdict: wire.VerdictTrunkMissing, Reason: reason}, nil
		}
		return wire.Explanation{}, err
	}
	return x.explainIn(epics, addr)
}

// Pending explains every queue entry, in queue order.
func (x *Explainer) Pending() []wire.PendingRow {
	rows := []wire.PendingRow{}
	byProject := map[string]loadResult{}
	epicsOf := func(project string) ([]tickets.Epic, error) {
		if r, ok := byProject[project]; ok {
			return r.epics, r.err
		}
		epics, err := x.Projects.Epics(project)
		byProject[project] = loadResult{epics, err}
		return epics, err
	}
	items := x.Queue.List()
	// A ticket queued alone has its own row; its epic's entry adds none for it.
	covered := map[string]bool{}
	for _, item := range items {
		if addr, err := tickets.ParseQueuedAddress(item.Address); err == nil && addr.ID != "" {
			covered[addr.String()] = true
		}
	}
	for _, item := range items {
		if target, ok := x.queuedTarget(item, covered, epicsOf); ok {
			ex, err := x.explainQueued(target, epicsOf)
			if err != nil {
				ex = wire.Explanation{Verdict: "error", Reason: err.Error()}
			}
			rows = append(rows, wire.PendingRow{Address: target.String(), Agent: item.Agent, Verdict: ex.Verdict, Reason: ex.Reason})
		}
		rows = append(rows, x.epicLoginRows(item, covered, epicsOf)...)
	}
	// A running ticket is no queue target; a held run still gets a row so the
	// verdict plumbing shows its hold.
	for _, t := range x.Registry.RateLimitedRuns() {
		if !covered[t.Address] {
			rows = append(rows, wire.PendingRow{Address: t.Address, Agent: t.Agent, Verdict: RateLimitVerdict(t.RateLimitReset)})
		}
	}
	return append(rows, x.loginRows(covered)...)
}

// loginRows are the rows of the runs in a Login hold, and of the recoveries
// waiting for the login, that have none yet. A rate limit wins, as in verdictOf.
func (x *Explainer) loginRows(covered map[string]bool) (rows []wire.PendingRow) {
	held := x.Registry.List()
	// List is in map order.
	slices.SortFunc(held, func(a, b runs.TrackedRun) int { return strings.Compare(a.Address, b.Address) })
	for _, t := range held {
		if covered[t.Address] || t.RateLimited {
			continue
		}
		if line, waiting := x.LoginLine(t.Address); waiting {
			rows = append(rows, wire.PendingRow{Address: t.Address, Agent: t.Agent, Verdict: line})
		}
	}
	if x.Guards == nil {
		return rows
	}
	for _, address := range x.Guards.LoginWaits.List() {
		// A tracked run had its turn above.
		if _, tracked := x.Registry.Tracked(address); tracked || covered[address] {
			continue
		}
		if line, waiting := x.LoginLine(address); waiting {
			rows = append(rows, wire.PendingRow{Address: address, Agent: string(agentkind.AgentClaude), Verdict: line})
		}
	}
	return rows
}

// queuedTarget is the ticket a queue entry gets a row for: the ticket itself,
// or the next ticket of a whole-epic entry. It is false for an unparseable
// entry and for an epic entry whose next ticket is unknown or already covered;
// a chosen epic ticket is marked covered.
func (x *Explainer) queuedTarget(item wire.QueueItem, covered map[string]bool, epicsOf func(project string) ([]tickets.Epic, error)) (tickets.Address, bool) {
	addr, err := tickets.ParseQueuedAddress(item.Address)
	if err != nil {
		return tickets.Address{}, false
	}
	if addr.ID != "" {
		return addr, true
	}
	t, ok := x.NextQueuedTicket(addr, epicsOf)
	next := tickets.Address{Project: addr.Project, Epic: addr.Epic, ID: t.Identifier}
	if !ok || covered[next.String()] {
		return tickets.Address{}, false
	}
	covered[next.String()] = true
	return next, true
}

// IsClaudeLoginWait reports whether verdict holds a ticket from starting until
// the Claude login works.
func IsClaudeLoginWait(verdict string) bool {
	return verdict == wire.VerdictClaudeLoggedOut || verdict == wire.VerdictClaudeKeychainLocked
}

// epicLoginRows are the rows of a whole-epic entry's other ready tickets that
// wait for the Claude login: each of them shows why it does not start. Any
// other wait stays on the next ticket's row alone.
func (x *Explainer) epicLoginRows(item wire.QueueItem, covered map[string]bool, epicsOf func(project string) ([]tickets.Epic, error)) (rows []wire.PendingRow) {
	// Spares every pass the per-ticket explains while the login blocks nothing.
	if x.ClaudeLogin == nil || !x.ClaudeLogin.Snapshot().Blocking {
		return nil
	}
	addr, err := tickets.ParseQueuedAddress(item.Address)
	if err != nil || addr.ID != "" {
		return nil
	}
	e, ok := queuedEpic(addr, epicsOf)
	if !ok {
		return nil
	}
	for _, t := range schedule.Frontier(e) {
		target := tickets.Address{Project: addr.Project, Epic: addr.Epic, ID: t.Identifier}
		if covered[target.String()] || x.Registry.Has(target.String()) {
			continue
		}
		ex, err := x.explainQueued(target, epicsOf)
		if err != nil || !IsClaudeLoginWait(ex.Verdict) {
			continue
		}
		covered[target.String()] = true
		rows = append(rows, wire.PendingRow{Address: target.String(), Agent: item.Agent, Verdict: ex.Verdict, Reason: ex.Reason})
	}
	return rows
}

// NextQueuedTicket is the ticket a whole-epic queue entry would start next, if
// its epic is readable and has a frontier.
func (x *Explainer) NextQueuedTicket(epic tickets.Address, epicsOf func(project string) ([]tickets.Epic, error)) (tickets.Ticket, bool) {
	e, ok := queuedEpic(epic, epicsOf)
	if !ok {
		return tickets.Ticket{}, false
	}
	return x.Scheduler.NextUntracked(epic.Project, e)
}

// queuedEpic is the epic a whole-epic address names, if it is readable.
func queuedEpic(epic tickets.Address, epicsOf func(project string) ([]tickets.Epic, error)) (tickets.Epic, bool) {
	epics, err := epicsOf(epic.Project)
	if err != nil {
		return tickets.Epic{}, false
	}
	for _, e := range epics {
		if filepath.Base(e.Path) == epic.Epic {
			return e, true
		}
	}
	return tickets.Epic{}, false
}

// PublishChanges streams one event per queued ticket whose verdict word
// differs from the last pass. A ticket seen for the first time only sets the
// baseline: the snapshot (and queue-changed) already told clients about it.
func (x *Explainer) PublishChanges() {
	rows := x.Pending()
	l := &x.verdicts
	l.mu.Lock()
	defer l.mu.Unlock()
	next := make(map[string]string, len(rows))
	for _, r := range rows {
		next[r.Address] = r.Verdict
		if prev, ok := l.seen[r.Address]; ok && prev != r.Verdict {
			x.Events.Publish(wire.EventExplainVerdictChange, r.Address)
		}
	}
	l.seen = next
	x.publishPaceChange()
}

// publishPaceChange streams one event when the Judge pace's answer for a harness
// differs from the last pass. The caller holds the verdict lock.
func (x *Explainer) publishPaceChange() {
	l := &x.verdicts
	if l.pace == nil {
		l.pace = map[agentkind.AgentKind]judgepace.Answer{}
	}
	changed := false
	for _, kind := range []agentkind.AgentKind{agentkind.AgentClaude, agentkind.AgentCodex} {
		a, prev := x.Pace.Ask(kind), l.pace[kind]
		changed = changed || a.Held != prev.Held || a.Cause != prev.Cause || !a.Next.Equal(prev.Next)
		l.pace[kind] = a
	}
	if changed {
		x.Events.Publish(wirelist.EventFollowUpPaceChanged, "")
	}
}
