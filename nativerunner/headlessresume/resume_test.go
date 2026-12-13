// Package headlessresume_test covers the headless runner's resume and its
// lookup of claude on the launch PATH. It sits outside nativerunner, whose
// tests are at their size limit.
package headlessresume_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/testutil"
)

// The test binary doubles as a fake claude when launched with these set.
const (
	fakeEnv   = "GX_FAKE_RESUME_CLAUDE"
	recordEnv = "GX_FAKE_RESUME_RECORD"
)

// goneSession is a resume id the fake finds no conversation for.
const goneSession = "gone-session"

func TestMain(m *testing.M) {
	if os.Getenv(fakeEnv) == "1" {
		fakeClaude()
		return
	}
	os.Exit(m.Run())
}

// fakeClaude records its args and starts a turn for each message. For
// goneSession it does what claude does for a conversation it cannot find: one
// error result, no turn, and it exits.
func fakeClaude() {
	if slices.Contains(os.Args, goneSession) {
		fmt.Println(`{"type":"result","subtype":"error_during_execution","is_error":true,"num_turns":0}`)
		os.Exit(1)
	}
	data, _ := json.Marshal(os.Args[1:])
	record := os.Getenv(recordEnv)
	_ = os.WriteFile(record+".env", []byte(strings.Join(os.Environ(), "\n")), 0o644)
	_ = os.WriteFile(record+".tmp", data, 0o644)
	_ = os.Rename(record+".tmp", record)
	for in := json.NewDecoder(os.Stdin); ; {
		var msg struct {
			UUID string `json:"uuid"`
		}
		if in.Decode(&msg) != nil {
			return
		}
		fmt.Printf("{\"type\":\"command_lifecycle\",\"command_uuid\":%q,\"state\":\"started\"}\n{\"type\":\"result\",\"subtype\":\"success\"}\n", msg.UUID)
	}
}

// resume starts a headless agent resuming id, and returns the file the fake
// records its args in.
func resume(t *testing.T, id string) (*nativerunner.Headless, agentrunner.Session, string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(t.TempDir(), "args.json")
	runner := &nativerunner.Headless{Root: t.TempDir(), Claude: exe, PollInterval: 5 * time.Millisecond, StopGrace: 2 * time.Second}
	s, err := runner.Start(agentrunner.StartOptions{
		Label: "epic-07", Epic: "epic", Cwd: t.TempDir(), Kind: "claude", ResumeSessionID: id,
		Env: []string{fakeEnv + "=1", recordEnv + "=" + record},
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = runner.Stop(s) })
	return runner, s, record
}

func TestHeadless_StartResumesTheNamedSession(t *testing.T) {
	runner, s, record := resume(t, "sess-old")

	var recorded []byte
	testutil.WaitFor(t, 5*time.Second, "the fake claude's launch record", func() bool {
		var err error
		recorded, err = os.ReadFile(record)
		return err == nil
	})
	var args []string
	if err := json.Unmarshal(recorded, &args); err != nil {
		t.Fatal(err)
	}
	if i := slices.Index(args, "--resume"); i < 0 || args[i+1] != "sess-old" {
		t.Errorf("args = %q, want --resume sess-old", args)
	}
	if slices.Contains(args, "--session-id") {
		t.Errorf("args = %q, want no --session-id", args)
	}

	data, err := os.ReadFile(filepath.Join(runner.Root, "epic-07", nativerunner.MetaFile))
	if err != nil {
		t.Fatal(err)
	}
	var meta nativerunner.Meta
	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatal(err)
	}
	if s.SessionID != "sess-old" || meta.SessionID != "sess-old" {
		t.Errorf("session id = %q, meta = %q; want sess-old", s.SessionID, meta.SessionID)
	}
}

func TestHeadless_StartHidesTheSessionNamesFromTheAgent(t *testing.T) {
	names := []string{"CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT", "CLAUDE_CODE_CHILD_SESSION", "CLAUDE_CODE_SESSION_ID", "CODEX_THREAD_ID"}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(t.TempDir(), "args.json")
	env := []string{fakeEnv + "=1", recordEnv + "=" + record, "KEEP_ME=1"}
	for _, n := range names {
		t.Setenv(n, "process")
		env = append(env, n+"=caller")
	}
	runner := &nativerunner.Headless{Root: t.TempDir(), Claude: exe, PollInterval: 5 * time.Millisecond, StopGrace: 2 * time.Second}
	s, err := runner.Start(agentrunner.StartOptions{Label: "epic-env", Epic: "epic", Cwd: t.TempDir(), Kind: "claude", Env: env})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = runner.Stop(s) })
	waitRecord(t, record)
	raw, err := os.ReadFile(record + ".env")
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Split(string(raw), "\n")
	for _, n := range names {
		if slices.ContainsFunc(got, func(kv string) bool { return strings.HasPrefix(kv, n+"=") }) {
			t.Errorf("the agent saw %s", n)
		}
	}
	if !slices.Contains(got, "KEEP_ME=1") || !slices.Contains(got, "DISABLE_AUTOUPDATER=1") {
		t.Errorf("the agent lost KEEP_ME or DISABLE_AUTOUPDATER: %q", got)
	}
}

func TestHeadless_ResumeThatExitsAtOnceFailsTheLaunchPrompt(t *testing.T) {
	runner, s, _ := resume(t, goneSession)

	err := runner.PromptLaunch(context.Background(), s, "/gx-implement x", nil)
	if !errors.Is(err, agentrunner.ErrNotDelivered) {
		t.Fatalf("PromptLaunch = %v, want ErrNotDelivered", err)
	}
}
