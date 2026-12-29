package ptycodex

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/agentrunner/deliver"
	gxharness "github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/testutil/agentfake/codex"
)

const argPromptText = "judge this\n\nthen report"

// startArgPrompt starts Codex with opts.Prompt, by default argPromptText, in
// the launch arguments, then prompts it with the same text.
func startArgPrompt(t *testing.T, p *nativerunner.Pty, opts agentrunner.StartOptions) error {
	t.Helper()
	opts.Label, opts.Epic, opts.Cwd, opts.Kind = "e-01", "e", realDir(t), gxharness.Codex
	opts.PromptInArgs, opts.Prompt = true, cmp.Or(opts.Prompt, argPromptText)
	s, err := p.Start(opts)
	if err != nil {
		t.Fatalf("Start = %v; want nil", err)
	}
	t.Cleanup(func() { _ = p.Stop(s) })
	return p.PromptLaunch(context.Background(), s, opts.Prompt, nil)
}

// launchArgv is the argv the fake Codex with id recorded under home.
func launchArgv(t *testing.T, home, id string) []string {
	t.Helper()
	launches, err := codex.ReadCodexLaunches(home, id)
	if err != nil || len(launches) != 1 {
		t.Fatalf("launches = %v, %v; want one", launches, err)
	}
	return launches[0]
}

func TestPtyCodex_PromptInArgsIsTheLastArgumentAndNothingIsTyped(t *testing.T) {
	t.Parallel()
	p, home := codexRunner(t, codex.CodexIDEnv+"=thread-arg")

	err := startArgPrompt(t, p, agentrunner.StartOptions{Args: gxharness.CodexArgs(gxharness.CodexArgsInput{})})
	if err != nil {
		t.Fatalf("PromptLaunch = %v; want nil", err)
	}

	argv := launchArgv(t, home, "thread-arg")
	if n := len(argv); n < 2 || argv[n-1] != argPromptText || argv[n-2] == "--" {
		t.Errorf("argv = %q; want the prompt last with no -- before it", argv)
	}
	// The fake logs typed input too, so a second entry would be gx's.
	if got := submittedEntries(t, "thread-arg"); !slices.Equal(got, []string{argPromptText}) {
		t.Errorf("submitted = %q; want the argument prompt alone", got)
	}
}

func TestPtyCodex_OwnArgsCarryNoLoopInstructions(t *testing.T) {
	t.Parallel()
	p, home := codexRunner(t, codex.CodexIDEnv+"=thread-own")

	err := startArgPrompt(t, p, agentrunner.StartOptions{Args: []string{"--model", "m"}, OwnArgs: true})
	if err != nil {
		t.Fatalf("PromptLaunch = %v; want nil", err)
	}

	joined := strings.Join(launchArgv(t, home, "thread-own"), "\x00")
	for _, flag := range []string{"developer_instructions", "writable_roots"} {
		if strings.Contains(joined, flag) {
			t.Errorf("argv = %q; want no %s", joined, flag)
		}
	}
}

func TestPtyCodex_OpenRestrictedAnswersFolderAccessAndSendsThePrompt(t *testing.T) {
	t.Parallel()
	p, _ := codexRunner(t, codex.CodexIDEnv+"=thread-folder", codex.CodexFolderAccessEnv+"=1")

	err := startArgPrompt(t, p, agentrunner.StartOptions{OwnArgs: true, OpenRestricted: true})
	if err != nil {
		t.Fatalf("PromptLaunch = %v; want nil", err)
	}

	if got := submittedEntries(t, "thread-folder"); !slices.Equal(got, []string{argPromptText}) {
		t.Errorf("submitted = %q; want the argument prompt alone", got)
	}
}

func TestPtyCodex_OpenRestrictedAnswersAgainWhenCodexDroppedTheFirstEnter(t *testing.T) {
	t.Parallel()
	p, _ := codexRunner(t, codex.CodexIDEnv+"=thread-drop", codex.CodexFolderAccessEnv+"=1", codex.CodexFolderAccessDropKeysEnv+"=1")

	err := startArgPrompt(t, p, agentrunner.StartOptions{OwnArgs: true, OpenRestricted: true})
	if err != nil {
		t.Fatalf("PromptLaunch = %v; want nil", err)
	}

	if got := submittedEntries(t, "thread-drop"); !slices.Equal(got, []string{argPromptText}) {
		t.Errorf("submitted = %q; want the argument prompt alone", got)
	}
}

func TestPtyCodex_OpenRestrictedNamesTheFolderAccessBlock(t *testing.T) {
	t.Parallel()
	p, _ := codexRunner(t, codex.CodexFolderAccessEnv+"=1", codex.CodexFolderAccessDropKeysEnv+"=99")
	p.StartTimeout = 4 * time.Second

	s, err := p.Start(agentrunner.StartOptions{
		Label: "e-01", Epic: "e", Cwd: realDir(t), Kind: gxharness.Codex,
		OwnArgs: true, OpenRestricted: true,
	})
	if err == nil {
		_ = p.Stop(s)
		t.Fatal("Start = nil; want the Folder access block")
	}
	if !strings.Contains(err.Error(), "Folder access") || strings.Contains(err.Error(), "gx claude doctor") {
		t.Errorf("Start = %v; want it to name the Folder access dialog and no doctor hint", err)
	}
	for _, want := range []error{agentrunner.ErrMissingCapability, agentrunner.ErrFolderAccess} {
		if !errors.Is(err, want) {
			t.Errorf("Start = %v; want it to wrap %v", err, want)
		}
	}
}

func TestPtyCodex_OpenRestrictedFailsTheStartAtATrustDialog(t *testing.T) {
	t.Parallel()
	p, _ := codexRunner(t, codex.CodexTrustFolderEnv+"=1")

	s, err := p.Start(agentrunner.StartOptions{
		Label: "e-01", Epic: "e", Cwd: realDir(t), Kind: gxharness.Codex,
		OwnArgs: true, OpenRestricted: true,
	})
	if err == nil {
		_ = p.Stop(s)
		t.Fatal("Start = nil; want the trust dialog refused")
	}
	if !strings.Contains(err.Error(), "asks to trust the folder") {
		t.Errorf("Start = %v; want the trust reason", err)
	}
}

// The args install no SessionStart hook, so the rollout is found by cwd.
func TestPtyCodex_PromptInArgsIsProvedUnderTheLaunchEnvsCodexHome(t *testing.T) {
	t.Parallel()
	p, _ := codexRunner(t)

	err := startArgPrompt(t, p, agentrunner.StartOptions{OwnArgs: true, Env: []string{"CODEX_HOME=" + t.TempDir()}})

	if err != nil {
		t.Fatalf("PromptLaunch = %v; want nil from the rollout in the launch's CODEX_HOME", err)
	}
}

func TestPtyCodex_PromptInArgsAcceptsACodexBusyBeforeItWasIdle(t *testing.T) {
	t.Parallel()
	p, _ := codexRunner(t, codex.CodexBusyAtLaunchEnv+"=1")
	p.StartTimeout = 3 * time.Second

	if err := startArgPrompt(t, p, agentrunner.StartOptions{OwnArgs: true}); err != nil {
		t.Fatalf("PromptLaunch = %v; want nil", err)
	}
}

// Large: a dropped arg prompt could be resent, which needs the real turn-start wait on a pty.
func TestPtyCodex_DroppedArgPromptWaitsTheTurnStartTimeoutWithoutAResend(t *testing.T) {
	t.Parallel()
	p, _ := codexRunner(t, codex.CodexIDEnv+"=thread-argdrop", codex.CodexDropPromptEnv+"=1")
	p.PromptGrace = 10 * time.Millisecond
	p.LaunchTimings = deliver.LaunchTimings{Grace: 10 * time.Millisecond, RetypeEvery: 10 * time.Millisecond}
	start := time.Now()

	// The fake drops only a "$" skill prompt.
	err := startArgPrompt(t, p, agentrunner.StartOptions{OwnArgs: true, TurnStartTimeout: time.Second, Prompt: "$gx-implement x/1"})

	if elapsed := time.Since(start); !errors.Is(err, agentrunner.ErrNotDelivered) || elapsed < time.Second {
		t.Fatalf("PromptLaunch = %v after %v; want ErrNotDelivered after the turn-start timeout", err, elapsed)
	}
	if got := submittedEntries(t, "thread-argdrop"); len(got) > 1 {
		t.Errorf("submitted = %q; want no resend", got)
	}
}
