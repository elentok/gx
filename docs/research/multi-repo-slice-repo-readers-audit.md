# Audit: code that reads a project's repo (Slice in a secondary repo)

Ticket: `gx:multi-repo-project-slice-in-secondary-repo/01`. Checked on the code of
branch `multi-repo-project-slice-in-secondary-repo-design` at commit `3f8450c0a`
(2026-12-19). Paths are repo-relative. Non-test code only.

Classes:

- **Epic** = must use the epic's repo (the primary repo when the epic names none).
- **Primary** = right to keep the primary repo.
- **Refuse** = must refuse a secondary-repo epic (or be unreachable for one).
- **Project-only** = reads the project directory or project-wide settings, not a repo path. No change for repos.
- "Epic at hand" = the function already has the epic name, address or epic struct. "Project name only" = it has only the project name.

## Summary

- `(*projects.Registry).Of` has **27** non-test callers (confirmed by `rg`). Class counts: Epic 16, Primary 4, Project-only 4, Slice-list (Epic once the Slice epic exists, else Primary) 2, test seam 1.
- **No place needs Refuse for the claim/worktree/land/PR/recovery path.** Every one of those has the epic at hand, so the clean fix is to use the epic's repo, not to refuse. Refuse is only right for surfaces that act on the primary repo by design (Designs, chat drafts, Design sessions, Judges): they take a project or a map, never an impl epic, so they are not reached by a secondary-repo Slice. See "Refuse list".
- Several dozen further places read `pf.Repo` directly or through `ticketgit.ProjectRepoRoot` / `TrunkCheckout` / `tickets.ProjectDir`. They are listed in the tables below.
- **One seam fixes most repo-keyed code:** `ticketgit.Trunk(projectDir, repoRoot)` already receives the repo root from all ~20 callers, but it ignores which repo it is and always returns the project's one `trunk`. Making it repo-aware (primary: `project.json` `trunk`; secondary: its own `trunk`; else detected default) fixes trunk for every caller with no signature change.
- **Trunk locks are already safe.** They are keyed by `(repo path string, trunk or "epic:<root>")`. A primary and a secondary repo land in parallel. One caveat: the key uses the raw path string, not a canonical path.

## Surprises that change the design

1. **The ticket agent's own CLI cannot find the project from a secondary repo's folder.** `tickets.ProjectDir` (`tickets/store.go:19-36`) matches only `pf.Repo`. `tickets.RootIn` and `RootForDirs` (`tickets/store.go:114-139`) call it. So, in an agent's worktree of a secondary repo, `gx tickets` short addresses (`01`), `gx tickets epics`, `gx check` (project checks, affected-verify, trunk), `gx merge` (`cmd/gitops/merge.go:104`), `ticketgit.TrunkIn` and the TUI all get `ErrNoProject`. The scope note says ticket agents come later, but a Slice in a secondary repo runs a ticket agent in a secondary-repo worktree, so the Slice cannot finish without this. Clean fix: the reverse lookup `folder -> project` must match any registered repo of the project (primary and secondaries); `TrunkIn` must then resolve the trunk of that specific repo.
2. **The finish guard silently passes for a secondary-repo Slice.** `cmd/tickets/tickets_finish_guard.go:60-76` (`checkFinishedGuard`) reads `pf.Repo`, lists the primary repo's worktrees, finds no iteration worktree for the branch (`if wt == ""`, line 74), and `return nil`s. No error. The guard is skipped. Clean fix: the guard has the epic dir, so it must look in the epic's repo.
3. **Trunk-conflict hold compares trunk names across repos.** `server/merge/epicmerge_root.go:101-113` (`trunkConflictHolder`) takes one `repo` and compares the `target` branch name of every epic in the project. After the change, an epic in the secondary repo with target `main` would match a primary-repo epic with target `main` and one would wait for the other's trunk-conflict ticket. Clean fix: compare `(repo, target)`, not `target` alone, with each epic's own repo. Same for `RetryHeldMerge` (`:117-129`), which passes one `repo` for all epics.
4. **`Registry.WorktreeDir(project)` (`server/projects/projects.go:223-256`) is one directory per project**, the primary repo's `.worktrees`-like dir. Eleven callers join it with an epic or ticket id. For a secondary-repo Slice these build a path in the wrong repo. The worktree creation code itself is fine (it takes `RepoDir` and asks git, `ralphloop/deps/deps.go:557-562`), so the secondary worktrees are created in the secondary repo's own dir; only the readers are wrong. See "Worktree".
5. **Delivery (`merge` or `pr`) is one value per project** (`config.ProjectFile.Delivery`, read by `server/prwatch.go:89,123`, `server/merge/merger.go:67`, `server/merge/markmerged.go:45`). A secondary repo with no GitHub remote in a `pr` project would block at the PR step. The decision "merge or PR, the same way" needs a rule for a secondary repo that has no GitHub origin; the current block message is `this repo has no origin remote` (`git/pr/read.go:28-32`), which is acceptable as the refusal.
6. **Claim gates are project-keyed**, not repo-keyed: `UnavailablePath` (`server/projects/unavailable.go:44-52`), `FreshHeldDisk` (`server/disk/diskwatch.go:299-310`) and `TrunkMissing` (`server/merge/missingtrunk.go:120-145`) look only at the primary repo. A missing secondary repo, a full secondary disk or a missing secondary trunk is not caught at the gate. It surfaces later as a failed `ResolveBase`. This is ticket 03's question; the gates are where the answer lands.
7. **The PR watcher groups targets by project** (`server/prflow/watcher.go:231-250`) and polls with one `Dir` and one cached `owner/repo` per project (`:302-312`, `:366-381`). A project with a primary and a secondary repo on different GitHub repositories polls the wrong one. Outage state (`w.down[project]`) is also per project, so a GitHub outage in one repo marks the other repo's views unreachable.
8. **`FindTicket` is a single choke point** (`server/ticketwrite/find.go:15-40`). It builds the `queue.TicketRef{Repo}` that manual start, retry, cancel, block and recovery planning use. It has the loaded epics, so one resolver there fixes five paths.

## Recommended seam (what the audit shows)

- Add one resolver next to `Of`: `OfEpic(project, epicName) (dir, repo, err)` (or `Of` plus an epic argument). Primary repo when the epic names none. The 16 Epic-class `Of` callers all have the epic at hand, so each becomes a one-line change.
- Keep `Of(project)` for the Primary class (4 callers) and `Dir(project)` for the Project-only class.
- Make `ticketgit.Trunk` repo-aware (surprise note above).
- Replace `Registry.WorktreeDir(project)` by a per-epic `WorktreeDirOf(project, epic)`; keep the project-level one for tips/disk (all repos).
- Split the reverse lookup: `ProjectDir(folder)` matches any registered repo of any project; `TrunkIn(folder)` resolves the trunk of that repo.
- The PR host's `RepoDir(project)` (`server/prwatch.go:220-226`) must become `RepoDir(project, epic)`, and the watcher must group by repo, not by project.

## Class table for `(*projects.Registry).Of` (27 callers)

| # | file:line | what it does with the repo | class | why / clean behaviour |
|---|---|---|---|---|
| 1 | `server/sched/claim.go:507` | `claimInRoot`: gets `projectDir, repo`; passes `repo` to `pick`, `Launcher.claim` -> `ResolveBase`, `RepoDir` of the worktree (`run.go:177`), saved in the run (`run.go:93`) | Epic | claim; `addr.Epic` at hand (the epic is looked up right below). Look the epic up first, then take its repo. |
| 2 | `server/sched/baseref.go:84` | `MergeTarget(addr)`: `EpicRefs(..., repo)` for a trunk/target | Epic | claim; `addr` has the epic. Today `MergeTargetTip(addr, repo)` (`:97`) takes a repo from the caller but calls `MergeTarget`, which looks it up again: two sources of truth. Use the one the caller has. |
| 3 | `server/sched/gatewatch.go:79` | `dir` only (reads the run log) | Project-only | `_` repo ignored. |
| 4 | `server/merge/epicmerge_root.go:47` | `CompleteRootIfDone`: land when all done; `repo` goes to `EpicRefs`, `Trunks.Lock(repo, ...)`, `mergeEpic` | Epic | land; `root.Epic` at hand. |
| 5 | `server/merge/epicmerge.go:110` | `loadMergeEpic`: `repo` kept in `mergeEpicRef`, used by manual merge, stash merge, mark merged | Epic | land; epic parsed from `req.Address` just above. |
| 6 | `server/merge/prtrunk.go:31` | `syncTrunk`: fast-forward trunk after a PR merged; `Trunks.Lock(repo, target)` | Epic | land (PR); `root.Epic` at hand. |
| 7 | `server/merge/mergefork.go:80` | `ForkPRMerge`: fork a PR merge ticket | Epic | land (PR); `root.Epic` at hand. |
| 8 | `server/merge/handmerged.go:109` | `stampIfMerged`: is the epic branch an ancestor of target; `Trunks.TryLock(repo, target)` | Epic | land (hand merge detection); `e` at hand. |
| 9 | `server/merge/trunkconflict_finish.go:39` | `git.DeleteRef(repo, backupRef)` | Epic | land; the backup ref lives in the epic's repo; `addr.Epic` at hand. |
| 10 | `server/merge/worktree_removal.go:30` | post-merge removal of the feature worktree; `repoDir` for the lock and for git | Epic | land cleanup; `root.Epic` at hand. Also uses `WorktreeDir(project)` (`:34`) and `TrunkCheckout(project)` (`:42`), both primary. |
| 11 | `server/merge/iterationmode.go:134` | `targetCheckout`: the checkout where the epic's target is, for trunk-conflict tickets | Epic | land; `addr.Epic` at hand. |
| 12 | `server/merge/mergerecover.go:67` | merge recovery: `repo` for `DefaultVerifyRun` | Epic | recovery; `epicPath` is at hand. Only the project name comes from `projectDir`. |
| 13 | `server/merge/latefinish.go:170` | late finish adoption: `repo` into the `TrackedRun` | Epic | recovery; `addr.Epic` at hand. Also `WorktreeDir(project)` at `:156`. |
| 14 | `server/merge/seams.go:51` | `HoldTrunkLock(project, trunk)`: test seam | Test seam | takes only project + trunk. Add a repo or epic argument. Not product code. |
| 15 | `server/recovery/recovery.go:120` | `planEpicRecovery`: builds a `TicketRef{Repo}` for an epic-level failure | Epic | recovery; `root.Epic` at hand. |
| 16 | `server/recovery/replay.go:70` | `Replay`: builds a `TicketRef{Repo}` for each pending failure | Epic | recovery; `root.Epic` at hand. |
| 17 | `server/ticketwrite/find.go:20` | `FindTicket`: `TicketRef{ProjectDir, Repo}` used by start, retry, cancel, block, recovery planning (`recovery.go:94,293,437`, `verbs.go:243`) | Epic | claim and recovery; `addr.Epic` at hand and epics are loaded on the next line. One fix here covers five paths. |
| 18 | `server/ticketops/repair.go:171` | `epicTarget`: default `cwd` for repair verbs is the repo | Epic | recovery (repair); `epic`, `id` at hand. A repair verb run from the primary repo against a secondary epic would act in the wrong repo. |
| 19 | `server/slicereorder/slicereorder.go:143` | `Started(e, archived, repo, branch)`: branch exists in the repo | Epic when the Slice epic exists, else Primary | other (Design slice list). For a started Slice in a secondary repo the branch is in that repo. The Slice's repo is on its epic. |
| 20 | `server/epicsdeps.go:89` | `RepoOf(project)` for the epic detail's slice arrows (`epics/slicelist.go:68-80`, `epics/epicdetail.go:88`) | Epic when the Slice epic exists, else Primary | review pages; project name only today, but the callback is called per Slice in `fillArrows`, so the epic is at hand one level up. |
| 21 | `server/budget/budget.go:353` | `Stopper.ProjectDir`: dir only | Project-only | |
| 22 | `server/runs.go:46` | `reclaimHost.ProjectDir`: dir only | Project-only | |
| 23 | `server/designs/stats.go:86` | `projectDir` only | Project-only | |
| 24 | `server/designs/designs.go:85` | `Worktrees.ctxOf`: Design worktree in `repo.LinkedWorktreeDir()` | Primary | A Design runs in the primary repo (Initiative Destination). Takes a map epic. |
| 25 | `server/sessions/sessions.go:232` | `AddSessionWorktree(project, name)`: worktree from the project's trunk | Primary | a session worktree is a project action, not a Slice. Project name only; correct. |
| 26 | `server/chatdrafts/draftworktree/draftworktree.go:35` | `leftoverRefusal`: checks folder and branch in the primary repo | Primary | chat drafts: project name only; correct. |
| 27 | `server/chatdrafts/draftworktree/draftworktree.go:73` | `Remove`: removes a draft worktree; `ticketgit.Trunk(projectDir, repo.Root)` | Primary | same. |

Counts: Epic 16 (rows 1, 2, 4-13, 15-18; 16 rows), Primary 4 (24-27), Project-only 4 (3, 21-23), Slice-list 2 (19, 20), test seam 1 (14). 16 + 4 + 4 + 2 + 1 = 27.

## Other places that read the repo directly, by path

### Claim

| file:line | what it does | class | notes |
|---|---|---|---|
| `server/sched/claim.go:495-505` | gates before `Of`: `UnavailablePath(project)`, `FreshHeldDisk(project)`, `TrunkMissing.Get(project)`, `MigrationBlock(project)` | Epic (the first three) | `addr.Epic` at hand. Check the epic's repo path, disk and trunk. Ticket 03 decides the behaviour. |
| `server/projects/unavailable.go:44-52` (`UnavailablePath`, `MissingPath`) | `os.Stat(*pf.Repo)` | Epic | project name only; callers: claim gate and others. Needs a repo argument. |
| `server/disk/diskwatch.go:299-310` (`watchedPaths`) | the project's disks are the primary repo path + Go cache | Epic (and watch all repos) | the disk watcher is per project; it must watch every registered repo's disk, and the claim gate must read the epic's. |
| `server/disk/diskclean.go:62-82` (`cleanWork`) | runs the cleanup command with `dir: *pf.Repo` | Epic (all repos) | cleanup command runs once per repo; add the secondary repos. |
| `server/merge/missingtrunk.go:128-145` (`trunkProblem`) | `ticketgit.Trunk(dir, *pf.Repo)`; sets `TrunkMissing` per project | Epic (all repos) | track per repo; the claim gate reads the epic's repo. |
| `server/sched/baseref.go:55-80` (`RootRefs`) | `ticketgit.Trunk(dir, repo)`; `gitIsAncestor(repo, ...)` | Epic | gets `repo` from its caller. Correct once `Trunk` is repo-aware. |
| `server/sched/baseref.go:131-136` (`CommitlessRef`) and `server/recovery/investigate.go:48` | `RevParse(repo, ...)` | Epic | repo from caller. |
| `server/sched/run.go:55-263` (`Launcher.claim`) | carries `repo` to `RepoDir`, `git.RevParse(repo, ...)`, `Run.Repo` | Epic | correct if `claim` gets the epic's repo. |
| `server/runs/registry.go:83` | saves `Repo` in the run | Epic | already right. A restart is safe: `server/sched/reclaim.go:397,470,492` reads `t.Repo`. |
| `server/budget/budget.go:250`, `server/limits/tokenpoll.go:124`, `server/sched/iterations.go:62` | `IterationIdentity(epic, id, WorktreeDir(project))` to locate the live worktree | Epic | `a.Epic` at hand. Use the run's saved `Cwd` or `Repo` (the run has them), else the epic's repo. |

### Worktree

| file:line | what it does | class | notes |
|---|---|---|---|
| `ralphloop/lifecycle.go:181-222`, `ralphloop/feature.go:39,165`, `ralphloop/commitless.go:30,56`, `ralphloop/worktree/worktree.go:67` | `d.WorktreeDir(o.RepoDir)` -> `git.FindRepo(repoDir).LinkedWorktreeDir()` (`ralphloop/deps/deps.go:557-562`) | Epic (already) | uses the `RepoDir` the caller passes. No lookup. Correct as is. |
| `server/projects/projects.go:223-256` (`Registry.WorktreeDir`) | one dir per project, cached by `project.json` mtime/size | Epic | project name only. 11 callers: `server/budget/budget.go:250`, `server/ticketops/repair.go:601`, `server/propen.go:56`, `server/sched/iterations.go:62`, `server/recovery/verbs.go:143`, `server/limits/tokenpoll.go:124`, `server/merge/latefinish.go:156`, `server/merge/worktree_removal.go:34`, `server/merge/iterationmode.go:99`, `server/merge/epicmerge.go:355`, plus `server/tips/tips.go:80` (lists all projects' dirs; wants all repos). All except tips have the epic at hand. |
| `server/merge/epicmerge.go:355-372` (`ensureFeatureWorktree`) | `filepath.Join(WorktreeDir(project), epic)` then `git.IdentifyDir(repo)` | Epic | gets `repo` but builds the path from the project dir: they disagree for a secondary repo. Take the path from `repo`. |
| `server/merge/iterationmode.go:99` (`prTextMode`) | scratch dir `WorktreeDir(project)/epic` | Epic | |
| `server/diff/worktree.go:150-160` (`ticketTarget`) | `LiveIterationPath(d.WorktreeDir, project, ...)` then `sameRepo(repo, dir)` | Epic | see "Review pages". |
| `server/ticketops/cancel.go:139-141`, `server/ticketops/block.go:137` | `RemoveIterationWorktree(..., ref.Repo, ...)`, `ResumeIteration(RepoDir: run.Repo)` | Epic (already) | use `ref.Repo` / `run.Repo`. Right once `FindTicket` is fixed. |

### Land (merge)

| file:line | what it does | class | notes |
|---|---|---|---|
| `server/merge/merger.go:94-100` (`EpicRefs`) | `RootRefs(project, epics, epic, root, repo)` | Epic | takes `repo`; correct once callers pass the epic's. |
| `server/merge/epicmerge.go:200-245` (`EpicMergeTarget`) and `:269-292` (`projectRepoCache.repoOf(dir)`) | `pf.Repo` cached by `project.json` mtime/size; used for the merge-target label of every ticket in every snapshot; stamp from `RefsStamp(repo, project.json)` | Epic | has the epic `a` at hand. `repoOf(dir)` returns the project's one repo; key the cache by `(dir, epic)` or use the epic's repo. Without it the label says "Merge into main" using the wrong repo, or `""`. |
| `server/merge/epicmerge_root.go:61-77` (`completeEpic`) | `EpicRefs`, `trunkConflictHolder`, `Trunks.Lock(repo, lockKey)` | Epic | see surprise 3. |
| `server/merge/epicmerge_root.go:101-132` (`trunkConflictHolder`, `RetryHeldMerge`) | compares `target` of every epic in the project | Epic | see surprise 3. |
| `server/merge/epicmerge.go:46`, `markmerged.go:63`, `stashmerge.go:46,63`, `worktree_removal.go:57` | `Trunks.Lock(m.repo, target)` | Epic | repo comes from `mergeEpicRef` (row 5). |
| `server/merge/epicmerge.go:41-45` (`epicMergeRefusal`) | `git.RefExists(repo, "refs/heads/"+epic)` | Epic | repo from caller. |
| `server/merge/iterationmode.go:170` | `ticketgit.PlainFolder(s.projectFile(project))` | Primary | a `vcs: none` project has no secondary repos. Refuse a secondary repo on a `vcs: none` project at config time. |
| `server/merge/missingtrunk.go` | see Claim | | |
| `tickets/epicname/epicname.go:77,126-143` (`takenIn`, `repoRoot`) | epic name collision: `BranchExists(repo, name)` and trunk trailer search | Epic | called at creation, when the epic's repo is known (set at creation). Check the epic's repo. Also check the primary repo? No: branches in two repos do not clash. |
| `ralphloop/merge/stacked.go:89` (`ProjectStartingPoint`) | `ticketgit.Trunk(projectDir, repo)` | Epic | takes `repo`; fine once `Trunk` is repo-aware. |
| `server/epicsdeps.go:27-33` (`EpicBranchAhead`) | `ProjectRepoRoot(store, project)` then `EpicRefs`, `CommitsAhead` | Epic | project name only; `e` (the epic) is passed. Review pages. |

### PR

| file:line | what it does | class | notes |
|---|---|---|---|
| `server/prwatch.go:220-226` (`prWatchHost.RepoDir(project)`) | reads `pf.Repo` | Epic | project name only. Used by `prflow.Open` (`server/prflow/open.go:90`), the watcher (`server/prflow/watcher.go:303`). Change to `RepoDir(project, epic)`. |
| `server/propen.go:43-58` (`prOpenHost.RepoDir`, `Trunk`, `Worktree`) | `Trunk(project, repo)`; `Worktree` = `WorktreeDir(project)/epic` | Epic | `Worktree` builds a primary path (pr-text agent reads it). |
| `server/prflow/open.go:90-145` (`Open`) | `pr.Runner{Dir: repoDir}`, `Preflight`, `FindByHead(repo, epic)`, `git push origin <epic>`, `createDraft(base: trunk)` | Epic | `root.Epic` at hand; `Preflight` already reads `origin` of `Dir`, so a repo dir change is enough. |
| `server/prflow/watcher.go:231-250` (`Tick`) | `byProject` grouping | Epic | group by repo. `Target` has `Epic` and `Dir`. |
| `server/prflow/watcher.go:302-312` (`pollProject`) | `RepoDir(project)`, one `pr.Runner{Dir}` | Epic | needs the repo per target. |
| `server/prflow/watcher.go:366-381` (`repoOf`, `w.repos[project]`) | cache of `owner/repo` per project | Epic | key by repo dir. |
| `server/prflow/watcher.go:386-415` (`outage`, `recovered`, `w.down[project]`) | outage per project | Epic | key by repo so one repo's outage does not mark the other's views. |
| `git/pr/read.go:22-46` (`Preflight`) | `git remote get-url origin` in `r.Dir`, `gh repo view` | Epic (already) | per `Dir`, no project assumption. Fine as is. |
| `server/prwatch.go:56-76` (`Watched`), `:81-108` (`AutoPR`) | targets from `idx.EpicsOf(dir)`; delivery from `pf.DeliveryIsPR()` | Project-only | delivery is per project (surprise 5). |
| `server/merge/prtrunk.go:31` and `mergefork.go:80` | see `Of` table | Epic | |

### Recovery

| file:line | what it does | class | notes |
|---|---|---|---|
| `server/recovery/recovery.go:120`, `replay.go:70`, `server/ticketwrite/find.go:20`, `server/merge/mergerecover.go:67`, `server/merge/latefinish.go:156,170`, `server/ticketops/repair.go:171` | see `Of` table | Epic | `FindTicket` first. |
| `server/recovery/verbs.go:143` | `WorktreeDir(project)` when `run.Cwd == ""` | Epic | `ref.Repo` is at hand in the closure. |
| `server/sched/reclaim.go:397,470,492` | uses `t.Repo` saved in the run | Epic (already) | restart-safe, as the map notes. |
| `server/ticketops/repair.go:601,314` | `WorktreeDir(project)`; `ReadProjectFile` for landing | Epic | epic at hand. |

### Review pages (Diff, ticket detail)

| file:line | what it does | class | notes |
|---|---|---|---|
| `server/diff/diff.go:73-78` (`repoDir`), `comments.go:98-131,200-211` (`projectRepo`) | every diff route resolves `project` query param to `ProjectRepoRoot(store, project)` | Epic | **The request carries only `project`.** The web must also send the epic (or the repo name). Without it every diff range reads the primary repo (refs unknown, `unavailable` result) and the comment store uses the primary repo. Class: Epic, with a wire change. |
| `server/diff/worktree.go:36-60`, `:140-175` (`ticketTarget`), `:210-215` (`sameRepo`), `:221-240` (`snapshot`) | target worktree must be in the same repo as `repo`; base = merge-base with `Trunk(projectDir, repo)` | Epic | `sameRepo(repo, dir)` fails safe today (shows "no worktree") but is wrong for a secondary Slice. |
| `server/diffdir/diffdir.go:42-70` (`Checker.Qualifies`, `repoRoot`) | marks a chat's dir as diffable when it is in the project's repo | Epic | accepts only the primary repo; extend to all repos of the project. |
| `server/epicsdeps.go:27-33` (`EpicBranchAhead`) | epic card "ahead" count | Epic | |
| `server/epics/epicdetail.go:88-92`, `server/epics/slicelist.go:68-80` | `RepoOf(project)` for Slice arrows | Epic | see row 20. |
| `server/epics/epiccard.go:321` | `Diff.EpicBranchAhead(project, epics, e)` | Epic | |
| `server/hostedfiles/hostedfiles.go:93-110` (`worktreePaths`) | allow-list of every worktree of each project's primary repo | Epic (all repos) | **A file in a secondary-repo worktree cannot be hosted**: not in the allow-list. Add every registered repo. Security-relevant: keep an allow-list, do not make it a prefix match. |
| `server/archive/archive.go:130-145`, `server/cleanup/cleanup.go:104-130` (`repoFor`) | `ProjectRepoRoot(store, project)`; `cleanupscan.ScanEpic/ScanIn(repo)` | Epic | archive has the epic (`target`). A secondary epic scanned against the primary repo reads "no branch": it cannot be archived and its worktrees are never offered for cleanup. Cleanup report: one scan per repo. |

### Other

| file:line | what it does | class | notes |
|---|---|---|---|
| `server/projects/projectedit.go:63-90` (`SetPath`), `projectadd.go:70-90` | uniqueness: no other project has the same `pf.Repo` | Primary (add secondary checks) | a secondary repo path must not equal another project's primary or secondary repo. Same canonical compare (`CanonicalDir`). |
| `server/projects/projectworktrees.go:36-75` (`ListWorktrees`) | one worktree list per project (primary only) | Primary | the Worktrees page; later Milestone (web-shows-repos). |
| `server/projects/checkstatus.go:50-62`, `checksave.go:30-70` | `.gx/` checks of the primary repo, `Trunks.Lock(repo, trunk)` | Primary | project-wide checks config in `project.json`. A secondary repo has no project check config yet. Later. |
| `server/designs/designs.go:85-300` | Design worktree, branch, `BranchExists`, `Trunk(c.projectDir, c.repo.Root)` | Primary (Refuse a secondary-repo map? no) | Designs read the primary. Out of this Milestone. |
| `server/startdesignwire.go:25`, `server/startinitiativewire.go:38`, `server/chatdrafts/chatdrafts.go:237,260`, `server/sessions/fixagent/fixagent.go:155,212`, `ui/tickets/rowactions/start_session.go:101` | `TrunkCheckout(store, project)` | Primary | design / chat / fix-agent session directories. `fixagent.go:212` has `ref.Addr.Project`: a fix agent for a secondary-repo epic would run in the primary checkout. Class Epic for that one; later Milestone. |
| `server/judges/history.go:59`, `checks_at.go:15-60`, `assignment.go:156`, `ready.go:60,81`, `readyaction.go:205` | Judges read `*pf.Repo` for commit history and part checks | Primary | Judges are follow-up checks, project-level. Out of this Milestone. |
| `server/queue/oneoff.go:389-410` | map a cwd to a project by `pf.Repo` roots | Primary | a one-off submitted from a secondary repo's folder lands in `scratch`. Add secondary roots (reverse lookup). |
| `server/index/reads.go:71`, `server/settingsapi/read.go:243`, `cmd/project/project_editconfig.go:120-135` | show `pf.Repo`; edit config | Primary | the project list and settings page; the new section reads the new list. |
| `tickets/candidates/candidates.go:164`, `server/judges/assignment.go:156` | `pf.Repo == nil` means "no git" | Primary | fine. |
| `tickets/store.go:19-36` (`ProjectDir`) | reverse lookup repo root -> project dir | see surprise 1 | |
| `tickets/ticketgit/trunk.go:52-66` (`Trunk`) | project-level `trunk` only | Epic | see recommended seam. |
| `tickets/ticketgit/trunk.go:68-114` (`TrunkIn`, `OpenRepoIn`, `OpenRepoDirs`, `trunkIn`) | reverse lookup, then `Trunk(projectDir, repoRoot)` | Epic | a secondary-repo folder gives `ErrNoProject`, then the detected default branch, existence-checked. Silent fall-through: no wrong data, but the project's `trunk` setting is ignored. |
| `tickets/ticketgit/trunk.go:131-147` (`ProjectRepoRoot`) | project -> primary repo root | Primary | 8 callers; the Epic-class ones are listed above (`epicsdeps`, `diff`, `diffdir`, `archive`, `cleanup`). |
| `tickets/ticketgit/trunk.go:172-205` (`TrunkCheckout`) | primary checkout or trunk worktree | Primary | 14 callers, mostly sessions. |
| `cmd/tickets/tickets_finish_guard.go:60-77` | surprise 2 | Epic | |
| `cmd/gitops/merge.go:104` (`findBranchEpic`) | `tickets.ProjectDir(store, repoRoot)` | Epic | `gx merge` from a secondary repo finds no project, so the epic is not stamped. |
| `cmd/check/check.go:273,302,330` | `RootForDirs`, `TrunkIn` from the cwd | Epic | `gx check` in a secondary-repo worktree gets no project checks and the detected trunk. |
| `check/record.go:115-130,240` | `ResolveProject`, `TrunkIn` | Epic | check records are keyed by project. |
| `cmd/ticketref/ticketref.go:49,88,106,183,336`, `cmd/ticketref/epic_scoped.go:47,68,125`, `cmd/tickets/tickets_epics.go:21`, `cmd/ticketsflow/tickets_follow_up_source.go:63`, `cmd/brief/base.go:133`, `cmd/schedules/dailyrun_red.go:27`, `cmd/doctor/doctor.go:205`, `cmd/config/notify.go:327` | cwd -> project through `RootForDirs` | Epic | see surprise 1. Full addresses `project:epic/NN` keep working (they do not use the cwd). |
| `cmd/evolve/evolve_inputs.go:518-535` (`defaultMerged`) | reads `Ralph-Loop-Ticket` trailers off the epic's branch in the primary repo | Epic | `epic` at hand. A secondary epic reports nothing merged. |
| `cmd/evolve/evolve.go:78`, `cmd/doctor/doctor.go:210` | `Trunk(projectDir, repoRoot)` | Epic | |
| `ui/agents/create/create.go:142`, `ui/status/stagemodal/runner.go:186`, `ui/log/model_data.go:116`, `ui/commit/model*.go`, `ui/worktrees/model_commands.go:15`, `cmd/tui/ui.go:39`, `cleanupscan/scan.go:138` | TUI and cleanup scan: repo from cwd, `OpenRepoIn` | Primary | later Milestone; uses `TrunkIn`, so the same fix applies. |
| `migrations/*` (`helpers.go:29-34,274-276`, `codexevidence.go:71-81`, `grilling.go:65`) | per-project migration steps read the primary repo | Primary | A migration that rewrites epics must not touch a secondary repo. A new epic field needs a migration step (map note). |
| `ralphloop/deps/deps.go:480` (`loadSetup`) | `pf.Checks` setup commands for a worktree | Project-only | applies to every repo of the project today. Per-repo setup is a later question. |
| `tickets/blockedby.go:272`, `tickets/validate.go:15`, `tickets/archive.go:72`, `tickets/loader` | read project.json for policy, not a repo | Project-only | |

## Reverse lookups (`tickets.ProjectDir`, `ticketgit.TrunkIn`, `RootForDirs`)

Callers with a folder (non-test): `ticketgit.trunkIn` (`tickets/ticketgit/trunk.go:106`) and so `TrunkIn`/`OpenRepoIn`/`OpenRepoDirs`; `tickets.RootIn` (`tickets/store.go:132`), which `RootForDirs` wraps; `cmd/gitops/merge.go:104`; `cmd/project/project_editconfig.go:187`.

What happens with a secondary repo's folder:

- `ProjectDir` returns `ErrNoProject` (message: "run `gx project add .`"). That advice is wrong for a registered secondary repo.
- `TrunkIn` swallows it and returns the repo's detected default branch, which can differ from the secondary repo's own configured `trunk`.
- Every CLI command that resolves "the cwd's project" fails or degrades as listed in surprise 1.
- Server code does not use the reverse lookup: it goes project name -> repo (`Of`, `ProjectRepoRoot`). So the claim, land, PR and recovery paths are not affected; the agent's CLI is.

Clean behaviour: `ProjectDir(folder)` matches the primary repo and every secondary repo of every project (secondary paths must then be unique across all projects, see `SetPath`). Add `RepoOf(folder) -> (project dir, repo name)` so `TrunkIn` reads that repo's trunk.

## Trunk locks

- `server/runs/guards.go:90-138`: `TrunkLocks` key = `repo + "\x00" + trunk`. `Lock`, `TryLock`, `Locked`.
- Users: `merge/epicmerge_root.go:83`, `prtrunk.go:48`, `epicmerge.go:46`, `markmerged.go:63`, `stashmerge.go:46,63`, `handmerged.go:117`, `worktree_removal.go:57`, `projects/checksave.go:68`, `seams.go:55`. All pass `repo` and a target name (or `"epic:<root>"` when refs fail).
- A primary and a secondary repo have different repo strings, so they land in parallel safely. Two Slices on the same repo and trunk still serialise, as today.
- Caveat 1: the repo string is `pf.Repo` as stored, not canonical. `tickets.canonicalPath` and `projects.CanonicalDir` exist. Two spellings of one path would not exclude each other. `SetPath` and `Add` store `CanonicalDir`, so it holds today; the new secondary-repo settings form must store the canonical path too.
- Caveat 2: surprise 3 (`trunkConflictHolder`) is the only place where trunk names from different repos can be mixed.
- `Locked()` returns bare trunk names across all repos; it is used only by a test seam (`seams.go:60`).

## PR flow detail

- `prflow.Open` (`server/prflow/open.go:88-160`): everything runs in one `repoDir`: `Preflight` (origin remote, `gh repo view`), `FindByHead`, `git push origin <epic>`, `createDraft`. With `RepoDir(project, epic)` the PR opens on the secondary repo's GitHub repository with no other change.
- Watcher: surprise 7. The poll loop is `Tick` (`watcher.go:229-275`): group by project, one `pr.Runner{Dir}`, one cached `owner/repo`. Needs a per-repo grouping key. `Target` already has `Epic` and `Dir` (the epic dir), so the host can resolve the repo from the epic.
- `git/pr/read.go:22-46` `Preflight` needs no change.
- `CancelStalePRText`, `AutoPR`, `Watched` read project-level delivery: no repo.

## Out of scope for this Milestone (but touched)

Designs, chat drafts, sessions, judges, the Worktrees page, project checks: all Primary.

## Refuse list

Nothing on the claim/worktree/land/PR/recovery/review path needs a refusal. Candidates to refuse or to ignore a secondary-repo epic (each takes a project or a map, not an impl epic):

- Design flows (`server/designs`, `startdesignwire.go`, `startinitiativewire.go`): a Design runs in the primary repo; an impl epic never starts one. No refusal needed; they never see the `repo` field of an impl epic.
- Chat drafts, session worktrees (`draftworktree`, `AddSessionWorktree`): project actions on the primary repo.
- Slice reorder (`slicereorder.go:143`): reorders a Design's slice list. It looks at branch existence only to say "started". It must use the Slice's repo, so a secondary Slice is not shown as "not started" and then reordered.
- Evolve: reads the primary's trailers. A secondary epic reports "nothing merged". Make it use the epic's repo, not refuse.
- Disk cleanup command: runs per repo, not per epic.
- Refuse at config time: a secondary repo on a `vcs: none` project; a secondary repo path equal to another project's primary or secondary repo; a secondary repo that is not a git repo (decision already made).
- Refuse at epic write time: `repo` set after the epic started (decision already made).
- Refuse a one-off in a secondary repo (decision already made: one-off tickets run in the primary repo). The one-off cwd lookup (`queue/oneoff.go:389-410`) must not map a secondary folder to the project and then run the one-off in the primary repo, or it must refuse.

## Probe commands

No live probes. The audit used `rg` and file reads only. To reproduce the counts:

```
REPO=/Users/david/dev/gx/multi-repo-project-slice-in-secondary-repo-design
rg -n --glob '!*_test.go' --type go '(projects|Projects|reg)\.Of\(' "$REPO"
rg -n --glob '!*_test.go' --type go 'ReadProjectFile|ProjectRepoRoot|TrunkCheckout|ticketgit\.Trunk\(' "$REPO"
rg -n --glob '!*_test.go' --type go 'tickets\.ProjectDir\(|ticketgit\.TrunkIn\(|RootForDirs\(' "$REPO"
rg -n --glob '!*_test.go' --type go 'WorktreeDir\(' "$REPO"
rg -n --glob '!*_test.go' --type go 'Trunks\.(Lock|TryLock)' "$REPO"
```
