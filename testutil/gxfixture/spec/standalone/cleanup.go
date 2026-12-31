package standalone

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/elentok/gx/server/archive"
	"github.com/elentok/gx/server/cleanup"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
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
	// asks instead of finishing, so the Answer card has a question to show.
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

// designChat is a quiet Design session of a finished epic, so a part of its row.
func designChat(project, epic, name string) sessionSpec {
	s := exitedChat(project, name, "", quietFor)
	s.Link = project + ":" + epic
	return s
}

// dirtyChat is a quiet chat linked to the worktree that holds uncommitted changes.
func dirtyChat() sessionSpec {
	s := exitedChat(project, "dirty-chat", "", quietFor)
	s.LinkedWorktree = spec.RootToken + "/repo/.worktrees/dirty-wt"
	return s
}

const (
	cleanupScanningPage = "#/cleanup?variant=A&state=scanning"
	cleanupFailedPage   = "#/cleanup?variant=A&state=failed"
)

// CleanupList seeds the all-projects list: two repo projects and one with no
// repo, all their branches long quiet but recent-work, quiet, dirty and recent
// chats, and a merged and an unmerged finished epic.
var CleanupList = scenario{
	CleanupListShaped: true,
	// The files that hold first scans and the clean job; see .ai/fixture-knobs.md.
	Env: []string{
		"GX_HOLD_CLEANUP_SCAN=" + spec.RootToken + "/" + CleanupScanHoldFile,
		"GX_HOLD_CLEANUP_JOB=" + spec.RootToken + "/" + cleanupJobHoldFile,
	},
	// The only worker is the cleanup agent: held, it stays live and records no
	// advice, so the running state lasts.
	Hold: true,
	Chat: true,
	MockPages: map[string]string{
		"#/cleanup?variant=A&state=filtered": "#/cleanup?project=demo",
		"#/cleanup?variant=A&state=kept":     "#/cleanup?project=" + keptProject,
		"#/cleanup?variant=A&state=retro":    "#/cleanup?project=" + retroProject,
		cleanupScanningPage:                  "#/cleanup",
		cleanupFailedPage:                    "#/cleanup",
	},
	// Both states of second are set only on opening their page, as every other
	// state needs all scans done.
	MockFiles: map[string]map[string]string{
		cleanupScanningPage: {CleanupScanHoldFile: "second\n"},
		cleanupFailedPage:   {"second-repo/.git/config": "[broken\n"},
	},
	Sessions: []sessionSpec{
		exitedChat(project, "quiet-chat", "", quietFor),
		dirtyChat(),
		exitedChat(project, "recent-chat", "", 48*time.Hour),
		// notes has no repo, and only a repo holds the fake agent's config.
		exitedChat("notes", "notes-chat", spec.RootToken+"/second-repo", quietFor),
		exitedChat("notes", "notes-recent-chat", spec.RootToken+"/second-repo", 48*time.Hour),
		exitedChat(retroProject, starredChat, "", quietFor),
		designChat(project, "landed-epic", "landed-talk"),
		designChat(project, "landed-epic", "landed-review"),
		designChat(keptProject, keptNames[0], "polished-talk"),
		designChat(keptProject, keptNames[0], "polished-review"),
	},
	// idle never has quiet work: it shows the empty page of a chosen project.
	Projects: []string{"notes", "idle"},
	OwnRepos: []string{"second", keptProject, retroProject},
	Epics: append(append(append(landedEpics(), keptEpics()...), retroEpics()...),
		openEpic(),
		newEpic("second", "shipped-epic", newTicket("01", "built", done)),
	),
	EpicMeta: landedMeta(),
	GitSetup: cleanupListDemoGit,
	OwnGitSetup: map[string]func(Git, string) error{
		"second":    cleanupListSecondGit,
		keptProject: cleanupListKeptGit,
	},
	PostStart: cleanupListPostStart,
}

// retroProject holds what only a person can clean up: a merged epic whose Retro
// is not finished, and a starred chat. It has its own repo, so the demo
// branches are not listed twice.
const (
	retroProject = "retro"
	retroEpic    = "tidy-epic"
	starredChat  = "starred-chat"
)

func retroEpics() []epic {
	// A fixed date, as the Retro never runs and nothing reads its age.
	retro := spec.Pending("draft", "evolve", time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC))
	retro.Unique = oneoff.RetroKey(retroProject, retroEpic)
	return []epic{
		newEpic(retroProject, retroEpic, newTicket("01", "built", done)),
		newEpic(retroProject, tickets.OneOffsEpic, newTicket("01", "evolve-"+retroEpic, retro)),
	}
}

// keptProject holds only merged epics that each keep a dirty iteration worktree.
const keptProject = "kept"

var keptNames = []string{"polished-epic", "tuned-epic"}

// keptWorktrees are the mock's directory names, in keptNames order.
var keptWorktrees = []string{"queue-polish-impl-03", "chat-scroll-impl-03"}

func keptEpics() []epic {
	var epics []epic
	for _, name := range keptNames {
		epics = append(epics, newEpic(keptProject, name, newTicket("01", "built", done)))
	}
	return epics
}

// CleanupListShapes are the --shape names of the cleanup-list scenario.
var CleanupListShapes = []string{"full", "empty"}

// CleanupListScenario is CleanupList in the given shape. "empty" keeps the
// projects and leaves no quiet work in any of them.
func CleanupListScenario(shape string) scenario {
	sc := CleanupList
	if shape == "empty" {
		sc.Sessions, sc.EpicMeta, sc.GitSetup, sc.OwnGitSetup, sc.PostStart = nil, nil, nil, nil, nil
		// A project is listed only once it holds an epic, a chat or a name in Projects.
		sc.Epics = []epic{openEpic()}
		for _, name := range []string{"second", keptProject, retroProject} {
			sc.Epics = append(sc.Epics, newEpic(name, "next-epic", newTicket("01", "first", servertest.TicketOpts{})))
		}
	}
	return sc
}

func openEpic() epic {
	return newEpic(project, "ready-epic",
		newTicket("01", "first", servertest.TicketOpts{}),
		newTicket("02", "second", servertest.TicketOpts{BlockedBy: []string{"01"}}),
	)
}

// CleanupScanHoldFile, under the fixture's root, holds the first scan of the
// projects it names, or of every project when empty, until it is removed.
const CleanupScanHoldFile = "cleanup-scan-hold"

// cleanupJobHoldFile, under the fixture's root, stops the clean job before the
// rows it lists, or before every row when empty, until it is removed. It is
// seeded with a row no default tick takes, so ticking that row is all a mock
// check needs to keep the job running.
const cleanupJobHoldFile = "cleanup-job-hold"

// seedCleanupJobHold writes the hold, and a ref lock that makes every clean
// leave one row behind.
func seedCleanupJobHold(repo string) error {
	hold := filepath.Join(filepath.Dir(repo), cleanupJobHoldFile)
	if err := os.WriteFile(hold, []byte("demo:branch:local-only\n"), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(repo, ".git", "refs", "heads", "merged-02.lock"), nil, 0o644)
}

// landedNames is more merged epics than one card shows at first.
func landedNames() []string {
	names := []string{"landed-epic"}
	for i := 2; i <= 9; i++ {
		names = append(names, fmt.Sprintf("landed-epic-%02d", i))
	}
	return names
}

func landedEpics() []epic {
	var epics []epic
	for _, name := range landedNames() {
		epics = append(epics, newEpic(project, name, newTicket("01", "built", done)))
	}
	return epics
}

func landedMeta() map[string]string {
	meta := map[string]string{}
	const merged = "status: open\nmerged_at: 2026-01-01T10:00:00Z\n"
	for _, name := range landedNames() {
		meta[project+":"+name] = merged
	}
	for _, name := range keptNames {
		meta[keptProject+":"+name] = merged
	}
	// Designs, as only a Design has the sessions of the mock's first row.
	for _, addr := range []string{project + ":landed-epic", keptProject + ":" + keptNames[0]} {
		meta[addr] = "kind: map\n" + meta[addr]
	}
	meta[retroProject+":"+retroEpic] = merged
	meta[retroProject+":"+tickets.OneOffsEpic] = "status: open\n"
	return meta
}

// cleanupListPostStart does what only a running server or the written ticket
// files allow.
func cleanupListPostStart(env output.PostStartEnv) (*output.WorktreeDiffOutput, error) {
	if err := starSeededChat(env); err != nil {
		return nil, err
	}
	if err := adviseSeededRows(env); err != nil {
		return nil, err
	}
	return ageShippedEpic(env)
}

// privateCleanupReport reads the demo report from a second Cleanup. A read
// through the server would cache a scan there, and a cached scan stops
// CleanupScanHoldFile from holding the first read.
func privateCleanupReport(env output.PostStartEnv) (ops.CleanupReport, error) {
	// Branch and worktree tokens do not depend on the epics, so the epic stubs
	// only keep the report from calling a nil func.
	return cleanup.New(cleanup.Deps{
		TicketStore: env.Store, StateDir: env.StateDir, Sessions: env.Sessions,
		Size:       func(context.Context, string) (uint64, error) { return 0, nil },
		ArchiveRow: func(_, name string) ([]string, error) { return []string{name}, nil },
		ArchiveDryRun: func(string, string, []string) (archive.EpicCheck, error) {
			return archive.EpicCheck{}, nil
		},
		RetroBlock: func(string, string) (string, string, error) { return "", "", nil },
	}).Report(project)
}

// adviseSeededRows records advice on an Unclear branch and worktree through the
// server's advise route, which caches no scan: advice holds only for the row's
// current token.
func adviseSeededRows(env output.PostStartEnv) error {
	report, err := privateCleanupReport(env)
	if err != nil {
		return err
	}
	for id, verdict := range map[string]string{
		project + ":branch:local-only": ops.CleanupVerdictSafe,
		project + ":worktree:dirty-wt": ops.CleanupAdviceKeep,
	} {
		i := slices.IndexFunc(report.Rows, func(r ops.CleanupRow) bool { return r.ID == id })
		if i < 0 {
			return fmt.Errorf("no cleanup row %s to advise on", id)
		}
		res, err := env.AdviseCleanup(ops.CleanupAdviseRequest{
			Project: project, Item: id, Token: report.Rows[i].Token, Verdict: verdict,
			Reason: "Sample advice from the fixture.",
		})
		if err != nil {
			return err
		}
		if res.Refused {
			return fmt.Errorf("advice on %s refused: %s", id, res.Message)
		}
	}
	return nil
}

// starSeededChat stars through the server: it keeps stars in memory.
func starSeededChat(env output.PostStartEnv) error {
	sessions, err := env.Sessions()
	if err != nil {
		return err
	}
	for _, s := range sessions {
		if s.Project == retroProject && s.Name == starredChat {
			return env.Star(s.ID)
		}
	}
	return fmt.Errorf("no chat %s:%s to star", retroProject, starredChat)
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
	// The first epic row has a branch part, as the mock's first row.
	for _, branch := range []string{"landed-epic", "merged-01"} {
		if err := oldMerged(git, repo, branch); err != nil {
			return err
		}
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
	for i := 2; i <= 9; i++ {
		if err := git(repo, "branch", fmt.Sprintf("prototype/sketch-%02d", i), "prototype/sketch"); err != nil {
			return err
		}
	}
	for _, branch := range []string{"idle-wt", "dirty-wt"} {
		if err := git(repo, "worktree", "add", filepath.Join(repo, ".worktrees", branch), branch); err != nil {
			return err
		}
	}
	// A broken record: git still lists the worktree, and its folder is gone.
	gone := filepath.Join(repo, ".worktrees", "gone-wt")
	if err := git(repo, "worktree", "add", "-b", "gone-wt", gone, "merged-01"); err != nil {
		return err
	}
	if err := os.RemoveAll(gone); err != nil {
		return err
	}
	scratch := filepath.Join(repo, ".worktrees", "dirty-wt", "scratch.txt")
	if err := os.WriteFile(scratch, []byte("x"), 0o644); err != nil {
		return err
	}
	if err := ageThenWork(git, repo, scratch); err != nil {
		return err
	}
	return seedCleanupJobHold(repo)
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

func cleanupListKeptGit(git Git, repo string) error {
	var dirty []string
	for i, name := range keptNames {
		if err := oldMerged(git, repo, name); err != nil {
			return err
		}
		// Under the fixture's HOME, so the page shortens the path as the mock does.
		wt := filepath.Join(filepath.Dir(repo), "home", "dev", "gx", keptWorktrees[i])
		if err := git(repo, "worktree", "add", "-b", "ralph-loop/"+name+"-item-01", wt, "main"); err != nil {
			return err
		}
		// The mock's counts of uncommitted files, in keptNames order.
		for n := range []int{3, 1}[i] {
			scratch := filepath.Join(wt, fmt.Sprintf("scratch-%d.txt", n))
			if err := os.WriteFile(scratch, []byte("x"), 0o644); err != nil {
				return err
			}
			dirty = append(dirty, scratch)
		}
	}
	return testutil.AgeRepo(repo, dirty...)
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
