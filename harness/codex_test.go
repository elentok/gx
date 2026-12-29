package harness_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/selfbuild"
)

// folderScreen classifies text with the real Codex harness and asks f for it.
func folderScreen(t *testing.T, f *harness.FolderAccess, text string) (harness.Startup, error) {
	t.Helper()
	h, err := harness.Lookup(harness.Codex)
	if err != nil {
		t.Fatal(err)
	}
	return f.Answer(h.StartupScreen(nil, strings.Split(text, "\n")))
}

const folderAccessScreen = "Folder access\n  Opening will not change saved trust.\n› 1. Open restricted"

func TestFolderAccess_OpensRestrictedOnce(t *testing.T) {
	t.Parallel()
	f := harness.FolderAccess{OpenRestricted: true}
	for i, want := range []string{"\r", ""} {
		got, err := folderScreen(t, &f, folderAccessScreen)
		if err != nil || got.Key != want {
			t.Errorf("answer %d = %+v, %v; want key %q", i, got, err, want)
		}
	}
}

func TestFolderAccess_RepeatsAStillVisibleDialogSpacedAndCapped(t *testing.T) {
	t.Parallel()
	now := time.Unix(1000, 0)
	f := harness.FolderAccess{OpenRestricted: true, Now: func() time.Time { return now }}
	sent := 0
	for _, step := range []struct {
		advance time.Duration
		screen  string
		want    string
	}{
		{0, folderAccessScreen, "\r"},
		{harness.FolderAccessRepeat - 1, folderAccessScreen, ""},
		{1, folderAccessScreen, "\r"},
		{harness.FolderAccessRepeat, "› ready", ""},
		{harness.FolderAccessRepeat, folderAccessScreen, "\r"},
		{harness.FolderAccessRepeat, folderAccessScreen, "\r"},
		{harness.FolderAccessRepeat, folderAccessScreen, "\r"},
		{harness.FolderAccessRepeat, folderAccessScreen, ""},
	} {
		now = now.Add(step.advance)
		got, err := folderScreen(t, &f, step.screen)
		if err != nil || got.Key != step.want {
			t.Errorf("after %v on %q = %+v, %v; want key %q", step.advance, step.screen, got, err, step.want)
		}
		if got.Key != "" {
			sent++
		}
	}
	if sent != harness.FolderAccessMaxEnters {
		t.Errorf("sent %d Enters, want %d", sent, harness.FolderAccessMaxEnters)
	}
}

func TestFolderAccess_RefusesATrustDialog(t *testing.T) {
	t.Parallel()
	for _, text := range []string{
		"Folder access\nTrust this folder? Codex can read",
		"Trust this directory?",
		"Do you trust the contents of this directory?",
		"Trust this folder?\n  1. Yes\n  2. Open restricted",
	} {
		got, err := folderScreen(t, &harness.FolderAccess{OpenRestricted: true}, text)
		if err == nil || got.Key != "" {
			t.Errorf("%q = %+v, %v; want no key and an error", text, got, err)
		}
	}
}

func TestFolderAccess_OtherLaunchesAnswerAsBefore(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		folderAccessScreen:      "",
		"Trust this directory?": "\r",
		"Hooks review":          "\r",
	} {
		got, err := folderScreen(t, &harness.FolderAccess{}, text)
		if err != nil || got.Key != want {
			t.Errorf("%q = %+v, %v; want key %q", text, got, err, want)
		}
	}
}

func TestFolderAccess_BlockedOnlyForARestrictedLaunchShowingTheDialog(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name           string
		openRestricted bool
		scrolled, rows string
		want           bool
	}{
		{"restricted launch at the dialog", true, "", folderAccessScreen, true},
		{"other launch at the dialog", false, "", folderAccessScreen, false},
		{"dialog only in the scrollback", true, folderAccessScreen, "› ready", false},
		{"trust dialog with a restricted row", true, "", "Trust this folder?\n  2. Open restricted", false},
	} {
		f := harness.FolderAccess{OpenRestricted: tc.openRestricted}
		if got := f.Blocked(strings.Split(tc.scrolled, "\n"), strings.Split(tc.rows, "\n")); got != tc.want {
			t.Errorf("%s: Blocked = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestCodexSessionEnv(t *testing.T) {
	t.Parallel()
	got := harness.CodexSessionEnv("/a/dir")
	want := []string{
		"GX_CODEX_SESSION_FILE=/a/dir/codex-session.json",
	}
	if !slices.Equal(got, want) {
		t.Errorf("CodexSessionEnv = %v, want %v", got, want)
	}
}

func TestCodexHarness_GrantsOnlyItsSessionCheckoutBinDir(t *testing.T) {
	t.Parallel()
	session := t.TempDir()
	existing := t.TempDir()
	h, err := harness.Lookup(harness.Codex)
	if err != nil {
		t.Fatal(err)
	}
	opts := harness.LaunchOptions{
		Args: harness.CodexArgs(harness.CodexArgsInput{WritableRoots: []string{existing}}),
		Env:  harness.CodexSessionEnv(session),
	}
	resumed, _ := h.Resume("conversation", opts)
	for _, command := range []harness.Command{h.Launch(opts), resumed} {
		bins := filepath.Join(session, "checkout-bin")
		if got := harness.LookupEnv(command.Env, selfbuild.CheckoutBinDirEnv); got != bins {
			t.Errorf("checkout binary dir = %q, want %q", got, bins)
		}
		got := strings.Join(command.Args, " ")
		for _, want := range []string{existing, bins} {
			if !strings.Contains(got, `"`+want+`"`) {
				t.Errorf("writable roots lack %q in %q", want, got)
			}
		}
		if strings.Contains(got, `"`+session+`"`) {
			t.Errorf("session dir %q granted in %q", session, got)
		}
	}
	if _, err := os.Stat(filepath.Join(session, "checkout-bin")); err != nil {
		t.Fatal(err)
	}
}

func TestCodexDisplayName(t *testing.T) {
	t.Parallel()
	h, err := harness.Lookup(harness.Codex)
	if err != nil {
		t.Fatal(err)
	}
	for title, want := range map[string]string{
		"[ ! ] Action Required":      "",
		"[ . ] Action Required":      "",
		"[ ! ] Action Required | gx": "",
		"[ . ] Action Required | gx": "",
		"Run tests | gx":             "Run tests | gx",
		"⠋ Run tests | gx":           "Run tests | gx",
		"Action Required":            "Action Required",
	} {
		got, ok := h.DisplayName([]byte("\x1b]0;" + title + "\a"))
		if got != want || ok != (want != "") {
			t.Errorf("DisplayName(%q) = %q, %v, want %q", title, got, ok, want)
		}
	}
}

func TestCodexReadSessionID(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if got := harness.ReadCodexSessionID(dir); got != "" {
		t.Errorf("missing file: got %q, want empty", got)
	}
	file := filepath.Join(dir, harness.CodexSessionFile)
	if err := os.WriteFile(file, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := harness.ReadCodexSessionID(dir); got != "" {
		t.Errorf("malformed file: got %q, want empty", got)
	}
	if err := os.WriteFile(file, []byte(`{"session_id":"abc-123","cwd":"/x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := harness.ReadCodexSessionID(dir); got != "abc-123" {
		t.Errorf("saved id: got %q, want abc-123", got)
	}
}

func TestCodexWritableRoots(t *testing.T) {
	t.Parallel()
	plain := t.TempDir()
	if got := harness.CodexWritableRoots(plain, "/x", "/y"); !slices.Equal(got, []string{"/x", "/y"}) {
		t.Errorf("non-repo: got %v, want extras only", got)
	}
	repo := t.TempDir()
	if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	got := harness.CodexWritableRoots(repo, "/x", "/y")
	if len(got) != 4 || !slices.Equal(got[2:], []string{"/x", "/y"}) {
		t.Fatalf("repo: got %v, want two git dirs then extras", got)
	}
	if !strings.HasSuffix(got[0], ".git") || !strings.HasSuffix(got[1], ".git") {
		t.Errorf("git dirs = %v", got[:2])
	}
}

func TestCodexArgs_Shape(t *testing.T) {
	t.Parallel()
	roots := []string{"/repo/.git/worktrees/wt", "/repo/.git", "/store/proj", "/store/proj/epic"}
	evolve := append(slices.Clone(roots), "/store/gx/follow-ups", "/store/gx")
	for _, tc := range []struct {
		name string
		in   harness.CodexArgsInput
	}{
		{"queue implement", harness.CodexArgsInput{Model: "gpt-6.1-sol", Effort: "medium", WritableRoots: roots}},
		{"queue evolve", harness.CodexArgsInput{Model: "gpt-6.1-sol", Effort: "medium", WritableRoots: evolve}},
		{"agents tab", harness.CodexArgsInput{WritableRoots: roots[:3]}},
		{"design with model only", harness.CodexArgsInput{Model: "gpt-6-astra", WritableRoots: roots[:3]}},
		{"fix agent with effort only", harness.CodexArgsInput{Effort: "high", WritableRoots: roots[:3]}},
		{"no roots", harness.CodexArgsInput{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			args := harness.CodexArgs(tc.in)
			joined := strings.Join(args, " ")
			for _, want := range []string{
				"-c check_for_update_on_startup=false",
				"--approve-for-me",
				"-c sandbox_workspace_write.network_access=true",
				"-c disable_paste_burst=true",
				"--dangerously-bypass-hook-trust",
			} {
				if strings.Count(joined, want) != 1 {
					t.Errorf("%q appears %d times in %q, want once", want, strings.Count(joined, want), joined)
				}
			}
			for _, never := range []string{"--add-dir", "danger-full-access", "untrusted", "--sandbox ", "--ask-for-approval", "hooks.PermissionRequest"} {
				if strings.Contains(joined, never) {
					t.Errorf("%q in %q", never, joined)
				}
			}
			if len(tc.in.WritableRoots) == 0 {
				if strings.Contains(joined, "writable_roots") {
					t.Errorf("writable_roots in %q with no roots", joined)
				}
			} else {
				i := slices.IndexFunc(args, func(a string) bool { return strings.HasPrefix(a, "sandbox_workspace_write.writable_roots=") })
				if i < 1 || args[i-1] != "-c" {
					t.Fatalf("no -c writable_roots in %q", joined)
				}
				for _, r := range tc.in.WritableRoots {
					if !strings.Contains(args[i], `"`+r+`"`) {
						t.Errorf("writable_roots %s lacks %s", args[i], r)
					}
				}
			}
			if got := slices.Contains(args, "--model"); got != (tc.in.Model != "") {
				t.Errorf("--model present = %v, model = %q", got, tc.in.Model)
			}
			if got := strings.Contains(joined, "model_reasoning_effort="); got != (tc.in.Effort != "") {
				t.Errorf("effort flag present = %v, effort = %q", got, tc.in.Effort)
			}
		})
	}
}

func TestCodexArgs_HookSet(t *testing.T) {
	t.Parallel()
	args := harness.CodexArgs(harness.CodexArgsInput{})
	want := `hooks.PreToolUse=[` +
		`{matcher="Bash",hooks=[{type="command",command="gx agent guard-bash --harness codex"}]},` +
		`{matcher="request_user_input",hooks=[{type="command",command="gx agent guard-question"}]}]`
	i := slices.Index(args, want)
	if i < 1 || args[i-1] != "-c" {
		t.Errorf("args %q lack -c %s", args, want)
	}
	// The prompt belongs to a fresh Launch, never the shared args Resume reuses.
	if strings.Contains(strings.Join(args, " "), "developer_instructions") {
		t.Errorf("CodexArgs carries developer_instructions: %q", args)
	}
}

func TestCodexArgs_QuestionTool(t *testing.T) {
	t.Parallel()
	args := harness.CodexArgs(harness.CodexArgsInput{QuestionTool: true})
	joined := strings.Join(args, " ")
	if !slices.Contains(args, "--no-daemon") || !strings.Contains(joined, "-c "+harness.CodexQuestionToolFlag) {
		t.Errorf("args %q lack --no-daemon or the question flag", args)
	}
	if strings.Contains(joined, "request_user_input\"") || strings.Contains(joined, "guard-question") {
		t.Errorf("args %q keep the question guard", args)
	}
	if !strings.Contains(joined, "guard-bash") {
		t.Errorf("args %q lost the Bash guard", args)
	}
	guardedArgs := harness.CodexArgs(harness.CodexArgsInput{})
	guarded := strings.Join(guardedArgs, " ")
	if strings.Contains(guarded, harness.CodexQuestionToolFlag) {
		t.Errorf("guarded args carry the question tool: %q", guarded)
	}
	if !slices.Contains(guardedArgs, "--no-daemon") {
		t.Errorf("guarded args lack --no-daemon: %q", guarded)
	}
}

func TestCodexHarness_GuardedArgsPinNoDaemonOnLaunchAndResume(t *testing.T) {
	t.Parallel()
	h, err := harness.Lookup(harness.Codex)
	if err != nil {
		t.Fatal(err)
	}
	opts := harness.LaunchOptions{Args: harness.CodexArgs(harness.CodexArgsInput{})}
	resume, ok := h.Resume("abc", opts)
	if !ok {
		t.Fatal("Resume not supported")
	}
	for name, args := range map[string][]string{"Launch": h.Launch(opts).Args, "Resume": resume.Args} {
		if !slices.Contains(args, "--no-daemon") {
			t.Errorf("guarded %s args %q lack --no-daemon", name, args)
		}
	}
}

func TestCodexHarness_PlainChatArgsReachLaunchAndResume(t *testing.T) {
	t.Parallel()
	h, err := harness.Lookup(harness.Codex)
	if err != nil {
		t.Fatal(err)
	}
	opts := harness.LaunchOptions{Args: harness.CodexArgs(harness.CodexArgsInput{QuestionTool: true})}
	resume, ok := h.Resume("abc", opts)
	if !ok {
		t.Fatal("Resume not supported")
	}
	if !slices.Equal(resume.Args[:2], []string{"resume", "abc"}) {
		t.Errorf("Resume args = %q, want resume abc first", resume.Args)
	}
	for name, args := range map[string][]string{"Launch": h.Launch(opts).Args, "Resume": resume.Args} {
		joined := strings.Join(args, " ")
		if !slices.Contains(args, "--no-daemon") || !strings.Contains(joined, "-c "+harness.CodexQuestionToolFlag) {
			t.Errorf("%s args %q lack --no-daemon or the question flag", name, args)
		}
	}
}

func TestCodexArgs_PassEnvPolicy(t *testing.T) {
	t.Parallel()
	h, err := harness.Lookup(harness.Codex)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(harness.CodexArgs(harness.CodexArgsInput{}), " "); strings.Contains(got, "shell_environment_policy") {
		t.Errorf("args without PassEnv carry the policy: %s", got)
	}
	for _, questionTool := range []bool{false, true} {
		opts := harness.LaunchOptions{Args: harness.CodexArgs(harness.CodexArgsInput{PassEnv: true, QuestionTool: questionTool})}
		resume, ok := h.Resume("abc", opts)
		if !ok {
			t.Fatal("Resume not supported")
		}
		for name, args := range map[string][]string{"Launch": h.Launch(opts).Args, "Resume": resume.Args} {
			joined := strings.Join(args, " ")
			for _, want := range []string{
				"-c shell_environment_policy.inherit=all",
				"-c shell_environment_policy.ignore_default_excludes=true",
				"-c shell_environment_policy.exclude=[]",
				"-c shell_environment_policy.include_only=[]",
				"--dangerously-bypass-hook-trust",
			} {
				if !strings.Contains(joined, want) {
					t.Errorf("%s (QuestionTool %v) args lack %q: %s", name, questionTool, want, joined)
				}
			}
			if !slices.Contains(args, "--no-daemon") {
				t.Errorf("%s (QuestionTool %v) args lack --no-daemon: %s", name, questionTool, joined)
			}
		}
	}
}

func TestCodexHarness_NoteFileSentenceIsOnLaunchOnlyAndOneLine(t *testing.T) {
	t.Parallel()
	h, err := harness.Lookup(harness.Codex)
	if err != nil {
		t.Fatal(err)
	}
	opts := harness.LaunchOptions{NoteFile: "/s/e/launch/01-note.md"}
	want := "developer_instructions=" + harness.TOMLString(harness.GXSystemPromptFor(harness.Codex)+" "+harness.GXNoteSentence(opts.NoteFile))
	launch := h.Launch(opts)
	if !slices.Contains(launch.Args, want) {
		t.Errorf("Launch args = %q, want %q", launch.Args, want)
	}
	if strings.Contains(want, `\n`) {
		t.Errorf("value has a newline: %q", want)
	}
	resume, _ := h.Resume("abc", opts)
	if strings.Contains(strings.Join(resume.Args, " "), "developer_instructions") {
		t.Errorf("Resume args = %q, want no developer_instructions", resume.Args)
	}
}

func TestCodexHarness_FilesOnlyLaunchCarriesTheSentenceAndResumeNothing(t *testing.T) {
	t.Parallel()
	h, err := harness.Lookup(harness.Codex)
	if err != nil {
		t.Fatal(err)
	}
	opts := harness.LaunchOptions{Args: []string{"--model", "m"}, FilesOnly: true}
	launch := h.Launch(opts)
	want := []string{"--model", "m", "-c", "developer_instructions=" + harness.TOMLString(harness.GXFilesSentence)}
	if !slices.Equal(launch.Args, want) {
		t.Errorf("Launch args = %q, want %q", launch.Args, want)
	}
	resume, _ := h.Resume("abc", opts)
	if strings.Contains(strings.Join(resume.Args, " "), "developer_instructions") {
		t.Errorf("Resume args = %q, want no developer_instructions", resume.Args)
	}
}

func TestCodexJudgeArgs_LocksTheJudgeDown(t *testing.T) {
	t.Parallel()
	// The temp dir is itself behind a symlink on macOS.
	checkout, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(checkout, link); err != nil {
		t.Fatal(err)
	}
	args, err := harness.CodexJudgeArgs(harness.CodexJudgeInput{
		Model: "gpt-6.1-sol", Effort: "medium", Checkout: link,
		Server: harness.CodexMCPServer{
			Name: "srv", Command: "/bin/gx",
			Args: []string{"judge-mcp", "--judge", "p:e/01"}, Tools: []string{"one", "two"},
			Env: []string{"XDG_STATE_HOME=/st"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	quoted := harness.TOMLString(checkout)
	want := []string{
		"-c", "check_for_update_on_startup=false",
		"-c", "disable_paste_burst=true",
		"--dangerously-bypass-hook-trust",
		"-c", `hooks.PreToolUse=[` +
			`{matcher="Bash",hooks=[{type="command",command="gx agent guard-bash --harness codex"}]},` +
			`{matcher="send_message_to_user_async|codex_tui.*",hooks=[{type="command",` +
			`command="echo 'gx: a judge cannot use this tool' >&2; exit 2"}]}]`,
		"-c", `hooks.SessionStart=[{hooks=[{type="command",command=` + harness.TOMLString(harness.CodexSessionStartCommand) + `,timeout=10}]}]`,
		"--no-daemon",
		"-c", `default_permissions="gx-worker"`,
		"-c", `permissions.gx-worker.filesystem={":minimal"="read",` + quoted + `="read",` +
			`"/tmp"="deny","/private/tmp"="deny","/private/var/tmp"="deny"}`,
		"-c", "permissions.gx-worker.network.enabled=false",
		"-c", `approval_policy="never"`,
		"-c", `web_search="disabled"`,
		"-c", "agents.enabled=false",
		"--disable", "apps", "--disable", "plugins", "--disable", "computer_use",
		"--disable", "browser_use", "--disable", "image_generation",
		"--disable", "multi_agent", "--disable", "goals",
		"-c", "include_apps_instructions=false",
		"-c", "skills.include_instructions=false",
		"-c", "project_doc_max_bytes=0",
		"-c", `projects={` + quoted + `={trust_level="untrusted"}}`,
		"-c", `mcp_servers.codex_tui={command="true",enabled=false}`,
		"-c", "tools.experimental_request_user_input.enabled=false",
		"-c", `mcp_servers.srv={command="/bin/gx",args=["judge-mcp","--judge","p:e/01"],required=true,` +
			`startup_timeout_sec=120,enabled_tools=["one","two"],default_tools_approval_mode="approve",` +
			`omit_tools_from=["deferred","code_mode"],env={"XDG_STATE_HOME"="/st"}}`,
		"-c", "tool_output_token_limit=10000",
		"--model", "gpt-6.1-sol",
		"-c", `model_reasoning_effort="medium"`,
	}
	if !slices.Equal(args, want) {
		t.Errorf("args = %q\nwant %q", args, want)
	}

	bare, err := harness.CodexJudgeArgs(harness.CodexJudgeInput{Checkout: checkout})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(bare, " ")
	for _, never := range []string{"--model", "model_reasoning_effort", "env={"} {
		if strings.Contains(joined, never) {
			t.Errorf("%q in %q with nothing set", never, joined)
		}
	}
}

func TestCodexJudgeArgs_RefusesAMissingCheckout(t *testing.T) {
	t.Parallel()
	_, err := harness.CodexJudgeArgs(harness.CodexJudgeInput{Checkout: filepath.Join(t.TempDir(), "gone")})
	if err == nil {
		t.Error("no error for a checkout that does not exist")
	}
}

func TestCodexJudgeThreadGuard_RefusesWithAReason(t *testing.T) {
	t.Parallel()
	var stderr strings.Builder
	cmd := exec.Command("sh", "-c", harness.CodexJudgeThreadGuardCommand)
	cmd.Stderr = &stderr
	var exit *exec.ExitError
	// Codex blocks a call only on exit 2 with a reason on stderr.
	if err := cmd.Run(); !errors.As(err, &exit) || exit.ExitCode() != 2 || stderr.Len() == 0 {
		t.Errorf("guard: err = %v, stderr = %q, want exit 2 with a reason", err, stderr.String())
	}
}

func TestCodexHarness_OwnArgsGetNoPromptAndNoWritableDirs(t *testing.T) {
	t.Parallel()
	session := t.TempDir()
	h, err := harness.Lookup(harness.Codex)
	if err != nil {
		t.Fatal(err)
	}
	opts := harness.LaunchOptions{
		Args: []string{"--model", "m"}, OwnArgs: true, NoteFile: "/s/note.md",
		Env: harness.CodexSessionEnv(session),
	}
	resume, _ := h.Resume("abc", opts)
	for name, tc := range map[string]struct {
		got  harness.Command
		want []string
	}{
		"Launch": {h.Launch(opts), []string{"--model", "m"}},
		"Resume": {resume, []string{"resume", "abc", "--model", "m"}},
	} {
		if !slices.Equal(tc.got.Args, tc.want) {
			t.Errorf("%s args = %q, want %q", name, tc.got.Args, tc.want)
		}
		want := filepath.Join(session, harness.CodexSessionFile)
		if got := harness.LookupEnv(tc.got.Env, harness.CodexSessionFileEnv); got != want {
			t.Errorf("%s session file = %q, want %q", name, got, want)
		}
	}
	if _, err := os.Stat(filepath.Join(session, "checkout-bin")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("checkout-bin: err = %v, want none made", err)
	}
}

func TestCodexArgs_RootsAreDeduped(t *testing.T) {
	t.Parallel()
	args := strings.Join(harness.CodexArgs(harness.CodexArgsInput{WritableRoots: []string{"/a/.git", "/a/.git", "/b"}}), " ")
	if want := `writable_roots=["/a/.git","/b"]`; !strings.Contains(args, want) {
		t.Errorf("args = %q, want %q", args, want)
	}
}

func TestCodexHarness_LaunchDropsTheStaleClaudeSessionID(t *testing.T) {
	t.Setenv("CLAUDE_CODE_SESSION_ID", "stale")
	h, err := harness.Lookup(harness.Codex)
	if err != nil {
		t.Fatal(err)
	}
	for _, kv := range h.Launch(harness.LaunchOptions{}).Env {
		if strings.HasPrefix(kv, "CLAUDE_CODE_SESSION_ID=") {
			t.Errorf("Codex launch env carries %q", kv)
		}
	}
}

func TestCodexHarness_LaunchAndResume(t *testing.T) {
	t.Parallel()
	h, err := harness.Lookup(harness.Codex)
	if err != nil {
		t.Fatal(err)
	}
	opts := harness.LaunchOptions{SessionID: "ignored", Args: []string{"--model", "m"}}
	launch := h.Launch(opts)
	wantPrompt := "developer_instructions=" + harness.TOMLString(harness.GXSystemPromptFor(harness.Codex))
	if launch.Name != "codex" || !slices.Equal(launch.Args, []string{"--model", "m", "-c", wantPrompt}) {
		t.Errorf("Launch = %+v, want codex --model m plus the developer_instructions flag, no session-id flag", launch)
	}
	filesOnly := h.Launch(harness.LaunchOptions{Args: []string{"--model", "m"}, FilesOnly: true})
	wantFiles := "developer_instructions=" + harness.TOMLString(harness.GXFilesSentence)
	if !slices.Equal(filesOnly.Args, []string{"--model", "m", "-c", wantFiles}) {
		t.Errorf("FilesOnly Launch args = %q, want the files sentence alone", filesOnly.Args)
	}
	if strings.Contains(strings.Join(launch.Args, " "), "ignored") {
		t.Errorf("Launch passed the session id: %v", launch.Args)
	}
	resume, ok := h.Resume("abc", opts)
	if !ok || resume.Name != "codex" || !slices.Equal(resume.Args, []string{"resume", "abc", "--model", "m"}) {
		t.Errorf("Resume = %+v, %v, want codex resume abc --model m", resume, ok)
	}
	opts.Cwd = "/work/dir"
	resume, _ = h.Resume("abc", opts)
	if !slices.Equal(resume.Args, []string{"resume", "abc", "--cd", "/work/dir", "--model", "m"}) {
		t.Errorf("Resume with a cwd = %q, want resume abc --cd /work/dir --model m", resume.Args)
	}
	if _, err := h.Watch(0, time.Time{}, nil, nil); err != nil {
		t.Errorf("Watch error = %v, want a watcher", err)
	}
	if name, ok := h.DisplayName([]byte("x")); ok || name != "" {
		t.Errorf("DisplayName without a title = %q, %v, want none", name, ok)
	}
	if name, ok := h.DisplayName([]byte("\x1b]0;⠋ Run tests | gx\a")); !ok || name != "Run tests | gx" {
		t.Errorf("DisplayName = %q, %v, want the title without its spinner", name, ok)
	}
	if got := h.StartupScreen(nil, nil); got != (harness.Startup{}) {
		t.Errorf("StartupScreen = %+v, want zero", got)
	}
}
