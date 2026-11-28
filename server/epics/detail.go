package epics

import (
	"net/http"
	"os"
	"slices"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server/queue"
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

// resumeBesideAnswerLabel names Resume when the person could answer instead.
const resumeBesideAnswerLabel = "Resume without answering"

// actionInfo looks up each action's label and tooltip.
func actionInfo(actions []string) map[string]wire.ActionInfo {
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

const permissionHint = "gx cannot approve this prompt."

// Detail serves one ticket's detail.
func (s *Epics) Detail(w http.ResponseWriter, r *http.Request) {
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
func (s *Epics) TicketDetail(ref queue.TicketRef) (wire.TicketDetail, error) {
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
	if t.Status == schema.StatusClaimed {
		d.WaitingLabel = s.CheckWaitingLabel(ref.Addr.String())
	}
	if t.LongTicketTurns > 0 {
		d.LongTicketTurns, d.LongTicketThreshold = t.LongTicketTurns, s.Settings.Load().LongTicketTurns
	}
	if !ref.Epic.IsMap {
		d.Stats = s.detailStats(ref)
		_, d.HasScreen = s.Chat.TicketPtyDir(ref.Addr)
		var writtenAt time.Time
		if t.Status == schema.StatusCancelled {
			writtenAt = ticketWrittenAt(ref.Ticket.Path)
		}
		if d.Runs, err = s.ticketRuns(ref, t, evs, writtenAt); err != nil {
			return wire.TicketDetail{}, err
		}
	}
	epics, err := s.Projects.Epics(ref.Addr.Project)
	if err != nil {
		return wire.TicketDetail{}, err
	}
	d.Related = relatedTickets(ref, epics)
	d.HasWorktree = hasIterationWorktree(s.WorktreeDir, ref, t.Status)
	if t.Status == schema.StatusDone && !ref.Ticket.Commitless {
		applyViewDiff(&d.ViewDiff, s.viewDiffOf(ref.Addr.Project, epics, ref.Epic))
	}
	// A blocked-pane pause keeps its agent's prompt, and Approve ends that pause.
	// An open question's live agent can also be blocked at a prompt.
	if t.Status == schema.StatusClaimed || t.PauseReason == schema.PauseBlockedPane || ticketlog.OpenQuestion(evs) != nil {
		if d.Permission, err = s.PermissionCard(ref.Addr); err != nil {
			return wire.TicketDetail{}, err
		}
	}
	if t.PauseReason == schema.PauseBackgroundTaskGate {
		if d.Task, err = s.TaskCard(ref.Addr.String()); err != nil {
			return wire.TicketDetail{}, err
		}
	}
	d.State = detailState(evs, t)
	if rec := ticketlog.RecommendationOf(evs); rec != nil && t.PausedClass() != "" {
		d.Recommendation = &wire.DetailRecommendation{Verb: rec.Choice, Diagnosis: rec.Text}
	}
	rounds := ticketlog.Rounds(evs)
	if d.Actions, err = s.DetailFor(ref.Addr.String(), t, rounds, d.Permission); err != nil {
		return wire.TicketDetail{}, err
	}
	d.ActionInfo = actionInfo(d.Actions)
	d.RunFinishing = s.runFinishing(ref.Addr.String(), t)
	if len(rounds) == 0 {
		return d, nil
	}
	last := &rounds[len(rounds)-1]
	for _, r := range rounds[:len(rounds)-1] {
		d.Rounds = append(d.Rounds, detailRound(r, false))
	}
	latest := detailRound(*last, true)
	if at := ticketlog.LastPrompt(evs, last.Question.Seq); !at.IsZero() && last.End == nil {
		latest.PromptedAt = &at
		latest.Prompt = "Prompt sent to the running agent at " + at.Local().Format("15:04")
	}
	d.Latest = &latest
	d.Answered = t.Status == schema.StatusOpen && latest.Outcome == wire.RoundAnswered
	d.Chat = roundChat(latest)
	if t.PausedClass() == schema.PauseClassAnswer && t.PauseReason == schema.PauseAmbiguousBase {
		d.Bases = s.AmbiguousBlockers(ref.Addr)
	}
	return d, nil
}

// DetailFor is what a person may do with a parsed ticket now, given its pause
// rounds. The ticket detail and ticketRecommend both read their actions from here.
func (s *Epics) DetailFor(addr string, t schema.Ticket, rounds []ticketlog.PauseRound, card *wire.PermissionCard) ([]string, error) {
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

// BackgroundTask is a fresh read of the live-task signal of a ticket's agent.
// Stoppable is set for an agent whose task gx can stop (Claude only).
type BackgroundTask struct {
	Live, Stoppable bool
}

// runFinishing reports whether t is paused with its run still tracked, so
// verbs that need an untracked run are withheld until it settles.
func (s *Epics) runFinishing(addr string, t schema.Ticket) bool {
	if t.PausedClass() == "" || !s.Runs.Has(addr) {
		return false
	}
	row, ok := t.EffectiveReason().Row()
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

// PermissionCard is the pending prompt of addr's live agent, or nil. It reads
// the runner's status, so it runs only when a detail or a snapshot is built.
// A prompt the web cannot approve (an unnamed dialog, a tool that needs a
// real answer) gets a card with a hint and no request ID. A Codex prompt gets
// neither: the web offers only the screen, where the person answers it.
func (s *Epics) PermissionCard(addr tickets.Address) (*wire.PermissionCard, error) {
	runner, sess, ok, err := s.Harness.LiveSession(addr)
	if err != nil || !ok {
		return nil, err
	}
	st, err := runner.Status(sess)
	if err != nil || st.State != agentrunner.StateBlocked {
		return nil, nil
	}
	p := st.Pending
	card := &wire.PermissionCard{Description: st.BlockedReason}
	if p != nil {
		card = &wire.PermissionCard{RequestID: p.ID, Tool: p.Tool, Input: string(p.Input), Description: p.Description}
	}
	switch {
	case s.Harness.AgentOf(addr) == agent.AgentCodex:
		card.RequestID = ""
	case p == nil || p.NotApprovable:
		card.RequestID, card.Hint = "", permissionHint
	}
	return card, nil
}

// detailActions is what a person may do with the ticket right now. Approve
// joins when the permission card can be approved from here.
func detailActions(t schema.Ticket, latest *ticketlog.PauseRound, agentGone, tracked bool, task BackgroundTask, card *wire.PermissionCard) []string {
	actions := []string{}
	if card != nil && card.RequestID != "" {
		actions = append(actions, wire.ActionApprove)
	}
	if t.FinishedCommitless() {
		actions = append(actions, wire.ActionMerge)
	}
	if t.PausedClass() == "" {
		return actions
	}
	row, ok := t.EffectiveReason().Row()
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
