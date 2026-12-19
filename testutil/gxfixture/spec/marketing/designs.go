package marketing

import (
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/testutil/gxfixture/spec/slicepages"
	"github.com/elentok/gx/tickets"
)

func addDesigns(sc *spec.Scenario, now time.Time) {
	const (
		oauthName   = "add-oauth-login"
		webhookName = "webhook-retries"
		darkName    = "dark-mode-for-settings"
		oauthAddr   = web + ":" + oauthName
		webhookAddr = api + ":" + webhookName
		darkAddr    = mobile + ":" + darkName
	)
	sc.Epics = append(sc.Epics,
		spec.Epic{Project: web, Name: oauthName, Tickets: []spec.Ticket{
			{ID: "01", Slug: "keep-sign-in-on-the-existing-login-page", Opts: servertest.TicketOpts{Status: "done"}},
			{ID: "02", Slug: "use-the-existing-session-cookie", Opts: servertest.TicketOpts{Status: "done"}},
			{ID: "03", Slug: "return-to-the-original-page-after-sign-in", Opts: servertest.TicketOpts{Status: "done"}},
			{ID: "04", Slug: "offer-a-retry-after-provider-errors", Opts: servertest.TicketOpts{Status: "done"}},
			{ID: "05", Slug: "choose-initial-sign-in-providers"},
			{ID: "06", Slug: "decide-how-to-handle-password-accounts"},
		}},
		spec.Epic{Project: api, Name: webhookName},
		spec.Epic{Project: mobile, Name: darkName},
	)
	sc.DesignSteps = map[string]string{
		oauthAddr:   string(tickets.StepResolveTickets),
		webhookAddr: string(tickets.StepResolveTickets),
		darkAddr:    string(tickets.StepSpec),
	}
	sc.EpicMeta[oauthAddr] = designMeta(now.Add(-48 * time.Hour))
	sc.EpicMeta[webhookAddr] = designMeta(now.Add(-24 * time.Hour))
	sc.EpicMeta[darkAddr] = designMeta(now.Add(-72 * time.Hour))
	sc.EpicBody[oauthAddr] = "# Add OAuth login\n\n## Initial prompt\n\nLet people sign in with Google instead of a password. Keep existing accounts working.\n"
	sc.OpenDesigns = []string{oauthAddr}
	sc.DesignByMap = map[string][]string{oauthAddr: {agentfake.DesignTurnScripted}}
	sc.DesignTextByMap = map[string]string{oauthAddr: oauthOpeningTurn}
	addAuditLogDesign(sc, now)
}

func addAuditLogDesign(sc *spec.Scenario, now time.Time) {
	const (
		name    = "export-audit-log"
		addr    = web + ":" + name
		storage = name + "-impl"
		logAPI  = name + "-impl-2"
		csv     = name + "-impl-3"
	)
	sc.EpicMeta[addr] = designMeta(now.Add(-5 * 24 * time.Hour))
	sc.EpicBody[addr] = "# Export audit log\n"
	slicepages.AddSlices(sc, web, name, []slicepages.Slice{
		{Epic: storage, Title: "Audit event storage", Tickets: []spec.Ticket{
			{ID: "01", Slug: "add-audit-events-table", Opts: servertest.TicketOpts{Title: "Add the audit_events table"}},
			{ID: "02", Slug: "write-audit-events-from-api", Opts: servertest.TicketOpts{Title: "Write audit events from the API layer"}},
		}},
		{Epic: logAPI, Title: "Audit log API", Needs: storage, Tickets: []spec.Ticket{
			{ID: "01", Slug: "add-audit-log-endpoint", Opts: servertest.TicketOpts{Title: "Add the GET /audit-log endpoint"}},
			{ID: "02", Slug: "add-audit-log-cursor-pagination", Opts: servertest.TicketOpts{Title: "Add cursor pagination to the audit log"}},
		}},
		{Epic: csv, Title: "CSV export", Needs: logAPI, Tickets: []spec.Ticket{
			{ID: "01", Slug: "stream-audit-events-as-csv", Opts: servertest.TicketOpts{Title: "Stream audit events as CSV"}},
			{ID: "02", Slug: "add-settings-export-button", Opts: servertest.TicketOpts{Title: "Add an Export button to settings"}},
		}},
		{Epic: name + "-impl-4", Title: "Scheduled export and retention", Needs: csv, Tickets: []spec.Ticket{
			{ID: "01", Slug: "add-nightly-export-job", Opts: servertest.TicketOpts{Title: "Add a nightly export job"}},
			{ID: "02", Slug: "delete-old-audit-events", Opts: servertest.TicketOpts{Title: "Delete audit events older than 400 days"}},
		}},
	})
}

func designMeta(created time.Time) string {
	return "status: open\nkind: map\n" + designStamps(created)
}

func designStamps(created time.Time) string {
	stamp := created.UTC().Format(time.RFC3339)
	return "created_at: " + stamp + "\ndesign_started_at: " + stamp + "\n"
}

const oauthOpeningTurn = "I mapped 6 decisions. Two need you before I can write the spec.\n\n" +
	"❓ **Q1** - **Which providers should sign-in support first?**\n\n" +
	"```gx-question\ntype: options\nrecommended: a\noptions:\n" +
	"  - id: a\n    label: Google only\n    consequence: Start with a single provider.\n" +
	"  - id: b\n    label: Google and GitHub\n    consequence: Give people two ways to sign in at launch.\n" +
	"  - id: c\n    label: 'Google, GitHub and Microsoft'\n    consequence: Support all three providers at launch.\n```\n\n---\n\n" +
	"❓ **Q2** - **What happens to existing password accounts?**\n\n" +
	"```gx-question\ntype: options\nrecommended: a\noptions:\n" +
	"  - id: a\n    label: Keep both login methods\n    consequence: Existing accounts can still use passwords.\n" +
	"  - id: b\n    label: Link by email on the first OAuth sign-in\n    consequence: Match the provider email to an existing password account.\n" +
	"  - id: c\n    label: Move everyone to OAuth\n    consequence: People must use a provider the next time they sign in.\n```"
