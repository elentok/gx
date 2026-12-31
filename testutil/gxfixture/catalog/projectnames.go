package catalog

import (
	"os"
	"path/filepath"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/findtextseed"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/testutil/gxfixture/spec/judgeseed"
	"github.com/elentok/gx/tickets"
)

// Names of the project-names scenario's rows that tests and flows look up.
const (
	longDesign  = "redesign-the-whole-sidebar-so-that-very-long-design-names-get-cut"
	longEpic    = "implement-the-new-sidebar-rows-with-a-really-long-epic-name-that-wraps"
	longProject = "a-project-with-a-very-long-name-for-the-sidebar"
)

func init() {
	Scenarios["project-names"] = projectNamesScenario()
	Scenarios["find-text"] = findtextseed.Scenario()
	Scenarios["find-text-many"] = findtextseed.ManyScenario()
}

// projectNamesScenario seeds the Default workspace rows the two-line sidebar
// rows and the two-line jump list are checked on: one row per project shape,
// section and status words, two chats and two drafts.
func projectNamesScenario() scenario {
	open := []spec.Ticket{{ID: "01", Slug: "first", Opts: servertest.TicketOpts{}}}
	paused := []spec.Ticket{{ID: "01", Slug: "repair", Opts: servertest.TicketOpts{PauseReason: "iteration-error"}}}
	const perf = "gx:web-performance-regression-alerts"
	designs := []string{"gx:sidebar-project-name", "dotfiles:rebase-mid-implement", "gx:" + longDesign}
	meta := map[string]string{perf: "status: open\nstarted_at: 2026-01-01T10:00:00Z\n"}
	steps := map[string]string{}
	for _, d := range designs {
		meta[d] = "status: open\nkind: map\n"
		steps[d] = string(tickets.StepChart)
	}
	steps["gx:sidebar-project-name"] = string(tickets.StepResolveTickets)
	const home = "home"
	sc := scenario{
		Epics: []spec.Epic{
			{Project: "notes", Name: "ready-follow-ups", Tickets: open},
			{Project: "notes", Name: "notes-design"},
			{Project: "dotfiles", Name: "dotfiles-cleanup", Tickets: open},
			// The One-off agent of gx lands in Other.
			{Project: "gx", Name: "one-offs", Tickets: []spec.Ticket{{ID: "01", Slug: "one-off", Opts: servertest.TicketOpts{}}}},
			{Project: "gx", Name: "sidebar-project-name"},
			{Project: "gx", Name: "web-performance-regression-alerts", Tickets: []spec.Ticket{
				{ID: "01", Slug: "sidebar-rows", Opts: servertest.TicketOpts{}},
				{ID: "02", Slug: "jump-list", Opts: servertest.TicketOpts{}},
			}},
			{Project: "gx", Name: "ready-follow-ups", Tickets: open},
			{Project: "blog", Name: "ready-follow-ups", Tickets: open},
			{Project: "dotfiles", Name: "ready-follow-ups", Tickets: open},
			{Project: "gx", Name: "ready-follow-ups-2", Tickets: open},
			{Project: "dotfiles", Name: "rebase-mid-implement"},
			{Project: "gx", Name: longDesign},
			{Project: "gx", Name: longEpic, Tickets: open},
			{Project: longProject, Name: "epic-in-a-long-project", Tickets: open},
			{Project: "gx", Name: "on-hold-epic", Tickets: open},
			{Project: "blog", Name: "unread-epic", Tickets: paused},
		},
		EpicMeta:    meta,
		DesignSteps: steps,
		// The Needs-you Design ends its first turn on a question.
		DesignByMap: map[string][]string{"gx:sidebar-project-name": {agentfake.DesignTurnRound}},
		OpenDesigns: []string{"gx:sidebar-project-name"},
		Hold:        true,
		Chat:        true,
		Queue:       []string{perf, "gx:one-offs/01"},
		Steps: [][]string{
			{"server", "hold", "gx:on-hold-epic"},
			{"server", "workspaces", "create", home},
			{"server", "workspaces", "move", "notes:ready-follow-ups", home},
			{"server", "workspaces", "move", "dotfiles:dotfiles-cleanup", home},
			{"server", "workspaces", "move", "notes:notes-design", home},
		},
		StoreSeed: markEpicsSeen,
		Sessions: []spec.SessionSpec{
			{Project: "dotfiles", Name: "why does the rebase stall", Prompt: "why does the rebase stall", Read: true},
			{Project: "gx", Name: "quick question about tmux", Prompt: "quick question about tmux", Read: true, NoProject: true},
			{Project: "gx", Name: "why is the jump list slow", Prompt: "why is the jump list slow", Read: true},
			{Project: "dotfiles", Name: "zsh startup is slow", Prompt: "zsh startup is slow", Read: true},
			{Project: "notes", Name: "ideas for the notes app", Prompt: "ideas for the notes app", Read: true, Workspace: home},
		},
		// An image keeps the draft: the server deletes empty drafts at start.
		Drafts:     []spec.Draft{{Project: "gx", Images: 1}},
		ChatDrafts: []spec.ChatDraft{{Project: "blog", Folder: ops.ChatDraftFolderSource}},
	}
	// The Design of notes is not started: no OpenDesigns entry.
	sc.EpicMeta["notes:notes-design"] = "status: open\nkind: map\n"
	sc.DesignSteps["notes:notes-design"] = string(tickets.StepChart)
	judgeseed.AddProjectRows(&sc, "blog", time.Now())
	return sc
}

// markEpicsSeen writes the seen file with its first scan done and nothing seen,
// so a card in Needs you or Merged is unread. The unread epic is the only
// Implementation card in Needs you.
func markEpicsSeen(_, stateDir string) error {
	return os.WriteFile(filepath.Join(stateDir, "epic-seen.json"), []byte(`{"seeded":true,"seen":{}}`), 0o600)
}
