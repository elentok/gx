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
	forked := []sessionSpec{{Key: "a"}, {Key: "b", ForkOf: "a"}, {Key: "c"}, {Key: "d", ForkOf: "b"}}
	waves, err = settleWaves(forked)
	if err != nil || !reflect.DeepEqual(waves, [][]int{{0, 2}, {1}, {3}}) {
		t.Fatalf("forks: waves = %v, err = %v; want [[0 2] [1] [3]]", waves, err)
	}
}

func TestSeedWaves_MissingParentIsAnError(t *testing.T) {
	for name, list := range map[string][]sessionSpec{
		"unknown parent": {{Key: "a", ForkOf: "zzz"}},
		"later parent":   {{Key: "a", ForkOf: "b"}, {Key: "b"}},
	} {
		if _, err := settleWaves(list); err == nil || !strings.Contains(err.Error(), "forks") {
			t.Errorf("%s: err = %v; want a forks error", name, err)
		}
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
