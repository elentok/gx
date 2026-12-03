package spec

import (
	"encoding/json"
	"path/filepath"
	"time"

	"github.com/elentok/gx/server/servertest"
	wire "github.com/elentok/gx/server/wire/claudelogin"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/claudefake"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/tickets"
)

// ClaudeLoginShapes are the --shape names of the claude-login scenario; the
// first is the default.
var ClaudeLoginShapes = []string{"ok", "logged-out", "locked", "ending", "no-subscription"}

// ClaudeLoginBlock blocks the login of a started server before anything is
// queued: a server that starts blocked could not seed the Claude sessions.
type ClaudeLoginBlock struct {
	// Actions are `gxfixture claude` (action, value) pairs that change the fake login.
	Actions [][2]string
	// State is what the snapshot must show before the queue starts.
	State wire.ClaudeLoginState
}

const claudeLoginDir = "claude-login"

// ClaudeLoginScenario is the claude-login scenario in the given shape: Claude
// and Codex work for the login strip and the queue hold to act on, over a fake
// login that `gxfixture claude` changes.
func ClaudeLoginScenario(shape string) (Scenario, bool) {
	const design = project + ":login-design"
	expires := time.Now().AddDate(0, 0, 30)
	// The same account claudefake.New starts with.
	login := claudefake.State{
		LoggedIn: true, AuthMethod: "claude.ai", LoginExpiresAt: &expires,
		Email: "dev@example.com", SubscriptionType: "max", API: claudefake.APIOK,
	}
	var block *ClaudeLoginBlock
	switch shape {
	case "ok":
	case "logged-out":
		// A logged-out status alone is not enough: a test request must fail too.
		block = &ClaudeLoginBlock{[][2]string{{"login", "logged-out"}, {"api", claudefake.APILoggedOut}}, wire.ClaudeLoginStateLoggedOut}
	case "locked":
		block = &ClaudeLoginBlock{[][2]string{{"keychain", "locked"}}, wire.ClaudeLoginStateKeychainLocked}
	case "ending":
		expires = time.Now().Add(10*24*time.Hour - time.Minute)
	case "no-subscription":
		login.AuthMethod = "api_key"
	default:
		return Scenario{}, false
	}
	state, _ := json.Marshal(login)
	two := []ticket{{"01", "running", servertest.TicketOpts{}}, {"02", "queued", servertest.TicketOpts{}}}
	return Scenario{
		ClaudeLogin:      true,
		ClaudeLoginBlock: block,
		// So that `auth-method missing` finds no claude.
		HiddenCommand: "claude",
		// For `gxfixture claude <pid> restart` and the web's "Restart server".
		Restart: &RestartSpec{StartsUp: true},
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
		// So a flow can fail this agent's turn and have it carry on.
		Behaviour: map[string]string{project + ":login-epic/01": agentfake.BehaviourLoginTurns},
		Codex:     true,
		Chat:      true,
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
