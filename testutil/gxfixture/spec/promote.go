package spec

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicwrite"
	"github.com/elentok/gx/transcript"
)

// The map each promote scenario seeds, and the workspace and worktree files of
// the full ones.
const (
	PromoteMap             = "promote-design"
	PromoteWorkspace       = "promoting"
	PromoteCommittedFile   = "work/committed.txt"
	PromoteUncommittedFile = "work/uncommitted.txt"
)

const promoteAddr = project + ":" + PromoteMap

const codexDefault = `,"agents":{"default-harness":"codex"}`

// headedPrompt has no text under "## Destination": with text there gx reads a
// Destination section, and a charted Design cannot be promoted.
const headedPrompt = "Plan the move to offline sync.\n\n## Destination\n## Goal\n\nA phone with no network keeps working."

// SeededImagesList is the Images: list of the n images EpicImages seeds into the
// demo project's epic.
func SeededImagesList(epicName string, n int) string {
	names := make([]string, n)
	for i := range names {
		names[i] = transcript.SavedImageName(i+1, fmt.Sprintf("%08x", i+1), ".png")
	}
	return epicwrite.ImagesList(names, strings.Join([]string{RootToken, "data/gx/tickets", project, epicName, "images"}, "/"))
}

// promoteMapScenario is an uncharted map at the Chart step with no live session.
func promoteMapScenario(prompt string, images int) scenario {
	body := "## Initial prompt\n\n" + prompt + "\n"
	if images > 0 {
		body += "\n" + SeededImagesList(PromoteMap, images) + "\n"
	}
	return scenario{
		Epics:       []epic{{project, PromoteMap, nil}},
		DesignSteps: map[string]string{promoteAddr: string(tickets.StepChart)},
		EpicMeta:    map[string]string{promoteAddr: mapMeta(string(tickets.StepChart))},
		EpicBody:    map[string]string{promoteAddr: body},
		EpicImages:  map[string]int{promoteAddr: images},
	}
}

func openPromoteDesign(sc *scenario) {
	sc.DesignByMap = map[string][]string{promoteAddr: {agentfake.DesignTurnPlain}}
	sc.OpenDesigns = []string{promoteAddr}
}

// PromoteWebScenario is an uncharted Design with a live design session.
func PromoteWebScenario() scenario {
	sc := promoteMapScenario("Plan the move to offline sync.", 0)
	openPromoteDesign(&sc)
	return sc
}

// PromoteHooksScenario adds two images and the test hooks; a flow may restart
// the server.
func PromoteHooksScenario() scenario {
	sc := promoteMapScenario("Plan the move to offline sync.", 2)
	openPromoteDesign(&sc)
	sc.ForkHooks, sc.ServerStops = true, true
	return sc
}

// PromoteClaudeScenario holds everything a promote must carry over or discard.
func PromoteClaudeScenario() scenario {
	sc := promoteMapScenario(headedPrompt, 2)
	openPromoteDesign(&sc)
	sc.Steps = [][]string{
		{"server", "workspaces", "create", PromoteWorkspace},
		{"server", "workspaces", "move", promoteAddr, PromoteWorkspace},
	}
	sc.PostStart = dirtyPromoteWorktree
	return sc
}

// PromoteCodexScenario is PromoteClaudeScenario run by Codex.
func PromoteCodexScenario() scenario {
	sc := PromoteClaudeScenario()
	sc.Codex = true
	sc.ProjectExtra = map[string]string{project: codexDefault}
	return sc
}

// PromoteNoAgentScenario has a live Claude design session in a Codex project, so
// --hide-codex fails every new session. OpenDesigns would start a Codex one.
func PromoteNoAgentScenario() scenario {
	sc := promoteMapScenario("Plan the move to offline sync.", 0)
	sc.Codex, sc.Chat, sc.ServerStops = true, true, true
	sc.ProjectExtra = map[string]string{project: codexDefault}
	sc.Sessions = []sessionSpec{{Project: project, Harness: "claude", Prompt: "hello", Link: promoteAddr, Read: true}}
	return sc
}

// dirtyPromoteWorktree leaves one commit and one uncommitted file in the design
// worktree.
func dirtyPromoteWorktree(env output.PostStartEnv) (*output.WorktreeDiffOutput, error) {
	out, err := env.Gx(env.Repo, "designs", "worktree", promoteAddr, "--json")
	if err != nil {
		return nil, fmt.Errorf("design worktree: %w\n%s", err, out)
	}
	var res struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(out, &res); err != nil || res.Path == "" {
		return nil, fmt.Errorf("design worktree path in %q: %v", out, err)
	}
	write := func(name string) error {
		full := filepath.Join(res.Path, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		return os.WriteFile(full, []byte(name+"\n"), 0o644)
	}
	if err := write(PromoteCommittedFile); err != nil {
		return nil, err
	}
	if err := env.Git(res.Path, "add", PromoteCommittedFile); err != nil {
		return nil, err
	}
	if err := env.Git(res.Path, "commit", "-m", "design notes"); err != nil {
		return nil, err
	}
	return nil, write(PromoteUncommittedFile)
}
