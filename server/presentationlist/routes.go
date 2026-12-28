// Package presentationlist serves the presentations in the docs folder.
package presentationlist

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/elentok/gx/presentations"
	"github.com/elentok/gx/server/wire"
	wirelist "github.com/elentok/gx/server/wire/presentationlist"
)

// Routes lists the presentation endpoints. commit commits the docs repo now.
func Routes(commit func() error, docs Docs, log func() *slog.Logger) []wire.Route {
	return []wire.Route{{
		Pattern: "GET /v1/presentations",
		Web:     wire.WebRead,
		Handler: listRoute(docs, log),
	}, {
		Pattern:    "GET " + imagePrefix,
		Web:        wire.WebReadPrefix,
		WebHandler: imageRoute(docs),
	}, {
		Pattern: "GET /v1/presentations/show",
		Web:     wire.WebRead,
		Handler: showRoute(docs),
	}, {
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

func listRoute(docs Docs, log func() *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q, err := wirelist.ParseQuery(r.URL.Query())
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		store, dataDir, err := docs.dirs()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		list, err := List(store, dataDir, q, log())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		wire.WriteJSON(w, list)
	}
}

func showRoute(docs Docs) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		address := r.URL.Query().Get("address")
		store, dataDir, err := docs.dirs()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		p, err := Show(store, dataDir, address)
		switch {
		case errors.Is(err, presentations.ErrNoPresentation):
			http.Error(w, "no presentation "+address, http.StatusNotFound)
		case err != nil:
			http.Error(w, err.Error(), http.StatusInternalServerError)
		default:
			wire.WriteJSON(w, p)
		}
	}
}
