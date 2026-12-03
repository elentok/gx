package claudelogin

import (
	"net/http"

	"github.com/elentok/gx/server/wire"
	loginwire "github.com/elentok/gx/server/wire/claudelogin"
)

var checkMessages = map[Outcome]string{
	OutcomeLocked:  "Still locked.",
	OutcomeUnknown: "Could not check the login. gx tries again.",
}

// Routes lists "Check again" and the sign-in routes. They are web-only, with no
// socket handler (see docs/adr/0028-server-api-mirrors-the-cli.md). The getter
// is called per request.
func Routes(get func() *Login) []wire.Route {
	return append([]wire.Route{{
		Pattern: "POST /v1/web/claude-login/check", Web: wire.WebWrite,
		WebHandler: func(w http.ResponseWriter, r *http.Request) {
			l := get()
			waiting := l.ticketsWaiting()
			// The error only says why the outcome is unknown.
			outcome, _ := l.CheckAgain(r.Context())
			res := loginwire.ClaudeCheckResult{
				Result: loginwire.ClaudeCheckOutcome(outcome), Message: checkMessages[outcome],
			}
			if outcome == OutcomeOK {
				st := l.Status()
				res.Email, res.Plan, res.TicketsWaiting = st.Email, st.Plan, waiting
			}
			wire.WriteJSON(w, res)
		},
	}}, signInRoutes(get)...)
}
