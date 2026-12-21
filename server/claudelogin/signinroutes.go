package claudelogin

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/elentok/gx/server/wire"
	loginwire "github.com/elentok/gx/server/wire/claudelogin"
)

const (
	pathSignIn  = "/v1/web/claude-login/sign-in/"
	codeBodyMax = 8 << 10
)

// signInRoutes are web-only, as their answers carry the sign-in link.
func signInRoutes(get func() *Login) []wire.Route {
	h := func(f func(*Login, http.ResponseWriter, *http.Request)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			f(get(), w, r)
		}
	}
	return []wire.Route{
		{Pattern: "POST " + pathSignIn + "start", Web: wire.WebWrite, WebHandler: h(startRoute)},
		{Pattern: "POST " + pathSignIn + "code", Web: wire.WebWrite, WebHandler: h(codeRoute)},
		{Pattern: "POST " + pathSignIn + "cancel", Web: wire.WebWrite, WebHandler: h(cancelRoute)},
		{Pattern: "GET " + pathSignIn, Web: wire.WebReadPrefix, WebHandler: h(readRoute)},
	}
}

func startRoute(l *Login, w http.ResponseWriter, _ *http.Request) {
	// The error is not logged or served: nothing of the sign-in process is.
	if _, err := l.signIn.Start(); err != nil {
		http.Error(w, "sign-in unavailable", http.StatusInternalServerError)
		return
	}
	answerSignIn(l, w, nil)
}

func codeRoute(l *Login, w http.ResponseWriter, r *http.Request) {
	var body loginwire.ClaudeSignInCode
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, codeBodyMax)).Decode(&body); err != nil {
		http.Error(w, "bad JSON", http.StatusBadRequest)
		return
	}
	answerSignIn(l, w, l.signIn.SubmitCode(strings.TrimSpace(body.Code)))
}

func cancelRoute(l *Login, w http.ResponseWriter, _ *http.Request) {
	answerSignIn(l, w, l.signIn.Cancel())
}

func readRoute(l *Login, w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != pathSignIn {
		http.NotFound(w, r)
		return
	}
	answerSignIn(l, w, nil)
}

// answerSignIn answers with the sign-in as it is now, and err as its refusal.
func answerSignIn(l *Login, w http.ResponseWriter, err error) {
	var res loginwire.ClaudeSignInResult
	switch {
	case err == nil:
	case errors.Is(err, ErrNoSignIn):
		res.Reason = loginwire.ReasonSignInNone
	case errors.Is(err, ErrSignInChecking):
		res.Reason = loginwire.ReasonSignInChecking
	case errors.Is(err, ErrSignInSaved):
		res.Reason = loginwire.ReasonSignInSaved
	case errors.Is(err, ErrSignInKeychainLocked):
		res.Reason = loginwire.ReasonClaudeKeychainLocked
	default:
		http.Error(w, "sign-in unavailable", http.StatusInternalServerError)
		return
	}
	res.Refused = res.Reason != ""
	if s, ok := l.signIn.Read(); ok {
		res.SignIn = &loginwire.ClaudeSignIn{
			ID: s.ID, State: loginwire.ClaudeSignInState(s.State), Link: s.Link,
			Problem: s.Problem, Reason: s.Reason, Email: s.Email, Plan: s.Plan,
			TicketsWaiting: s.TicketWaiting,
		}
	}
	wire.WriteJSON(w, res)
}
