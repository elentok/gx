package designflows

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	initiativespec "github.com/elentok/gx/testutil/gxfixture/spec/initiative"
)

const promoteAddr = project + ":" + spec.PromoteMap

// liveDesignSession returns the one live design session on the map at addr.
func (r *running) liveDesignSession(t *testing.T, addr string) wire.SessionInfo {
	t.Helper()
	var list, live []wire.SessionInfo
	if err := json.Unmarshal([]byte(r.Gx(t, "agents", "list", "--json")), &list); err != nil {
		t.Fatal(err)
	}
	for _, si := range list {
		if si.FlowKey == addr && si.Flow == "design" && si.Status.State != wire.SessionExited {
			live = append(live, si)
		}
	}
	if len(live) != 1 {
		t.Fatalf("live design sessions on %s = %+v, want one; all %+v", addr, live, list)
	}
	return live[0]
}

func checkPromoteScenario(t *testing.T, name, addr string) {
	t.Helper()
	r := start(t, name)
	defer r.Stop(t)
	r.liveDesignSession(t, addr)
}

// Large: promoting a milestone could leave no live design session on the new initiative, which only the real server and agent show.
func TestPromoteScenario_Milestone(t *testing.T) {
	t.Parallel()
	checkPromoteScenario(t, "promote-milestone", project+":"+initiativespec.InitiativeDesign1)
}

// Large: a promote started from the web could leave the map without a live design session, which only the real server and agent show.
func TestPromoteScenario_Web(t *testing.T) {
	t.Parallel()
	checkPromoteScenario(t, "promote-web", promoteAddr)
}

// Large: the fork hooks could be missing or the promoted images unlisted or absent on disk, which only a live promote shows.
func TestPromoteScenario_Hooks(t *testing.T) {
	t.Parallel()
	r := start(t, "promote-hooks")
	defer r.Stop(t)
	r.liveDesignSession(t, promoteAddr)
	if r.ForkHookDir == "" {
		t.Error("no fork_hook_dir in the fixture JSON")
	}
	r.checkListedImages(t, spec.PromoteMap)
}

// checkListedImages checks that the epic lists two images and both exist.
func (r *running) checkListedImages(t *testing.T, epic string) {
	t.Helper()
	dir := filepath.Join(r.Root(), "data", "gx", "tickets", project, epic)
	body, err := os.ReadFile(filepath.Join(dir, "ticket.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, list, _ := strings.Cut(string(body), "Images:\n")
	found := 0
	for line := range strings.Lines(list) {
		path := strings.TrimSpace(line)
		if !strings.HasSuffix(path, ".png") {
			break
		}
		if _, err := os.Stat(path); err != nil {
			t.Error(err)
		}
		found++
	}
	if found != 2 {
		t.Errorf("listed images = %d, want 2:\n%s", found, body)
	}
}

// checkFullPromoteScenario checks the worktree, images and workspace a promote
// carries over or discards.
func (r *running) checkFullPromoteScenario(t *testing.T) {
	t.Helper()
	si := r.liveDesignSession(t, promoteAddr)
	git := func(dir string, args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return strings.TrimSpace(string(out))
	}
	trunk := git(r.Repo(), "rev-parse", "HEAD")
	if got := git(si.Dir, "rev-list", "--count", trunk+"..HEAD"); got != "1" {
		t.Errorf("commits ahead of trunk = %s, want 1", got)
	}
	if got := git(si.Dir, "status", "--porcelain", "--untracked-files=all"); !strings.Contains(got, spec.PromoteUncommittedFile) {
		t.Errorf("status = %q, want %s uncommitted", got, spec.PromoteUncommittedFile)
	}
	r.checkListedImages(t, spec.PromoteMap)
	// The map is the one member this scenario moves.
	ws := r.Snapshot(t).Workspaces
	if !slices.ContainsFunc(ws, func(w wire.Workspace) bool { return w.Name == spec.PromoteWorkspace && w.Members == 1 }) {
		t.Errorf("workspaces = %+v, want the map in %q", ws, spec.PromoteWorkspace)
	}
}

// Large: the prompt's headings could be counted as charted work and make a real promote fail, which only a live claude agent shows.
func TestPromoteScenario_Claude(t *testing.T) {
	t.Parallel()
	r := start(t, "promote-claude")
	defer r.Stop(t)
	r.checkFullPromoteScenario(t)
	// Exit 0 proves the prompt's headings do not count as charted.
	r.Gx(t, "designs", "promote", promoteAddr, "--findings", "It spans several designs.")
}

// Large: the promoted session could start on the wrong harness, which only a live promote with a real codex agent shows.
func TestPromoteScenario_Codex(t *testing.T) {
	t.Parallel()
	r := start(t, "promote-codex")
	defer r.Stop(t)
	r.checkFullPromoteScenario(t)
	if got := r.liveDesignSession(t, promoteAddr).Harness; got != "codex" {
		t.Errorf("harness = %q, want codex", got)
	}
}

// Large: a promote with no agent available could claim success while the session never started, which only the live server and CLI show.
func TestPromoteScenario_NoAgent(t *testing.T) {
	t.Parallel()
	r := startWith(t, "promote-no-agent", nil, "--hide-codex")
	defer r.Stop(t)
	r.liveDesignSession(t, promoteAddr)
	out, err := r.TryGx(t, "designs", "promote", promoteAddr, "--findings", "It spans several designs.")
	if err == nil || !strings.Contains(out, "is now an Initiative but its session did not start") {
		t.Errorf("promote: err %v, output %q", err, out)
	}
}

func TestPromoteScenario_InitiativeImages(t *testing.T) {
	t.Parallel()
	r := start(t, "initiative-images")
	defer r.Stop(t)
	r.checkListedImages(t, initiativespec.InitiativeSlug)
}
