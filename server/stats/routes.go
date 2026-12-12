package stats

import (
	"net/http"

	"github.com/elentok/gx/server/wire"
)

// Routes lists the stats endpoints. The getter is called per request, so a
// route can be listed before its Stats is built. The pin write is web-only.
func Routes(get func() *Stats) []wire.Route {
	return []wire.Route{
		{Pattern: "GET /v1/stats", Web: wire.WebRead, Handler: func(w http.ResponseWriter, r *http.Request) { get().read(w, r) }},
		{Pattern: "GET /v1/stats/pins", Web: wire.WebRead, Handler: func(w http.ResponseWriter, r *http.Request) { get().Pins.read(w, r) }},
		{Pattern: "GET /v1/stats/spend", Web: wire.WebRead, Handler: func(w http.ResponseWriter, r *http.Request) { get().readSpend(w, r) }},
		{Pattern: "POST /v1/stats/pins", Web: wire.WebWrite, WebHandler: func(w http.ResponseWriter, r *http.Request) { get().Pins.write(w, r) }},
	}
}
