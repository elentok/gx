package limits

import "github.com/elentok/gx/server/wire"

// limitsVisiblyChanged reports whether a window result changes what the menu
// shows: a new or changed window.
func limitsVisiblyChanged(r *wire.LimitResult) bool {
	return r != nil && (r.Outcome == wire.LimitNew || r.Outcome == wire.LimitChanged)
}
