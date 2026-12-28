package codex

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/codexdoctor"
	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/transcript"
)

const codexFixtureRollout = "../../../docs/specs/codex-support-fixtures/rollouts/plain-turn.jsonl"

// codexLaunchArgs is the shape the Codex harness launches with.
var codexLaunchArgs = []string{
	"-c", "check_for_update_on_startup=false",
	"--approve-for-me",
	"-c", "sandbox_workspace_write.network_access=true",
	"--dangerously-bypass-hook-trust",
	"--model", "gpt-6",
}

type codexProc struct {
	t     *testing.T
	id    string
	home  string
	cwd   string
	cmd   *exec.Cmd
	stdin io.WriteCloser
	out   *agentfake.SyncBuffer
	done  chan error
}

// startCodex runs the fake as a plain process, as the PTY runner would.
func startCodex(t *testing.T, home, id string, args ...string) *codexProc {
	t.Helper()
	return startCodexIn(t, t.TempDir(), home, id, args...)
}

// startCodexIn is startCodex in a given working directory.
func startCodexIn(t *testing.T, dir, home, id string, args ...string) *codexProc {
	t.Helper()
	cwd, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	p := &codexProc{t: t, id: id, home: home, cwd: cwd, out: &agentfake.SyncBuffer{}, done: make(chan error, 1)}
	p.cmd = exec.Command(os.Args[0], args...)
	p.cmd.Dir = cwd
	p.cmd.Env = append(os.Environ(), agentfake.CodexEnv+"=1", CodexIDEnv+"="+id, "CODEX_HOME="+home, agentfake.ProgramDirEnv+"="+agentfake.NewProgramDir(t))
	p.cmd.Stdout, p.cmd.Stderr = p.out, p.out
	if p.stdin, err = p.cmd.StdinPipe(); err != nil {
		t.Fatal(err)
	}
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { p.done <- p.cmd.Wait() }()
	t.Cleanup(func() { _ = p.cmd.Process.Kill() })
	return p
}

func (p *codexProc) waitOut(text string) {
	p.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !strings.Contains(p.out.String(), text); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			p.t.Fatalf("timed out waiting for %q in %q", text, p.out.String())
		}
	}
}

// turnAndExit types prompt, ends the turn and exits the fake cleanly.
func (p *codexProc) turnAndExit(prompt string) {
	p.t.Helper()
	p.waitOut("state=idle")
	if _, err := io.WriteString(p.stdin, prompt+"\r"); err != nil {
		p.t.Fatal(err)
	}
	p.waitOut("state=working")
	if err := agentfake.SendProgramControl(p.id, agentfake.Control{Action: agentfake.ActionFinish}); err != nil {
		p.t.Fatal(err)
	}
	p.waitOut("state=done")
	if err := agentfake.SendProgramControl(p.id, agentfake.Control{Action: agentfake.ActionExit}); err != nil {
		p.t.Fatal(err)
	}
	if err := <-p.done; err != nil {
		p.t.Fatalf("fakecodex: %v\n%s", err, p.out.String())
	}
}

func rolloutFiles(t *testing.T, home string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(home, "sessions", "*", "*", "*", "rollout-*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func rolloutPairs(t *testing.T, path string) map[[2]string]bool {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	pairs := map[[2]string]bool{}
	for _, line := range bytes.Split(bytes.TrimSpace(data), []byte("\n")) {
		var l struct {
			Type    string `json:"type"`
			Payload struct {
				Type string `json:"type"`
			} `json:"payload"`
		}
		if err := json.Unmarshal(line, &l); err != nil {
			t.Fatalf("bad rollout line %q: %v", line, err)
		}
		pairs[[2]string{l.Type, l.Payload.Type}] = true
	}
	return pairs
}

func TestCodex_WatcherFollowsATurnTitleAndExit(t *testing.T) {
	home := t.TempDir()
	conv := agentfake.NewConversationID(t)
	cmd := harness.Command{Name: os.Args[0], Args: codexLaunchArgs}
	p := agentfake.HoldProgram(t, cmd, conv, agentfake.CodexEnv+"=1", CodexIDEnv+"="+conv, "CODEX_HOME="+home)

	p.WaitStatus(harness.Status{State: harness.Idle})
	p.WaitFor("the conversation id", func() bool { return p.Watcher.ConversationID() == conv })
	p.SendKeys("fix it\r")
	p.WaitStatus(harness.Status{State: harness.Working})
	p.Control(agentfake.Control{Action: agentfake.ActionFinish})
	p.WaitStatus(harness.Status{State: harness.Idle})

	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	want := "fix it | " + filepath.Base(cwd)
	p.WaitFor("the display name", func() bool {
		raw, err := os.ReadFile(filepath.Join(p.Dir, holder.RawLogFile))
		name, ok := agentfake.Harness{}.DisplayName(raw)
		return err == nil && ok && name == want
	})

	p.Control(agentfake.Control{Action: agentfake.ActionExit, Code: 3})
	if err := p.WaitExit(); err != nil {
		t.Fatal(err)
	}
	code, err := os.ReadFile(filepath.Join(p.Dir, holder.ExitCodeFile))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(code)); got != "3" {
		t.Errorf("exit code = %q; want 3", got)
	}
}

func TestCodex_ReportsFollowTheRecordedStreamOrder(t *testing.T) {
	home := t.TempDir()
	p := startCodex(t, home, "order-1", codexLaunchArgs...)
	p.turnAndExit("Reply with pong")

	got := p.out.String()
	dir := filepath.Base(p.cwd)
	var last int
	for _, frame := range []string{
		"\x1b]0;" + dir + "\a",
		"state=idle:app=codex",
		"\x1b]0;" + codexSpinner + " " + dir + "\a",
		"state=working:app=codex",
		"\x1b]0;" + dir + "\a",
		"state=done:app=codex",
		"\x1b]0;Reply with pong | " + dir + "\a",
		"state=idle:app=codex",
		"\x1b]0;\a",
		"state=clear",
	} {
		i := strings.Index(got[last:], frame)
		if i < 0 {
			t.Fatalf("frame %q missing after offset %d in %q", frame, last, got)
		}
		last += i + len(frame)
	}
}

func TestCodex_InputRowIsCodexMarkerAndEmptyReadsAsEmpty(t *testing.T) {
	var buf bytes.Buffer
	box := agentfake.NewInputBox(&buf, "")
	box.Marker = codexMarker
	box.Draw()
	rows := strings.Split(strings.TrimPrefix(buf.String(), "\x1b[2J\x1b[H"), "\r\n")
	typing, err := harness.LookupTyping(harness.Codex)
	if err != nil {
		t.Fatal(err)
	}
	if got := typing.InputIsEmpty(rows); got != harness.InputEmpty {
		t.Errorf("empty input = %v; want InputEmpty", got)
	}
	for _, k := range []byte("hi") {
		buf.Reset()
		box.Key(k)
	}
	rows = strings.Split(strings.TrimPrefix(buf.String(), "\x1b[2J\x1b[H"), "\r\n")
	if got := typing.InputIsEmpty(rows); got != harness.InputNotEmpty {
		t.Errorf("typed input = %v; want InputNotEmpty", got)
	}
}

func TestCodex_RolloutIsReadByProductionReaders(t *testing.T) {
	home := t.TempDir()
	p := startCodex(t, home, "readers-1", codexLaunchArgs...)
	p.turnAndExit("hello")

	stats, ok, err := codexsession.ReadStatsIn(home, p.cwd, p.id)
	if err != nil || !ok {
		t.Fatalf("ReadStatsIn = %+v, %v, %v", stats, ok, err)
	}
	if stats.TotalTokens != codexTurnTokens {
		t.Errorf("TotalTokens = %d; want %d", stats.TotalTokens, codexTurnTokens)
	}
	tokens, ok, err := codexsession.LastContextTokensIn(home, p.cwd, p.id)
	if err != nil || !ok || tokens != codexTurnTokens {
		t.Errorf("LastContextTokensIn = %d, %v, %v; want %d", tokens, ok, err, codexTurnTokens)
	}
	if ok, err := codexsession.VerifyIdentityIn(home, p.cwd, p.id); err != nil || !ok {
		t.Errorf("VerifyIdentityIn = %v, %v; want true", ok, err)
	}
	if ok, err := codexsession.VerifyIdentityIn(home, t.TempDir(), p.id); err != nil || ok {
		t.Errorf("VerifyIdentityIn for another cwd = %v, %v; want false", ok, err)
	}
}

func TestCodex_SlashCommandWritesAUserMessageAndNoTurn(t *testing.T) {
	home := t.TempDir()
	p := startCodex(t, home, "slash-1", codexLaunchArgs...)
	p.waitOut("state=idle")
	if _, err := io.WriteString(p.stdin, "/status\r"); err != nil {
		t.Fatal(err)
	}
	var files []string
	testutil.WaitFor(t, 5*time.Second, "a /status line in the rollout", func() bool {
		files = rolloutFiles(t, home)
		return len(files) > 0 && bytes.Contains(mustRead(t, files[0]), []byte("/status"))
	})
	f, err := os.Open(files[0])
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	chat, err := codexsession.ReadChat(f, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(chat.Messages) != 1 || chat.Messages[0].Kind != transcript.ChatKindCommand || chat.Messages[0].Text != "/status" {
		t.Fatalf("messages = %+v, want one /status command", chat.Messages)
	}
	if strings.Contains(p.out.String(), "state=working") {
		t.Errorf("a / command started a turn: %q", p.out.String())
	}
}

func TestCodex_PastedImagePathsBecomeChipsAndWrapperTriples(t *testing.T) {
	dir := t.TempDir()
	blue, red := filepath.Join(dir, "blue.png"), filepath.Join(dir, "red.jpg")
	for _, f := range []string{blue, red} {
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	home := t.TempDir()
	p := startCodex(t, home, "paste-1", codexLaunchArgs...)
	p.waitOut("state=idle")
	send := func(s string) {
		t.Helper()
		if _, err := io.WriteString(p.stdin, s); err != nil {
			t.Fatal(err)
		}
	}
	send("\x1b[200~" + blue + "\x1b[201~")
	p.waitOut("[Image #1] ")
	send("\x1b[200~" + red + "\x1b[201~")
	p.waitOut("[Image #1] [Image #2] ")
	send("what color\r")
	p.waitOut("state=working")

	var files []string
	testutil.WaitFor(t, 5*time.Second, "the user message in the rollout", func() bool {
		files = rolloutFiles(t, home)
		return len(files) > 0 && bytes.Contains(mustRead(t, files[0]), []byte("what color"))
	})
	var content []struct{ Type, Text string }
	for _, line := range bytes.Split(bytes.TrimSpace(mustRead(t, files[0])), []byte("\n")) {
		var l struct {
			Payload struct {
				Role    string
				Content []struct{ Type, Text string }
			}
		}
		if err := json.Unmarshal(line, &l); err != nil {
			t.Fatal(err)
		}
		if l.Payload.Role == "user" {
			content = l.Payload.Content
		}
	}
	want := []struct{ Type, Text string }{
		{"input_text", `<image name=[Image #1] path="` + blue + `">`}, {"input_image", ""}, {"input_text", "</image>"},
		{"input_text", `<image name=[Image #2] path="` + red + `">`}, {"input_image", ""}, {"input_text", "</image>"},
		{"input_text", "[Image #1] [Image #2] what color"},
	}
	if !slices.Equal(content, want) {
		t.Errorf("content = %+v, want %+v", content, want)
	}
}

func TestCodex_PasteOfTwoPathsStaysText(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.png"), filepath.Join(dir, "b.png")
	for _, f := range []string{a, b} {
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := startCodex(t, t.TempDir(), "paste-2", codexLaunchArgs...)
	p.waitOut("state=idle")
	if _, err := io.WriteString(p.stdin, "\x1b[200~"+a+" "+b+"\x1b[201~"); err != nil {
		t.Fatal(err)
	}
	p.waitOut(b)
	if strings.Contains(p.out.String(), "[Image #") {
		t.Errorf("two pasted paths became a chip: %q", p.out.String())
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestCodex_RolloutPassesTheDoctorRolloutCheck(t *testing.T) {
	home := t.TempDir()
	p := startCodex(t, home, "doctor-1", codexLaunchArgs...)
	p.turnAndExit("hello")

	files := rolloutFiles(t, home)
	if len(files) != 1 {
		t.Fatalf("rollouts = %v; want one", files)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if problem := codexdoctor.CheckRollout(data); problem != "" {
		t.Errorf("CheckRollout on the fake's rollout: %s", problem)
	}
}

func TestCodex_RolloutShapeMatchesTheRecordedFixture(t *testing.T) {
	home := t.TempDir()
	p := startCodex(t, home, "shape-1", codexLaunchArgs...)
	p.turnAndExit("hello")

	files := rolloutFiles(t, home)
	if len(files) != 1 {
		t.Fatalf("rollouts = %v; want one", files)
	}
	recorded := rolloutPairs(t, codexFixtureRollout)
	written := rolloutPairs(t, files[0])
	for _, want := range [][2]string{
		{"session_meta", ""}, {"event_msg", "task_started"}, {"response_item", "message"},
		{"event_msg", "token_count"}, {"event_msg", "task_complete"},
	} {
		if !written[want] {
			t.Errorf("rollout has no %v line", want)
		}
	}
	for pair := range written {
		if !recorded[pair] {
			t.Errorf("rollout writes %v, which the recorded fixture lacks", pair)
		}
	}
}

// waitSubmitted polls the fake's log of submitted inputs until it equals want.
func (p *codexProc) waitSubmitted(want ...string) {
	p.t.Helper()
	var got []string
	testutil.WaitFor(p.t, 10*time.Second, "submitted log "+strings.Join(quoteAll(want), " "), func() bool {
		data, _ := os.ReadFile(agentfake.ProgramSubmittedPath(p.id))
		got = nil
		for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
			if line != "" {
				got = append(got, line)
			}
		}
		return slices.Equal(got, quoteAll(want))
	})
}

func quoteAll(entries []string) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = strconv.Quote(e)
	}
	return out
}

func (p *codexProc) write(s string) {
	p.t.Helper()
	if _, err := io.WriteString(p.stdin, s); err != nil {
		p.t.Fatal(err)
	}
}

func TestCodex_EscAndCtrlCLogAsSeparateEntries(t *testing.T) {
	p := startCodex(t, t.TempDir(), "keys-1", codexLaunchArgs...)
	p.waitOut("state=idle")

	p.write("\x1b")
	p.waitSubmitted(agentfake.ProgramEscEntry)

	p.write("\x03")
	p.waitSubmitted(agentfake.ProgramEscEntry, agentfake.ProgramInterruptEntry)

	// An Esc followed by a plain key logs the Esc, then types the key.
	p.write("\x1bx")
	p.waitSubmitted(agentfake.ProgramEscEntry, agentfake.ProgramInterruptEntry, agentfake.ProgramEscEntry)
}

func TestCodex_ArrowKeyLogsNothing(t *testing.T) {
	p := startCodex(t, t.TempDir(), "keys-2", codexLaunchArgs...)
	p.waitOut("state=idle")
	p.write("\x1b[A")
	p.write("\x03")
	p.waitSubmitted(agentfake.ProgramInterruptEntry)
}

func TestCodex_EscEndsARunningTurn(t *testing.T) {
	p := startCodex(t, t.TempDir(), "keys-3", codexLaunchArgs...)
	p.waitOut("state=idle")
	p.write("work\r")
	p.waitOut("state=working")
	p.write("\x1b")
	testutil.WaitFor(t, 10*time.Second, "idle again after Esc", func() bool {
		return strings.Count(p.out.String(), "state=idle") >= 2
	})
	p.waitSubmitted("work", agentfake.ProgramEscEntry)
}

func TestCodex_VersionIsFixed(t *testing.T) {
	cmd := exec.Command(os.Args[0], "--version")
	cmd.Env = append(os.Environ(), agentfake.CodexEnv+"=1")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(out)); got != "codex-cli 0.166.0" {
		t.Errorf("--version = %q; want codex-cli 0.166.0", got)
	}
}

func TestCodex_UnknownFlagIsRejected(t *testing.T) {
	if _, err := runFake(t.TempDir(), "--no-such-flag"); err == nil {
		t.Error("an unknown flag exited 0")
	}
}

// runFake runs the fake to its exit and returns its output.
func runFake(home string, args ...string) (string, error) {
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = append(os.Environ(), agentfake.CodexEnv+"=1", "CODEX_HOME="+home)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestCodex_ArgvIsRecorded(t *testing.T) {
	home := t.TempDir()
	p := startCodex(t, home, "argv-1", codexLaunchArgs...)
	p.waitOut("state=idle")
	got, err := ReadCodexArgs(home, p.id)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, " ") != strings.Join(codexLaunchArgs, " ") {
		t.Errorf("argv = %q; want %q", got, codexLaunchArgs)
	}
}

func TestCodex_ResumeKeepsTheIDAndAppendsToTheRollout(t *testing.T) {
	home := t.TempDir()
	first := startCodex(t, home, "resume-1", codexLaunchArgs...)
	first.turnAndExit("one")
	// The ready file outlives its program, and a sender takes the first dir that has one.
	_ = os.Remove(agentfake.ProgramReadyPath(agentfake.TestDir("resume-1"), "resume-1"))

	second := startCodex(t, home, "ignored", append([]string{"resume", "resume-1"}, codexLaunchArgs...)...)
	second.id = "resume-1"
	second.turnAndExit("two")

	files := rolloutFiles(t, home)
	if len(files) != 1 {
		t.Fatalf("rollouts = %v; want one shared file", files)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), `"type":"session_meta"`); n != 1 {
		t.Errorf("session_meta lines = %d; want 1", n)
	}
	if n := strings.Count(string(data), `"type":"task_complete"`); n != 2 {
		t.Errorf("task_complete lines = %d; want 2", n)
	}
	if !strings.Contains(string(data), `"text":"one"`) || !strings.Contains(string(data), `"text":"two"`) {
		t.Errorf("rollout lacks a prompt: %s", data)
	}
	args, err := ReadCodexArgs(home, "resume-1")
	if err != nil || args[0] != "resume" {
		t.Errorf("recorded argv = %q, %v; want the resume launch", args, err)
	}
}

func TestCodex_Unarchive(t *testing.T) {
	t.Parallel()
	for _, suffix := range []string{".jsonl", ".jsonl.zst"} {
		t.Run(suffix, func(t *testing.T) {
			t.Parallel()
			home := t.TempDir()
			name := "rollout-2026-03-04T05-06-07-arch-1" + suffix
			testutil.WriteFile(t, home, "archived_sessions/"+name, "body")

			if out, err := runFake(home, "unarchive", "arch-1"); err != nil {
				t.Fatalf("unarchive: %v\n%s", err, out)
			}
			if data, err := os.ReadFile(filepath.Join(home, "sessions", "2026", "03", "04", name)); err != nil || string(data) != "body" {
				t.Errorf("active rollout = %q, %v; want it moved there unchanged", data, err)
			}
			if _, err := os.Stat(filepath.Join(home, "archived_sessions", name)); !os.IsNotExist(err) {
				t.Errorf("archived rollout stat = %v, want it gone", err)
			}
			if out, err := runFake(home, "unarchive", "arch-1"); err == nil {
				t.Errorf("unarchive of an active rollout exited 0: %s", out)
			}
		})
	}
	if out, err := runFake(t.TempDir(), "unarchive", "nobody"); err == nil {
		t.Errorf("unarchive of an unknown id exited 0: %s", out)
	}
}

func TestCodex_UnarchiveFailsWhenTold(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	rollout := "archived_sessions/rollout-2026-03-04T05-06-07-arch-1.jsonl"
	testutil.WriteFile(t, home, rollout, "body")
	testutil.WriteFile(t, filepath.Dir(CodexUnarchiveErrorPath(home)), filepath.Base(CodexUnarchiveErrorPath(home)), "the disk is full")

	out, err := runFake(home, "unarchive", "arch-1")

	if err == nil || !strings.Contains(out, "the disk is full") {
		t.Errorf("unarchive = %q, %v; want a failure with the told text", out, err)
	}
	if _, err := os.Stat(filepath.Join(home, rollout)); err != nil {
		t.Errorf("rollout after a failed unarchive: %v", err)
	}
}

func TestParseCodexArgs_RejectsFlagsConflictingWithApproveForMe(t *testing.T) {
	if _, err := parseCodexArgs(codexLaunchArgs); err != nil {
		t.Fatalf("launch args rejected: %v", err)
	}
	for _, extra := range [][]string{{"--sandbox", "workspace-write"}, {"--ask-for-approval", "on-request"}} {
		_, err := parseCodexArgs(append(slices.Clone(extra), codexLaunchArgs...))
		if err == nil || !strings.Contains(err.Error(), "cannot be used with '--approve-for-me'") {
			t.Errorf("%v: err = %v, want the approve-for-me conflict", extra, err)
		}
	}
}
