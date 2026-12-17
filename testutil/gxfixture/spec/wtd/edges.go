package wtd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/elentok/gx/git/rangediff"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server/diffcomments"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

// WorktreeDiffCapFiles is how many untracked files the capped worktree holds:
// one more than the server lists.
const WorktreeDiffCapFiles = 501

// edgeWorktrees makes the plain worktrees of the edge states, off main. g is
// the project repo's git.
func edgeWorktrees(git spec.Git, g *repoGit, root string) error {
	add := func(dir string) *repoGit {
		g.run("worktree", "add", "-q", "-b", dir, filepath.Join(root, dir), "main")
		return &repoGit{git: git, repo: filepath.Join(root, dir), err: g.err}
	}
	capped := add(wtdCappedDir)
	capped.write("src/capped.txt", "tracked change\n")
	capped.commit("Change a tracked file")
	for i := range WorktreeDiffCapFiles {
		capped.write(fmt.Sprintf("untracked/f%03d.txt", i), fmt.Sprintf("file %d\n", i))
	}
	big := add(wtdOversizeDir)
	if big.err == nil {
		// Line-shaped text, so only its size keeps it out of the diff.
		line := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcde\n"
		data := make([]byte, 0, rangediff.MaxBlobBytes+1)
		for len(data) < rangediff.MaxBlobBytes+1 {
			data = append(data, line...)
		}
		big.write("big/huge.txt", string(data[:rangediff.MaxBlobBytes+1]))
		big.write("big/small.txt", "small\n")
	}
	clean := add(wtdCleanDir)
	return firstErr(g.err, capped.err, big.err, clean.err)
}

// waitFile polls until path exists.
func waitFile(path string) error {
	for deadline := time.Now().Add(wtdWaitLimit); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if _, err := os.Stat(path); err == nil {
			return nil
		}
	}
	return fmt.Errorf("%s did not appear", path)
}

// goneQueueChat seeds a Queue agent chat whose ticket is gone: the agent runs,
// then its ticket file is removed, so the chat has no worktree to show. The
// chat keeps one stored Comment.
func goneQueueChat(env output.PostStartEnv, out *output.WorktreeDiffOutput) error {
	addr := wtdAddr(wtdGoneQueue, "01")
	si, err := waitSession(env, addr, func(si wire.SessionInfo) bool { return si.Queue && si.Ticket == addr })
	if err != nil {
		return err
	}
	shown, err := env.Gx(env.Repo, "tickets", "show", addr)
	if err != nil {
		return fmt.Errorf("show %s: %w", addr, err)
	}
	var path string
	for line := range strings.SplitSeq(string(shown), "\n") {
		if p, ok := strings.CutPrefix(line, "path: "); ok {
			path = strings.TrimSpace(p)
		}
	}
	if path == "" {
		return fmt.Errorf("no path in the show output of %s", addr)
	}
	// A Queue agent chat lists its ticket's Comments, so they sit under the ticket's key.
	c, err := diffcomments.Open(env.StateDir).Add(project, addr, diffcomments.Comment{
		Target: diffcomments.TicketKey(project, addr), Path: "docs/gone-queue.md", Side: "new",
		StartLine: 1, EndLine: 1, Quoted: []string{"queue"}, Text: "The Queue worktree is gone; keep this note.",
	})
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	out.GoneQueueChat = output.WorktreeTarget{ID: si.ID, Path: si.Dir, Address: addr}
	out.GoneQueueComment = c.ID
	return nil
}

// edgePostStart seeds the targets that need the server: the Queue agents and
// the paused tickets. wtDir is the directory the iteration worktrees live in.
func edgePostStart(env output.PostStartEnv, out *output.WorktreeDiffOutput, wtDir string) error {
	target := func(addr string, si wire.SessionInfo) output.WorktreeTarget {
		return output.WorktreeTarget{ID: si.ID, Path: si.Dir, Address: addr}
	}
	// The asking agent stays up: its ticket pauses with the run still tracked.
	askAddr := wtdAddr(wtdAsk, "01")
	si, err := waitSession(env, askAddr, func(si wire.SessionInfo) bool { return si.Queue && si.Ticket == askAddr })
	if err != nil {
		return err
	}
	if err := waitFile(filepath.Join(si.Dir, agentfake.UncommittedFile)); err != nil {
		return err
	}
	out.PausedRun = target(askAddr, si)

	// A paused ticket with no run entry has only its iteration worktree: the
	// base is derived from its blocker's branch, or from the epic's feature branch.
	out.FeatureBranch = wtdPause
	out.PausedFeature = output.WorktreeTarget{
		Path: worktree.IterationWorktreePath(wtDir, wtdPause, "01"), Address: wtdAddr(wtdPause, "01"),
	}
	if err := env.Git(env.Repo, "branch", wtdPause, "main"); err != nil {
		return err
	}
	if err := env.Git(env.Repo, "worktree", "add", "-q", "-b", worktree.IterationBranch(wtdPause, "01"), out.PausedFeature.Path, wtdPause); err != nil {
		return err
	}
	if err := commitAndEdit(env.Git, out.PausedFeature.Path, wtdPause); err != nil {
		return err
	}

	out.PausedBlockerBranch = worktree.IterationBranch(wtdPauseStack, "01")
	blockerDir := filepath.Join(wtDir, "wtd-pstack-blocker")
	for _, args := range [][]string{
		{"branch", wtdPauseStack, "main"},
		{"worktree", "add", "-q", "-b", out.PausedBlockerBranch, blockerDir, wtdPauseStack},
	} {
		if err := env.Git(env.Repo, args...); err != nil {
			return err
		}
	}
	if err := commitAndEdit(env.Git, blockerDir, wtdPauseStack+"-01"); err != nil {
		return err
	}
	// The blocker keeps its branch only.
	if err := env.Git(env.Repo, "worktree", "remove", "--force", blockerDir); err != nil {
		return err
	}
	out.PausedStacked = output.WorktreeTarget{
		Path: worktree.IterationWorktreePath(wtDir, wtdPauseStack, "02"), Address: wtdAddr(wtdPauseStack, "02"),
	}
	if err := env.Git(env.Repo, "worktree", "add", "-q", "-b", worktree.IterationBranch(wtdPauseStack, "02"), out.PausedStacked.Path, out.PausedBlockerBranch); err != nil {
		return err
	}
	return commitAndEdit(env.Git, out.PausedStacked.Path, wtdPauseStack+"-02")
}
