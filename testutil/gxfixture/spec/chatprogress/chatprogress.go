// Package chatprogress is the chat-progress scenario: the promote scenario (the
// agents one plus Codex, Queue agent and Design sessions) with a step list and
// links on its first Claude chat.
package chatprogress

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/testutil/gxfixture/bgtx"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

// Shapes are the --shape values; the first is the default.
var Shapes = []string{"building", "stopped", "finished"}

// The seeded values, which the tests and later flows look for.
const (
	Line       = "2 of 4: Add the settings page"
	StopReason = "checks cannot run, node_modules is missing"

	PRLabel     = "PR #481 Add the settings page"
	PRURL       = "https://github.com/acme/web/pull/481"
	IssueLabel  = "WEB-212"
	IssueURL    = "https://acme.atlassian.net/browse/WEB-212"
	ActionsURL  = "https://github.com/acme/web/actions/runs/99121"
	ChakraLabel = "Chakra drawer docs"
	ChakraURL   = "https://chakra-ui.com/docs/components/drawer"
	OutputURL   = "https://ci.acme.dev/logs/5530"
)

// fillers is enough later messages to push the first link out of the chat read.
const fillers = 300

// Scenario is the chat-progress scenario in the given shape.
func Scenario(shape string) (spec.Scenario, bool) {
	if !slices.Contains(Shapes, shape) {
		return spec.Scenario{}, false
	}
	sc := spec.PromoteScenario()
	chat := sc.Sessions[0]
	// The transcript holds the links, and only a listed link can be starred.
	chat.BgSeed = transcript
	chat.Gx = gxCommands(shape)
	sc.Sessions[0] = chat
	// The default shape adds a stopped and a finished chat, so one start shows
	// every list state. They keep the server's own name, which the mock draws as
	// the title, so a mock click picks each by its place in the list.
	if shape == Shapes[0] {
		for _, extra := range Shapes[1:] {
			next := chat
			next.Gx = gxCommands(extra)
			sc.Sessions = append(sc.Sessions, next)
		}
	}
	return sc, true
}

// gxCommands seeds the shape's step list and links.
func gxCommands(shape string) [][]string {
	progress := func(args ...string) []string { return append([]string{"agent", "progress"}, args...) }
	cmds := [][]string{progress("start", "Grilling", "Worktree", "Plan", "Build", "Check", "Open PR")}
	switch shape {
	case "building":
		cmds = append(cmds, progress("step", "Build", "--detail", Line))
	case "stopped":
		cmds = append(cmds, progress("skip", "Plan"), progress("step", "Check"), progress("stop", StopReason))
	case "finished":
		cmds = append(cmds, progress("skip", "Plan"), progress("step", "Open PR"), progress("finish"))
	}
	// The newest star is listed first.
	self := "$" + holder.AgentSessionEnv
	return append(cmds,
		[]string{"agents", "star-link", self, IssueURL},
		[]string{"agents", "star-link", self, PRURL})
}

// transcript is the chat's history after its first turn, oldest first.
func transcript(now time.Time, _ bgtx.Paths) bgtx.Seed {
	var lines []string
	add := func(kind string, content any) {
		n := len(lines)
		raw, _ := json.Marshal(map[string]any{
			"type": kind, "uuid": fmt.Sprintf("chat-progress-%d", n),
			"timestamp": now.Add(time.Duration(n-2*fillers) * time.Second).UTC().Format(time.RFC3339),
			"message":   map[string]any{"content": content},
		})
		lines = append(lines, string(raw))
	}
	say := func(text string) { add("assistant", []map[string]any{{"type": "text", "text": text}}) }

	say("The drawer is documented in [" + ChakraLabel + "](" + ChakraURL + ").")
	for i := range fillers {
		say(fmt.Sprintf("Checked part %d of the settings page.", i+1))
	}
	add("user", "<command-name>/review</command-name><command-args>"+ActionsURL+"</command-args>")
	add("user", "<local-command-stdout>Full log: "+OutputURL+"</local-command-stdout>")
	say("The task is [" + IssueLabel + "](" + IssueURL + "). I opened [" + PRLabel + "](" + PRURL + ").")
	return bgtx.Seed{Lines: lines}
}
