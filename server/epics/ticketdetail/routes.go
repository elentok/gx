package ticketdetail

import (
	"net/http"

	"github.com/elentok/gx/server/wire"
)

// Routes lists the ticket detail endpoint. The getter is called per request, so a
// route can be listed before its Details is built.
func Routes(get func() *Details) []wire.Route {
	return []wire.Route{
		{
			Pattern: "GET /v1/tickets/detail",
			Web:     wire.WebRead,
			Handler: func(w http.ResponseWriter, r *http.Request) { get().Detail(w, r) },
		},
	}
}
