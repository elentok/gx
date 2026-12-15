package ticketwrite

import (
	"errors"
	"fmt"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/agent/agenttier"
	"github.com/elentok/gx/ralphloop/supervise"
	"github.com/elentok/gx/ralphloop/ticketops"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// modelMismatchKey is the follow-up's one dedupe key: every wrong-model pause
// is the same problem, so a repeat adds a "Seen again" line to the open draft.
const modelMismatchKey = "model-mismatch"

// The model names recorded when a launch is refused for resolving to no model.
const (
	emptyModelRan      = "no model"
	emptyModelExpected = "a model from its tier"
)

func modelMismatchFollowUp(from tickets.Address, m *supervise.ModelMismatchError) FollowUp {
	source := fmt.Sprintf("Ticket %s ran on %s but its tier resolved to %s, and was paused.", from, m.Ran, m.Expected)
	if m.Ran == emptyModelRan {
		source = fmt.Sprintf("Ticket %s was paused before launch: its tier resolved to no model.", from)
	}
	return FollowUp{
		Slug:    modelMismatchKey,
		Title:   "Implement sessions run on the wrong model",
		Source:  source,
		Problem: "An implement session's first assistant turn ran on a model other than the one gx launched it with.",
		SuggestedFix: "Find out why the launch did not get the requested model (a settings override, " +
			"an account default or a resumed session) and fix the cause, or drop the guard if the switch was deliberate.",
		Key: modelMismatchKey,
	}
}

// PauseModelMismatch settles a run whose session ran on the wrong model: it
// stops the session, keeps the branch and commits, pauses the ticket with both
// model names recorded, and files or updates the follow-up.
func (w *Writer) PauseModelMismatch(scratchDir, ticketPath string, addr tickets.Address, run runs.Run, m *supervise.ModelMismatchError) {
	w.recordModelMismatch(scratchDir, ticketPath, addr, run, m, w.d.Host.StopRun(run))
}

// launchTier is the tier a launch is pinned to: a one-shot override, else the
// light tier for a pr-text ticket, else none (the worker tier applies).
func launchTier(ticketType string, override agent.Tier) agent.Tier {
	if override == "" && ticketType == string(schema.TypePRText) {
		return agent.TierLight
	}
	return override
}

// LaunchModel resolves the model and effort a launch runs on, honouring a
// one-shot tier override. ok is false when an implement launch resolved to no
// model: it is refused and paused, and no agent may start.
func (w *Writer) LaunchModel(scratchDir string, t tickets.Ticket, addr tickets.Address, agentKind agent.AgentKind) (model, effort string, ok bool) {
	var tierRun runs.Run
	if tier := launchTier(t.Type, w.d.Host.TakeTierOverride(t.Path)); tier != "" {
		tierRun.Model, tierRun.Effort = agenttier.ResolveTier(w.d.Projects.AgentsConfig(addr.Project), agentKind, tier)
	}
	model, effort = w.d.Projects.RunAgentConfig(addr.Project, agentKind, tierRun)
	if model == "" && supervise.IsImplementType(t.Type) {
		w.refuseEmptyModel(scratchDir, t.Path, addr)
		return "", "", false
	}
	return model, effort, true
}

// refuseEmptyModel refuses an implement launch whose tier resolved to no model:
// the CLI would pick a default gx does not know. No session started, so there
// is nothing to stop.
func (w *Writer) refuseEmptyModel(scratchDir, path string, addr tickets.Address) {
	m := &supervise.ModelMismatchError{Ran: emptyModelRan, Expected: emptyModelExpected}
	w.recordModelMismatch(scratchDir, path, addr, runs.Run{}, m, nil)
}

// recordModelMismatch pauses the ticket with both model names recorded, notifies
// and files or updates the follow-up. stopErr is any error from stopping the
// session, logged with the rest.
func (w *Writer) recordModelMismatch(scratchDir, path string, addr tickets.Address, run runs.Run, m *supervise.ModelMismatchError, stopErr error) {
	ticketAddr := addr.String()
	if err := ticketlog.EndOpenRound(path, ticketlog.SourceGx, ticketlog.HowAuto, ticketops.CloseModelMismatch); err != nil {
		stopErr = errors.Join(stopErr, err)
	}
	if err := schema.UpdateTicketWithBody(path, func(t *schema.Ticket, _ *string) {
		t.ModelRan, t.ModelExpected = m.Ran, m.Expected
	}); err != nil {
		stopErr = errors.Join(stopErr, err)
	}
	if stopErr != nil {
		w.d.Log.Warn("model mismatch stop", "ticket", ticketAddr, "err", stopErr)
	}
	if err := w.Pause(scratchDir, addr, path, events.ModelMismatch, m.Error(), run); err != nil {
		w.d.Log.Warn("pause model mismatch", "ticket", ticketAddr, "err", err)
	}
	w.d.Events.Publish(wire.EventIterationPaused, ticketAddr)
	if _, err := w.d.Host.WriteFollowUp(addr, modelMismatchFollowUp(addr, m)); err != nil {
		w.d.Log.Warn("file model-mismatch follow-up", "ticket", ticketAddr, "err", err)
	}
}
