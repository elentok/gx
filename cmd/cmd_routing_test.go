package cmd

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/cmd/tui"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/ui/nav"
)

func TestExecute_AgentsOpensTheAgentsTab(t *testing.T) {
	t.Parallel()
	var tabs []nav.TabID
	d := Deps{
		Env: cmdbase.Env{Stdout: bytes.NewBuffer(nil), Stderr: bytes.NewBuffer(nil)},
		tui: tui.Deps{RunTab: func(tab nav.TabID) error {
			tabs = append(tabs, tab)
			return nil
		}},
	}

	if err := execute([]string{"agents"}, d); err != nil {
		t.Fatalf("execute agents: %v", err)
	}
	if len(tabs) != 1 || tabs[0] != nav.TabAgents {
		t.Fatalf("runTab got %v, want [agents]", tabs)
	}
}

func TestExecute_PRsDispatchesToRunPRs(t *testing.T) {
	t.Parallel()
	called := 0
	var gotAllRepos bool
	d := Deps{
		Env: cmdbase.Env{Stdout: bytes.NewBuffer(nil), Stderr: bytes.NewBuffer(nil)},
		tui: tui.Deps{RunPRs: func(allRepos bool) error {
			called++
			gotAllRepos = allRepos
			return nil
		}},
	}

	if err := execute([]string{"prs"}, d); err != nil {
		t.Fatalf("execute prs: %v", err)
	}
	if called != 1 {
		t.Fatalf("runPRs called %d times, want 1", called)
	}
	if gotAllRepos {
		t.Fatal("expected allRepos false without --all flag")
	}
}

func TestExecute_PRsAllFlagDispatchesAllRepos(t *testing.T) {
	t.Parallel()
	called := 0
	var gotAllRepos bool
	d := Deps{
		Env: cmdbase.Env{Stdout: bytes.NewBuffer(nil), Stderr: bytes.NewBuffer(nil)},
		tui: tui.Deps{RunPRs: func(allRepos bool) error {
			called++
			gotAllRepos = allRepos
			return nil
		}},
	}

	if err := execute([]string{"prs", "--all"}, d); err != nil {
		t.Fatalf("execute prs --all: %v", err)
	}
	if called != 1 {
		t.Fatalf("runPRs called %d times, want 1", called)
	}
	if !gotAllRepos {
		t.Fatal("expected allRepos true with --all flag")
	}
}

func TestExecute_TicketsDispatchesToRunTickets(t *testing.T) {
	t.Parallel()
	called := 0
	d := Deps{
		Env: cmdbase.Env{Stdout: bytes.NewBuffer(nil), Stderr: bytes.NewBuffer(nil)},
		tui: tui.Deps{RunTab: func(tab nav.TabID) error {
			if tab != nav.TabTickets {
				t.Errorf("tab = %s, want tickets", tab)
			}
			called++
			return nil
		}},
	}

	if err := execute([]string{"tickets"}, d); err != nil {
		t.Fatalf("execute tickets: %v", err)
	}
	if called != 1 {
		t.Fatalf("runTab called %d times, want 1", called)
	}
}

func TestExecute_TicketsAliasTk(t *testing.T) {
	t.Parallel()
	called := 0
	d := Deps{
		Env: cmdbase.Env{Stdout: bytes.NewBuffer(nil), Stderr: bytes.NewBuffer(nil)},
		tui: tui.Deps{RunTab: func(tab nav.TabID) error {
			if tab != nav.TabTickets {
				t.Errorf("tab = %s, want tickets", tab)
			}
			called++
			return nil
		}},
	}

	if err := execute([]string{"tk"}, d); err != nil {
		t.Fatalf("execute tk: %v", err)
	}
	if called != 1 {
		t.Fatalf("runTab called %d times, want 1", called)
	}
}

func TestExecute_DefaultRunsStatus(t *testing.T) {
	t.Parallel()
	called := 0
	d := Deps{
		Env: cmdbase.Env{
			Stdout: bytes.NewBuffer(nil),
			Stderr: bytes.NewBuffer(nil),
			Getwd:  func() (string, error) { return testutil.TempRepo(t), nil },
		},
		tui: tui.Deps{RunStatus: func(_ string) error {
			called++
			return nil
		}},
	}

	if err := execute(nil, d); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if called != 1 {
		t.Fatalf("runStatus called %d times, want 1", called)
	}
}

func TestExecute_DefaultFromBareRootRunsWorktrees(t *testing.T) {
	t.Parallel()
	bareRoot := testutil.TempBareRepo(t)

	statusCalled, worktreesCalled := 0, 0
	d := Deps{
		Env: cmdbase.Env{
			Stdout: bytes.NewBuffer(nil),
			Stderr: bytes.NewBuffer(nil),
			Getwd:  func() (string, error) { return bareRoot, nil },
		},
		tui: tui.Deps{
			RunStatus: func(_ string) error {
				statusCalled++
				return nil
			},
			RunWorktrees: func(_ string) error {
				worktreesCalled++
				return nil
			},
		},
	}

	if err := execute(nil, d); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if worktreesCalled != 1 || statusCalled != 0 {
		t.Fatalf("from bare root: runWorktrees=%d runStatus=%d, want 1 and 0", worktreesCalled, statusCalled)
	}
}

func TestExecute_WorktreesAliases(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"worktrees"}, {"wt"}} {
		t.Run(args[0], func(t *testing.T) {
			t.Parallel()
			called := 0
			d := Deps{
				Env: cmdbase.Env{Stdout: bytes.NewBuffer(nil), Stderr: bytes.NewBuffer(nil)},
				tui: tui.Deps{RunWorktrees: func(_ string) error {
					called++
					return nil
				}},
			}
			if err := execute(args, d); err != nil {
				t.Fatalf("execute: %v", err)
			}
			if called != 1 {
				t.Fatalf("runWorktrees called %d times, want 1", called)
			}
		})
	}
}

func TestExecute_UnknownCommand(t *testing.T) {
	t.Parallel()
	d := Deps{
		Env: cmdbase.Env{Stdout: bytes.NewBuffer(nil), Stderr: bytes.NewBuffer(nil)},
		tui: tui.Deps{RunWorktrees: func(_ string) error { return nil }},
	}
	err := execute([]string{"nope"}, d)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "unknown command") {
		t.Fatalf("expected unknown command error, got: %v", err)
	}
}

func TestExecute_Version(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"version"}, {"--version"}, {"-v"}} {
		t.Run(args[0], func(t *testing.T) {
			t.Parallel()
			var stdout bytes.Buffer
			d := Deps{Env: cmdbase.Env{Stdout: &stdout, Stderr: bytes.NewBuffer(nil)}}
			if err := execute(args, d); err != nil {
				t.Fatalf("execute %v: %v", args, err)
			}
		})
	}
}

func TestExecute_Help(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"-h"}, {"--help"}, {"help"}} {
		t.Run(args[0], func(t *testing.T) {
			t.Parallel()
			var stdout bytes.Buffer
			d := Deps{Env: cmdbase.Env{Stdout: &stdout, Stderr: bytes.NewBuffer(nil)}}
			if err := execute(args, d); err != nil {
				t.Fatalf("execute %v: %v", args, err)
			}
			if stdout.String() == "" {
				t.Fatal("expected usage output")
			}
		})
	}
}

func TestExecute_JudgeMCPIsRoutedAndHidden(t *testing.T) {
	t.Parallel()
	run := func(args ...string) (string, error) {
		var stdout bytes.Buffer
		stdin := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}` + "\n")
		err := execute(args, Deps{Env: cmdbase.Env{Stdin: stdin, Stdout: &stdout, Stderr: bytes.NewBuffer(nil)}})
		return stdout.String(), err
	}

	out, err := run("judge-mcp", "--judge", "p:one-offs/01", "--follow-up", "p:follow-ups/05", "--socket", "s")
	if want := `{"jsonrpc":"2.0","id":1,"result":{}}` + "\n"; err != nil || out != want {
		t.Errorf("judge-mcp: out = %q, err = %v, want the ping reply", out, err)
	}
	if _, err := run("judge-mcp"); err == nil || !strings.Contains(err.Error(), `"follow-up", "judge", "socket"`) {
		t.Errorf("judge-mcp without flags: err = %v, want all three required", err)
	}
	if help, err := run("help"); err != nil || strings.Contains(help, "judge-mcp") {
		t.Errorf("help lists judge-mcp or failed: %v\n%s", err, help)
	}
}

func TestExecute_StatusWithTooManyArgs(t *testing.T) {
	t.Parallel()
	d := Deps{Env: cmdbase.Env{Stdout: bytes.NewBuffer(nil), Stderr: bytes.NewBuffer(nil)}}
	err := execute([]string{"status", "a", "b"}, d)
	if err == nil || !strings.Contains(err.Error(), "usage") {
		t.Fatalf("expected usage error, got: %v", err)
	}
}

func TestExecute_LogWithTooManyArgs(t *testing.T) {
	t.Parallel()
	d := Deps{Env: cmdbase.Env{Stdout: bytes.NewBuffer(nil), Stderr: bytes.NewBuffer(nil)}}
	err := execute([]string{"log", "a", "b"}, d)
	if err == nil || !strings.Contains(err.Error(), "usage") {
		t.Fatalf("expected usage error, got: %v", err)
	}
}

func TestExecute_ShowWithTooManyArgs(t *testing.T) {
	t.Parallel()
	d := Deps{Env: cmdbase.Env{Stdout: bytes.NewBuffer(nil), Stderr: bytes.NewBuffer(nil)}}
	err := execute([]string{"show", "a", "b"}, d)
	if err == nil || !strings.Contains(err.Error(), "usage") {
		t.Fatalf("expected usage error, got: %v", err)
	}
}

func TestExecute_StashifyNoArgs(t *testing.T) {
	t.Parallel()
	d := Deps{Env: cmdbase.Env{
		Stdout: bytes.NewBuffer(nil),
		Stderr: bytes.NewBuffer(nil),
		Getwd:  func() (string, error) { return t.TempDir(), nil },
	}}
	err := execute([]string{"stashify"}, d)
	if err == nil || !strings.Contains(err.Error(), "usage") {
		t.Fatalf("expected usage error, got: %v", err)
	}
}

func TestExecute_WtUnknownSubcommand(t *testing.T) {
	t.Parallel()
	d := Deps{Env: cmdbase.Env{Stdout: bytes.NewBuffer(nil), Stderr: bytes.NewBuffer(nil)}}
	err := execute([]string{"wt", "bogus"}, d)
	if err == nil {
		t.Fatal("expected error for unknown wt subcommand")
	}
}

func TestServerctlDeps_ChecksCommandsAgainstTheRealTree(t *testing.T) {
	t.Parallel()
	check := Deps{}.serverctlDeps().CheckCommand

	if check == nil {
		t.Fatal("the server gets no command check")
	}
	if got := check([]string{"tickets", "show"}, nil); len(got) != 0 {
		t.Errorf("gx tickets show: %+v, want it known", got)
	}
	if got := check([]string{"tickets", "nosuch"}, nil); len(got) != 1 {
		t.Errorf("gx tickets nosuch: %+v, want one problem", got)
	}
}

// lint-claims checks claims against the real, lazily built command tree: a
// `gx tickets` verb and a `gx server` verb resolve, an unknown one is a miss.
func TestLintClaims_RealCommandTree(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	testutil.WriteFile(t, filepath.Join(project, "epic", "issues"), "07-claims.md",
		"---\nid: \"07\"\nstatus: open\ntype: implement\n---\n\n# 07\n\n## Test seams\n\n"+
			"`gx tickets show` and `gx server start` and `gx tickets nosuch` and `gx server nosuch`.\n"+
			"`gx brief go-test ./x`, `gx brief playwright`, `gx brief -C webui vitest --repeat 2`, `gx brief nosuchtool`.\n")

	out, err := runIn(t, repo, "tickets", "lint-claims", "mine:epic")
	if err == nil {
		t.Fatalf("lint-claims exit 0, want misses:\n%s", out)
	}
	for _, want := range []string{"miss: 07: gx tickets nosuch", "miss: 07: gx server nosuch", "miss: 07: gx brief nosuchtool"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	for _, bad := range []string{"gx tickets show", "gx server start", "gx brief go-test", "gx brief playwright", "gx brief -C"} {
		if strings.Contains(out, "miss: 07: "+bad) {
			t.Errorf("%q should resolve in the real tree:\n%s", bad, out)
		}
	}
}

func TestTicketsAddBody_RealCommandTreeClaimLint(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	issues := filepath.Join(project, "epic", "issues")
	testutil.WriteFile(t, issues, "07-adds.md",
		"---\nid: \"07\"\nstatus: open\ntype: implement\n---\n\n# 07\n\n## What to build\n\nThis adds `docs/planned.md`.\n")
	count := func() int {
		files, _ := filepath.Glob(filepath.Join(issues, "*.md"))
		return len(files)
	}
	add := func(claim string, extra ...string) (string, error) {
		body := "# Fix\n\n## What to build\n\nSee " + claim + ".\n"
		args := append([]string{"tickets", "add", "mine:epic", "--slug", "fix", "--body", body}, extra...)
		return runIn(t, repo, args...)
	}
	before := count()

	for _, claim := range []string{"`docs/nowhere.md`", "`gx tickets nosuch`"} {
		if out, err := add(claim); err == nil {
			t.Fatalf("add with %s exit 0:\n%s", claim, out)
		}
		if got := count(); got != before {
			t.Fatalf("a refused add with %s wrote a file (%d tickets, had %d)", claim, got, before)
		}
	}
	if out, err := add("`docs/nowhere.md`", "--allow-claim-misses"); err != nil {
		t.Fatalf("--allow-claim-misses: %v\n%s", err, out)
	}
	if got := count(); got != before+1 {
		t.Fatalf("--allow-claim-misses wrote %d tickets, want %d", got, before+1)
	}
	if out, err := add("`docs/planned.md`", "--blocked-by", "07"); err != nil {
		t.Fatalf("a blocker's adds name was refused: %v\n%s", err, out)
	}
}
