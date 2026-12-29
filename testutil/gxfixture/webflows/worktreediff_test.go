package webflows

import (
	"context"
	"encoding/json"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/diffwire"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec/epicdiff"
	"github.com/elentok/gx/testutil/gxfixture/spec/wtd"
)

// commonDir is the repository a checkout belongs to.
func commonDir(t *testing.T, dir string) string {
	t.Helper()
	p := gitIn(t, dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	return filepath.Clean(p)
}

// assertUncommitted checks the edits every full worktree target holds.
func assertFullDirtyState(t *testing.T, dir string) {
	t.Helper()
	status := gitIn(t, dir, "status", "--porcelain", "--ignored", "-uall")
	for want, how := range map[string]string{
		wtd.WorktreeDiffModified: " M ",
		wtd.WorktreeDiffRenamed:  " M ",
		wtd.WorktreeDiffDeleted:  " D ",
		wtd.WorktreeDiffNew:      "?? ",
		wtd.WorktreeDiffPNG:      "?? ",
		wtd.WorktreeDiffIgnored:  "!! ",
	} {
		// gitIn trims the output, which drops the first line's leading space.
		if !strings.Contains(status, strings.TrimSpace(how)+" "+want) {
			t.Errorf("%s: status has no %q:\n%s", dir, how+want, status)
		}
	}
	if untracked := gitIn(t, dir, "ls-files", "-o", "--exclude-standard"); strings.Contains(untracked, wtd.WorktreeDiffIgnored) {
		t.Errorf("%s: ignored file is listed as untracked:\n%s", dir, untracked)
	}
	if got := gitIn(t, dir, "log", "--diff-filter=R", "--name-status", "--format=", "-M", "main..HEAD"); !strings.Contains(got, wtd.WorktreeDiffRenamedOld+"\t"+wtd.WorktreeDiffRenamed) {
		t.Errorf("%s: no rename commit past main:\n%s", dir, got)
	}
}

func commitsPast(t *testing.T, dir, base string) int {
	t.Helper()
	return len(strings.Fields(gitIn(t, dir, "rev-list", base+"..HEAD")))
}

// storedComments reads a target's Comments through the read route, over the server socket.
func storedComments(t *testing.T, stateDir, target string) []diffwire.DiffComment {
	t.Helper()
	got := storedTargets(t, stateDir, target)
	if len(got) != 1 {
		t.Fatalf("GET comments %s: %d targets, want 1", target, len(got))
	}
	return got[0].Comments
}

// storedTargets is every target the read route returns for target: an epic's list adds its tickets'.
func storedTargets(t *testing.T, stateDir, target string) []diffwire.DiffCommentTarget {
	t.Helper()
	sock := server.SocketPath(stateDir)
	cl := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", sock)
	}}}
	resp, err := cl.Get("http://gx/v1/diff/comments?" + url.Values{"project": {"demo"}, "target": {target}}.Encode())
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var got diffwire.DiffComments
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET comments %s: status %d, err %v", target, resp.StatusCode, err)
	}
	return got.Targets
}

// fileLines is lines start..end (1-based) of text.
func fileLines(text string, start, end int) []string {
	return strings.Split(text, "\n")[start-1 : end]
}

func TestEpicDiffMergedSeedsComments(t *testing.T) {
	t.Parallel()
	r := startWith(t, "epic-diff", nil, "--shape", "merged")
	claim := gitIn(t, r.Repo(), "show", "main:"+epicdiff.EpicDiffClaimFile)
	targets := storedTargets(t, r.StateDir, "epic:demo:"+epicdiff.EpicDiffEpic)
	// The epic's own Comments come first, then one target per ticket that has any.
	var got []diffwire.DiffComment
	if len(targets) > 0 {
		got = targets[0].Comments
	}
	want := []struct {
		start, end int
		text       string
	}{
		{42, 42, "Every early return below leaves the mutex locked. Add defer q.mu.Unlock()."},
		{44, 45, "Wrap ErrUnknown with the id so the log says which ticket was missing."},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d comments, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		c := got[i]
		if c.Path != epicdiff.EpicDiffClaimFile || c.Side != "new" || c.StartLine != w.start || c.EndLine != w.end || c.Text != w.text {
			t.Errorf("comment %d = %+v, want lines %d-%d with text %q", i+1, c, w.start, w.end, w.text)
		}
		if lines := fileLines(claim, w.start, w.end); !slices.Equal(c.Quoted, lines) {
			t.Errorf("comment %d quotes %q, claim.go holds %q", i+1, c.Quoted, lines)
		}
	}
}

func TestEpicDiffMergedSeedsTicketComments(t *testing.T) {
	t.Parallel()
	r := startWith(t, "epic-diff", nil, "--shape", "merged")
	targets := storedTargets(t, r.StateDir, "epic:demo:"+epicdiff.EpicDiffEpic)
	byLabel := map[string][]diffwire.DiffComment{}
	for _, tg := range targets[1:] {
		byLabel[tg.Label] = tg.Comments
	}
	// The whole range's diff holds each Comment's lines: read them at the merged tip.
	for id, file := range map[string]string{
		epicdiff.EpicDiffDoneTicket:      "src/web/app.tsx",
		epicdiff.EpicDiffCancelledTicket: "src/server/handler.go",
		epicdiff.EpicDiffOpenTicket:      "src/server/routes.go",
	} {
		addr := diffEpicAddr + "/" + id
		got := byLabel[addr]
		if len(got) != 1 {
			t.Errorf("ticket %s has %d comments, want 1 (labels %v)", addr, len(got), slices.Collect(maps.Keys(byLabel)))
			continue
		}
		c := got[0]
		text := gitIn(t, r.Repo(), "show", "main:"+file)
		if c.Path != file || c.Side != "new" || !slices.Equal(c.Quoted, fileLines(text, c.StartLine, c.EndLine)) {
			t.Errorf("ticket %s comment %+v does not quote %s", addr, c, file)
		}
	}
}

func TestWorktreeDiffSeedsTicketAndGoneComments(t *testing.T) {
	t.Parallel()
	r := start(t, "worktree-diff")
	w := r.WorktreeDiff
	// The Queue agent chat sits on the claimed ticket's worktree and shares the ticket's list.
	if w.TicketChat.ID == "" || w.TicketChat.Path != w.Ticket.Path {
		t.Fatalf("ticket chat = %+v, want a chat in %s", w.TicketChat, w.Ticket.Path)
	}
	for _, target := range []string{"ticket:" + w.Ticket.Address, "chat:" + w.TicketChat.ID} {
		got := storedComments(t, r.StateDir, target)
		if len(got) != 1 || got[0].ID != w.TicketComment {
			t.Fatalf("%s comments = %+v, want the one with id %q", target, got, w.TicketComment)
		}
	}
	c := storedComments(t, r.StateDir, "ticket:"+w.Ticket.Address)[0]
	file, err := os.ReadFile(filepath.Join(w.Ticket.Path, c.Path))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(c.Quoted, fileLines(string(file), c.StartLine, c.EndLine)) {
		t.Errorf("comment %+v does not quote %s", c, c.Path)
	}
	// The gone target has a Comment and no session or worktree.
	gone := storedComments(t, r.StateDir, w.Gone)
	if len(gone) != 1 || gone[0].ID != w.GoneComment {
		t.Fatalf("gone target comments = %+v, want the one with id %q", gone, w.GoneComment)
	}
	sessions, err := apiclient.New(server.SocketPath(r.StateDir)).Sessions.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, si := range sessions {
		if strings.Contains(w.Gone, si.ID) || si.FlowKey == "demo:"+strings.TrimPrefix(w.Gone, "design:") {
			t.Errorf("gone target %s has a session %s", w.Gone, si.ID)
		}
	}
}

func TestWorktreeDiffSeedsOneComment(t *testing.T) {
	t.Parallel()
	r := start(t, "worktree-diff")
	w := r.WorktreeDiff
	got := storedComments(t, r.StateDir, "chat:"+w.Chat.ID)
	if len(got) != 1 || got[0].ID != w.Comment {
		t.Fatalf("chat target comments = %+v, want the one with id %q", got, w.Comment)
	}
	c := got[0]
	file, err := os.ReadFile(filepath.Join(w.Chat.Path, c.Path))
	if err != nil {
		t.Fatal(err)
	}
	if c.Side != "new" || !slices.Equal(c.Quoted, fileLines(string(file), c.StartLine, c.EndLine)) {
		t.Errorf("comment %+v does not quote %s", c, c.Path)
	}
	for name, other := range map[string]output.WorktreeTarget{"clone": w.Clone, "design": w.Design, "capped": w.Capped} {
		if n := len(storedComments(t, r.StateDir, "chat:"+other.ID)); n != 0 {
			t.Errorf("%s target has %d comments, want 0", name, n)
		}
	}
}

// Large: a seeded target could point outside its worktree or lose its commits and dirty edits, leaving an empty diff;
// only real git and server sessions show it.
func TestWorktreeDiffScenario(t *testing.T) {
	t.Parallel()
	r := start(t, "worktree-diff")
	w := r.WorktreeDiff
	if w == nil {
		t.Fatal("no worktree_diff in the output")
	}
	repoCommon := commonDir(t, r.Repo())

	sessions, err := apiclient.New(server.SocketPath(r.StateDir)).Sessions.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// session finds a chat by id: its directory is the printed path.
	session := func(name string, target output.WorktreeTarget) {
		t.Helper()
		i := slices.IndexFunc(sessions, func(si wire.SessionInfo) bool { return si.ID == target.ID })
		if target.ID == "" || i < 0 {
			t.Errorf("%s: no session with id %q", name, target.ID)
			return
		}
		if sessions[i].Dir != target.Path {
			t.Errorf("%s: session dir = %q, want %q", name, sessions[i].Dir, target.Path)
		}
	}
	for name, target := range map[string]output.WorktreeTarget{"chat": w.Chat, "ticket": w.Ticket, "design": w.Design, "fix agent": w.FixAgent, "clone": w.Clone} {
		session(name, target)
	}

	// The worktrees belong to the project repo and hold commits past their base.
	for name, target := range map[string]output.WorktreeTarget{"chat": w.Chat, "ticket": w.Ticket, "design": w.Design} {
		if commonDir(t, target.Path) != repoCommon {
			t.Errorf("%s: %s is not a worktree of the project repo", name, target.Path)
		}
		if gitIn(t, target.Path, "status", "--porcelain") == "" {
			t.Errorf("%s: no uncommitted edits", name)
		}
	}
	assertFullDirtyState(t, w.Chat.Path)
	for name, target := range map[string]output.WorktreeTarget{"chat": w.Chat, "ticket": w.Ticket, "design": w.Design} {
		if n := commitsPast(t, target.Path, gitIn(t, target.Path, "merge-base", "HEAD", "main")); n == 0 {
			t.Errorf("%s: no commits past the trunk merge-base in %s\n%s", name, target.Path, gitIn(t, r.Repo(), "worktree", "list"))
		}
	}

	// The Fix agent runs in the trunk checkout: edits only.
	if w.FixAgent.Path != r.Repo() {
		t.Errorf("fix agent dir = %q, want the trunk checkout %q", w.FixAgent.Path, r.Repo())
	}
	if gitIn(t, w.FixAgent.Path, "status", "--porcelain") == "" {
		t.Error("fix agent: no uncommitted edits in the trunk checkout")
	}

	// The clone is a repository of its own.
	if commonDir(t, w.Clone.Path) == repoCommon {
		t.Errorf("clone shares the repo's git dir %s", repoCommon)
	}

	assertEdgeStates(t, r, w)

	// The unclaimed ticket has no worktree and no iteration branch.
	if w.Unclaimed == "" {
		t.Fatal("no unclaimed ticket address")
	}
	if out, _ := exec.Command("git", "-C", r.Repo(), "worktree", "list", "--porcelain").CombinedOutput(); strings.Contains(string(out), "wtd-idle") {
		t.Errorf("the unclaimed ticket has a worktree:\n%s", out)
	}
}
