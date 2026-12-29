package prompt

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/sessionroute"
	"github.com/elentok/gx/server/wire"
)

// Routes lists the prompt and key sends, the auto-advance switch and its
// cancel, and the actionable and run-action writes, which the web mux does not
// serve. The first four are web writes; the web variants need the state token of the
// session the page saw. The getter is called per request, so a route can be
// listed before its Prompt is built.
func Routes(get func() *Prompt) []wire.Route {
	return []wire.Route{
		{
			Pattern:    "POST /v1/sessions/prompt",
			Web:        wire.WebWrite,
			Handler:    func(w http.ResponseWriter, r *http.Request) { get().promptHandler(promptSourceCLI)(w, r) },
			WebHandler: func(w http.ResponseWriter, r *http.Request) { get().promptHandler(promptSourceWeb)(w, r) },
		},
		{
			Pattern:    "POST /v1/sessions/answer",
			Web:        wire.WebWrite,
			Handler:    func(w http.ResponseWriter, r *http.Request) { get().answerHandler(promptSourceCLI)(w, r) },
			WebHandler: func(w http.ResponseWriter, r *http.Request) { get().answerHandler(promptSourceWeb)(w, r) },
		},
		{
			Pattern:    "POST /v1/sessions/keys",
			Web:        wire.WebWrite,
			Handler:    func(w http.ResponseWriter, r *http.Request) { keysSender{get()}.keysHandler(promptSourceCLI)(w, r) },
			WebHandler: func(w http.ResponseWriter, r *http.Request) { keysSender{get()}.keysHandler(promptSourceWeb)(w, r) },
		},
		{
			Pattern:    "POST /v1/sessions/auto-advance",
			Web:        wire.WebWrite,
			Handler:    func(w http.ResponseWriter, r *http.Request) { advanceSwitch{get()}.autoAdvanceHandler(false)(w, r) },
			WebHandler: func(w http.ResponseWriter, r *http.Request) { advanceSwitch{get()}.autoAdvanceHandler(true)(w, r) },
		},
		{
			Pattern: "POST /v1/sessions/auto-advance/cancel",
			Web:     wire.WebWrite,
			Handler: func(w http.ResponseWriter, r *http.Request) {
				sessions.SessionWrite(advanceSwitch{get()}.cancelAutoAdvanceRoute)(w, r)
			},
			WebHandler: func(w http.ResponseWriter, r *http.Request) {
				p := get()
				p.sessions.SessionWriteDesignWeb(advanceSwitch{p}.cancelAutoAdvanceRoute)(w, r)
			},
		},
		{
			Pattern: "POST /v1/sessions/auto-queue/cancel",
			Web:     wire.WebWrite,
			Handler: func(w http.ResponseWriter, r *http.Request) {
				sessions.SessionWrite(get().cancelAutoQueueRoute)(w, r)
			},
			WebHandler: func(w http.ResponseWriter, r *http.Request) {
				p := get()
				p.sessions.SessionWriteDesignWeb(p.cancelAutoQueueRoute)(w, r)
			},
		},
		{
			Pattern:    "POST /v1/sessions/auto-queue",
			Web:        wire.WebWrite,
			Handler:    func(w http.ResponseWriter, r *http.Request) { get().autoQueueHandler(false)(w, r) },
			WebHandler: func(w http.ResponseWriter, r *http.Request) { get().autoQueueHandler(true)(w, r) },
		},
		{
			Pattern: "POST /v1/sessions/images",
			Web:     wire.WebWrite,
			RawBody: true,
			Handler: func(w http.ResponseWriter, r *http.Request) { get().images.ImageUploadHandler(w, r) },
		},
		{
			Pattern: "GET /v1/sessions/images",
			Web:     wire.WebRead,
			Handler: func(w http.ResponseWriter, r *http.Request) { get().images.ImageServeHandler(w, r) },
		},
		{
			Pattern: "POST /v1/sessions/images/delete",
			Web:     wire.WebWrite,
			Handler: func(w http.ResponseWriter, r *http.Request) { get().images.ImageDeleteHandler(w, r) },
		},
		{
			Pattern: "POST /v1/sessions/pick-history",
			Web:     wire.WebWrite,
			WebHandler: func(w http.ResponseWriter, r *http.Request) {
				get().images.ComposerPickHandler(w, r)
			},
		},
		{
			Pattern: "POST /v1/sessions/rename",
			Web:     wire.WebWrite,
			Handler: sessionroute.Decode(func(r wire.SessionRenameRequest) (wire.SessionResult, error) {
				return namer{get()}.renameSession(r)
			}),
		},
		{
			Pattern: "POST /v1/sessions/next-prompt",
			Web:     wire.WebWrite,
			Handler: func(w http.ResponseWriter, r *http.Request) {
				p := get()
				switchHandler(p, false, p.nextControl, nil)(w, r)
			},
		},
		{
			Pattern: "POST /v1/sessions/dismiss-notice",
			Web:     wire.WebWrite,
			Handler: func(w http.ResponseWriter, r *http.Request) { dismissNoticeHandler(get())(w, r) },
		},
		{
			Pattern: "POST /v1/sessions/actionable",
			Handler: func(w http.ResponseWriter, r *http.Request) { get().actionableWrite(w, r) },
		},
		{
			Pattern: "POST /v1/sessions/run-action",
			Web:     wire.WebWrite,
			Handler: func(w http.ResponseWriter, r *http.Request) {
				sessions.SessionWrite(get().RunSessionAction)(w, r)
			},
			WebHandler: func(w http.ResponseWriter, r *http.Request) {
				p := get()
				sessions.SessionWrite(func(req wire.SessionRequest) (wire.SessionResult, error) { return retryBlocking(p, req) })(w, r)
			},
		},
	}
}

// autoAdvanceHandler serves the switch. With web set, a guard runs first and a
// refusal from it is the response.
func (p advanceSwitch) autoAdvanceHandler(web bool) http.HandlerFunc {
	return switchHandler(p.Prompt, web, p.setAutoAdvance, func(r wire.AutoAdvanceRequest) wire.SessionRequest {
		return wire.SessionRequest{ID: r.ID, State: r.State}
	})
}

// autoQueueHandler serves the auto-queue switch, guarded like autoAdvanceHandler.
func (p *autoQueuer) autoQueueHandler(web bool) http.HandlerFunc {
	return switchHandler(p.Prompt, web, p.setAutoQueue, func(r wire.AutoQueueRequest) wire.SessionRequest {
		return wire.SessionRequest{ID: r.ID, State: r.State}
	})
}

// switchHandler decodes a switch request. With web set, a guard runs first and
// a refusal from it is the response.
func switchHandler[R any](p *Prompt, web bool, set func(R) (wire.SessionResult, error), session func(R) wire.SessionRequest) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req R
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if web {
			res, err := p.sessions.CheckSteppedWrite(session(req))
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			if res.Refused {
				wire.WriteJSON(w, res)
				return
			}
		}
		res, err := set(req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		wire.WriteJSON(w, res)
	}
}

// setAutoQueue flips a Design session's auto-queue switch. Turning it on over a
// ready map starts the countdown; turning it off cancels a running one.
func (p *autoQueuer) setAutoQueue(req wire.AutoQueueRequest) (wire.SessionResult, error) {
	dir, meta, res, err := p.sessions.SessionDir(req.ID)
	if res.Refused || err != nil {
		return res, err
	}
	if !meta.IsDesign() {
		return sessions.Refusal(wire.ReasonSessionNotDesign, fmt.Sprintf("session %s is not a design session", req.ID)), nil
	}
	var info wire.SessionInfo
	if err := p.sessions.UpdateSessionMeta(dir, req.ID, func(m *sessions.Meta) bool {
		m.AutoQueue = req.On
		info = m.Info()
		return true
	}); err != nil {
		return wire.SessionResult{}, err
	}
	if req.On {
		p.startAutoQueue(req.ID, meta.Ticket)
	} else {
		p.CancelAutoQueue(req.ID, "Auto-queue switched off")
	}
	p.events.Publish(wire.EventSessionChanged, req.ID)
	if at := p.AutoQueueDeadline(req.ID); !at.IsZero() {
		info.AutoQueueAt = &at
	}
	return wire.SessionResult{Session: &info}, nil
}

// setAutoAdvance flips a stepped session's auto-advance switch. Turning it off
// stops a running countdown.
func (p advanceSwitch) setAutoAdvance(req wire.AutoAdvanceRequest) (wire.SessionResult, error) {
	dir, meta, res, err := p.sessions.SessionDir(req.ID)
	if res.Refused || err != nil {
		return res, err
	}
	if !meta.IsStepped() {
		return sessions.Refusal(wire.ReasonSessionNotDesign, fmt.Sprintf("session %s is not a stepped session", req.ID)), nil
	}
	var info wire.SessionInfo
	start := false
	if err := p.sessions.UpdateSessionMeta(dir, req.ID, func(m *sessions.Meta) bool {
		m.AutoAdvanceOff = req.Off
		m.AutoSends = 0
		m.AutoAdvanceWaiting = m.AutoAdvanceWaiting && !req.Off
		start = m.CanAutoAdvance() && p.autoAdvances.Deadline(req.ID).IsZero()
		info = m.Info()
		return true
	}); err != nil {
		return wire.SessionResult{}, err
	}
	if req.Off {
		p.CancelAutoAdvance(req.ID, "Auto-advance switched off")
	}
	// Switching on over a raised Continue starts the countdown a run end would have.
	if start && p.StartAutoAdvance(req.ID) {
		p.events.Publish(wire.EventSessionChanged, req.ID)
	}
	return wire.SessionResult{Session: &info}, nil
}
