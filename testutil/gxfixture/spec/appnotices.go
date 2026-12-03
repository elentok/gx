package spec

import (
	"path/filepath"

	"github.com/elentok/gx/server/servertest"
)

// AppNoticesShapes are the --shape names of the app-notices scenario; the first
// is the default.
var AppNoticesShapes = []string{"node-missing", "skills-problem", "failed-migration", "new-version", "stacked"}

// AppNoticesDir holds the build file of the new-version and stacked shapes, under
// the fixture root.
const AppNoticesDir = "app-notices"

// AppNoticesOutputDir is sc's build file directory under root; "" without one.
func AppNoticesOutputDir(root string, sc Scenario) string {
	if !sc.SnapshotBuildFile {
		return ""
	}
	return filepath.Join(root, AppNoticesDir)
}

// AppNoticesScenario is the app-notices scenario in the given shape: one small
// epic, and the state that raises that shape's app notices and no other.
func AppNoticesScenario(shape string) (Scenario, bool) {
	first := ticket{"01", "first", servertest.TicketOpts{}}
	sc := Scenario{Epics: []epic{{project, "notices-epic", []ticket{first}}}}
	switch shape {
	case "node-missing":
		sc.HiddenCommand = "node"
	case "skills-problem":
		// The record `gx server start` leaves; the server reads it on every snapshot.
		sc.Files = map[string]string{"state/gx/skills-install.json": `{"problem":"permission denied: ~/.claude/skills/gx-design"}`}
	case "failed-migration":
		// The schema rejects the bad status, so gx fails to migrate and demo does not.
		const failing = "gx"
		bad := ticket{"90", "bad", servertest.TicketOpts{Status: "bogus"}}
		sc.Epics = append(sc.Epics, epic{failing, "broken-epic", []ticket{first, bad}})
		sc.OwnRepos = []string{failing}
		sc.Queue = []string{failing + ":broken-epic"}
		sc.Migrate = true
	case "new-version":
		sc.useBuildFile()
	case "stacked":
		// Several notices at once: logged out, a low disk and a newer web build.
		// The build row needs a step after the page has loaded: write a name such
		// as `fixture-next` to <app_notices_dir>/build. The Offline row is not
		// here; the browser is set offline.
		sc.useBuildFile()
		sc.useFakeClaudeLogin(fakeClaudeLogin())
		sc.ClaudeLoginBlock = loggedOutBlock()
		sc.DiskLow = true
		// Below the warning threshold and above the one that holds tickets.
		sc.Files["disk/free"] = "15G\n"
	default:
		return Scenario{}, false
	}
	return sc, true
}

// useBuildFile makes the server report the build file's text as the web build
// while the file holds any.
func (sc *Scenario) useBuildFile() {
	const file = AppNoticesDir + "/build"
	sc.SnapshotBuildFile = true
	sc.Env = append(sc.Env, "GX_SNAPSHOT_BUILD_FILE="+RootToken+"/"+file)
	if sc.Files == nil {
		sc.Files = map[string]string{}
	}
	sc.Files[file] = ""
}
