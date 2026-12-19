package marketing

import (
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	initiativeseed "github.com/elentok/gx/testutil/gxfixture/spec/initiative"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/initiative"
)

const (
	teamWorkspaces = "team-workspaces"
	accounts       = "accounts-and-login"
	invites        = "invites-and-roles"
)

func addInitiative(sc *spec.Scenario, now time.Time) {
	const evidence = "Pilot users signed in with their existing accounts and returned to the workspace they last opened."
	sections := initiativeseed.Sections{
		Destination: "Teams can share a workspace, manage who has access, and pay for it together.",
		Milestones: []initiative.Milestone{
			{Slug: accounts, Name: "Accounts and login", Goal: "Sign in and open a workspace with an existing account.", Design: accounts},
			{Slug: invites, Name: "Invites and roles", Goal: "Invite teammates and give them the right access.", Design: invites},
			{Slug: "billing", Name: "Billing", Goal: "Let workspace owners manage seats, payment, and invoices."},
		},
		Assumptions: []initiative.Assumption{
			{N: 1, Text: "People can keep their existing accounts when they join a shared workspace.", TestedBy: accounts, State: initiative.StateConfirmed, Evidence: evidence},
		},
		Deferred: []initiative.DeferredItem{
			{Item: "Workspace switcher", To: invites, Why: "It matters once an account can join a second team.", From: accounts, State: initiative.DeferredOpen},
		},
		Gate: []initiative.GateLine{
			{Kind: initiative.GateHeading, Slug: accounts},
			{Kind: initiative.GateOutcome, Outcome: initiative.OutcomeContinue},
			{Kind: initiative.GateAssumption, N: 1, State: initiative.StateConfirmed, Evidence: evidence},
			{Kind: initiative.GateTaught, Text: "Returning users expect to pick up in their last workspace after sign-in."},
			{Kind: initiative.GatePlacement, Text: "Move the workspace switcher to Invites and roles."},
		},
	}
	sc.Epics = append(sc.Epics, spec.Epic{Project: web, Name: teamWorkspaces}, spec.Epic{Project: web, Name: invites})
	sc.EpicMeta[web+":"+teamWorkspaces] = "status: open\nkind: initiative\ncreated_at: " + now.Add(-9*24*time.Hour).UTC().Format(time.RFC3339) + "\n"
	sc.EpicBody[web+":"+teamWorkspaces] = sections.Body("Team workspaces")
	sc.EpicMeta[web+":"+invites] = initiativeseed.DesignMeta(teamWorkspaces, invites) + designStamps(now.Add(-time.Hour))
	sc.EpicBody[web+":"+invites] = "# Invites and roles\n\n## Initial prompt\n\nLet workspace owners invite people by email and choose what they can access.\n"
	sc.DesignSteps[web+":"+invites] = string(tickets.StepChart)
	archiveAccountsMilestone(sc, now)
}

func archiveAccountsMilestone(sc *spec.Scenario, now time.Time) {
	stamp := func(offset time.Duration) string { return now.Add(offset).UTC().Format(time.RFC3339) }
	archived := "archived_at: " + stamp(-5*time.Hour) + "\n"
	design, impl := initiativeseed.ImplEpicOf(teamWorkspaces, accounts, accounts)
	impl.Tickets = []spec.Ticket{
		{ID: "01", Slug: "reuse-existing-accounts-for-workspaces", Opts: servertest.TicketOpts{
			Title: "Reuse existing accounts for workspaces", Status: "done", ClaimedAt: stamp(-12 * time.Hour), DoneAt: stamp(-10 * time.Hour),
			ElapsedTime: 960, TotalTokens: 36000, ActualCost: 1.35,
		}},
		{ID: "02", Slug: "return-to-the-last-workspace-after-login", Opts: servertest.TicketOpts{
			Title: "Return to the last workspace after login", Status: "done", ClaimedAt: stamp(-10 * time.Hour), DoneAt: stamp(-8 * time.Hour),
			ElapsedTime: 720, TotalTokens: 28000, ActualCost: 0.94,
		}},
	}
	sc.Archived = append(sc.Archived,
		spec.ArchivedEpic{
			Project: web, Name: accounts, Full: true,
			Meta: design + "design_step: done\n" + designStamps(now.Add(-8*24*time.Hour)) + archived,
			Body: "# Accounts and login\n\n## Spec\n\nKeep existing accounts and take people back to their last workspace after sign-in.\n",
		},
		spec.ArchivedEpic{
			Project: web, Name: impl.Name, Full: true, Tickets: impl.Tickets,
			Meta: initiativeseed.ImplMergedMeta(now.Add(-6*time.Hour)) + "started_at: " + stamp(-12*time.Hour) + "\n" + archived,
			Body: "# Workspace sign-in\n\n## Summary\n\nExisting accounts can open shared workspaces. After signing in, people return to the last workspace they used.\n",
		},
	)
}
