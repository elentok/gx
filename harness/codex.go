package harness

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/elentok/gx/agentrunner/screen"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/selfbuild"
)

// codexHarness is the codex executable's side of a session. Codex has no
// session-id flag, so Launch passes none.
type codexHarness struct{}

// CodexQuestionTool is Codex's tool for asking a person, which gx blocks in
// favour of `gx tickets ask`.
const CodexQuestionTool = "request_user_input"

// The hook commands are constants: Codex trusts a hook by its hash, so a
// command that varies per launch would need a fresh review each time.
const (
	CodexGuardBashCommand     = "gx agent guard-bash --harness codex"
	CodexGuardQuestionCommand = "gx agent guard-question"
	CodexContextNoteCommand   = "gx agent context-note --harness codex"
)

// CodexContextNoteArgs installs the PostToolUse hook that tells an implement
// agent to fork. It is not part of CodexArgs: only implement launches carry it.
func CodexContextNoteArgs() []string {
	return []string{"-c", "hooks.PostToolUse=[" + codexHookGroup("", CodexContextNoteCommand) + "]"}
}

// Codex has no session-id flag, so a SessionStart hook hands gx the id: it
// copies the hook payload (JSON with session_id) to the file CodexSessionFileEnv
// names, then reports the saved payload as a session start. Every event reports:
// the file holds the last one only, so a later compact would hide a clear. The
// command is a constant, like the guards, and the path travels in the env.
//
// A side chat (/side, /btw) is skipped: it would leave its id as the chat's, as
// closing it sends no event. Its payload looks like a /fork one, so only the
// first line of the rollout it names tells them apart.
const (
	CodexSessionFileEnv = "GX_CODEX_SESSION_FILE"
	// CodexSessionFile is the file's name in the agent dir.
	CodexSessionFile = "codex-session.json"
	// The temp file and rename keep the watcher from reading half a payload.
	CodexSessionStartCommand = `[ -n "$GX_CODEX_SESSION_FILE" ] && cat > "$GX_CODEX_SESSION_FILE.tmp" && ` +
		`if head -n 1 "$(sed -n 's/.*"transcript_path":"\([^"]*\)".*/\1/p' "$GX_CODEX_SESSION_FILE.tmp")" 2>/dev/null | grep -q '"thread_source":"tui_side_chat"'; ` +
		`then rm "$GX_CODEX_SESSION_FILE.tmp"; ` +
		`else mv "$GX_CODEX_SESSION_FILE.tmp" "$GX_CODEX_SESSION_FILE" && ` + SessionStartHookCommand + ` < "$GX_CODEX_SESSION_FILE"; fi`
)

// CodexSwitchedAtEnv carries the time of the session's last model switch (RFC
// 3339) to the holder's watcher, which ignores a model_not_found turn older than it.
const CodexSwitchedAtEnv = "GX_CODEX_SWITCHED_AT"

// CodexSessionEnv is the env a Codex launch carries so the SessionStart hook
// finds the agent dir. Every launch path takes it from here.
func CodexSessionEnv(agentDir string) []string {
	return []string{CodexSessionFileEnv + "=" + filepath.Join(agentDir, CodexSessionFile)}
}

// ReadCodexSessionID is the session_id the SessionStart hook saved in agentDir;
// "" when the file is missing or malformed.
func ReadCodexSessionID(agentDir string) string {
	data, err := os.ReadFile(filepath.Join(agentDir, CodexSessionFile))
	if err != nil {
		return ""
	}
	var saved struct {
		SessionID string `json:"session_id"`
	}
	if json.Unmarshal(data, &saved) != nil {
		return ""
	}
	return saved.SessionID
}

// CodexWritableRoots are the git dirs of cwd, then extra. A cwd that is not a
// repo adds no git roots: the sandbox still starts.
func CodexWritableRoots(cwd string, extra ...string) []string {
	var roots []string
	if gitDir, commonDir, err := git.GitDirs(cwd); err == nil {
		roots = append(roots, gitDir, commonDir)
	}
	return append(roots, extra...)
}

// codexHookGroup adds fields, each with its leading comma, to the hook's table.
func codexHookGroup(matcher, command string, fields ...string) string {
	m := ""
	if matcher != "" {
		m = "matcher=" + tomlString(matcher) + ","
	}
	return "{" + m + "hooks=[{type=\"command\",command=" + tomlString(command) + strings.Join(fields, "") + "}]}"
}

// CodexJudgeThreadGuardCommand refuses a Judge's thread tools. It runs no
// program: Codex lets the call through when a hook crashes or is missing, and
// blocks it only on exit 2 with a reason on stderr.
const CodexJudgeThreadGuardCommand = `echo 'gx: a judge cannot use this tool' >&2; exit 2`

// CodexHookCommands are the commands the inline hooks run. CodexArgs uses
// DefaultCodexHookCommands; `gx codex doctor` swaps in a recording script.
type CodexHookCommands struct {
	Session, GuardBash, GuardQuestion string
}

var DefaultCodexHookCommands = CodexHookCommands{
	Session:       CodexSessionStartCommand,
	GuardBash:     CodexGuardBashCommand,
	GuardQuestion: CodexGuardQuestionCommand,
}

// CodexHookArgs is the -c pairs that install the PreToolUse and SessionStart
// hooks. There is no approval hook: Codex's own reviewer decides approvals.
func CodexHookArgs(c CodexHookCommands) []string { return codexHookArgs(c, true) }

// codexHookArgs is CodexHookArgs; guardQuestion false leaves out the group
// that blocks the question tool.
func codexHookArgs(c CodexHookCommands, guardQuestion bool) []string {
	pre := []string{codexHookGroup("Bash", c.GuardBash)}
	if guardQuestion {
		pre = append(pre, codexHookGroup(CodexQuestionTool, c.GuardQuestion))
	}
	return codexHookConfig(c.Session, pre)
}

// codexHookConfig puts every PreToolUse group in one value: a second -c for the
// same key would replace the first.
func codexHookConfig(session string, preGroups []string) []string {
	timeout := ",timeout=" + strconv.Itoa(SessionStartHookTimeoutSeconds)
	return []string{
		"-c", "hooks.PreToolUse=[" + strings.Join(preGroups, ",") + "]",
		"-c", "hooks.SessionStart=[" + codexHookGroup("", session, timeout) + "]",
	}
}

// Launch adds the GX system prompt, on a fresh session only: Resume must not
// carry it again (an instruction survives a resume).
func (codexHarness) Launch(opts LaunchOptions) Command {
	args := slices.Clone(opts.Args)
	if opts.OwnArgs {
		return codexCommand(args, opts.Env, true)
	}
	prompt := GXSystemPromptFor(Codex)
	if opts.FilesOnly {
		prompt = GXFilesSentence
	}
	if opts.NoteFile != "" {
		prompt += " " + GXNoteSentence(opts.NoteFile)
	}
	args = append(args, "-c", "developer_instructions="+tomlString(prompt))
	return codexCommand(args, opts.Env, false)
}

// CodexNoteArgs is the Codex args that carry the launch note sentence alone,
// for a runner that sets no loop prompt of its own.
func CodexNoteArgs(noteFile string) []string {
	return []string{"-c", "developer_instructions=" + tomlString(GXNoteSentence(noteFile))}
}

// Resume takes no rollout check: the caller verifies the rollout exists.
func (codexHarness) Resume(conversationID string, opts LaunchOptions) (Command, bool) {
	args := []string{"resume", conversationID}
	if opts.Cwd != "" {
		args = append(args, "--cd", opts.Cwd)
	}
	return codexCommand(append(args, opts.Args...), opts.Env, opts.OwnArgs), true
}

func codexCommand(args, env []string, ownArgs bool) Command {
	sessionFile := LookupEnv(env, CodexSessionFileEnv)
	managed := env != nil && filepath.IsAbs(sessionFile)
	env = LaunchEnv(os.Environ(), env)
	if managed && !ownArgs {
		dir := filepath.Dir(sessionFile)
		bins := filepath.Join(dir, "checkout-bin")
		if err := os.MkdirAll(bins, 0o700); err == nil {
			args = WritableDirectoryArgs(Codex, args, []string{bins}, "", "", "")
			env = append(env, selfbuild.CheckoutBinDirEnv+"="+bins)
		}
		// Playwright CLI otherwise writes daemon state to a user-wide cache
		// outside the sandbox, even when the checkout itself is writable.
		const daemonEnv = "PWTEST_DAEMON_SESSION_DIR"
		if LookupEnv(env, daemonEnv) == "" {
			daemonDir := filepath.Join(dir, "playwright-daemon")
			if err := os.MkdirAll(daemonDir, 0o700); err == nil {
				args = WritableDirectoryArgs(Codex, args, []string{daemonDir}, "", "", "")
				env = append(env, daemonEnv+"="+daemonDir)
			}
		}
	}
	return Command{Name: "codex", Args: slices.Clone(args), Env: env}
}

// Watch reads the session file from the env of this process, which is the
// child's env: the PTY runner sets it on the holder.
func (h codexHarness) Watch(_ int, _ time.Time, scr Screen, _ <-chan struct{}) (Watcher, error) {
	w := newCodexWatcher(os.Getenv(CodexSessionFileEnv), func() bool {
		return scr != nil && h.StartupScreen(scr.ScrollbackTail(startupScrollback), scr.Rows()).Dialog != NoDialog
	})
	if scr != nil {
		w.rateLimitReminder = func() bool { return codexRateLimitReminder(scr.Rows()) }
	}
	w.home = codexHomeFrom(os.Environ())
	w.switchedAt, _ = time.Parse(time.RFC3339Nano, os.Getenv(CodexSwitchedAtEnv))
	return w, nil
}

// codexRateLimitReminder is the interactive model offer, not a turn error.
// Only the visible menu counts, since a transcript can mention its wording.
func codexRateLimitReminder(rows []string) bool {
	for i, row := range rows {
		if strings.TrimSpace(row) != "Approaching rate limits" {
			continue
		}
		menu := strings.Join(rows[i+1:], "\n")
		return strings.Contains(menu, "2. Keep current model") &&
			strings.Contains(menu, "3. Keep current model (never show again)") &&
			strings.Contains(menu, "enter select · esc back")
	}
	return false
}

// CodexHomeIn is Codex's home as a child with env reads it: CODEX_HOME, else
// ~/.codex; "" with neither set.
func CodexHomeIn(env []string) string { return codexHomeFrom(env) }

// codexHomeFrom is CodexHomeIn.
func codexHomeFrom(env []string) string {
	if dir := LookupEnv(env, "CODEX_HOME"); dir != "" {
		return dir
	}
	if home := LookupEnv(env, "HOME"); home != "" {
		return filepath.Join(home, ".codex")
	}
	return ""
}

// codexTrustText names the dialogs whose Enter saves the folder as trusted.
var codexTrustText = []string{"do you trust the contents", "trust this directory", "trust this folder"}

// codexDialogs holds the text that names each startup dialog, lowercase. Only
// the trust wording is from real Codex; the rest is what the fake shows, since
// no recorded stream has a dialog. Update and model nudge are also switched
// off by flag. Every dialog is answered with Enter except the daemon dialog,
// whose default row is Cancel (exits the process): digit 1 runs without the daemon.
var codexDialogs = []struct {
	dialog Dialog
	text   []string
	key    string
	// visibleOnly matches the visible rows alone: a stray Enter after the
	// dialog is harmless, but a stray digit is typed into the prompt, so the
	// answer must stop once the dialog has left the screen.
	visibleOnly bool
}{
	{TrustDialog, codexTrustText, "\r", false},
	// The folder is already gone from the screen once opened, so a stale
	// match in the scrollback would block the session.
	{RestrictedDialog, []string{"open restricted"}, "\r", true},
	{HooksReviewDialog, []string{"hooks review"}, "\r", false},
	{UpdateDialog, []string{"update available"}, "\r", false},
	{ModelNudgeDialog, []string{"model nudge"}, "\r", false},
	{DaemonDialog, []string{"incompatible feature settings"}, "1", true},
}

func (codexHarness) StartupScreen(scrolled, rows []string) Startup {
	screenText := strings.ToLower(strings.Join(slices.Concat(scrolled, rows), "\n"))
	visibleText := strings.ToLower(strings.Join(rows, "\n"))
	// An answered dialog's text can stay in the scrollback, so the dialog
	// showing now is the one whose text sits lowest.
	out, lowest := Startup{}, -1
	for _, d := range codexDialogs {
		text, base := screenText, 0
		if d.visibleOnly {
			// The rows are the tail of screenText, so offsets stay comparable.
			text, base = visibleText, len(screenText)-len(visibleText)
		}
		for _, t := range d.text {
			if at := strings.LastIndex(text, t) + base; at-base >= 0 && at > lowest {
				out, lowest = Startup{Dialog: d.dialog, Key: d.key}, at
			}
		}
	}
	// A trust dialog that also offers the restricted row must not pass as the
	// harmless one.
	trusts := func(t string) bool { return strings.Contains(visibleText, t) }
	if out.Dialog == RestrictedDialog && slices.ContainsFunc(codexTrustText, trusts) {
		out.Dialog = TrustDialog
	}
	return out
}

// FolderAccess is one launch's rule for Codex's folder dialogs. The zero value
// leaves the Folder access dialog to the person.
type FolderAccess struct {
	// OpenRestricted opens the folder restricted, and refuses a trust dialog:
	// its Enter saves the repository as trusted.
	OpenRestricted bool
	// Now is the clock; nil reads the wall clock.
	Now       func() time.Time
	sent      int
	lastEnter time.Time
}

// FolderAccessRepeat spaces the Enters of one restricted dialog, so Codex
// can read input after a dropped one.
const FolderAccessRepeat = 500 * time.Millisecond

// FolderAccessMaxEnters caps the Enters sent at one restricted dialog.
const FolderAccessMaxEnters = 5

// Blocked reports whether this launch is still held at the restricted dialog
// that it answers.
func (f *FolderAccess) Blocked(scrolled, rows []string) bool {
	return f.OpenRestricted && codexHarness{}.StartupScreen(scrolled, rows).Dialog == RestrictedDialog
}

// Answer is the part of s that gx types for this launch.
func (f *FolderAccess) Answer(s Startup) (Startup, error) {
	switch {
	case s.Dialog == RestrictedDialog:
		// The dialog is matched on the visible rows only, so a repeat cannot
		// land in the prompt after the dialog closed.
		if !f.OpenRestricted || f.sent >= FolderAccessMaxEnters {
			return Startup{}, nil
		}
		now := time.Now
		if f.Now != nil {
			now = f.Now
		}
		if f.sent > 0 && now().Sub(f.lastEnter) < FolderAccessRepeat {
			return Startup{}, nil
		}
		f.sent++
		f.lastEnter = now()
	case s.Dialog == TrustDialog && f.OpenRestricted:
		return Startup{}, errors.New("codex asks to trust the folder; gx does not answer, because that saves the repository as trusted")
	}
	return s, nil
}

// codexAttentionTitles start the two frames Codex blinks between while it
// waits for a person.
var codexAttentionTitles = []string{"[ ! ] Action Required", "[ . ] Action Required"}

// DisplayName drops the braille spinner Codex prefixes its title with while
// working. A blink frame is no name, so the last real one stays and the blink
// causes no session update.
func (codexHarness) DisplayName(raw []byte) (string, bool) {
	title, ok := screen.Title(raw)
	if !ok {
		return "", false
	}
	name := strings.TrimLeftFunc(title, func(r rune) bool { return isSpinner(r) || unicode.IsSpace(r) })
	if slices.ContainsFunc(codexAttentionTitles, func(frame string) bool { return strings.HasPrefix(name, frame) }) {
		return "", false
	}
	return name, name != ""
}

// CodexArgsInput is what varies between Codex launches.
type CodexArgsInput struct {
	// Model and Effort are passed only when set.
	Model, Effort string
	// WritableRoots are absolute dirs the sandbox may write besides the cwd:
	// the worktree's git dir, the common git dir, the ticket store and the
	// epic dir, the lock and follow-ups dirs, plus an evolve ticket's extra
	// dirs.
	WritableRoots []string
	// Hooks replaces DefaultCodexHookCommands; `gx codex doctor` passes a
	// recording script. Nil means the defaults.
	Hooks *CodexHookCommands
	// QuestionTool is for a plain chat: the question tool is on (the flag) and its guard hook group is left out. The zero value is
	// the guarded launch every other caller keeps.
	QuestionTool bool
	// PassEnv makes Codex pass every variable to its shell commands, over the
	// person's shell_environment_policy.
	PassEnv bool
}

// CodexQuestionToolFlag is the feature key that turns the question tool on in
// Default mode.
const CodexQuestionToolFlag = "features.default_mode_request_user_input=true"

// CodexArgs is the one launch shape every Codex launch uses (queue, Agents
// tab, design, Fix agent, Investigate, code-review, verify, evolve). It never
// uses --add-dir (not accepted by `codex resume`) or danger-full-access.
//
// --dangerously-bypass-hook-trust is what lets the inline hooks run
// unreviewed. It also runs any hooks.json a repo holds without review, a
// known risk the person accepts by launching Codex in that repo.
func CodexArgs(in CodexArgsInput) []string {
	args := []string{
		"-c", "check_for_update_on_startup=false",
		"--approve-for-me",
		"-c", "sandbox_workspace_write.network_access=true",
		"-c", "disable_paste_burst=true",
		"--dangerously-bypass-hook-trust",
	}
	hooks := DefaultCodexHookCommands
	if in.Hooks != nil {
		hooks = *in.Hooks
	}
	args = append(args, codexHookArgs(hooks, !in.QuestionTool)...)
	// --no-daemon keeps every launch off Codex's shared background server: that
	// server refuses the question flag, shows a dialog on resume, and runs shell
	// commands with its own env instead of the launch env and the pass-env policy.
	args = append(args, "--no-daemon")
	if in.QuestionTool {
		args = append(args, "-c", CodexQuestionToolFlag)
	}
	if in.PassEnv {
		args = append(args,
			"-c", "shell_environment_policy.inherit=all",
			"-c", "shell_environment_policy.ignore_default_excludes=true",
			"-c", "shell_environment_policy.exclude=[]",
			"-c", "shell_environment_policy.include_only=[]")
	}
	if roots := dedupe(in.WritableRoots); len(roots) > 0 {
		args = append(args, "-c", "sandbox_workspace_write.writable_roots="+tomlStringArray(roots))
	}
	return appendCodexModel(args, in.Model, in.Effort)
}

// CodexJudgeInput is what one Codex Judge's launch is bound to.
type CodexJudgeInput struct {
	// Model and Effort are passed only when set.
	Model, Effort string
	// Checkout is the one dir the Judge may read.
	Checkout string
	Server   CodexMCPServer
}

// CodexMCPServer is a stdio MCP server whose Tools run without approval.
type CodexMCPServer struct {
	Name, Command string
	Args, Tools   []string
	// Env is KEY=value pairs. Codex hands a server only a short environment.
	Env []string
}

// codexJudgeProfile names the Judge's read-only permission profile.
const codexJudgeProfile = "gx-worker"

// CodexJudgeArgs is the whole Codex argument list of a Judge: it reads its
// checkout and calls its server's tools, and nothing else. Launch it with
// LaunchOptions.OwnArgs.
func CodexJudgeArgs(in CodexJudgeInput) ([]string, error) {
	// Codex matches the trust key against the canonical path only.
	checkout, err := filepath.EvalSymlinks(in.Checkout)
	if err != nil {
		return nil, fmt.Errorf("resolve the judge checkout: %w", err)
	}
	args := []string{
		"-c", "check_for_update_on_startup=false",
		"-c", "disable_paste_burst=true",
		"--dangerously-bypass-hook-trust",
	}
	args = append(args, codexHookConfig(DefaultCodexHookCommands.Session, []string{
		codexHookGroup("Bash", DefaultCodexHookCommands.GuardBash),
		codexHookGroup("send_message_to_user_async|codex_tui.*", CodexJudgeThreadGuardCommand),
	})...)
	config := func(values ...string) {
		for _, v := range values {
			args = append(args, "-c", v)
		}
	}
	args = append(args, "--no-daemon")
	// The temp dirs are denied by name: ":minimal" would leave them readable.
	filesystem := `{":minimal"="read",` + tomlString(checkout) + `="read",` +
		`"/tmp"="deny","/private/tmp"="deny","/private/var/tmp"="deny"}`
	config(
		"default_permissions="+tomlString(codexJudgeProfile),
		"permissions."+codexJudgeProfile+".filesystem="+filesystem,
		"permissions."+codexJudgeProfile+".network.enabled=false",
		`approval_policy="never"`,
		`web_search="disabled"`,
		"agents.enabled=false",
	)
	for _, feature := range []string{"apps", "plugins", "computer_use", "browser_use", "image_generation", "multi_agent", "goals"} {
		args = append(args, "--disable", feature)
	}
	config(
		"include_apps_instructions=false",
		"skills.include_instructions=false",
		"project_doc_max_bytes=0",
		// Untrusted keeps the repository's own settings from loading.
		"projects={"+tomlString(checkout)+`={trust_level="untrusted"}}`,
		// Taking the name removes the thread tools that write.
		`mcp_servers.codex_tui={command="true",enabled=false}`,
		"tools.experimental_request_user_input.enabled=false",
		"mcp_servers."+in.Server.Name+"="+codexJudgeServer(in.Server),
		// A server's model list could otherwise cut a part of the assignment.
		"tool_output_token_limit=10000",
	)
	return appendCodexModel(args, in.Model, in.Effort), nil
}

// codexJudgeServer renders s as a required server whose tools the model sees
// directly.
func codexJudgeServer(s CodexMCPServer) string {
	table := "{command=" + tomlString(s.Command) + ",args=" + tomlStringArray(s.Args) +
		",required=true,startup_timeout_sec=120,enabled_tools=" + tomlStringArray(s.Tools) +
		`,default_tools_approval_mode="approve",omit_tools_from=["deferred","code_mode"]`
	var env []string
	for _, kv := range s.Env {
		k, v, _ := strings.Cut(kv, "=")
		env = append(env, tomlString(k)+"="+tomlString(v))
	}
	if len(env) > 0 {
		table += ",env={" + strings.Join(env, ",") + "}"
	}
	return table + "}"
}

func appendCodexModel(args []string, model, effort string) []string {
	if model != "" {
		args = append(args, "--model", model)
	}
	if effort != "" {
		// Codex has no effort flag; -c is the only route, and gx does not
		// manage a codex profile file to get one.
		args = append(args, "-c", "model_reasoning_effort="+tomlString(effort))
	}
	return args
}

func dedupe(paths []string) []string {
	var out []string
	for _, p := range paths {
		if p != "" && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// tomlStringArray renders paths as a TOML array of basic strings.
func tomlStringArray(paths []string) string {
	quoted := make([]string, len(paths))
	for i, p := range paths {
		quoted[i] = fmt.Sprintf("%q", p)
	}
	return "[" + strings.Join(quoted, ",") + "]"
}
