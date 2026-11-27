package projects_test

import (
	"context"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
)

// No step here rescans the index, so each list read must see the server's own
// write through the project cache.
func TestProjectWriteShowsAtOnce(t *testing.T) {
	t.Parallel()
	h := servertest.Start(t)
	ctx := context.Background()
	repoOf := func() (repo string, listed bool) {
		t.Helper()
		list, err := h.Client.Reads.Projects(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range list {
			if p.Name == "fresh" {
				return p.Repo, true
			}
		}
		return "", false
	}

	repoOf()
	added, err := h.Client.Reads.AddProject(ctx, ops.AddProjectRequest{Path: t.TempDir(), Name: "fresh", VCS: config.VCSNone})
	if err != nil || added.Refused {
		t.Fatalf("add = %+v, %v", added, err)
	}
	if got, _ := repoOf(); got != added.Repo {
		t.Fatalf("repo after add = %q, want %q", got, added.Repo)
	}

	moved, err := h.Client.Reads.SetProjectPath(ctx, wire.ProjectRequest{Name: "fresh", Path: testutil.TempRepo(t)})
	if err != nil || moved.Refused {
		t.Fatalf("set path = %+v, %v", moved, err)
	}
	if got, _ := repoOf(); got != moved.Repo {
		t.Fatalf("repo after set path = %q, want %q", got, moved.Repo)
	}

	removed, err := h.Client.Reads.RemoveProject(ctx, wire.ProjectRequest{Name: "fresh"})
	if err != nil || removed.Refused {
		t.Fatalf("remove = %+v, %v", removed, err)
	}
	if _, listed := repoOf(); listed {
		t.Fatal("project still listed after remove")
	}
}
