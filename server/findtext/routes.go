package findtext

import (
	"net/http"

	"github.com/elentok/gx/server/wire"
)

// Routes lists the Find text endpoint. The getter is called per request, so the
// route can be listed before the Searcher's dependencies are built.
func Routes(get func() *Searcher) []wire.Route {
	return []wire.Route{{
		Pattern: "GET /v1/find-text/",
		Web:     wire.WebReadPrefix,
		WebHandler: func(w http.ResponseWriter, r *http.Request) {
			result, err := get().Search(r.Context(), r.URL.Query().Get("q"))
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			wire.WriteJSON(w, result)
		},
	}}
}
