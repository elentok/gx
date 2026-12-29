package queue

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/diffdir"
	"github.com/elentok/gx/server/index"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/claudelogin"
	"github.com/elentok/gx/server/wire/reqorigin"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/readyepic"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketmove"
)

const queueFileName = projects.QueueFileName

// Refusal is a queue write the server declines: a result, not an error.
func Refusal(reason, msg string) wire.QueueResult {
	return wire.QueueResult{Refused: true, Reason: reason, Message: msg}
}

// Ctx is what the server knows about a queue write that the body does not
// carry. It travels beside the wire.QueueRequest, never inside it.
type Ctx struct {
	// Actor is set only by the server's own recovery calls, never decoded from a
	// client: a pause made by recovery must not trigger recovery again.
	Actor string
	// Investigator is the claimed investigate ticket whose agent made the call,
	// from InvestigateHeader. Verbs that honour it verify the ticket.
	Investigator string
}

// ignoreCtx adapts a queue write that needs no Ctx.
func ignoreCtx(do func(wire.QueueRequest) (wire.QueueResult, error)) func(wire.QueueRequest, Ctx) (wire.QueueResult, error) {
	return func(req wire.QueueRequest, _ Ctx) (wire.QueueResult, error) { return do(req) }
}

// Host is what the queue, the Queue agent rows and the one-offs need from the
// rest of the server: the back edges to harness, sched, sessions, budget, merge
// and recovery. The root implements it; tests use a fake.
type Host interface {
	DefaultHarness(project string) agent.AgentKind
	RunnerForRun(run runs.Run) agentrunner.Runner
	Runs() []runs.Run
	CheckWaitingLabel(address string) string
	// LoginHold is why the run waits for the Claude login, or "".
	LoginHold(address string) claudelogin.LoginHold
	// ContextTokens is the cached context count of the agent's conversation,
	// zero while there is no reading.
	ContextTokens(harness, dir, conversationID, state string) int
	ListSessions() ([]wire.SessionInfo, error)
	CheckExtraUsage(now time.Time) bool
	StampEpic(root RootRef, epicPath string, keys ...string)
	EnsureDraftEpic(epicPath string) error
	// ClearHold takes the hold off root's epic, and off its Design when joined.
	ClearHold(root RootRef)
	// Requeued is told that a write gave a removed root an entry again, after the
	// queue's lock is released. It starts the work and returns at once.
	Requeued(root RootRef)
}

// QueueDeps is what a Queue needs beside its state files, handed over once the
// rest of the server exists.
type QueueDeps struct {
	Events   *broker.Broker
	Guards   *runs.Guards
	Index    *index.Index
	Projects *projects.Registry
	Registry *runs.Registry
	Host     Host
	// DiffDirs marks Queue agent rows whose directory can show a diff; nil marks none.
	DiffDirs *diffdir.Checker
}

// Queue is the server-wide queue and the pause gate in front of it. It lives in
// state-dir files, never in a ticket's markdown, so order survives a restart
// without touching the store.
type Queue struct {
	mu       sync.Mutex
	path     string
	items    []wire.QueueItem
	removed  map[string]bool // see removed.go
	owed     map[string]bool // see owed.go
	claimMu  sync.Mutex      // LockClaims
	pause    *pauseState
	stateDir string

	events   *broker.Broker
	guards   *runs.Guards
	idx      *index.Index
	projects *projects.Registry
	registry *runs.Registry
	host     Host
	diffDirs *diffdir.Checker
}

// Attach hands the queue the parts of the server that only exist after it is
// loaded.
func (q *Queue) Attach(d QueueDeps) {
	q.events, q.guards, q.idx, q.projects, q.registry, q.host = d.Events, d.Guards, d.Index, d.Projects, d.Registry, d.Host
	q.diffDirs = d.DiffDirs
}

// EpicQueueable reports whether an epic can be queued: an unqueued, unmerged
// loop epic that still has an open ticket. A removed epic also qualifies with
// no open ticket, unless it is finished with no PR: that one is offered Merge
// or Create PR instead. The epic list shares this rule.
func EpicQueueable(e tickets.Epic, queued, removed bool) bool {
	if !e.HoldsLoopWork() || queued || !e.MergedAt.IsZero() || e.QueueRefusal() != tickets.QueueRefusalNone {
		return false
	}
	if removed && (e.PRNumber != 0 || slices.ContainsFunc(e.Tickets, func(t tickets.Ticket) bool { return !ticketFinished(t) })) {
		return true
	}
	return slices.ContainsFunc(e.Tickets, func(t tickets.Ticket) bool { return t.Status == string(schema.StatusOpen) })
}

// ticketFinished reports whether t no longer needs work.
func ticketFinished(t tickets.Ticket) bool {
	return t.Status == string(schema.StatusDone) || t.Status == string(schema.StatusCancelled)
}

// OpenQueue loads the queue and its pause flag from stateDir.
func OpenQueue(stateDir string) (*Queue, error) {
	q, err := openItems(stateDir)
	if err != nil {
		return nil, err
	}
	if q.pause, err = openPause(stateDir); err != nil {
		return nil, fmt.Errorf("load queue pause: %w", err)
	}
	return q, nil
}

func openItems(stateDir string) (*Queue, error) {
	q := &Queue{path: filepath.Join(stateDir, queueFileName), items: []wire.QueueItem{}, stateDir: stateDir}
	data, err := os.ReadFile(q.path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return nil, err
	default:
		if err := json.Unmarshal(data, &q.items); err != nil {
			return nil, err
		}
	}
	if q.removed, err = loadRemoved(stateDir, q.items); err != nil {
		return nil, fmt.Errorf("load removed epics: %w", err)
	}
	if q.owed, err = owedSet(stateDir).load(); err != nil {
		return nil, fmt.Errorf("load owed relaunches: %w", err)
	}
	return q, nil
}

// save writes through a rename so a crash never leaves a torn queue file.
func (q *Queue) save() error {
	data, err := json.Marshal(q.items)
	if err != nil {
		return err
	}
	tmp := q.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, q.path)
}

// List is a copy of the queued items, in order.
func (q *Queue) List() []wire.QueueItem {
	q.mu.Lock()
	defer q.mu.Unlock()
	return append([]wire.QueueItem{}, q.items...)
}

// Write applies mutate under the lock, persists, then publishes, so events
// arrive in queue order. A refusal from mutate leaves the queue untouched.
func (q *Queue) Write(address string, mutate func(items []wire.QueueItem) ([]wire.QueueItem, *wire.QueueResult)) (wire.QueueResult, error) {
	return q.write(address, q.clearMarks, mutate)
}

type mutateFn = func(items []wire.QueueItem) ([]wire.QueueItem, *wire.QueueResult)

// writeByPerson is Write, and it also marks each epic the write leaves with no
// entry as removed.
func (q *Queue) writeByPerson(address string, mutate mutateFn) (wire.QueueResult, error) {
	return q.write(address, q.markEmptied, mutate)
}

// write is Write with the removed set after the write given by removedAfter.
func (q *Queue) write(address string, removedAfter func(cur, next []wire.QueueItem) map[string]bool, mutate mutateFn) (wire.QueueResult, error) {
	res, requeued, err := writeLocked(q, address, removedAfter, mutate)
	// After the unlock: the caller may hold other queue locks, and Requeued must not wait on them.
	for _, root := range requeued {
		q.host.Requeued(root)
	}
	return res, err
}

// writeLocked is write under the queue lock. It also returns the roots whose
// removed mark the write cleared.
func writeLocked(q *Queue, address string, removedAfter func(cur, next []wire.QueueItem) map[string]bool, mutate mutateFn) (wire.QueueResult, []RootRef, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	next, refused := mutate(append([]wire.QueueItem{}, q.items...))
	if refused != nil {
		return *refused, nil, nil
	}
	prev, prevRemoved, prevOwed := q.items, q.removed, q.owed
	q.items, q.removed, q.owed = next, removedAfter(prev, next), nextOwed(prevOwed, next)
	restore := func() { q.items, q.removed, q.owed = prev, prevRemoved, prevOwed }
	// The removed set goes first, so a crash between the files never leaves a false mark.
	if err := removedSet(q.stateDir).saveIfChanged(prevRemoved, q.removed); err != nil {
		restore()
		return wire.QueueResult{}, nil, err
	}
	if err := owedSet(q.stateDir).saveIfChanged(prevOwed, q.owed); err != nil {
		restore()
		return wire.QueueResult{}, nil, err
	}
	if err := q.save(); err != nil {
		restore()
		return wire.QueueResult{}, nil, err
	}
	q.events.Publish(wire.EventQueueChanged, address)
	q.guards.Kick()
	return wire.QueueResult{Queue: append([]wire.QueueItem{}, next...)}, clearedRoots(prevRemoved, q.removed), nil
}

// mapEpicRefusal refuses to queue a ticket of a map epic: a map's tickets are
// decisions a person resolves by hand, never scheduled work.
// A backlog's tickets are refused the same way, with ReasonBacklogEpic.
func (q *Queue) mapEpicRefusal(address string) *wire.QueueResult {
	a, err := tickets.ParseQueuedAddress(address)
	if err != nil {
		return nil
	}
	dir, err := q.projects.Dir(a.Project)
	if err != nil {
		return nil
	}
	epicPath := filepath.Join(dir, a.Epic)
	var r wire.QueueResult
	switch {
	case tickets.IsMapEpic(epicPath):
		r = Refusal(wire.ReasonMapEpic, address+" is in a map epic; its tickets are resolved by hand, not scheduled")
	case tickets.IsBacklogEpic(epicPath):
		r = Refusal(wire.ReasonBacklogEpic, address+" is in a backlog; its tickets are follow-ups, not scheduled")
	case tickets.IsInitiativeEpic(epicPath):
		r = Refusal(wire.ReasonInitiativeEpic, address+" is in an Initiative; it holds a plan and no scheduled work")
	default:
		return nil
	}
	return &r
}

func (q *Queue) hasTicket(address string) bool {
	for _, t := range q.idx.Snapshot().Tickets {
		if t.Address == address {
			return true
		}
	}
	return false
}

// Canonical normalises a request's address, or returns the refusal for it.
func Canonical(raw string) (string, *wire.QueueResult) {
	a, err := tickets.ParseAddress(raw, tickets.AddressContext{})
	if err != nil {
		r := Refusal(wire.ReasonInvalidAddress, err.Error())
		return "", &r
	}
	return a.String(), nil
}

// WithExtraUsage runs the extra-usage check for an enqueue and puts the warning
// on an accepted result. Extra usage is a Claude account matter, so the check
// runs only when an enqueued agent runs on Claude. An empty agent follows the
// project's Default harness.
func (q *Queue) WithExtraUsage(project string, agents []string, res wire.QueueResult, err error) (wire.QueueResult, error) {
	if err != nil || res.Refused {
		return res, err
	}
	for _, agentKind := range agents {
		if agentKind == "" && q.host.DefaultHarness(project) == agent.AgentClaude || agentKind == string(agent.AgentClaude) {
			res.ExtraUsage = q.host.CheckExtraUsage(time.Now())
			break
		}
	}
	return res, err
}

// Add queues req.Address (a ticket, or a whole epic).
func (q *Queue) Add(req wire.QueueRequest) (wire.QueueResult, error) {
	res, err := q.addItem(req, func(_ string, mutate mutateFn) mutateFn { return mutate })
	return q.WithExtraUsage(projectOfAddress(req.Address), []string{req.Agent}, res, err)
}

// AddUnlessRemoved is q.Add, except it refuses a ticket of a removed epic, checked
// under the queue lock so a removal landing meanwhile is not undone.
func AddUnlessRemoved(q *Queue, req wire.QueueRequest) (wire.QueueResult, error) {
	res, err := q.addItem(req, func(addr string, mutate mutateFn) mutateFn {
		return func(items []wire.QueueItem) ([]wire.QueueItem, *wire.QueueResult) {
			if q.removed[rootOfAddr(addr).String()] {
				r := Refusal(wire.ReasonEpicRemoved, addr+" is in an epic a person removed from the queue")
				return nil, &r
			}
			return mutate(items)
		}
	})
	return q.WithExtraUsage(projectOfAddress(req.Address), []string{req.Agent}, res, err)
}

// resolveAgent keeps an empty agent empty (it follows the Default harness) and
// refuses an unknown one.
func resolveAgent(name string) (agent.AgentKind, *wire.QueueResult) {
	agentKind := agent.AgentKind(name)
	if name == "" {
		return "", nil
	}
	if err := agent.ValidateAgentKind(agentKind); err != nil {
		r := Refusal(wire.ReasonInvalidAgent, err.Error())
		return "", &r
	}
	return agentKind, nil
}

// queueTarget is what a queue request names: one ticket, or a whole epic.
type queueTarget struct {
	address string // canonical form, the queue key
	project string
	epic    string // set only for an epic target
}

func (t queueTarget) isEpic() bool { return t.epic != "" }

// parseQueueTarget parses a request address once, or returns the refusal.
func parseQueueTarget(raw string) (queueTarget, *wire.QueueResult) {
	if project, epic, ok := tickets.ParseEpicAddress(raw); ok {
		return queueTarget{address: raw, project: project, epic: epic}, nil
	}
	addr, bad := Canonical(raw)
	if bad != nil {
		return queueTarget{}, bad
	}
	return queueTarget{address: addr, project: projectOfAddress(addr)}, nil
}

// refusal returns why t cannot be queued, or nil.
func (q *Queue) refusal(t queueTarget) *wire.QueueResult {
	if !t.isEpic() {
		if !q.hasTicket(t.address) {
			return q.missingTicketRefusal(t.address)
		}
		return q.mapEpicRefusal(t.address)
	}
	epics, err := q.projects.Epics(t.project)
	i := slices.IndexFunc(epics, func(e tickets.Epic) bool { return e.Name == t.epic })
	if err != nil || i < 0 {
		r := Refusal(wire.ReasonUnknownTicket, "no epic "+t.address)
		return &r
	}
	e := epics[i]
	var r wire.QueueResult
	switch {
	case e.IsMap:
		r = Refusal(wire.ReasonMapEpic, t.address+" is a map epic; its tickets are resolved by hand, not scheduled")
	case e.IsBacklog:
		r = Refusal(wire.ReasonBacklogEpic, t.address+" is a backlog; its tickets are follow-ups, not scheduled")
	case e.IsInitiative:
		r = Refusal(wire.ReasonInitiativeEpic, t.address+" is an Initiative; it holds a plan and no scheduled work")
	case !e.MergedAt.IsZero():
		r = Refusal(wire.ReasonAlreadyMerged, t.address+" is already merged")
	case e.QueueRefusal() == tickets.QueueRefusalFollowUps:
		r = Refusal(wire.ReasonFollowUpsEpic, t.address+" is a follow-ups epic; a follow-up is not schedulable work")
	case e.Status == string(schema.StatusDraft):
		r = Refusal(wire.ReasonEpicDraft, t.address+" is a draft; its tickets are still being created")
	case e.QueueRefusal() == tickets.QueueRefusalNotOpen:
		r = Refusal(wire.ReasonEpicNotOpen, t.address+" is "+e.Status+", not open")
	case !EpicQueueable(e, false, q.removed[RootRef{Project: t.project, Epic: t.epic}.String()]):
		r = Refusal(wire.ReasonNoOpenTickets, t.address+" has no open ticket")
	default:
		return nil
	}
	return &r
}

// missingTicketRefusal refuses an address the index does not hold: finished
// when it is an aged-out one-off, old when it leads elsewhere or into the
// archive, else unknown.
func (q *Queue) missingTicketRefusal(address string) *wire.QueueResult {
	r := Refusal(wire.ReasonUnknownTicket, "no ticket "+address)
	if a, err := tickets.ParseAddress(address, tickets.AddressContext{}); err == nil {
		if dir, err := q.projects.Dir(a.Project); err == nil {
			if aged := tickets.RefuseAgedOut(dir, a); aged != nil {
				r = Refusal(wire.ReasonOneOffFinished, aged.Msg)
			} else if old := tickets.RefuseFollowed(dir, a); old != nil {
				r = Refusal(wire.ReasonOldAddress, old.Msg)
			}
		}
	}
	return &r
}

// notQueued is the refusal for an address that has no queue entry.
func notQueued(addr string) *wire.QueueResult {
	r := Refusal(wire.ReasonNotQueued, addr+" is not queued")
	return &r
}

// addFn is the queue mutation of one add. added is false when it left the entries
// as they were.
type addFn func([]wire.QueueItem) (next []wire.QueueItem, added bool, refused *wire.QueueResult)

// addEntry is the one path that puts an epic or a ticket in the queue: the claims
// lock, the Ready epic's allocation lock, the write, then the stamp and the hold
// for an added entry. It lets go of the claims lock before the stamp: a stamp
// waiting on a held migration must not keep every other add waiting on it. Never
// call it while holding LockClaims.
func addEntry(q *Queue, target queueTarget, mutate addFn) (wire.QueueResult, error) {
	unlockClaims := sync.OnceFunc(q.LockClaims())
	defer unlockClaims()
	unlock, err := q.lockEpicsOf(target)
	if err != nil {
		return wire.QueueResult{}, err
	}
	defer unlock()
	added := false
	res, err := q.Write(target.address, func(items []wire.QueueItem) (next []wire.QueueItem, refused *wire.QueueResult) {
		next, added, refused = mutate(items)
		return next, refused
	})
	unlockClaims()
	if err == nil && !res.Refused && added {
		q.stampQueuedAt(target)
		q.clearHoldOf(target.address)
	}
	return res, err
}

// addItem queues req. wrap lets a caller guard the queue mutation.
func (q *Queue) addItem(req wire.QueueRequest, wrap func(addr string, mutate mutateFn) mutateFn) (wire.QueueResult, error) {
	target, bad := parseQueueTarget(req.Address)
	if bad != nil {
		return *bad, nil
	}
	addr := target.address
	agentKind, badAgent := resolveAgent(req.Agent)
	if badAgent != nil {
		return *badAgent, nil
	}
	mutate := wrap(addr, func(items []wire.QueueItem) ([]wire.QueueItem, *wire.QueueResult) {
		if r := q.refusal(target); r != nil {
			return nil, r
		}
		for _, it := range items {
			if it.Address == addr {
				r := Refusal(wire.ReasonAlreadyQueued, addr+" is already queued")
				return nil, &r
			}
		}
		item := NewItem(addr, agentKind)
		next := append(items[:len(items):len(items)], item)
		if req.Front {
			next = append([]wire.QueueItem{item}, items...)
		}
		if r := q.sliceOrderRefusal(items, next); r != nil {
			return nil, r
		}
		return next, nil
	})
	return addEntry(q, target, func(items []wire.QueueItem) ([]wire.QueueItem, bool, *wire.QueueResult) {
		next, refused := mutate(items)
		return next, true, refused
	})
}

// clearHoldOf takes the hold off the epic a queued address belongs to: queueing
// a held epic un-holds it.
func (q *Queue) clearHoldOf(addr string) {
	a, err := tickets.ParseQueuedAddress(addr)
	if err != nil {
		return
	}
	q.host.ClearHold(RootRef{Project: a.Project, Epic: a.Epic})
}

// epicOf is the epic a target names or belongs to.
func (t queueTarget) epicOf() (string, bool) {
	if t.isEpic() {
		return t.epic, true
	}
	a, err := tickets.ParseQueuedAddress(t.address)
	if err != nil {
		return "", false
	}
	return a.Epic, true
}

// lockEpicsOf takes the allocation lock of each target's Ready epic, so a
// ready-ticket publish and a queue write never both win. The caller holds it
// across the write and the stamp. Other epics are not locked: a held migration
// keeps the stamp waiting, and a second add must not time out behind the first.
func (q *Queue) lockEpicsOf(targets ...queueTarget) (func(), error) {
	var paths []string
	for _, t := range targets {
		epic, ok := t.epicOf()
		if !ok {
			continue
		}
		dir, err := q.projects.Dir(t.project)
		if err != nil {
			continue
		}
		path := filepath.Join(dir, epic)
		if !tickets.LoadEpicTicketMD(path).ReadyFollowUps || slices.Contains(paths, path) {
			continue
		}
		paths = append(paths, path)
	}
	return ticketmove.LockEpicAllocations(paths...)
}

// stampQueuedAt records the epic's first enqueue. StampEpicFields never
// overwrites, so a later remove and add keeps the first time. A failed stamp is
// logged, never fatal: the item is already queued.
func (q *Queue) stampQueuedAt(t queueTarget) {
	epic, ok := t.epicOf()
	if !ok {
		return
	}
	dir, err := q.projects.Dir(t.project)
	if err != nil {
		return
	}
	epicPath := filepath.Join(dir, epic)
	q.host.StampEpic(RootRef{Project: t.project, Epic: epic}, epicPath, "queued_at")
	if err := readyepic.MarkQueued(epicPath); err != nil {
		slog.Warn("marking ready epic queued", "epic", epicPath, "err", err)
	}
}

// Remove takes req.Address and everything forked from it off the queue.
func (q *Queue) Remove(req wire.QueueRequest) (wire.QueueResult, error) {
	target, bad := parseQueueTarget(req.Address)
	if bad != nil {
		return *bad, nil
	}
	addr := target.address
	defer q.LockClaims()()
	return q.writeByPerson(addr, func(items []wire.QueueItem) ([]wire.QueueItem, *wire.QueueResult) {
		var next []wire.QueueItem
		if target.isEpic() {
			root := RootRef{Project: target.project, Epic: target.epic}
			if !rootsOf(items)[root] {
				return nil, notQueued(addr)
			}
			next = slices.DeleteFunc(slices.Clone(items), func(it wire.QueueItem) bool { return rootOfAddr(it.Address) == root })
		} else {
			if indexOfAddr(items, addr) < 0 {
				return nil, notQueued(addr)
			}
			subtree := q.subtree(addr)
			next = dropAddresses(items, subtree)
			// An epic this leaves with no entry is removed, which a live run does not stop.
			if live := q.liveIn(subtree); live != "" && len(rootsOf(next)) == len(rootsOf(items)) {
				r := Refusal(wire.ReasonTicketLive, live+" has a live iteration")
				return nil, &r
			}
		}
		if r := q.sliceOrderRefusal(items, next); r != nil {
			return nil, r
		}
		return next, nil
	})
}

// DropItem takes the single entry addr off the queue, leaving tickets forked
// from it, and reports whether it was queued. For entries whose ticket is
// already terminal, so no live run can be inside it.
func (q *Queue) DropItem(addr string) (bool, error) {
	dropped := false
	_, err := q.Write(addr, func(items []wire.QueueItem) ([]wire.QueueItem, *wire.QueueResult) {
		if indexOfAddr(items, addr) < 0 {
			return nil, notQueued(addr)
		}
		dropped = true
		return dropAddresses(items, map[string]bool{addr: true}), nil
	})
	return dropped, err
}

// Replace swaps one project's pending entries for req.Items, leaving the
// other projects' entries where they are. The new entries go at the end.
func (q *Queue) Replace(req wire.QueueRequest) (wire.QueueResult, error) {
	defer q.LockClaims()()
	res, err := q.replaceItems(req)
	agents := make([]string, len(req.Items))
	for i, it := range req.Items {
		agents[i] = it.Agent
		if err == nil && !res.Refused {
			q.clearHoldOf(it.Address)
		}
	}
	return q.WithExtraUsage(req.Project, agents, res, err)
}

func (q *Queue) replaceItems(req wire.QueueRequest) (wire.QueueResult, error) {
	items := make([]wire.QueueItem, 0, len(req.Items))
	seen := map[string]bool{}
	var targets []queueTarget
	for _, it := range req.Items {
		addr, bad := Canonical(it.Address)
		if bad != nil {
			return *bad, nil
		}
		agentKind, badAgent := resolveAgent(it.Agent)
		if badAgent != nil {
			return *badAgent, nil
		}
		if projectOfAddress(addr) != req.Project {
			return Refusal(wire.ReasonInvalidAddress, addr+" is not in project "+req.Project), nil
		}
		if seen[addr] {
			return Refusal(wire.ReasonAlreadyQueued, addr+" is listed twice"), nil
		}
		seen[addr] = true
		items = append(items, NewItem(addr, agentKind))
		targets = append(targets, queueTarget{address: addr, project: req.Project})
	}
	unlock, err := q.lockEpicsOf(targets...)
	if err != nil {
		return wire.QueueResult{}, err
	}
	defer unlock()
	res, err := q.writeByPerson("", func(cur []wire.QueueItem) ([]wire.QueueItem, *wire.QueueResult) {
		for _, it := range items {
			if !q.hasTicket(it.Address) {
				return nil, q.missingTicketRefusal(it.Address)
			}
			if r := q.mapEpicRefusal(it.Address); r != nil {
				return nil, r
			}
		}
		next := make([]wire.QueueItem, 0, len(cur)+len(items))
		for _, it := range cur {
			if projectOfAddress(it.Address) != req.Project {
				next = append(next, it)
			}
		}
		// An address that was already queued keeps its time. items is copied, not
		// mutated, so a rerun of this callback starts from the same stamps.
		for _, it := range items {
			if j := indexOfAddr(cur, it.Address); j >= 0 {
				it.EnqueuedAt = cur[j].EnqueuedAt
			}
			next = append(next, it)
		}
		// A dropped entry must not have a live run under it, unless its epic is
		// left with no entry: that epic is removed, which a live run does not stop.
		kept := rootsOf(next)
		for _, it := range cur {
			if projectOfAddress(it.Address) != req.Project || seen[it.Address] || !kept[rootOfAddr(it.Address)] {
				continue
			}
			if live := q.liveIn(q.subtree(it.Address)); live != "" {
				r := Refusal(wire.ReasonTicketLive, live+" has a live iteration")
				return nil, &r
			}
		}
		if r := q.sliceOrderRefusal(cur, next); r != nil {
			return nil, r
		}
		return next, nil
	})
	if err == nil && !res.Refused {
		for _, t := range targets {
			q.stampQueuedAt(t)
		}
	}
	return res, err
}

// NewItem is the one place an enqueue time is stamped.
func NewItem(addr string, agentKind agent.AgentKind) wire.QueueItem {
	return wire.QueueItem{Address: addr, Agent: string(agentKind), EnqueuedAt: time.Now()}
}

func projectOfAddress(addr string) string {
	project, _, _ := strings.Cut(addr, ":")
	return project
}

func indexOfAddr(items []wire.QueueItem, addr string) int {
	for i, it := range items {
		if it.Address == addr {
			return i
		}
	}
	return -1
}

// subtree is addr plus every ticket forked from it, directly or not.
func (q *Queue) subtree(addr string) map[string]bool {
	all := q.idx.Snapshot().Tickets
	in := map[string]bool{addr: true}
	for grew := true; grew; {
		grew = false
		for _, t := range all {
			if t.Parent != "" && in[t.Parent] && !in[t.Address] {
				in[t.Address] = true
				grew = true
			}
		}
	}
	return in
}

// liveIn returns the address of a live run inside set, or "".
func (q *Queue) liveIn(set map[string]bool) string {
	for _, r := range q.host.Runs() {
		if set[r.Address] {
			return r.Address
		}
	}
	return ""
}

func dropAddresses(items []wire.QueueItem, drop map[string]bool) []wire.QueueItem {
	out := make([]wire.QueueItem, 0, len(items))
	for _, it := range items {
		if !drop[it.Address] {
			out = append(out, it)
		}
	}
	return out
}

// Move puts req.Address at req.Position (1-based).
func (q *Queue) Move(req wire.QueueRequest) (wire.QueueResult, error) {
	target, bad := parseQueueTarget(req.Address)
	if bad != nil {
		return *bad, nil
	}
	addr := target.address
	return q.Write(addr, func(items []wire.QueueItem) ([]wire.QueueItem, *wire.QueueResult) {
		from := -1
		for i, it := range items {
			if it.Address == addr {
				from = i
			}
		}
		if from < 0 {
			return nil, notQueued(addr)
		}
		if req.Position < 1 || req.Position > len(items) {
			r := Refusal(wire.ReasonBadPosition, "position must be between 1 and the queue length")
			return nil, &r
		}
		it := items[from]
		items = append(items[:from], items[from+1:]...)
		to := req.Position - 1
		items = append(items[:to], append([]wire.QueueItem{it}, items[to:]...)...)
		return items, nil
	})
}

// Handler adapts a queue write to a POST handler. Refusals are results, so
// they answer 200; only a failure to persist is an HTTP error.
func Handler(do func(wire.QueueRequest) (wire.QueueResult, error)) http.HandlerFunc {
	return HandlerAs(false, ignoreCtx(do))
}

// HandlerCtx is Handler for a write that reads the Ctx.
func HandlerCtx(do func(wire.QueueRequest, Ctx) (wire.QueueResult, error)) http.HandlerFunc {
	return HandlerAs(false, do)
}

// HandlerWeb is Handler for the web mux: a request without a state token
// is refused as stale before anything runs.
func HandlerWeb(do func(wire.QueueRequest) (wire.QueueResult, error)) http.HandlerFunc {
	return HandlerAs(true, ignoreCtx(do))
}

// HandlerAs is the shared body of Handler, HandlerCtx and HandlerWeb.
func HandlerAs(web bool, do func(wire.QueueRequest, Ctx) (wire.QueueResult, error)) http.HandlerFunc {
	return handle(web, web, do)
}

// HandlerWebStateless is HandlerWeb for a write that has no pause round to go stale,
// such as cancelling a queued or running ticket, so it needs no state token.
func HandlerWebStateless(do func(wire.QueueRequest) (wire.QueueResult, error)) http.HandlerFunc {
	return handle(true, false, ignoreCtx(do))
}

func handle(web, needState bool, do func(wire.QueueRequest, Ctx) (wire.QueueResult, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req wire.QueueRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if needState && req.State == "" {
			wire.WriteJSON(w, Refusal(wire.ReasonStale, "a state token is required; review the current question"))
			return
		}
		req.Source = reqorigin.Of(r, web)
		var qc Ctx
		if !web {
			qc.Investigator = r.Header.Get(wire.InvestigateHeader)
		}
		res, err := do(req, qc)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		wire.WriteJSON(w, res)
	}
}
