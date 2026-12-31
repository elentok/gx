package progress

import (
	"crypto/rand"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/sessionroute"
	"github.com/elentok/gx/server/wire"
	wireprogress "github.com/elentok/gx/server/wire/progress"
	"github.com/elentok/gx/spendstore"
)

// Reporter serves the POST /v1/sessions/progress routes.
type Reporter struct {
	Sessions *sessions.Manager
	StateDir string // holds spend.db, where Small task runs are kept; empty keeps none
	Log      *slog.Logger
}

// Routes lists the Progress list routes. The getter is called per request.
func Routes(get func() *Reporter) []wire.Route {
	return []wire.Route{
		{Pattern: "POST /v1/sessions/progress/start", Handler: sessionroute.Decode(
			func(r wireprogress.ProgressStartRequest) (wire.SessionResult, error) { return get().Start(r) })},
		{Pattern: "POST /v1/sessions/progress/step", Handler: sessionroute.Decode(
			func(r wireprogress.ProgressStepRequest) (wire.SessionResult, error) { return get().Step(r) })},
		{Pattern: "POST /v1/sessions/progress/skip", Handler: sessionroute.Decode(
			func(r wireprogress.ProgressSkipRequest) (wire.SessionResult, error) { return get().Skip(r) })},
		{Pattern: "POST /v1/sessions/progress/stop", Handler: sessionroute.Decode(
			func(r wireprogress.ProgressStopRequest) (wire.SessionResult, error) { return get().Stop(r) })},
		{Pattern: "POST /v1/sessions/progress/finish", Handler: sessionroute.Decode(
			func(r wire.SessionRequest) (wire.SessionResult, error) { return get().Finish(r) })},
		{Pattern: "POST /v1/sessions/progress/session-start", Handler: sessionroute.Decode(
			func(r wireprogress.SessionStartRequest) (wire.SessionResult, error) { return get().SessionStart(r) })},
		{Pattern: "POST /v1/sessions/progress/remove", Web: wire.WebWrite, Handler: sessionroute.Decode(
			func(r wire.SessionRequest) (wire.SessionResult, error) { return get().Remove(r) })},
	}
}

// Start declares a chat's list, every step to do.
func (rp *Reporter) Start(req wireprogress.ProgressStartRequest) (wire.SessionResult, error) {
	if err := wireprogress.CheckNames(req.Steps); err != nil {
		return sessions.Refusal(wire.ReasonSessionBadRequest, err.Error()), nil
	}
	if req.SmallTask != "" {
		if err := wireprogress.CheckSmallTask(req.SmallTask); err != nil {
			return sessions.Refusal(wire.ReasonSessionBadRequest, err.Error()), nil
		}
	}
	var report runReport
	var replaced, successor string
	res, err := rp.update(req.ID, func(m *sessions.Meta) wire.SessionResult {
		if old := m.Progress; old != nil && !req.Replace && unfinished(*old) {
			return sessions.Refusal(wire.ReasonSessionBadRequest,
				fmt.Sprintf("a step list is running (%s); --replace replaces it", quoted(*old)))
		}
		list := &wireprogress.ProgressList{ConversationID: req.ConversationID}
		for _, name := range req.Steps {
			list.Steps = append(list.Steps, wireprogress.ProgressItem{Name: name, State: wireprogress.ProgressStateTodo})
		}
		replaced, successor = runID(m.Progress), ""
		m.Progress = list
		if req.SmallTask != "" {
			list.RunID = rand.Text()
			successor = list.RunID
			run := spendstore.SmallTaskRun{ID: list.RunID, Project: m.Project, ChatID: m.ChatIdentity(),
				Harness: m.Harness, Delivery: req.SmallTask}
			report = reportOf(*m)
			report.write = func(s *spendstore.SmallTasks, at time.Time) error {
				run.Start = at
				return s.AddSmallTaskRun(run)
			}
		}
		return wire.SessionResult{}
	})
	if err == nil {
		rp.record(res, endOfRun(replaced, successor))
		rp.record(res, report)
	}
	return res, err
}

// Step saves which step the agent starts.
func (rp *Reporter) Step(req wireprogress.ProgressStepRequest) (wire.SessionResult, error) {
	if err := wireprogress.CheckDetail(req.Detail); err != nil {
		return sessions.Refusal(wire.ReasonSessionBadRequest, err.Error()), nil
	}
	stepRun := func(s *spendstore.SmallTasks, id string, at time.Time) error {
		return s.StepSmallTaskRun(id, req.Step, at)
	}
	return rp.updateList(req.ID, stepRun, func(list wireprogress.ProgressList) (wireprogress.ProgressList, wire.SessionResult) {
		next, ok := Advance(list, req.Step, req.Detail)
		if !ok {
			return list, unknownStep(list, req.Step)
		}
		return next, wire.SessionResult{}
	})
}

// Skip saves that the agent passes over a step.
func (rp *Reporter) Skip(req wireprogress.ProgressSkipRequest) (wire.SessionResult, error) {
	return rp.updateList(req.ID, nil, func(list wireprogress.ProgressList) (wireprogress.ProgressList, wire.SessionResult) {
		next, ok := Skip(list, req.Step)
		if !ok {
			return list, unknownStep(list, req.Step)
		}
		return next, wire.SessionResult{}
	})
}

// Stop saves why the agent stopped early.
func (rp *Reporter) Stop(req wireprogress.ProgressStopRequest) (wire.SessionResult, error) {
	if err := wireprogress.CheckReason(req.Reason); err != nil {
		return sessions.Refusal(wire.ReasonSessionBadRequest, err.Error()), nil
	}
	return rp.updateList(req.ID, (*spendstore.SmallTasks).StopSmallTaskRun, func(list wireprogress.ProgressList) (wireprogress.ProgressList, wire.SessionResult) {
		if list.Finished {
			return list, sessions.Refusal(wireprogress.ReasonProgressFinished, fmt.Sprintf("session %s has finished its step list", req.ID))
		}
		return Stop(list, req.Reason), wire.SessionResult{}
	})
}

// Finish saves that the list is done.
func (rp *Reporter) Finish(req wire.SessionRequest) (wire.SessionResult, error) {
	return rp.updateList(req.ID, (*spendstore.SmallTasks).FinishSmallTaskRun, func(list wireprogress.ProgressList) (wireprogress.ProgressList, wire.SessionResult) {
		return Finish(list), wire.SessionResult{}
	})
}

// SessionStart applies the harness's reason for starting a conversation. Like
// Remove, it does not ask for a plain chat: a chat linked to a ticket after it
// declared a list still loses that out-of-date list.
func (rp *Reporter) SessionStart(req wireprogress.SessionStartRequest) (wire.SessionResult, error) {
	return rp.removeList(req.ID, func(m sessions.Meta) bool {
		return ClearedBy(*m.Progress, agentrunner.Kind(m.Harness), req.Source, req.ConversationID)
	})
}

// Remove takes the list off a session, Exited or not. It does not ask for a
// plain chat: a chat linked to a ticket after its start still has its list.
func (rp *Reporter) Remove(req wire.SessionRequest) (wire.SessionResult, error) {
	return rp.removeList(req.ID, func(sessions.Meta) bool { return true })
}

// removeList takes a chat's list off when goes says so, and ends its run.
func (rp *Reporter) removeList(id string, goes func(sessions.Meta) bool) (wire.SessionResult, error) {
	var removed string
	res, err := rp.write(id, func(m *sessions.Meta) wire.SessionResult {
		if m.Progress != nil && goes(*m) {
			removed = m.Progress.RunID
			m.Progress = nil
		}
		return wire.SessionResult{}
	})
	if err == nil {
		rp.record(res, endOfRun(removed, ""))
	}
	return res, err
}

func unknownStep(list wireprogress.ProgressList, name string) wire.SessionResult {
	return sessions.Refusal(wire.ReasonSessionBadRequest, fmt.Sprintf("no step %q; the steps are %s", name, quoted(list)))
}

// updateList is update for a change to the list a chat already has. runWrite,
// when not nil, writes what the report changes in the list's Small task run.
func (rp *Reporter) updateList(
	id string,
	runWrite func(s *spendstore.SmallTasks, runID string, at time.Time) error,
	change func(wireprogress.ProgressList) (wireprogress.ProgressList, wire.SessionResult),
) (wire.SessionResult, error) {
	var report runReport
	res, err := rp.update(id, func(m *sessions.Meta) wire.SessionResult {
		if m.Progress == nil {
			return sessions.Refusal(wireprogress.ReasonProgressNone, fmt.Sprintf("session %s has no step list", id))
		}
		list, res := change(*m.Progress)
		m.Progress = &list
		report = reportOf(*m)
		if runWrite != nil {
			run := report.id
			report.write = func(s *spendstore.SmallTasks, at time.Time) error { return runWrite(s, run, at) }
		}
		return res
	})
	if err == nil {
		rp.record(res, report)
	}
	return res, err
}

// update is write for a report, which only a live plain chat makes.
func (rp *Reporter) update(id string, change func(*sessions.Meta) wire.SessionResult) (wire.SessionResult, error) {
	return rp.write(id, func(m *sessions.Meta) wire.SessionResult {
		if res, refused := sessionroute.RefuseNotPlain(id, *m); refused {
			return res
		}
		if m.Status.State == wire.SessionExited {
			return sessions.Refusal(wire.ReasonSessionNotLive, fmt.Sprintf("session %s has exited", id))
		}
		return change(m)
	})
}

// write runs change on the newest saved record of the session id, so writes
// made at once apply one after the other. A change that refuses saves nothing.
func (rp *Reporter) write(id string, change func(*sessions.Meta) wire.SessionResult) (wire.SessionResult, error) {
	if res, refused := sessionroute.RefuseQueue(id); refused {
		return res, nil
	}
	dir, _, res, err := rp.Sessions.SessionDir(id)
	if res.Refused || err != nil {
		return res, err
	}
	var refused wire.SessionResult
	var info wire.SessionInfo
	if err := rp.Sessions.UpdateSessionMeta(dir, id, func(m *sessions.Meta) bool {
		refused = change(m)
		info = m.Info()
		return !refused.Refused
	}); err != nil {
		return wire.SessionResult{}, err
	}
	if refused.Refused {
		return refused, nil
	}
	return wire.SessionResult{Session: &info}, nil
}

// quoted lists the step names as a person would type them.
func quoted(list wireprogress.ProgressList) string {
	names := make([]string, len(list.Steps))
	for i, s := range list.Steps {
		names[i] = strconv.Quote(s.Name)
	}
	return strings.Join(names, ", ")
}
