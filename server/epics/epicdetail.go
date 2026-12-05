package epics

import (
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/server/oneofflist"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/sessions/fixagent"
	"github.com/elentok/gx/server/stats"
	"github.com/elentok/gx/server/wire"
	wirelist "github.com/elentok/gx/server/wire/oneofflist"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/readyepic"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// resumeBesideAnswerLabel names Resume when the person could answer instead.
const resumeBesideAnswerLabel = "Resume without answering"

// ActionInfo looks up each action's label and tooltip.
func ActionInfo(actions []string) map[string]wire.ActionInfo {
	out := make(map[string]wire.ActionInfo, len(actions))
	for _, a := range actions {
		if v, ok := schema.VerbOfWord(a); ok {
			out[a] = wire.ActionInfo{Label: v.Label(), Tooltip: v.Tooltip()}
		}
	}
	if info, ok := out[wire.ActionResume]; ok && slices.Contains(actions, wire.ActionAnswer) {
		info.Label = resumeBesideAnswerLabel
		out[wire.ActionResume] = info
	}
	return out
}

// mergeBlockActions is the verbs the pause-to-verb table lists for a blocked
// merge's kind.
func mergeBlockActions(kind string) []string {
	row, _ := schema.PauseReason(kind).Row()
	actions := make([]string, len(row.Verbs))
	for i, v := range row.Verbs {
		actions[i] = v.Word()
	}
	return actions
}

// EpicDetail serves one epic's detail.
func (s *Epics) EpicDetail(w http.ResponseWriter, r *http.Request) {
	address := r.URL.Query().Get("address")
	root, err := queue.ParseRootRef(address)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	epics, err := s.Projects.Epics(root.Project)
	var addrErr *tickets.AddressError
	if errors.As(err, &addrErr) {
		http.Error(w, "no epic "+address, http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	i := slices.IndexFunc(epics, func(e tickets.Epic) bool { return e.Name == root.Epic })
	if i < 0 {
		http.Error(w, "no epic "+address, http.StatusNotFound)
		return
	}
	d := s.buildEpicDetail(root, epics, epics[i], time.Now())
	archived := s.archivedOrNone(root.Project)
	d.BackLink = backLinkOf(root.Project, epics[i], slices.Concat(epics, archived))
	d.Map = pairedMap(root.Project, epics[i], epics, archived, false)
	d.Blockers = s.blockersOf(root.Project, epics[i], epicsByName(epics))
	s.decorateLive(&d, root, epics[i])
	// Read after the epics: the promote marks itself before it creates one.
	running, session, failure := s.PromoteState(root.String())
	d.PromoteError = failure
	if epics[i].IsInitiative && !running {
		d.NamesInitiative, d.PromoteSession = true, session
	}
	if epics[i].IsMap {
		d.TicketWriting = s.ticketWriting(d.Address, epics[i], epicsByName(epics)[epics[i].Name+tickets.ImplEpicSuffix])
		if d.TicketWriting != nil {
			dropCreateTicketsNote(d.Steps)
		}
	}
	s.fillRetros(&d, root.Project, epics[i], epics, func(string) []tickets.Epic { return epics })
	wire.WriteJSON(w, d)
}

// fillRetros sets the Retro of e and, for a map, of its impl epic among shown.
// liveFor gives the epics to search for an unfinished Retro of the named epic;
// none leaves only the stored stamps.
func (s *Epics) fillRetros(d *wire.EpicDetail, project string, e tickets.Epic, shown []tickets.Epic, liveFor func(name string) []tickets.Epic) {
	d.Retro = s.retroOf(project, e, liveFor(e.Name))
	if !e.IsMap {
		return
	}
	if impl, ok := epicsByName(shown)[e.Name+tickets.ImplEpicSuffix]; ok {
		d.ImplRetro = s.retroOf(project, impl, liveFor(impl.Name))
	}
}

// retroOf says what became of e's Retro, nil for none. An unfinished one in the
// one-offs of live wins over the stamps, so a second run shows while it lasts.
func (s *Epics) retroOf(project string, e tickets.Epic, live []tickets.Epic) *wire.Retro {
	if t, ok := oneoff.UnfinishedRetro(live, project, e.Name); ok {
		addr := tickets.Address{Project: project, Epic: tickets.OneOffsEpic, ID: t.DisplayNumber()}
		state := wire.RetroStateNeedsYou
		switch oneofflist.Status(s, addr, t) {
		case wirelist.OneOffListStatusQueued:
			state = wire.RetroStateQueued
		case wirelist.OneOffListStatusRunning:
			state = wire.RetroStateRunning
		}
		return &wire.Retro{State: state, Address: addr.String()}
	}
	// A cancel after a finished Retro leaves both stamps, and the result counts.
	if e.EvolveTicket != "" {
		return &wire.Retro{State: wire.RetroStateDone, Address: e.EvolveTicket}
	}
	if e.EvolveSkipped {
		return &wire.Retro{State: wire.RetroStateSkipped}
	}
	return nil
}

// buildEpicDetail builds one epic's detail from the ticket files alone. An
// archived epic's address can match an active epic's, so it is served as built;
// decorateLive adds the live state (queue, runs, sessions, PR, pause actions)
// for active epics only.
func (s *Epics) buildEpicDetail(root queue.RootRef, epics []tickets.Epic, e tickets.Epic, now time.Time) wire.EpicDetail {
	if e.IsMap {
		return s.buildMapDetail(root, epics, e, now)
	}
	d := s.buildLoopDetail(root, e, now)
	v := s.viewDiffOf(root.Project, epics, e)
	d.HasCommitsAhead = v.HasCommitsAhead
	applyViewDiff(&d.ViewDiff, v)
	return d
}

// decorateLive adds the live state of an active epic to its static detail d.
func (s *Epics) decorateLive(d *wire.EpicDetail, root queue.RootRef, e tickets.Epic) {
	d.Queued = s.Queue.RootQueued(root)
	d.Queueable = queue.EpicQueueable(e, d.Queued)
	if e.IsMap {
		if deletable, err := s.DesignUncharted(root.String(), e); err != nil {
			s.Log.Warn("design deletable check", "epic", root.String(), "err", err)
		} else {
			d.Deletable = deletable
		}
		step := queue.MapProgress(e)
		act := designActivities(s.listSessions())[d.Address]
		planned := hasPlan(e, d.ImplAddress != "")
		d.DesignSection = designSection(d.Address, e, step, planned, act)
		d.Working = designPlacementFor(d.Address, step, mapNotStarted(e, step), planned, act, time.Time{}).working
		return
	}
	d.State = EpicStateFor(root, e, s.Delivery(root.Project), s.Runs.StartedAtOf)
	d.Working = loopWorkingWord(wire.EpicListState(d.State), claimedPhase(e)) != ""
	if EpicMergeBlocked(e) {
		d.MergeBlockKind, d.MergeBlockReason, d.MergeBlockFiles = e.MergeBlockKind, e.MergeBlockReason, e.MergeBlockFiles
		d.Actions = mergeBlockActions(e.MergeBlockKind)
		d.ActionInfo = ActionInfo(d.Actions)
	}
	for _, t := range e.Tickets {
		address := root.TicketAddress(t.DisplayNumber())
		if i := slices.IndexFunc(d.Rows, func(r wire.EpicDetailRow) bool { return r.Address == address }); i >= 0 {
			s.decorateRow(&d.Rows[i], root, e, t)
		}
	}
	s.decoratePRDetail(d, root, e)
}

func (s *Epics) buildMapDetail(root queue.RootRef, epics []tickets.Epic, e tickets.Epic, now time.Time) wire.EpicDetail {
	byName := map[string]tickets.Epic{}
	for _, other := range epics {
		byName[other.Name] = other
	}
	d := wire.EpicDetail{
		Address: root.String(), Kind: wire.EpicKindMap, Summary: schema.Section(e.Body, "Destination"),
		Done: e.DoneCount(), Total: e.TotalCount(), Rows: []wire.EpicDetailRow{},
	}
	d.Sections = mapSections(e.Body)
	d.Steps = mapSteps(e, byName)
	step := queue.MapProgress(e)
	d.RingProgress = designPercent(e, step)
	d.Stats = epicStats(e, e.CompletedAt, now)
	_, hasImpl := byName[e.Name+tickets.ImplEpicSuffix]
	if hasImpl {
		d.ImplAddress = queue.RootRef{Project: root.Project, Epic: e.Name + tickets.ImplEpicSuffix}.String()
	}
	d.DesignSection = designSection(d.Address, e, step, hasImpl, designActivity{})
	current, blocked := mapTicketFlags(e)
	for _, t := range e.RunOrder() {
		status := e.RenderedStatus(t)
		row := baseRow(root, e, t, status)
		row.Current = current.DisplayNumber() != "" && t.DisplayNumber() == current.DisplayNumber()
		row.Blocked = blocked[t.DisplayNumber()]
		if status == tickets.StatusClaimed {
			row.ClaimedAt = t.ClaimedAt
		}
		if !t.ClaimedAt.IsZero() && !t.DoneAt.IsZero() {
			row.Elapsed = int(t.DoneAt.Sub(t.ClaimedAt).Seconds())
		}
		d.Rows = append(d.Rows, row)
	}
	return d
}

var htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)

// mapSections is body's sections that say something outside HTML comments.
func mapSections(body string) []wire.MapSection {
	_, sections := schema.SplitSections(body)
	var out []wire.MapSection
	for _, sec := range sections {
		if strings.TrimSpace(htmlComment.ReplaceAllString(sec.Content, "")) == "" {
			continue
		}
		// Only blank lines go: leading spaces can start a code block.
		out = append(out, wire.MapSection{Heading: sec.Name, Markdown: strings.Trim(sec.Content, "\n")})
	}
	return out
}

// pairedMap names the map of e: e itself, or the <name> map of a <name>-impl
// epic. archivedView says which side e is on; that side's map wins over the
// other's.
func pairedMap(project string, e tickets.Epic, live, archived []tickets.Epic, archivedView bool) *wire.MapRef {
	ref := func(name string, isArchived bool) *wire.MapRef {
		return &wire.MapRef{Address: queue.RootRef{Project: project, Epic: name}.String(), Archived: isArchived}
	}
	if e.IsMap {
		return ref(e.Name, archivedView)
	}
	name, ok := strings.CutSuffix(e.Name, tickets.ImplEpicSuffix)
	if !ok {
		return nil
	}
	for _, isArchived := range []bool{archivedView, !archivedView} {
		side := live
		if isArchived {
			side = archived
		}
		if epicsByName(side)[name].IsMap {
			return ref(name, isArchived)
		}
	}
	return nil
}

func (s *Epics) buildLoopDetail(root queue.RootRef, e tickets.Epic, now time.Time) wire.EpicDetail {
	d := wire.EpicDetail{
		Address: root.String(), Kind: wire.EpicKindLoop, Summary: schema.Section(e.Body, "Summary"),
		Done: e.DoneCount(), Total: e.TotalCount(), Rows: []wire.EpicDetailRow{},
		Draft: e.Status == string(schema.StatusDraft),
		// The rule readyepic.Remove applies: an epic that was ever queued never changes.
		FollowUpActions: e.ReadyFollowUps && e.QueuedAt.IsZero(),
	}
	for _, t := range e.RunOrder() {
		d.Rows = append(d.Rows, s.staticRow(root, e, t))
		if t.Status == string(schema.StatusDone) {
			d.AgentTime += t.ElapsedTime
			d.CostTotal += t.ActualCost
		}
	}
	if !e.StartedAt.IsZero() {
		end := e.CompletedAt
		if end.IsZero() {
			end = now
		}
		d.WallClock = int(end.Sub(e.StartedAt).Seconds())
	}
	d.Stats = epicStats(e, e.MergedAt, now)
	d.Stats.Friction = epicFriction(e.Friction)
	d.Stats.LinesAdded, d.Stats.LinesRemoved = e.LinesAdded, e.LinesRemoved
	return d
}

// epicStats fills the stamps both epic kinds share. end is when the lead time
// stops: the merge for a loop epic, the completion for a map epic.
func epicStats(e tickets.Epic, end, now time.Time) wire.EpicStats {
	var st wire.EpicStats
	st.TotalTokens = e.TotalTokens
	if e.TotalTokens != nil && !e.HadCodex {
		cost := e.ActualCost
		st.Cost = &cost
	}
	if !e.CreatedAt.IsZero() {
		st.LeadTimeSoFar = end.IsZero()
		if st.LeadTimeSoFar {
			end = now
		}
		lead := int(end.Sub(e.CreatedAt).Seconds())
		st.LeadTime = &lead
	}
	return st
}

func epicFriction(f *schema.FrictionSummary) *wire.EpicFriction {
	if f == nil {
		return nil
	}
	out := &wire.EpicFriction{PausesByReason: f.PausesByReason, RunEvents: f.RunEvents, PausedSecs: f.TotalPausedSecs}
	out.WebShare = stats.WebShare(f.PauseEndings)
	return out
}

// baseRow is the part of a row both epic kinds share; status is e.RenderedStatus(t).
func baseRow(root queue.RootRef, e tickets.Epic, t tickets.Ticket, status tickets.RenderedStatus) wire.EpicDetailRow {
	row := wire.EpicDetailRow{
		Address: root.TicketAddress(t.DisplayNumber()), Title: t.Title, RenderedStatus: status.Word(),
		Type: t.Type, Blockers: e.UnresolvedBlockers(t), HadCodex: t.HadCodex,
	}
	if parent, ok := e.ForkParents().Of(t); ok {
		row.Parent = root.TicketAddress(parent.DisplayNumber())
		// A held epic blocks every ticket, so the parent is not what the row waits for.
		if status == tickets.StatusBlocked && len(row.Blockers) == 0 && len(e.UnreleasedBlockers) == 0 && !e.ParentDone(t) {
			row.Blockers = []string{parent.DisplayNumber()}
		}
	}
	return row
}

// staticRow is a loop epic's row built from the ticket files alone.
func (s *Epics) staticRow(root queue.RootRef, e tickets.Epic, t tickets.Ticket) wire.EpicDetailRow {
	row := baseRow(root, e, t, e.RenderedStatus(t))
	row.Elapsed, row.Cost = t.ElapsedTime, t.ActualCost
	if t.LongTicketTurns > 0 {
		row.LongTicketTurns, row.LongTicketThreshold = t.LongTicketTurns, s.Settings.Load().LongTicketTurns
	}
	if e.ReadyFollowUps {
		for _, m := range readyepic.Members(t.Body) {
			number := m.Address[strings.LastIndex(m.Address, "/")+1:]
			row.FollowUps = append(row.FollowUps, wire.EpicFollowUp{Address: m.Address, Number: number, Title: m.Title, Decisions: m.Decisions})
		}
	}
	return row
}

// decorateRow adds the live parts to the static row of t.
func (s *Epics) decorateRow(row *wire.EpicDetailRow, root queue.RootRef, e tickets.Epic, t tickets.Ticket) {
	status := e.RenderedStatus(t)
	row.HarnessLabel = s.Harness.LabelFor(tickets.Address{Project: root.Project, Epic: root.Epic, ID: t.DisplayNumber()}, t.Agent, row.RenderedStatus)
	if at, ok := s.Runs.StartedAtOf(row.Address); ok && status == tickets.StatusClaimed {
		row.ClaimedAt = at
		row.LaunchStep = LaunchStep(s.Runs, row.Address)
		row.HolderUnreachable = s.Runs.HolderUnreachableOf(row.Address)
	}
	evs := queue.ReadLogLenient(t)
	if open := ticketlog.OpenQuestion(evs); open != nil && status == tickets.StatusPausedAnswer {
		row.Asking, row.Question = true, open.Summary
	}
	if status == tickets.StatusPausedRepair {
		row.State = fixagent.RepairState(evs, t.PausedClass())
		row.FixPrompt = fixagent.FixAgentPrompt(s.Projects.LaunchHarness(root.Project), row.Address, t)
	}
	if t.PausedClass() != "" {
		row.Reason = t.PauseReason.Label()
	}
}
