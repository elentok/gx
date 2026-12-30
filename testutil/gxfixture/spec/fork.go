package spec

import (
	"strings"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/tickets"
)

// WorkspaceFork is the workspace the fork scenarios put their sources and drafts in.
const WorkspaceFork = "fork-ws"

// forkDesign is the map of the live Design session fork-source holds.
const forkDesign = project + ":fork-design"

// Briefs of the chat-draft scenario, short and different so a flow can tell
// which draft a new chat's first prompt came from.
const (
	BriefForkClaude   = "Brief of the Claude draft"
	BriefForkCodex    = "Brief of the Codex draft"
	BriefForkWorktree = "Brief of the worktree draft"
)

// forkWorkspaceStep creates fork-ws before the sessions are seeded.
var forkWorkspaceStep = []string{"server", "workspaces", "create", WorkspaceFork}

// ForkSourceScenario is fork-ws holding a plain Claude chat, a plain Codex
// chat and a live Design session: the sources a Fork starts from.
func ForkSourceScenario() scenario {
	return scenario{
		Epics:       []epic{{project, "fork-design", nil}},
		EpicMeta:    map[string]string{forkDesign: "status: open\nkind: map\n"},
		DesignSteps: map[string]string{forkDesign: string(tickets.StepResolveTickets)},
		DesignByMap: map[string][]string{forkDesign: {agentfake.DesignTurnPlain}},
		OpenDesigns: []string{forkDesign},
		Chat:        true,
		Codex:       true,
		ForkHooks:   true,
		// The fakes' full model lists, so the picker shows More models and an Effort row.
		Commands:     &agentfake.ProbeConfig{Models: forkSourceModels()},
		ModelFakes:   true,
		ProjectExtra: map[string]string{project: forkSourceAgents},
		Sessions: []sessionSpec{
			{Project: project, Prompt: "hello", Read: true, Workspace: WorkspaceFork},
			{Project: project, Harness: "codex", Prompt: "hello", Read: true, Workspace: WorkspaceFork},
		},
		Steps: [][]string{
			forkWorkspaceStep,
			{"server", "workspaces", "move", forkDesign, WorkspaceFork},
		},
	}
}

// forkSourceAgents is modelSwitchAgents with the strongest Claude tier on Medium effort,
// the mock's draft effort.
var forkSourceAgents = strings.Replace(modelSwitchAgents,
	`"strongest":{"model":"opus","effort":"high"}`, `"strongest":{"model":"opus","effort":"medium"}`, 1)

// forkSourceModels is the Codex rows of the model-switch list and the Claude rows
// of the draft picker mock (08-picker-mock-review-update): the same set, with no
// "default" or "mystery" row. Only fork-source has them: other scenarios count the shared defaults.
func forkSourceModels() []agentfake.ProbeModel {
	all := []string{"low", "medium", "high", "xhigh"}
	var models []agentfake.ProbeModel
	for _, id := range []string{
		"claude-haiku-5-5", "claude-opus-5-5", "claude-sonnet-5-5", "claude-fable-5-2",
		"claude-haiku-4-5", "claude-opus-5", "claude-opus-4-8", "claude-opus-4-7", "claude-opus-4-6",
		"claude-sonnet-5", "claude-fable-5-1", "claude-fable-5",
	} {
		models = append(models, agentfake.ProbeModel{Value: id, ID: id, Efforts: all, Harness: "claude"})
	}
	// The Codex dialog mock lists GPT-5.5-Codex with More models (2): no newer family
	// than 5.5, so the 6-mini and 5.6 rows stay out.
	for _, m := range modelSwitchModels() {
		if m.Harness == "codex" && m.ID != "gpt-6-mini" && m.ID != "gpt-5.6-codex" {
			models = append(models, m)
		}
	}
	return models
}

// ChatDraftScenario is fork-ws holding three chat drafts to start: Claude,
// Codex, and a Claude one with a new-worktree folder for the Start-failure flow.
// It serves the command lists, with a `feature` worktree of demo that holds
// FeatureSkill, for the Brief's menu.
func ChatDraftScenario() scenario {
	sc := scenario{
		Epics:     []epic{{project, "chat-draft-epic", []ticket{{"01", "first", servertest.TicketOpts{}}}}},
		ForkHooks: true,
		Codex:     true,
		// A started chat's typed first prompt gets a transcript record, so its page shows it.
		Chat: true,
		ChatDrafts: []ChatDraft{
			{Project: project, Name: "claude-draft", Harness: "claude", Model: StrongestModel, Effort: "max",
				Folder: ops.ChatDraftFolderSource, Brief: BriefForkClaude, Workspace: WorkspaceFork},
			{Project: project, Name: "codex-draft", Harness: "codex", Model: "gpt-5.5-codex", Effort: "high",
				Folder: ops.ChatDraftFolderSource, Brief: BriefForkCodex, Workspace: WorkspaceFork},
			{Project: project, Name: "worktree-draft", Harness: "claude", Model: StrongestModel, Effort: "max",
				Folder: ops.ChatDraftFolderWorktree, Brief: BriefForkWorktree, Workspace: WorkspaceFork},
		},
		Steps: [][]string{forkWorkspaceStep},
	}
	withCommandFakes(&sc, "", false)
	return sc
}
