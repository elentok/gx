package progress

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	wireprogress "github.com/elentok/gx/server/wire/progress"
)

// Reporter serves the POST /v1/sessions/progress routes.
type Reporter struct {
	Sessions *sessions.Manager
}

// Routes lists the Progress list routes. The getter is called per request.
func Routes(get func() *Reporter) []wire.Route {
	return []wire.Route{
		{Pattern: "POST /v1/sessions/progress/start", Handler: func(w http.ResponseWriter, r *http.Request) {
			serve(w, r, get().Start)
		}},
		{Pattern: "POST /v1/sessions/progress/step", Handler: func(w http.ResponseWriter, r *http.Request) {
			serve(w, r, get().Step)
		}},
		{Pattern: "POST /v1/sessions/progress/skip", Handler: func(w http.ResponseWriter, r *http.Request) {
			serve(w, r, get().Skip)
		}},
		{Pattern: "POST /v1/sessions/progress/stop", Handler: func(w http.ResponseWriter, r *http.Request) {
			serve(w, r, get().Stop)
		}},
		{Pattern: "POST /v1/sessions/progress/finish", Handler: func(w http.ResponseWriter, r *http.Request) {
			serve(w, r, get().Finish)
		}},
		{Pattern: "POST /v1/sessions/progress/session-start", Handler: func(w http.ResponseWriter, r *http.Request) {
			serve(w, r, get().SessionStart)
		}},
		{Pattern: "POST /v1/sessions/progress/remove", Web: wire.WebWrite, Handler: func(w http.ResponseWriter, r *http.Request) {
			serve(w, r, get().Remove)
		}},
	}
}

func serve[Req any](w http.ResponseWriter, r *http.Request, write func(Req) (wire.SessionResult, error)) {
	var req Req
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	res, err := write(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	wire.WriteJSON(w, res)
}

// Start declares a chat's list, every step to do.
func (rp *Reporter) Start(req wireprogress.ProgressStartRequest) (wire.SessionResult, error) {
	if err := wireprogress.CheckNames(req.Steps); err != nil {
		return sessions.Refusal(wire.ReasonSessionBadRequest, err.Error()), nil
	}
	return rp.update(req.ID, func(m *sessions.Meta) wire.SessionResult {
		if old := m.Progress; old != nil && !req.Replace && unfinished(*old) {
			return sessions.Refusal(wire.ReasonSessionBadRequest,
				fmt.Sprintf("a step list is running (%s); --replace replaces it", quoted(*old)))
		}
		list := &wireprogress.ProgressList{ConversationID: req.ConversationID}
		for _, name := range req.Steps {
			list.Steps = append(list.Steps, wireprogress.ProgressItem{Name: name, State: wireprogress.ProgressStateTodo})
		}
		m.Progress = list
		return wire.SessionResult{}
	})
}

// Step saves which step the agent starts.
func (rp *Reporter) Step(req wireprogress.ProgressStepRequest) (wire.SessionResult, error) {
	if err := wireprogress.CheckDetail(req.Detail); err != nil {
		return sessions.Refusal(wire.ReasonSessionBadRequest, err.Error()), nil
	}
	return rp.updateList(req.ID, func(list wireprogress.ProgressList) (wireprogress.ProgressList, wire.SessionResult) {
		next, ok := Advance(list, req.Step, req.Detail)
		if !ok {
			return list, unknownStep(list, req.Step)
		}
		return next, wire.SessionResult{}
	})
}

// Skip saves that the agent passes over a step.
func (rp *Reporter) Skip(req wireprogress.ProgressSkipRequest) (wire.SessionResult, error) {
	return rp.updateList(req.ID, func(list wireprogress.ProgressList) (wireprogress.ProgressList, wire.SessionResult) {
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
	return rp.updateList(req.ID, func(list wireprogress.ProgressList) (wireprogress.ProgressList, wire.SessionResult) {
		if list.Finished {
			return list, sessions.Refusal(wireprogress.ReasonProgressFinished, fmt.Sprintf("session %s has finished its step list", req.ID))
		}
		return Stop(list, req.Reason), wire.SessionResult{}
	})
}

// Finish saves that the list is done.
func (rp *Reporter) Finish(req wire.SessionRequest) (wire.SessionResult, error) {
	return rp.updateList(req.ID, func(list wireprogress.ProgressList) (wireprogress.ProgressList, wire.SessionResult) {
		return Finish(list), wire.SessionResult{}
	})
}

// SessionStart applies the harness's reason for starting a conversation.
func (rp *Reporter) SessionStart(req wireprogress.SessionStartRequest) (wire.SessionResult, error) {
	return rp.write(req.ID, func(m *sessions.Meta) wire.SessionResult {
		if m.Progress != nil && ClearedBy(*m.Progress, agentrunner.Kind(m.Harness), req.Source, req.ConversationID) {
			m.Progress = nil
		}
		return wire.SessionResult{}
	})
}

// Remove takes the list off a session, Exited or not. It does not ask for a
// plain chat: a chat linked to a ticket after its start still has its list.
func (rp *Reporter) Remove(req wire.SessionRequest) (wire.SessionResult, error) {
	return rp.write(req.ID, func(m *sessions.Meta) wire.SessionResult {
		m.Progress = nil
		return wire.SessionResult{}
	})
}

func unknownStep(list wireprogress.ProgressList, name string) wire.SessionResult {
	return sessions.Refusal(wire.ReasonSessionBadRequest, fmt.Sprintf("no step %q; the steps are %s", name, quoted(list)))
}

// updateList is update for a change to the list a chat already has.
func (rp *Reporter) updateList(id string, change func(wireprogress.ProgressList) (wireprogress.ProgressList, wire.SessionResult)) (wire.SessionResult, error) {
	return rp.update(id, func(m *sessions.Meta) wire.SessionResult {
		if m.Progress == nil {
			return sessions.Refusal(wireprogress.ReasonProgressNone, fmt.Sprintf("session %s has no step list", id))
		}
		list, res := change(*m.Progress)
		m.Progress = &list
		return res
	})
}

// update is write for a report, which only a live plain chat makes.
func (rp *Reporter) update(id string, change func(*sessions.Meta) wire.SessionResult) (wire.SessionResult, error) {
	return rp.write(id, func(m *sessions.Meta) wire.SessionResult {
		switch {
		case !m.IsPlainChat():
			return sessions.Refusal(wire.ReasonSessionNotPlain, fmt.Sprintf("session %s is not a plain chat", id))
		case m.Status.State == wire.SessionExited:
			return sessions.Refusal(wire.ReasonSessionNotLive, fmt.Sprintf("session %s has exited", id))
		}
		return change(m)
	})
}

// write runs change on the newest saved record of the session id, so writes
// made at once apply one after the other. A change that refuses saves nothing.
func (rp *Reporter) write(id string, change func(*sessions.Meta) wire.SessionResult) (wire.SessionResult, error) {
	if strings.HasPrefix(id, queue.AgentIDPrefix) {
		return sessions.Refusal(wire.ReasonSessionQueue, fmt.Sprintf("session %s is a Queue agent", id)), nil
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
