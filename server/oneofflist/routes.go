package oneofflist

import (
	"net/http"

	"github.com/elentok/gx/server/wire"
)

// Routes lists the One-offs list endpoint. The getter is called per request, so a
// route can be listed before its Lister's dependencies are built.
func Routes(get func() *Lister) []wire.Route {
	return []wire.Route{{
		Pattern: "GET /v1/one-offs",
		Web:     wire.WebRead,
		Handler: func(w http.ResponseWriter, _ *http.Request) {
			list, err := get().List()
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			wire.WriteJSON(w, list)
		},
	}}
}
