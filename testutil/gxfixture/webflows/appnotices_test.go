package webflows

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/claudelogin"
	"github.com/elentok/gx/skills"
)

const sampleSkillsProblem = "permission denied: ~/.claude/skills/gx-design"

// assertOnlyNotices checks the app notice fields: the wanted ones and no other.
func assertOnlyNotices(t *testing.T, snap wire.Snapshot, nodeMissing bool, skillsProblem string, failedProjects ...string) {
	t.Helper()
	if snap.NodeMissing != nodeMissing {
		t.Errorf("node_missing = %v, want %v", snap.NodeMissing, nodeMissing)
	}
	if snap.SkillsInstallProblem != skillsProblem {
		t.Errorf("skills_install_problem = %q, want %q", snap.SkillsInstallProblem, skillsProblem)
	}
	var got []string
	for _, f := range snap.MigrationFailures {
		got = append(got, f.Project)
	}
	if !slices.Equal(got, failedProjects) {
		t.Errorf("migration_failures = %+v, want projects %v", snap.MigrationFailures, failedProjects)
	}
}

// appNotices starts the shape and returns it with the snapshot taken once the
// start-up migration has ended.
func appNotices(t *testing.T, shape string) (*running, wire.Snapshot) {
	t.Helper()
	r := startWith(t, "app-notices", nil, "--shape", shape)
	snap := r.waitSnapshot(t, r.Web(t), "the end of the migration run", func(s wire.Snapshot) bool { return !s.Migrating })
	return r, snap
}

func TestAppNotices_NodeMissingShape(t *testing.T) {
	t.Parallel()
	_, snap := appNotices(t, "node-missing")
	assertOnlyNotices(t, snap, true, "")
}

func TestAppNotices_SkillsProblemShapeFollowsTheRecord(t *testing.T) {
	t.Parallel()
	r, snap := appNotices(t, "skills-problem")
	assertOnlyNotices(t, snap, false, sampleSkillsProblem)

	if err := skills.WriteProblem(skills.StatusPath(r.StateDir), "another problem"); err != nil {
		t.Fatal(err)
	}
	var changed wire.Snapshot
	r.Web(t).Get(t, "/v1/snapshot", &changed)
	assertOnlyNotices(t, changed, false, "another problem")
}

func TestAppNotices_FailedMigrationShapeBlocksGx(t *testing.T) {
	t.Parallel()
	_, snap := appNotices(t, "failed-migration")
	assertOnlyNotices(t, snap, false, "", "gx")
}

func TestAppNotices_NewVersionShapeFollowsTheBuildFile(t *testing.T) {
	t.Parallel()
	r, snap := appNotices(t, "new-version")
	assertOnlyNotices(t, snap, false, "")
	real := snap.Build
	waitEvent := r.eventsSince(t, snap.Seq)
	web := r.Web(t)

	for _, step := range []struct{ write, want string }{
		{"fixture-next\n", "fixture-next"},
		{"", real},
	} {
		if err := os.WriteFile(filepath.Join(r.AppNoticesDir, "build"), []byte(step.write), 0o644); err != nil {
			t.Fatal(err)
		}
		var got wire.Snapshot
		web.Get(t, "/v1/snapshot", &got)
		if got.Build != step.want {
			t.Fatalf("build after writing %q = %q, want %q", step.write, got.Build, step.want)
		}
		waitEvent("snapshot-build-changed")
	}
}

func TestAppNotices_StackedShapeIsLoggedOutWithALowDisk(t *testing.T) {
	t.Parallel()
	r, snap := appNotices(t, "stacked")
	// No poll: the logout must hold when the fixture prints its output.
	if snap.ClaudeLogin == nil || snap.ClaudeLogin.State != claudelogin.ClaudeLoginStateLoggedOut {
		t.Errorf("claude_login = %+v, want logged out", snap.ClaudeLogin)
	}
	web := r.Web(t)
	snap = r.waitSnapshot(t, web, "the low disk", func(s wire.Snapshot) bool { return len(s.Disks) > 0 })
	if len(snap.Disks) != 1 || snap.Disks[0].Held {
		t.Errorf("disks = %+v, want one low disk that holds nothing", snap.Disks)
	}
	assertOnlyNotices(t, snap, false, "")

	if err := os.WriteFile(filepath.Join(r.AppNoticesDir, "build"), []byte("fixture-next\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var newer wire.Snapshot
	web.Get(t, "/v1/snapshot", &newer)
	if newer.Build != "fixture-next" {
		t.Errorf("build = %q, want fixture-next", newer.Build)
	}
}

// eventsSince opens the event stream after seq and returns a wait for the next
// event of a type.
func (r *running) eventsSince(t *testing.T, seq uint64) func(typ string) {
	t.Helper()
	u, err := url.Parse(r.WebURL)
	if err != nil {
		t.Fatal(err)
	}
	target := fmt.Sprintf("%s://%s/v1/events?since=%d", u.Scheme, u.Host, seq)
	ctx, cancel := context.WithTimeout(t.Context(), r.BudgetLeft())
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := r.WebClient(t, true).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: %d", target, resp.StatusCode)
	}
	lines := bufio.NewScanner(resp.Body)
	return func(typ string) {
		t.Helper()
		for lines.Scan() {
			if lines.Text() == "event: "+typ {
				return
			}
		}
		t.Fatalf("never saw the %s event: %v", typ, lines.Err())
	}
}
