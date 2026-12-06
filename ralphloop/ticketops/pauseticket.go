package ticketops

import (
	"errors"
	"fmt"
	"log"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// PauseRequest describes one pause outcome. Kind is mandatory: every pause event
// carries the failure fields (kind, address, reason) so a catalog can match it.
type PauseRequest struct {
	ScratchDir string
	EpicName   string
	Ticket     string // identifier
	Path       string // ticket file
	Type       events.Type
	Kind       events.Kind
	Reason     string
	// Repair is rendered into the ticket's "## Needs Repair" section.
	Repair schema.FaultState
	// Event carries optional agent context (runner, label, pane, session, cwd) merged
	// into the appended event; pause overwrites its type, ticket, kind and reason.
	Event runlog.Event
	// AlreadyDone skips the ticket write of a manual-merge whose ticket was
	// already done.
	AlreadyDone bool
	// RepauseDone lets a paused (repair) pause overwrite a done ticket, for the one
	// caller whose finding is that the done itself is false (its commits never
	// merged). Every other pause on a done ticket is refused.
	RepauseDone bool
	// ReasonIsHeadline makes Reason the question's summary, for a reason that is
	// gx's own text for a person and not a prompt in the pane.
	ReasonIsHeadline bool
}

// gxQuestions is the fixed wording of the pauses gx itself asks about. Other
// kinds carry the agent's own question or are not questions.
var gxQuestions = map[events.Kind]string{
	events.ZeroCommit:         "The agent finished with no commits. Adopt it as done, or reopen the ticket?",
	events.StrandedCommits:    "The agent stopped with commits that never merged. Reopen the ticket to retry?",
	events.BackgroundTaskGate: "The agent ended its turn with a background task still running. Reopen the ticket?",
	events.AmbiguousBase:      "Several blockers have different branches. Pick the base branch.",
	// The blocked-pane reason names the prompt and every way to answer, which
	// outgrows a summary; it goes in the question's text.
	events.BlockedPane: "The agent is blocked on a prompt gx did not send.",
}

var (
	errQuestionOpen = errors.New("open question")
	errQuestionGone = errors.New("question no longer open")
)

// logGxQuestion writes the by-gx pause.question for kind before the status
// flips. A ticket that already has an open question keeps it. A blocked pane's
// question lives only in the pane, so its summary is the pause reason.
func logGxQuestion(ticketPath string, kind events.Kind, reason string, reasonIsHeadline bool) error {
	summary, ok := gxQuestions[kind]
	if !ok {
		return nil
	}
	if reasonIsHeadline && reason != "" {
		summary = reason
	}
	text := summary
	if reason != "" && reason != summary {
		// The fixed wording carries no detail; the reason (e.g. the dirty file) does.
		text += "\n\n" + reason
	}
	ev := ticketlog.LogEvent{
		Type:      ticketlog.EventPauseQuestion,
		By:        "gx",
		PauseKind: string(kind),
		Summary:   summary,
		Text:      text,
	}
	_, err := ticketlog.AppendLogIf(ticketPath, ev, func(evs []ticketlog.LogEvent) error {
		if ticketlog.OpenQuestion(evs) != nil {
			return errQuestionOpen
		}
		return nil
	})
	if errors.Is(err, errQuestionOpen) {
		return nil
	}
	return err
}

// Reasons a pause.closed names: what ended the question without an answer.
const (
	CloseBudgetKilled  = "budget-killed"
	CloseProcessStorm  = "process-storm"
	CloseModelMismatch = "model-mismatch"
	CloseOverdue       = "overdue"
	CloseRelaunch      = "relaunch"
	CloseResumed       = "resumed"
)

// CloseOpenQuestion writes pause.closed with reason for the ticket's open
// question, so the log ends it before the status moves on. A ticket without an
// open question is left alone.
func CloseOpenQuestion(ticketPath, reason string) error {
	evs, err := ticketlog.ReadLog(ticketPath)
	if err != nil {
		return err
	}
	q := ticketlog.OpenQuestion(evs)
	if q == nil {
		return nil
	}
	// The guard re-checks under the ticket lock: an answer may have merged since the read.
	_, err = ticketlog.AppendLogIf(ticketPath, ticketlog.LogEvent{
		Type: ticketlog.EventPauseClosed, Question: q.Seq, Reason: reason,
	}, func(evs []ticketlog.LogEvent) error {
		if cur := ticketlog.OpenQuestion(evs); cur == nil || cur.Seq != q.Seq {
			return errQuestionGone
		}
		return nil
	})
	if errors.Is(err, errQuestionGone) {
		return nil
	}
	return err
}

// isPauseType reports whether t is an event type a pause writes for a person to
// act on (as opposed to manual-merge).
func isPauseType(t events.Type) bool {
	return t == events.Paused
}

// PauseStatus is the paused (answer) / paused (repair) label that notifications still
// show for a pause of this kind.
func PauseStatus(k events.Kind) string {
	if k.AwaitsAnswer() {
		return string(schema.StatusLegacyAnswer)
	}
	return string(schema.StatusLegacyRepair)
}

// RecordManualMerge writes done through the pause path and appends the one
// manual-merge event. Only the ticket write's error is returned, matching PauseTicket.
func RecordManualMerge(scratchDir, epicName, ticket, path string, alreadyDone bool, ev runlog.Event) error {
	_, err := PauseTicket(runlog.NoopEventSink{}, PauseRequest{
		ScratchDir: scratchDir, EpicName: epicName, Ticket: ticket, Path: path,
		Type: events.ManualMerge, Reason: ev.Reason, AlreadyDone: alreadyDone, Event: ev,
	})
	if err != nil {
		return err
	}
	// After the pause path, so the manual-merge event is in the summary.
	return StampFriction(scratchDir, epicName, ticket, path)
}

// Pause pauses the ticket through the pause path: one status write, one event and
// no live notification. The event type and the reason stub come from the kind.
// A blank reason is refused before anything is written. ev carries the run's
// agent context onto the event, as PauseRequest.Event does.
func Pause(scratchDir, epicName, ticket, path string, kind events.Kind, reason string, ev runlog.Event) error {
	return pause(scratchDir, epicName, ticket, path, kind, reason, ev, false)
}

// PauseWithHeadline is Pause for a reason that is gx's own text for a person:
// the question's summary is that reason, not the fixed wording of its kind.
func PauseWithHeadline(scratchDir, epicName, ticket, path string, kind events.Kind, reason string, ev runlog.Event) error {
	return pause(scratchDir, epicName, ticket, path, kind, reason, ev, true)
}

func pause(scratchDir, epicName, ticket, path string, kind events.Kind, reason string, ev runlog.Event, reasonIsHeadline bool) error {
	_, err := PauseTicket(runlog.NoopEventSink{}, PauseRequest{
		ScratchDir: scratchDir, EpicName: epicName, Ticket: ticket, Path: path,
		Type: events.Paused, Kind: kind, Reason: reason, Event: ev,
		ReasonIsHeadline: reasonIsHeadline,
	})
	return err
}

// PauseTicket is the single PauseTicket path: it writes the ticket, appends exactly one
// event and notifies. Every status writer is routed here:
// paused (repair), paused (answer) and the CLI merge's done write.
//
// A failed ticket write is folded into the notified/logged reason so the event
// and notification still fire — a silent PauseTicket is the bug this exists to
// remove — and is also returned, for callers whose flow must not continue past
// an unwritten PauseTicket.
func PauseTicket(sink runlog.EventSink, req PauseRequest) (reason string, writeErr error) {
	reason = req.Reason
	switch {
	case req.Type == events.Paused && !req.Kind.AwaitsAnswer():
		writeErr = markRepairWithReason(req.Path, reason, schema.PauseKind(req.Kind), req.Repair, req.RepauseDone)
	case req.Type == events.Paused:
		if err := logGxQuestion(req.Path, req.Kind, reason, req.ReasonIsHeadline); err != nil {
			// A silent pause is the bug this path exists to remove: pause anyway.
			reason = fmt.Sprintf("%s (also failed logging question: %v)", reason, err)
		}
		writeErr = markAsking(req.Path, schema.PauseKind(req.Kind))
	case req.Type == events.ManualMerge:
		if !req.AlreadyDone {
			writeErr = MarkDone(req.Path)
		}
	default:
		writeErr = fmt.Errorf("pause: unsupported type %q", req.Type)
	}
	// A pause event on a done ticket would mislead recovery, which reads the
	// latest pause reason from the run log.
	if errors.Is(writeErr, ErrPauseDone) {
		log.Printf("ralphloop: refused %s pause of %s/%s (%s): ticket is done", req.Type, req.EpicName, req.Ticket, req.Kind)
		return reason, writeErr
	}
	if writeErr != nil {
		reason = fmt.Sprintf("%s (also failed marking %s: %v)", reason, req.Type, writeErr)
	}
	if req.Type == events.Paused && !req.Kind.AwaitsAnswer() && writeErr == nil {
		if _, err := ticketlog.AppendLog(req.Path, ticketlog.LogEvent{
			Type: ticketlog.EventPauseRepair, By: "gx", PauseKind: string(req.Kind), Reason: reason,
		}); err != nil {
			reason = fmt.Sprintf("%s (also failed logging repair round: %v)", reason, err)
		}
	}
	ev := req.Event
	ev.Type, ev.Ticket, ev.Kind, ev.Reason = string(req.Type), req.Ticket, string(req.Kind), reason
	if err := runlog.AppendEvent(req.ScratchDir, req.EpicName, ev); err != nil {
		reason = fmt.Sprintf("%s (also failed logging event: %v)", reason, err)
	}
	if req.Type == events.ManualMerge {
		return reason, writeErr // a merge needs no human
	}
	sink.TicketNeedsHuman(req.Ticket, req.EpicName, PauseStatus(req.Kind), req.Kind, reason)
	return reason, writeErr
}
