package promoter

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets/promotecopy"
)

// GuardRelaunch wraps the session routes that start a new agent for an old
// session, so no design session of a map starts while a promote of that map is
// unfinished. get is called per request.
func GuardRelaunch(get func() *Promoter, routes []wire.Route) []wire.Route {
	for i, route := range routes {
		if route.Pattern == "POST /v1/sessions/resume" || route.Pattern == "POST /v1/sessions/switch" {
			routes[i].Handler = guardRelaunch(get, route.Handler)
			routes[i].WebHandler = guardRelaunch(get, route.WebHandler)
		}
	}
	return routes
}

func guardRelaunch(get func() *Promoter, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		// A decoder, as the wrapped handlers use, so no body they accept gets
		// past. A bad one is theirs to refuse.
		var req struct {
			ID string `json:"id"`
		}
		_ = json.NewDecoder(bytes.NewReader(body)).Decode(&req)

		p := get()
		addr, copied := p.unfinishedOf(req.ID)
		if addr == "" {
			next(w, r)
			return
		}
		if !copied() {
			// Held over the call: a promote lists the sessions under this lock, so
			// it stops the one started here.
			defer p.host.LockOpen(addr)()
			if !copied() {
				next(w, r)
				return
			}
		}
		wire.WriteJSON(w, sessions.Refusal(ops.ReasonPromoteUnfinished,
			fmt.Sprintf("a promote of %s is unfinished", addr)))
	}
}

// unfinishedOf gives the map address of the design session id, and a check for a
// saved copy of that map. addr is "" for any other session. The check needs no
// map folder, as the copy can outlive it.
func (p *Promoter) unfinishedOf(id string) (addr string, copied func() bool) {
	addr = p.host.SessionDesign(id)
	project, epic, refused := SplitEpicAddr(addr)
	if refused != nil {
		return "", nil
	}
	dir, err := p.projects.Dir(project)
	if err != nil {
		return "", nil
	}
	return addr, func() bool {
		exists, err := promotecopy.Exists(dir, epic)
		if err != nil {
			p.log.Warn("check for an unfinished promote", "design", addr, "err", err)
		}
		return exists || err != nil
	}
}
