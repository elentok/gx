package sessions

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/imagestore"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/settings"
	"github.com/elentok/gx/tickets"
)

// startCodexAndReadEnv starts a Codex holder through a stand-in that writes its
// environment to a FIFO, and returns the GX_CODEX_SWITCHED_AT value it saw.
func startCodexAndReadEnv(t *testing.T, meta *Meta, override *launchOverride) string {
	t.Helper()
	meta.Harness = string(harness.Codex)
	return harness.LookupEnv(startHolderAndReadEnv(t, meta, override, nil), harness.CodexSwitchedAtEnv)
}

// startHolderAndReadEnv launches meta's holder (resumes, with a conversation)
// through a stand-in, and returns the stand-in's environment then arguments.
func startHolderAndReadEnv(t *testing.T, meta *Meta, override *launchOverride, serverEnv []string) []string {
	t.Helper()
	dir := t.TempDir()
	envFile := filepath.Join(dir, "env.fifo")
	if err := syscall.Mkfifo(envFile, 0o600); err != nil {
		t.Fatal(err)
	}
	set := &settings.Holder{}
	set.Store(&settings.Settings{})
	mg := &Manager{
		settings: set,
		projects: projects.NewRegistry(func() projects.Env { return projects.Env{} }, nil, nil, set, nil, nil, nil),
		cfg:      SessionsConfig{Holder: []string{"/bin/sh", "-c", `f=$1; shift; { env; printf '%s\n' "$@"; } > "$f"`, "sh", envFile}, Env: serverEnv},
	}
	meta.Dir = dir
	if err := (&Launcher{mg}).startSessionHolderAs(dir, meta, override, 80, 24, meta.ConversationID != ""); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(string(raw), "\n")
}

// The server's env can carry the session names of the shell it started in; an
// interactive session never passes them on, new or resumed, Claude or Codex.
// Only Claude is granted the session's files folder.
func TestStartSessionHolderAs_AgentEnvAndFilesGrant(t *testing.T) {
	t.Parallel()
	names := []string{"CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT", "CLAUDE_CODE_CHILD_SESSION", "CLAUDE_CODE_SESSION_ID", "CODEX_THREAD_ID"}
	serverEnv := []string{"KEEP_ME=1"}
	for _, n := range names {
		serverEnv = append(serverEnv, n+"=server")
	}
	for _, h := range []agentrunner.Kind{harness.Claude, harness.Codex} {
		for _, convID := range []string{"", "c"} {
			meta := &Meta{ID: "s", Harness: string(h), ConversationID: convID}
			env := startHolderAndReadEnv(t, meta, nil, serverEnv)
			files, claude := filepath.Join(meta.Dir, imagestore.FilesDir), h == harness.Claude
			out := strings.Join(env, "\n")
			granted := strings.Contains(out, `"additionalDirectories":["`+files+`"]`)
			if _, err := os.Stat(files); granted != claude || (err == nil) != claude || !claude && strings.Contains(out, files) {
				t.Errorf("%s session (conversation %q): files granted %v, stat %v", h, convID, granted, err)
			}
			for _, n := range names {
				if v := harness.LookupEnv(env, n); v != "" {
					t.Errorf("%s session (conversation %q) carries %s=%s", h, convID, n, v)
				}
			}
			if harness.LookupEnv(env, "KEEP_ME") != "1" || harness.LookupEnv(env, "DISABLE_AUTOUPDATER") != "1" {
				t.Errorf("%s session (conversation %q) lost KEEP_ME or DISABLE_AUTOUPDATER", h, convID)
			}
		}
	}
}

// A switch launch carries its own time: the saved record still holds the
// previous switch until the new agent is idle. A plain launch keeps the saved one.
func TestStartSessionHolderAs_CodexSwitchTime(t *testing.T) {
	t.Parallel()
	old, now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	for want, override := range map[time.Time]*launchOverride{now: {Model: "m", SwitchedAt: now}, old: nil} {
		meta := &Meta{ID: "s", ConversationID: "c", SwitchedAt: old}
		if got := startCodexAndReadEnv(t, meta, override); got != want.Format(time.RFC3339Nano) {
			t.Errorf("%s = %q, want %v", harness.CodexSwitchedAtEnv, got, want)
		}
		if !meta.SwitchedAt.Equal(old) {
			t.Errorf("saved SwitchedAt = %v, want the old %v kept", meta.SwitchedAt, old)
		}
	}
}

const testFilesPrompt = "/cache/gx/files-prompt.md"

// Every kind of Claude session, new or resumed, carries the files-only flag
// and never the ask text; a Codex session's args carry no prompt flag (its
// launch option adds the sentence, tested in the harness package).
func TestLaunchArgs_FilesPromptReachesClaudeLaunchAndResume(t *testing.T) {
	t.Parallel()
	h, err := harness.Lookup(harness.Claude)
	if err != nil {
		t.Fatal(err)
	}
	for _, meta := range []Meta{
		{Harness: "claude"},
		{Harness: "claude", Flow: tickets.FlowDesign},
		{Harness: "claude", Flow: tickets.FlowTriage, FlowKey: "proj"},
		{Harness: "claude", Ticket: "gx:e/01"},
		{Harness: "claude", FixOf: "gx:e/01"},
	} {
		opts := harness.LaunchOptions{SessionID: "s", Args: launchArgs(&meta, nil, nil, testFilesPrompt, false)}
		resume, _ := h.Resume("s", opts)
		for name, cmd := range map[string]harness.Command{"launch": h.Launch(opts), "resume": resume} {
			i := slices.Index(cmd.Args, "--append-system-prompt-file")
			if i < 0 || cmd.Args[i+1] != testFilesPrompt || slices.Contains(cmd.Args[i+1:], "--append-system-prompt-file") {
				t.Errorf("%+v %s args %q, want the files flag once", meta, name, cmd.Args)
			}
			if strings.Contains(strings.Join(cmd.Args, " "), "gx tickets ask") {
				t.Errorf("%+v %s args carry the ask text", meta, name)
			}
		}
	}
	args := launchArgs(&Meta{Harness: "codex"}, nil, nil, testFilesPrompt, false)
	if slices.Contains(args, "--append-system-prompt-file") {
		t.Errorf("codex args %q carry a Claude prompt flag", args)
	}
}

// A switch launches on a copy that took the switch, so the saved record keeps
// the old flags and the copy's args hold the new model and effort once, even
// over a configured --model.
func TestLaunchArgs_SwitchedCopyLeavesTheRecordAlone(t *testing.T) {
	t.Parallel()
	meta := Meta{Harness: "claude", Tier: "worker", Model: "sonnet", Effort: "medium"}
	launch := meta
	RecordSwitch(&launch, "opus", "high", "sonnet", nil, time.Now())
	got := launchArgs(&launch, []string{"--verbose", "--model", "x"}, nil, "", false)
	if want := []string{"--verbose", "--model", "opus", "--effort", "high"}; !slices.Equal(got[:len(want)], want) {
		t.Errorf("switched args = %q, want them to start with %q", got, want)
	}
	for _, flag := range []string{"--model", "--effort"} {
		if n := strings.Count(strings.Join(got, " "), flag+" "); n != 1 {
			t.Errorf("switched args = %q, want %s once, got %d", got, flag, n)
		}
	}
	if meta.Model != "sonnet" || meta.Effort != "medium" || meta.SwitchedByHand || meta.SwitchPrev != nil {
		t.Errorf("record = %+v, want it untouched by the copy's switch", meta)
	}
}

// The record holds what the running process got, so each launch and resume
// replaces it, and the chat reads it from there.
func TestStartSessionHolderAs_RecordsTheAddDirsOfEachLaunch(t *testing.T) {
	t.Parallel()
	set := &settings.Holder{}
	mg := &Manager{
		settings: set,
		projects: projects.NewRegistry(func() projects.Env { return projects.Env{} }, nil, nil, set, nil, nil, nil),
		cfg:      SessionsConfig{Holder: []string{"/usr/bin/true"}},
	}
	dir := t.TempDir()
	meta := &Meta{ID: "s", Harness: string(harness.Claude), ConversationID: "c", Dir: dir}
	for _, tc := range []struct {
		name       string
		claudeArgs []string
		resume     bool
		want       []string
	}{
		{"launch", []string{"--add-dir", "/x/My Docs"}, false, []string{"/x/My Docs"}},
		{"resume with new args", []string{"--add-dir=/x/other"}, true, []string{"/x/other"}},
		{"resume with the flag gone", nil, true, nil},
	} {
		set.Store(&settings.Settings{AgentsClaudeArgs: tc.claudeArgs})
		if err := (&Launcher{mg}).startSessionHolderAs(dir, meta, nil, 80, 24, tc.resume); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		raw, err := os.ReadFile(filepath.Join(dir, "meta.json"))
		if err != nil {
			t.Fatal(err)
		}
		var saved Meta
		if err := json.Unmarshal(raw, &saved); err != nil {
			t.Fatal(err)
		}
		if got := saved.ChatMeta().AddDirs; !slices.Equal(got, tc.want) {
			t.Errorf("%s: chat add dirs = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// Every Claude chat reports each conversation start, so no source matcher.
const sessionStartSettings = `{"hooks":{"SessionStart":[{"hooks":[{"command":"gx agent session-start","timeout":10,"type":"command"}]}]}}`

func TestLaunchArgs(t *testing.T) {
	t.Parallel()
	claudeArgs := []string{"--verbose"}
	roots := []string{"/repo/.git/worktrees/wt", "/repo/.git", "/store/proj"}
	codex, err := harness.Lookup(harness.Codex)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name       string
		meta       Meta
		claudeArgs []string
		want       []string
	}{
		{"claude with a remote-control name", Meta{Harness: "claude", RemoteControl: "proj:loop/01"}, claudeArgs, []string{"--verbose", "--remote-control", "proj:loop/01"}},
		{"claude without a name", Meta{Harness: "claude"}, claudeArgs, []string{"--verbose"}},
		{"claude design bans AskUserQuestion", Meta{Harness: "claude", Flow: tickets.FlowDesign}, claudeArgs, []string{"--verbose", "--disallowedTools", "AskUserQuestion"}},
		{"claude triage bans AskUserQuestion", Meta{Harness: "claude", Flow: tickets.FlowTriage, FlowKey: "proj"}, claudeArgs, []string{"--verbose", "--disallowedTools", "AskUserQuestion"}},
		{"codex without a model or effort gets the shape only", Meta{Harness: "codex", RemoteControl: "proj:loop/01"}, claudeArgs, harness.CodexArgs(harness.CodexArgsInput{WritableRoots: roots, QuestionTool: true})},
		{"other harnesses get none", Meta{Harness: "agentfake"}, claudeArgs, nil},
		{"claude-args hold a system prompt", Meta{Harness: "claude"}, []string{"--append-system-prompt", "mine"}, []string{"--append-system-prompt", "mine"}},
		{"claude model and effort", Meta{Harness: "claude", Model: "sonnet", Effort: "medium"}, claudeArgs, []string{"--verbose", "--model", "sonnet", "--effort", "medium"}},
		{"claude empty model", Meta{Harness: "claude", Tier: "worker", Effort: "high"}, nil, []string{"--effort", "high"}},
		{"claude empty effort", Meta{Harness: "claude", Tier: "worker", Model: "opus"}, nil, []string{"--model", "opus"}},
		{"claude-args hold --model", Meta{Harness: "claude", Model: "opus", Effort: "high"}, []string{"--model", "x"}, []string{"--model", "x", "--effort", "high"}},
		{"claude-args hold --model=", Meta{Harness: "claude", Model: "opus", Effort: "high"}, []string{"--model=x"}, []string{"--model=x", "--effort", "high"}},
		{"claude-args hold --effort", Meta{Harness: "claude", Model: "opus", Effort: "high"}, []string{"--effort", "low"}, []string{"--effort", "low", "--model", "opus"}},
		{"claude-args hold both", Meta{Harness: "claude", Model: "opus", Effort: "high"}, []string{"--model", "x", "--effort", "low"}, []string{"--model", "x", "--effort", "low"}},
		{"claude tier with remote control and design", Meta{Harness: "claude", Flow: tickets.FlowDesign, Model: "opus", RemoteControl: "p:l/1"}, nil,
			[]string{"--disallowedTools", "AskUserQuestion", "--model", "opus", "--remote-control", "p:l/1"}},
		{"claude fix gets the ask hook", Meta{Harness: "claude", FixOf: "gx:e/01"}, nil, nil},
		{"codex light", Meta{Harness: "codex", Tier: "light", Model: "gpt-6-luna", Effort: "medium"}, claudeArgs, harness.CodexArgs(harness.CodexArgsInput{Model: "gpt-6-luna", Effort: "medium", WritableRoots: roots, QuestionTool: true})},
		{"codex empty model", Meta{Harness: "codex", Effort: "high"}, nil, harness.CodexArgs(harness.CodexArgsInput{Effort: "high", WritableRoots: roots, QuestionTool: true})},
		{"codex empty effort", Meta{Harness: "codex", Model: "gpt-6-astra"}, nil, harness.CodexArgs(harness.CodexArgsInput{Model: "gpt-6-astra", WritableRoots: roots, QuestionTool: true})},
		{"codex design keeps the guard", Meta{Harness: "codex", Flow: tickets.FlowDesign}, nil, harness.CodexArgs(harness.CodexArgsInput{WritableRoots: roots})},
		{"codex triage keeps the guard", Meta{Harness: "codex", Flow: tickets.FlowTriage, FlowKey: "proj"}, nil, harness.CodexArgs(harness.CodexArgsInput{WritableRoots: roots})},
		{"codex queue ticket keeps the guard", Meta{Harness: "codex", Ticket: "gx:e/01"}, nil, harness.CodexArgs(harness.CodexArgsInput{WritableRoots: roots})},
		{"codex fix keeps the guard", Meta{Harness: "codex", FixOf: "gx:e/01"}, nil, harness.CodexArgs(harness.CodexArgsInput{WritableRoots: roots})},
	} {
		want := tc.want
		if tc.meta.Harness == "claude" && tc.meta.Flow == tickets.FlowDesign {
			want = append(slices.Clone(want), harness.ClaudeGuardBashHookArgs()...)
		}
		if tc.meta.Harness == "claude" && tc.meta.Flow == "" {
			want = append(slices.Clone(want), harness.ClaudeAskHookArgs()...)
		}
		if tc.meta.Harness == "claude" {
			want = append(slices.Clone(want), "--settings", sessionStartSettings)
		}
		if tc.meta.Harness == "claude" && !slices.Contains(tc.claudeArgs, "--append-system-prompt") {
			want = append(slices.Clone(want), "--append-system-prompt-file", testFilesPrompt)
		}
		got := launchArgs(&tc.meta, tc.claudeArgs, roots, testFilesPrompt, false)
		if !slices.Equal(got, want) {
			t.Errorf("%s: args = %v, want %v", tc.name, got, want)
		}
		if tc.meta.Harness == "codex" {
			opts := harness.LaunchOptions{SessionID: "s", Args: got}
			resume, _ := codex.Resume("s", opts)
			for name, cmd := range map[string]harness.Command{"launch": codex.Launch(opts), "resume": resume} {
				if strings.Contains(strings.Join(cmd.Args, " "), "hooks.PermissionRequest") {
					t.Errorf("%s: %s args %q hook Codex approvals", tc.name, name, cmd.Args)
				}
			}
		}
	}
	if !slices.Equal(claudeArgs, []string{"--verbose"}) {
		t.Errorf("configured claude args mutated: %v", claudeArgs)
	}
}

func TestLaunchArgs_HandSwitchWinsOverConfiguredFlags(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		meta       Meta
		claudeArgs []string
		want       []string
	}{
		{"two-word flags", Meta{Harness: "claude", SwitchedByHand: true, Model: "opus", Effort: "high"}, []string{"--model", "x", "--verbose", "--effort", "low"}, []string{"--verbose", "--model", "opus", "--effort", "high"}},
		{"equals flags", Meta{Harness: "claude", SwitchedByHand: true, Model: "opus", Effort: "high"}, []string{"--model=x", "--effort=low"}, []string{"--model", "opus", "--effort", "high"}},
		{"empty effort keeps the configured flag", Meta{Harness: "claude", SwitchedByHand: true, Model: "opus"}, []string{"--model", "x", "--effort", "low"}, []string{"--effort", "low", "--model", "opus"}},
		{"without the flag a configured flag wins", Meta{Harness: "claude", Model: "opus", Effort: "high"}, []string{"--model", "x"}, []string{"--model", "x", "--effort", "high"}},
	} {
		want := append(slices.Clone(tc.want), harness.ClaudeAskHookArgs()...)
		want = append(want, "--settings", sessionStartSettings, "--append-system-prompt-file", testFilesPrompt)
		if got := launchArgs(&tc.meta, tc.claudeArgs, nil, testFilesPrompt, false); !slices.Equal(got, want) {
			t.Errorf("%s: args = %v, want %v", tc.name, got, want)
		}
	}
}

func TestLaunchArgs_CodexRootsIncludeLocksFollowUpsAndCheckData(t *testing.T) {
	t.Parallel()
	store, state, data := t.TempDir(), t.TempDir(), t.TempDir()
	for _, project := range []string{"proj", "gx"} {
		dir := filepath.Join(store, project)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "project.json"), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	set := &settings.Holder{}
	set.Store(&settings.Settings{RecoverySettings: config.RecoveryConfig{FollowUps: "retro"}})
	env := func() projects.Env {
		return projects.Env{TicketStore: store, Env: []string{"XDG_STATE_HOME=" + state, "XDG_DATA_HOME=" + data}}
	}
	mg := &Manager{settings: set, projects: projects.NewRegistry(env, nil, nil, set, nil, nil, nil)}
	meta := &Meta{Harness: "codex", Project: "proj", Dir: t.TempDir()}

	got := strings.Join(launchArgs(meta, nil, (&Launcher{mg}).codexRoots(meta), testFilesPrompt, false), " ")

	locks := filepath.Join(state, "gx", "locks")
	checkLogs := filepath.Join(data, "gx", "check")
	briefLogs := filepath.Join(data, "gx", "brief")
	for dir, want := range map[string]bool{
		locks:                      true,
		filepath.Join(state, "gx"): false,
		checkLogs:                  true,
		briefLogs:                  true,
		filepath.Join(data, "gx"):  false,
		filepath.Join(store, "proj", "follow-ups"): true,
		filepath.Join(store, "gx", "follow-ups"):   true,
		// The configured follow-ups epic.
		filepath.Join(store, "proj", "retro"): true,
		filepath.Join(store, "gx"):            false,
	} {
		if has := strings.Contains(got, `"`+dir+`"`); has != want {
			t.Errorf("root %s present = %v, want %v in %q", dir, has, want, got)
		}
	}
	for _, dir := range []string{locks, checkLogs, briefLogs} {
		if _, err := os.Stat(dir); err != nil {
			t.Errorf("%s not created before the launch: %v", dir, err)
		}
	}
}

func TestLaunchArgs_CodexPassEnvPolicyOnlyWhenOnAndOnlyForCodex(t *testing.T) {
	t.Parallel()
	for _, meta := range []Meta{{Harness: "codex"}, {Harness: "codex", Ticket: "gx:e/01"}} {
		off := strings.Join(launchArgs(&meta, nil, nil, testFilesPrompt, false), " ")
		if strings.Contains(off, "shell_environment_policy") {
			t.Errorf("%+v off: args carry the policy: %s", meta, off)
		}
		on := strings.Join(launchArgs(&meta, nil, nil, testFilesPrompt, true), " ")
		for _, want := range []string{
			"-c shell_environment_policy.inherit=all",
			"-c shell_environment_policy.ignore_default_excludes=true",
			"-c shell_environment_policy.exclude=[]",
			"-c shell_environment_policy.include_only=[]",
		} {
			if !strings.Contains(on, want) {
				t.Errorf("%+v on: args lack %q", meta, want)
			}
		}
	}
}

// A plain Codex chat, new or resumed (both run launchArgs), turns the question
// tool on and drops its guard. Every other Codex launch (conflict and doctor
// agents among them run as a Queue ticket or a Fix session) keeps the guard
// and never gets the flag.
func TestLaunchArgs_CodexQuestionToolOnPlainChatOnly(t *testing.T) {
	t.Parallel()
	guard := func(args []string) bool {
		return slices.ContainsFunc(args, func(a string) bool {
			return strings.HasPrefix(a, "hooks.PreToolUse=") && strings.Contains(a, harness.CodexQuestionTool)
		})
	}
	for _, tc := range []struct {
		name  string
		meta  Meta
		plain bool
	}{
		{"plain chat", Meta{Harness: "codex"}, true},
		{"queue ticket", Meta{Harness: "codex", Ticket: "gx:e/01"}, false},
		{"fix agent", Meta{Harness: "codex", FixOf: "gx:e/01"}, false},
		{"design", Meta{Harness: "codex", Flow: tickets.FlowDesign}, false},
		{"triage", Meta{Harness: "codex", Flow: tickets.FlowTriage, FlowKey: "proj"}, false},
	} {
		args := launchArgs(&tc.meta, nil, []string{"/repo/.git"}, testFilesPrompt, false)
		if got := slices.Contains(args, harness.CodexQuestionToolFlag); got != tc.plain {
			t.Errorf("%s: question tool flag = %v, want %v", tc.name, got, tc.plain)
		}
		if !slices.Contains(args, "--no-daemon") {
			t.Errorf("%s: args lack --no-daemon", tc.name)
		}
		if got := guard(args); got == tc.plain {
			t.Errorf("%s: question guard hook = %v, want %v", tc.name, got, !tc.plain)
		}
	}
}

// askHookInSettings reports whether the merged --settings of a claude launch
// carries a PreToolUse hook for AskUserQuestion with the 600 s timeout.
func askHookInSettings(t *testing.T, args []string) bool {
	t.Helper()
	merged := harness.MergeClaudeSettings(args)
	for i, a := range merged {
		if a != "--settings" || i+1 >= len(merged) {
			continue
		}
		var s struct {
			Hooks struct {
				PreToolUse []struct {
					Matcher string `json:"matcher"`
					Hooks   []struct {
						Command string `json:"command"`
						Timeout int    `json:"timeout"`
					} `json:"hooks"`
				} `json:"PreToolUse"`
			} `json:"hooks"`
		}
		if err := json.Unmarshal([]byte(merged[i+1]), &s); err != nil {
			t.Fatal(err)
		}
		for _, g := range s.Hooks.PreToolUse {
			if g.Matcher == "AskUserQuestion" && len(g.Hooks) == 1 && g.Hooks[0].Command == "gx agent ask-question" && g.Hooks[0].Timeout == 600 {
				return true
			}
		}
	}
	return false
}

func TestLaunchArgs_ClaudeBashGuardOnDesignLaunchAndResumeOnly(t *testing.T) {
	t.Parallel()
	h, err := harness.Lookup(harness.Claude)
	if err != nil {
		t.Fatal(err)
	}
	configured := []string{"--settings", `{"hooks":{"PreToolUse":[{"matcher":"Write","hooks":[{"type":"command","command":"mine"}]}]}}`}
	for _, tc := range []struct {
		name       string
		meta       Meta
		claudeArgs []string
		want       []string
	}{
		{"design", Meta{Harness: "claude", Flow: tickets.FlowDesign}, nil, []string{"Bash gx agent guard-bash"}},
		{"design with configured hooks", Meta{Harness: "claude", Flow: tickets.FlowDesign}, configured, []string{"Write mine", "Bash gx agent guard-bash"}},
		{"plain", Meta{Harness: "claude"}, nil, nil},
		{"triage", Meta{Harness: "claude", Flow: tickets.FlowTriage, FlowKey: "proj"}, nil, nil},
		{"queue ticket", Meta{Harness: "claude", Ticket: "gx:e/01"}, nil, nil},
		{"fix", Meta{Harness: "claude", FixOf: "gx:e/01"}, nil, nil},
	} {
		opts := harness.LaunchOptions{SessionID: "s", Args: launchArgs(&tc.meta, tc.claudeArgs, nil, testFilesPrompt, false)}
		resume, _ := h.Resume("s", opts)
		for name, cmd := range map[string]harness.Command{"launch": h.Launch(opts), "resume": resume} {
			var got []string
			for i, a := range cmd.Args {
				for _, denied := range []string{"Agent(", "ReportFindings", "ListAgents"} {
					if strings.Contains(a, denied) {
						t.Errorf("%s %s: unexpected deny entry %s in %q", tc.name, name, denied, a)
					}
				}
				if a != "--settings" {
					continue
				}
				for _, lean := range []string{"syncClaudeAiSkills", "disableClaudeAiConnectors", "skillListingMaxDescChars", "skillListingBudgetFraction"} {
					if strings.Contains(cmd.Args[i+1], lean) {
						t.Errorf("%s %s: settings hold %s", tc.name, name, lean)
					}
				}
				var s struct {
					Hooks struct {
						PreToolUse []struct {
							Matcher string `json:"matcher"`
							Hooks   []struct {
								Command string `json:"command"`
							} `json:"hooks"`
						} `json:"PreToolUse"`
					} `json:"hooks"`
				}
				if err := json.Unmarshal([]byte(cmd.Args[i+1]), &s); err != nil {
					t.Fatal(err)
				}
				for _, g := range s.Hooks.PreToolUse {
					// The ask hook has its own test.
					if g.Matcher != "AskUserQuestion" {
						got = append(got, g.Matcher+" "+g.Hooks[0].Command)
					}
				}
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("%s %s: hooks = %q, want %q", tc.name, name, got, tc.want)
			}
		}
	}
}

func TestLaunchArgs_ClaudeAskHookOnPlainAndFixLaunchOnly(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		meta Meta
		want bool
	}{
		{"plain", Meta{Harness: "claude"}, true},
		{"design", Meta{Harness: "claude", Flow: tickets.FlowDesign}, false},
		{"triage", Meta{Harness: "claude", Flow: tickets.FlowTriage, FlowKey: "proj"}, false},
		{"queue ticket", Meta{Harness: "claude", Ticket: "gx:e/01"}, false},
		{"fix", Meta{Harness: "claude", FixOf: "gx:e/01"}, true},
	} {
		if got := askHookInSettings(t, launchArgs(&tc.meta, []string{"--verbose"}, nil, testFilesPrompt, false)); got != tc.want {
			t.Errorf("%s: ask hook installed = %v, want %v", tc.name, got, tc.want)
		}
	}
}
