package diff_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/git/rangediff"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/diffwire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
)

// worktreeRepo is a repo with a tracked a.txt and an ignore rule, plus a linked
// worktree on its own branch holding one commit, one uncommitted edit, one
// untracked file and one ignored file.
func worktreeRepo(t *testing.T, name string) (h *servertest.Harness, repo, wt, base string) {
	t.Helper()
	h, repo = start(t, map[string]string{"epic": ""})
	write(t, repo, ".gitignore", []byte("*.log\n"))
	commit(t, repo, "a.txt", "a\n", "add a")
	base = mustGit(t, repo, "rev-parse", "HEAD")
	wt = filepath.Join(t.TempDir(), name)
	mustGit(t, repo, "worktree", "add", "-q", "-b", name, wt)
	commit(t, wt, "committed.txt", "c\n", "committed")
	write(t, wt, "a.txt", []byte("a edited\n"))
	write(t, wt, "new.txt", []byte("n\n"))
	write(t, wt, "debug.log", []byte("x\n"))
	return h, repo, wt, base
}

func chatIn(t *testing.T, h *servertest.Harness, dir, fixOf string) string {
	t.Helper()
	res, err := h.Client.Sessions.Create(context.Background(), wire.CreateSessionRequest{
		Project: project, Dir: dir, Harness: string(agentfake.HarnessKind), FixOf: fixOf,
	})
	if err != nil || res.Session == nil {
		t.Fatalf("create = %+v, %v", res, err)
	}
	return res.Session.ID
}

func worktree(t *testing.T, h *servertest.Harness, target string) diffwire.DiffWorktree {
	t.Helper()
	got, err := h.Client.Reads.DiffWorktree(context.Background(), project, target)
	if err != nil {
		t.Fatalf("DiffWorktree(%q): %v", target, err)
	}
	return got
}

func statuses(t *testing.T, h *servertest.Harness, got diffwire.DiffWorktree) map[string]string {
	t.Helper()
	files, err := h.Client.Reads.DiffFiles(context.Background(), project, got.BaseSHA, got.SnapshotSHA, nil)
	if err != nil {
		t.Fatalf("DiffFiles: %v", err)
	}
	out := map[string]string{}
	for _, f := range files.Files {
		out[f.Path] = f.Status
	}
	return out
}

func assertSnapshot(t *testing.T, h *servertest.Harness, got diffwire.DiffWorktree, base, wt string) {
	t.Helper()
	if got.Reason != "" || got.BaseSHA != base || got.BaseLabel != "main@"+base[:7] ||
		got.HeadSHA != mustGit(t, wt, "rev-parse", "HEAD") || got.SnapshotSHA == "" || !got.Uncommitted {
		t.Fatalf("worktree = %+v, want base %s and an uncommitted snapshot", got, base)
	}
	files := statuses(t, h, got)
	if files["committed.txt"] == "" || files["a.txt"] == "" || files["new.txt"] != "A" {
		t.Errorf("files = %v, want committed, edited and added-untracked", files)
	}
	if _, ok := files["debug.log"]; ok {
		t.Errorf("files = %v, want the ignored file left out", files)
	}
}

func TestWorktreePlainChat(t *testing.T) {
	t.Parallel()
	h, _, wt, base := worktreeRepo(t, "feature")
	id := chatIn(t, h, wt, "")
	indexPath := filepath.Join(strings.TrimSpace(mustGit(t, wt, "rev-parse", "--absolute-git-dir")), "index")
	before, _ := os.ReadFile(indexPath)
	beforeStat, _ := os.Stat(indexPath)

	got := worktree(t, h, "chat:"+id)
	assertSnapshot(t, h, got, base, wt)
	if got.Branch != "feature" {
		t.Errorf("branch = %q, want feature", got.Branch)
	}

	after, _ := os.ReadFile(indexPath)
	afterStat, _ := os.Stat(indexPath)
	if sha256.Sum256(before) != sha256.Sum256(after) || !beforeStat.ModTime().Equal(afterStat.ModTime()) {
		t.Error("the worktree's index changed")
	}
	if _, err := os.Stat(indexPath + ".lock"); !os.IsNotExist(err) {
		t.Errorf("index.lock left behind (stat err %v)", err)
	}
}

func TestWorktreeFixAgentChat(t *testing.T) {
	t.Parallel()
	h, _, wt, base := worktreeRepo(t, "fixer")
	id := chatIn(t, h, wt, project)
	assertSnapshot(t, h, worktree(t, h, "chat:"+id), base, wt)
}

func TestWorktreeDesign(t *testing.T) {
	t.Parallel()
	h, repo := start(t, map[string]string{"epic": ""})
	if !h.Server.WaitSettled(10e9) {
		t.Fatal("startup did not settle")
	}
	commit(t, repo, "a.txt", "a\n", "add a")
	base := mustGit(t, repo, "rev-parse", "HEAD")
	wt := filepath.Join(repo, ".worktrees", "epic-design")
	mustGit(t, repo, "worktree", "add", "-q", "-b", "epic-design", wt)
	write(t, wt, "a.txt", []byte("a edited\n"))

	got := worktree(t, h, "design:epic")
	if got.Reason != "" || got.BaseSHA != base || !got.Uncommitted {
		t.Fatalf("design worktree = %+v, want base %s", got, base)
	}
	if files := statuses(t, h, got); files["a.txt"] == "" {
		t.Errorf("files = %v, want a.txt", files)
	}
	if got.Branch != "epic-design" {
		t.Errorf("branch = %q, want epic-design", got.Branch)
	}
}

func TestWorktreeCleanHasNoUncommittedChanges(t *testing.T) {
	t.Parallel()
	h, repo := start(t, map[string]string{"epic": ""})
	commit(t, repo, "a.txt", "a\n", "add a")
	wt := filepath.Join(t.TempDir(), "clean")
	mustGit(t, repo, "worktree", "add", "-q", "-b", "clean", wt)
	commit(t, wt, "b.txt", "b\n", "b")

	got := worktree(t, h, "chat:"+chatIn(t, h, wt, ""))
	if got.Reason != "" || got.Uncommitted || got.SnapshotSHA == "" {
		t.Errorf("worktree = %+v, want a snapshot with uncommitted false", got)
	}
}

func TestWorktreeCountsLeftOutUntracked(t *testing.T) {
	t.Parallel()
	h, repo := start(t, map[string]string{"epic": ""})
	commit(t, repo, "a.txt", "a\n", "add a")
	wt := filepath.Join(t.TempDir(), "big")
	mustGit(t, repo, "worktree", "add", "-q", "-b", "big", wt)
	id := chatIn(t, h, wt, "")

	write(t, wt, "huge.bin", make([]byte, rangediff.MaxBlobBytes+1))
	if got := worktree(t, h, "chat:"+id); got.LeftOut != 1 {
		t.Errorf("one oversized file: left_out = %d, want 1", got.LeftOut)
	}
	if err := os.Remove(filepath.Join(wt, "huge.bin")); err != nil {
		t.Fatal(err)
	}
	for i := 0; i <= rangediff.MaxSnapshotUntracked; i++ {
		write(t, wt, filepath.Join("many", strings.Repeat("f", 1)+string(rune('a'+i%26))+string(rune('a'+i/26%26))+string(rune('a'+i/676))+".txt"), []byte("x"))
	}
	got := worktree(t, h, "chat:"+id)
	if got.LeftOut != rangediff.MaxSnapshotUntracked+1 {
		t.Errorf("many files: left_out = %d, want %d", got.LeftOut, rangediff.MaxSnapshotUntracked+1)
	}
}

func TestWorktreeEmptyStates(t *testing.T) {
	t.Parallel()
	h, repo, wt, _ := worktreeRepo(t, "feature")

	other := testutil.TempRepo(t)
	foreign := chatIn(t, h, other, "")
	builder, err := h.Client.Sessions.Create(context.Background(), wire.CreateSessionRequest{
		Project: project, Dir: repo, Harness: string(agentfake.HarnessKind), Ticket: "proj:epic/01",
	})
	if err != nil || builder.Session == nil {
		t.Fatalf("create builder = %+v, %v", builder, err)
	}
	gone := chatIn(t, h, wt, "")
	if err := os.RemoveAll(wt); err != nil {
		t.Fatal(err)
	}
	stepped := chatIn(t, h, repo, "")
	metaPath := filepath.Join(h.SessionsDir, stepped, "meta.json")
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatal(err)
	}
	var meta map[string]any
	if err := json.Unmarshal(raw, &meta); err != nil {
		t.Fatal(err)
	}
	meta["flow"] = "triage"
	raw, _ = json.Marshal(meta)
	if err := os.WriteFile(metaPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	for target, reason := range map[string]string{
		"chat:nope":                  diffwire.DiffNoWorktree,
		"chat:" + foreign:            diffwire.DiffNoWorktree,
		"chat:" + gone:               diffwire.DiffNoWorktree,
		"chat:" + stepped:            diffwire.DiffNoDiff,
		"chat:" + builder.Session.ID: diffwire.DiffNoDiff,
		"design:epic":                diffwire.DiffNoWorktree,
		"design:missing-map":         diffwire.DiffNoWorktree,
		"ticket:proj:epic/01":        diffwire.DiffNoWorktree,
		"other:x":                    diffwire.DiffNoDiff,
	} {
		got := worktree(t, h, target)
		if got.Reason != reason || got.SnapshotSHA != "" {
			t.Errorf("%s = %+v, want reason %q", target, got, reason)
		}
	}
	if _, err := h.Client.Reads.DiffWorktree(context.Background(), project, "nocolon"); err == nil || !strings.Contains(err.Error(), "400") {
		t.Errorf("a malformed target err = %v, want 400", err)
	}
}

func TestWorktreeTargetLabel(t *testing.T) {
	t.Parallel()
	h, _, wt, _ := worktreeRepo(t, "feature")
	res, err := h.Client.Sessions.Create(context.Background(), wire.CreateSessionRequest{
		Project: project, Dir: wt, Harness: string(agentfake.HarnessKind), Name: "my chat",
	})
	if err != nil || res.Session == nil {
		t.Fatalf("create = %+v, %v", res, err)
	}
	for target, want := range map[string]string{
		"chat:" + res.Session.ID: "my chat",
		"chat:nope":              "nope",
		"design:epic":            "epic",
		"ticket:proj:epic/01":    "proj:epic/01",
	} {
		got := worktree(t, h, target)
		if got.TargetLabel != want {
			t.Errorf("%s target_label = %q, want %q", target, got.TargetLabel, want)
		}
		if got.Reason != "" && got.Branch != "" {
			t.Errorf("%s answer with reason %q carries branch %q", target, got.Reason, got.Branch)
		}
	}
}

func link(t *testing.T, h *servertest.Harness, req wire.SessionLinkWorktreeRequest) wire.SessionResult {
	t.Helper()
	res, err := h.Client.Sessions.LinkWorktree(context.Background(), req)
	if err != nil {
		t.Fatalf("LinkWorktree(%+v): %v", req, err)
	}
	return res
}

func TestLinkWorktree(t *testing.T) {
	t.Parallel()
	h, repo, wt, base := worktreeRepo(t, "feature")
	id := chatIn(t, h, repo, "")
	fix := chatIn(t, h, repo, project)
	wtSub, repoSub := filepath.Join(wt, "src"), filepath.Join(repo, "src")
	for _, dir := range []string{wtSub, repoSub} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	for name, tc := range map[string]struct {
		req    wire.SessionLinkWorktreeRequest
		reason string
	}{
		"unknown":       {wire.SessionLinkWorktreeRequest{ID: "nope", Path: wt}, wire.ReasonSessionUnknown},
		"queue":         {wire.SessionLinkWorktreeRequest{ID: "queue-1", Path: wt}, wire.ReasonSessionQueue},
		"not plain":     {wire.SessionLinkWorktreeRequest{ID: fix, Path: wt}, wire.ReasonSessionNotPlain},
		"other folder":  {wire.SessionLinkWorktreeRequest{ID: id, Path: t.TempDir()}, wire.ReasonSessionNotWorktree},
		"relative path": {wire.SessionLinkWorktreeRequest{ID: id, Path: "feature"}, wire.ReasonSessionNotWorktree},
		"subfolder":     {wire.SessionLinkWorktreeRequest{ID: id, Path: wtSub}, wire.ReasonSessionNotWorktree},
		"main subdir":   {wire.SessionLinkWorktreeRequest{ID: id, Path: repoSub}, wire.ReasonSessionNotWorktree},
		"clear + path":  {wire.SessionLinkWorktreeRequest{ID: id, Path: wt, Clear: true}, wire.ReasonSessionBadRequest},
	} {
		if res := link(t, h, tc.req); !res.Refused || res.Reason != tc.reason {
			t.Errorf("%s: result = %+v, want refused %s", name, res, tc.reason)
		}
	}

	if res := link(t, h, wire.SessionLinkWorktreeRequest{ID: id, Path: wt}); res.Refused || res.Session.LinkedWorktree != wt {
		t.Fatalf("link = %+v, want linked_worktree %s", res, wt)
	}
	got := worktree(t, h, "chat:"+id)
	assertSnapshot(t, h, got, base, wt)
	link(t, h, wire.SessionLinkWorktreeRequest{ID: id, Path: wt, Clear: true})
	if got := worktree(t, h, "chat:"+id); got.HeadSHA == base {
		t.Errorf("head after clear with a path = %s, want the linked worktree's still", got.HeadSHA)
	}

	// A second link replaces the first; a link to the start folder is allowed.
	if res := link(t, h, wire.SessionLinkWorktreeRequest{ID: id, Path: repo}); res.Refused || res.Session.LinkedWorktree != repo {
		t.Fatalf("relink = %+v, want linked_worktree %s", res, repo)
	}
	if got := worktree(t, h, "chat:"+id); got.HeadSHA != base {
		t.Errorf("head after relink = %s, want the start folder's %s", got.HeadSHA, base)
	}

	// Once the linked folder is removed the diff has no worktree; it does not fall back to the start folder.
	link(t, h, wire.SessionLinkWorktreeRequest{ID: id, Path: wt})
	if err := os.RemoveAll(wt); err != nil {
		t.Fatal(err)
	}
	if got := worktree(t, h, "chat:"+id); got.Reason != diffwire.DiffNoWorktree {
		t.Errorf("after worktree remove: %+v, want reason %s", got, diffwire.DiffNoWorktree)
	}

	res := link(t, h, wire.SessionLinkWorktreeRequest{ID: id, Clear: true})
	if res.Refused || res.Session.LinkedWorktree != "" {
		t.Fatalf("clear = %+v, want no link", res)
	}
	if got := worktree(t, h, "chat:"+id); got.Reason != "" {
		t.Errorf("after clear: reason %q, want the start folder's diff", got.Reason)
	}
}
