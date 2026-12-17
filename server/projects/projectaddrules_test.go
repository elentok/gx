package projects_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
)

func TestExpandHome(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ in, home, want string }{
		{"~", "/h", "/h"},
		{"~/x", "/h", "/h/x"},
		{"~other", "/h", "~other"},
		{"~other/x", "/h", "~other/x"},
		{"/abs", "/h", "/abs"},
		{"rel/path", "/h", "rel/path"},
		{"~/x", "", "~/x"},
	} {
		if got := projects.ExpandHome(tc.in, tc.home); got != tc.want {
			t.Errorf("ExpandHome(%q, %q) = %q, want %q", tc.in, tc.home, got, tc.want)
		}
	}
}

func TestProjectAdd_TildeExpandsAndRelativeIsRefused(t *testing.T) {
	t.Parallel()
	h := servertest.Start(t)
	ctx := context.Background()
	app := filepath.Join(h.Env("HOME"), "code", "app")
	if err := os.MkdirAll(filepath.Dir(app), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(testutil.TempRepo(t), app); err != nil {
		t.Fatal(err)
	}

	res, err := h.Client.Reads.AddProject(ctx, ops.AddProjectRequest{Path: "code/app"})
	if err != nil || !res.Refused || res.Reason != ops.AddRefusedRelativePath {
		t.Fatalf("relative add = %+v, %v; want refused relative-path", res, err)
	}
	res, err = h.Client.Reads.AddProject(ctx, ops.AddProjectRequest{Path: "~/code/app"})
	if err != nil || res.Refused || res.Name != "app" || res.Existing {
		t.Fatalf("tilde add = %+v, %v; want registered as app", res, err)
	}
	res, err = h.Client.Reads.AddProject(ctx, ops.AddProjectRequest{Path: "~/code/app"})
	if err != nil || !res.Existing || res.Name != "app" {
		t.Fatalf("second add = %+v, %v; want existing app", res, err)
	}
}

func TestProjectAdd_RefusalMessagesAreNeutral(t *testing.T) {
	t.Parallel()
	h := servertest.Start(t)
	ctx := context.Background()
	add := func(req ops.AddProjectRequest) ops.AddProjectResult {
		t.Helper()
		res, err := h.Client.Reads.AddProject(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	neutral := func(res ops.AddProjectResult, reason string) {
		t.Helper()
		if !res.Refused || res.Reason != reason {
			t.Fatalf("res = %+v, want refused %s", res, reason)
		}
		if strings.Contains(res.Message, "--vcs") || strings.Contains(res.Message, "gx project") {
			t.Errorf("%s message %q names a CLI verb or flag", reason, res.Message)
		}
	}

	neutral(add(ops.AddProjectRequest{Path: t.TempDir()}), ops.AddRefusedNotRepo)

	if res := add(ops.AddProjectRequest{Path: t.TempDir(), Name: "ob", VCS: config.VCSNone}); res.Refused {
		t.Fatalf("setup add = %+v", res)
	}
	res := add(ops.AddProjectRequest{Path: testutil.TempRepo(t), Name: "ob"})
	neutral(res, ops.AddRefusedNameTaken)
	if !res.TakenTicketOnly {
		t.Errorf("clash with a VCS-none project: TakenTicketOnly = false")
	}

	if res := add(ops.AddProjectRequest{Path: testutil.TempRepo(t), Name: "gitp"}); res.Refused {
		t.Fatalf("setup add = %+v", res)
	}
	res = add(ops.AddProjectRequest{Path: testutil.TempRepo(t), Name: "gitp"})
	neutral(res, ops.AddRefusedNameTaken)
	if res.TakenTicketOnly {
		t.Errorf("clash with a git project: TakenTicketOnly = true")
	}
}
