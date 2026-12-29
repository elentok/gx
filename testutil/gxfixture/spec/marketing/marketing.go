// Package marketing seeds the fixture for the marketing walkthrough.
package marketing

import (
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/testutil/gxfixture/spec/judgeseed"
	"github.com/elentok/gx/testutil/gxfixture/spec/statspage"
)

const (
	web    = "acme-web"
	api    = "acme-api"
	mobile = "acme-mobile"

	oauth      = "oauth-groundwork"
	billing    = "billing-page-polish"
	push       = "push-token-refresh"
	offline    = "offline-cache"
	policy     = "rate-limit-policy"
	middleware = "rate-limit-middleware"
)

func stampAt(now time.Time, offset time.Duration) string {
	return now.Add(offset).UTC().Format(time.RFC3339)
}

// Scenario builds the marketing seed relative to the fixture's clock.
func Scenario(now time.Time) spec.Scenario {
	sc := spec.Scenario{
		Epics: []spec.Epic{
			{Project: web, Name: oauth, Tickets: []spec.Ticket{
				{ID: "01", Slug: "create-the-oauth-client-config", Opts: servertest.TicketOpts{
					Title:     "Create the OAuth client config",
					Status:    "done",
					ClaimedAt: stampAt(now, -90*time.Minute),
					DoneAt:    stampAt(now, -30*time.Minute),
				}},
				{ID: "02", Slug: "add-google-sign-in-button", Opts: servertest.TicketOpts{Title: "Add Google sign-in button"}},
				{ID: "03", Slug: "store-refresh-tokens", Opts: servertest.TicketOpts{Title: "Store refresh tokens"}},
				{ID: "04", Slug: "add-the-session-expiry-check", Opts: servertest.TicketOpts{
					Title:     "Add the session expiry check",
					BlockedBy: []string{"03"},
				}},
			}},
			{Project: web, Name: billing, Tickets: []spec.Ticket{
				{ID: "01", Slug: "clarify-next-billing-date", Opts: servertest.TicketOpts{Title: "Clarify the next billing date"}},
				{ID: "02", Slug: "improve-invoice-empty-state", Opts: servertest.TicketOpts{Title: "Improve the invoice empty state"}},
			}},
			{Project: mobile, Name: push, Tickets: []spec.Ticket{
				{ID: "01", Slug: "sync-rotated-push-tokens", Opts: servertest.TicketOpts{Title: "Sync rotated push tokens"}},
				{ID: "02", Slug: "retry-push-token-registration", Opts: servertest.TicketOpts{Title: "Retry push token registration"}},
			}},
			{Project: mobile, Name: offline, Tickets: []spec.Ticket{
				{ID: "01", Slug: "cache-recent-content-offline", Opts: servertest.TicketOpts{Title: "Cache recent content for offline use"}},
				{ID: "02", Slug: "refresh-cached-content-on-reconnect", Opts: servertest.TicketOpts{Title: "Refresh cached content on reconnect"}},
			}},
			{Project: api, Name: policy, Tickets: []spec.Ticket{
				{ID: "01", Slug: "document-request-limits-by-plan", Opts: servertest.TicketOpts{Title: "Document request limits by plan"}},
			}},
			{Project: api, Name: middleware, Tickets: []spec.Ticket{
				{ID: "01", Slug: "enforce-request-limits-by-plan", Opts: servertest.TicketOpts{Title: "Enforce request limits by plan"}},
				{ID: "02", Slug: "return-retry-after-on-rate-limits", Opts: servertest.TicketOpts{Title: "Return Retry-After on rate-limited requests"}},
			}},
		},
		EpicMeta: map[string]string{
			web + ":" + oauth:      "status: open\nstarted_at: " + stampAt(now, -40*time.Minute) + "\n",
			mobile + ":" + push:    "status: open\nstarted_at: " + stampAt(now, -15*time.Minute) + "\n",
			api + ":" + policy:     "status: open\n",
			api + ":" + middleware: "status: open\nblocked_by: [" + policy + "]\ncreated_at: " + stampAt(now, -2*time.Hour) + "\n",
		},
		EpicBody: map[string]string{
			api + ":" + policy:     "# Define API request limits by plan\n",
			api + ":" + middleware: "# Apply rate limits to API requests\n",
		},
		DesignSteps: map[string]string{},
		Queue:       []string{web + ":" + oauth, web + ":" + billing, mobile + ":" + push, mobile + ":" + offline},
		ProjectExtra: map[string]string{
			web:    `,"max-agents":2`,
			mobile: `,"max-agents":1`,
		},
		Config:            []string{"execution-queue.max-agents=6", "budget.claude-spend-warn-below=0"},
		Hold:              true,
		PendingMigrations: []string{"spend-store-import"},
		ClaudePoll:        true,
		GatewaySpend:      weeklyGatewaySpend,
	}
	judgeseed.AddJudgingFollowUp(&sc, api, "Retry storms on webhook timeouts", 6*time.Minute, now, doneFollowUps(statspage.NewBuilder(now), api))
	addDesigns(&sc, now)
	addInitiative(&sc, now)
	addFollowUps(&sc, now)
	addHistory(&sc, now)
	return sc
}
