package tuiclaude

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/transcript"

	. "github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/claudefake"
)

const (
	turnsTicket   = "gx:epic/01"
	loginPrompt   = "/gx-implement " + turnsTicket
	finishedEntry = "tickets set " + turnsTicket + " --iteration-status finished"
)

// startTUIFakeAt is startTUIFakeIn in a given worktree.
func startTUIFakeAt(t *testing.T, home, dir string, args []string, env ...string) *tuiFake {
	t.Helper()
	f := &tuiFake{t: t, home: home, screen: &SyncBuffer{}, done: make(chan struct{})}
	f.cmd = exec.Command(os.Args[0], args...)
	f.cmd.Dir = dir
	f.cmd.Env = append(os.Environ(), append(env, TUIEnv+"=1", "HOME="+f.home)...)
	f.cmd.Stdout = f.screen
	f.cmd.Stderr = f.screen
	stdin, err := f.cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	f.stdin = stdin
	if err := f.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		_ = f.cmd.Wait()
		close(f.done)
	}()
	t.Cleanup(func() {
		_ = f.cmd.Process.Kill()
		<-f.done
	})
	return f
}

type loginTurnsFixture struct {
	login     *claudefake.Fake
	home, dir string
	gxLog     string
	// commits is the repo's count before the launch.
	commits int
}

// startLoginTurns starts a login-turns ticket agent and waits until its launch
// turn is busy.
func startLoginTurns(t *testing.T) (*loginTurnsFixture, *tuiFake, string) {
	t.Helper()
	// Before WorkerEnv: New builds a program from the module it runs in.
	login := claudefake.New(t)
	cfg, gxLog := WorkerEnv(t)
	cfg.Behaviour = map[string]string{turnsTicket: BehaviourLoginTurns}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fx := &loginTurnsFixture{login: login, home: t.TempDir(), dir: dir, gxLog: gxLog, commits: CommitCount(t)}
	f := startTUIFakeAt(t, fx.home, dir, tuiLaunchArgs, fx.login.Env()...)
	f.writeWorkerConfig(cfg)
	path := f.transcriptPath()
	f.typeLine(loginPrompt)
	f.waitStatus(StatusBusy, "")
	return fx, f, path
}

func (fx *loginTurnsFixture) finished(t *testing.T) bool {
	t.Helper()
	raw, err := os.ReadFile(fx.gxLog)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return slices.Contains(strings.Split(string(raw), "\n"), finishedEntry)
}

func (fx *loginTurnsFixture) wantOneCommit(t *testing.T) {
	t.Helper()
	if got := CommitCount(t) - fx.commits; got != 1 {
		t.Errorf("new commits = %d, want 1", got)
	}
}

func (fx *loginTurnsFixture) waitFinished(t *testing.T, f *tuiFake) {
	t.Helper()
	f.waitFor("the finished report", func() bool { return fx.finished(t) })
	f.waitStatus(StatusIdle, "")
	fx.wantOneCommit(t)
}

func userLines(t *testing.T, path string) int {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(raw), `"type":"user"`)
}

// Large: the error line could outlive the fix or finish a ticket early, which needs the real fake TUI on a pty.
func TestLoginTurns_ErrorLineUntilTheTurnsStopFailingThenContinueFinishes(t *testing.T) {
	cases := []struct {
		name      string
		fail, fix func(*claudefake.State)
	}{
		{
			"logged out",
			func(s *claudefake.State) { s.API = claudefake.APILoggedOut },
			func(s *claudefake.State) { s.API = claudefake.APIOK },
		},
		{
			"agent fail",
			func(s *claudefake.State) { s.SetAgentFail(turnsTicket, true) },
			func(s *claudefake.State) { s.SetAgentFail(turnsTicket, false) },
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fx, f, path := startLoginTurns(t)
			fx.login.Update(c.fail)
			prompts := userLines(t, path)

			f.control(Control{Action: ActionTurn})
			if _, ok, err := transcript.LastAPIError(path); !ok || err != nil {
				t.Fatalf("LastAPIError = %v, %v; want an error line", ok, err)
			}
			if got := userLines(t, path); got != prompts {
				t.Errorf("user lines = %d, want %d: ActionTurn adds no prompt", got, prompts)
			}
			f.waitStatus(StatusIdle, "")

			errorLines := len(assistantLines(t, path))
			typed := time.Now()
			f.typeLine("continue")
			f.waitFor("a second error line", func() bool { return len(assistantLines(t, path)) > errorLines })
			// The server only counts a turn its pid file poll saw busy.
			if busy := time.Since(typed); busy < stallTurnLength {
				t.Errorf("the failing turn ended after %v, want at least %v", busy, stallTurnLength)
			}
			f.waitStatus(StatusIdle, "")
			if fx.finished(t) {
				t.Fatal("a failing turn reported the ticket finished")
			}

			fx.login.Update(c.fix)
			f.typeLine("continue")
			fx.waitFinished(t, f)
		})
	}
}

func TestLoginTurns_ActionTurnFinishesUnderAPIOK(t *testing.T) {
	fx, f, path := startLoginTurns(t)
	fx.wantOneCommit(t)
	if fx.finished(t) {
		t.Fatal("the launch turn reported finished before ActionTurn")
	}

	f.control(Control{Action: ActionTurn})
	fx.waitFinished(t, f)
	if _, ok, err := transcript.LastAPIError(path); ok || err != nil {
		t.Errorf("LastAPIError = %v, %v; want none", ok, err)
	}
}

// Large: a relaunch could commit a second time, which needs the real fake TUI on a pty.
func TestLoginTurns_ResumedSessionKeepsTheBehaviourAndDoesNotCommitAgain(t *testing.T) {
	fx, first, _ := startLoginTurns(t)
	first.control(Control{Action: ActionExit})
	first.waitExit()

	resumeArgs := append([]string{"--resume"}, tuiLaunchArgs[1:]...)
	f := startTUIFakeAt(t, fx.home, fx.dir, resumeArgs, fx.login.Env()...)
	f.waitStatus(StatusIdle, "")

	// A relaunch types the launch prompt again.
	f.typeLine(loginPrompt)
	f.waitStatus(StatusBusy, "")
	fx.wantOneCommit(t)
	f.control(Control{Action: ActionFinish})
	f.waitStatus(StatusIdle, "")
	if fx.finished(t) {
		t.Fatal("the relaunch turn reported finished on its own")
	}

	f.typeLine("continue")
	fx.waitFinished(t, f)
}
