package cmd

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/selfbuild"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/ticketspec"
)

// checkoutClaims is a gx checkout with one ticket that quotes claims.
func checkoutClaims(t *testing.T, claims string) (repo, project string) {
	t.Helper()
	repo, project = cmdtest.SetupShowProject(t)
	testutil.WriteFile(t, repo, "go.mod", "module "+selfbuild.Module+"\n")
	testutil.WriteFile(t, filepath.Join(project, "epic", "issues"), "07-claims.md",
		"---\nid: \"07\"\nstatus: open\ntype: implement\n---\n\n# 07\n\n## Test seams\n\n"+claims+"\n")
	return repo, project
}

func TestLintClaims_CheckoutCommandTree(t *testing.T) {
	const header = "lint-claims: checked the current checkout's working tree at "
	const byBuild = "lint-claims: quoted gx commands judged by the checkout's build"
	const byRunning = "lint-claims: quoted gx commands judged by the running gx: "
	lint := func(t *testing.T, del *selfbuild.Delegation, repo string) (lines []string, out string) {
		t.Helper()
		out, _, _, err := runDelegated(t, del, repo, "tickets", "lint-claims", "mine:epic")
		if err != nil {
			t.Fatalf("lint-claims: %v\n%s", err, out)
		}
		lines = strings.Split(out, "\n")
		if len(lines) < 2 || !strings.HasPrefix(lines[0], header) {
			t.Fatalf("no header and second line:\n%s", out)
		}
		return lines, out
	}

	t.Run("a verb only the checkout build knows", func(t *testing.T) {
		repo, _ := checkoutClaims(t, "`gx tickets newverb`, `gx tickets newverb` and `gx server othernewverb`.")
		var built []string
		lines, out := lint(t, cmdtest.ClaimDelegation("", &built), repo)
		if strings.Contains(out, "miss:") || lines[1] != byBuild {
			t.Errorf("output = %q, want no miss and %q", out, byBuild)
		}
		if len(built) != 1 {
			t.Fatalf("built %d times, want once", len(built))
		}

		// The build linting itself uses its own tree, which lacks the verb.
		running := cmdtest.ClaimDelegation("", nil)
		running.Executable = built[0]
		running.Build = func(_, _ string) error { t.Error("the running build was rebuilt"); return nil }
		out, _, code, err := runDelegated(t, running, repo, "tickets", "lint-claims", "mine:epic")
		if err != nil || code != 1 || !strings.Contains(out, "miss: 07: gx tickets newverb") || !strings.Contains(out, byBuild+"\n") {
			t.Errorf("running build: code %d, err %v, output:\n%s", code, err, out)
		}
	})

	t.Run("a verb the checkout build rejects", func(t *testing.T) {
		repo, _ := checkoutClaims(t, "`gx tickets nosuch`.")
		out, _, code, err := runDelegated(t, cmdtest.ClaimDelegation("", nil), repo, "tickets", "lint-claims", "mine:epic")
		if err != nil || code != 1 || !strings.Contains(out, `miss: 07: gx tickets nosuch: no such command "nosuch"`) {
			t.Errorf("code %d, err %v, output:\n%s", code, err, out)
		}
	})

	t.Run("no quoted command builds nothing", func(t *testing.T) {
		repo, _ := checkoutClaims(t, "none")
		var built []string
		_, out := lint(t, cmdtest.ClaimDelegation("", &built), repo)
		if len(built) != 0 || strings.Contains(out, "judged by") {
			t.Errorf("built %d times, output:\n%s", len(built), out)
		}
	})

	failing := cmdtest.ClaimDelegation("", nil)
	failing.Build = func(_, _ string) error { return errors.New("boom\nat line 3") }
	for _, tc := range []struct {
		name, reason string
		del          *selfbuild.Delegation
	}{
		{"a failing build", "the checkout build failed: boom at line 3", failing},
		{"a build without the verb", "the checkout build could not answer: exit status 1: unknown command",
			cmdtest.ClaimDelegation("#!/bin/sh\necho unknown command >&2\nexit 1\n", nil)},
		{"a build that answers nonsense", "the checkout build could not answer: ",
			cmdtest.ClaimDelegation("#!/bin/sh\necho '{}'\n", nil)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, _ := checkoutClaims(t, "`gx tickets show` and `gx tickets nosuch`.")
			out, _, code, err := runDelegated(t, tc.del, repo, "tickets", "lint-claims", "mine:epic")
			if err != nil || code != 1 {
				t.Fatalf("code %d, err %v, want the miss only:\n%s", code, err, out)
			}
			for _, want := range []string{byRunning + tc.reason, "miss: 07: gx tickets nosuch"} {
				if !strings.Contains(out, want) {
					t.Errorf("output lacks %q:\n%s", want, out)
				}
			}
			if strings.Contains(out, "miss: 07: gx tickets show") {
				t.Errorf("the running tree knows `gx tickets show`:\n%s", out)
			}
		})
	}
}

func TestTicketsPublishAndAddBody_CheckoutCommandTree(t *testing.T) {
	const body = "# Fix\n\n## What to build\n\nRun `gx tickets newverb`.\n" +
		"\n## Test seams\n\nnone — covered elsewhere\n\n## Where to look\n\nnowhere\n"

	t.Run("publish", func(t *testing.T) {
		repo, _ := checkoutClaims(t, "none")
		dir := t.TempDir()
		testutil.WriteFile(t, dir, "a.md", body)
		testutil.WriteFile(t, dir, "manifest.yaml",
			"- slug: a\n  type: implement\n  expected_context_window: 40000\n  body: a.md\n")
		var built []string
		out, errOut, code, err := runDelegated(t, cmdtest.ClaimDelegation("", &built), repo,
			"tickets", "publish", "mine:e", "--manifest", filepath.Join(dir, "manifest.yaml"), "--dry-run")
		if err != nil || code != 0 || strings.Contains(out, "miss:") || len(built) != 1 {
			t.Errorf("code %d, err %v, built %d, stderr %q, output:\n%s", code, err, len(built), errOut, out)
		}
	})

	t.Run("add --body", func(t *testing.T) {
		repo, _ := checkoutClaims(t, "none")
		out, errOut, code, err := runDelegated(t, cmdtest.ClaimDelegation("", nil), repo,
			"tickets", "add", "mine:epic", "--slug", "fix", "--body", body)
		if err != nil || code != 0 || strings.Contains(errOut, "miss:") {
			t.Errorf("code %d, err %v, stderr %q, output:\n%s", code, err, errOut, out)
		}
	})

	t.Run("draft submit", func(t *testing.T) {
		repo, _ := checkoutClaims(t, "none")
		dir := t.TempDir()
		testutil.WriteFile(t, dir, "a.md", body+"\n## Acceptance criteria\n\n- [ ] it works\n")
		manifest := filepath.Join(dir, "manifest.yaml")
		testutil.WriteFile(t, dir, "manifest.yaml",
			"- slug: a\n  type: implement\n  expected_context_window: 40000\n  body: a.md\n")
		progress := ticketspec.Progress{Tickets: []ticketspec.TicketProgress{{Slug: "a", State: ticketspec.ProgressWaiting}}}
		if err := ticketspec.WriteProgress(manifest, progress); err != nil {
			t.Fatal(err)
		}
		var built []string
		out, errOut, code, err := runDelegated(t, cmdtest.ClaimDelegation("", &built), repo,
			"tickets", "draft", "submit", "mine:e", "a", "--manifest", manifest)
		const want = "lint-claims: quoted gx commands judged by the checkout's build\na: written\n"
		if err != nil || code != 0 || out != want || len(built) != 1 {
			t.Errorf("code %d, err %v, built %d, stderr %q, output:\n%s", code, err, len(built), errOut, out)
		}
	})
}

func TestClaimCommands(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, in, want string }{
		{"a known verb", `{"words":["tickets","show"],"flags":["--section"]}`, `{"problems":[]}`},
		{"an unknown verb", `{"words":["tickets","nosuch"]}`,
			`{"problems":[{"words":["tickets","nosuch"],"text":"no such command \"nosuch\""}]}`},
		{"an unknown flag", `{"words":["tickets","show"],"flags":["--nosuch"]}`,
			`{"problems":[{"words":["tickets","show"],"flag":"--nosuch","text":"no such flag --nosuch"}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var out bytes.Buffer
			d := Deps{Env: cmdbase.Env{Stdin: strings.NewReader(tc.in), Stdout: &out, Stderr: &bytes.Buffer{}}}
			if err := execute([]string{"claim-commands"}, d); err != nil {
				t.Fatal(err)
			}
			if got := strings.TrimSpace(out.String()); got != tc.want {
				t.Errorf("out = %s, want %s", got, tc.want)
			}
		})
	}
}
