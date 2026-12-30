# Where gx starts, holds or bases a later Slice

Ticket: `gx:multi-impl-pr-chain/02`. Code read at commit `6202abb8d`.

"Breaks?" means: would a Slice built on the previous **unmerged** Slice's branch break this place,
under `pr` Delivery. "Slice 1" is the earlier Slice and "Slice 2" the later one. Rows marked "read"
come from reading code only. Point 5 and the facts marked "probe" were run.

## Short answers

1. **Start and hold.** One rule holds Slice 2: `epicBlockers` (`tickets/blockedby.go:103`) ignores
   the release policy for a split, so only `merged_at` releases it. Scheduler, frontier, ticket
   status, Epic pages and web words all follow that one rule. The queue's Slice order rules do not
   wait for a merge and would not break. The same hold also blocks Slice 2's `ci-fix` and
   `pr-text` tickets: only `merge` tickets pass it (`tickets/status.go:202`).
2. **Base and merge target.** A Slice always gets trunk as base and target
   (`tickets/basederive.go:47`). Ticket branches inside the epic are fine. Code review, the diff
   pages, the verify backstop, ticket-finish checks of `ci-fix` and `merge` tickets and
   `Rebase on main` would all treat Slice 1's commits as Slice 2's, or demand trunk.
3. **Pull request flow.** Create PR and Auto-PR always target trunk. The merged path never reads the
   PR's base, so a Slice 2 PR merged **into Slice 1's branch** is recorded as merged to trunk.
   Attach PR can cause that today. A conflict ticket rebases onto trunk. Nothing touches Slice 2
   when Slice 1 merges.
4. **Existing tools.** `on-done` stacking already derives the blocker's branch as base and target,
   but `pr` and splits both switch it off. The whole-epic rebase stops running Agents, restarts
   them and force-pushes with a lease. In practice it only goes onto trunk, only the web starts it,
   and its old base is the merge-base, not the Slice's starting point.
5. **`StartingPoint`.** No. It returns `""` after a squash, a merge commit and a rebase merge when
   no `refs/gx/squashed` ref exists (probe). Only the merge commit case is harmless.

## 1. Places that start, hold or release an epic

| Place | Today under `pr` | Breaks? |
| --- | --- | --- |
| `config/ticket_store.go:112` `LandingPolicy` | `pr` forces `on-landed` | Yes: it can never release on "done" or "PR open" |
| `tickets/blockedby.go:103-107` `epicBlockers` | A Slice of a split gets the zero release rule, so it waits for the merge under every policy | Yes: this is the hold itself |
| `tickets/blockedby_cycles.go:46` `EpicReleaseOf`, `:53` `stamped`, `:453` `blocking` | An epic blocker is released by `merged_at` (or `completed_at` under `on-done`, never when it has a PR) | Yes: with a PR stamped, only `merged_at` counts |
| `tickets/status.go:202` `RenderedStatus` | Open or claimed tickets of a held epic render `blocked`; only `type: merge` passes | Yes: Slice 2's `ci-fix` and `pr-text` tickets stay blocked while Slice 1 is unmerged (read) |
| `ralphloop/schedule/schedule.go:86` `Frontier`, `:23` `TicketVerdict` | Offers only `open` tickets, so a held epic has none | No: follows the status |
| `server/sched/claim.go:445` `claimRoot`, `:188` `queuedJudges`, `:116` `claimOwedTicket` | Claim from the frontier. `claimOwedTicket` is the relaunch after a restart | No: follows the frontier |
| `server/sched/reclaim.go:99` `ReclaimRuns` | Restart resumes saved runs with their saved base; it re-checks no blocker | No (read) |
| `server/queue/sliceorder.go:82` `MustQueueFirst`, `:101` `Settled`, `:129` `sliceOrderRefusal`; `requeue.go:10,68,82` | Slice 2 can be queued once Slice 1 is queued, merged or all done | No: no merge needed |
| `server/queue/sliceorder.go:111` `MustRemoveFirst` | Slice 1 cannot leave the queue while Slice 2 is queued | No. Unclear after Slice 1's tickets are done and it left the queue: nothing then protects Slice 2's base |
| `server/slicereorder/slicereorder.go:46` `Started`, `links.go:37` `judgeQueue`, `:50` `judgeBases` | A Slice with a branch or a touched ticket cannot move. Queue rule as above | No (read) |
| `server/epics/state.go:63`, `epicblockers.go:55,75`, `epicdetail.go:185-195` | Show "Waiting on epic", the blockers and `queue_after` / `remove_after` | No: they show the hold. Their words change if the hold changes |
| `webui/src/epic/waiting.ts:26`, `rows.ts:97`, `EpicPage.tsx:304-341,420` | Web words and the gated Queue button, from the server's facts | No |
| `server/epics/slicelist.go:22` `sliceState`, `:40` `sliceRows`; `webui/src/design/SliceList.tsx:213` | Slice list: one state word per Slice. No PR number, link or target | No. It lacks what the Destination asks for |
| `server/merge/rebaseoffer/rebaseoffer.go:85` `Check`, `server/sched/rebaseguard` | A rebasing epic launches no Agent | No |
| `ui/tickets/rowactions/epic_menu.go:85` (TUI), queue CLI verbs | Go through the same server queue verbs; no start rule of their own | No (read) |
| `skills/gx-design/slices.md:24-30`, `skills/gx-tracker-epics.md:16` | Tell Agents a later Slice's branch is made from trunk after the merge | Yes: the words are wrong for a chain |

## 2. Places that derive a base or a merge target

| Place | Today under `pr` | Breaks? |
| --- | --- | --- |
| `tickets/basederive.go:27,47` `DeriveRootBase` | A Slice of a split returns `""` (trunk). An explicit `base:` still wins | Yes |
| `tickets/basederive.go:127` `unmergedBranch`, `:58-64` | A blocker's branch is its **folder name** | Unclear: a Slice's listed branch can differ (`SliceOrder.Previous` handles that, this does not) |
| `server/sched/baseref.go:55` `RootRefs` | Base and target are trunk for a Slice | Yes |
| `server/sched/baseref.go:19` `ResolveBase` (claim stamp) | Stamps `trunk@sha`; with an existing branch, the merge-base | Yes: wrong ref and sha for a stacked branch |
| `ralphloop/deps/deps.go:579` `addWorktree` (feature branch creation) | A missing epic branch is created from `RootBase` (trunk) | Yes: Slice 2 would start without Slice 1's work |
| `ralphloop/feature.go:164` `addFeatureWorktree` | Before the first run, rebases an existing branch onto `RootBase`, from its starting point | Yes while `RootBase` is trunk. After the first run it never rebases, so later changes in Slice 1 do not flow in |
| `server/merge/merger.go:99` `EpicRefs`, `server/sched/baseref.go:83,97` `MergeTarget` | The one answer for base and target that the rows below use | Yes: says trunk |
| `server/sched/baseref.go:118` `CommitlessRef` | Start of a commitless ticket. Mock review reads the epic branch once it exists; others read `RootRefs` base | Unclear: before the branch exists it reads trunk, without Slice 1 |
| `tickets/basederive.go:101` `DeriveLeafBase`, `server/sched/iterations.go:72`, `server/merge/latefinish.go:181`, `ralphloop/verify/verify.go:206`, `cmd/tickets/tickets_finish_guard.go:96`, `cmd/check/check.go:255` | Ticket branches against the epic branch | No: inside the epic |
| `cmd/ticketsreview/tickets_review_bundle.go:96,157-173` (code review range) | Merge-base of the repo's default branch and `HEAD`, or the starting point | Yes: the starting point is `""`, so the review covers Slice 1 too |
| `skills/gx-verify-epic/collect-and-lone.md:58,126` | `git merge-base main HEAD` for the diff-to-flow map and base runs | Yes: range includes Slice 1 |
| `cmd/check/check.go:299` `autoPick` (`gx check --auto`) | `--affected --since <trunk>` or the last passing run | No: checks more files, never fewer (read) |
| `server/epicsdeps.go:31` `EpicBranchAhead`, `server/epics/epiccard.go:328` `viewDiffOf` (epic View diff, commits ahead) | `EpicRefs` base, or the starting point | Yes: shows Slice 1's work |
| `server/diff/worktree.go:202-216` `snapshot` (chat and design diff panel) | No tracked base: merge-base with trunk | Yes for a Chat in Slice 2's worktree |
| `server/diff/worktree.go:122-156` `ticketTarget` | Run base, else blocker or epic branch | No |
| `server/merge/prtrunk.go:99` `prRange`, `git/history/prrange.go:37` `PRRange` (merged range) | Merge commit: from its parents. Else headlines of `merge-base..branch`, else the `(#n)` squash rule | Unclear: merge and squash still give a range. A rebase merge of a branch that still holds Slice 1's commits matches no run, so no range (read) |
| `server/merge/prtrunk.go:74`, `ralphloop/merge/merged.go:11` `EpicTrailerLines` (line counts) | Count only commits whose ticket line names this epic | No |
| `server/merge/mergefork.go:79` `ForkPRMerge`, `:55` `prMergeBody`, `:114` `forkMergeTicket` | Merge ticket rebases onto `origin/<target>` = trunk; `--onto` only with a starting point | Yes: the PR conflicts with Slice 1's branch, but the ticket goes to trunk and replays Slice 1's commits |
| `server/merge/squash.go:21` `squashForAgent`, `:81` `squashEpic`, `ralphloop/merge/squash.go:24` | A PR epic is not squashed | No |
| `ralphloop/feature.go:105` `MergeFinishFault` (end of `merge` and `ci-fix` tickets), `server/sched/run.go:228` | The trunk tip at claim must be an ancestor of the epic branch | Yes: a stacked Slice's `ci-fix` ticket cannot finish once trunk has moved (probe). This is true for any PR epic today, stacked or not |
| `server/merge/epicmerge.go:30` `EpicMerge`, `:316` `epicMergeRefusal`, `epicmerge_root.go:198` `mergeEpic`, `cmd/gitops/merge.go:38` `runMerge` | A manual Merge of an epic **with no PR** merges locally into trunk; only a PR number stops it | Yes: it would take Slice 1's commits to trunk too (read) |
| `server/merge/rebase/rebase.go:366` `rebaseFeature` | See point 4 | Yes |
| `server/merge/epicmerge.go:213` `EpicMergeTarget` | Merge menu label | Unclear: cosmetic |
| `server/merge/handmerged.go:19` `StampHandMerged` | Skips epics with a PR | No |

## 3. Places in the pull request flow that name trunk

| Place | Today under `pr` | Breaks? |
| --- | --- | --- |
| `server/prflow/open.go:166,185` `Open`, `:99` `OpenHost.Trunk`, `server/propen.go:71` `Trunk`, `git/pr/write.go:20` `CreateDraft` | Pushes the epic branch and opens a draft PR into trunk | Yes: the diff shows Slice 1's work |
| `server/prflow/open.go:142,207` `adopt` | An open PR on the branch is stamped, whatever its base | No |
| `server/prflow/create.go:51` `Create`, `server/prwatch.go:82` `AutoPR`, `:91` `FollowThrough` | All end in `Open`. None looks at Slice 1's PR | Yes, through `Open` |
| `server/prflow/attach.go:123-134` `findAttachable` | Accepts base = trunk or the previous Slice's branch | No for an open PR |
| `server/prflow/attach.go:53-61` (already merged PR) | A PR merged into the previous Slice's branch is accepted and marked merged | Yes: Slice 2 counts as on trunk though it is not (read) |
| `server/prflow/pretext.go:35` `TextJob`, `:104` `StartPRText`; `skills/gx-pr-text` | The prompt names the epic and the worktree, no base. The Agent reads "the diff" itself | Unclear, likely: it can describe Slice 1's work |
| `server/prflow/cifix.go:160` `startCIFix`; `skills/gx-ci-fix/SKILL.md` step 7 | Fixes on the epic branch, rebases only onto the remote epic branch | The skill: no. The finish check: yes (point 2) |
| `server/prflow/conflict.go:31` `startConflictFix` | `CONFLICTING` forks a Merge ticket | Yes, through `ForkPRMerge` |
| `server/prflow/merged.go:12,28` `closeOrMerge`, `Merged` | Any `MERGED` PR runs the merged path; the watch state holds no base branch | Yes: a merge into Slice 1's branch looks like a merge to trunk (read) |
| `server/merge/prtrunk.go:24,147` `SyncTrunkAfterMerge`, `fastForwardTrunk` | Fast-forwards trunk and stamps `merged_at`; never checks that trunk holds the merge | Yes, same case. It also does nothing for Slice 2: no rebase, no retarget |
| `server/prflow/merged.go:80` `closed` | A closed PR returns the epic to Awaiting PR | Unclear: GitHub's handling of a deleted base branch decides this (ticket 01) |
| `server/merge/markmerged.go:21` `EpicMarkMerged` | Fast-forwards trunk, stamps `merged_at` on the Person's word | No for Slice 1. It does not move Slice 2 |
| `server/prflow/tryagain.go:16`, `act.go:34` `markReady` | Reset a pause, mark a green draft ready | No |

## 4. `on-done` stacking and the whole-epic rebase

### What `on-done` stacking already gives

- `DeriveRootBase` returns the one unmerged blocker's branch, even when the blocker is done
  (`tickets/basederive.go:50-68`). Two such blockers give `AmbiguousBaseError`.
- `RootRefs` uses that branch as base **and** merge target, and goes back to trunk once it is an
  ancestor of trunk or has `merged_at` (`server/sched/baseref.go:55-106`).
- So branch creation, claim stamp, Merge ticket, diffs and the rebase refusal follow it.
- It is off here three times: `pr` forces `on-landed` (`config/ticket_store.go:113`), a split
  returns trunk (`tickets/basederive.go:47`), and a split waits for the merge
  (`tickets/blockedby.go:104`).
- Its way back to trunk after a GitHub squash merge comes from `merged_at`. Moving the commits
  still needs a starting point, which point 5 shows is missing.

### The whole-epic rebase (`server/merge/rebase`)

**Running Agents: yes.** `stopAndSave` (`rebase.go:275`) stops each run of the epic that is not
settling (`server/runs/rebasestop.go:28` `StopForRebase`), makes a WIP commit in each moving ticket
worktree, waits for the merge lock, saves the feature worktree and writes a marker. No Agent
launches while it runs. It then rebases the feature branch and the ticket branches; a stopped
ticket resumes its session (`server/sched/rebasenote`). A restart during it restores the branches
and marks it failed (`events.go:82` `Recover`).

**A target other than trunk: not in practice.** `start` takes the target from `EpicRefs`
(`rebase.go:185`); no caller can pass one. When the target is a blocker's unmerged branch, the base
is that branch too, so `rebaseoffer` refuses with "base not merged". The lower function
`deps.RebaseFeatureBranch` (`ralphloop/deps/rebasefeature.go:28`) accepts any `Trunk` and `OldBase`.

**What starts it:** only a Person in the web: "Rebase on main" (`webui/src/actions/registry.ts:211`,
`POST /v1/epics/rebase`, `routes.go:39`), plus "Try again" after a failure. The routes have no
socket handler, so there is no CLI verb. Nothing starts it automatically.

**What it can refuse** (`rebaseoffer.go:85` `Check`, `rebase.go:174` `start`, `LoadEpic`):

- already merged; last rebase failed (only "Try again" passes)
- no feature branch; a rebase already running
- merging into trunk (a pending Merge ticket, or the trunk lock is taken)
- the base is another unmerged epic's branch
- a map, Initiative, backlog or one-offs epic, an unknown epic, or a stale state token

**For a stacked Slice (`pr`):** base reads as trunk, so it is **offered and allowed**.

- Old base is `merge-base(feature, trunk)` (`rebase.go:368`), never `StartingPoint`. It replays
  Slice 1's commits. After a squash or rebase merge it stops on conflicts (probe).
- It force-pushes with a lease when the branch was on origin (`rebase.go:482,502`) and refuses if
  the remote moved past the old tip. It does not change the PR's base.
- Nothing refuses rebasing Slice 1 while Slice 2 sits on it. Slice 2 then holds old commits.

## 5. `StartingPoint` after a GitHub merge

**It does not find the start.** `StartingPoint` (`ralphloop/merge/stacked.go:17`) only knows
commits through `refs/gx/squashed/*` refs, or ticket lines of an epic that has such a ref
(`:52-83`). gx writes those only when it squashes, and it never squashes a PR epic.

Probe: Slice 1 has two commits on one file, Slice 2 has two more, trunk has one unrelated commit,
and every ticket commit carries `Ralph-Loop-Ticket: demo:x-impl-N/NN`. The merges were made with
local git in GitHub's shapes, not on GitHub.

| Slice 1 merged by | `StartingPoint` | `main..x-impl-2` | plain `git rebase main` | whole-epic rebase (`--onto main <merge-base>`) |
| --- | --- | --- | --- | --- |
| squash | `""` | all 4 commits | conflict in `one.txt` | conflict in `one.txt` |
| merge commit | `""` | Slice 2's 2 only | clean, keeps 2 | clean |
| rebase merge | `""` | all 4 commits | clean, drops the copies | conflict in `one.txt` |

- Control: after adding `refs/gx/squashed/x-impl-1`, the same repos return Slice 1's tip (squash
  and rebase merge). With a merge commit it returns nothing, which is right.
- A Merge ticket with no starting point runs the plain rebase (`server/merge/mergefork.go:56`).
- The rebase merge result shows that the two rebase forms differ: `--onto main <merge-base>` does
  not drop commits that are already on trunk as copies.

## Probe commands

Run from a checkout of gx at the commit above. `PROBE_DIR` is any empty scratch directory.

1. Save this file as `ralphloop/stackedtest/zz_probe_test.go`:

```go
package stackedtest_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/internal/fixture"
	"github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/tickets"
)

func pgit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func pcommit(t *testing.T, repo, file, content, subject, ticket string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(repo, file), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	pgit(t, repo, "add", file)
	msg := subject
	if ticket != "" {
		msg += "\n\nRalph-Loop-Ticket: " + ticket
	}
	pgit(t, repo, "commit", "-m", msg)
}

// pstacked builds trunk, Slice 1 (two commits on one file) and Slice 2 on top
// of it (two commits), then moves trunk by one unrelated commit.
func pstacked(t *testing.T, repo string) {
	t.Helper()
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	pgit(t, repo, "init", "-b", "main")
	pgit(t, repo, "config", "user.email", "t@example.com")
	pgit(t, repo, "config", "user.name", "T")
	pcommit(t, repo, "base.txt", "base\n", "root", "")
	pgit(t, repo, "checkout", "-b", "x-impl-1")
	pcommit(t, repo, "one.txt", "a\n", "one a", "demo:x-impl-1/01")
	pcommit(t, repo, "one.txt", "b\n", "one b", "demo:x-impl-1/02")
	pgit(t, repo, "checkout", "-b", "x-impl-2")
	pcommit(t, repo, "two.txt", "c\n", "two c", "demo:x-impl-2/01")
	pcommit(t, repo, "two.txt", "d\n", "two d", "demo:x-impl-2/02")
	pgit(t, repo, "checkout", "main")
	pcommit(t, repo, "trunk.txt", "t\n", "trunk moves", "")
}

func TestProbeStartingPoint(t *testing.T) {
	root := os.Getenv("PROBE_DIR")
	if root == "" {
		t.Skip("PROBE_DIR is not set")
	}
	merges := map[string]func(repo string){
		"squash": func(repo string) {
			pgit(t, repo, "merge", "--squash", "x-impl-1")
			pgit(t, repo, "commit", "-m", "Slice 1 (#1)\n\n* one a\n\nRalph-Loop-Ticket: demo:x-impl-1/01\n\n* one b\n\nRalph-Loop-Ticket: demo:x-impl-1/02")
		},
		"merge-commit": func(repo string) {
			pgit(t, repo, "merge", "--no-ff", "x-impl-1", "-m", "Merge pull request #1 from demo/x-impl-1")
		},
		"rebase-merge": func(repo string) {
			pgit(t, repo, "checkout", "-b", "gh-rebase", "x-impl-1")
			pgit(t, repo, "rebase", "--force-rebase", "main")
			pgit(t, repo, "checkout", "main")
			pgit(t, repo, "merge", "--ff-only", "gh-rebase")
			pgit(t, repo, "branch", "-D", "gh-rebase")
		},
	}
	epic := &tickets.Epic{Name: "x-impl-2"}
	for _, kind := range []string{"squash", "merge-commit", "rebase-merge"} {
		repo := filepath.Join(root, kind)
		if err := os.RemoveAll(repo); err != nil {
			t.Fatal(err)
		}
		pstacked(t, repo)
		slice1 := pgit(t, repo, "rev-parse", "x-impl-1")
		merges[kind](repo)

		point, err := merge.StartingPoint(repo, "main", "x-impl-2", epic)
		t.Logf("%s: StartingPoint=%q err=%v", kind, point, err)
		t.Logf("%s: main..x-impl-2 = %q", kind, pgit(t, repo, "log", "--format=%s", "main..x-impl-2"))

		// Control: with the ref gx writes on a squash, the same repo finds it.
		pgit(t, repo, "update-ref", "refs/gx/squashed/x-impl-1", slice1)
		control, err := merge.StartingPoint(repo, "main", "x-impl-2", epic)
		t.Logf("%s: control with squashed ref: is Slice 1 tip=%v err=%v", kind, control == slice1, err)
		pgit(t, repo, "update-ref", "-d", "refs/gx/squashed/x-impl-1")

		// The ci-fix and Merge ticket finish check, against trunk.
		scratch := fixture.WriteEpic(t, "x-impl-2", map[string]string{
			"01-a.md": "---\nid: \"01\"\nstatus: claimed\niteration_status: finished\ntype: ci-fix\n---\n# A\n",
		})
		epics, err := tickets.Load(scratch)
		if err != nil {
			t.Fatal(err)
		}
		k, fault, err := ralphloop.MergeFinishFault(deps.DefaultDeps(), ralphloop.OneIteration{
			RepoDir: repo, Epic: "x-impl-2", ScratchDir: scratch, Ticket: epics[0].Tickets[0],
		}, repo, "main")
		t.Logf("%s: MergeFinishFault kind=%q fault=%q err=%v", kind, k, fault, err)

		// The command a Merge ticket with no starting point runs: a plain rebase.
		pgit(t, repo, "checkout", "-b", "plain", "x-impl-2")
		cmd := exec.Command("git", "rebase", "main")
		cmd.Dir = repo
		out, err := cmd.CombinedOutput()
		t.Logf("%s: plain `git rebase main` err=%v", kind, err)
		if err != nil {
			t.Logf("%s: plain rebase output: %s", kind, out)
			pgit(t, repo, "rebase", "--abort")
		} else {
			t.Logf("%s: plain rebase: main..plain = %q", kind, pgit(t, repo, "log", "--format=%s", "main..plain"))
		}

		// The rebase step of "Rebase on main", with its merge-base old base.
		pgit(t, repo, "checkout", "x-impl-2")
		err = deps.RebaseFeatureBranch(deps.FeatureRebase{
			Dir: repo, Trunk: "main", OldBase: pgit(t, repo, "merge-base", "x-impl-2", "main"),
			Resolve: func() error { return errors.New("conflict agent needed") },
		})
		t.Logf("%s: RebaseFeatureBranch err=%v", kind, err)
		t.Logf("%s: after: main..x-impl-2 = %q", kind, pgit(t, repo, "log", "--format=%s", "main..x-impl-2"))
	}
}
```

2. Run it, then delete the file:

```sh
PROBE_DIR=/path/to/empty/scratch gx brief go-test ./ralphloop/stackedtest -run TestProbeStartingPoint -v -count=1
```
