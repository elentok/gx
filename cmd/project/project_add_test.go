package project

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
)

func TestProjectAdd_RegistersAndListsAndRefuses(t *testing.T) {
	t.Parallel()
	h := servertest.Start(t)
	ctx := context.Background()
	repo := testutil.TempRepo(t)
	notRepo := t.TempDir()

	add := func(req ops.AddProjectRequest) (string, error) {
		var out bytes.Buffer
		err := runProjectAdd(ctx, h.Client, Deps{}, &out, false, req)
		return out.String(), err
	}

	out, err := add(ops.AddProjectRequest{Path: repo})
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Base(repo)
	if want := "added project " + name + "\n"; !strings.HasPrefix(out, want) {
		t.Errorf("add output = %q, want prefix %q", out, want)
	}

	pf, err := config.ReadProjectFile(filepath.Join(h.TicketStore, name))
	if err != nil || pf.Repo == nil {
		t.Fatalf("project.json = %+v, %v", pf, err)
	}

	list, err := h.Client.Reads.Projects(ctx)
	if err != nil || len(list) != 2 || !slices.ContainsFunc(list, func(p wire.ProjectInfo) bool { return p.Name == name }) {
		t.Fatalf("list = %+v, %v", list, err)
	}

	// Re-adding the same path (even under another name) names the existing project.
	out, err = add(ops.AddProjectRequest{Path: repo, Name: "other"})
	if err != nil || !strings.Contains(out, "already registered as project "+name) {
		t.Errorf("re-add = %q, %v", out, err)
	}

	for _, tc := range []struct {
		desc, reason string
		req          ops.AddProjectRequest
	}{
		{"scratch reserved", ops.ProjectRefusedReservedName, ops.AddProjectRequest{Path: notRepo, Name: "scratch", VCS: "none"}},
		{"duplicate name", ops.ProjectRefusedNameTaken, ops.AddProjectRequest{Path: notRepo, Name: name, VCS: "none"}},
		{"non-repo", ops.ProjectRefusedNotRepo, ops.AddProjectRequest{Path: notRepo}},
		{"bad name", ops.ProjectRefusedBadName, ops.AddProjectRequest{Path: notRepo, Name: "a/b", VCS: "none"}},
	} {
		if _, err := add(tc.req); err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Errorf("%s: err = %v, want reason %s", tc.desc, err, tc.reason)
		}
	}

	// A non-repo registers with --vcs none.
	if _, err := add(ops.AddProjectRequest{Path: notRepo, Name: "loose", VCS: "none"}); err != nil {
		t.Errorf("vcs none: %v", err)
	}
}

func TestProjectAdd_DefaultNameIsDirHoldingBare(t *testing.T) {
	h := servertest.Start(t)
	bare := testutil.TempDotBareRepoWithWorktrees(t)
	var out bytes.Buffer
	if err := runProjectAdd(context.Background(), h.Client, Deps{}, &out, false, ops.AddProjectRequest{Path: bare}); err != nil {
		t.Fatal(err)
	}
	want := filepath.Base(bare)
	if _, err := os.Stat(filepath.Join(h.TicketStore, want, config.ProjectFileName)); err != nil {
		t.Errorf("project %q not registered: %v (output %q)", want, err, out.String())
	}
}

func TestProjectAdd_TildeHintsAndPathKinds(t *testing.T) {
	h := servertest.Start(t)
	ctx := context.Background()
	add := func(req ops.AddProjectRequest) (string, error) {
		var out bytes.Buffer
		err := runProjectAdd(ctx, h.Client, Deps{}, &out, false, req)
		return out.String(), err
	}

	home := h.Env("HOME")
	if err := os.MkdirAll(filepath.Join(home, "code", "plain"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(testutil.TempRepo(t), filepath.Join(home, "code", "app")); err != nil {
		t.Fatal(err)
	}
	if _, err := add(ops.AddProjectRequest{Path: "~/code/app"}); err != nil {
		t.Fatal(err)
	}
	if out, err := add(ops.AddProjectRequest{Path: "~/code/app"}); err != nil || !strings.Contains(out, "already registered as project app") {
		t.Errorf("second add = %q, %v", out, err)
	}
	_, err := add(ops.AddProjectRequest{Path: "~/code/plain"})
	if err == nil || !strings.Contains(err.Error(), "refused (not-a-repo)") || !strings.Contains(err.Error(), "--vcs none") {
		t.Errorf("non-repo err = %v, want not-a-repo with the --vcs none hint", err)
	}

	// A path outside home, a vcs-none dir and a worktree register as before.
	if _, err := add(ops.AddProjectRequest{Path: testutil.TempRepo(t), Name: "outside"}); err != nil {
		t.Errorf("outside home: %v", err)
	}
	if _, err := add(ops.AddProjectRequest{Path: t.TempDir(), Name: "loose2", VCS: "none"}); err != nil {
		t.Errorf("vcs none: %v", err)
	}
	_, wt := testutil.TempRepoWithLinkedWorktree(t, "feat")
	if _, err := add(ops.AddProjectRequest{Path: wt, Name: "viawt"}); err != nil {
		t.Errorf("worktree: %v", err)
	}
}

func TestProjectList_MarksBuiltIn(t *testing.T) {
	t.Parallel()
	h := servertest.Start(t)
	ctx := context.Background()
	res, err := h.Client.Reads.AddProject(ctx, ops.AddProjectRequest{Path: testutil.TempRepo(t), Name: "gx"})
	if err != nil || res.Refused {
		t.Fatalf("add git gx = %+v, %v", res, err)
	}
	list, err := h.Client.Reads.Projects(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, p := range list {
		got[p.Name] = p.BuiltIn
	}
	if !got["scratch"] || got["gx"] {
		t.Errorf("built_in = %v, want scratch true and a git project named gx false", got)
	}
	var out bytes.Buffer
	if err := printProjects(&out, list); err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(strings.TrimSpace(out.String()), "\n") {
		if strings.Contains(line, "(built-in)") != strings.HasPrefix(line, "scratch\t") {
			t.Errorf("list line %q: built-in mark wrong", line)
		}
	}
}
