package worktreeadd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
)

// rig is a fixture server with one project "p" over a temp repo.
type rig struct {
	h    *servertest.Harness
	repo string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	store := t.TempDir()
	repo := testutil.TempRepo(t)
	if err := os.MkdirAll(filepath.Join(store, "p"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := servertest.WriteProjectRepo(store, "p", repo, ""); err != nil {
		t.Fatal(err)
	}
	return &rig{h: servertest.StartWithStore(t, store), repo: repo}
}

// run runs `add args...` against client and returns stdout and the error.
func run(client *apiclient.Client, args ...string) (string, error) {
	var out bytes.Buffer
	cmd := New(cmdbase.Env{NewClient: func() (*apiclient.Client, error) { return client, nil }})
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func TestAdd_MakesTheFolderAndTheBranchAndPrintsThePathAsJSON(t *testing.T) {
	r := newRig(t)
	out, err := run(r.h.Client, "feat", "--project", "p", "--json")
	if err != nil {
		t.Fatalf("add = %v\n%s", err, out)
	}
	var res ops.WorktreeAddResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("decode %q: %v", out, err)
	}
	want := filepath.Join(r.repo, ".worktrees", "feat")
	gotPath, errGot := filepath.EvalSymlinks(res.Path)
	wantPath, errWant := filepath.EvalSymlinks(want)
	if errGot != nil || errWant != nil || gotPath != wantPath {
		t.Fatalf("path = %q (%v), want %s (%v)", res.Path, errGot, want, errWant)
	}
	if _, err := os.Stat(res.Path); err != nil {
		t.Errorf("worktree folder: %v", err)
	}
	if branch := testutil.GitOutput(t, res.Path, "branch", "--show-current"); strings.TrimSpace(branch) != "feat" {
		t.Errorf("branch = %q, want feat", branch)
	}
}

func TestAdd_ATakenNameRefusesWithWorktreeExistsAndChangesNothing(t *testing.T) {
	for name, setup := range map[string]func(t *testing.T, r *rig){
		"folder only": func(t *testing.T, r *rig) {
			if err := os.MkdirAll(filepath.Join(r.repo, ".worktrees", "taken"), 0o755); err != nil {
				t.Fatal(err)
			}
		},
		"branch only": func(t *testing.T, r *rig) { servertest.RunGitIn(t, r.repo, "branch", "taken") },
		"both": func(t *testing.T, r *rig) {
			servertest.RunGitIn(t, r.repo, "worktree", "add", "-b", "taken", filepath.Join(r.repo, ".worktrees", "taken"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			setup(t, r)
			before := testutil.GitOutput(t, r.repo, "branch", "--list")
			out, err := run(r.h.Client, "taken", "--project", "p", "--json")
			if err == nil || !strings.Contains(out, wire.ReasonSessionWorktreeExists) {
				t.Fatalf("add = %v\n%s; want a %s refusal", err, out, wire.ReasonSessionWorktreeExists)
			}
			if after := testutil.GitOutput(t, r.repo, "branch", "--list"); after != before {
				t.Errorf("branches changed: %q -> %q", before, after)
			}
		})
	}
}

func TestAdd_WithoutAProjectFailsAndMakesNothing(t *testing.T) {
	r := newRig(t)
	if out, err := run(r.h.Client, "feat"); err == nil || !strings.Contains(err.Error(), "--project") {
		t.Fatalf("add = %v\n%s; want a --project error", err, out)
	}
	if _, err := os.Stat(filepath.Join(r.repo, ".worktrees", "feat")); err == nil {
		t.Error("a worktree was made")
	}
}

func TestAdd_WithTheServerStoppedRefusesWithServerNotRunning(t *testing.T) {
	// A short relative path: a long temp path overflows the socket path limit.
	out, err := run(apiclient.New("none.sock"), "feat", "--project", "p", "--json")
	if err == nil || !strings.Contains(out, wire.ReasonServerNotRunning) {
		t.Fatalf("add = %v\n%s; want %s", err, out, wire.ReasonServerNotRunning)
	}
}
