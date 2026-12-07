package webflows

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
)

func TestSplitDesign(t *testing.T) {
	t.Parallel()
	r := start(t, "split-design")
	defer r.Stop(t)
	// r.Env has no PATH, and draft shells out to git.
	env := append(slices.Clone(r.Env), "PATH="+os.Getenv("PATH"), "GXF_GX="+fixturetest.GxBin)
	run := func(dir, name string, args ...string) string {
		t.Helper()
		cmd := exec.Command(name, args...)
		cmd.Dir, cmd.Env = dir, env
		out, err := cmd.Output()
		if err != nil {
			stderr := ""
			if exit, ok := err.(*exec.ExitError); ok {
				stderr = string(exit.Stderr)
			}
			t.Fatalf("%s %v: %v\n%s%s", filepath.Base(name), args, err, out, stderr)
		}
		return string(out)
	}

	var worktree struct{ Path string }
	if err := json.Unmarshal([]byte(run(r.Repo(), fixturetest.GxBin, "designs", "worktree", "demo:big", "--json")), &worktree); err != nil {
		t.Fatal(err)
	}
	shipped := filepath.Join(r.Root(), "split-design")
	draft := func(plan string) string {
		t.Helper()
		return run(worktree.Path, fixturetest.GxBin, "tickets", "draft", "demo:big-impl", "--plan", filepath.Join(shipped, plan))
	}

	out := draft("big-plan.yaml")
	for _, want := range []string{
		"slice 1: big-impl-1: Read the list: 15 tickets",
		"slice 2: big-impl-2: Change the list: 15 tickets",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("draft of the big plan misses %q:\n%s", want, out)
		}
	}
	// verify-plan refuses a story of another Slice.
	for slice, stories := range map[string][]string{"big-impl-1": {"1", "2"}, "big-impl-2": {"3", "4"}} {
		plan := "stories:\n"
		for _, story := range stories {
			plan += "  - {story: \"" + story + "\", cli_checks: 1}\n"
		}
		verify := filepath.Join(t.TempDir(), "verify.yaml")
		if err := os.WriteFile(verify, []byte(plan), 0o644); err != nil {
			t.Fatal(err)
		}
		run(worktree.Path, fixturetest.GxBin, "tickets", "verify-plan", "demo:"+slice, "--plan", verify)
	}

	draft("small-plan.yaml")
	out = run(worktree.Path, "sh", filepath.Join(shipped, "hand-in.sh"))
	for _, slug := range []string{"small-01", "small-02", "small-03"} {
		if !strings.Contains(out, slug+": written") {
			t.Errorf("hand-in did not report %s written:\n%s", slug, out)
		}
	}
}
