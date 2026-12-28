package apiclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/mockapprove"
	"github.com/elentok/gx/server/wire/mockreview"
	"github.com/elentok/gx/server/wire/ops"
)

// Tickets is the sub-client for ticket, epic and live-agent writes. It shares
// Client's transport.
type Tickets struct {
	t *transport
}

// SlicesOrder sets the order of a Design's Slices to epics.
func (s *Tickets) SlicesOrder(ctx context.Context, design string, epics []string) (wire.QueueResult, error) {
	var res wire.QueueResult
	err := s.t.post(ctx, "/v1/epics/slices-order", ops.SliceOrderRequest{Design: design, Epics: epics}, &res)
	return res, err
}

// Pause pauses a ticket with a required one-line reason.
func (s *Tickets) Pause(ctx context.Context, address, reason string) (wire.QueueResult, error) {
	return s.t.queueWriteTo(ctx, "/v1/tickets/pause", wire.QueueRequest{Address: address, PauseReason: reason})
}

// Unmute clears a ticket's mutes and reopens it if it was paused for repair.
func (s *Tickets) Unmute(ctx context.Context, address string) (wire.QueueResult, error) {
	return s.t.queueWriteTo(ctx, "/v1/tickets/unmute", wire.QueueRequest{Address: address})
}

// Cancel cancels a ticket and its non-terminal fork descendants; stop
// lets it stop a live pane first.
func (s *Tickets) Cancel(ctx context.Context, address string, stop bool) (wire.QueueResult, error) {
	return s.t.queueWriteTo(ctx, "/v1/tickets/cancel", wire.QueueRequest{Address: address, Stop: stop})
}

// Approve runs the ticket's latest recovery proposal.
func (s *Tickets) Approve(ctx context.Context, address string) (wire.QueueResult, error) {
	return s.t.queueWriteTo(ctx, "/v1/tickets/approve", wire.QueueRequest{Address: address})
}

// KeepWaiting puts a background-task-gate pause's live run back in the finish
// wait for another cap.
func (s *Tickets) KeepWaiting(ctx context.Context, address string) (wire.QueueResult, error) {
	return s.t.queueWriteTo(ctx, "/v1/tickets/keep-waiting", wire.QueueRequest{Address: address})
}

// StopTask ends the background task a background-task-gate pause waits on.
func (s *Tickets) StopTask(ctx context.Context, address string) (wire.QueueResult, error) {
	return s.t.queueWriteTo(ctx, "/v1/tickets/stop-task", wire.QueueRequest{Address: address})
}

// Retry starts a fresh agent on a ticket's branch, keeping its commits;
// stop lets it stop a working leftover pane first.
func (s *Tickets) Retry(ctx context.Context, address string, stop bool) (wire.QueueResult, error) {
	return s.t.queueWriteTo(ctx, "/v1/tickets/retry", wire.QueueRequest{Address: address, Stop: stop})
}

// Relaunch is the old name of Retry.
func (s *Tickets) Relaunch(ctx context.Context, address string, stop bool) (wire.QueueResult, error) {
	return s.Retry(ctx, address, stop)
}

// EpicMerge triggers a manual merge of an epic address: a direct land
// (Merged) or a forked merge ticket (MergeTicket).
func (s *Tickets) EpicMerge(ctx context.Context, address string) (wire.QueueResult, error) {
	return s.t.queueWriteTo(ctx, "/v1/epics/merge", wire.QueueRequest{Address: address})
}

// EpicCreatePR opens the pull request of a complete epic now.
func (s *Tickets) EpicCreatePR(ctx context.Context, address string) (wire.QueueResult, error) {
	return s.t.queueWriteTo(ctx, "/v1/epics/create-pr", wire.QueueRequest{Address: address})
}

// EpicAttachPR links a hand-opened PR to an epic. A non-empty state refuses the
// write when the epic has moved on from it; confirm accepts an already merged PR.
func (s *Tickets) EpicAttachPR(ctx context.Context, address, state string, confirm bool) (wire.QueueResult, error) {
	return s.t.queueWriteTo(ctx, "/v1/epics/attach-pr", wire.QueueRequest{Address: address, State: state, Confirm: confirm})
}

// EpicTryAgain ends a "CI failing" or "PR text failed" pause and reruns the failed step.
func (s *Tickets) EpicTryAgain(ctx context.Context, address string) (wire.QueueResult, error) {
	return s.t.queueWriteTo(ctx, "/v1/epics/try-again", wire.QueueRequest{Address: address})
}

// EpicMarkSeen records that a person has seen an epic card's current state,
// which clears its Unread mark.
func (s *Tickets) EpicMarkSeen(ctx context.Context, address string) (struct{}, error) {
	var res struct{}
	err := s.t.post(ctx, "/v1/epics/mark-seen", wire.EpicSeenRequest{Address: address}, &res)
	return res, err
}

// EpicBlocker adds (or, with remove, drops) one blocker epic on an epic's own
// blocked_by. A refusal comes back as a result, not an error.
func (s *Tickets) EpicBlocker(ctx context.Context, address, blocker string, remove bool) (wire.EpicBlockerResult, error) {
	var res wire.EpicBlockerResult
	err := s.t.post(ctx, "/v1/epics/blocker", wire.EpicBlockerRequest{Address: address, Blocker: blocker, Remove: remove}, &res)
	return res, err
}

// EpicMarkMerged records a merge done outside gx on an epic.
func (s *Tickets) EpicMarkMerged(ctx context.Context, address string) (wire.QueueResult, error) {
	return s.t.queueWriteTo(ctx, "/v1/epics/mark-merged", wire.QueueRequest{Address: address})
}

// EpicStopOpeningPR ends an epic's failing PR open.
func (s *Tickets) EpicStopOpeningPR(ctx context.Context, address string) (wire.QueueResult, error) {
	return s.t.queueWriteTo(ctx, "/v1/epics/stop-opening-pr", wire.QueueRequest{Address: address})
}

// EpicStashMerge is "Stash, merge and restore" for an epic paused on a dirty
// trunk: the target is fast-forwarded and the uncommitted files come back with
// conflict markers, behind a trunk-conflict ticket (TrunkConflict).
func (s *Tickets) EpicStashMerge(ctx context.Context, address string) (wire.QueueResult, error) {
	return s.t.queueWriteTo(ctx, "/v1/epics/stash-merge", wire.QueueRequest{Address: address})
}

// Ask records an agent's question (a "## Question" + "## Handoff" body)
// on a ticket and pauses it asking.
func (s *Tickets) Ask(ctx context.Context, address, body string) (wire.QueueResult, error) {
	return s.t.queueWriteTo(ctx, "/v1/tickets/ask", wire.QueueRequest{Address: address, Text: body})
}

// Block reports that the ticket at on blocks the claimed ticket at address.
func (s *Tickets) Block(ctx context.Context, address, on string) (wire.QueueResult, error) {
	return s.t.queueWriteTo(ctx, "/v1/tickets/block", wire.QueueRequest{Address: address, On: on})
}

// MockApprove approves one known difference of a mock state on the ticket at
// req.Address. A refusal comes back as a result, not an error.
func (s *Tickets) MockApprove(ctx context.Context, req mockapprove.Request) (wire.QueueResult, error) {
	var res wire.QueueResult
	err := s.t.post(ctx, "/v1/tickets/mock-approve", req, &res)
	return res, err
}

// Recommend stores an investigate agent's diagnosis and recommended verb
// on the paused ticket it investigates.
func (s *Tickets) Recommend(ctx context.Context, address, verb, diagnosis string) (wire.QueueResult, error) {
	return s.t.queueWriteTo(ctx, "/v1/tickets/recommend", wire.QueueRequest{Address: address, Verb: verb, Text: diagnosis})
}

// Nudge types text into the live pane of a ticket's iteration.
func (s *Tickets) Nudge(ctx context.Context, address, text string) (wire.QueueResult, error) {
	return s.t.queueWriteTo(ctx, "/v1/tickets/nudge", wire.QueueRequest{Address: address, Text: text})
}

// Answer delivers a person's reply to the live agent that asked. The
// request carries the address, the state token, the choice or free text, a note
// and the source.
func (s *Tickets) Answer(ctx context.Context, req wire.QueueRequest) (wire.QueueResult, error) {
	return s.t.queueWriteTo(ctx, "/v1/tickets/answer", req)
}

// AgentPrompt sends text to the live agent of a ticket's iteration.
func (s *Tickets) AgentPrompt(ctx context.Context, address, text string) (wire.QueueResult, error) {
	return s.t.queueWriteTo(ctx, "/v1/agents/prompt", wire.QueueRequest{Address: address, Text: text})
}

// AgentInterrupt stops the current turn of a ticket's live agent.
func (s *Tickets) AgentInterrupt(ctx context.Context, address string) (wire.QueueResult, error) {
	return s.t.queueWriteTo(ctx, "/v1/agents/interrupt", wire.QueueRequest{Address: address})
}

// AgentAnswer allows or denies the permission request a ticket's agent waits on.
func (s *Tickets) AgentAnswer(ctx context.Context, address, decision, text string) (wire.QueueResult, error) {
	return s.AgentAnswerRequest(ctx, wire.QueueRequest{Address: address, Decision: decision, Text: text})
}

// AgentAnswerRequest is AgentAnswer with the full request: the request ID of the
// prompt being answered and the source of the decision.
func (s *Tickets) AgentAnswerRequest(ctx context.Context, req wire.QueueRequest) (wire.QueueResult, error) {
	return s.t.queueWriteTo(ctx, "/v1/agents/answer", req)
}

// MockReview reads the mock review of the epic at address ("project:epic").
func (s *Tickets) MockReview(ctx context.Context, address string) (mockreview.Review, error) {
	var res mockreview.Review
	err := s.t.get(ctx, "/v1/mock-review?address="+url.QueryEscape(address), &res)
	return res, err
}

// SaveMockAnswer saves or clears the Person's answer in a waiting mock review.
func (s *Tickets) SaveMockAnswer(ctx context.Context, req mockreview.AnswerRequest) (mockreview.Saved, error) {
	var res mockreview.Saved
	err := s.t.post(ctx, "/v1/mock-review/answer", req, &res)
	return res, err
}

// SaveMockMark saves the Person's Undo or Keep on one repair.
func (s *Tickets) SaveMockMark(ctx context.Context, req mockreview.MarkRequest) (mockreview.Saved, error) {
	var res mockreview.Saved
	err := s.t.post(ctx, "/v1/mock-review/mark", req, &res)
	return res, err
}

// FinishMockReview finishes a waiting mock review.
func (s *Tickets) FinishMockReview(ctx context.Context, req mockreview.FinishRequest) (mockreview.Finished, error) {
	var res mockreview.Finished
	err := s.t.post(ctx, "/v1/mock-review/finish", req, &res)
	return res, err
}

// MockReviewPicture reads a picture by the URL a Review names it with.
func (s *Tickets) MockReviewPicture(ctx context.Context, path string) ([]byte, error) {
	data, _, err := s.t.getBytes(ctx, path)
	return data, err
}

// Screen reads a loop ticket agent's screen as plain text rows.
func (s *Tickets) Screen(ctx context.Context, address string) (wire.SessionScreenResponse, error) {
	var res wire.SessionScreenResponse
	err := s.t.get(ctx, "/v1/sessions/screen?ticket="+url.QueryEscape(address), &res)
	return res, err
}

// Changed pings the server that a direct write changed address's file.
func (s *Tickets) Changed(ctx context.Context, address string) error {
	t := s.t
	if err := t.checkWrite(); err != nil {
		return err
	}
	body, err := json.Marshal(wire.ChangedRequest{Address: address})
	if err != nil {
		return err
	}
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://gx/v1/tickets/changed", bytes.NewReader(body))
	if err != nil {
		return err
	}
	hreq.Header.Set("Content-Type", "application/json")
	t.setOrigin(hreq)
	resp, err := t.http.Do(hreq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("server returned %s for /v1/tickets/changed", resp.Status)
	}
	return nil
}
