// Package linkstar stars and unstars the links of a Chat session.
package linkstar

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/chatlink"
)

// Starrer serves POST /v1/sessions/star-link and unstar-link.
type Starrer struct {
	Sessions *sessions.Manager
	Chat     *chat.Chat
}

// Routes lists the star routes. The getter is called per request.
func Routes(get func() *Starrer) []wire.Route {
	handle := func(change func(*Starrer, chatlink.StarRequest) (wire.SessionResult, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var req chatlink.StarRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			res, err := change(get(), req)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			wire.WriteJSON(w, res)
		}
	}
	return []wire.Route{
		{Pattern: "POST /v1/sessions/star-link", Web: wire.WebWrite, Handler: handle((*Starrer).Star)},
		{Pattern: "POST /v1/sessions/unstar-link", Web: wire.WebWrite, Handler: handle((*Starrer).Unstar)},
	}
}

// Star saves a link of the chat's list, with its label. A starred link keeps
// its place.
func (s *Starrer) Star(req chatlink.StarRequest) (wire.SessionResult, error) {
	dir, meta, res, err := s.chatSession(req.ID)
	if res.Refused || err != nil {
		return res, err
	}
	// Read before the lock: a long transcript must not hold up every meta write.
	listed, err := s.Chat.ListedLinks(req.ID, dir, meta.ChatMeta())
	if err != nil {
		return wire.SessionResult{}, err
	}
	i := slices.IndexFunc(listed, hasURL(req.URL))
	if i < 0 {
		return sessions.Refusal(wire.ReasonSessionNoLink, fmt.Sprintf("%s is not a link of session %s", req.URL, req.ID)), nil
	}
	link := listed[i]
	link.Starred = true
	return s.save(req.ID, func(stars []chatlink.Link) ([]chatlink.Link, bool) {
		if slices.ContainsFunc(stars, hasURL(req.URL)) {
			return stars, false
		}
		return append([]chatlink.Link{link}, stars...), true
	})
}

// Unstar removes a link's star; with none it changes nothing.
func (s *Starrer) Unstar(req chatlink.StarRequest) (wire.SessionResult, error) {
	if _, _, res, err := s.chatSession(req.ID); res.Refused || err != nil {
		return res, err
	}
	return s.save(req.ID, func(stars []chatlink.Link) ([]chatlink.Link, bool) {
		n := len(stars)
		stars = slices.DeleteFunc(stars, hasURL(req.URL))
		return stars, len(stars) != n
	})
}

// chatSession resolves a Chat session, or refuses any other.
func (s *Starrer) chatSession(id string) (string, sessions.Meta, wire.SessionResult, error) {
	if strings.HasPrefix(id, queue.AgentIDPrefix) {
		return "", sessions.Meta{}, sessions.Refusal(wire.ReasonSessionQueue, fmt.Sprintf("session %s is a Queue agent", id)), nil
	}
	dir, meta, res, err := s.Sessions.SessionDir(id)
	if res.Refused || err != nil {
		return "", sessions.Meta{}, res, err
	}
	if !meta.IsPlainChat() {
		return "", sessions.Meta{}, sessions.Refusal(wire.ReasonSessionNotPlain, fmt.Sprintf("session %s is not a plain chat", id)), nil
	}
	return dir, meta, res, nil
}

// save applies edit to the stars on record, and announces the session only
// when edit reports a change.
func (s *Starrer) save(id string, edit func([]chatlink.Link) ([]chatlink.Link, bool)) (wire.SessionResult, error) {
	dir, _, res, err := s.Sessions.SessionDir(id)
	if res.Refused || err != nil {
		return res, err
	}
	var info wire.SessionInfo
	if err := s.Sessions.UpdateSessionMeta(dir, id, func(m *sessions.Meta) bool {
		stars, changed := edit(m.LinkStars)
		if changed {
			m.LinkStars = stars
		}
		info = m.Info()
		return changed
	}); err != nil {
		return wire.SessionResult{}, err
	}
	return wire.SessionResult{Session: &info}, nil
}

func hasURL(url string) func(chatlink.Link) bool {
	return func(l chatlink.Link) bool { return l.URL == url }
}
