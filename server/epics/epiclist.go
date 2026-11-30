package epics

import (
	"cmp"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/elentok/gx/server/epics/prstate"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/triage"
)

// followUpsEpicName is every project's contributor outbox epic.
const followUpsEpicName = "follow-ups"

// epicListed reports whether the Epics page can show e: one-offs, follow-ups
// backlogs, initiatives and archived epics are never listed.
func epicListed(e tickets.Epic) bool {
	return !e.IsPlanEpic() && e.Name != followUpsEpicName && !strings.HasSuffix(e.Name, "-archived") && !oneoff.IsOneOffEpic(e)
}

// epicListState is the one rule for a listed epic's state. A map has no
// queue state, and a loop epic is draft, finished or whatever the queue and
// its tickets say.
func epicListState(e tickets.Epic, queued, queueable bool, loopState wire.EpicState) wire.EpicListState {
	switch {
	case e.IsMap:
		return mapListState(e)
	case !e.MergedAt.IsZero():
		return wire.EpicListFinished
	case e.Status == string(schema.StatusDraft):
		return wire.EpicListDraft
	case loopState == wire.EpicStatePaused && EpicMergeBlocked(e):
		return wire.EpicListMergeBlocked
	case loopState == wire.EpicStatePaused && prstate.Blocked(e):
		return wire.EpicListState(e.MergeBlockKind)
	case loopState != wire.EpicStateWaiting && loopState != wire.EpicStateWaitingOnEpic && loopState != wire.EpicStateFinished:
		return wire.EpicListState(loopState)
	case queued:
		return wire.EpicListQueued
	case queueable:
		return wire.EpicListReady
	}
	return wire.EpicListNoOpenTickets
}

// mapListState: a map with a completed_at is finished. Otherwise it is
// designing once a ticket is claimed or done, and waiting to design before.
func mapListState(e tickets.Epic) wire.EpicListState {
	switch {
	case !e.CompletedAt.IsZero():
		return wire.EpicListFinished
	case slices.ContainsFunc(e.Tickets, func(t tickets.Ticket) bool {
		return t.Status == string(schema.StatusClaimed) || t.Status == string(schema.StatusDone)
	}):
		return wire.EpicListDesigning
	}
	return wire.EpicListWaitingToDesign
}

// EpicList serves the Epics page.
func (s *Epics) EpicList(w http.ResponseWriter, _ *http.Request) {
	list, err := s.cardList()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	wire.WriteJSON(w, list)
}

// NeedsYouCounts counts the Needs-you cards per workspace and in total. A
// One-off card counts in the total only.
func (s *Epics) NeedsYouCounts() (perWorkspace map[string]int, total int) {
	perWorkspace = map[string]int{}
	list, err := s.cardList()
	if err != nil {
		return perWorkspace, 0
	}
	for _, r := range list.Epics {
		if r.Section != wire.SectionNeedsYou {
			continue
		}
		total++
		if r.Workspace != "" {
			perWorkspace[r.Workspace]++
		}
	}
	return perWorkspace, total
}

// applyWorkspaces names the workspace of each Design and epic card and moves a
// held card to On hold: same status words, no Needs-you pill, a Take off hold action.
func (s *Epics) applyWorkspaces(rows []wire.EpicListRow) {
	if s.Workspaces == nil {
		return
	}
	for i := range rows {
		r := &rows[i]
		if r.CardKind != wire.CardKindDesign && r.CardKind != wire.CardKindImplementation {
			continue
		}
		r.Workspace = s.Workspaces.Workspace(r.Address)
		if !s.Workspaces.IsHeld(r.Address) {
			continue
		}
		if r.Section == wire.SectionNeedsYou {
			r.Reason = ""
		}
		r.Section, r.StatePill, r.WaitingSince, r.CountdownEndsAt = wire.SectionOnHold, "", time.Time{}, time.Time{}
		r.Verdict, r.LaunchStep = "", wire.LaunchStep{}
		r.Actions = []wire.CardAction{{Kind: wire.CardActionUnhold, Label: "Take off hold", Target: r.Addresses[0]}}
		setCardTime(r, cardTimeSources{})
	}
}

// cardCache shares one built card list per event sequence. The mutex is held
// through the build, so concurrent callers on one sequence wait for one build.
type cardCache struct {
	mu    sync.Mutex
	valid bool
	seq   uint64
	list  wire.EpicList
	// builds counts real builds, for tests.
	builds atomic.Int64
}

// cardList returns the page's cards. Callers must not modify the result.
// The sequence is read before the build: a change during the build leaves the
// result under the older sequence, and the next call rebuilds.
func (s *Epics) cardList() (wire.EpicList, error) {
	if s.Seq == nil {
		return s.buildCardList()
	}
	c := &s.cards
	c.mu.Lock()
	defer c.mu.Unlock()
	seq := s.Seq()
	if c.valid && c.seq == seq {
		return c.list, nil
	}
	c.valid = false
	list, err := s.buildCardList()
	if err != nil {
		return list, err
	}
	c.valid, c.seq, c.list = true, seq, list
	return list, nil
}

// dropCardList forgets the cached list, for a change no event announces.
func (s *Epics) dropCardList() {
	s.cards.mu.Lock()
	s.cards.valid = false
	s.cards.mu.Unlock()
}

// buildCardList builds the page's cards, sorted, with workspaces and holds applied.
func (s *Epics) buildCardList() (wire.EpicList, error) {
	s.cards.builds.Add(1)
	dirs, err := s.ProjectCache.Dirs(s.TicketStore)
	if err != nil {
		return wire.EpicList{}, err
	}
	list := wire.EpicList{Epics: []wire.EpicListRow{}, FollowUps: []wire.FollowUpCount{}}
	sessions := s.listSessions()
	designs := designActivities(sessions)
	triageLive := triageSessions(sessions)
	qidx := s.newQueueIndex()
	for _, dir := range dirs {
		project := s.ProjectCache.Name(dir)
		list.Projects = append(list.Projects, project)
		epics, err := s.Projects.Epics(project)
		if err != nil {
			continue
		}
		rec, err := triage.NewStore(dir).LoadLive()
		if err != nil {
			s.Log.Warn("follow-ups card: read triage", "project", project, "err", err)
		}
		for _, e := range epics {
			if e.Name == followUpsEpicName {
				if c, ok := followUpCount(project, e, rec, triageLive[project]); ok {
					list.FollowUps = append(list.FollowUps, c)
				}
			}
		}
		var done *triage.Record
		if rec == nil {
			if hist, err := triage.NewStore(dir).History(); err == nil && len(hist) > 0 {
				done = hist[0]
			}
		}
		list.Epics = append(list.Epics, s.projectCards(project, epics, designs, rec, done, triageLive, qidx)...)
	}
	list.RecentlyFinished = s.Settings.Load().RecentlyFinished
	list.Epics = capFinishedOneOffs(list.Epics, list.RecentlyFinished)
	s.applyWorkspaces(list.Epics)
	s.applyFollowUpWorkspaces(list.Epics, list.FollowUps)
	if s.Seen != nil {
		if err := s.Seen.Apply(list.Epics); err != nil {
			s.Log.Warn("epic seen store", "err", err)
		}
	}
	sortCards(list.Epics, func(r wire.EpicListRow) int { return r.QueueSlot })
	for i := range list.Epics {
		if list.Epics[i].Blockers == nil {
			list.Epics[i].Blockers = []wire.EpicBlocker{}
		}
	}
	return list, nil
}

// projectCards builds one project's cards: follow-ups, one-offs, loop and map
// epics, then pending Design cards. A listed map's card shows its -impl epic,
// so that epic gets no row of its own.
func (s *Epics) projectCards(project string, epics []tickets.Epic, designs map[string]designActivity, rec, done *triage.Record, triageLive map[string]bool, qidx queueIndex) []wire.EpicListRow {
	byName := epicsByName(epics)
	// joined maps a listed map's name to its -impl epic.
	joined := map[string]tickets.Epic{}
	for _, e := range epics {
		if impl, ok := byName[e.Name+tickets.ImplEpicSuffix]; ok && e.IsMap && epicListed(e) {
			joined[e.Name] = impl
		}
	}
	isJoinedImpl := func(e tickets.Epic) bool {
		name, ok := strings.CutSuffix(e.Name, tickets.ImplEpicSuffix)
		_, has := joined[name]
		return ok && has
	}

	archived := s.archivedOrNone(project)
	all := slices.Concat(epics, archived)
	var rows []wire.EpicListRow
	if fu, ok := byName[followUpsEpicName]; ok {
		if row, ok := followUpsCard(project, fu, rec, done, readyToQueue(project, done, epics, qidx), triageLive[project]); ok {
			rows = append(rows, row)
		}
	}
	for _, e := range epics {
		rows = append(rows, s.oneOffCards(project, e, qidx)...)
	}
	for _, e := range epics {
		if !epicListed(e) || isJoinedImpl(e) {
			continue
		}
		row := s.epicListRow(project, e, qidx)
		applyBlockers(&row, e, s.blockersOf(project, e, byName))
		if e.IsMap {
			row.ProgressStep = queue.MapProgress(e)
			var impl *wire.EpicListRow
			if implEpic, ok := joined[e.Name]; ok {
				r := s.epicListRow(project, implEpic, qidx)
				impl = &r
			}
			decorateDesignCard(&row, e, impl, designs[row.Address])
		}
		row.BackLink = backLinkOf(project, e, all)
		// e, not the row: a joined card can carry the -impl address.
		row.Map = pairedMap(project, e, epics, archived, false)
		rows = append(rows, row)
	}
	return rows
}

// applyFollowUpWorkspaces gives each Follow-ups card and count entry the
// workspaces of its project: those of its Design and Implementation cards, or the
// Default workspace when it has none. Call it after applyWorkspaces.
func (s *Epics) applyFollowUpWorkspaces(rows []wire.EpicListRow, counts []wire.FollowUpCount) {
	if s.Workspaces == nil {
		return
	}
	of := s.projectWorkspaces(rows)
	for i := range rows {
		if rows[i].CardKind == wire.CardKindFollowUps {
			rows[i].Workspaces = of(rows[i].Project)
		}
	}
	for i := range counts {
		counts[i].Workspaces = of(counts[i].Project)
	}
}

// lastActivity is the newest claimed_at or done_at across e's tickets.
func lastActivity(e tickets.Epic) time.Time {
	var newest time.Time
	for _, t := range e.Tickets {
		for _, at := range []time.Time{t.ClaimedAt, t.DoneAt} {
			if at.After(newest) {
				newest = at
			}
		}
	}
	return newest
}

func (s *Epics) epicListRow(project string, e tickets.Epic, qidx queueIndex) wire.EpicListRow {
	root := queue.RootRef{Project: project, Epic: e.Name}
	state, queued, queueable := s.listStateOf(project, e)
	row := wire.EpicListRow{
		Address: root.String(), Project: project, Name: e.Name, Kind: wire.EpicKindLoop,
		Done: e.DoneCount(), Total: e.TotalCount(),
		CompletedAt: e.CompletedAt, MergedAt: e.MergedAt, CreatedAt: e.CreatedAt,
		QueuedAt: cmp.Or(e.QueuedAt, e.StartedAt, e.MergedAt),
		Queued:   queued, Queueable: queueable,
		LastActivityAt: lastActivity(e),
	}
	if e.IsMap {
		row.Kind = wire.EpicKindMap
	}
	row.State = state
	if row.State == wire.EpicListMergeBlocked {
		row.MergeBlockKind, row.MergeBlockReason = e.MergeBlockKind, e.MergeBlockReason
	}
	if !e.IsMap {
		row.QueueSlot = qidx.slot(root.String())
		decorateLoopCard(&row, row.QueueSlot, claimedPhase(e))
		row.Verdict, row.Reason = capLine(s.CapHeld, root, e, row.Queued)
		for _, t := range e.Tickets {
			if e.RenderedStatus(t) != tickets.StatusClaimed {
				continue
			}
			if row.LaunchStep = LaunchStep(s.Runs, root.TicketAddress(t.DisplayNumber())); row.LaunchStep != (wire.LaunchStep{}) {
				break
			}
		}
		if n, ok := s.loopNeedsYou(root, e, row.State); ok {
			row.Verdict, row.LaunchStep = "", wire.LaunchStep{}
			row.Section, row.StatePill, row.Reason, row.WaitingSince = wire.SectionNeedsYou, n.Pill, n.Reason, n.Since
			row.Actions = append([]wire.CardAction{n.Action}, n.More...)
		}
		s.decoratePR(&row, root, e)
		setCardTime(&row, cardTimeSources{startedAt: e.StartedAt, enqueuedAt: qidx.enqueuedAt(root.String())})
	}
	return row
}
