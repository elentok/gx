package tuiclaude

import . "github.com/elentok/gx/testutil/agentfake"

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/backgroundtask"
	"github.com/elentok/gx/syshealth"
	"github.com/elentok/gx/transcript"
)

// The test binary doubles as the TUI fake, so tests drive it as the PTY
// runner would: a separate process with its own pid file.
func TestMain(m *testing.M) {
	if os.Getenv(TUIEnv) == "1" {
		TUIClaude()
	}
	// The probe tests run this binary as `codex app-server`; the interactive
	// Codex fake lives in the codex package and cannot be imported here.
	if os.Getenv(CodexEnv) == "1" {
		code, err := RunCodexProbe()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(code)
	}
	if os.Getenv(ProgramEnv) == "1" {
		Program()
	}
	RegisterHarness()
	os.Exit(m.Run())
}

var tuiLaunchArgs = []string{
	"--session-id", "sess-1",
	"--permission-mode", "auto",
	"--settings", `{"tui":"default"}`,
	"--disallowedTools", "AskUserQuestion",
}

type tuiFake struct {
	t      *testing.T
	home   string
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	screen *SyncBuffer
	done   chan struct{}
}

func startTUIFake(t *testing.T, args []string, env ...string) *tuiFake {
	t.Helper()
	return startTUIFakeIn(t, t.TempDir(), args, env...)
}

// startTUIFakeIn is startTUIFake under a given HOME, so a relaunch shares the
// first launch's files.
func startTUIFakeIn(t *testing.T, home string, args []string, env ...string) *tuiFake {
	t.Helper()
	return startTUIFakeAt(t, home, t.TempDir(), args, env...)
}

func (f *tuiFake) control(c Control) {
	f.t.Helper()
	if err := SendTUIControl(f.home, "sess-1", c); err != nil {
		f.t.Fatal(err)
	}
}

func (f *tuiFake) typeLine(s string) {
	f.t.Helper()
	if _, err := io.WriteString(f.stdin, s+"\r"); err != nil {
		f.t.Fatal(err)
	}
}

// pidFile reads the raw pid file, or nil while it is absent.
func (f *tuiFake) pidFile() map[string]any {
	data, err := os.ReadFile(PidFilePath(f.home, f.cmd.Process.Pid))
	if err != nil {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		f.t.Fatalf("pid file %q: %v", data, err)
	}
	return m
}

func (f *tuiFake) waitFor(what string, cond func() bool) {
	f.t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !cond(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			f.t.Fatalf("timed out waiting for %s; screen: %q; pid file: %v", what, f.screen.String(), f.pidFile())
		}
	}
}

func (f *tuiFake) waitStatus(status, waitingFor string) {
	f.t.Helper()
	f.waitFor("status "+status+" "+waitingFor, func() bool {
		m := f.pidFile()
		w, hasWaitingFor := m["waitingFor"]
		return m != nil && m["status"] == status && (waitingFor == "" && !hasWaitingFor || w == waitingFor)
	})
}

func (f *tuiFake) waitScreen(text string) {
	f.t.Helper()
	f.waitFor("screen text "+text, func() bool { return strings.Contains(f.screen.String(), text) })
}

func (f *tuiFake) waitExit() int {
	f.t.Helper()
	select {
	case <-f.done:
		return f.cmd.ProcessState.ExitCode()
	case <-time.After(5 * time.Second):
		f.t.Fatal("fake did not exit")
		return 0
	}
}

func TestTUIClaude_PidFileFollowsControls(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	f.waitStatus(StatusIdle, "")
	m := f.pidFile()
	for _, field := range []string{"pid", "sessionId", "cwd", "startedAt", "procStart", "version", "kind", "entrypoint", "updatedAt", "statusUpdatedAt"} {
		if _, ok := m[field]; !ok {
			t.Errorf("pid file lacks %q: %v", field, m)
		}
	}
	if m["sessionId"] != "sess-1" || m["pid"] != float64(f.cmd.Process.Pid) || m["kind"] != "interactive" {
		t.Errorf("pid file = %v", m)
	}

	f.typeLine("hello")
	f.waitStatus(StatusBusy, "")
	f.waitScreen("> hello")

	f.control(Control{Action: ActionBlock, WaitingFor: "plan approval"})
	f.waitStatus(StatusWaiting, "plan approval")
	f.waitScreen("Waiting for plan approval")

	f.typeLine("")
	f.waitStatus(StatusBusy, "")

	f.control(Control{Action: ActionBlock})
	f.waitStatus(StatusWaiting, "permission prompt")

	f.control(Control{Action: ActionFinish})
	f.waitStatus(StatusIdle, "")

	probe := claudeui.BackgroundTasks(f.home, time.Now)
	session := agentrunner.Session{Label: "a", SessionID: "sess-1"}
	f.control(Control{Action: ActionBackground, Running: true})
	f.waitFor("a running background task", func() bool { return probe(session, "") })
	f.control(Control{Action: ActionBackground})
	f.waitFor("the background task to end", func() bool { return !probe(session, "") })

	f.control(Control{Action: ActionExit})
	if code := f.waitExit(); code != 0 {
		t.Fatalf("exit code = %d, want 0; screen: %q", code, f.screen.String())
	}
	if _, err := os.Stat(PidFilePath(f.home, f.cmd.Process.Pid)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("pid file after clean exit: %v", err)
	}
}

func (f *tuiFake) transcriptPath() string {
	f.t.Helper()
	f.waitStatus(StatusIdle, "")
	return transcript.PathIn(f.home, f.pidFile()["cwd"].(string), "sess-1")
}

func (f *tuiFake) writeWorkerConfig(cfg WorkerConfig) {
	f.t.Helper()
	raw, err := json.Marshal(cfg)
	if err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.cmd.Dir, WorkerConfigFile), raw, 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func TestTUIClaude_ChatKnobMakesAPlainPromptAChatTurn(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	path := f.transcriptPath()
	f.writeWorkerConfig(WorkerConfig{Chat: true})

	f.typeLine("hello there")
	f.waitStatus(StatusBusy, "")
	f.waitStatus(StatusIdle, "")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], `"type":"user"`) || !strings.Contains(lines[0], "hello there") ||
		!strings.Contains(lines[1], `"type":"assistant"`) || !strings.Contains(lines[1], chatReply) {
		t.Fatalf("transcript = %q", raw)
	}
}

func (f *tuiFake) paste(s string) {
	f.t.Helper()
	if _, err := io.WriteString(f.stdin, "\x1b[200~"+s+"\x1b[201~"); err != nil {
		f.t.Fatal(err)
	}
}

func TestTUIClaude_PastedImagePathsBecomeChipsAndTranscriptLines(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	path := f.transcriptPath()
	f.writeWorkerConfig(WorkerConfig{Chat: true})
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.png"), filepath.Join(dir, "b.JPG")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	f.paste(a)
	f.waitScreen("[Image #1] ")
	f.paste(b)
	// The 20-column fallback wraps the second chip over two rows.
	f.waitScreen("#2] ")
	f.typeLine("look")
	f.waitStatus(StatusBusy, "")
	f.waitStatus(StatusIdle, "")

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 3 {
		t.Fatalf("transcript = %q", raw)
	}
	var user, meta struct {
		IsMeta  bool `json:"isMeta"`
		Message struct {
			Content []struct {
				Type   string `json:"type"`
				Text   string `json:"text"`
				Source struct {
					MediaType string `json:"media_type"`
				} `json:"source"`
			} `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &user); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(lines[1]), &meta); err != nil {
		t.Fatal(err)
	}
	u := user.Message.Content
	if user.IsMeta || len(u) != 3 || u[0].Text != "[Image #1] [Image #2] look" ||
		u[1].Type != "image" || u[1].Source.MediaType != "image/png" ||
		u[2].Type != "image" || u[2].Source.MediaType != "image/jpeg" {
		t.Errorf("user line = %s", lines[0])
	}
	m := meta.Message.Content
	if !meta.IsMeta || len(m) != 2 || m[0].Text != "[Image: source: "+a+"]" || m[1].Text != "[Image: source: "+b+"]" {
		t.Errorf("meta line = %s", lines[1])
	}
}

func TestTUIClaude_PastedNonImageTextStaysPlain(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	f.transcriptPath()
	f.paste("a whole sentence")
	f.paste(filepath.Join(t.TempDir(), "missing.png"))
	f.waitScreen("missing.png")
	if s := f.screen.String(); strings.Contains(s, "[Image #") || !strings.Contains(s, "a whole sentence") {
		t.Fatalf("screen = %q", s)
	}
}

func TestTUIClaude_LogsItsArgv(t *testing.T) {
	args := append([]string{"--model", "opus", "--effort", "max"}, tuiLaunchArgs...)
	f := startTUIFake(t, args)
	f.waitStatus(StatusIdle, "")

	got, err := ReadTUIArgs(f.home, "sess-1")
	if err != nil || !slices.Equal(got, args) {
		t.Fatalf("logged argv = %v, %v; want %v", got, err, args)
	}
}

func TestTUIClaude_RepliesReportTheModelItWasStartedWith(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"flag", append([]string{"--model", "opus"}, tuiLaunchArgs...), "opus"},
		{"default", tuiLaunchArgs, ReportedModel},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := startTUIFake(t, tc.args)
			path := f.transcriptPath()
			f.writeWorkerConfig(WorkerConfig{Chat: true})

			f.typeLine("hello there")
			f.waitStatus(StatusBusy, "")
			f.waitStatus(StatusIdle, "")
			usage, ok, err := transcript.LastAssistantUsage(path)
			if err != nil || !ok || usage.Model != tc.want {
				t.Fatalf("reported model = %q, %v, %v; want %q", usage.Model, ok, err, tc.want)
			}
		})
	}
}

func TestTUIClaude_ModelControlChangesTheNextReplysModel(t *testing.T) {
	f := startTUIFake(t, append([]string{"--model", "opus"}, tuiLaunchArgs...))
	path := f.transcriptPath()
	f.writeWorkerConfig(WorkerConfig{Chat: true})

	f.control(Control{Action: ActionModel, Model: "claude-other-1"})
	f.typeLine("hello there")
	f.waitStatus(StatusBusy, "")
	f.waitStatus(StatusIdle, "")
	usage, ok, err := transcript.LastAssistantUsage(path)
	if err != nil || !ok || usage.Model != "claude-other-1" {
		t.Fatalf("reported model = %q, %v, %v; want claude-other-1", usage.Model, ok, err)
	}
}

func TestTUIClaude_UsageControlAppendsAnAssistantLineWithThatContextCount(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	path := f.transcriptPath()

	f.control(Control{Action: ActionUsage, Tokens: 128000})
	f.control(Control{Action: ActionUsage, Tokens: 90000})
	// SendTUIControl returns once the fake has acked the control.
	usage, ok, err := transcript.LastAssistantUsage(path)
	if err != nil || !ok || usage.Occupancy() != 90000 {
		t.Fatalf("last usage = %+v, %v, %v; want occupancy 90000", usage, ok, err)
	}
	if usage.Model == "" {
		t.Error("usage line has no model")
	}
}

func TestTUIClaude_StaleModelExitsAtStart(t *testing.T) {
	f := startTUIFake(t, append([]string{"--model", StaleModel}, tuiLaunchArgs...))

	if code := f.waitExit(); code != 1 {
		t.Fatalf("exit code = %d, want 1; screen: %q", code, f.screen.String())
	}
	f.waitScreen("is not available")
}

func TestTUIClaude_ChatSlowMarkerStaysBusyUntilFinished(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	f.transcriptPath()
	f.writeWorkerConfig(WorkerConfig{Chat: true})

	f.typeLine("take your time " + ChatSlowMarker)
	f.waitStatus(StatusBusy, "")
	time.Sleep(DesignTurnTime + 300*time.Millisecond)
	if m := f.pidFile(); m["status"] != StatusBusy {
		t.Fatalf("status = %v, want busy", m["status"])
	}
	f.control(Control{Action: ActionFinish})
	f.waitStatus(StatusIdle, "")
}

func TestTUIClaude_PlainPromptWithoutTheKnobWritesNoTranscript(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	path := f.transcriptPath()

	f.typeLine("hello")
	f.waitStatus(StatusBusy, "")
	f.control(Control{Action: ActionFinish})
	f.waitStatus(StatusIdle, "")
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("transcript after a plain prompt: %v", err)
	}
}

func TestTUIClaude_APIErrorControlWritesTheErrorLine(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	path := f.transcriptPath()

	f.control(Control{Action: ActionAPIError, Error: "rate_limit", Message: "You've hit your limit · resets 3pm"})
	e, ok, err := transcript.LastAPIError(path)
	if err != nil || !ok {
		t.Fatalf("LastAPIError = %v, %v", ok, err)
	}
	if !e.RateLimited() || e.Message != "You've hit your limit · resets 3pm" || time.Since(e.Timestamp) > time.Minute {
		t.Errorf("rate-limit error = %+v", e)
	}

	f.control(Control{Action: ActionAPIError, Error: "authentication_error", Status: 401, Message: "Invalid API key"})
	e, ok, err = transcript.LastAPIError(path)
	if err != nil || !ok || e.RateLimited() || e.Error != "authentication_error" || e.Status != 401 {
		t.Errorf("auth error = %+v, %v, %v", e, ok, err)
	}
}

func TestTUIClaude_EmitsOSCAndChangesSessionID(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	f.waitStatus(StatusIdle, "")

	f.control(Control{Action: ActionReport, State: "working"})
	f.waitFor("the OSC report", func() bool { return strings.Contains(f.screen.String(), "\x1b]7501;state=working") })

	f.control(Control{Action: ActionConversation, ConversationID: "sess-2"})
	f.waitFor("the new sessionId", func() bool { return f.pidFile()["sessionId"] == "sess-2" })
}

func TestTUIClaude_StallLeavesPromptsUnstarted(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	f.waitStatus(StatusIdle, "")
	f.control(Control{Action: ActionStall})
	// The stall and the prompt travel on different channels, so give the
	// stall a moment to land first.
	time.Sleep(100 * time.Millisecond)
	f.typeLine("hello")
	time.Sleep(200 * time.Millisecond)
	if m := f.pidFile(); m["status"] != StatusIdle {
		t.Fatalf("status after a stalled prompt = %v, want idle", m["status"])
	}
}

func TestTUIClaude_FastTurnRunsForASlashPrompt(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	f.waitStatus(StatusIdle, "")
	f.control(Control{Action: ActionFast})
	f.typeLine("/gx-implement gx:epic/01")
	f.waitScreen("\x1b]7501;state=working")
	f.waitScreen("\x1b]7501;state=done")
	if m := f.pidFile(); m["status"] != StatusIdle {
		t.Fatalf("status after a fast slash turn = %v, want idle", m["status"])
	}
}

func TestTUIClaude_BusyTurnRunsForASlashPromptUntilFinished(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	f.waitStatus(StatusIdle, "")
	f.control(Control{Action: ActionBusy})
	f.typeLine("/gx-implement gx:epic/01")
	f.waitStatus(StatusBusy, "")
	f.control(Control{Action: ActionFinish})
	f.waitStatus(StatusIdle, "")
}

func TestTUIClaude_CompactWithAndWithoutArgumentsGoesBusy(t *testing.T) {
	for _, text := range []string{"/compact", "/compact foo"} {
		t.Run(text, func(t *testing.T) {
			f := startTUIFake(t, tuiLaunchArgs)
			f.waitStatus(StatusIdle, "")
			f.typeLine(text)
			f.waitStatus(StatusBusy, "")
			f.control(Control{Action: ActionFinish})
			f.waitStatus(StatusIdle, "")
		})
	}
}

func TestTUIClaude_SlashPromptWithNothingArmedStartsNoTurn(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	f.waitStatus(StatusIdle, "")
	f.typeLine("/gx-implement gx:epic/01")
	time.Sleep(200 * time.Millisecond)
	if m := f.pidFile(); m["status"] != StatusIdle {
		t.Fatalf("status after an unarmed slash prompt = %v, want idle", m["status"])
	}
}

func (f *tuiFake) transcriptLines() []string {
	f.t.Helper()
	raw, err := os.ReadFile(f.transcriptPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		f.t.Fatal(err)
	}
	if strings.TrimSpace(string(raw)) == "" {
		return nil
	}
	return strings.Split(strings.TrimSpace(string(raw)), "\n")
}

func TestTUIClaude_UnknownSkillKnobDrawsTheErrorAndWritesNoUserRecord(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs, TUIUnknownSkillEnv+"=1")
	f.waitStatus(StatusIdle, "")
	f.typeLine("/gx-implement gx:epic/01")
	f.waitScreen("Unknown command: /gx-implement")
	// The fake draws the notice before it appends the record.
	f.waitFor("a system record", func() bool {
		return slices.ContainsFunc(f.transcriptLines(), func(l string) bool { return strings.Contains(l, `"type":"system"`) })
	})
	lines := f.transcriptLines()
	if len(lines) != 1 || !strings.Contains(lines[0], `"type":"system"`) || !strings.Contains(lines[0], `"content":"Unknown command: /gx-implement"`) {
		t.Fatalf("transcript = %q, want one system record", lines)
	}
	if m := f.pidFile(); m["status"] != StatusIdle {
		t.Fatalf("status = %v, want idle", m["status"])
	}
}

func TestTUIClaude_UnknownSkillControlRejectsTheNextSkillPromptAtRuntime(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	f.waitStatus(StatusIdle, "")
	f.control(Control{Action: ActionUnknownSkill})
	f.typeLine("/my-skill")
	f.waitScreen("Unknown command: /my-skill")
	if m := f.pidFile(); m["status"] != StatusIdle {
		t.Fatalf("status = %v, want idle", m["status"])
	}
}

// Large: the registry delay knob could know the skill too early, which needs the real fake TUI on a pty.
func TestTUIClaude_RegistryDelayKnobKnowsTheSkillOnlyAfterTheDelay(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs, TUIRegistryDelayEnv+"=1s")
	f.waitStatus(StatusIdle, "")
	f.typeLine("/gx-implement gx:epic/01")
	f.waitScreen("Unknown command: /gx-implement")
	time.Sleep(1100 * time.Millisecond)
	f.typeLine("/gx-implement gx:epic/01")
	f.waitFor("a user record", func() bool {
		return slices.ContainsFunc(f.transcriptLines(), func(l string) bool { return strings.Contains(l, `"type":"user"`) })
	})
}

func TestTUIClaude_NoTurnKnobStaysIdleAndWritesNothing(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs, TUINoTurnEnv+"=1")
	f.waitStatus(StatusIdle, "")
	f.control(Control{Action: ActionFast})
	f.typeLine("/gx-implement gx:epic/01")
	time.Sleep(200 * time.Millisecond)
	if m := f.pidFile(); m["status"] != StatusIdle {
		t.Fatalf("status = %v, want idle", m["status"])
	}
	if lines := f.transcriptLines(); len(lines) != 0 {
		t.Fatalf("transcript = %q, want none", lines)
	}
}

func TestTUIClaude_StartWritesNoTranscriptUntilTheFirstUserRecord(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	f.waitStatus(StatusIdle, "")
	if _, err := os.Stat(f.transcriptPath()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("transcript file at start: %v; want none", err)
	}
}

func TestTUIClaude_LaunchRecordOptOutWritesNoUserRecord(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs, TUILaunchRecordEnv+"=0")
	f.waitStatus(StatusIdle, "")
	f.control(Control{Action: ActionFast})
	f.typeLine("/gx-implement gx:epic/01")
	f.waitStatus(StatusIdle, "")
	time.Sleep(200 * time.Millisecond)
	for _, l := range f.transcriptLines() {
		if strings.Contains(l, `"type":"user"`) {
			t.Fatalf("transcript has a user record: %q", l)
		}
	}
}

func TestTUIClaude_LaunchRecordIsOnByDefaultAndWritesTheCommandAsTheFirstUserRecord(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	f.waitStatus(StatusIdle, "")
	f.typeLine("/gx-implement gx:epic/01")
	f.waitFor("a user record", func() bool {
		return slices.ContainsFunc(f.transcriptLines(), func(l string) bool { return strings.Contains(l, `"type":"user"`) })
	})
	var rec struct {
		Type    string `json:"type"`
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal([]byte(f.transcriptLines()[0]), &rec); err != nil {
		t.Fatal(err)
	}
	if rec.Type != "user" || !strings.Contains(rec.Message.Content, "<command-name>/gx-implement</command-name>") {
		t.Fatalf("first record = %+v", rec)
	}
}

func TestTUIClaude_PasteOverKnobMakesALongSkillPromptAPaste(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs, TUIPasteOverEnv+"=40")
	f.waitStatus(StatusIdle, "")
	f.typeLine("/gx-implement gx:epic/01\n\n" + strings.Repeat("long note ", 10))
	f.waitFor("a user record", func() bool {
		return slices.ContainsFunc(f.transcriptLines(), func(l string) bool { return strings.Contains(l, `"type":"user"`) })
	})
	content, skip := firstUserRecord(t, f)
	if !strings.Contains(content, "<pasted_content>") || !skip || strings.Contains(content, "<command-name>") {
		t.Fatalf("first record = %q (queueSkipSlashCommands %v)", content, skip)
	}
}

func firstUserRecord(t *testing.T, f *tuiFake) (content string, skip bool) {
	t.Helper()
	var rec struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		Skip bool `json:"queueSkipSlashCommands"`
	}
	if err := json.Unmarshal([]byte(f.transcriptLines()[0]), &rec); err != nil {
		t.Fatal(err)
	}
	return rec.Message.Content, rec.Skip
}

func TestTUIClaude_PasteOverKnobLeavesAShortSkillPromptACommand(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs, TUIPasteOverEnv+"=40")
	f.waitStatus(StatusIdle, "")
	f.typeLine("/gx-implement gx:epic/01")
	f.waitFor("a user record", func() bool {
		return slices.ContainsFunc(f.transcriptLines(), func(l string) bool { return strings.Contains(l, `"type":"user"`) })
	})
	if content, _ := firstUserRecord(t, f); !strings.Contains(content, "<command-name>/gx-implement</command-name>") {
		t.Fatalf("first record = %q", content)
	}
}

func TestTUIClaude_ClearStillChangesTheSessionIDWhenArmed(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	f.waitStatus(StatusIdle, "")
	f.control(Control{Action: ActionBusy})
	f.typeLine("/clear")
	f.waitFor("the cleared sessionId", func() bool { return f.pidFile()["sessionId"] == "sess-1-cleared" })
	if m := f.pidFile(); m["status"] != StatusIdle {
		t.Fatalf("status after /clear = %v, want idle", m["status"])
	}
}

func TestTUIClaude_CommandOutputControlWritesCaveatAndStdout(t *testing.T) {
	cases := []struct {
		name, stdout, want string
	}{
		{"lines", "Total cost: $1.20\nTotal duration: 5m\nUsage: 3 models", "Total cost: $1.20\nTotal duration: 5m\nUsage: 3 models"},
		{"ansi", "\x1b[1mTotal cost:\x1b[0m $1.20", "Total cost: $1.20"},
		{"empty", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := startTUIFake(t, tuiLaunchArgs, TUILaunchRecordEnv+"=0")
			path := f.transcriptPath()
			f.control(Control{Action: ActionCommandOutput, Message: tc.stdout})
			f.typeLine("/cost")
			f.waitFor("the stdout line", func() bool {
				data, _ := os.ReadFile(path)
				return strings.Contains(string(data), "local-command-stdout")
			})
			data, _ := os.ReadFile(path)
			if !strings.Contains(string(data), "local-command-caveat") {
				t.Errorf("transcript lacks the caveat line: %s", data)
			}
			msgs, ok, err := transcript.ReadChat(path, "")
			if err != nil || !ok {
				t.Fatalf("ReadChat = %v, %v", ok, err)
			}
			if len(msgs) == 0 || msgs[0].Kind != transcript.ChatKindCommand || msgs[0].Text != "/cost" {
				t.Fatalf("first entry = %+v, want the /cost command", msgs)
			}
			if tc.want == "" {
				if len(msgs) != 1 {
					t.Errorf("empty output made entries: %+v", msgs)
				}
			} else if len(msgs) != 2 || msgs[1].Kind != transcript.ChatKindOutput || msgs[1].Text != tc.want {
				t.Errorf("output entry = %+v, want %q", msgs, tc.want)
			}
			if m := f.pidFile(); m["status"] != StatusIdle {
				t.Errorf("status after a built-in command = %v, want idle", m["status"])
			}
		})
	}
}

func TestTUIClaude_ExitCommandExitsCleanly(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	f.waitStatus(StatusIdle, "")
	f.typeLine("/exit")
	if code := f.waitExit(); code != 0 {
		t.Fatalf("exit code = %d, want 0; screen: %q", code, f.screen.String())
	}
	if _, err := os.Stat(PidFilePath(f.home, f.cmd.Process.Pid)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("pid file after /exit: %v", err)
	}
}

func TestTUIClaude_IgnoreAllowKeepsTheDialogOpen(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	f.waitStatus(StatusIdle, "")
	f.control(Control{Action: ActionIgnoreAllow})
	f.control(Control{Action: ActionBlock, Dialog: BashPermissionDialog("ls")})
	f.waitStatus(StatusWaiting, "permission prompt")
	f.typeLine("")
	time.Sleep(200 * time.Millisecond)
	if m := f.pidFile(); m["status"] != StatusWaiting {
		t.Fatalf("status after an ignored Allow = %v, want waiting", m["status"])
	}
	if !strings.Contains(f.screen.String(), "ls") {
		t.Errorf("dialog left the screen: %q", f.screen.String())
	}
}

func TestTUIClaude_AllowEndsTheBlockOnlyWithFinishOnAllow(t *testing.T) {
	for _, tc := range []struct {
		name          string
		finishOnAllow bool
		want          string
	}{
		{"finish on allow", true, StatusIdle},
		{"default", false, StatusBusy},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := startTUIFake(t, tuiLaunchArgs)
			f.waitStatus(StatusIdle, "")
			f.control(Control{Action: ActionBlock, FinishOnAllow: tc.finishOnAllow, Dialog: BashPermissionDialog("ls")})
			f.waitStatus(StatusWaiting, "permission prompt")
			f.typeLine("")
			f.waitStatus(tc.want, "")
			f.waitFor("the dialog off the screen", func() bool {
				screen := f.screen.String()
				return !strings.Contains(screen[strings.LastIndex(screen, "\x1b[2J"):], "Do you want to proceed?")
			})
		})
	}
}

func TestTUIClaude_CtrlCEndsTheTurnAndRestoresThePrompt(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	f.waitStatus(StatusIdle, "")
	f.typeLine("hello")
	f.waitStatus(StatusBusy, "")
	// A lone Esc leaves a running turn alone.
	if _, err := io.WriteString(f.stdin, "\x1b"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if m := f.pidFile(); m["status"] != StatusBusy {
		t.Fatalf("status after Esc = %v, want busy", m["status"])
	}
	if _, err := io.WriteString(f.stdin, "\x03"); err != nil {
		t.Fatal(err)
	}
	f.waitStatus(StatusIdle, "")
	f.waitScreen("❯ hello")
	if _, err := io.WriteString(f.stdin, "\x15"); err != nil {
		t.Fatal(err)
	}
	f.typeLine("again")
	f.waitScreen("❯ again")
}

func TestTUIClaude_CtrlCTwiceAfterABackgroundAgentQuits(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	f.waitStatus(StatusIdle, "")
	f.typeLine("hello")
	f.waitStatus(StatusBusy, "")
	f.control(Control{Action: ActionBackgroundAgent})
	if _, err := io.WriteString(f.stdin, "\x03"); err != nil {
		t.Fatal(err)
	}
	f.waitStatus(StatusIdle, "")
	f.waitScreen("ctrl+c again to exit")
	if _, err := io.WriteString(f.stdin, "\x03"); err != nil {
		t.Fatal(err)
	}
	if code := f.waitExit(); code != 0 {
		t.Fatalf("exit code = %d, want 0; screen: %q", code, f.screen.String())
	}
}

func TestTUIClaude_ExitControlExitsWithCode(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	f.waitStatus(StatusIdle, "")
	f.control(Control{Action: ActionExit, Code: 3})
	if code := f.waitExit(); code != 3 {
		t.Fatalf("exit code = %d, want 3; screen: %q", code, f.screen.String())
	}
	if f.pidFile() == nil {
		t.Fatal("a crash exit removed the pid file")
	}
}

func TestTUIClaude_FailingWorkerExitsNonZero(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	f.waitStatus(StatusIdle, "")
	cfg := `{"behaviour":{"p:e/01":"` + BehaviourFail + `"}}`
	if err := os.WriteFile(filepath.Join(f.cmd.Dir, WorkerConfigFile), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	f.typeLine("/gx-implement p:e/01")
	if code := f.waitExit(); code != 1 {
		t.Fatalf("exit code = %d, want 1; screen: %q", code, f.screen.String())
	}
}

func TestTUIClaude_RateLimitWorkerWritesTheErrorThenFinishesOnContinue(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	path := f.transcriptPath()
	hold := filepath.Join(t.TempDir(), "hold")
	f.writeWorkerConfig(WorkerConfig{Hold: hold, Behaviour: map[string]string{"p:e/01": BehaviourRateLimit}})

	f.typeLine("/gx-implement p:e/01")
	var e transcript.APIError
	f.waitFor("rate-limit error", func() bool {
		var ok bool
		var err error
		e, ok, err = transcript.LastAPIError(path)
		return err == nil && ok
	})
	if !e.RateLimited() || !strings.Contains(e.Message, "You've hit your limit · resets ") {
		t.Errorf("rate-limit error = %+v", e)
	}
	f.waitStatus(StatusIdle, "")
	if FileExists(hold + StartedSuffix) {
		t.Fatal("the worker started its work under the rate limit")
	}

	f.typeLine("continue")
	f.waitFor("worker started", func() bool { return FileExists(hold + StartedSuffix) })
	f.waitStatus(StatusIdle, "")
}

func TestTUIClaude_BackgroundTaskWorkerLeavesALiveTaskWithOutputAndChild(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	f.waitStatus(StatusIdle, "")
	hold := filepath.Join(t.TempDir(), "hold")
	f.writeWorkerConfig(WorkerConfig{Hold: hold, Behaviour: map[string]string{"p:e/01": BehaviourBackgroundTask}})
	t.Cleanup(func() { _ = os.RemoveAll(filepath.Join(backgroundtask.DefaultOutputBase(), "fixture", "sess-1")) })

	f.typeLine("/gx-implement p:e/01")
	f.waitStatus(StatusShell, "")

	rd := &backgroundtask.Reader{Home: f.home}
	var facts backgroundtask.Facts
	f.waitFor("a live task with a running child", func() bool {
		var ok bool
		facts, ok = rd.Facts("sess-1", backgroundtask.DefaultOutputBase(), backgroundtask.ProcessFinder{Procs: syshealth.DefaultProcess()})
		return ok && facts.Process.Alive
	})
	if facts.Label != BackgroundTaskLabel || facts.Process.PID == 0 || facts.Process.LastOutput.IsZero() {
		t.Errorf("facts = %+v", facts)
	}
	if want := []string{"soak line 2", "soak line 3", "soak line 4"}; !slices.Equal(facts.Process.LastLines, want) {
		t.Errorf("last lines = %v, want %v", facts.Process.LastLines, want)
	}
	defer func() { _ = syscall.Kill(facts.Process.PID, syscall.SIGKILL) }()

	if err := os.Remove(TaskReleasePath(hold)); err != nil {
		t.Fatal(err)
	}
	f.waitFor("the task's process to exit once released", func() bool {
		return syscall.Kill(facts.Process.PID, 0) != nil
	})
}

func TestTUIClaude_QuestionMenuWorkerBlocksOnANonApprovableDialogUntilEsc(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	f.waitStatus(StatusIdle, "")
	hold := filepath.Join(t.TempDir(), "hold")
	f.writeWorkerConfig(WorkerConfig{Hold: hold, Behaviour: map[string]string{"p:e/01": BehaviourQuestionMenu}})

	f.typeLine("/gx-implement p:e/01")
	f.waitStatus(StatusWaiting, "question menu")
	f.waitScreen("Option A")
	d := claudeui.ReadDialog(QuestionMenuDialog())
	if d.Approvable() || len(d.Options) != 2 {
		t.Fatalf("question menu parses as %+v", d)
	}

	if _, err := io.WriteString(f.stdin, "\x1b"); err != nil {
		t.Fatal(err)
	}
	f.waitStatus(StatusIdle, "")
	if FileExists(hold + StartedSuffix) {
		t.Fatal("the worker started its work before the retry prompt")
	}

	f.typeLine("/gx-implement p:e/01")
	f.waitFor("worker started", func() bool { return FileExists(hold + StartedSuffix) })
	f.waitStatus(StatusIdle, "")
}

func TestTUIClaude_TrustDialogBeforePidFile(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs, TUITrustEnv+"=1")
	f.waitFor("the trust dialog", func() bool {
		return claudeui.ClassifyStartup(claudeui.Normalize(f.screen.String())) == claudeui.StartupTrust
	})
	if f.pidFile() != nil {
		t.Fatal("pid file written before the trust dialog was answered")
	}
	f.waitScreen("❯ No, exit")
	if screen := f.screen.String(); !strings.Contains(screen, "Trust this folder?") {
		t.Fatalf("screen is not the 2.1.358 dialog: %q", screen)
	}
	f.typeLine("\x1b[B")
	f.waitStatus(StatusIdle, "")
}

func TestTUIClaude_TrustDialogEnterOnNoExits(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs, TUITrustEnv+"=1")
	f.waitScreen("❯ No, exit")
	f.typeLine("")
	if code := f.waitExit(); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
}

func TestTUIClaude_NoPidFile(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs, TUINoPidFileEnv+"=1")
	f.waitScreen("Welcome to Claude Code")
	f.control(Control{Action: ActionExit, Code: 1})
	f.waitExit()
	entries, _ := os.ReadDir(filepath.Dir(PidFilePath(f.home, 0)))
	if len(entries) != 0 {
		t.Fatalf("sessions dir = %v, want no pid file", entries)
	}
}

func TestParseTUIArgs_AcceptsRemoteControl(t *testing.T) {
	args := append([]string{"--remote-control", "fix-agent"}, tuiLaunchArgs...)
	if _, err := parseTUIArgs(args); err != nil {
		t.Fatalf("parseTUIArgs: %v", err)
	}
}

// The launcher appends one --add-dir per configured writable directory.
func TestParseTUIArgs_AcceptsAddDir(t *testing.T) {
	args := append([]string{"--add-dir", "/a", "--add-dir", "/b"}, tuiLaunchArgs...)
	if _, err := parseTUIArgs(args); err != nil {
		t.Fatalf("parseTUIArgs: %v", err)
	}
}

func TestClassify_InvestigatePromptIsASlashPrompt(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, WorkerConfigFile), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	tu := &tui{pid: PidFile{Cwd: dir}}
	kind, _, _ := tu.classify("/gx-investigate demo:paused-epic/07 is paused for repair: Run failed")
	if kind != promptSlash {
		t.Fatalf("kind = %v, want promptSlash", kind)
	}
	kind, _, _ = tu.classify("/gx-implement demo:paused-epic/07")
	if kind != promptWorker {
		t.Fatalf("control: kind = %v, want promptWorker", kind)
	}
}

func TestTUIClaude_RejectsUnknownFlag(t *testing.T) {
	f := startTUIFake(t, append([]string{"--bogus"}, tuiLaunchArgs...))
	if code := f.waitExit(); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
}
