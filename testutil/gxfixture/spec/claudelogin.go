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

// fakeClaudeLogin is the account both fakes start with: logged in, with an
// unlocked keychain, for 30 days. It is the one claudefake.New starts with.
func fakeClaudeLogin() claudefake.State {
	expires := time.Now().AddDate(0, 0, 30)
	return claudefake.State{
		LoggedIn: true, AuthMethod: "claude.ai", LoginExpiresAt: &expires,
		Email: "dev@example.com", SubscriptionType: "max", API: claudefake.APIOK,
	}
}

func loggedOutBlock() *ClaudeLoginBlock {
	// A logged-out status alone is not enough: a test request must fail too.
	return &ClaudeLoginBlock{[][2]string{{"login", "logged-out"}, {"api", claudefake.APILoggedOut}}, wire.ClaudeLoginStateLoggedOut}
}

// UseLoggedOutClaude gives sc the fake login and logs Claude out once the server
// has started.
func (sc *Scenario) UseLoggedOutClaude() {
	sc.useFakeClaudeLogin(fakeClaudeLogin())
	sc.ClaudeLoginBlock = loggedOutBlock()
}

// useFakeClaudeLogin points the server of sc at the fake `claude` and
// `security`, which start from login and which `gxfixture claude` changes.
func (sc *Scenario) useFakeClaudeLogin(login claudefake.State) {
	state, _ := json.Marshal(login)
	sc.ClaudeLogin = true
	sc.Env = append(sc.Env,
		claudefake.DirEnv+"="+RootToken+"/"+claudeLoginDir,
		"GX_CLAUDE_LOGIN_CLOCK_FILE="+RootToken+"/"+claudeLoginDir+"/clock",
		// The keychain check exists only on macOS; the fake security stands in.
		"GX_CLAUDE_LOGIN_GOOS=darwin",
	)
	if sc.Files == nil {
		sc.Files = map[string]string{}
	}
	// Written before the server starts, so its first check reads it.
	sc.Files[claudeLoginDir+"/state.json"] = string(state)
}

// ClaudeLoginScenario is the claude-login scenario in the given shape: Claude
// and Codex work for the login strip and the queue hold to act on, over a fake
// login that `gxfixture claude` changes.
func ClaudeLoginScenario(shape string) (Scenario, bool) {
	const design = project + ":login-design"
	login := fakeClaudeLogin()
	var block *ClaudeLoginBlock
	switch shape {
	case "ok":
	case "logged-out":
		block = loggedOutBlock()
	case "locked":
		block = &ClaudeLoginBlock{[][2]string{{"keychain", "locked"}}, wire.ClaudeLoginStateKeychainLocked}
	case "ending":
		*login.LoginExpiresAt = time.Now().Add(10*24*time.Hour - time.Minute)
	case "no-subscription":
		login.AuthMethod = "api_key"
	default:
		return Scenario{}, false
	}
	two := []ticket{{"01", "running", servertest.TicketOpts{}}, {"02", "queued", servertest.TicketOpts{}}}
	sc := Scenario{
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
		// The login flows wait on the server's pacing.
		FastPacing: true,
		Sessions: []sessionSpec{
			{Project: project, Name: "login-chat", Prompt: "hello", Read: true},
			{Project: project, Name: "codex-chat", Harness: "codex", Prompt: "hello", Read: true},
			{Project: project, Name: "ended-chat", Prompt: "hello", Read: true, Finish: true},
		},
		DesignSteps: map[string]string{design: string(tickets.StepResolveTickets)},
		OpenDesigns: []string{design},
		ChatCapture: true,
		PushService: true,
	}
	sc.useFakeClaudeLogin(login)
	return sc, true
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
