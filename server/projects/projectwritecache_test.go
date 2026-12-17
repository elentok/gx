package projects_test

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
)

// Each real change reaches the event stream; a refused or existing add does not
// publish (that half is pinned at the Registry, where no later event is needed
// to prove an absence).
func TestProjectWritePublishesProjectsChanged(t *testing.T) {
	t.Parallel()
	h := servertest.Start(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs, err := h.Client.Events(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if added, err := h.Client.Reads.AddProject(ctx, ops.AddProjectRequest{Path: t.TempDir(), Name: "fresh", VCS: config.VCSNone}); err != nil || added.Refused {
		t.Fatalf("add = %+v, %v", added, err)
	}
	servertest.WaitForEvent(ctx, t, evs, wire.EventProjectsChanged, "")
	if moved, err := h.Client.Reads.SetProjectPath(ctx, wire.ProjectRequest{Name: "fresh", Path: testutil.TempRepo(t)}); err != nil || moved.Refused {
		t.Fatalf("set path = %+v, %v", moved, err)
	}
	servertest.WaitForEvent(ctx, t, evs, wire.EventProjectsChanged, "")
	if removed, err := h.Client.Reads.RemoveProject(ctx, wire.ProjectRequest{Name: "fresh"}); err != nil || removed.Refused {
		t.Fatalf("remove = %+v, %v", removed, err)
	}
	servertest.WaitForEvent(ctx, t, evs, wire.EventProjectsChanged, "")
}

// The cached epic card list must not hide a project added after it was built.
func TestEpicListShowsAProjectRightAfterAdd(t *testing.T) {
	t.Parallel()
	h, base := rigs.StartEpicDetail(t, func(string) {})
	code, body := servertest.WebDo(t, h, http.MethodGet, base+"/v1/epics")
	if slices.Contains(rigs.GetEpicList(t, code, body).Projects, "fresh") {
		t.Fatal("project listed before the add")
	}
	if res, err := h.Client.Reads.AddProject(t.Context(), ops.AddProjectRequest{Path: t.TempDir(), Name: "fresh", VCS: config.VCSNone}); err != nil || res.Refused {
		t.Fatalf("add = %+v, %v", res, err)
	}
	code, body = servertest.WebDo(t, h, http.MethodGet, base+"/v1/epics")
	if got := rigs.GetEpicList(t, code, body).Projects; !slices.Contains(got, "fresh") {
		t.Errorf("projects = %v, want fresh listed right after the add", got)
	}
}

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
