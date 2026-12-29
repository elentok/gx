package standalone

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

// cleanupOld is old enough that no seeded branch tip counts as active work.
const cleanupOld = "2020-01-01T00:00:00Z"

var done = servertest.TicketOpts{Status: "done"}

// Cleanup seeds every case the Cleanup page groups: a merged worktree, a
// cherry-picked iteration branch, an iteration branch with an unmatched
// commit, a clean idle unmerged worktree, a dirty worktree, a squash-merged
// branch, a done merged epic and a done unmerged epic.
var Cleanup = scenario{
	Epics: []epic{
		newEpic(project, "cleanup-epic",
			newTicket("01", "picked", done),
			newTicket("02", "unmatched", done),
		),
		newEpic(project, "merged-epic", newTicket("01", "built", done)),
		newEpic(project, "unmerged-epic", newTicket("01", "built", done)),
	},
	EpicMeta: map[string]string{
		project + ":merged-epic": "status: open\nmerged_at: 2026-01-01T10:00:00Z\n",
	},
	// The Start cleanup agent one-off is the first ticket in one-offs. Its fake
	// asks at the /gx-cleanup confirm instead of finishing, so the Answer card
	// has a question to show.
	Behaviour: map[string]string{project + ":one-offs/01": agentfake.BehaviourAsk},
	// Chat makes the fake serve a plain chat, which stays live until stopped. The
	// scenario seeds none: a test starts one in a worktree.
	Chat:     true,
	GitSetup: cleanupGit,
}

// quietFor is past the age at which work joins the cleanup list.
const quietFor = 30 * 24 * time.Hour

// exitedChat is a chat that ended ago. dir is empty for the project's repo.
func exitedChat(project, name, dir string, ago time.Duration) sessionSpec {
	return sessionSpec{Project: project, Name: name, Prompt: name, Dir: dir, Finish: true, ExitedAgo: ago}
}

// CleanupList seeds the all-projects list: two repo projects and one with no
// repo, all their branches long quiet but recent-work, and quiet and recent
// chats.
var CleanupList = scenario{
	Chat: true,
	Sessions: []sessionSpec{
		exitedChat(project, "quiet-chat", "", quietFor),
		exitedChat(project, "recent-chat", "", 48*time.Hour),
		// notes has no repo, and only a repo holds the fake agent's config.
		exitedChat("notes", "notes-chat", spec.RootToken+"/second-repo", quietFor),
		exitedChat("notes", "notes-recent-chat", spec.RootToken+"/second-repo", 48*time.Hour),
	},
	Projects: []string{"notes"},
	OwnRepos: []string{"second"},
	Epics: []epic{
		newEpic(project, "ready-epic",
			newTicket("01", "first", servertest.TicketOpts{}),
			newTicket("02", "second", servertest.TicketOpts{BlockedBy: []string{"01"}}),
		),
		newEpic("second", "shipped-epic", newTicket("01", "built", done)),
	},
	GitSetup:    cleanupListDemoGit,
	OwnGitSetup: map[string]func(Git, string) error{"second": cleanupListSecondGit},
	PostStart:   ageShippedEpic,
}

// ageShippedEpic makes the finished epic of second long quiet. An epic's age
// comes from its ticket files, which are written after OwnGitSetup ran.
func ageShippedEpic(env output.PostStartEnv) (*output.WorktreeDiffOutput, error) {
	old, err := time.Parse(time.RFC3339, testutil.AgedDate)
	if err != nil {
		return nil, err
	}
	tickets, err := filepath.Glob(filepath.Join(env.Store, "second", "shipped-epic", "issues", "*.md"))
	if err != nil || len(tickets) == 0 {
		return nil, fmt.Errorf("no tickets of second:shipped-epic to age: %v", err)
	}
	for _, path := range tickets {
		if err := os.Chtimes(path, old, old); err != nil {
			return nil, err
		}
	}
	return nil, nil
}

func cleanupListDemoGit(git Git, repo string) error {
	if err := oldMerged(git, repo, "merged-01"); err != nil {
		return err
	}
	for i := 2; i <= 9; i++ {
		if err := git(repo, "branch", fmt.Sprintf("merged-%02d", i), "merged-01"); err != nil {
			return err
		}
	}
	for branch, file := range map[string]string{
		"local-only":       "local.txt",
		"prototype/sketch": "sketch.txt",
		"idle-wt":          "idle.txt",
		"dirty-wt":         "dirty.txt",
	} {
		if err := oldCommit(git, repo, branch, file); err != nil {
			return err
		}
	}
	for _, branch := range []string{"idle-wt", "dirty-wt"} {
		if err := git(repo, "worktree", "add", filepath.Join(repo, ".worktrees", branch), branch); err != nil {
			return err
		}
	}
	scratch := filepath.Join(repo, ".worktrees", "dirty-wt", "scratch.txt")
	if err := os.WriteFile(scratch, []byte("x"), 0o644); err != nil {
		return err
	}
	return ageThenWork(git, repo, scratch)
}

func cleanupListSecondGit(git Git, repo string) error {
	if err := oldMerged(git, repo, "merged-fix"); err != nil {
		return err
	}
	for branch, file := range map[string]string{"local-only": "local.txt", "shipped-epic": "shipped.txt"} {
		if err := oldCommit(git, repo, branch, file); err != nil {
			return err
		}
	}
	return ageThenWork(git, repo)
}

// oldMerged leaves an old branch that main has taken in.
func oldMerged(git Git, repo, branch string) error {
	if err := oldCommit(git, repo, branch, branch+".txt"); err != nil {
		return err
	}
	return git(repo, "merge", "--ff-only", branch)
}

// ageThenWork makes the seeded branches long quiet, then adds the one branch
// worked on just now.
func ageThenWork(git Git, repo string, files ...string) error {
	if err := testutil.AgeRepo(repo, files...); err != nil {
		return err
	}
	for _, args := range [][]string{
		{"checkout", "-b", "recent-work", "main"},
		{"commit", "--allow-empty", "-m", "recent work"},
		{"checkout", "main"},
	} {
		if err := git(repo, args...); err != nil {
			return err
		}
	}
	return nil
}

// oldCommit commits file on a new branch from main with an old committer
// date, then returns to main. The rebase is what rewrites the committer date,
// which the scan's activity window reads; the hook cannot set the environment.
func oldCommit(git Git, repo, branch, file string) error {
	if err := git(repo, "checkout", "-b", branch, "main"); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(repo, file), []byte(branch), 0o644); err != nil {
		return err
	}
	for _, args := range [][]string{
		{"add", file},
		{"commit", "-m", file, "--date", cleanupOld},
		{"rebase", "--force-rebase", "--committer-date-is-author-date", "main"},
		{"checkout", "main"},
	} {
		if err := git(repo, args...); err != nil {
			return err
		}
	}
	return nil
}

func cleanupGit(git Git, repo string) error {
	worktree := func(branch string) error {
		return git(repo, "worktree", "add", filepath.Join(repo, ".worktrees", branch), branch)
	}
	for branch, file := range map[string]string{
		"merged-wt":                       "merged.txt",
		"ralph-loop/cleanup-epic-item-01": "picked.txt",
		"ralph-loop/cleanup-epic-item-02": "unmatched.txt",
		"idle-wt":                         "idle.txt",
		"dirty-wt":                        "dirty.txt",
		"squash-one":                      "squash1.txt",
		"unmerged-epic":                   "epic.txt",
	} {
		if err := oldCommit(git, repo, branch, file); err != nil {
			return err
		}
	}
	for _, args := range [][]string{
		{"merge", "--ff-only", "merged-wt"},
		{"cherry-pick", "ralph-loop/cleanup-epic-item-01"},
		{"merge", "--squash", "squash-one"},
		{"commit", "-m", "squash"},
	} {
		if err := git(repo, args...); err != nil {
			return err
		}
	}
	for _, branch := range []string{"merged-wt", "idle-wt", "dirty-wt"} {
		if err := worktree(branch); err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(repo, ".worktrees", "dirty-wt", "scratch.txt"), []byte("x"), 0o644)
}
