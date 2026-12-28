package chatprogress_test

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/chatlink"
	"github.com/elentok/gx/server/wire/progress"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
	"github.com/elentok/gx/testutil/gxfixture/spec/chatprogress"
	"github.com/elentok/gx/transcript"
)

func TestMain(m *testing.M) {
	os.Exit(fixturetest.Run(m, func() (func(), error) { return nil, nil }))
}

// start starts the shape and returns it with its sessions and, in list order,
// the chats that have a step list.
func start(t *testing.T, want int, flags ...string) (*fixturetest.Running, []wire.SessionInfo, []wire.SessionInfo) {
	t.Helper()
	r := fixturetest.StartWith(t, "chat-progress", nil, flags...)
	list := r.Sessions(t)
	with := slices.DeleteFunc(slices.Clone(list), func(s wire.SessionInfo) bool { return s.Progress == nil })
	if len(with) != want || slices.ContainsFunc(with, func(s wire.SessionInfo) bool {
		return s.Project != "demo" || s.Harness != "claude"
	}) {
		t.Fatalf("sessions with a step list: %+v, want %d demo Claude chats", with, want)
	}
	return r, list, with
}

func checkStopped(t *testing.T, got *progress.ProgressList) {
	t.Helper()
	checkSteps(t, got, false,
		step("Grilling", progress.ProgressStateDone), step("Worktree", progress.ProgressStateDone),
		step("Plan", progress.ProgressStateSkipped), step("Build", progress.ProgressStateDone),
		step("Check", progress.ProgressStateStopped, chatprogress.StopReason), step("Open PR", progress.ProgressStateTodo))
}

func checkFinished(t *testing.T, got *progress.ProgressList) {
	t.Helper()
	done := progress.ProgressStateDone
	checkSteps(t, got, true,
		step("Grilling", done), step("Worktree", done), step("Plan", progress.ProgressStateSkipped),
		step("Build", done), step("Check", done), step("Open PR", done))
}

func checkSteps(t *testing.T, got *progress.ProgressList, finished bool, want ...progress.ProgressItem) {
	t.Helper()
	if got.Finished != finished || !slices.Equal(got.Steps, want) {
		t.Errorf("list = %+v, want finished %v and steps %+v", *got, finished, want)
	}
}

func step(name string, state progress.ProgressState, detail ...string) progress.ProgressItem {
	item := progress.ProgressItem{Name: name, State: state}
	if len(detail) > 0 {
		item.Detail = detail[0]
	}
	return item
}

func TestScenario_Building(t *testing.T) {
	t.Parallel()
	r, list, chats := start(t, 3)
	chat := chats[0]

	checkSteps(t, chat.Progress, false,
		step("Grilling", progress.ProgressStateDone), step("Worktree", progress.ProgressStateDone),
		step("Plan", progress.ProgressStateDone), step("Build", progress.ProgressStateCurrent, chatprogress.Line),
		step("Check", progress.ProgressStateTodo), step("Open PR", progress.ProgressStateTodo))

	// The mock clicks pick these two by their place.
	checkStopped(t, chats[1].Progress)
	checkFinished(t, chats[2].Progress)
	// The place is the start time, and the chats settle in parallel: their hour of
	// backdating must count from creation, or the settle order picks the place.
	for _, s := range list {
		backdated := s.RunStartedAt.Before(chat.RunStartedAt.Add(30 * time.Minute))
		if !backdated && !s.RunStartedAt.After(chat.RunStartedAt.Add(time.Hour)) {
			t.Errorf("chat 0 is backdated from after session %s was created: %v, %v", s.ID, chat.RunStartedAt, s.RunStartedAt)
		}
	}

	read, err := apiclient.New(server.SocketPath(r.StateDir)).Sessions.Chat(context.Background(), chat.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := []chatlink.Link{
		{Label: chatprogress.PRLabel, URL: chatprogress.PRURL, Starred: true},
		{Label: chatprogress.IssueLabel, URL: chatprogress.IssueURL, Starred: true},
		{URL: chatprogress.ActionsURL},
		{Label: chatprogress.ChakraLabel, URL: chatprogress.ChakraURL},
	}
	// The exact list also shows that the command-output address is left out.
	if !slices.Equal(read.Links, want) {
		t.Errorf("links = %+v, want %+v", read.Links, want)
	}
	if !read.Truncated {
		t.Error("the chat read is not truncated")
	}
	if !slices.ContainsFunc(read.Messages, func(m wire.SessionChatMessage) bool { return m.Kind == transcript.ChatKindOutput }) {
		t.Errorf("no command output in the chat read, so %s is not seeded", chatprogress.OutputURL)
	}

	count := func(ok func(wire.SessionInfo) bool) int {
		return len(slices.DeleteFunc(slices.Clone(list), func(s wire.SessionInfo) bool { return !ok(s) }))
	}
	if count(func(s wire.SessionInfo) bool { return s.Harness == "codex" && s.Flow == "" && !s.Queue }) == 0 {
		t.Error("no plain Codex chat")
	}
	if count(func(s wire.SessionInfo) bool { return s.Design }) == 0 {
		t.Error("no Design session")
	}
	// The queue loop starts the Queue agent, so it can show up a moment after start.
	if !testutil.Poll(30*time.Second, 200*time.Millisecond, func() bool {
		return slices.ContainsFunc(r.Sessions(t), func(s wire.SessionInfo) bool { return s.Queue })
	}) {
		t.Error("no Queue agent")
	}
}

func TestScenario_Stopped(t *testing.T) {
	t.Parallel()
	_, _, chats := start(t, 1, "--shape", "stopped")

	checkStopped(t, chats[0].Progress)
}

func TestScenario_Finished(t *testing.T) {
	t.Parallel()
	_, _, chats := start(t, 1, "--shape", "finished")

	checkFinished(t, chats[0].Progress)
}
