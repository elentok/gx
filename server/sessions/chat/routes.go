package chat

import (
	"encoding/json"
	"net/http"

	"github.com/elentok/gx/server/wire"
)

// Routes lists the chat endpoints. The getter is called per request, so a
// route can be listed before its Chat is built.
func Routes(get func() *Chat) []wire.Route {
	read := func(h func(*Chat, http.ResponseWriter, *http.Request)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { h(get(), w, r) }
	}
	return []wire.Route{
		{Pattern: "GET /v1/sessions/chat", Web: wire.WebRead, Handler: read((*Chat).read)},
		{Pattern: "GET /v1/sessions/chat/archive", Web: wire.WebRead, Handler: read((*Chat).archiveRead)},
		{Pattern: "GET /v1/sessions/transcript", Handler: read((*Chat).transcriptRead)},
	}
}

// WriteRefusal answers with the refusal as JSON under a 4xx status, so a
// caller can read its reason.
func WriteRefusal(w http.ResponseWriter, res wire.SessionResult) {
	status := http.StatusBadRequest
	if res.Reason == wire.ReasonSessionUnknown {
		status = http.StatusNotFound
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(res)
}
