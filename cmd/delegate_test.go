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
)

// runDelegated runs gx with a delegation and stdin, and returns stdout, stderr
// and the exit code. err is an error that carries no exit code.
func runDelegated(t *testing.T, del *selfbuild.Delegation, cwd string, args ...string) (out, errOut string, code int, err error) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	d := Deps{
		Env: cmdbase.Env{
			Stdin: strings.NewReader("from-stdin\n"), Stdout: &stdout, Stderr: &stderr,
			Getwd: func() (string, error) { return cwd, nil },
			Env:   cmdtest.EnvFor(t),
		},
		delegation: del,
	}
	err = execute(args, d)
	var ee *cmdbase.ExitError
	if errors.As(err, &ee) {
		return stdout.String(), stderr.String(), ee.Code, nil
	}
	return stdout.String(), stderr.String(), 0, err
}

func TestExecute_DelegatesToTheCheckoutBuild(t *testing.T) {
	repo := cmdtest.GxCheckout(t)
	for _, line := range []string{
		"check",
		"check --kind guards",
		"check --flag-of-a-newer-gx",
		"check --flag-of-a-newer-gx --help",
		"check extra-arg",
		"check help",
		"brief go-build ./...",
		"brief tool-of-a-newer-gx -h",
		"brief --flag-of-a-newer-gx",
		"brief -C . tool-of-a-newer-gx -run X",
		"brief -C. go-test",
		"brief health",
		"brief health --limit 2",
		"brief failures --flag-of-a-newer-gx",
		"brief -C . failures",
		"brief -C . health --help",
		"brief -C. failures --flag-of-a-newer-gx",
		"tickets mock check default/epic/01",
		"tickets mock check ticket.md --flag-of-a-newer-gx",
		"tk mock check ticket.md",
		"tickets mock repair ticket.md --mock m.html --state s --proof p",
		"tk mock repair ticket.md",
	} {
		t.Run(line, func(t *testing.T) {
			args := strings.Fields(line)

			out, errOut, code, err := runDelegated(t, cmdtest.FakeDelegation(args...), repo, args...)

			if err != nil || code != cmdtest.FakeCheckoutExit || !strings.Contains(out, "args="+line+"\n") {
				t.Errorf("exit = %d, err = %v, out = %q, stderr = %q, want the checkout build", code, err, out, errOut)
			}
			if n := strings.Count(out, "args="); n != 1 {
				t.Errorf("checkout build ran %d times, want once: %q", n, out)
			}
		})
	}
}

func TestExecute_StaysLocal(t *testing.T) {
	repo := cmdtest.GxCheckout(t)
	for _, line := range []string{
		"help check",
		"help brief",
		"__complete check --",
		"__complete brief go-",
		"completion bash",
		"check -h",
		"check --help",
		"check --kind guards --help",
		"brief",
		"brief -h",
		"brief --help",
		"brief -C",
		"brief -C .",
		"brief -C.",
		"brief -C . -C",
		"brief -C . -h",
		"brief -C . --help",
		"brief conflicts",
		"brief -C . conflicts",
		"brief -C. conflicts --check",
		"brief health --help",
		"brief failures -h",
		"version",
		"help tickets mock check",
		"tickets mock check -h",
		"tickets mock repair ticket.md --help",
		"tk mock check --help",
		"tickets mock",
		"tickets mock add ticket.md",
	} {
		t.Run(line, func(t *testing.T) {
			args := strings.Fields(line)
			del := cmdtest.FakeDelegation(args...)
			del.Build = func(string, string) error {
				t.Error("built the checkout")
				return errors.New("must not build")
			}

			// A local usage error is fine; only the build is at stake.
			_, errOut, _, _ := runDelegated(t, del, repo, args...)

			if strings.Contains(errOut, "may be stale") {
				t.Errorf("stderr = %q, want no build", errOut)
			}
		})
	}
}

func TestExecute_CheckoutBuildGetsStdinStderrCwdAndPath(t *testing.T) {
	repo := cmdtest.GxCheckout(t)
	testutil.Mkdir(t, filepath.Join(repo, ".gx"))
	// A config this gx cannot read: delegation happens before it is parsed.
	testutil.WriteFile(t, repo, ".gx/checks.json", `{"newkind":"x"}`)
	sub := filepath.Join(repo, ".gx")
	real, err := filepath.EvalSymlinks(sub)
	if err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{{"check", "--kind", "guards"}, {"check", "--flag-of-a-newer-gx"}} {
		out, errOut, code, err := runDelegated(t, cmdtest.FakeDelegation(args...), sub, args...)

		if err != nil || code != cmdtest.FakeCheckoutExit {
			t.Fatalf("exit = %d, want %d, err = %v\n%s%s", code, cmdtest.FakeCheckoutExit, err, out, errOut)
		}
		lines := map[string]string{}
		for _, l := range strings.Split(out, "\n") {
			k, v, _ := strings.Cut(l, "=")
			lines[k] = v
		}
		if lines["args"] != strings.Join(args, " ") || lines["cwd"] != real {
			t.Errorf("args = %q, cwd = %q, want %q in %q", lines["args"], lines["cwd"], args, real)
		}
		if lines["path0"] == "" || lines["path0"] != lines["self"] {
			t.Errorf("first PATH dir = %q, want the binary's %q", lines["path0"], lines["self"])
		}
		if !strings.Contains(out, "from-stdin") || errOut != "to-stderr\n" {
			t.Errorf("stdin/stderr not passed through: out = %q, err = %q", out, errOut)
		}
	}
}

func TestExecute_OtherRepoBuildsNothing(t *testing.T) {
	repo := testutil.TempRepo(t)
	testutil.Mkdir(t, filepath.Join(repo, ".gx"))
	testutil.WriteFile(t, repo, ".gx/checks.json", `{"lint":"true"}`)
	testutil.CommitAll(t, repo, "checks")
	del := cmdtest.FakeDelegation("check", "--full")
	del.Build = func(string, string) error {
		t.Error("build ran outside a gx checkout")
		return nil
	}

	out, errOut, code, err := runDelegated(t, del, repo, "check", "--full")

	if err != nil || code != 0 || errOut != "" {
		t.Fatalf("exit = %d, err = %v, stderr = %q\n%s", code, err, errOut, out)
	}
}

func TestExecute_BrokenCheckoutStillRunsGoBuildAndConflicts(t *testing.T) {
	repo := cmdtest.GxCheckout(t)
	testutil.WriteFile(t, repo, "broken.go", "package broken\n\nfunc f() { missing() }\n")
	builds := 0
	del := cmdtest.FakeDelegation("brief")
	del.Build = func(string, string) error {
		builds++
		return errors.New("does not compile")
	}

	out, errOut, code, err := runDelegated(t, del, repo, "brief", "go-build", "./...")
	if err != nil || code != 1 || !strings.Contains(out, "broken.go") {
		t.Errorf("go-build: exit = %d, err = %v, out = %q, want the compile error", code, err, out)
	}
	if strings.Count(errOut, "may be stale") != 1 || strings.Count(errOut, "\n") != 1 {
		t.Errorf("stderr = %q, want one stale line", errOut)
	}

	builds = 0
	out, errOut, code, err = runDelegated(t, del, repo, "brief", "conflicts")
	if err != nil || code != 0 || errOut != "" || builds != 0 {
		t.Errorf("conflicts: exit = %d, err = %v, builds = %d, out = %q, stderr = %q, want no build", code, err, builds, out, errOut)
	}
}

func TestExecute_CheckBadFlagIsAUsageErrorWhenNothingDelegates(t *testing.T) {
	repo := testutil.TempRepo(t)

	out, _, code, err := runDelegated(t, cmdtest.FakeDelegation("check"), repo, "check", "--flag-of-a-newer-gx")

	if err != nil || code != 2 || !strings.Contains(out, "check: unknown flag") {
		t.Errorf("exit = %d, err = %v, out = %q, want the usage error", code, err, out)
	}
}
