package rebase

import (
	"net/http"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
)

// Routes lists the rebase writes. The getter is called per request, so a route
// can be listed before its Rebaser is built.
func Routes(rebaser func() *Rebaser) []wire.Route {
	// The two failed-rebase exits are web-only: no socket handler, no CLI twin
	// (ADR 0042).
	webOnly := func(pattern string, do func(*Rebaser, wire.QueueRequest) (wire.QueueResult, error)) wire.Route {
		return wire.Route{
			Pattern: pattern, Web: wire.WebWrite,
			WebHandler: func(w http.ResponseWriter, r *http.Request) {
				queue.HandlerWeb(func(req wire.QueueRequest) (wire.QueueResult, error) { return do(rebaser(), req) })(w, r)
			},
		}
	}
	// The menus that offer a rebase hold no state token. OnMain refuses by the
	// epic's own state and the preview is read live, so none is needed.
	stateless := func(pattern string, do func(*Rebaser, wire.QueueRequest) (wire.QueueResult, error)) wire.Route {
		return wire.Route{
			Pattern: pattern, Web: wire.WebWrite,
			WebHandler: func(w http.ResponseWriter, r *http.Request) {
				queue.HandlerWebStateless(func(req wire.QueueRequest) (wire.QueueResult, error) { return do(rebaser(), req) })(w, r)
			},
		}
	}
	return []wire.Route{
		stateless("POST /v1/epics/rebase-preview", (*Rebaser).Preview),
		webOnly("POST /v1/epics/rebase-try-again", (*Rebaser).TryAgain),
		webOnly("POST /v1/epics/rebase-resume-without", (*Rebaser).ResumeWithout),
		stateless("POST /v1/epics/rebase-push-preview", (*Rebaser).PushPreview),
		stateless("POST /v1/epics/rebase-push-again", (*Rebaser).PushAgain),
		stateless("POST /v1/epics/rebase", (*Rebaser).OnMain),
	}
}
