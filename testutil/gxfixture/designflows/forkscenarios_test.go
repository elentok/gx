package designflows

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

// Large: sessions could land in the wrong fork workspace placement once the live server lists and places them, which a smaller test cannot see.
func TestForkScenarios_SourceHoldsAChatACodexChatAndADesignInForkWs(t *testing.T) {
	t.Parallel()
	r := start(t, "fork-source")
	defer r.Stop(t)
	var sessions []wire.SessionInfo
	if err := json.Unmarshal([]byte(r.Gx(t, "agents", "list", "--json")), &sessions); err != nil {
		t.Fatal(err)
	}
	placed := map[string]wire.SessionPlacement{}
	for _, p := range r.Snapshot(t).Placements {
		placed[p.Session] = p
	}
	var claude, codex, design int
	for _, si := range sessions {
		p := placed[si.ID]
		switch {
		case p.Kind == wire.PlacementEpic && strings.HasSuffix(p.Epic, ":fork-design"):
			design++
		case p.Workspace != spec.WorkspaceFork:
		case si.Harness == "codex":
			codex++
		default:
			claude++
		}
	}
	// A Design's workspace is its map's membership, not its session's placement.
	members, err := os.ReadFile(filepath.Join(r.StateDir, "workspaces.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(members), "fork-design") {
		t.Errorf("workspaces.json has no fork-design member:\n%s", members)
	}
	if claude != 1 || codex != 1 || design != 1 {
		t.Errorf("fork-ws holds claude %d, codex %d, design %d sessions, want one each; sessions %+v placements %+v",
			claude, codex, design, sessions, placed)
	}
}

// Large: the command lists of a real feature worktree could come back degraded or mixed up with the default list, which only the live server shows.
func TestForkScenarios_ChatDraftServesCommandLists(t *testing.T) {
	t.Parallel()
	r := start(t, "chat-draft")
	defer r.Stop(t)
	if r.FeatureWorktree == "" {
		t.Fatal("no feature_worktree in the fixture JSON")
	}
	list := func(dir string, args ...string) []string {
		t.Helper()
		names, degraded := r.commandNames(t, append([]string{"--project", "demo", "--dir", dir}, args...)...)
		if degraded {
			t.Errorf("list of %s %v is degraded", dir, args)
		}
		return names
	}

	root := r.Repo()
	if got := list(root, "--harness", "codex", "--kind", "$"); !slices.Contains(got, "review-skill") {
		t.Errorf("Codex $ list %v misses review-skill", got)
	}
	if got := list(r.FeatureWorktree); !slices.Contains(got, spec.FeatureSkill) {
		t.Errorf("feature list %v misses %s", got, spec.FeatureSkill)
	}
	if got := list(root, "--harness", "codex"); !slices.Contains(got, "status") || slices.Contains(got, "html-skill") {
		t.Errorf("Codex / list %v, want status and no html-skill", got)
	}
	got := list(root)
	if !slices.Contains(got, "html-skill") || slices.Contains(got, spec.FeatureSkill) {
		t.Errorf("default list %v, want html-skill and no %s", got, spec.FeatureSkill)
	}
}

// Large: chat drafts could lose their harness, model, effort or folder on the way through the live server to the web, which a smaller test cannot see.
func TestForkScenarios_ChatDraftHoldsThreeDraftsInForkWs(t *testing.T) {
	t.Parallel()
	r := start(t, "chat-draft")
	defer r.Stop(t)
	web := r.Web(t)
	// name|harness|model|effort|folder|brief
	want := map[string]string{
		"claude-draft":   "claude|opus|max|source|" + spec.BriefForkClaude,
		"codex-draft":    "codex|gpt-5.5-codex|high|source|" + spec.BriefForkCodex,
		"worktree-draft": "claude|opus|max|worktree|" + spec.BriefForkWorktree,
	}
	rows := r.Snapshot(t).ChatDrafts
	if len(rows) != len(want) {
		t.Fatalf("chat draft rows = %+v, want %d", rows, len(want))
	}
	for _, row := range rows {
		if row.Workspace != spec.WorkspaceFork {
			t.Errorf("row %+v: workspace = %q, want %q", row, row.Workspace, spec.WorkspaceFork)
		}
		var read ops.ChatDraftResult
		if err := json.Unmarshal([]byte(postRaw(t, web, "/v1/agents/drafts/read", ops.ChatDraftReadRequest{ID: row.ID})), &read); err != nil || read.Draft == nil {
			t.Fatalf("read %s: %v %+v", row.ID, err, read)
		}
		d := read.Draft
		got := d.Harness + "|" + d.Model + "|" + d.Effort + "|" + d.Folder + "|" + d.Brief
		if got != want[d.Name] {
			t.Errorf("draft %q = %q, want %q", d.Name, got, want[d.Name])
		}
	}
}
