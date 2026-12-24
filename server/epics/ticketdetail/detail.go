package ticketdetail

import (
	"net/http"
	"os"
	"slices"
	"time"

	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server/epics"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// hasIterationWorktree reports whether ref, a claimed or paused ticket, has its
// iteration worktree on disk.
func hasIterationWorktree(worktreeDir func(project string) string, ref queue.TicketRef, status schema.Status) bool {
	if worktreeDir == nil {
		return false
	}
	path, ok := worktree.LiveIterationPath(worktreeDir, ref.Addr.Project, ref.Addr.Epic, ref.Ticket.Identifier, status)
	if !ok {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

// Detail serves one ticket's detail.
func (s *Details) Detail(w http.ResponseWriter, r *http.Request) {
	address := r.URL.Query().Get("address")
	// A malformed address is a ticket nobody has, the same as an unknown one.
	if _, err := tickets.ParseAddress(address, tickets.AddressContext{}); err != nil {
		http.Error(w, "no ticket "+address, http.StatusNotFound)
		return
	}
	ref, ok, err := s.Writer.FindTicket(address)
	switch {
	case err != nil:
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	case !ok:
		http.Error(w, "no ticket "+r.URL.Query().Get("address"), http.StatusNotFound)
		return
	}
	d, err := s.TicketDetail(ref)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	wire.WriteJSON(w, d)
}

// TicketDetail builds ref's detail payload.
func (s *Details) TicketDetail(ref queue.TicketRef) (wire.TicketDetail, error) {
	t, err := schema.ParseTicket(ref.Ticket.Path)
	if err != nil {
		return brokenDetail(ref, err), nil
	}
	evs, err := ticketlog.ReadLog(ref.Ticket.Path)
	if err != nil {
		return wire.TicketDetail{}, err
	}
	d := newTicketDetail(ref)
	fillHeader(&d, ref, t)
	if t.Type == schema.TypeJudge && s.JudgeFollowUp != nil {
		d.FollowUp = s.JudgeFollowUp(ref.Addr.String())
	}
	if t.Status == schema.StatusClaimed {
		d.WaitingLabel = s.CheckWaitingLabel(ref.Addr.String())
	}
	if t.LongTicketTurns > 0 {
		d.LongTicketTurns, d.LongTicketThreshold = t.LongTicketTurns, s.Settings.Load().LongTicketTurns
	}
	if !ref.Epic.IsMap {
		d.Stats = s.detailStats(ref)
		_, d.HasScreen = s.Screens.TicketPtyDir(ref.Addr)
		var writtenAt time.Time
		if t.Status == schema.StatusCancelled {
			writtenAt = ticketWrittenAt(ref.Ticket.Path)
		}
		if d.Runs, err = s.ticketRuns(ref, t, evs, writtenAt); err != nil {
			return wire.TicketDetail{}, err
		}
	}
	projEpics, err := s.Projects.Epics(ref.Addr.Project)
	if err != nil {
		return wire.TicketDetail{}, err
	}
	d.Related = relatedTickets(ref, projEpics)
	d.HasWorktree = hasIterationWorktree(s.WorktreeDir, ref, t.Status)
	if t.Status == schema.StatusDone && !ref.Ticket.Commitless {
		s.Epics.FillViewDiff(&d.ViewDiff, ref.Addr.Project, projEpics, ref.Epic)
	}
	d.State = detailState(evs, t)
	rounds := ticketlog.Rounds(evs)
	// An aged-out one-off and a followed address are read-only.
	if !ref.AgedOut && ref.WriteRefusal == "" {
		d.Cancellable = cancellable(ref, t)
		if err := s.fillActions(&d, ref, t, evs, rounds); err != nil {
			return wire.TicketDetail{}, err
		}
	}
	d.ActionInfo = epics.ActionInfo(d.Actions)
	d.RunFinishing = s.runFinishing(ref.Addr.String(), t)
	if len(rounds) == 0 {
		return d, nil
	}
	last := &rounds[len(rounds)-1]
	for _, r := range rounds[:len(rounds)-1] {
		d.Rounds = append(d.Rounds, detailRound(r, false))
	}
	latest := detailRound(*last, true)
	latest.Pictures = chat.ComparePictures(d.Address, last.Question.Pictures)
	if at := ticketlog.LastPrompt(evs, last.Question.Seq); !at.IsZero() && last.End == nil {
		latest.PromptedAt = &at
		latest.Prompt = "Prompt sent to the running agent at " + at.Local().Format("15:04")
		d.AgentRunning = s.PromptsOnRetry != nil && s.PromptsOnRetry(ref.Addr.String())
	}
	d.Latest = &latest
	d.Answered = t.Status == schema.StatusOpen && latest.Outcome == wire.RoundAnswered
	d.Chat = roundChat(latest)
	if t.PausedClass() == schema.PauseClassAnswer && t.PauseReason == schema.PauseAmbiguousBase {
		d.Bases = s.AmbiguousBlockers(ref.Addr)
	}
	return d, nil
}

// cancellable is whether the web may cancel a writable ticket: a One-off that
// has not ended. A paused Judge offers Retry only.
func cancellable(ref queue.TicketRef, t schema.Ticket) bool {
	return ref.Addr.Epic == queue.OneOffsEpic &&
		t.Status != schema.StatusDone && t.Status != schema.StatusCancelled &&
		t.JudgeRefusal("") == ""
}

// fillActions sets what a person may act on: the cards, the recommendation and
// the actions.
func (s *Details) fillActions(d *wire.TicketDetail, ref queue.TicketRef, t schema.Ticket, evs []ticketlog.LogEvent, rounds []ticketlog.PauseRound) (err error) {
	// A blocked-pane pause keeps its agent's prompt, and Approve ends that pause.
	// An open question's live agent can also be blocked at a prompt.
	if t.Status == schema.StatusClaimed || t.PauseReason == schema.PauseBlockedPane || ticketlog.OpenQuestion(evs) != nil {
		if d.Permission, err = s.Epics.PermissionCard(ref.Addr); err != nil {
			return err
		}
	}
	if t.PauseReason == schema.PauseBackgroundTaskGate {
		if d.Task, err = s.TaskCard(ref.Addr.String()); err != nil {
			return err
		}
	}
	if rec := ticketlog.RecommendationOf(evs); rec != nil && t.PausedClass() != "" {
		d.Recommendation = &wire.DetailRecommendation{Verb: rec.Choice, Diagnosis: rec.Text}
	}
	d.Actions, err = s.DetailFor(ref.Addr.String(), t, rounds, d.Permission)
	return err
}

// DetailFor is what a person may do with a parsed ticket now, given its pause
// rounds. The ticket detail and ticketRecommend both read their actions from here.
func (s *Details) DetailFor(addr string, t schema.Ticket, rounds []ticketlog.PauseRound, card *wire.PermissionCard) ([]string, error) {
	// A cancelled Judge is not paused, so the pause table below offers it nothing.
	if t.Type == schema.TypeJudge && t.Status == schema.StatusCancelled {
		ok, err := s.JudgeRetryable(addr)
		if err != nil || !ok {
			return []string{}, err
		}
		return []string{wire.ActionRetry}, nil
	}
	var last *ticketlog.PauseRound
	if len(rounds) > 0 {
		last = &rounds[len(rounds)-1]
	}
	gone := false
	var task BackgroundTask
	if t.PausedClass() != "" {
		var err error
		if gone, err = s.AgentGone(addr); err != nil {
			return nil, err
		}
		if t.PauseReason == schema.PauseBackgroundTaskGate {
			if task, err = s.LiveTask(addr); err != nil {
				return nil, err
			}
		}
	}
	return detailActions(t, last, gone, s.Runs.Has(addr), task, card), nil
}

// runFinishing reports whether t is paused with its run still tracked, so
// verbs that need an untracked run are withheld until it settles.
func (s *Details) runFinishing(addr string, t schema.Ticket) bool {
	if t.PausedClass() == "" || !s.Runs.Has(addr) {
		return false
	}
	row, ok := t.PauseRow()
	return ok && slices.ContainsFunc(row.Verbs, t.EffectiveReason().VerbNeedsUntrackedRun)
}

// brokenDetail is the small payload of a file that fails to parse: nothing the
// body or the log could add.
func brokenDetail(ref queue.TicketRef, parseErr error) wire.TicketDetail {
	d := newTicketDetail(ref)
	d.Status = tickets.StatusError.Word()
	d.ErrorReason = "ticket file format is invalid"
	d.ParseError = parseErr.Error()
	d.Path = ref.Ticket.Path
	return d
}

// newTicketDetail is the payload every ticket starts from: what the address
// alone gives, with every list empty rather than null.
func newTicketDetail(ref queue.TicketRef) wire.TicketDetail {
	return wire.TicketDetail{
		Address: ref.Addr.String(), Title: ref.Ticket.Title, Epic: queue.RootOf(ref.Addr).String(), MapEpic: ref.Epic.IsMap,
		Related: []wire.RelatedTicket{}, Rounds: []wire.DetailRound{}, Chat: []wire.ChatMessage{}, Actions: []string{}, Runs: []wire.DetailRun{},
	}
}

// storedStatus is t's status in the old stored spelling: a paused ticket is
// asking or stuck by class. The web API and pause events keep
// those labels until the events are renamed.
func storedStatus(t schema.Ticket) schema.Status {
	if t.Status == schema.StatusPaused {
		return t.PausedClass().LegacyStatus()
	}
	return t.Status
}

// detailState is the token the detail page carries. A paused ticket's token
// names its latest round of any kind, so repair and manual pauses have one.
func detailState(evs []ticketlog.LogEvent, t schema.Ticket) string {
	rounds := ticketlog.Rounds(evs)
	if t.PausedClass() != "" {
		rounds = ticketlog.AllRounds(evs)
	}
	if len(rounds) == 0 {
		return ""
	}
	return queue.AnswerState(rounds[len(rounds)-1].Question, t.PausedClass())
}

// fillHeader sets the fields of a ticket that parsed: its status, pause, body
// and, for an Error ticket, the reason.
func fillHeader(d *wire.TicketDetail, ref queue.TicketRef, t schema.Ticket) {
	d.Status = string(storedStatus(t))
	d.PauseReason = string(t.PauseReason)
	d.PauseLabel = t.PauseReason.Label()
	if t.PauseReason == schema.PauseModelMismatch {
		d.ModelRan, d.ModelExpected = t.ModelRan, t.ModelExpected
	}
	d.Type = ref.Ticket.Type
	d.Body = ref.Ticket.Body
	d.LatestSummary = latestSummary(ref.Ticket.Body)
	if ref.Epic.RenderedStatus(ref.Ticket) == tickets.StatusError {
		d.Status = tickets.StatusError.Word()
		d.ErrorReason = ticketlog.PauseDetail(ref.Epic, ref.Ticket)
		d.Path = ref.Ticket.Path
	}
	if t.PausedClass() != "" {
		d.PauseText = schema.Section(ref.Ticket.Body, "Paused")
	}
}

// latestSummary picks the newest gx entry and the newest other entry; nil when
// the body has no entries.
func latestSummary(body string) *wire.LatestSummary {
	var out wire.LatestSummary
	for _, s := range schema.ParseIterationSummaries(body) {
		e := &wire.SummaryEntry{
			SessionID: s.SessionID, Time: s.Time.UTC().Format(time.RFC3339), Label: s.Label,
			Did: s.Did, WentWrong: s.WentWrong, Decisions: s.Decisions, Left: s.Left,
			Overrun: s.Overrun,
		}
		if s.Label == "gx" {
			out.Gx = e
		} else {
			out.Agent = e
		}
	}
	if out.Agent == nil && out.Gx == nil {
		return nil
	}
	return &out
}

// detailActions is what a person may do with the ticket right now. Approve
// joins when the permission card can be approved from here.
func detailActions(t schema.Ticket, latest *ticketlog.PauseRound, agentGone, tracked bool, task BackgroundTask, card *wire.PermissionCard) []string {
	actions := []string{}
	// A paused Judge's row is its whole list: no card or merge joins it.
	judge := t.JudgeRefusal("") != ""
	if !judge && card != nil && card.RequestID != "" {
		actions = append(actions, wire.ActionApprove)
	}
	if !judge && t.FinishedCommitless() {
		actions = append(actions, wire.ActionMerge)
	}
	if t.PausedClass() == "" {
		return actions
	}
	row, ok := t.PauseRow()
	if !ok {
		return actions
	}
	approvable := len(actions) > 0
	for _, v := range row.Verbs {
		switch {
		case tracked && t.EffectiveReason().VerbNeedsUntrackedRun(v):
		case v == schema.VerbAllowDeny:
			// Approve is added above, from the live card.
		case v == schema.VerbAnswer && (latest == nil || latest.End != nil):
		case v == schema.VerbResume && t.PauseReason == schema.PauseSelfReported && !agentGone:
		case v == schema.VerbKeepWaiting && !task.Live:
		case v == schema.VerbStopTask && !(task.Live && task.Stoppable):
		case v == schema.VerbRetry && t.PauseReason == schema.PauseBlockedPane && approvable:
		default:
			actions = append(actions, v.Word())
		}
	}
	return actions
}

// detailRound reads a round's question leniently: a bad block is free text.
func detailRound(r ticketlog.PauseRound, full bool) wire.DetailRound {
	out := wire.DetailRound{Seq: r.Question.Seq, By: r.Question.By, Summary: r.Question.Summary, Outcome: wire.RoundOpen}
	if r.End != nil {
		out.Outcome = wire.RoundClosed
		if r.End.Type == ticketlog.EventPauseAnswer {
			out.Outcome = wire.RoundAnswered
		}
	}
	if !full {
		return out
	}
	q := ticketlog.QuestionOfEvent(r.Question)
	out.Kind, out.Text, out.Block, out.Handoff = q.Kind, q.Detail, r.Question.Block, q.Handoff
	out.Recommended, out.Yes, out.No = q.Recommended, q.Yes, q.No
	for _, o := range q.Options {
		out.Options = append(out.Options, wire.DetailOption{ID: o.ID, Label: o.Label, Consequence: o.Consequence})
	}
	for _, l := range q.Links {
		out.Links = append(out.Links, wire.QuestionLink{Label: l.Label, URL: l.URL})
	}
	if r.End == nil {
		return out
	}
	if r.End.Type == ticketlog.EventPauseAnswer {
		out.Answer = &wire.DetailAnswer{Source: r.End.Source, Choice: r.End.Choice, Text: r.End.Text, Note: r.End.Note, How: r.End.How}
		if r.End.Huh {
			// A choice question's Huh? logs no text; the history shows what the agent heard.
			out.Answer.Text = wire.HuhMessage
		}
	} else {
		out.ClosedReason = r.End.Reason
	}
	return out
}

// roundChat is the round as a conversation: the question, then the reply.
func roundChat(r wire.DetailRound) []wire.ChatMessage {
	msgs := []wire.ChatMessage{{From: r.By, Text: r.Summary}}
	if r.Answer != nil {
		reply := r.Answer.Choice
		if reply == "" {
			reply = r.Answer.Text
		}
		if reply == "" {
			reply = wire.NoOptionPicked
		}
		msgs = append(msgs, wire.ChatMessage{From: r.Answer.Source, Text: reply})
	}
	return msgs
}
