package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/transcript"
)

func TestIdleWithGrillingRound_WaitsForTheOpeningReply(t *testing.T) {
	t.Parallel()
	round := wire.QuestionCard{Source: wire.CardSourceRound}
	for _, tt := range []struct {
		name      string
		state     string
		questions []wire.QuestionCard
		want      bool
	}{
		{name: "idle before the opening prompt", state: wire.SessionIdle},
		{name: "working with questions visible", state: wire.SessionWorking, questions: []wire.QuestionCard{round}},
		{name: "idle after the opening reply", state: wire.SessionIdle, questions: []wire.QuestionCard{round}, want: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			si := wire.SessionInfo{Status: wire.SessionStatus{State: tt.state}}
			chat := wire.SessionChatResponse{Questions: tt.questions}
			if got := idleWithGrillingRound(si, chat); got != tt.want {
				t.Errorf("opening turn done = %t, want %t", got, tt.want)
			}
		})
	}
}

// mkControlFIFO makes the control FIFO of conv and holds its read end, as the
// fake does, returning a read of what was sent so far.
func mkControlFIFO(t *testing.T, home, conv string) func() string {
	t.Helper()
	path := agentfake.TUIControlPath(home, conv)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { syscall.Close(fd) })
	return func() string {
		buf := make([]byte, 512)
		n, _ := syscall.Read(fd, buf)
		return string(buf[:max(n, 0)])
	}
}

func TestSeedWaves_GroupsByParent(t *testing.T) {
	plain := []sessionSpec{{Key: "a"}, {Key: "b"}, {Key: "c"}}
	waves, err := settleWaves(plain)
	if err != nil || !reflect.DeepEqual(waves, [][]int{{0, 1, 2}}) {
		t.Fatalf("no parents: waves = %v, err = %v; want one wave [0 1 2]", waves, err)
	}
	chained := []sessionSpec{{Key: "a"}, {Key: "b", SettleAfter: "a"}, {Key: "c"}, {Key: "d", SettleAfter: "b"}}
	waves, err = settleWaves(chained)
	if err != nil || !reflect.DeepEqual(waves, [][]int{{0, 2}, {1}, {3}}) {
		t.Fatalf("chain: waves = %v, err = %v; want [[0 2] [1] [3]]", waves, err)
	}
}

func TestSeedWaves_MissingParentIsAnError(t *testing.T) {
	for name, list := range map[string][]sessionSpec{
		"unknown parent": {{Key: "a", SettleAfter: "zzz"}},
		"later parent":   {{Key: "a", SettleAfter: "b"}, {Key: "b"}},
	} {
		if _, err := settleWaves(list); err == nil || !strings.Contains(err.Error(), "settles after") {
			t.Errorf("%s: err = %v; want a settles after error", name, err)
		}
	}
}

func TestSeedSkip_DropsSessionsSettlingAfterASkippedOne(t *testing.T) {
	list := []sessionSpec{
		{Key: "claude"},
		{Key: "codex", Harness: "codex"},
		{Key: "dep", SettleAfter: "codex"},
		{Key: "depdep", SettleAfter: "dep"},
		{Key: "other", SettleAfter: "claude"},
	}
	keys := func(l []sessionSpec) []string {
		var out []string
		for _, s := range l {
			out = append(out, s.Key)
		}
		return out
	}
	if got, want := keys(skipUnavailable(list, false)), []string{"claude", "other"}; !reflect.DeepEqual(got, want) {
		t.Errorf("codex off: kept %v, want %v", got, want)
	}
	if got := skipUnavailable(list, true); len(got) != len(list) {
		t.Errorf("codex on: kept %v, want all", keys(got))
	}
	waves, err := settleWaves(skipUnavailable(list, false))
	if err != nil {
		t.Errorf("settleWaves after the skip: %v", err)
	}
	if want := [][]int{{0}, {1}}; !reflect.DeepEqual(waves, want) {
		t.Errorf("waves = %v, want %v", waves, want)
	}
}

func TestSeedWaves_ExitedShapeSettlesCodexAfterClaude(t *testing.T) {
	sc, ok := spec.BgProgressScenario("exited")
	if !ok {
		t.Fatal("no exited shape")
	}
	waves, err := settleWaves(sc.Sessions)
	if err != nil || !reflect.DeepEqual(waves, [][]int{{0}, {1}}) {
		t.Fatalf("waves = %v, err = %v; want [[0] [1]]", waves, err)
	}
}

func TestFixtureRecords_ConcurrentWrites(t *testing.T) {
	const writers = 32
	f := &fixture{}
	f.setSubagents(&output.SubagentsOutput{SessionID: "parent"})
	var wg sync.WaitGroup
	for i := range writers {
		wg.Go(func() {
			name := strconv.Itoa(i)
			f.setKeyedTranscript(name, "transcript-"+name)
			f.setTaskFile(name, "task-"+name)
		})
	}
	wg.Wait()

	for i := range writers {
		name := strconv.Itoa(i)
		if got := f.keyedTranscripts[name]; got != "transcript-"+name {
			t.Errorf("keyed transcript %s = %q", name, got)
		}
		if got := f.taskFiles[name]; got != "task-"+name {
			t.Errorf("task file %s = %q", name, got)
		}
	}
	want := output.SubagentsOutput{SessionID: "parent"}
	if !reflect.DeepEqual(*f.subagents, want) {
		t.Errorf("subagents = %+v, want %+v", *f.subagents, want)
	}
}

func TestControlSender_CodexFollowsTheIdThatHasAFake(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "data", "gx", "sessions", "sess-1")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	programs := agentfake.NewProgramDir(t)
	writeConv := func(conv string) {
		t.Helper()
		if err := sessions.WriteMeta(dir, sessions.Meta{ID: "sess-1", ConversationID: conv}); err != nil {
			t.Fatal(err)
		}
	}
	writeConv("conv-placeholder")
	send := sessionSeeder{&fixture{root: root}}.controlSender("sess-1", "codex")

	done := make(chan error, 1)
	go func() { done <- send(agentfake.Control{Action: agentfake.ActionExit, Code: 1}) }()
	// Lets the send read the placeholder before the fake reports its own id.
	select {
	case err := <-done:
		t.Fatalf("sent before any fake was running: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	ctl, closeCtl, err := agentfake.OpenProgramChannel(programs, "conv-fake")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeCtl)
	writeConv("conv-fake")
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the control never reached the fake's own id")
	}

	buf := make([]byte, 512)
	n, err := ctl.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(buf[:n]); !strings.Contains(got, agentfake.ActionExit) {
		t.Fatalf("fake's control file: want the exit control, got %q", got)
	}
}

func TestChatFilePath_WaitsForTheClaudeTranscriptToExist(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "data", "gx", "sessions", "sess-1")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cwd := filepath.Join(root, "repo")
	if err := sessions.WriteMeta(dir, sessions.Meta{ID: "sess-1", Dir: cwd, ConversationID: "conv-1"}); err != nil {
		t.Fatal(err)
	}
	want := transcript.PathIn(filepath.Join(root, "home"), cwd, "conv-1")

	done := make(chan error, 1)
	var got string
	go func() {
		var err error
		got, err = sessionSeeder{&fixture{root: root}}.chatFilePath("sess-1", "")
		done <- err
	}()
	// The meta names the conversation before the fake writes its first record.
	select {
	case err := <-done:
		t.Fatalf("returned before the transcript existed: path %q, err %v", got, err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := os.MkdirAll(filepath.Dir(want), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(want, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil || got != want {
		t.Fatalf("path = %q, err = %v; want %q", got, err, want)
	}
}

func TestControlSender_TargetsTheSessionsOwnControlFile(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	dir := filepath.Join(root, "data", "gx", "sessions", "sess-1")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := sessions.WriteMeta(dir, sessions.Meta{ID: "sess-1", ConversationID: "conv-own"}); err != nil {
		t.Fatal(err)
	}
	send := sessionSeeder{&fixture{root: root}}.controlSender("sess-1", "")

	// A late fake of another session appears first, the session's own file later.
	stray := mkControlFIFO(t, home, "conv-late")
	done := make(chan error, 1)
	go func() { done <- send(agentfake.Control{Action: agentfake.ActionExit, Code: 1}) }()
	select {
	case err := <-done:
		t.Fatalf("sent before the session's own control file existed: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	own := mkControlFIFO(t, home, "conv-own")
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	if got := own(); !strings.Contains(got, agentfake.ActionExit) {
		t.Fatalf("own control file: want the exit control, got %q", got)
	}
	if got := stray(); got != "" {
		t.Fatalf("stray control file: want nothing, got %q", got)
	}
}
