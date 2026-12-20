package agentfake

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/tickets/ticketlog"
)

func readLog(t *testing.T, path string) string {
	t.Helper()
	data, _ := os.ReadFile(path)
	return string(data)
}

func TestWorkTicket_FinishCommitsAndReports(t *testing.T) {
	cfg, gxLog := WorkerEnv(t)
	before := CommitCount(t)
	if err := WorkTicket(cfg, "p:e/01"); err != nil {
		t.Fatal(err)
	}
	if got := CommitCount(t); got != before+1 {
		t.Errorf("commits = %d, want %d", got, before+1)
	}
	if got := readLog(t, gxLog); !strings.Contains(got, "tickets set p:e/01 --iteration-status finished") {
		t.Errorf("gx log = %q, want a finished report", got)
	}
}

// The finish guard (cmd/tickets/tickets_finish_guard.go) wants a passing `gx check` on
// the committed tree before a finished report.
func TestWorkTicket_FinishChecksTheCommittedTreeBeforeReporting(t *testing.T) {
	cfg, gxLog := WorkerEnv(t)
	if err := WorkTicket(cfg, "p:e/01"); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(readLog(t, gxLog)), "\n")
	if len(lines) != 2 || lines[0] != "check" || !strings.HasPrefix(lines[1], "tickets set p:e/01 --iteration-status finished") {
		t.Errorf("gx calls = %q, want check then the finished report", lines)
	}
}

// A one-off runs where the server set up a commitless run: a detached worktree,
// or a plain folder for a project with no VCS. It must not commit.
func TestWorkTicket_CommitlessFolderWritesResultAndReportsCommitless(t *testing.T) {
	for name, setup := range map[string]func(t *testing.T){
		"detached HEAD": func(t *testing.T) {
			if out, err := exec.Command("git", "checkout", "--detach").CombinedOutput(); err != nil {
				t.Fatalf("git checkout --detach: %v\n%s", err, out)
			}
		},
		"not a git repo": func(t *testing.T) { t.Chdir(t.TempDir()) },
	} {
		t.Run(name, func(t *testing.T) {
			cfg, gxLog := WorkerEnv(t)
			setup(t)
			if err := WorkTicket(cfg, "p:e/01"); err != nil {
				t.Fatal(err)
			}
			log := readLog(t, gxLog)
			if strings.Contains(log, "check") {
				t.Errorf("gx log = %q, want no check", log)
			}
			if !strings.Contains(log, "tickets section p:e/01 Result -\nThe fake agent finished without a commit.") {
				t.Errorf("gx log = %q, want a Result section", log)
			}
			if !strings.Contains(log, "tickets set p:e/01 --iteration-status finished --commitless true") {
				t.Errorf("gx log = %q, want a commitless finished report", log)
			}
			if FileExists(doneFileName("p:e/01")) {
				t.Error("the worker wrote a done file, want no commit work")
			}
		})
	}
}

func TestWorkTicket_FinishAcceptsACheckWithNothingToRun(t *testing.T) {
	cfg, gxLog := WorkerEnv(t)
	script := "#!/bin/sh\necho \"$@\" >> " + gxLog + "\n[ \"$1\" = check ] && exit 3\nexit 0\n"
	if err := os.WriteFile(cfg.Gx, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WorkTicket(cfg, "p:e/01"); err != nil {
		t.Fatal(err)
	}
	if got := readLog(t, gxLog); !strings.Contains(got, "--iteration-status finished") {
		t.Errorf("gx log = %q, want a finished report", got)
	}
}

func TestWorkTicket_NotesWritesVerifiedAndSummaryBeforeFinishing(t *testing.T) {
	cfg, gxLog := WorkerEnv(t)
	cfg.Behaviour = map[string]string{"p:e/01": BehaviourNotes}
	if err := WorkTicket(cfg, "p:e/01"); err != nil {
		t.Fatal(err)
	}
	// The fake gx logs each call's args and then its stdin.
	log := readLog(t, gxLog)
	last := -1
	for _, want := range []string{
		"tickets section p:e/01 Verified -\n- Story 1: the fake story — pass @ ",
		"tickets section p:e/01 Iteration summaries -\n### fake-session",
		"- Red-first: n/a: fake agent",
		"tickets set p:e/01 --iteration-status finished",
	} {
		at := strings.Index(log, want)
		if at <= last {
			t.Errorf("gx log lacks %q after the previous call:\n%s", want, log)
		}
		last = at
	}
}

func TestWorkTicket_NotesCopyTheUnitKeyFromTheStoriesSection(t *testing.T) {
	cfg, gxLog := WorkerEnv(t)
	cfg.Behaviour = map[string]string{"p:e/01": BehaviourNotes}
	script := "#!/bin/sh\necho \"$@\" >> " + gxLog + "\n" +
		"if [ \"$2\" = show ]; then printf -- '- Story 2\\n- Mock states: empty\\n'; exit 0; fi\ncat >> " + gxLog + "\n"
	if err := os.WriteFile(cfg.Gx, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WorkTicket(cfg, "p:e/01"); err != nil {
		t.Fatal(err)
	}
	if log := readLog(t, gxLog); !strings.Contains(log, "tickets section p:e/01 Verified -\n- Mock states: empty — pass @ ") {
		t.Errorf("Verified entry lacks the Mock unit key:\n%s", log)
	}
}

func TestWorkTicket_UncheckedFinishRecordsOnlyAfterTheBlockMessage(t *testing.T) {
	for behaviour, wantRecord := range map[string]bool{BehaviourUncheckedFinish: true, BehaviourUncheckedForever: false} {
		t.Run(behaviour, func(t *testing.T) {
			cfg, gxLog := WorkerEnv(t)
			cfg.Behaviour = map[string]string{"p:e/01": behaviour}
			if addr, ok := UncheckedAddress(cfg); !ok || addr != "p:e/01" {
				t.Fatalf("UncheckedAddress = %q, %v", addr, ok)
			}
			if err := WorkTicket(cfg, "p:e/01"); err != nil {
				t.Fatal(err)
			}
			first := readLog(t, gxLog)
			if strings.Contains(first, "Verified") || !strings.Contains(first, "--iteration-status finished") {
				t.Errorf("first turn gx calls = %q, want a finished report and no Verified entry", first)
			}
			before := CommitCount(t)
			if err := WorkTicket(cfg, "p:e/01"); err != nil {
				t.Fatal(err)
			}
			if got := CommitCount(t); got != before {
				t.Errorf("commits = %d after the block message, want %d", got, before)
			}
			second := strings.TrimPrefix(readLog(t, gxLog), first)
			if recorded := strings.Contains(second, "Verified"); recorded != wantRecord || !strings.Contains(second, "--iteration-status finished") {
				t.Errorf("second turn gx calls = %q, want recorded=%v and a finished report", second, wantRecord)
			}
		})
	}
}

func TestWorkTicket_FailCommitsAndReportsNothing(t *testing.T) {
	cfg, gxLog := WorkerEnv(t)
	cfg.Behaviour = map[string]string{"p:e/01": BehaviourFail}
	before := CommitCount(t)
	if err := WorkTicket(cfg, "p:e/01"); err != nil {
		t.Fatal(err)
	}
	if got := CommitCount(t); got != before {
		t.Errorf("commits = %d, want %d", got, before)
	}
	if got := readLog(t, gxLog); got != "" {
		t.Errorf("gx log = %q, want nothing", got)
	}
}

func TestWorkTicket_AskSendsAQuestionAndCommitsNothing(t *testing.T) {
	cfg, gxLog := WorkerEnv(t)
	cfg.Behaviour = map[string]string{"p:e/01": BehaviourAsk}
	before := CommitCount(t)
	if err := WorkTicket(cfg, "p:e/01"); err != nil {
		t.Fatal(err)
	}
	if got := CommitCount(t); got != before {
		t.Errorf("commits = %d, want %d", got, before)
	}
	got := readLog(t, gxLog)
	if !strings.Contains(got, "tickets ask p:e/01 --body -") || !strings.Contains(got, "## Question") || !strings.Contains(got, "## Handoff") {
		t.Errorf("gx log = %q, want a question with a handoff", got)
	}
}

func TestWorkTicket_AskOptionsSendsOptionsWithConsequences(t *testing.T) {
	cfg, gxLog := WorkerEnv(t)
	cfg.Behaviour = map[string]string{"p:e/01": BehaviourAskOptions}
	if err := WorkTicket(cfg, "p:e/01"); err != nil {
		t.Fatal(err)
	}
	body := strings.SplitN(readLog(t, gxLog), "\n", 2)[1]
	q, err := ticketlog.ParseQuestionStrict(body)
	if err != nil {
		t.Fatalf("ParseQuestionStrict: %v", err)
	}
	if q.Summary != "Which option should the fake worker take?" || len(q.Options) != 2 || q.Options[0].Consequence == "" || q.Options[1].Consequence == "" {
		t.Errorf("question = %+v, want the summary and two options with consequences", q)
	}
}

// A turn that is one gx ask must be held open by the TUI fake, or the launch's
// turn poll can miss it.
func TestIsAsk_EveryBehaviourThatAsksHoldsTheTurn(t *testing.T) {
	for _, b := range []string{BehaviourAsk, BehaviourAskOptions, BehaviourAskPermission, BehaviourWriteAsk} {
		cfg, gxLog := WorkerEnv(t)
		cfg.Behaviour = map[string]string{"p:e/01": b}
		if err := WorkTicket(cfg, "p:e/01"); err != nil {
			t.Fatalf("%s: %v", b, err)
		}
		if !strings.Contains(readLog(t, gxLog), "tickets ask p:e/01") {
			t.Fatalf("%s: no ask in the gx log", b)
		}
		if !IsAsk(b) {
			t.Errorf("isAsk(%q) = false, want true", b)
		}
	}
}

func TestWorkTicket_RefuseAskCommitsGetsRefusedThenAsks(t *testing.T) {
	cfg, gxLog := WorkerEnv(t)
	cfg.Behaviour = map[string]string{"p:e/01": BehaviourRefuseAsk}
	script := "#!/bin/sh\necho \"$@\" >> " + gxLog + "\n[ \"$2\" = set ] && { echo refused >&2; exit 1; }\ncat >> " + gxLog + "\n"
	if err := os.WriteFile(cfg.Gx, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	before := CommitCount(t)
	if err := WorkTicket(cfg, "p:e/01"); err != nil {
		t.Fatal(err)
	}
	if got := CommitCount(t); got != before+1 {
		t.Errorf("commits = %d, want %d", got, before+1)
	}
	lines := strings.Split(strings.TrimSpace(readLog(t, gxLog)), "\n")
	if len(lines) < 2 || !strings.HasPrefix(lines[0], "tickets set p:e/01 --iteration-status finished") || !strings.HasPrefix(lines[1], "tickets ask p:e/01 --body -") {
		t.Errorf("gx calls = %q, want the refused finish and then the question", lines)
	}
}

func TestWorkTicket_RefuseAskFailsWhenTheFinishIsAccepted(t *testing.T) {
	cfg, _ := WorkerEnv(t)
	cfg.Behaviour = map[string]string{"p:e/01": BehaviourRefuseAsk}
	if err := WorkTicket(cfg, "p:e/01"); err == nil {
		t.Fatal("want an error when the finish guard does not refuse")
	}
}

func TestWorkTicket_HoldDelaysOnlyTheFinishAndTimesOut(t *testing.T) {
	cfg, gxLog := WorkerEnv(t)
	cfg.Hold = filepath.Join(t.TempDir(), "hold")
	cfg.HoldTimeout = "600ms"
	if err := os.WriteFile(cfg.Hold, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	start := time.Now()
	go func() { done <- WorkTicket(cfg, "p:e/01") }()

	// The launch is not delayed: the worker is up and marks the prompt as received.
	deadline := time.Now().Add(5 * time.Second)
	for !FileExists(cfg.Hold + StartedSuffix) {
		if time.Now().After(deadline) {
			t.Fatal("worker never marked the prompt as received")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := readLog(t, gxLog); got != "" {
		t.Fatalf("gx log = %q while held, want nothing", got)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if time.Since(start) < 600*time.Millisecond {
		t.Errorf("finished after %v, want it held until the timeout", time.Since(start))
	}
	if got := readLog(t, gxLog); !strings.Contains(got, "--iteration-status finished") {
		t.Errorf("gx log = %q, want a finished report after the timeout", got)
	}
}

// stoppedRebase leaves the repo mid-rebase of feat onto a main that edits the
// same file, and returns the feature branch name.
func stoppedRebase(t *testing.T) string {
	t.Helper()
	WorkerEnv(t)
	run := func(args ...string) error {
		_, err := git(".", append(append([]string{}, gitIdentity...), args...)...)
		return err
	}
	for _, args := range [][]string{{"checkout", "-q", "-b", "feat"}, {"commit", "-q", "--allow-empty", "-m", "base"}} {
		if err := run(args...); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct{ branch, text string }{{"feat", "feature"}, {"main", "trunk"}} {
		if err := run("checkout", "-q", c.branch); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile("clash.txt", []byte(c.text+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := run("add", "clash.txt"); err != nil {
			t.Fatal(err)
		}
		if err := run("commit", "-q", "-m", c.text); err != nil {
			t.Fatal(err)
		}
	}
	if err := run("checkout", "-q", "feat"); err != nil {
		t.Fatal(err)
	}
	if err := run("rebase", "main"); err == nil {
		t.Fatal("rebase did not stop on a conflict")
	}
	return "feat"
}

func TestResolveConflict_ResolvesAStoppedRebase(t *testing.T) {
	stoppedRebase(t)
	if !ResolvingConflict("/" + ConflictSkill) {
		t.Fatal("a stopped rebase is not seen as a conflict to resolve")
	}
	if err := ResolveConflict(WorkerConfig{}); err != nil {
		t.Fatal(err)
	}
	if rebaseStopDir() != "" {
		t.Error("the rebase is still stopped")
	}
	if out, err := git(".", "merge-base", "--is-ancestor", "main", "feat"); err != nil {
		t.Errorf("feat is not on main after the rebase: %v\n%s", err, out)
	}
}

func TestResolveConflict_FailsAndLeavesTheConflictWhenToldTo(t *testing.T) {
	branch := stoppedRebase(t)
	cfg := WorkerConfig{Behaviour: map[string]string{ResolveFailKey(branch): BehaviourResolveFail}}
	if err := ResolveConflict(cfg); err == nil {
		t.Fatal("the resolver succeeded, want a failure")
	}
	if rebaseStopDir() == "" {
		t.Error("the rebase is no longer stopped")
	}
	if files, _ := git(".", "diff", "--name-only", "--diff-filter=U"); strings.TrimSpace(files) != "clash.txt" {
		t.Errorf("conflicted files = %q, want clash.txt", files)
	}
}
