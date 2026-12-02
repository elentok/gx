package webflows

import (
	"slices"
	"testing"

	"github.com/elentok/gx/server/wire"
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
