// Package presentationlist serves the presentations in the docs folder.
package presentationlist

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/elentok/gx/presentations"
	"github.com/elentok/gx/server/wire"
	wirelist "github.com/elentok/gx/server/wire/presentationlist"
)

// Routes lists the presentation endpoints. commit commits the docs repo now and
// publish tells open pages of a change. record notes which session changed a
// presentation, and latest reads back the chat that changed it last.
func Routes(commit func() error, publish func(wire.Event), record func(address, sessionID string) error, latest func(address string) (string, error), docs Docs, log func() *slog.Logger) []wire.Route {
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
		Handler: showRoute(docs, latest, log),
	}, {
		Pattern: "POST /v1/presentations/changed",
		Handler: changedRoute(commit, publish, record, log),
	}}
}

func changedRoute(commit func() error, publish func(wire.Event), record func(address, sessionID string) error, log func() *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// An older gx sends no body.
		var req wirelist.ChangedRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		// Before the commit, so a failed commit does not lose the record.
		if err := record(req.Address, req.SessionID); err != nil {
			log().Warn("record the presentation's chat", "address", req.Address, "session", req.SessionID, "error", err)
		}
		// After the record, which the page's refetch reads. Before the commit,
		// which the page does not need.
		publish(wire.Event{Type: wirelist.EventPresentationChanged, Address: req.Address})
		if err := commit(); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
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

func showRoute(docs Docs, latest func(address string) (string, error), log func() *slog.Logger) http.HandlerFunc {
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
			// The presentation is still worth showing without its chat.
			if p.ChatID, err = latest(address); err != nil {
				log().Warn("find the presentation's chat", "address", address, "error", err)
			}
			wire.WriteJSON(w, p)
		}
	}
}
