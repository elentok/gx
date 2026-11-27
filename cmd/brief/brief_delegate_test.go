package brief

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/selfbuild"
	"github.com/elentok/gx/testutil"
)

func runDelegatedBrief(t *testing.T, del *selfbuild.Delegation, cwd string, args ...string) (string, string, int) {
	t.Helper()
	var out, errOut bytes.Buffer
	env := cmdbase.Env{
		Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut,
		Getwd: func() (string, error) { return cwd, nil },
		Env:   cmdtest.EnvFor(t),
	}
	err := cmdtest.Run(t, env, append([]string{"brief"}, args...), New(Deps{Env: env, Delegation: del}))
	var ee *cmdbase.ExitError
	if errors.As(err, &ee) {
		return out.String(), errOut.String(), ee.Code
	}
	if err != nil {
		t.Fatalf("brief: %v", err)
	}
	return out.String(), errOut.String(), 0
}

func TestBrief_GxCheckoutRerunsTheBuiltBinary(t *testing.T) {
	repo := cmdtest.GxCheckout(t)
	for _, args := range [][]string{
		{"-C", ".", "tool-of-a-newer-gx", "-run", "X"},
		{"health", "--limit", "2"},
		{"-C", ".", "failures"},
		{"failures", "--flag-of-a-newer-gx"},
	} {
		full := append([]string{"brief"}, args...)
		out, errOut, code := runDelegatedBrief(t, cmdtest.FakeDelegation(full...), repo, args...)

		if code != cmdtest.FakeCheckoutExit || !strings.Contains(out, "args="+strings.Join(full, " ")+"\n") {
			t.Errorf("%v: exit = %d, out = %q, err = %q, want the checkout build", args, code, out, errOut)
		}
		if strings.Count(out, "args=") != 1 {
			t.Errorf("%v: ran more than once: %q", args, out)
		}
	}
}

func TestBrief_BrokenCheckoutStillRunsGoBuildAndConflicts(t *testing.T) {
	repo := cmdtest.GxCheckout(t)
	testutil.WriteFile(t, repo, "broken.go", "package broken\n\nfunc f() { missing() }\n")
	builds := 0
	del := cmdtest.FakeDelegation("brief")
	del.Build = func(string, string) error {
		builds++
		return errors.New("does not compile")
	}

	out, errOut, code := runDelegatedBrief(t, del, repo, "go-build", "./...")
	if code != 1 || !strings.Contains(out, "broken.go") {
		t.Errorf("go-build: exit = %d, out = %q, want the compile error", code, out)
	}
	if strings.Count(errOut, "may be stale") != 1 || strings.Count(errOut, "\n") != 1 {
		t.Errorf("stderr = %q, want one stale line", errOut)
	}

	builds = 0
	out, errOut, code = runDelegatedBrief(t, del, repo, "conflicts")
	if code != 0 || errOut != "" || builds != 0 {
		t.Errorf("conflicts: exit = %d, builds = %d, out = %q, err = %q, want no build", code, builds, out, errOut)
	}
}
