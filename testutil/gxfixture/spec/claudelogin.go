package spec

import (
	"encoding/json"
	"path/filepath"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/claudefake"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/tickets"
)

// ClaudeLoginShapes are the --shape names of the claude-login scenario; the
// first is the default.
var ClaudeLoginShapes = []string{"ok"}

const claudeLoginDir = "claude-login"

// ClaudeLoginScenario is the claude-login scenario in the given shape: Claude
// and Codex work for the login strip and the queue hold to act on, over a fake
// login that `gxfixture claude` changes.
func ClaudeLoginScenario(shape string) (Scenario, bool) {
	if shape != "ok" {
		return Scenario{}, false
	}
	const design = project + ":login-design"
	expires := time.Now().AddDate(0, 0, 30)
	// The same account claudefake.New starts with.
	state, _ := json.Marshal(claudefake.State{
		LoggedIn: true, AuthMethod: "claude.ai", LoginExpiresAt: &expires,
		Email: "dev@example.com", SubscriptionType: "max", API: claudefake.APIOK,
	})
	two := []ticket{{"01", "running", servertest.TicketOpts{}}, {"02", "queued", servertest.TicketOpts{}}}
	return Scenario{
		ClaudeLogin: true,
		Epics: []epic{
			{project, "login-epic", two},
			{project, "codex-epic", two},
			{project, "login-design", nil},
		},
		// One agent per epic keeps each 02 queued behind its running 01.
		Config:      []string{"execution-queue.max-agents-per-epic=1"},
		Queue:       []string{project + ":login-epic", project + ":codex-epic"},
		QueueAgents: map[string]string{project + ":codex-epic": "codex"},
		// A Queue agent's control file would break the session seeding.
		QueueAfterSessions: true,
		Hold:               true,
		Codex:              true,
		Chat:               true,
		Sessions: []sessionSpec{
			{Project: project, Name: "login-chat", Prompt: "hello", Read: true},
			{Project: project, Name: "codex-chat", Harness: "codex", Prompt: "hello", Read: true},
			{Project: project, Name: "ended-chat", Prompt: "hello", Read: true, Finish: true},
		},
		DesignSteps: map[string]string{design: string(tickets.StepResolveTickets)},
		OpenDesigns: []string{design},
		ChatCapture: true,
		PushService: true,
		Env: []string{
			claudefake.DirEnv + "=" + RootToken + "/" + claudeLoginDir,
			"GX_CLAUDE_LOGIN_CLOCK_FILE=" + RootToken + "/" + claudeLoginDir + "/clock",
			// The keychain check exists only on macOS; the fake security stands in.
			"GX_CLAUDE_LOGIN_GOOS=darwin",
		},
		// Written before the server starts, so its first check reads it.
		Files: map[string]string{claudeLoginDir + "/state.json": string(state)},
	}, true
}

// ClaudeLoginOutput names the fake login files of a fixture rooted at root.
func ClaudeLoginOutput(root string) *output.ClaudeLoginOutput {
	dir := filepath.Join(root, claudeLoginDir)
	return &output.ClaudeLoginOutput{
		StateDir:  dir,
		ClockFile: filepath.Join(dir, "clock"),
		CallsFile: claudefake.CallsPath(dir),
		BinDir:    filepath.Join(root, "bin"),
	}
}
