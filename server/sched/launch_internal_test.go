package sched

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/agent/agentargs"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/settings"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/tickets"
)

func TestAgentEnv_SetsTheRunsAgent(t *testing.T) {
	t.Parallel()
	for _, agent := range []agent.AgentKind{agent.AgentClaude, agent.AgentCodex} {
		env := agentEnv([]string{"A=1"}, tickets.Ticket{}, tickets.Address{}, agent)
		if want := projects.AgentEnv + "=" + string(agent); !slices.Contains(env, want) {
			t.Errorf("agentEnv for %s = %v, want it to hold %q", agent, env, want)
		}
		if !slices.Contains(env, "A=1") {
			t.Errorf("agentEnv for %s = %v, lost the tab env", agent, env)
		}
	}
}

func TestLoopSpec_OnlyCodexGetsTheDocsFolder(t *testing.T) {
	t.Parallel()
	for kind, want := range map[agent.AgentKind]bool{agent.AgentCodex: true, agent.AgentClaude: false} {
		t.Run(string(kind), func(t *testing.T) {
			t.Parallel()
			store, home := t.TempDir(), t.TempDir()
			set := &settings.Holder{}
			set.Store(&settings.Settings{})
			l := NewLauncher(LauncherDeps{Projects: projects.NewRegistry(func() projects.Env {
				return projects.Env{TicketStore: store, Env: []string{"HOME=" + home, "XDG_DATA_HOME=" + home, "XDG_STATE_HOME=" + home}}
			}, nil, nil, set, nil, nil, nil)})
			if err := os.MkdirAll(filepath.Join(store, "proj"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(store, "proj", "project.json"), []byte("{}"), 0o644); err != nil {
				t.Fatal(err)
			}

			spec, _, err := l.loopSpec(deps.Deps{}, tickets.Address{Project: "proj", Epic: "e", ID: "01"},
				ralphloop.OneIteration{Agent: kind}, t.TempDir(), nil)
			if err != nil {
				t.Fatal(err)
			}

			docs := filepath.Join(home, "gx", "docs")
			if got := strings.Contains(strings.Join(spec.Args, "\n"), docs); got != want {
				t.Errorf("args %q name %s = %v, want %v", spec.Args, docs, got, want)
			}
		})
	}
}

// pnpm's home is read from the whole launch env: a row moves it, and an empty
// row does not fall back to the server's value.
func TestPnpmDirs_ReadsTheLaunchEnv(t *testing.T) {
	t.Parallel()
	cwd := testutil.TempRepo(t)
	if err := os.WriteFile(filepath.Join(cwd, "pnpm-lock.yaml"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", cwd, "add", "pnpm-lock.yaml").CombinedOutput(); err != nil {
		t.Fatalf("git add: %v\n%s", err, out)
	}
	server := []string{"PNPM_HOME=/server"}
	for _, tc := range []struct {
		name   string
		launch []string
		want   []string
	}{
		{"server value", nil, []string{"/server"}},
		{"row moves it", []string{"PNPM_HOME=/row"}, []string{"/row"}},
		{"empty row", []string{"PNPM_HOME="}, []string{filepath.Join("/home/me", ".local", "share", "pnpm")}},
	} {
		got := deps.PnpmDirs(cwd, server, tc.launch, "/home/me")
		if runtime.GOOS == "darwin" && tc.name == "empty row" {
			tc.want = []string{filepath.Join("/home/me", "Library", "pnpm")}
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: pnpmDirs = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestAgentEnv_ShortCacheLifetimeByTicket(t *testing.T) {
	t.Parallel()
	const partBody = "Round: 2\nRole: part\n"
	for _, tc := range []struct {
		name      string
		ticket    tickets.Ticket
		kind      agent.AgentKind
		wantShort bool
	}{
		{"Claude verify part", tickets.Ticket{Type: "verify", Body: partBody}, agent.AgentClaude, true},
		{"Claude lone verify", tickets.Ticket{Type: "verify", Body: "## Results\n"}, agent.AgentClaude, false},
		{"Claude collect", tickets.Ticket{Type: "verify", Body: "Round: 2\nRole: collect\n"}, agent.AgentClaude, false},
		{"Claude implement", tickets.Ticket{Type: "implement"}, agent.AgentClaude, true},
		{"Claude untyped", tickets.Ticket{}, agent.AgentClaude, true},
		{"Codex implement", tickets.Ticket{Type: "implement"}, agent.AgentCodex, false},
		{"Claude Judge", tickets.Ticket{Type: "judge", Body: partBody}, agent.AgentClaude, false},
		{"Codex verify part", tickets.Ticket{Type: "verify", Body: partBody}, agent.AgentCodex, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := agentEnv([]string{"A=1"}, tc.ticket, tickets.Address{}, tc.kind)
			want := []string{"A=1", projects.AgentEnv + "=" + string(tc.kind)}
			if tc.wantShort {
				want = append(want, "CLAUDE_CODE_PROMPT_CACHE_TTL=5m", "CLAUDE_CODE_SUBAGENT_PROMPT_CACHE_TTL=5m")
			}
			if !slices.Equal(got, want) {
				t.Errorf("agentEnv = %v, want %v", got, want)
			}
		})
	}
}

func TestSetLaunchStep_PublishesOneTicketChangedPerChange(t *testing.T) {
	t.Parallel()
	const addr = "proj:epic-a/01"
	reg, _, err := runs.Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	b := broker.New(0)
	evs, cancel, err := b.Subscribe(b.CurrentSeq())
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()
	l := NewLauncher(LauncherDeps{Registry: reg, Events: b})

	l.setLaunchStep(addr, runs.StepInstallingDeps) // no run yet
	reg.Put(runs.TrackedRun{Run: runs.Run{Address: addr}, LaunchStep: runs.StepCreatingWorktree})
	steps := []runs.LaunchStep{runs.StepInstallingDeps, runs.StepRunningSetup, runs.StepStartingAgent, runs.StepStartingAgent, runs.StepSendingPrompt}
	for _, s := range steps {
		l.setLaunchStep(addr, s)
	}
	reg.SetLaunchStep(addr, "")

	// Five setter calls, one of them a repeat: four changes, four events.
	for range 4 {
		if ev := <-evs; ev.Type != wire.EventTicketChanged || ev.Address != addr {
			t.Fatalf("event = %+v, want ticket-changed for %s", ev, addr)
		}
	}
	select {
	case ev := <-evs:
		t.Fatalf("extra event %+v for a missing run or a repeated step", ev)
	default:
	}
}

func TestDropReservation_PublishesOnlyWhenItRemovedTheRun(t *testing.T) {
	t.Parallel()
	const addr = "proj:epic-a/01"
	started := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	reg, _, err := runs.Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	b := broker.New(0)
	evs, cancel, err := b.Subscribe(b.CurrentSeq())
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()
	l := NewLauncher(LauncherDeps{Registry: reg, Events: b})
	reg.Put(runs.TrackedRun{Run: runs.Run{Address: addr}, LaunchStep: runs.StepInstallingDeps, StartedAt: started})

	dropReservation(l, addr, started.Add(time.Second)) // another run's entry
	if _, ok := reg.StartedAtOf(addr); !ok {
		t.Fatal("a drop with another StartedAt removed the run")
	}
	select {
	case ev := <-evs:
		t.Fatalf("event %+v for a drop that removed nothing", ev)
	default:
	}

	dropReservation(l, addr, started)
	if ev := <-evs; ev.Type != wire.EventTicketChanged || ev.Address != addr {
		t.Fatalf("event = %+v, want ticket-changed for %s", ev, addr)
	}
	if _, ok := reg.StartedAtOf(addr); ok {
		t.Fatal("run still in the registry after the drop")
	}

	dropReservation(l, addr, started) // the deferred give-back
	select {
	case ev := <-evs:
		t.Fatalf("second drop published %+v", ev)
	default:
	}
}

func TestWithContextNote_HooksOnlyClaudeImplementLaunches(t *testing.T) {
	t.Parallel()
	base := agentargs.AgentArgs(agentargs.LaunchOptions{Kind: agent.AgentClaude, Cwd: t.TempDir(), ScratchDir: "scratch", EpicName: "epic"})
	for _, tc := range []struct {
		ticketType string
		want       bool
	}{
		{"", true},
		{"implement", true},
		{"verify", false},
		{"code-review", false},
	} {
		args := withContextNote(slices.Clone(base), agent.AgentClaude, tc.ticketType)
		at := slices.Index(args, "--settings")
		if at < 0 || slices.Contains(args[at+1:], "--settings") {
			t.Fatalf("type %q: args = %v, want one --settings", tc.ticketType, args)
		}
		settings := args[at+1]
		if got := strings.Contains(settings, `"PostToolUse":[{"hooks":[{"command":"gx agent context-note","type":"command"}]}]`); got != tc.want {
			t.Errorf("type %q: context-note hook = %v, want %v in %s", tc.ticketType, got, tc.want, settings)
		}
		if !strings.Contains(settings, "gx agent guard-bash") || !strings.Contains(settings, `"disableClaudeAiConnectors":true`) {
			t.Errorf("type %q: settings lost the launch's own: %s", tc.ticketType, settings)
		}
	}
}

func TestWithContextNote_KeepsTheLeanSettingsForEveryQueuedKind(t *testing.T) {
	t.Parallel()
	base := agentargs.AgentArgs(agentargs.LaunchOptions{Kind: agent.AgentClaude, Cwd: t.TempDir(), ScratchDir: "scratch", EpicName: "epic"})
	for _, kind := range []string{"", "implement", "code-review", "merge", "evolve", "investigate", "verify", "conflict-resolution"} {
		args := withContextNote(slices.Clone(base), agent.AgentClaude, kind)
		at := slices.Index(args, "--settings")
		if at < 0 || at+1 == len(args) || slices.Contains(args[at+1:], "--settings") {
			t.Fatalf("type %q: args = %v, want one --settings with a value", kind, args)
		}
		settings := args[at+1]
		for _, want := range []string{
			`"skillListingMaxDescChars":1,`,
			`"skillListingBudgetFraction":0.0001,`,
			`"PreToolUse":[{"hooks":[{"command":"gx agent guard-bash","type":"command"}],"matcher":"Bash"}]`,
		} {
			if !strings.Contains(settings, want) {
				t.Errorf("type %q: --settings missing %s in %s", kind, want, settings)
			}
		}
		if kind == "implement" && !strings.Contains(settings, `"PostToolUse":[{"hooks":[{"command":"gx agent context-note","type":"command"}]}]`) {
			t.Errorf("type %q: --settings missing the context-note hook in %s", kind, settings)
		}
	}
}

func TestWithContextNote_HooksOnlyCodexImplementLaunches(t *testing.T) {
	t.Parallel()
	base := []string{"-c", "x=1"}
	const hook = `hooks.PostToolUse=[{hooks=[{type="command",command="gx agent context-note --harness codex"}]}]`
	for _, tc := range []struct {
		ticketType string
		want       []string
	}{
		{"", []string{"-c", "x=1", "-c", hook}},
		{"implement", []string{"-c", "x=1", "-c", hook}},
		{"verify", base},
		{"code-review", base},
	} {
		if got := withContextNote(slices.Clone(base), agent.AgentCodex, tc.ticketType); !slices.Equal(got, tc.want) {
			t.Errorf("type %q: args = %v, want %v", tc.ticketType, got, tc.want)
		}
	}
}

// A human Retry and the claim loop reserve through claimAndReserve, so one
// cannot count a slot as free while the other is between its cap check and its
// reservation.
func TestClaimAndReserve_SerialisesCallers(t *testing.T) {
	t.Parallel()
	s := &Scheduler{}
	inside, release, second := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		_, _ = s.claimAndReserve(func() (*pendingClaim, error) {
			close(inside)
			<-release
			return nil, nil
		})
	}()
	<-inside
	go func() {
		_, _ = s.claimAndReserve(func() (*pendingClaim, error) {
			close(second)
			return nil, nil
		})
	}()
	select {
	case <-second:
		t.Fatal("a second claim ran while the first held the claim lock")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	select {
	case <-second:
	case <-time.After(5 * time.Second):
		t.Fatal("the second claim never ran after the first finished")
	}
}

func TestLabelHolder_StaleWhenDeadAndUntrackedOnly(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		callErr error
		tracked string // address of the run that tracks the holder, if any
		want    bool
	}{
		{"dead holder", agentrunner.HolderDied("dial"), "", true},
		{"dead holder tracked by another run", agentrunner.HolderDied("dial"), "proj:epic-a/02", false},
		{"dead holder tracked by another project's run", agentrunner.HolderDied("dial"), "other:epic-a/01", true},
		{"other status error", errors.New("status flaked"), "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fake := runnerfake.NewRunner()
			sess, err := fake.Start(agentrunner.StartOptions{Label: "lbl"})
			if err != nil {
				t.Fatal(err)
			}
			fake.SetCallErr("lbl", tc.callErr)
			reg, _, err := runs.Open(t.TempDir(), nil)
			if err != nil {
				t.Fatal(err)
			}
			if tc.tracked != "" {
				reg.PutRun("root", runs.Run{Address: tc.tracked, Session: sess})
			}
			l := NewLauncher(LauncherDeps{Registry: reg})
			addr := tickets.Address{Project: "proj", Epic: "epic-a", ID: "01"}
			if got := l.labelHolder(fake, addr, "lbl", agentrunner.ErrLabelTaken).stale; got != tc.want {
				t.Errorf("stale = %v, want %v", got, tc.want)
			}
		})
	}
}
