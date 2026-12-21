# Chat worktree tools today (gx:small-tasks/01)

Question: what does gx offer today, with no new code, for each step of a chat's worktree life?
Source tree: `main` at 3287469ec (read-only). Installed `gx` was used only for `--help`.

## Summary

| Step | Today | Main source |
| --- | --- | --- |
| 1. Worktree for a chat already running on trunk | No gx verb moves a running chat. Only `git worktree add` (or the TUI `gx worktrees`) makes the worktree, and the chat keeps its old dir. A new chat in a new worktree is a chat draft with folder `worktree`, or `gx agents create --worktree <name>`. | `server/sessions/sessions.go:228`, `server/chatdrafts/start.go:77` |
| 2. Merge a non-epic branch | `gx merge <branch>` works for it. It refuses only a few cases (below). | `cmd/gitops/merge.go:38` |
| 3. PR for a non-epic branch | No gx verb. Only `gh pr create`. The Delivery setting is read for epics only. | `server/prflow/create.go:45`, `git/pr/write.go:21` |
| 4. Remove a chat's worktree and branch | Web Cleanup page (or `gx server cleanup-remove`) for a merged branch, `gx server cleanup-remove-unmerged` for an unmerged one (keeps the branch). `gx cleanup scan` does see chat branches, as kind `other`. | `server/cleanup/write.go:146`, `cleanupscan/worktrees.go:223` |

## 1. Making a worktree and branch

### A chat already running on trunk

- No gx verb or web action changes the folder of a running session. Its folder is `Meta.Dir`, set at
  creation (`server/sessions/sessions.go:127-131`, `meta.Dir = dir` at line 160). I found no route
  or CLI command that edits it. Searched: `server/sessions/*.go`, `gx agents --help` (commands:
  answer, chat, create, drafts, focus, interrupt, keys, prompt and others; none moves a session),
  and `gx server --help`.
- To make the worktree and branch by hand:
  - `git worktree add -b <name> <repo.LinkedWorktreeDir()>/<name> <trunk>`. This is what gx runs
    itself: `git.AddWorktree` runs `worktree add -b <newName> <newPath> <fromRef>`
    (`git/worktree.go:139-148`).
  - TUI: `gx worktrees` opens the worktree UI, whose new-worktree action calls
    `git.AddWorktree(repo, newName, newPath, repo.Trunk)` (`ui/worktrees/worktree_create.go:22`).
    `gx worktrees --help` lists only `list`, `abs-path` and `clone` as sub-commands; create is TUI
    only.
- The running chat does not follow. Its Worktree diff and its resume use `Meta.Dir`
  (`server/diff/worktree.go:102`, `server/sessions/sessionresume.go:96`), so they keep pointing at
  the trunk checkout. A chat that runs `git worktree add` and `cd`s into it changes only its own
  shell. gx's record of the chat's folder stays the old one. This is inferred from the code above,
  not tested.

### A new chat draft in a new worktree

- Web: the chat draft's folder picker. `webui/src/design/ChatDraftSettings.tsx:84-121` has a
  `WorktreePicker`; "+ Create worktree" sets `{ folder: "worktree", worktree: <name> }`.
- Server: `resolveFolder` for `ChatDraftFolderWorktree` sets `d.Dir = ""` and `d.Worktree`, with a
  default name from `defaultWorktree(d.Name, d.ID)` when none is typed
  (`server/chatdrafts/chatdrafts.go:269-276`). It creates nothing on disk yet.
- On Start, `c.AddWorktree(d.Project, d.Worktree)` runs (`server/chatdrafts/start.go:77-83`). It is
  `draftworktree.AddUnused(s.projects, s.sessions.AddSessionWorktree)`
  (`server/chatdraftsdeps.go:17`):
  - `AddUnused` first refuses when the folder or the local branch of that name exists
    (`server/chatdrafts/draftworktree/draftworktree.go:20-56`).
  - `AddSessionWorktree` then makes `<linked worktree dir>/<name>` on new branch `<name>` from the
    project's trunk (`server/sessions/sessions.go:228-249`). It refuses a non-local name.
- A failed Start removes the worktree it made, but only when it has no uncommitted file and no
  commit trunk lacks. Otherwise it keeps it and says so in `start_error`
  (`draftworktree.Remove`, `draftworktree.go:72-103`; `startFailed`, `server/chatdrafts/start.go:136-157`).
- CLI equivalent: `gx agents create --project <name> --worktree <name> [--prompt <text>]`. Help text:
  "--worktree string   make a new worktree from trunk with this name and run there". It goes through
  `CreateSession`, which calls the same `AddSessionWorktree` (`server/sessions/sessions.go:157-164`).
  It sets `MadeWorktree` (line 130), which only affects the trust flag (`sessions.go:409`).
- Difference from the running-chat case: the draft or `--worktree` path gives the chat the new
  folder from the start, so its Worktree diff and resume point at the worktree.

## 2. Merging a non-epic branch onto trunk

- Command: `gx merge <branch>` (`gx merge --help`: "squash ticket commits, then fast-forward-only
  merge a branch/worktree onto trunk"; flag `--json`). `<branch>` may be a worktree directory name
  or a branch name (`resolveMergeBranch`, `cmd/gitops/merge.go:139-146`).
- It works for a chat's branch. `findBranchEpic` returns nil for a branch of no epic
  (`cmd/gitops/merge.go:99-124`); every epic-only step is then skipped:
  - the PR refusal needs `epic != nil` (line 58);
  - `SquashEpicBranch` takes `epic` as nil and leaves a branch alone when it has fewer than two own
    commits or no ticket trailer line (`ralphloop/merge/squash.go:19-47`), so a plain chat branch is
    not squashed;
  - `stampMergedEpic(nil)` does nothing (lines 128-133).
- The core is `history.MergeBranchInto` (`git/history/merge.go:29-55`): fast-forward only, into the
  trunk. It runs `git merge --ff-only` in trunk's worktree when trunk is checked out there
  (`merge.go:42-43`, `MergeFastForward` line 91), else moves the ref with `update-ref`
  (`fastForwardRef`, line 76). It never rebases, never pushes, never moves another branch.
- It refuses or stops on:
  - not inside a git repo (`merge.go:40-42`);
  - a missing target branch: `target branch "<trunk>" does not exist` (`git/history/merge.go:34`);
  - an unresolved trunk (`git.ErrTrunkNotResolved`, `merge.go:30-31`);
  - an epic that has a PR: "merge it on GitHub" (`cmd/gitops/merge.go:58-60`; not a chat branch);
  - a branch that is not a fast-forward of trunk: it is not an error. The result is
    `status: needs_rebase` with `branch`, `target`, `worktree_path` and `starting_point`
    (`merge.go:77-85`). Nothing is changed.
  - any other git failure (for example a dirty trunk worktree that blocks `git merge --ff-only`)
    comes back as an error. That last case is inferred from `MergeFastForward` returning non-ancestor
    failures as `err`; I did not run it.
- `gx merge` does not read the project's Delivery setting: `rg -i delivery` over `cmd/gitops`,
  `ralphloop/merge` and `git/history` finds nothing. So it merges in a `pr` project too.
- It does not remove the worktree or the branch afterwards (nothing in `runMerge` does).
- Skill `gx-merge` (`skills/gx-merge/SKILL.md`), manual mode `/gx-merge <branch>`:
  - Step 1 runs `gx merge <branch> --json`. On `needs_rebase` it rebases, runs
    `gx check --since <target>`, fixes failures with subagents, then runs `gx merge <branch>` again
    (Steps 2-5).
  - Stops: `<branch> has no worktree, so gx-merge can't rebase it` (Step 2), a dirty feature
    worktree, an unresolvable rebase conflict, checks that still fail after the fixer.
  - It never pushes.
  - It is written for epics (ticket mode reads a `type: merge` ticket) but manual mode takes any
    branch. A chat made with a worktree has one, so Step 2 passes.

## 3. A GitHub PR for a non-epic branch

- gx has no verb for it. Verbs I checked with `--help`: `gx --help` (no `pr` verb; `gx prs` is "open
  the PRs UI", a viewer), `gx push` ("push the current branch (with divergence handling)"),
  `gx merge`. The only `gh pr create` in the code is `Runner.CreateDraft`
  (`git/pr/write.go:21`), and its only caller is the epic PR flow (`server/prflow/open.go:182`).
  `rg 'pr create'` over non-test Go found nothing else.
- The server's Create PR route is epic only: `POST /v1/epics/create-pr` (`server/prflow/create.go:37`).
  `Create` needs a `project:epic` address, a loaded epic with tickets and a complete epic, and it
  refuses an Initiative, a map, a backlog, the one-offs inbox, an already merged epic, an epic with
  a PR and an incomplete epic (`server/prflow/create.go:45-71`). A chat branch fits none of these.
- Delivery (`merge` or `pr`) applies to epics only:
  - Definition: "how a complete epic's branch reaches Trunk" (`GLOSSARY.md:1081`). Setting entry
    in `config/registry/entries_project.go:26-27`; reader `ProjectFile.DeliveryIsPR`
    (`config/ticket_store.go:114`).
  - Readers: `Merger.AutoFFMerge` (an epic's auto-merge, `server/merge/merger.go:70-82`),
    `Merger.Delivery` (`merger.go:87-94`), the mark-merged route (`server/merge/markmerged.go:45`),
    the PR watcher's auto-PR targets, "each Awaiting PR epic" (`server/prwatch.go:78-95`) and the
    stale pr-text cleanup (`server/prwatch.go:119-126`). All work on epics.
  - Not read by `gx merge`, `gx push`, chat drafts or the cleanup code.
- So for a chat branch the options today are:
  - `git push origin <branch>` (or `gx push` from inside the worktree), then `gh pr create`
    (outside gx, run by hand);
  - `gh pr create` is not wrapped by any gx command. I did not run it.
- Whether gx's PR watcher shows or tracks a PR on a non-epic branch: not found in the code I read
  (`server/prflow` is keyed by epic). Unknown.

## 4. Removing a chat's worktree and branch

### What removes it

- Web: the Cleanup page (`webui/src/cleanup/CleanupPage.tsx`). Routes
  `POST /v1/cleanup/remove-worktree` and `POST /v1/cleanup/remove-unmerged-worktree`
  (`server/cleanup/cleanup.go:77-78`). The row's one button comes from `worktreeAction`
  (`server/cleanup/cleanup.go:189-204`):
  - branch proven merged and has a worktree: "merged remove" (worktree, then the branch);
  - branch proven merged and no worktree: "merged delete";
  - unmerged, has a worktree, clean and no live session: "unmerged remove" (keeps the branch);
  - anything else: no button, or the cleanup agent.
- CLI mirrors, all through the server: `gx server cleanup-remove --project <p> --branch <b>`
  ("Remove a merged branch's worktree, then the branch"), `gx server cleanup-delete`,
  `gx server cleanup-remove-unmerged` ("Remove an unmerged branch's clean, idle worktree and keep the
  branch"). Their `--help` shows `--branch`, `--project`, `--json`.
- `merged` means ancestry, a cherry-pick match or a squash match against trunk
  (`cleanupscan/merged.go:24-45`). `-d` or `-D` is chosen from that proof.
- Other ways: `git worktree remove <path>` and `git branch -d/-D <branch>` by hand; the TUI
  `gx worktrees` delete, which force-removes the worktree and force-deletes the branch
  (`ui/worktrees/modal/delete_progress.go:19-29`, `RemoveWorktree(..., true)` then
  `DeleteLocalBranch(..., true)`). The TUI path has no merged proof and no live-session check.
- A failed chat draft Start removes its own fresh worktree and branch with `draftworktree.Remove`
  when it has no change (see step 1). That is not available for a started chat.

### The running session

- gx does not stop the session when its worktree goes. I found no code that watches the session's
  dir or ends a session for a missing dir. The only dir check is on resume.
- The write routes differ on live sessions:
  - Unmerged remove refuses a live session: reason `cleanup-live-session`, "session <id> is live in
    the worktree" (`server/cleanup/write.go:100-128`, `liveSessionIn` at 130). The row also has no
    button (`worktreeAction` takes `live`).
  - Merged remove does not check live sessions. `actLocked` (`write.go:146-177`) checks only that the
    row exists, the worktree state and that the branch is still proven merged. The comment above
    `worktreeAction` says "A proven merge ignores Active and TicketDone, as the write routes do."
    I found no live-session test for the merged path (the only live test is
    `TestCleanupWrite_UnmergedWorktreeWithALiveSessionIsRefused`, `write_test.go:271`). So a merged
    chat branch whose chat still runs can be removed. That is a finding, not a tested result.
  - Neither route forces: `git.RemoveWorktree(..., false)` leaves git's own refusal for a dirty tree
    (`write.go:123`, `write.go:165`).
- What the running process does when its cwd is deleted: unknown. gx has no code for it, and I did
  not run it.
- Resume after the chat exits: refused with reason `dir-gone`, message "dir is gone"
  (`server/sessions/sessionresume.go:96-97`; `ReasonSessionDirGone` in `webui/src/generated/server.ts`).
  `webui/src/design/FailureBanner.tsx:138` handles that reason for the Design failure banner. Whether
  the chat page has a banner for it: not checked.

### Worktree diff and the web pages

- Worktree diff: `GET /v1/diff/worktree?target=chat:<id>` resolves the chat's `Dir` and then
  `sameRepo` (`server/diff/worktree.go:47-50`). `sameRepo` returns false when `os.Stat(dir)` fails
  (`worktree.go:192-195`), so the answer is `reason: no_worktree` (`diffwire.DiffNoWorktree`).
  The Diff page shows a muted "No worktree" notice: "<target> has no worktree of this project to
  diff." (`webui/src/diff/DiffPage.tsx:577-593`). The chat's committed work is then only on the
  branch, if the branch was kept. After the branch is deleted too, the commits are gone from every
  ref (merged ones are on trunk).
- Other web pages: the chat page, sidebar and Cleanup page read the session list and the project
  worktree list. I did not trace each page for a removed dir; beyond the Diff notice and the resume
  refusal above, their behaviour is unknown.

### Does `gx cleanup scan` see chat branches?

- Yes. `scanWorktrees` classifies every local branch except trunk (`isScannableBranch`,
  `cleanupscan/worktrees.go:99-102`). A branch that is not an iteration branch and not an epic's
  name or branch name becomes `Kind: "other"` (`worktrees.go:215-224`). A chat branch is therefore
  `other`, with `merged` from `CheckMerged`, `active` (a commit in the last 48 hours or uncommitted
  changes, `worktrees.go:17`) and `recommendation: delete` when it is merged and not active
  (`worktrees.go:231-234`).
- `gx cleanup scan` (`--json`) only reports. There is no write verb under `gx cleanup`
  (`gx cleanup --help` lists only `scan`); the writes are the `gx server cleanup-*` commands and the
  Cleanup page.
- The scan does not know a branch belongs to a chat. It has no session field; the live-session
  flag is added only in the server's cleanup report (`server/cleanup/cleanup.go:149-165`), where it
  just removes the "unmerged remove" button.

## Probe commands

Only read-only `--help` calls and source reads were used. No command wrote to the live gx server.

```sh
gx tickets show gx:small-tasks/01
gx --help
gx merge --help
gx worktrees --help
gx worktrees list --help
gx worktrees clone --help
gx cleanup --help
gx cleanup scan --help
gx prs --help
gx push --help
gx server --help
gx server diff-worktree --help
gx server cleanup --help
gx server cleanup-remove --help
gx agents --help
gx agents create --help
gx agents drafts --help
```

Source reads: `rg` and `fd` over the repo checkout at `main` (3287469ec), for example
`rg -n "pr create" --glob '*.go'` and `rg -n -i "delivery" cmd/gitops ralphloop/merge git/history`.

## Not tested

- What the running agent process does after its cwd is deleted.
- That `gx merge` fails on a dirty trunk worktree (inferred from code).
- The chat page and sidebar for a chat whose worktree is gone.
- Whether the PR watcher tracks a PR on a non-epic branch.
