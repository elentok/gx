//go:build gxfixture

package prflow

import (
	"net/http"

	"github.com/elentok/gx/server/wire"
)

// PollRoutes is socket-only: `gxfixture gh` runs one watcher tick before it
// returns, instead of waiting for the poll interval.
func PollRoutes(watcher func() *Watcher) []wire.Route {
	return []wire.Route{{
		Pattern: "POST " + PollRoutePath,
		Handler: func(w http.ResponseWriter, r *http.Request) { watcher().Tick(r.Context()) },
	}}
}
