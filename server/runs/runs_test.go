package runs

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestRunRegistry_WaitGoneTrueOnceRemovedFalseAtTimeout(t *testing.T) {
	t.Parallel()
	r, _ := waitingRegistry(t, time.Minute)
	const addr = "proj:epic-a/01"
	if r.WaitGone(addr, 50*time.Millisecond, 5*time.Millisecond) {
		t.Error("waitGone = true with the run still tracked, want false at timeout")
	}
	removal := time.AfterFunc(30*time.Millisecond, func() { r.Delete(addr) })
	defer removal.Stop()
	if !r.WaitGone(addr, 5*time.Second, 5*time.Millisecond) {
		t.Error("waitGone = false after the run left, want true")
	}
	if !r.WaitGone("proj:epic-a/99", time.Millisecond, time.Millisecond) {
		t.Error("waitGone = false for an address never tracked, want true")
	}
}

func TestRunRegistry_LaunchStep(t *testing.T) {
	t.Parallel()
	const addr = "proj:epic-a/01"
	r, _, err := Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.SetLaunchStep(addr, StepInstallingDeps) {
		t.Error("SetLaunchStep on a missing run reported a change")
	}
	if _, ok := r.Tracked(addr); ok {
		t.Fatal("SetLaunchStep created a run")
	}

	r.Put(TrackedRun{Run: Run{Address: addr}})
	if !r.SetLaunchStep(addr, StepInstallingDeps) || r.SetLaunchStep(addr, StepInstallingDeps) {
		t.Error("SetLaunchStep must report a change once, not for the same step again")
	}
	r.Replace(TrackedRun{Run: Run{Address: addr}, State: Launching})
	if got, _ := r.Tracked(addr); got.LaunchStep != StepInstallingDeps {
		t.Errorf("step after Replace = %q, want it kept", got.LaunchStep)
	}
	r.Put(TrackedRun{Run: Run{Address: addr}})
	if got, _ := r.Tracked(addr); got.LaunchStep != "" {
		t.Errorf("step after Put = %q, want Put to store the entry as given", got.LaunchStep)
	}
	r.SetLaunchStep(addr, StepInstallingDeps)
	data, err := os.ReadFile(r.path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "launch_step") || strings.Contains(string(data), string(StepInstallingDeps)) {
		t.Errorf("runs.json saved the step: %s", data)
	}
	r.SetLaunchStep(addr, "")
	if got, _ := r.Tracked(addr); got.LaunchStep != "" {
		t.Errorf("step after clear = %q", got.LaunchStep)
	}
}

func TestLaunchStepOf_FiveStepsWithSetupThirdOfFive(t *testing.T) {
	t.Parallel()
	r, _, err := Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	const addr = "proj:epic/01"
	r.Put(TrackedRun{Run: Run{Address: addr}, LaunchStep: StepRunningSetup})
	label, pos, total := r.LaunchStepOf(addr)
	if label != "running setup" || pos != 3 || total != 5 {
		t.Errorf("setup step = %q %d of %d, want running setup 3 of 5", label, pos, total)
	}
	if got := StepSendingPrompt.Position(); got != 5 {
		t.Errorf("sending prompt position = %d, want 5", got)
	}
}

func TestRunPauseEvent_RecordsLaunchModelEffortAndTime(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	ev := Run{Agent: "claude", Model: "opus", Effort: "high", LaunchedAt: at}.PauseEvent()
	if ev.Model != "opus" || ev.Effort != "high" || !ev.LaunchedAt.Equal(at) {
		t.Fatalf("pauseEvent model/effort/launched = %q/%q/%v, want opus/high/%v", ev.Model, ev.Effort, ev.LaunchedAt, at)
	}
}

func TestRegistry_MarkAgentStartSurvivesARestart(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	r, _, err := Open(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Put(TrackedRun{Run: Run{Address: "proj:epic-a/01"}, State: Launching})
	at := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	r.MarkAgentStart("proj:epic-a/01", at)

	_, saved, err := Open(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved) != 1 || !saved[0].LaunchedAt.Equal(at) {
		t.Fatalf("saved runs = %+v, want one launched at %v", saved, at)
	}
}

func TestLaunchStep_ScreenCheckHasNoNumberAndCountsAsWorktreeTime(t *testing.T) {
	t.Parallel()
	r, _ := waitingRegistry(t, 0)
	const addr = "proj:epic-a/01"
	started := time.Now().Add(-time.Hour)
	r.Put(TrackedRun{Run: Run{Address: addr}, StartedAt: started, LaunchStep: StepCreatingWorktree})

	r.SetLaunchStep(addr, StepCheckingMocks)
	if label, pos, total := r.LaunchStepOf(addr); label != "checking mock screens" || pos != 0 || total != 0 {
		t.Errorf("during the check = %q %d/%d", label, pos, total)
	}
	r.SetLaunchStep(addr, StepCreatingWorktree)
	got, _ := r.EndLaunch(addr)
	if got.Worktree < time.Hour || got.Total() != got.Worktree {
		t.Errorf("timings = %+v, want all of it on the worktree", got)
	}
}
