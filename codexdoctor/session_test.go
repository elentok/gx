package codexdoctor

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/agentfake/codex"
)

// The test binary doubles as fakecodex, as agentfake's own tests do.
func TestMain(m *testing.M) {
	if os.Getenv(agentfake.CodexEnv) == "1" {
		codex.TUICodex()
	}
	os.Exit(runWithTripwire(m))
}

// runWithTripwire puts a `codex` first on PATH that only records its launch,
// and fails the run when any test reached it instead of a fake of its own.
func runWithTripwire(m *testing.M) int {
	bin, err := os.MkdirTemp("", "codex-tripwire-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "codex tripwire:", err)
		return 1
	}
	defer os.RemoveAll(bin)
	launches := filepath.Join(bin, "launches")
	script := "#!/bin/sh\necho \"cwd=$PWD args=$*\" >> '" + launches + "'\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "codex"), []byte(script), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "codex tripwire:", err)
		return 1
	}
	path := bin + string(os.PathListSeparator) + os.Getenv("PATH")
	if err := os.Setenv("PATH", path); err != nil {
		fmt.Fprintln(os.Stderr, "codex tripwire:", err)
		return 1
	}
	code := m.Run()
	got, err := os.ReadFile(launches)
	if os.IsNotExist(err) {
		return code
	}
	fmt.Fprintf(os.Stderr, "FAIL: a test started `codex` from the caller's PATH (err=%v):\n%s", err, got)
	return 1
}

// fakeEnv puts a `codex` script first on PATH. HOME and CODEX_HOME are temp
// dirs, so nothing reads the real ~/.codex.
func fakeEnv(t *testing.T, script string, extra ...string) []string {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "codex"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	return append([]string{
		"PATH=" + bin + ":" + os.Getenv("PATH"),
		"HOME=" + t.TempDir(),
		"CODEX_HOME=" + t.TempDir(),
	}, extra...)
}

const launchScript = `for a; do [ "$a" = debug ] && found=1; done
[ -n "$FAKE_REJECT" ] && { echo "error: unexpected argument '--approve-for-me'" >&2; exit 2; }
[ -n "$FAKE_OUT" ] && echo "$CODEX_HOME" > "$FAKE_OUT"
exit 0
`

func TestLaunchSession_AcceptedRunsDebugPromptInputInIsolatedHome(t *testing.T) {
	out := filepath.Join(t.TempDir(), "codex-home")
	env := fakeEnv(t, launchScript, "FAKE_OUT="+out)
	rec, err := NewDrivers(env).Session(LaunchSession)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Launch.Err != "" {
		t.Fatalf("Launch.Err = %q, want none", rec.Launch.Err)
	}
	if !slices.Contains(rec.Launch.Args, "--approve-for-me") {
		t.Errorf("Launch.Args = %v, want gx's launch args", rec.Launch.Args)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if home := strings.TrimSpace(string(got)); home == "" || home == env[2][len("CODEX_HOME="):] {
		t.Errorf("codex ran with CODEX_HOME %q, want an isolated one", home)
	}
	if detail, ok := checkLaunchFlags(Input{Recording: rec}); !ok {
		t.Errorf("checkLaunchFlags = %q, want pass", detail)
	}
}

func TestLaunchSession_RejectedNamesTheFlag(t *testing.T) {
	rec, err := NewDrivers(fakeEnv(t, launchScript, "FAKE_REJECT=1")).Session(LaunchSession)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Launch.Err == "" {
		t.Fatal("Launch.Err is empty, want the failed run")
	}
	detail, ok := checkLaunchFlags(Input{Recording: rec})
	if ok || !strings.Contains(detail, "--approve-for-me") {
		t.Errorf("checkLaunchFlags = %q, %v, want a fail naming --approve-for-me", detail, ok)
	}
}

func TestUnknownSessionIsSkipped(t *testing.T) {
	if _, err := NewDrivers(nil).Session("nope"); err != ErrNoSession {
		t.Errorf("err = %v, want ErrNoSession", err)
	}
}

// commitScript is a Codex that, once told a prompt, commits in its cwd the way
// the model's shell call would, then writes a finished rollout.
const commitScript = `case "$1" in --version) echo "codex-cli 0.166.0"; exit 0;; esac
printf '\033]7501;state=idle:app=codex\a'
read prompt
[ -z "$FAKE_NO_COMMIT" ] && git commit -q --allow-empty -m probe >/dev/null 2>&1
d="$CODEX_HOME/sessions/2026/01/01"
mkdir -p "$d"
printf '{"type":"event_msg","payload":{"type":"task_complete"}}\n' > "$d/rollout-x.jsonl"
exec sleep 30
`

// Large: a commit from a linked worktree could leave temp dirs behind, which needs real git worktrees.
func TestCommitSession_CommitsFromLinkedWorktreeAndCleansUp(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	d := NewDrivers(fakeEnv(t, commitScript))
	d.Timeout = 20 * time.Second
	rec, err := d.Session(CommitSession)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Probe.Err != "" {
		t.Errorf("Probe.Err = %q, want none", rec.Probe.Err)
	}
	if len(rec.Frames) == 0 || len(rec.Rollouts) != 1 || rec.Rollouts[0].Name != "rollout-x.jsonl" {
		t.Errorf("frames %d, rollouts %v, want the pty output and one rollout", len(rec.Frames), rec.Rollouts)
	}
	left, _ := os.ReadDir(tmp)
	if len(left) != 0 {
		t.Errorf("temp dir keeps %v, want the repo and worktree removed", left)
	}
}

func TestCommitSession_FailsWhenNoCommitLands(t *testing.T) {
	d := NewDrivers(fakeEnv(t, commitScript, "FAKE_NO_COMMIT=1"))
	d.Timeout = 20 * time.Second
	rec, err := d.Session(CommitSession)
	if err != nil {
		t.Fatal(err)
	}
	if detail, ok := checkProbeCommit(Input{Recording: rec}); ok {
		t.Errorf("checkProbeCommit = %q, want a fail", detail)
	}
}

// fakecodexEnv makes `codex` the test binary acting as fakecodex. The returned
// func drives one turn the way a model would: it waits for the turn to start,
// then sends the given controls.
func fakecodexEnv(t *testing.T) (env []string, id, dir string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir = agentfake.NewProgramDir(t)
	id = "doctor-" + strings.ReplaceAll(t.Name(), "/", "-")
	env = fakeEnv(t, "exec '"+exe+"' \"$@\"\n",
		agentfake.CodexEnv+"=1", codex.CodexIDEnv+"="+id, agentfake.ProgramDirEnv+"="+dir)
	return env, id, dir
}

func driveTurn(t *testing.T, id string, controls ...agentfake.Control) func(codexHome string) {
	return func(codexHome string) {
		deadline := time.Now().Add(15 * time.Second)
		for time.Now().Before(deadline) {
			rollouts, _ := readRollouts(codexHome)
			if len(rollouts) == 1 && strings.Contains(string(rollouts[0].Data), "task_started") {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		for _, c := range controls {
			if err := agentfake.SendProgramControl(id, c); err != nil {
				t.Error(err)
				return
			}
		}
	}
}

// Large: frames, hooks and the rollout could stop recording together, which needs the whole fake codex turn.
func TestTurnSession_RecordsFramesHooksAndRollout(t *testing.T) {
	env, id, _ := fakecodexEnv(t)
	d := NewDrivers(env)
	d.Timeout = 30 * time.Second
	d.afterPrompt = driveTurn(t, id,
		agentfake.Control{Action: agentfake.ActionToolCall, Tool: "Bash", Command: "echo gx-doctor"},
		agentfake.Control{Action: agentfake.ActionFinish})
	rec, err := d.Session(TurnSession)
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range []string{"SessionStart", "PreToolUse"} {
		if !slices.Contains(rec.Hooks, event) {
			t.Errorf("Hooks = %v, want %s", rec.Hooks, event)
		}
	}
	if detail, ok := checkOSC7501Title(Input{Recording: rec}); !ok {
		t.Errorf("osc7501-title = %q, want pass", detail)
	}
	if detail, ok := checkHooksFire(Input{Recording: rec}); !ok {
		t.Errorf("hooks-fire = %q, want pass", detail)
	}
	// fakecodex's function_call lines lack the call_id real Codex writes, so
	// the reader check is not run on them.
	if len(rec.Rollouts) != 1 {
		t.Errorf("Rollouts = %d, want the turn's one rollout", len(rec.Rollouts))
	}
	live, err := d.Session(LiveRolloutsSession)
	if err != nil {
		t.Fatal(err)
	}
	if len(live.Rollouts) == 0 {
		t.Error("live-rollouts is empty, want the turn's rollout")
	}
}

// Large: a turn that never completes must error instead of hanging, which needs the real wait to run out.
func TestTurnSession_ErrorsWhenTheTurnNeverCompletes(t *testing.T) {
	env, _, _ := fakecodexEnv(t)
	d := NewDrivers(env)
	d.Timeout = 3 * time.Second
	rec, err := d.Session(TurnSession)
	if err == nil || !strings.Contains(err.Error(), "task_complete") {
		t.Errorf("err = %v, want a missing task_complete", err)
	}
	if lastScreen(rec.Frames) == "" {
		t.Error("no screen came back with the timeout")
	}
}

func TestPTYSessions_ReturnTheirFramesWithTheError(t *testing.T) {
	t.Parallel()
	env := fakeEnv(t, "echo stuck here\n")
	for _, name := range []string{TurnSession, CommitSession, QuestionDialogSession, ImagePasteSession, LiveRolloutsSession} {
		d := NewDrivers(env)
		d.Timeout = 10 * time.Second
		rec, err := d.Session(name)
		if err == nil {
			t.Errorf("%s: no error, want codex exiting before idle", name)
		}
		if got := lastScreen(rec.Frames); got != "stuck here" {
			t.Errorf("%s: screen = %q, want the drawn one", name, got)
		}
	}
}

// Large: a pasted image path could break on a data dir with a space, which needs the real session.
func TestImagePasteSession_AttachesThePixelUnderADataDirWithASpace(t *testing.T) {
	env, id, _ := fakecodexEnv(t)
	d := NewDrivers(env)
	d.Timeout = 30 * time.Second
	d.DataDir = filepath.Join(t.TempDir(), "data dir")
	d.afterPrompt = driveTurn(t, id, agentfake.Control{Action: agentfake.ActionFinish})
	rec, err := d.Session(ImagePasteSession)
	if err != nil {
		t.Fatal(err)
	}
	if detail, ok := checkImagePasteAttach(Input{Recording: rec}); !ok {
		t.Fatalf("image-paste-attach = %q, want pass", detail)
	}
	data := string(rec.Rollouts[0].Data)
	_, rest, _ := strings.Cut(data, `path=\"`)
	path, _, _ := strings.Cut(rest, `\"`)
	if path == "" || strings.ContainsAny(path, " \t") {
		t.Errorf("pasted path %q, want plain no-space ASCII", path)
	}
}

func TestFeaturesSession_GivesCodexAHomeThatExists(t *testing.T) {
	// Real Codex refuses to start when CODEX_HOME names a missing directory.
	bin := t.TempDir()
	script := "#!/bin/sh\n[ -d \"$CODEX_HOME\" ] || exit 1\necho listed\n"
	if err := os.WriteFile(filepath.Join(bin, "codex"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	rec, err := NewDrivers([]string{"PATH=" + bin}).Session(FeaturesSession)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Features != "listed\n" {
		t.Errorf("Features = %q, want the listing", rec.Features)
	}
}

// runDialogSession runs one dialog session against the fake Codex, which gets
// control once its turn starts. It returns the recording and the launch args,
// and fails if the real CODEX_HOME was written to.
func runDialogSession(t *testing.T, name string, control agentfake.Control) (Recording, []string) {
	t.Helper()
	env, id, _ := fakecodexEnv(t)
	d := NewDrivers(env)
	d.Timeout = 30 * time.Second
	// Both signs come from the fake at once, so only the unreadable screen
	// waits this out.
	d.dialogGrace = 200 * time.Millisecond
	launched := make(chan []string, 1)
	drive := driveTurn(t, id, control)
	d.afterPrompt = func(codexHome string) {
		args, err := codex.ReadCodexArgs(codexHome, id)
		if err != nil {
			t.Error(err)
		}
		launched <- args
		drive(codexHome)
	}
	rec, err := d.Session(name)
	if err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(harness.LookupEnv(env, "CODEX_HOME")); len(left) != 0 {
		t.Errorf("the real CODEX_HOME holds %v, want it untouched", left)
	}
	return rec, <-launched
}

func TestQuestionDialogSession_StopsOnTheOverlay(t *testing.T) {
	rec, args := runDialogSession(t, QuestionDialogSession, agentfake.Control{
		Action: agentfake.ActionQuestion,
		Question: &agentfake.QuestionCall{CallID: "q1", Questions: []agentfake.QuestionSpec{{
			ID: "colour", Question: "Which colour?",
			Options: []agentfake.QuestionOption{{Label: "Red"}, {Label: "Blue"}},
		}}},
	})
	if !slices.Contains(args, harness.CodexQuestionToolFlag) {
		t.Errorf("args = %v, want the question tool flag", args)
	}
	// The loop prompt forbids the question tool, so real Codex would not ask.
	if slices.ContainsFunc(args, func(a string) bool { return strings.Contains(a, "gx tickets ask") }) {
		t.Errorf("args = %v, want no instruction against the question tool", args)
	}
	if detail, ok := checkQuestionDialog(Input{Recording: rec}); !ok {
		t.Errorf("question-dialog = %q, want pass", detail)
	}
}

func TestPermissionDialogSession_AsksAPerson(t *testing.T) {
	rec, args := runDialogSession(t, PermissionDialogSession, agentfake.Control{
		Action: agentfake.ActionPermissionScreen,
		Dialog: strings.Split(approvalScreen, "\n"),
	})
	for _, want := range []string{`approvals_reviewer="user"`, `approval_policy="on-request"`, `sandbox_mode="workspace-write"`} {
		if !slices.Contains(args, want) {
			t.Errorf("args = %v, want %s", args, want)
		}
	}
	if slices.Contains(args, "--approve-for-me") {
		t.Errorf("args = %v, want no --approve-for-me", args)
	}
	if detail, ok := checkPermissionDialog(Input{Recording: rec}); !ok {
		t.Errorf("permission-dialog = %q, want pass", detail)
	}
	if detail, ok := checkBlockedReport(Input{Recording: rec}); !ok {
		t.Errorf("blocked-report = %q, want pass", detail)
	}
}

func TestPermissionDialogSession_RecordsAScreenGxCannotRead(t *testing.T) {
	rec, _ := runDialogSession(t, PermissionDialogSession, agentfake.Control{
		Action: agentfake.ActionPermissionScreen, Dialog: []string{"Allow this command?", "sudo -n true"},
	})
	if detail, ok := checkPermissionDialog(Input{Recording: rec}); ok {
		t.Errorf("permission-dialog = %q, want a fail", detail)
	}
	if detail, ok := checkBlockedReport(Input{Recording: rec}); !ok {
		t.Errorf("blocked-report = %q, want pass", detail)
	}
}

// Large: a missing codex on PATH could error instead of leaving a note, which needs the real session.
func TestImageSlashSession_RecordsANoteAndNeverErrors(t *testing.T) {
	env, _, _ := fakecodexEnv(t)
	d := NewDrivers(env)
	d.Timeout = 30 * time.Second
	rec, err := d.Session(ImageSlashSession)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(rec.Note, "/status") {
		t.Errorf("Note = %q, want the slash outcome", rec.Note)
	}
	// A nil env would mean the caller's own PATH, and so a real codex.
	rec, err = NewDrivers([]string{"PATH=" + t.TempDir()}).Session(ImageSlashSession)
	if err != nil || !strings.HasPrefix(rec.Note, "could not run") {
		t.Errorf("no codex: rec.Note=%q err=%v, want a note and no error", rec.Note, err)
	}
}
