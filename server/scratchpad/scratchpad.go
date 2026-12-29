package scratchpad

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

// Scratchpad serves the Scratchpad routes.
type Scratchpad struct {
	log    *slog.Logger
	store  *Store
	events *broker.Broker
}

// NewScratchpad builds the routes' state.
func NewScratchpad(log *slog.Logger, stateDir string, events *broker.Broker) *Scratchpad {
	return &Scratchpad{log: log, store: New(stateDir), events: events}
}

func (p *Scratchpad) serverError(w http.ResponseWriter, err error) {
	p.log.Error("scratchpad", "err", err)
	http.Error(w, err.Error(), http.StatusInternalServerError)
}

func (p *Scratchpad) read(w http.ResponseWriter) {
	pad, err := p.store.Read()
	if err != nil {
		p.serverError(w, err)
		return
	}
	wire.WriteJSON(w, ops.ScratchpadResult{Pad: &pad})
}

func (p *Scratchpad) save(w http.ResponseWriter, r *http.Request) {
	var req ops.ScratchpadSaveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	res, err := p.store.Save(req)
	if err != nil {
		p.serverError(w, err)
		return
	}
	if !res.Refused {
		p.events.Publish(wire.EventScratchpadChanged, "")
	}
	wire.WriteJSON(w, res)
}

// Routes lists the Scratchpad routes, both web-only. The getter is called per
// request, so a route can be listed before its Scratchpad is built.
func Routes(get func() *Scratchpad) []wire.Route {
	return []wire.Route{
		{Pattern: "POST /v1/scratchpad/read", Web: wire.WebWrite,
			WebHandler: func(w http.ResponseWriter, _ *http.Request) { get().read(w) }},
		{Pattern: "POST /v1/scratchpad/save", Web: wire.WebWrite,
			WebHandler: func(w http.ResponseWriter, r *http.Request) { get().save(w, r) }},
	}
}
