// Package presentationlist serves the presentations in the docs folder.
package presentationlist

import (
	"net/http"

	"github.com/elentok/gx/server/wire"
)

// Routes lists the presentation endpoints. commit commits the docs repo now.
func Routes(commit func() error) []wire.Route {
	return []wire.Route{{
		Pattern: "POST /v1/presentations/changed",
		Handler: func(w http.ResponseWriter, _ *http.Request) {
			if err := commit(); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		},
	}}
}
