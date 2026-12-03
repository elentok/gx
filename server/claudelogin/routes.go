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
			// The error only says why the outcome is unknown.
			outcome, _ := get().CheckAgain(r.Context())
			wire.WriteJSON(w, loginwire.ClaudeCheckResult{
				Result: loginwire.ClaudeCheckOutcome(outcome), Message: checkMessages[outcome],
			})
		},
	}}, signInRoutes(get)...)
}
