package merge

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/ralphloop/schedule"
	"github.com/elentok/gx/server/mockreview"
	"github.com/elentok/gx/server/prflow"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketgit"
)

// EpicMerge is the manual merge trigger for an epic address: it merges the
// epic's branch when it already fast-forwards, and forks a manual merge ticket
// otherwise. A manual ticket resets the merge-ticket cap and merges the epic
// whatever auto-ff-merge says.
func (s *Merger) EpicMerge(req wire.QueueRequest) (wire.QueueResult, error) {
	m, err := s.LoadEpic(req)
	if err != nil {
		return VerbError(err)
	}
	// A blocked Trunk update of a merged pull request retries the update; there is no branch to merge.
	if k := m.Epic.MergeBlockKind; k == string(schema.PausePRTrunkUpdate) || k == string(schema.PausePRDirtyTrunk) {
		if r := epicMergeRefusal(s.log, m.Root, m.Epic, m.Repo); r != nil {
			return *r, nil
		}
		s.retryTrunkUpdate(m)
		return wire.QueueResult{}, nil
	}
	first, _, target, err := s.EpicRefs(m.Root.Project, m.Epics, m.Root.Epic, m.Repo)
	if err != nil {
		return wire.QueueResult{}, err
	}
	one := ralphloop.OneIteration{Epic: m.Root.Epic, Ticket: first}
	unlock := s.guards.LockTrunkMerge(m.Root.String(), m.Repo, target)
	d, err := s.epicMergeLocked(m.Root, one, m.Repo, m.Epics, m.Epic, target)
	unlock()
	if err != nil {
		return wire.QueueResult{}, err
	}
	if d.outcome == outcomePRRebase {
		return prUpdater{s}.retry(m, first, target)
	}
	return s.actOnMerge(m.Root, one, m.Dir, m.Epic, d), nil
}

// retryTrunkUpdate is the Trunk update of a merged pull request, run by hand: a
// failure keeps or changes the stored block, a success logs "trunk updated".
func (s *Merger) retryTrunkUpdate(m LoadedEpic) {
	if s.SyncTrunkAfterMerge(m.Root) {
		_ = prflow.Append(m.Epic.Path, prflow.Entry{Kind: prflow.KindTrunkUpdated})
	}
}

// LoadedEpic is the epic a manual merge verb acts on, loaded and checked.
type LoadedEpic struct {
	Root      queue.RootRef
	Dir, Repo string
	Epics     []tickets.Epic
	Epic      tickets.Epic
}

// mergeRefused is the error LoadEpic returns when the verb must stop with
// a refusal rather than fail.
type mergeRefused struct{ res wire.QueueResult }

func (e mergeRefused) Error() string { return "merge refused: " + e.res.Reason }

func refuseMerge(reason, msg string) error {
	return mergeRefused{res: queue.Refusal(reason, msg)}
}

// VerbError turns LoadEpic's error into the verb's return: a refusal
// is a result, anything else an error.
func VerbError(err error) (wire.QueueResult, error) {
	var refused mergeRefused
	if errors.As(err, &refused) {
		return refused.res, nil
	}
	return wire.QueueResult{}, err
}

// shownEpicState is the state a merge request's token names, in the Epic
// page's vocabulary. An Epics card shows the list state, which calls a
// merge-blocked epic "merge-blocked" where the Epic page says paused.
func (s *Merger) shownEpicState(shown wire.EpicState, e tickets.Epic) wire.EpicState {
	if shown == wire.EpicState(wire.EpicListMergeBlocked) && s.host.EpicMergeBlocked(e) {
		return wire.EpicStatePaused
	}
	return shown
}

// LoadEpic resolves req's epic address for a manual merge verb. A
// mergeRefused error means the verb stops there; req's state token, when it has
// one, must match the epic's current state.
func (s *Merger) LoadEpic(req wire.QueueRequest) (LoadedEpic, error) {
	project, epic, ok := tickets.ParseEpicAddress(req.Address)
	if !ok {
		return LoadedEpic{}, refuseMerge(wire.ReasonInvalidAddress, req.Address+" is not an epic address (want project:epic)")
	}
	root := queue.RootRef{Project: project, Epic: epic}
	dir, repo, err := s.projects.Of(project)
	if err != nil {
		return LoadedEpic{}, refuseMerge(wire.ReasonUnknownTicket, "no epic "+root.String())
	}
	epics, err := tickets.LoadResolved(project, dir)
	if err != nil {
		return LoadedEpic{}, err
	}
	i := slices.IndexFunc(epics, func(e tickets.Epic) bool { return filepath.Base(e.Path) == epic })
	if i >= 0 && epics[i].IsInitiative {
		return LoadedEpic{}, refuseMerge(wire.ReasonInitiativeEpic, root.String()+" is an Initiative; it never merges")
	}
	if i < 0 || len(epics[i].Tickets) == 0 {
		return LoadedEpic{}, refuseMerge(wire.ReasonUnknownTicket, "no epic "+root.String())
	}
	e := epics[i]
	if e.IsMap {
		return LoadedEpic{}, refuseMerge(wire.ReasonMapEpic, root.String()+" is a map epic; its tickets are resolved by hand")
	}
	if e.IsBacklog {
		return LoadedEpic{}, refuseMerge(wire.ReasonBacklogEpic, root.String()+" is a backlog; it never merges")
	}
	if !root.Mergeable() {
		return LoadedEpic{}, refuseMerge(wire.ReasonOneOffsEpic, root.String()+" is the one-offs inbox; it never merges")
	}
	// The web page sends the state it shows; the socket route sends none.
	if shown := wire.EpicState(req.State); shown != "" {
		now := s.host.EpicState(root, e)
		if shown = s.shownEpicState(shown, e); shown != now {
			return LoadedEpic{}, refuseMerge(wire.ReasonStale, fmt.Sprintf("%s is %s now, the page showed %s", root, now, shown))
		}
	}
	return LoadedEpic{Root: root, Dir: dir, Repo: repo, Epics: epics, Epic: e}, nil
}

// epicMergeLocked is epicMerge's work under the trunk lock; the caller acts on
// the decision after unlock.
func (s *Merger) epicMergeLocked(root queue.RootRef, one ralphloop.OneIteration, repo string, epics []tickets.Epic, e tickets.Epic, target string) (mergeDecision, error) {
	if r := epicMergeRefusal(s.log, root, e, repo); r != nil {
		return mergeDecision{result: *r}, nil
	}
	// No branch (a commitless epic): nothing to merge, so mergeEpic only stamps it.
	if !git.RefExists(repo, "refs/heads/"+root.Epic) {
		return s.mergeEpic(root, one, repo, epics, e, target, true), nil
	}
	if err := s.EnsureFeatureWorktree(root.Project, root.Epic, repo); err != nil {
		return mergeDecision{}, err
	}
	// A retry on a blocked PR epic rebases its branch; it never merges locally.
	prBlocked := e.PRNumber != 0 && (e.MergeBlockKind == string(schema.PauseNeedsRebase) || e.MergeBlockKind == string(schema.PausePRForeignConflict))
	ff := false
	if !prBlocked {
		var err error
		if ff, err = git.IsAncestor(repo, target, "refs/heads/"+root.Epic); err != nil {
			return mergeDecision{}, err
		}
	}
	// Not queued: a queued, all-done root completes, which drops a pause.
	if e.PRNumber != 0 && !ff {
		return mergeDecision{outcome: outcomePRRebase}, nil
	}
	// Queued first, so a pause of the merge below or of the merge ticket's shows.
	if err := s.ensureRootQueued(root, one.Ticket); err != nil {
		return mergeDecision{}, err
	}
	if ff {
		return s.mergeEpic(root, one, repo, epics, e, target, true), nil
	}
	id := s.forkMergeTicket(root, repo, e, target, true, nil)
	if id == "" {
		return mergeDecision{}, errors.New("fork manual merge ticket for " + root.String())
	}
	// mergeEpic clears the block for the merge paths; a fork that failed keeps it.
	s.clearMergeBlock(root, e.Path)
	return mergeDecision{result: wire.QueueResult{MergeTicket: tickets.Address{Project: root.Project, Epic: root.Epic, ID: id}.String()}, outcome: outcomeMergeTicket}, nil
}

// LowestTicket is the epic's Root ticket: the lowest-numbered one, whatever
// its status, cancelled included.
func LowestTicket(e tickets.Epic) tickets.Ticket {
	return slices.MinFunc(e.Tickets, func(x, y tickets.Ticket) int {
		return cmp.Or(cmp.Compare(x.Number, y.Number), cmp.Compare(x.Identifier, y.Identifier))
	})
}

// FillEpicMergeTargets sets each ticket's EpicMergeTarget to the branch
// epicMerge would merge its epic on. rootRefs runs git, so once per epic.
func (s *Merger) FillEpicMergeTargets(list []wire.TicketInfo) {
	targets := map[tickets.Address]string{}
	for i, info := range list {
		a, err := tickets.ParseAddress(info.Address, tickets.AddressContext{})
		if err != nil {
			continue
		}
		key := tickets.Address{Project: a.Project, Epic: a.Epic}
		target, ok := targets[key]
		if !ok {
			target = s.EpicMergeTarget(key)
			targets[key] = target
		}
		list[i].EpicMergeTarget = target
	}
}

// EpicMergeTarget is "" when the target can't be worked out: the menu then
// just says "Merge". It is also "" for an epic whose Merge is dimmed (tickets
// not done, already merged): every snapshot runs this per epic, and only a
// mergeable epic is worth its git calls.
func (s *Merger) EpicMergeTarget(a tickets.Address) string {
	// The cheap epic checks come from the index and run before projectOf, which
	// reads project.json: most epics are not mergeable.
	dir, epics, ok := s.idx.ProjectEpics(a.Project)
	if !ok {
		return ""
	}
	i := slices.IndexFunc(epics, func(e tickets.Epic) bool { return filepath.Base(e.Path) == a.Epic })
	if i < 0 || epics[i].IsMap || !epics[i].AllDone() || !epics[i].MergedAt.IsZero() {
		return ""
	}
	repoPtr := s.projectRepos.repoOf(dir)
	if repoPtr == nil {
		return ""
	}
	repo := *repoPtr
	// The target is a function of the loaded epics (a new scan is a new slice),
	// project.json and the repo's refs, so those make the cache stamp.
	stamp, cacheable := ticketgit.RefsStamp(repo, filepath.Join(dir, config.ProjectFileName))
	stamp += fmt.Sprintf("%p", &epics[0])
	if cacheable {
		if target, hit := s.mergeTargets.get(a, stamp); hit {
			return target
		}
	}
	_, _, target, err := s.EpicRefs(a.Project, epics, a.Epic, repo)
	if err != nil {
		return ""
	}
	if cacheable {
		s.mergeTargets.put(a, stamp, target)
	}
	return target
}

// mergeTargetCache holds each epic's last merge target. Errors aren't stored,
// so a failing resolve retries on the next snapshot.
type mergeTargetCache struct {
	mu sync.Mutex
	m  map[tickets.Address]mergeTargetEntry
}

type mergeTargetEntry struct{ stamp, target string }

// projectRepoCache holds each project's parsed repo.
type projectRepoCache struct {
	mu    sync.Mutex
	repos map[string]projectRepoEntry
}

// projectRepoEntry is a project's parsed repo, valid while project.json keeps
// its size and mtime. repo is nil when the file is unreadable or sets none.
type projectRepoEntry struct {
	size, mtime int64
	repo        *string
}

// readProjectFile is swapped in tests to count reads.
var readProjectFile = config.ReadProjectFile

// repoOf is the repo project.json in dir names, nil when there is none. It
// reads the file only when its size or mtime moved, since every snapshot asks.
// Errors aren't stored, so a failing read retries on the next snapshot.
func (c *projectRepoCache) repoOf(dir string) *string {
	fi, err := os.Stat(filepath.Join(dir, config.ProjectFileName))
	if err != nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.repos[dir]; ok && e.size == fi.Size() && e.mtime == fi.ModTime().UnixNano() {
		return e.repo
	}
	pf, err := readProjectFile(dir)
	if err != nil {
		return nil
	}
	if c.repos == nil {
		c.repos = map[string]projectRepoEntry{}
	}
	c.repos[dir] = projectRepoEntry{size: fi.Size(), mtime: fi.ModTime().UnixNano(), repo: pf.Repo}
	return pf.Repo
}

func (c *mergeTargetCache) get(a tickets.Address, stamp string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[a]
	return e.target, ok && e.stamp == stamp
}

func (c *mergeTargetCache) put(a tickets.Address, stamp, target string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[tickets.Address]mergeTargetEntry{}
	}
	c.m[a] = mergeTargetEntry{stamp: stamp, target: target}
}

// epicMergeRefusal is the refusal for a manual merge of e, nil when it may go.
// A pending merge ticket is checked before completeness: it is the one
// non-terminal ticket a person retrying the trigger is likely to meet.
func epicMergeRefusal(log *slog.Logger, root queue.RootRef, e tickets.Epic, repo string) *wire.QueueResult {
	var r wire.QueueResult
	switch {
	case !tickets.LoadEpicTicketMD(e.Path).MergedAt.IsZero():
		r = queue.Refusal(wire.ReasonAlreadyMerged, root.String()+" is already merged")
	case tickets.LoadEpicAt(e.Path).IsRebasing():
		r = queue.Refusal(wire.ReasonEpicNotOpen, root.String()+" is rebasing on main; merge after the rebase")
	case slices.ContainsFunc(e.Tickets, func(t tickets.Ticket) bool { return pendingMerge(e, t) }):
		r = queue.Refusal(wire.ReasonMergePending, root.String()+" already has a merge ticket pending")
	case !schedule.AllDone(e) || mockreview.Missing(log, e):
		r = queue.Refusal(wire.ReasonNotComplete, root.String()+" has tickets that are not done")
	// A commitless epic never makes a branch: mergeEpic stamps it merged.
	case !allCommitless(e) && !git.RefExists(repo, "refs/heads/"+root.Epic):
		r = queue.Refusal(wire.ReasonBranchMissing, "no branch "+root.Epic+" in "+repo)
	default:
		return nil
	}
	return &r
}

func allCommitless(e tickets.Epic) bool {
	return slices.IndexFunc(e.Tickets, func(t tickets.Ticket) bool { return !t.Commitless }) < 0
}

func pendingMerge(e tickets.Epic, t tickets.Ticket) bool {
	return t.Type == string(schema.TypeMerge) && pending(t)
}

// pending reports whether t is not finished yet, paused included.
func pending(t tickets.Ticket) bool {
	switch schema.Status(t.Status) {
	case schema.StatusOpen, schema.StatusClaimed, schema.StatusPaused, schema.StatusLegacyAnswer, schema.StatusLegacyRepair:
		return true
	}
	return false
}

// EnsureFeatureWorktree recreates the epic's feature worktree from its branch
// when a person removed it.The post-merge removal (removeMergedWorktree) is the
// one place the server removes it again.
//
// Another creator (the ralph loop's own feature setup) can add the worktree
// between the stat and the add, so a failed add is re-checked: if the path now
// exists, someone else won the race and that is the outcome we wanted.
func (s *Merger) EnsureFeatureWorktree(project, epic, repo string) error {
	path := filepath.Join(s.projects.WorktreeDir(project), epic)
	unlock := worktreeLocks.lock(path)
	defer unlock()
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	info, err := git.IdentifyDir(repo)
	if err != nil {
		return err
	}
	if err := git.AddWorktreeOnBranch(info.Repo, epic, path); err != nil {
		if _, statErr := os.Stat(path); statErr == nil {
			return nil
		}
		return err
	}
	return nil
}

// worktreeLocks serialises EnsureFeatureWorktree per worktree path.
var worktreeLocks pathLocks

type pathLocks struct{ m sync.Map }

func (p *pathLocks) lock(path string) func() {
	mu, _ := p.m.LoadOrStore(path, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	return mu.(*sync.Mutex).Unlock
}

// EnsureQueued queues ticketID of root unless the root is queued, so a ticket
// the server just forked into an idle epic gets claimed. A removed root stays
// unqueued: the ticket runs when a Person queues the epic again.
func (s *Merger) EnsureQueued(root queue.RootRef, ticketID string) error {
	addr := tickets.Address{Project: root.Project, Epic: root.Epic, ID: ticketID}.String()
	_, err := queue.WriteUnlessRemoved(s.queue, root, addr, queueRootOnce(root, addr))
	return err
}

// ensureRootQueued queues the root's first ticket unless the root is queued.
func (s *Merger) ensureRootQueued(root queue.RootRef, first tickets.Ticket) error {
	addr := tickets.Address{Project: root.Project, Epic: root.Epic, ID: first.Identifier}.String()
	_, err := s.queue.Write(addr, queueRootOnce(root, addr))
	return err
}

// queueRootOnce is the queue mutation that appends addr unless root has an entry.
func queueRootOnce(root queue.RootRef, addr string) func([]wire.QueueItem) ([]wire.QueueItem, *wire.QueueResult) {
	return func(items []wire.QueueItem) ([]wire.QueueItem, *wire.QueueResult) {
		for _, it := range items {
			if a, err := tickets.ParseAddress(it.Address, tickets.AddressContext{}); err == nil && queue.RootOf(a) == root {
				r := wire.QueueResult{}
				return nil, &r
			}
		}
		return append(items, queue.NewItem(addr, "")), nil
	}
}
