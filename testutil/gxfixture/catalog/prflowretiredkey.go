package catalog

import "github.com/elentok/gx/server/servertest"

func init() {
	// pr-flow-retired-key: a project whose project.json still holds the retired
	// skills.pr-text key beside keys that stay, for the notice that removes it.
	Scenarios["pr-flow-retired-key"] = scenario{
		Epics: []epic{{Project: project, Name: "retired-key-epic", Tickets: []ticket{
			{ID: "01", Slug: "waiting", Opts: servertest.TicketOpts{}},
		}}},
		ProjectExtra: map[string]string{
			project: `,"max-agents":1,"skills":{"pr-text":"my-pr-text","ci-fix":["my-ci-fix"]}`,
		},
		Hold: true,
	}
}
