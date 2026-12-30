package harness

import (
	"os"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/agentrunner/screen"
)

// claudeHarness reads claude's config (vim mode) from env; nil is the process
// env.
type claudeHarness struct{ env []string }

func (claudeHarness) Launch(opts LaunchOptions) Command {
	markEditorOverride(opts.SessionID, LaunchEnv(os.Environ(), opts.Env))
	return claudeCommand(append([]string{"--session-id", opts.SessionID}, opts.Args...), opts.Env)
}

func (claudeHarness) Resume(conversationID string, opts LaunchOptions) (Command, bool) {
	markEditorOverride(conversationID, LaunchEnv(os.Environ(), opts.Env))
	return claudeCommand(append([]string{"--resume", conversationID}, opts.Args...), opts.Env), true
}

// claudeCommand runs every claude agent in auto permission mode, so a launch
// never stalls on a permission prompt. The flag goes right after the session
// flag pair unless the caller already passed one. It also bans the tools in
// agentrunner.ClaudeDisallowedTools and folds every --settings flag into one
// that starts claude in normal editor mode.
func claudeCommand(args, env []string) Command {
	if !slices.Contains(args, "--permission-mode") {
		args = slices.Insert(args, 2, "--permission-mode", "auto")
	}
	args = MergeClaudeSettings(agentrunner.WithClaudeDisallowedTools(args))
	return Command{Name: "claude", Args: args, Env: LaunchEnv(os.Environ(), env)}
}

func (h claudeHarness) Watch(pid int, spawned time.Time, scr Screen, stop <-chan struct{}) (Watcher, error) {
	dir, err := ClaudeSessionsDirIn(h.env)
	if err != nil {
		return nil, err
	}
	w := newPidWatcher(dir, pid, spawned)
	w.startup = func() bool {
		return h.StartupScreen(scr.ScrollbackTail(startupScrollback), scr.Rows()).Dialog != NoDialog
	}
	w.menu = func() bool { return claudeui.ParseRateLimitMenu(scr.Rows()) }
	go w.watch(stop)
	return w, nil
}

// startupScrollback is how much scrolled-off text a pre-session dialog can
// have: a narrow PTY wraps it past the visible rows.
const startupScrollback = 50

func (claudeHarness) StartupScreen(scrolled, rows []string) Startup {
	switch claudeui.ClassifyStartup(claudeui.ScreenText(scrolled, rows)) {
	case claudeui.StartupTrust:
		return Startup{Dialog: TrustDialog, Key: claudeui.TrustKey(rows)}
	case claudeui.StartupAddDir:
		return Startup{Dialog: AddDirDialog, Key: claudeui.TrustKey(rows), Settle: AddDirSettle}
	}
	return Startup{}
}

// AddDirSettle is longer than the add-dir dialog's input-refusal window, which
// every refused key restarts.
const AddDirSettle = 5 * time.Second

// DisplayName drops the status glyph claude prefixes its title with (✳
// idle, a braille spinner while working): the Agents tab shows the state
// with its own icon.
func (claudeHarness) DisplayName(raw []byte) (string, bool) {
	title, ok := screen.Title(raw)
	if !ok {
		return "", false
	}
	name := strings.TrimLeftFunc(title, func(r rune) bool { return unicode.IsSymbol(r) || unicode.IsSpace(r) })
	return name, name != ""
}

// LaunchEnv merges base and extra, then drops the vars that make an agent
// think it is nested inside another session: the first three stop claude
// saving its transcript and its pid status file. The session ids go too,
// because gx reads them to find the agent's session
// (cmd/agentsession/agentsession.go) and an inherited one would point at the
// wrong session; the holder then adds the new session's own GX_AGENT_SESSION.
// Every launch goes through here, so this is the one place.
func LaunchEnv(base, extra []string) []string {
	env := append(slices.Clone(base), "DISABLE_AUTOUPDATER=1")
	env = append(env, extra...)
	return slices.DeleteFunc(env, func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		switch name {
		case "CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT", "CLAUDE_CODE_CHILD_SESSION", "CLAUDE_CODE_SESSION_ID", "CODEX_THREAD_ID", "GX_AGENT_SESSION":
			return true
		}
		return false
	})
}
