package ralphloop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/internal/fakes"
	"github.com/elentok/gx/ralphloop/internal/launchtest"
	"github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/supervise"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// conflictResolver is a fake stand-in for the real "/resolving-merge-
// conflicts" agent production Ralph-loop launches on a cherry-pick conflict
// (see resolveCherryPickConflict in conflict.go): hooked into fakeDeps'
// Runner, it recognizes the same skill prompt, then — instead of an LLM turn
// — does the deterministic real-git equivalent of what that skill instructs
// an agent to do: verify it's running in the feature worktree with a
// cherry-pick actually stopped on a conflict, resolve every conflicted file
// with fixed content, stage it, and run `git cherry-pick --continue`. Any of
// those preconditions failing (wrong cwd, no cherry-pick in progress) or an
// unrecognized prompt fails the prompt immediately rather than guessing.
type conflictResolver struct {
	expectedCwd  string
	resolvedText string

	mu  sync.Mutex
	cwd map[string]string // by session label
}

func newConflictResolver(expectedCwd, resolvedText string) *conflictResolver {
	return &conflictResolver{
		expectedCwd:  expectedCwd,
		resolvedText: resolvedText,
		cwd:          map[string]string{},
	}
}

func (r *conflictResolver) onStart(opts agentrunner.StartOptions) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cwd[opts.Label] = opts.Cwd
	return nil
}

// onPrompt is the resolver's core: on the production
// "/gx-resolving-merge-conflicts" prompt, it validates its own preconditions
// then performs the real conflict resolution in s's cwd.
func (r *conflictResolver) onPrompt(s agentrunner.Session, text string) error {
	if text != "/gx-resolving-merge-conflicts" {
		return fmt.Errorf("conflict resolver received unexpected prompt %q", text)
	}

	r.mu.Lock()
	cwd := r.cwd[s.Label]
	r.mu.Unlock()

	if cwd == "" || cwd != r.expectedCwd {
		return fmt.Errorf("conflict resolver launched in wrong cwd %q, want %q", cwd, r.expectedCwd)
	}

	inProgress, err := history.CherryPickInProgress(cwd)
	if err != nil {
		return fmt.Errorf("checking cherry-pick state in %s: %w", cwd, err)
	}
	if !inProgress {
		return fmt.Errorf("conflict resolver launched with no cherry-pick in progress in %s", cwd)
	}

	conflicted, err := conflictedFiles(cwd)
	if err != nil {
		return fmt.Errorf("listing conflicted files in %s: %w", cwd, err)
	}
	if len(conflicted) == 0 {
		return fmt.Errorf("cherry-pick in progress but no conflicted files found in %s", cwd)
	}

	for _, f := range conflicted {
		if err := os.WriteFile(filepath.Join(cwd, f), []byte(r.resolvedText), 0644); err != nil {
			return fmt.Errorf("writing resolved %s: %w", f, err)
		}
		if err := gitRun(cwd, "add", f); err != nil {
			return fmt.Errorf("staging resolved %s: %w", f, err)
		}
	}
	if err := gitContinueCherryPick(cwd); err != nil {
		return fmt.Errorf("git cherry-pick --continue in %s: %w", cwd, err)
	}
	return nil
}

func conflictedFiles(dir string) ([]string, error) {
	cmd := exec.Command("git", "diff", "--name-only", "--diff-filter=U")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var files []string
	for line := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		if line != "" {
			files = append(files, line)
		}
	}
	return files, nil
}

func gitRun(dir string, args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%v: %w\n%s", args, err, out)
	}
	return nil
}

func gitContinueCherryPick(dir string) error {
	cmd := exec.Command("git", "cherry-pick", "--continue")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_EDITOR=true")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w\n%s", err, out)
	}
	return nil
}

func gitSubject(t *testing.T, dir, ref string) string {
	t.Helper()
	cmd := exec.Command("git", "log", "-1", "--format=%s", ref)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git log --format=%%s %s: %v", ref, err)
	}
	return strings.TrimSpace(string(out))
}

func gitMessage(t *testing.T, dir, ref string) string {
	t.Helper()
	cmd := exec.Command("git", "log", "-1", "--format=%B", ref)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git log --format=%%B %s: %v", ref, err)
	}
	return string(out)
}

// realMergingDeps is realGitDeps plus the rest of merging's git operations,
// for driving a genuine cherry-pick conflict.
func realMergingDeps() deps.Deps {
	d := realGitDeps()
	real := deps.DefaultDeps()
	d.CommitsAhead = real.CommitsAhead
	d.CommitSubjects = real.CommitSubjects
	d.CherryPickRange = real.CherryPickRange
	d.CherryPickInProgress = real.CherryPickInProgress
	d.AbortCherryPick = real.AbortCherryPick
	d.StampTrailerRange = real.StampTrailerRange
	return d
}

// conflictRepo builds a real repo whose ralph-loop/main/iter-03 branch
// conflicts with main on shared.txt, returning the branch's base, its tip and
// its commit subject.
func conflictRepo(t *testing.T) (dir, base, iterTip, subject string) {
	t.Helper()
	dir = testutil.TempRepo(t)
	base, err := git.RevParse(dir, "HEAD")
	if err != nil {
		t.Fatalf("RevParse: %v", err)
	}

	testutil.MustGitExported(t, dir, "checkout", "-b", "ralph-loop/main/iter-03", base)
	testutil.WriteFile(t, dir, "shared.txt", "iteration content\n")
	testutil.CommitAll(t, dir, "Add shared.txt from iteration")
	iterTip, err = git.RevParse(dir, "HEAD")
	if err != nil {
		t.Fatalf("RevParse: %v", err)
	}
	subject = gitSubject(t, dir, "HEAD")

	testutil.MustGitExported(t, dir, "checkout", "main")
	testutil.WriteFile(t, dir, "shared.txt", "main content\n")
	testutil.CommitAll(t, dir, "Add shared.txt from main")
	return dir, base, iterTip, subject
}

func conflictParams(t *testing.T, dir string) iterationParams {
	t.Helper()
	scratchDir := t.TempDir()
	testutil.EnsureEpicTicketMD(t, filepath.Join(scratchDir, "main"))
	return iterationParams{
		WorkspaceID:     "ws-1",
		FeatureWorktree: dir,
		FeatureBranch:   "main",
		Agent:           agent.AgentClaude,
		Ticket:          tickets.Ticket{Identifier: "03"},
		ScratchDir:      scratchDir,
		SmartZone:       1_000_000,
		Gate:            supervise.NewGate(),
		Sink:            runlog.NoopEventSink{},
	}
}

// TestCherryPickWithConflictResolution_ProductionRealConflict drives
// cherryPickWithConflictResolution — the real production function, not a
// stand-in — against a real git repo with a genuine cherry-pick conflict,
// resolved by a fake "/gx-resolving-merge-conflicts" agent hosted on the
// Runner.
func TestCherryPickWithConflictResolution_ProductionRealConflict(t *testing.T) {
	t.Parallel()
	dir, base, iterTip, wantSubject := conflictRepo(t)
	// A second, clean commit makes it a multi-commit pick.
	mainHead, _ := git.RevParse(dir, "HEAD")
	testutil.MustGitExported(t, dir, "checkout", "ralph-loop/main/iter-03")
	testutil.WriteFile(t, dir, "second.txt", "second\n")
	testutil.CommitAll(t, dir, "Add second.txt from iteration")
	iterTip, _ = git.RevParse(dir, "HEAD")
	testutil.MustGitExported(t, dir, "checkout", "main")

	const resolutionSessionID = "resolver-session-1"
	const iterationSessionID = "iteration-session-1"
	const resolvedText = "resolved by fake conflict resolver\n"

	resolver := newConflictResolver(dir, resolvedText)
	d := realMergingDeps()
	d.Sleep = func(time.Duration) {}
	d.Now = func() time.Time { return time.Unix(0, 0) }
	var resolverArgs []string
	fakes.OnRunnerStart(d, func(opts agentrunner.StartOptions) error {
		resolverArgs = slices.Clone(opts.Args)
		return resolver.onStart(opts)
	})
	fakes.OnRunnerPrompt(d, resolver.onPrompt)
	runner := fakes.FakeRunner(d)
	runner.IDs = func(label string) (string, string) { return "pane-" + label, resolutionSessionID }

	p := conflictParams(t, dir)
	label := worktree.ConflictLabel("03a")

	res, gotResolutionSessionID, err := cherryPickWithConflictResolution(d, p, base, iterTip, iterationSessionID, "iter-pane")
	if err != nil {
		t.Fatalf("cherryPickWithConflictResolution: %v", err)
	}
	if res.Outcome != merge.Merged {
		t.Errorf("outcome = %q, want %q", res.Outcome, merge.Merged)
	}
	if gotResolutionSessionID != resolutionSessionID {
		t.Errorf("resolution session = %q, want %q", gotResolutionSessionID, resolutionSessionID)
	}
	launchtest.AssertLeanSettings(t, resolverArgs)
	launchtest.AssertPermittedAgents(t, launchtest.AssertQueuedDenials(t, resolverArgs))

	inProgress, err := history.CherryPickInProgress(dir)
	if err != nil {
		t.Fatalf("CherryPickInProgress: %v", err)
	}
	if inProgress {
		t.Error("cherry-pick still in progress after resolution")
	}

	gotContent, err := os.ReadFile(filepath.Join(dir, "shared.txt"))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(gotContent) != resolvedText {
		t.Errorf("shared.txt = %q, want deterministic resolved content %q", gotContent, resolvedText)
	}

	if gotSubject := gitSubject(t, dir, "HEAD~1"); gotSubject != wantSubject {
		t.Errorf("merged commit subject = %q, want original cherry-picked subject %q preserved", gotSubject, wantSubject)
	}

	// Every commit of the pick carries the ticket trailer, the one before it none.
	for _, ref := range []string{"HEAD", "HEAD~1"} {
		if msg := gitMessage(t, dir, ref); !strings.Contains(msg, merge.TicketTrailerKey+": ") {
			t.Errorf("%s lacks the ticket trailer:\n%s", ref, msg)
		}
	}
	if got := gitSubject(t, dir, "HEAD~2"); got != "Add shared.txt from main" {
		t.Errorf("HEAD~2 = %q, want the commit before the pick", got)
	}
	if got := gitSubject(t, dir, mainHead); strings.Contains(gitMessage(t, dir, mainHead), merge.TicketTrailerKey) {
		t.Errorf("commit before the pick %q was stamped", got)
	}

	evs, ok, err := runlog.ReadEvents(p.ScratchDir, "main")
	if err != nil || !ok {
		t.Fatalf("ReadEvents: ok=%v err=%v", ok, err)
	}
	var conflictHit *runlog.Event
	for i, e := range evs {
		if e.Type == string(events.ConflictHit) {
			conflictHit = &evs[i]
		}
	}
	if conflictHit == nil {
		t.Fatalf("events = %+v, want %q", evs, string(events.ConflictHit))
	}
	if conflictHit.AgentSession != iterationSessionID {
		t.Errorf("conflict-hit session = %q, want the iteration agent's session %q", conflictHit.AgentSession, iterationSessionID)
	}

	if got, want := runner.Prompts(label), []string{"/gx-resolving-merge-conflicts"}; !slices.Equal(got, want) {
		t.Errorf("resolver prompts = %v, want %v", got, want)
	}

	epics, err := tickets.Load(p.ScratchDir)
	if err != nil {
		t.Fatalf("tickets.Load: %v", err)
	}
	var child *tickets.Ticket
	for _, e := range epics {
		for i, tk := range e.Tickets {
			if tk.Type == string(schema.TypeConflictResolution) {
				child = &e.Tickets[i]
			}
		}
	}
	if child == nil {
		t.Fatal("no conflict-resolution child ticket found")
	}
	if child.CreatedAt.IsZero() {
		t.Error("conflict-resolution child has no created_at")
	}
	wantAddr, _ := tickets.AddressOfPath(child.Path, child.Identifier)
	if child.OriginalAddress.String() != wantAddr.String() {
		t.Errorf("child original address = %q, want %q", child.OriginalAddress, wantAddr.String())
	}
	parsed, err := schema.ParseTicket(child.Path)
	if err != nil {
		t.Fatalf("ParseTicket: %v", err)
	}
	if !slices.Equal(parsed.SessionIDs, []string{resolutionSessionID}) {
		t.Errorf("child session_ids = %v, want [%s]", parsed.SessionIDs, resolutionSessionID)
	}

	// The resolver's session must actually end once it finishes — the gap
	// tickets-queue-polish/04 found when the tab was never closed.
	if _, live, _ := runner.Find(label); live {
		t.Errorf("conflict-resolution session %s still live after resolution", label)
	}
}

func TestResolveCherryPickConflict_StopFailure_FailsTheResolution(t *testing.T) {
	t.Parallel()
	d, _, _ := fakes.FakeDeps()
	p := conflictParams(t, t.TempDir())
	label := worktree.ConflictLabel("03a")
	stopErr := errors.New("stop failed")
	fakes.OnRunnerPrompt(d, func(agentrunner.Session, string) error {
		fakes.FakeRunner(d).SetStopErr(label, stopErr)
		return nil
	})

	if _, err := resolveCherryPickConflict(d, p, nil, nil); !errors.Is(err, stopErr) {
		t.Fatalf("resolveCherryPickConflict() error = %v, want it to wrap %v", err, stopErr)
	}
}

func TestResolveCherryPickConflict_InstallsDepsInFeatureWorktreeBeforeLaunch(t *testing.T) {
	t.Parallel()
	d, _, _ := fakes.FakeDeps()
	p := conflictParams(t, t.TempDir())
	var installedIn []string
	var gotSetup []string
	d.LoadSetup = func(string, string) ([]string, error) { return []string{"make gen"}, nil }
	d.InstallDeps = func(_ context.Context, path, _ string, plan deps.SetupPlan) (deps.InstallResult, error) {
		installedIn = append(installedIn, path)
		gotSetup = plan.Commands
		return deps.InstallResult{Commands: []string{"fake install"}}, nil
	}
	started := false
	fakes.OnRunnerStart(d, func(agentrunner.StartOptions) error {
		started = len(installedIn) == 1
		return nil
	})

	_, _ = resolveCherryPickConflict(d, p, nil, nil)

	if !slices.Equal(installedIn, []string{p.FeatureWorktree}) {
		t.Errorf("installed in %v, want [%s]", installedIn, p.FeatureWorktree)
	}
	if !started {
		t.Error("resolver started before the install finished")
	}
	if !slices.Equal(gotSetup, []string{"make gen"}) {
		t.Errorf("install got setup list %v, want [make gen]", gotSetup)
	}
}

func TestResolveCherryPickConflict_CodexLaunchGetsTheCodexRoots(t *testing.T) {
	t.Parallel()
	d, _, _ := fakes.FakeDeps()
	p := conflictParams(t, t.TempDir())
	p.Agent = agent.AgentCodex
	d.LaunchVariables = func(string) []string { return []string{"GOCACHE=/x"} }
	d.CodexRoots = func(dir string, v []string) []string { return []string{filepath.Join(dir, "granted", v[0][:7])} }
	var args []string
	fakes.OnRunnerStart(d, func(opts agentrunner.StartOptions) error {
		args = append(opts.Args, opts.Env...) // the roots come from the variables the launch env holds
		return errors.New("stop at launch")
	})

	_, _ = resolveCherryPickConflict(d, p, nil, nil)

	for _, want := range []string{`"` + filepath.Join(p.ScratchDir, "granted", "GOCACHE") + `"`, " GOCACHE=/x"} {
		if got := strings.Join(args, " "); !strings.Contains(got, want) {
			t.Errorf("%s missing from %q", want, got)
		}
	}
}

func TestResolveCherryPickConflict_SetupFailure_PausesAndKeepsTheWorktree(t *testing.T) {
	t.Parallel()
	d, _, _ := fakes.FakeDeps()
	p := conflictParams(t, t.TempDir())
	d.LoadSetup = func(string, string) ([]string, error) { return []string{"make gen"}, nil }
	d.InstallDeps = func(context.Context, string, string, deps.SetupPlan) (deps.InstallResult, error) {
		return deps.InstallResult{}, errors.New("running setup in wt: setup boom")
	}
	fakes.OnRunnerStart(d, func(agentrunner.StartOptions) error {
		t.Error("resolver launched despite a failed setup")
		return nil
	})

	_, err := resolveCherryPickConflict(d, p, nil, nil)
	if !errors.Is(err, errConflictResolutionUnresolved) {
		t.Fatalf("err = %v, want errConflictResolutionUnresolved", err)
	}
	if !strings.Contains(err.Error(), "installing dependencies before conflict-resolution agent") ||
		!strings.Contains(err.Error(), "running setup in wt: setup boom") {
		t.Errorf("err = %v, want the install prefix and the setup failure", err)
	}
	if _, statErr := os.Stat(p.FeatureWorktree); statErr != nil {
		t.Errorf("feature worktree gone: %v", statErr)
	}
}

func TestResolveCherryPickConflict_InstallFailure_PausesWithoutLaunching(t *testing.T) {
	t.Parallel()
	d, _, _ := fakes.FakeDeps()
	p := conflictParams(t, t.TempDir())
	d.InstallDeps = func(context.Context, string, string, deps.SetupPlan) (deps.InstallResult, error) {
		return deps.InstallResult{}, errors.New("install boom")
	}
	fakes.OnRunnerStart(d, func(agentrunner.StartOptions) error {
		t.Error("resolver launched despite a failed install")
		return nil
	})

	_, err := resolveCherryPickConflict(d, p, nil, nil)
	if !errors.Is(err, errConflictResolutionUnresolved) {
		t.Fatalf("err = %v, want errConflictResolutionUnresolved", err)
	}
	if !strings.Contains(err.Error(), "install boom") {
		t.Errorf("err = %v, want it to name the install failure", err)
	}
}

func TestConflictResolverOnPrompt_WrongCwd_FailsImmediately(t *testing.T) {
	t.Parallel()
	resolver := newConflictResolver(t.TempDir(), "resolved\n")
	resolver.cwd["x"] = t.TempDir()

	err := resolver.onPrompt(agentrunner.Session{Label: "x"}, "/gx-resolving-merge-conflicts")
	if err == nil {
		t.Fatal("onPrompt() error = nil, want a wrong-cwd failure")
	}
	if !strings.Contains(err.Error(), "wrong cwd") {
		t.Errorf("error = %v, want it to mention the cwd mismatch", err)
	}
}

func TestConflictResolverOnPrompt_NoCherryPickInProgress_FailsImmediately(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t) // clean repo, nothing in progress
	resolver := newConflictResolver(dir, "resolved\n")
	resolver.cwd["x"] = dir

	err := resolver.onPrompt(agentrunner.Session{Label: "x"}, "/gx-resolving-merge-conflicts")
	if err == nil {
		t.Fatal("onPrompt() error = nil, want a missing-cherry-pick-state failure")
	}
	if !strings.Contains(err.Error(), "cherry-pick") {
		t.Errorf("error = %v, want it to mention missing cherry-pick state", err)
	}
}

func TestConflictResolverOnPrompt_UnexpectedPrompt_FailsImmediately(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	resolver := newConflictResolver(dir, "resolved\n")
	resolver.cwd["x"] = dir

	if err := resolver.onPrompt(agentrunner.Session{Label: "x"}, "/some-other-skill"); err == nil {
		t.Fatal("onPrompt() error = nil, want failure for an unrecognized prompt")
	}
}
