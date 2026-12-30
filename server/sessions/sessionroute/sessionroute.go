// Package sessionroute holds what the small session route packages share: the
// JSON handler, the start of a chat with a fixed name and the refusals of a
// session their route does not serve. It is apart from server/sessions and
// server/wire, which are at their size limits.
package sessionroute

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
)

// Decode serves a route that decodes its JSON body, calls call and writes the
// answer as JSON.
func Decode[Req, Res any](call func(Req) (Res, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req Req
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		res, err := call(req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		wire.WriteJSON(w, res)
	}
}

// RefuseQueue refuses the id of a Queue agent, and says whether it did.
func RefuseQueue(id string) (wire.SessionResult, bool) {
	if !strings.HasPrefix(id, queue.AgentIDPrefix) {
		return wire.SessionResult{}, false
	}
	return sessions.Refusal(wire.ReasonSessionQueue, fmt.Sprintf("session %s is a Queue agent", id)), true
}

// RefuseNotPlain refuses a session that is not a plain chat, and says whether
// it did.
func RefuseNotPlain(id string, meta sessions.Meta) (wire.SessionResult, bool) {
	if meta.IsPlainChat() {
		return wire.SessionResult{}, false
	}
	return sessions.Refusal(wire.ReasonSessionNotPlain, fmt.Sprintf("session %s is not a plain chat", id)), true
}
