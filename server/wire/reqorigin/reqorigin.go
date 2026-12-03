// Package reqorigin reads a write's origin off its request.
package reqorigin

import (
	"net/http"

	"github.com/elentok/gx/server/wire"
)

// Of is the one place handlers learn a write's origin. web is true on the web
// mux, whose requests never get to claim another origin.
func Of(r *http.Request, web bool) string {
	switch {
	case web:
		return wire.OriginWeb
	case r.Header.Get(wire.OriginHeader) == wire.OriginTUI:
		return wire.OriginTUI
	default:
		return wire.OriginCLI
	}
}
