package judges

import (
	"encoding/json"
	"net/http"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/tickets/schema"
)

// Routes lists the Judge endpoints. The /v1/judges ones are for the gx tools of a
// Judge, so the web does not serve them. The getter is called per request, so a
// route can be listed before its Judges is built.
func Routes(get func() *Judges) []wire.Route {
	retry := func(req wire.QueueRequest) (wire.QueueResult, error) { return get().FollowUps.RetryFollowUp(req) }
	answer := func(req wire.QueueRequest) (wire.QueueResult, error) { return get().FollowUps.Answer(req) }
	reopen := func(req wire.QueueRequest) (wire.QueueResult, error) { return get().FollowUps.reopen(req) }
	closeIt := func(req wire.QueueRequest) (wire.QueueResult, error) { return get().FollowUps.closeFollowUp(req) }
	readyCloseIt := func(req wire.QueueRequest) (wire.QueueResult, error) { return get().FollowUps.readyClose(req) }
	readyMoveIt := func(req wire.QueueRequest) (wire.QueueResult, error) { return get().FollowUps.readyMove(req) }
	urgent := func(req wire.QueueRequest) (wire.QueueResult, error) {
		return get().FollowUps.setUrgent(schema.UrgentByPerson, req)
	}
	agentUrgent := func(req wire.QueueRequest) (wire.QueueResult, error) {
		return get().FollowUps.setUrgent(schema.UrgentByAgent, req)
	}
	return []wire.Route{
		{Pattern: "POST /v1/follow-ups/agent-urgent", Web: wire.WebNone, Handler: queue.Handler(agentUrgent)},
		// The request names the wanted mark, so the web sends no state.
		{
			Pattern: "POST /v1/follow-ups/urgent", Web: wire.WebWrite,
			Handler: queue.Handler(urgent), WebHandler: queue.HandlerWebStateless(urgent),
		},
		{
			Pattern: "POST /v1/follow-ups/ready-close", Web: wire.WebWrite,
			Handler: queue.Handler(readyCloseIt), WebHandler: queue.HandlerWebStateless(readyCloseIt),
		},
		{
			Pattern: "POST /v1/follow-ups/ready-move", Web: wire.WebWrite,
			Handler: queue.Handler(readyMoveIt), WebHandler: queue.HandlerWebStateless(readyMoveIt),
		},
		{Pattern: "GET /v1/follow-ups/backlogs", Web: wire.WebRead, Handler: func(w http.ResponseWriter, r *http.Request) {
			res, err := get().FollowUps.backlogChoices(r.URL.Query().Get("address"))
			write(w, res, err)
		}},
		{
			Pattern: "POST /v1/follow-ups/close", Web: wire.WebWrite,
			Handler: queue.Handler(closeIt), WebHandler: queue.HandlerWebStateless(closeIt),
		},
		{Pattern: "GET /v1/follow-ups/kept", Web: wire.WebRead, Handler: func(w http.ResponseWriter, r *http.Request) {
			res, err := get().FollowUps.keptTickets(r.URL.Query().Get("address"))
			write(w, res, err)
		}},
		{
			Pattern: "POST /v1/follow-ups/reopen", Web: wire.WebWrite,
			Handler: queue.Handler(reopen), WebHandler: queue.HandlerWebStateless(reopen),
		},
		{
			Pattern: "POST /v1/follow-ups/answer", Web: wire.WebWrite,
			Handler: queue.Handler(answer), WebHandler: queue.HandlerWebStateless(answer),
		},
		// A failed judge has no pause round to go stale, so the web sends no state.
		{
			Pattern: "POST /v1/follow-ups/retry", Web: wire.WebWrite,
			Handler: queue.Handler(retry), WebHandler: queue.HandlerWebStateless(retry),
		},
		{Pattern: "POST /v1/judges/assignment", Web: wire.WebNone, Handler: func(w http.ResponseWriter, r *http.Request) {
			var req wirejudges.AssignmentRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			res, err := get().Assignment(req)
			write(w, res, err)
		}},
		{Pattern: "POST /v1/judges/history", Web: wire.WebNone, Handler: func(w http.ResponseWriter, r *http.Request) {
			var req wirejudges.HistoryRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			res, err := get().History(req)
			write(w, res, err)
		}},
		{Pattern: "GET /v1/judges/ticket", Web: wire.WebNone, Handler: func(w http.ResponseWriter, r *http.Request) {
			res, err := get().OpenTicket(r.URL.Query().Get("judge"), r.URL.Query().Get("address"))
			write(w, res, err)
		}},
		{Pattern: "GET /v1/judges/tools", Web: wire.WebNone, Handler: func(w http.ResponseWriter, r *http.Request) {
			res, err := get().Tools(r.URL.Query().Get("judge"))
			write(w, res, err)
		}},
		{Pattern: "POST /v1/judges/ready", Web: wire.WebNone, Handler: func(w http.ResponseWriter, r *http.Request) {
			var req wirejudges.ReadyRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			res, err := get().Records.Ready(req)
			write(w, res, err)
		}},
		{Pattern: "POST /v1/judges/submit", Web: wire.WebNone, Handler: func(w http.ResponseWriter, r *http.Request) {
			var req wirejudges.SubmitRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			res, err := get().Submit(req)
			write(w, res, err)
		}},
	}
}

func write(w http.ResponseWriter, res any, err error) {
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	wire.WriteJSON(w, res)
}
