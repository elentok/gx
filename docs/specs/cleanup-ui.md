# Cleanup page: one place to clean up old work

## Problem Statement

Old work piles up: finished chats, merged epics, old worktrees and branches. The Cleanup page shows
one project at a time, has one button per row, shows no chats, and does not load at all for a
project with one broken worktree record. The full cleanup in a chat spends an agent on work that
code can do. So the Person does not clean up.

## Solution

The Cleanup page lists the leftovers of every project in one list, with a project filter. Items
that gx can prove safe start ticked, and one button with one confirm removes them. Code does all
the work that needs no judgement. An agent, started from the page, only advises on the unclear
items. The ⋮ menu shows how many items are safe.

Words used here:

- **Row**: one piece of work on the page (an epic, a chat, a worktree, a branch).
- **Part**: one thing inside a row (a session, a worktree, a branch, the epic itself).
- **Quiet**: not used for 7 days or more.

## User Stories

1. As a Person, I want one Cleanup page that lists the old work of every project, with a project
   filter, so that I clean up everything in one visit.
2. As a Person, I want the list grouped by verdict and kind, so that hundreds of rows stay readable
   on a desktop and on a phone.
3. As a Person, I want only quiet work listed, so that gx never offers what I still use.
4. As a Person, I want quiet chats and Design sessions ticked, and starred or waiting ones listed
   unticked, so that old chats go without losing one I care about.
5. As a Person, I want a finished, merged epic to be one row with its sessions, worktrees and
   branches, so that one tick closes the whole piece of work.
6. As a Person, I want merged branches and their clean worktrees ticked, so that merged work does
   not pile up.
7. As a Person, I want a local branch that origin has in full to be ticked and checked against
   origin when I press, so that deleting it loses nothing.
8. As a Person, I want a clean worktree of an unmerged branch ticked while its branch stays, so
   that I get the disk space back and keep the work.
9. As a Person, I want detached worktrees and broken worktree records listed by the same rules, so
   that they stop blocking branches.
10. As a Person, I want work that only this Mac holds, and epics that cannot be archived yet, under
    "Your call" with the reason, so that I decide on them myself.
11. As a Person, I want work that is in use left off the list, so that a cleanup never takes a
    folder from under a chat or a running epic.
12. As a Person, I want one button and one confirm that counts what goes and names what is lost, so
    that I know what I agree to.
13. As a Person, I want the cleanup to go on when I leave the page, with its progress shown, so
    that I do not wait for it.
14. As a Person, I want each part checked again when it is removed, and refused rows to stay with
    their reason, so that nothing that changed is lost.
15. As a Person, I want to tick an unclear row by hand and have it removed, so that I can drop work
    I know I do not need.
16. As a Person, I want to ask an agent about a project's unclear rows and see its advice on each,
    so that I can decide without reading diffs.
17. As a Person, I want an "Add code review" button on a finished, unmerged epic with no pull
    request and no code-review ticket, so that I can send it to review without a command.
18. As a Person who types `/gx-cleanup` in a chat, I want it to judge that project's unclear rows
    and remove nothing, so that the chat and the page do one job.
19. As a Person, I want the ⋮ menu to show how many items are safe, so that I remember to clean up.
20. As a Person, I want the page to load even when one project or one worktree is broken, and to
    show what it has while it scans, so that one bad record does not hide everything else.
21. As a Person, I want agents to still read a research or prototype file after its local branch
    was deleted, so that old tickets and Designs keep working.

## Implementation Decisions

### Scope of the change

- The existing Cleanup page, its server package and its scan are extended. No second page.
- Every existing CLI verb and route stays, `gx cleanup scan` and the single-item write verbs
  included. The 7-day quiet rule governs what the list shows and what the batch clean removes. The
  single-item verbs keep today's rules, so removing a small task's worktree right after its merge
  still works.
- Nothing is removed without a press. There is no timer and no schedule.
- The web page's per-row "Remove", "Delete branch" and "Archive" buttons give way to ticks and one
  "Clean up N items" button.

### Verdict rules

One place on the server turns scan facts, epics, sessions and the queue into rows. The page only
draws them. The all-projects list, the menu count, the project report, the agent's list and the
batch clean all use it.

A row's **verdict** is the verdict of its main thing: Safe, Unclear or Your call. It sets the part
of the page the row sits in.

| Thing | Verdict |
| --- | --- |
| Quiet chat or Design session, Exited or Idle | Safe |
| Quiet chat or Design session that is starred or waits for the Person | Your call |
| Quiet chat whose linked worktree has uncommitted changes | Your call |
| Finished epic whose work is on the trunk | Safe (it is archived) |
| Finished epic that a Retro blocks from being archived | Your call, cannot be ticked |
| Finished epic that is not merged and has no pull request | Unclear |
| Branch proven merged, with a clean worktree or none | Safe |
| Unmerged branch that origin has in full, with a clean worktree or none | Safe |
| Clean worktree of another unmerged branch | Safe; the branch stays and is not a part |
| Unmerged `prototype/*` branch that only this Mac holds, and any unmerged `ralph-loop/attic/*` branch | Your call |
| Worktree with uncommitted changes, merged branch or not | Unclear |
| Any other unmerged branch that only this Mac holds | Unclear |
| Worktree record whose folder is gone or holds no files | Safe (the record and the empty folder go; the branch follows its own rule) |
| Worktree record whose folder still holds files, or whose status cannot be read | Unclear |
| Detached worktree, clean, its commit on a local or origin branch | Safe |
| Other detached worktree | Unclear |
| Worktree with a rebase, merge or bisect in progress | Unclear |

**Not listed:** anything not yet quiet; anything a live session is inside (see below); anything of
an epic that is queued or running; a finished epic that waits for its pull request; the feature,
iteration and Design branches and worktrees of every open epic and every epic that waits for its
pull request, pushed or not, except an iteration branch already merged into its epic; a locked
worktree record; the trunk; the repo's main checkout and the branch checked out there. An open epic
is one with unfinished tickets. The standing `one-offs` and follow-ups epics do not count here.

**Live sessions.** A session is inside a folder when its start folder or its linked worktree is
that folder or below it. Every live session hides what it is inside, with one exception: a session
that is itself a ticked part of the same row (quiet, Idle, not starred, not waiting). So a finished
epic with a live session that is working, waiting, starred or recently used is not listed as an
epic; that session still gets its own row by its own rule. The same check, with the linked
worktree, is used by the batch clean and by the single-item writes.

Archive stops sessions by ticket, wherever they run (a Design session past the Branch step runs in
the trunk checkout). So for an epic row the list and the re-check also read Archive's own list of
live sessions, from its dry run. A session on that list that is not a ticked part of the row hides
the epic in the list, and refuses it in the batch clean. The job passes `yes` to Archive only after
this check.

**Waiting for the Person** reads the session's Actionable reason and Blocked state directly. The
existing actionable helper always answers no for a Design session.

**Quiet since.**

- Chat or session: the time of its last status change, else its creation.
- Branch or worktree: the newest of its last commit, the branch's last move and the newest change
  to an uncommitted file. The last move is the newest reflog entry, else the age of the loose ref
  file, else the commit date (a bare repo often has no reflog).
- Epic: its merge time, else the newest of its branch's quiet-since and its newest ticket change.

### Rows and parts

- A finished epic's row is the same unit that Archive acts on: a Design with its Slices is one row.
  Whether it can be archived, and whether its work is on the trunk, come from Archive's own check,
  so the two cannot disagree. The standing `one-offs` and follow-ups epics are never rows.
- In a project with no repo, Archive's check skips its git part. A finished epic there is Safe,
  with the reason "Finished", because there is no branch to lose.
- An epic row holds its Design sessions, its feature, iteration and Design branches, their
  worktrees, and the epic itself.
- A branch with a worktree and no epic is one Worktree row holding both. A branch with no worktree
  is a Branch row. A detached worktree and a broken record are Worktree rows. Chats and Design
  sessions of an open or archived epic are Chat rows.
- A leftover of an archived epic is a row of its own.
- In a Safe row the safe parts are ticked. A part that is not safe stays unticked, and the row says
  which part stays and why. The closed row has a line "Stays: <part> · <reason>". The opened row
  shows the safe parts as plain lines, and the unsafe part with an unticked checkbox and "Stays:
  <reason>" under it. The Person can tick it there. A part used in the last 7 days cannot be ticked.
- A row that cannot be ticked has a disabled checkbox, and a group with no other row has a disabled
  group checkbox. A Retro-blocked row shows the Retro's own message and the "Open the Retro" link.
- In an Unclear or Your call row nothing starts ticked. Ticking the row ticks all its parts.
- A part that stays behind when its epic is archived shows as its own row on the next scan, where
  it gets its own verdict.
- Disk size shows on worktree rows once measured. It is measured only for the open page.

### Page

Grouped by verdict, as the stored mock shows:

- A project filter: "All projects" (the default) and one choice per project. It keeps the
  `?project=` link parameter. Section counts, the button and the confirm cover the filtered project
  only. Ticks in hidden projects are kept.
- "Safe to remove · N" ("Ticked for you. Nothing here holds work you would lose."), "Unclear · N"
  ("Holds work gx cannot judge. An agent can advise.") and "Your call · N" ("Not ticked. Tick what
  you want gone."). A part with no rows does not show.
- In each part, each kind (Epics, Chats, Branches, Worktrees) is one card. Its header has the name,
  the count and one tick for all of it, and opens the card. An open card has a line under the header,
  and its rows are not indented. The space under the last row equals the space above the first.
  Unclear groups start open, the others closed. A group shows 8 rows, then "Show more (N left)".
- A row shows its name, then a second line with the project, the reason, the disk size on a worktree
  row and the age in days, with a dot between them. "Open the Retro" follows the age. An epic row
  opens to its parts.
- "Clean up N items" stays at the bottom, with "Nothing is removed before you confirm." It is
  disabled at 0.
- The page below its header uses two text sizes. 14px: item names, group titles, section titles,
  buttons, notices, the progress text, the confirm dialog and the empty text. 13px: the lines under a
  name, the parts, the advice, the section hints, "Not removed: …" and the agent-working line. The
  shared page header keeps its sizes, and on touch devices the project filter is 16px.
- A new scan result keeps the ticks the Person changed; a new row starts as its rule says.
- A finished, unmerged epic with no pull request and no code-review ticket has an "Add code review"
  button on its row, on its own line under the parts line. With a code-review ticket it has none.

Reason lines: "Finished, work is on main", "Exited", "Idle", "Starred", "Waits for your answer",
"Linked worktree has uncommitted changes", "Merged into main", "Origin has every commit", "Clean",
"Prototype, only on this Mac", "Set aside by a start over, only on this Mac", "Uncommitted changes
in N files", "N commits only on this Mac", "Finished, not merged, no pull request", "Folder is
gone", "Folder is empty", "Folder holds files", "Detached, its commit is on a branch", "Its commit
is on no branch", "A rebase, merge or bisect is in progress", "Cannot be read: <git's message>",
"Finished".
"main" stands for the project's trunk name.

### Scan

- **One merge check** replaces today's per-branch one, for the list, the writes and
  `gx cleanup scan`. It runs its git calls once per repo (ancestry for all branches in one call, one
  patch-id pass over one commit graph, one squash patch id per unmerged branch) and keeps today's
  rules and delete mode. It must give the same verdicts as today's, except for these three, all
  stricter:
  - a branch is not proven merged when the proof is "every commit applied" or "only merge commits"
    and an unmerged merge commit on it has changes of its own (`git log --remerge-diff`). A merge
    commit also counts as having its own change when it has 3 or more parents (git skips the diff
    of those), when git prints no record for it (git can fail and still exit 0), or when the repo's
    git config sets a custom merge driver (it can hide a hand resolution). The check asks git once
    per scan, only about branches that would pass without this rule;
  - patch ids are compared verbatim, so a whitespace-only difference is not merged;
  - a branch with an empty commit is not merged.
- Only facts that never change for a commit id (patch id, merge base of a pair, squash patch id of
  a base and tip) are cached, in memory. Verdicts are worked out on each scan.
- A broken worktree record is that row's problem. The worktree parser reads git's `prunable` line,
  and the scan also checks that the folder has its `.git`, so that it never runs `git status` in a
  broken folder. Any other status failure marks that row "cannot be read". `gx cleanup scan` and the
  existing report and writes gain this too.
- A project with no repo is not a failure: its git part is skipped, and its chats and epics are
  listed.
- The scan uses no network: "origin has it" in the list comes from the last fetched refs.
- At most 8 `git status` calls run at a time, with no optional locks.

### Scan results and freshness

- The server keeps each project's last scan result in memory. Nothing is stored over a restart.
- Opening or reloading the page starts a new scan of every project and shows the last results at
  once.
- Reading the menu count starts a scan only for a project with no result or with one older than 1
  hour. A hidden tab does not ask for the count.
- A removal from the page starts a new scan of that project.
- The project report (`gx server cleanup --project <p>`) waits for a scan when the project has no
  result or one older than 1 hour. The read with no project never waits.
- One scan per project runs at a time; a second request joins it.
- Chats, epics, the queue and advice are read live on every list request.
- Each project is reported as scanning, done or failed, with the reason when it failed. A failed
  project has no rows and adds nothing to the count. It is tried again at the next page open, or
  after 1 hour.

### Page states

- No data yet: the app's full-page spinner.
- Some projects still scanning for the first time: a small spinner and "Still scanning <names>.
  Showing the other projects." With one project chosen it reads "Still scanning <name>.", as the
  filter hides the others. A rescan of a project that has a result shows no notice.
- A failed project: "<project> could not be scanned: <reason>. Its items are not listed. The other
  projects are complete."
- No rows to show and no scan running or failed: "Nothing to clean up. Items show here after 7
  quiet days." With "All projects" chosen it stands alone. With one project chosen, the project
  filter stays above it, so the Person can go back to "All projects".

### Routes

- The reads follow the server API decision record (ADR 0028): each has a CLI verb. The
  all-projects list and the menu count are the existing cleanup read with no project
  (`gx server cleanup` without `--project`), so they add no command.
- "Start a scan" and "start a clean" are new browser-only writes behind the web login, with no CLI
  verb, as ADR 0028 allows. The record names them.
- "Add code review" is a web write that runs the same code as `gx tickets ensure-code-review`.
- The project report (`gx server cleanup --project <p> --json`) also returns that project's rows:
  id, kind, verdict, reason, parts, what would be lost, a state token and the advice.
- One new verb records advice: `gx server cleanup-advise --project <p> --item <id> --state <token>
  --verdict safe|keep --reason <text>`. It works from every harness, because it is a shell command.
  It refuses an unknown row, a row that is not Unclear and a state token that no longer matches.
  It works the row's token out again from disk, not from the stored scan.
- A server event tells open pages that the list, the job or the advice changed.

### Confirm

One dialog, "Clean up N items?". It counts the rows by kind, one line per kind, as the mock state
`confirm-phone` shows, then shows the lines that apply: "Removed chats cannot be brought back.",
"Archived epics can.", "Ignored files in removed worktrees, such as node_modules, are lost." Under
"Lost for good:" it names each ticked row or part that holds work which only this removal drops,
with that work ("The chat" for a hand-ticked chat, the uncommitted files, the commits, the files
in a broken or unreadable folder). Buttons "Clean up" and "Cancel". The clean request names exactly the parts the
dialog showed.

"Cancel", Escape and a press on the backdrop close the dialog and remove nothing. After "Clean up",
focus moves to the progress text and then to the result line, and both are announced to screen
readers.

"N safe" and "Clean up N items" count rows, not parts.

### Batch clean

- The job runs on the server and goes on when the page is left. One job runs at a time, for the
  whole server; a second tab sees its progress and cannot start another. A server restart drops the
  job: what was removed stays removed, the rest shows again on the next scan, and nothing claims
  success.
- While it runs the bottom bar shows "Cleaning N of M… you can leave this page." with a progress
  bar.
- Order: within a row chats and sessions, then the epic, then worktrees, then branches. Across the
  whole job, iteration branches go before feature branches.
- A refused part stops the parts after it in the same row.
- **Every part is checked again** just before it is removed. A part the page showed as safe must
  still be safe. A hand-ticked part must still have the state token the page showed. A live session
  inside, or a queued or running epic, refuses both.
- A chat is removed by the existing remove, which stops an Idle one first. A chat that is working
  again is refused. Removing a chat never touches the folder it worked in.
- An epic is archived by the existing Archive code. Archived epics can be brought back.
- A clean worktree is removed without force. A hand-ticked dirty worktree is force-removed. A
  broken record is removed alone, the way the base-check sweep does it: remove the empty folder,
  then ask git to unregister it. A hand-ticked broken folder that holds files is deleted with its
  files, then unregistered. A hand-ticked folder that has its `.git` but whose status cannot be read
  is removed the same way, and the confirm names its files as lost. `git worktree prune` is never
  run.
- A detached worktree whose commit is only on an origin branch is checked against origin like a
  branch.
- A hand-ticked part skips the origin proof only for commits that the confirm named as lost. An
  unmerged `ralph-loop/attic/*` branch always names its commits, also when it was pushed.
- A hand-ticked unmerged finished epic is archived, and its worktrees and branches are deleted.
- Refused rows stay, unticked, each with "Not removed: <reason>", and a line at the top says
  "Removed N items. M stayed, each says why below." (with nothing refused: "Removed N items.").
  They stay until the next scan result after a new page open or a new clean job.
- Reasons: "A chat is live in its worktree", "Could not reach origin", "Has uncommitted changes
  now", "The branch has new commits", "No longer proven merged", "Origin no longer has every
  commit", "The epic is queued or running", "A chat is live on the epic", "The chat is working
  again", "Used in the last 7 days", "Changed since the page showed it", the Retro's own message,
  or git's message.

### Deleting a branch

- The delete passes the checked commit id (`git update-ref -d refs/heads/<name> <tip>`), so a
  branch that moved is refused. It then removes the branch's config section.
- `update-ref -d` has no worktree guard, so the delete first checks every worktree record, broken
  ones included, under the worktree lock: the branch a record has checked out, and the branch a
  rebase or bisect in that record holds. A held branch is refused.
- **Origin proof** (only for a branch that is not proven merged): one
  `git ls-remote --heads origin` per project per job. Origin must have a branch of the same name at
  the local tip or at a descendant of it, checked with `--no-replace-objects`; a commit that is not
  in the local repo proves nothing. Any error or timeout proves nothing. The call never prompts
  (`GIT_TERMINAL_PROMPT=0`, `GIT_ASKPASS=""`, ssh `BatchMode`) and times out after 10 seconds.
  `ralph-loop/attic/*` never qualifies.
- gx records the name and commit id of every deleted branch in its log.

### Cleanup agent and advice

- One "Ask an agent about <project>" button per project that has Unclear rows. The start refusals
  are today's: a second agent for a project while one is live, nothing to judge, and a Claude login
  that does not allow a new session (shown beside the button as today).
- The agent runs on the harness today's cleanup agent button uses. Its prompt names the project's
  Unclear rows with their ids and state tokens.
- While it runs the button is "Agent running on <project>". "Open its chat" shows beside it only
  while the agent has a live session, and opens that chat page. The project report names the
  project's live cleanup one-off, so the label and the link survive a reload; the page takes the
  session of that ticket. Each of that project's Unclear rows shows "The agent is looking at this…"
  until the agent records advice on it.
- Advice is "Safe to remove" or "Keep" with one or two sentences. It never ticks a row. The server
  stores it on disk with the row's state token, so advice disappears when any part changes.
- **State tokens.** Each part has its own token over its commit id and uncommitted files (path,
  size and change time). For a broken folder or a folder whose status cannot be read, the token
  covers every file in it (path, size and change time). The row's token is made from its parts'
  tokens. The batch clean checks the part's token, so removing one part of a row does not refuse
  the next.

### Skills

- `gx-cleanup` shrinks to judging: take the Unclear rows (from its prompt, or from the project
  report when a Person types it), inspect each with read-only sub-agents that never move HEAD or a
  branch ref, record one advice per row, and say that the advice is on the Cleanup page. It does
  not archive, delete, merge, add tickets or check `.scratch`, and it never asks a confirm. What
  would have been "needs manual rebase" or "unclear" is "Keep" with the reason. Its Codex
  description, the skills overview, the glossary entry and `gx-merge`'s mention of it as a caller
  follow.
- The four skills that read a file with `git show <branch>:<path>` (the design spec and ticket
  steps, research, wayfinder) add: when `<branch>` does not resolve, use `origin/<branch>`. The
  existing command text stays.
- `gx-small-task` says that the page lists a merged worktree after 7 quiet days. It also clears its
  chat's worktree link (`gx agents link-worktree --clear`) after the merge and before
  `gx server cleanup-remove`, because the live-session check refuses a linked worktree.

### Menu count

"N safe" beside "Cleanup" in the ⋮ menu, counting the rows of every project that start ticked. It
is read when the menu opens. No number shows until every project is done or failed. No badge on the
menu button.

### Sample texts

These are samples, not final. No product code matches or parses them, and a fake or a test may
print them only as arbitrary text, never asserted as the program's real wording.

- `$(gx tickets root)/cleanup-ui/mocks/14-cleanup-mock-font-sizes.html`, `normal-desktop`,
  `group-agent-branches`: "The layout fix is not on main and no other branch has it." (sample)
- `$(gx tickets root)/cleanup-ui/mocks/14-cleanup-mock-font-sizes.html`, `normal-desktop`,
  `group-agent-worktrees`: "The same timing spans are on main since 12 Dec." (sample)
- `$(gx tickets root)/cleanup-ui/mocks/14-cleanup-mock-font-sizes.html`, `project-failed`, `notice`:
  "fatal: not a git repository" (sample)

## Testing Decisions

- A good test sets up a real temporary git repo, a ticket store and sessions, calls the server, and
  asserts what is listed and what is gone on disk. It does not assert on git calls or internal
  types.
- **Main seam: the server's cleanup routes** over real temporary repos, the seam the current
  cleanup tests use. It covers verdicts, rows, the count, the batch clean, the re-checks, advice and
  the broken-record cases. Origin is a bare repo in a temp folder.
- **Merge check** (`cleanupscan` tests): the one lower seam, because its branch cases are many.
  Cases: cherry-pick, squash, rename, binary, iteration branch on its epic branch, a merge commit
  with its own change (alone and after a picked commit), an octopus merge, a merge commit git
  prints no record for, a repo with a custom merge driver, whitespace-only difference, empty commit.
- **Delete guard:** a branch held by a live, a broken and a mid-rebase worktree record is refused,
  and so is a branch that moved after the check.
- **Page** (vitest with fake reads and writes, as the current page tests): grouping, ticks, filter,
  confirm text, progress, refused rows, scan states, agent states, menu count.
- **Skill text:** the existing skill-text tests are updated for the shrunk `gx-cleanup` and the
  `origin/<branch>` fallback.
- **Timing:** research measured 12 to 16 s for a first scan of the `gx` repo and about 5 s cached,
  the merge-commit rule included (branch `research/cleanup-ui-11-merge-commit-rule-time`,
  2026-12-27). No story rests on the number.

## New e2e flows

New e2e flows: 0

Flow 198 (Cleanup) is rewritten in place for the new page, on a new multi-project scenario
`cleanup-list`. It covers what vitest and Go tests cannot: a real batch clean that goes on after
the page is left, the menu count over a real scan, and the bottom button on a phone viewport.

## Verification

Listing the work (stories 1 to 3)

- New scenario to write, `cleanup-list`: projects `demo` (a repo), `second` (a repo) and `notes`
  (no repo), with quiet and recently used chats, quiet and recent branches, more than 8 merged
  branches, a clean and a dirty worktree, and a Ready epic `demo:ready-epic`. It holds no finished
  unmerged epic in `demo`, no Retro-blocked epic and no failing project; the states that need one
  add it. `second` holds one finished unmerged epic.
- Flow 198 (Cleanup), rewritten: the ⋮ menu opens Cleanup; rows of `demo` and `second` and the
  chats of `notes` are listed under "All projects"; choosing `second` shows only its rows and sets
  `?project=second`.
- Vitest: three parts with counts, kind groups, "Show more", epic parts, worktree disk size, and the
  second line of a worktree row with its disk size and then its age.
- CLI: `gx server cleanup --project demo --json` exits 0; its rows hold no branch committed today
  and no chat used today.

Verdicts and what is listed (stories 4 to 11)

- Server test, seeded in its own repos: in `demo`, a quiet Exited chat, a quiet Idle chat, a
  quiet starred chat, a quiet waiting chat, a quiet chat linked to a dirty worktree, a live
  working chat inside a merged worktree; a finished merged epic with sessions, a branch and a dirty
  iteration worktree; a finished merged epic with an unfinished Retro; a finished unmerged epic; a
  queued epic; an open epic with a local-only branch and a pushed one, each with a clean worktree;
  an epic that waits for its pull request, with a pushed branch; a finished epic with a live Design
  session in the trunk checkout; `merged-wt` (merged, clean worktree); a branch pushed to a local
  origin; `idle-wt` (unmerged, clean worktree); a local-only `prototype/x` and
  `ralph-loop/attic/x`; `dirty-wt`; a detached worktree; a record whose folder is gone, one whose
  folder holds files, and a locked one. In `notes`, a finished epic.
- In the same server test, the report of each thing above has this verdict: Safe for
  the Exited and Idle chats, the merged epic, `merged-wt`, the pushed branch, the `idle-wt`
  worktree (its branch not a part), the gone-folder record and the clean detached worktree; Your
  call for the starred, waiting and linked chats, `prototype/x`, the attic branch and the
  Retro-blocked epic; Unclear for the unmerged epic, `dirty-wt` and the record with files; not
  listed for the live chat's worktree, the queued epic, the branches and worktrees of the open
  epic and of the epic that waits for its pull request, the epic with the live Design session and
  the locked record. The finished epic of `notes` is Safe and Archive moves it.
- The merged epic's row is Safe with its dirty iteration worktree unticked and its reason shown.
- The Retro-blocked row cannot be ticked and has the "Open the Retro" link.
- `cleanupscan` tests: a branch whose unmerged merge commit has its own change, has 3 or more
  parents, has no record from git, or sits in a repo with a custom merge driver is not proven merged.
- Vitest: a closed Safe row with an unsafe part shows "Stays: <part> · <reason>"; the opened row has
  its unticked checkbox; a group whose only row cannot be ticked has a disabled checkbox.
- `gx server cleanup-remove --project demo --branch merged-wt` right after the branch is merged
  still exits 0 and prints `cleaned merged-wt`.
- Server test: `cleanup-remove` of a worktree that a live chat has linked is refused, and works
  after the link is cleared.

Cleaning (stories 12 to 15)

- New scenario to write, `cleanup-list`: in `demo`, `merged-wt` (merged, clean worktree), a quiet
  Exited chat, a finished merged epic, a branch pushed to a local origin, a `dirty-wt` worktree, a
  local-only `prototype/x`, and a way to hold the clean job while it runs.
- Flow 198 (Cleanup), rewritten: "Clean up N items" opens the dialog; "Cancel" removes nothing;
  tick `dirty-wt` by hand and the dialog names its uncommitted files under "Lost for good:";
  confirm; leave the page while the job is held; come back and see "Cleaning N of M"; after release
  the folders, branches and chat are gone, the epic is on the Archive page, and `prototype/x` stays.
- Server test: after the list was read, a change to a safe worktree, a new commit on a branch, a
  branch removed from origin, an unreachable origin and a live chat each refuse their row with its
  reason, and the row stays; a changed hand-ticked worktree is refused; a second clean while one
  runs is refused.
- Server test: a hand-ticked broken folder with files is gone with its record, and so is a
  hand-ticked folder whose status cannot be read; a new file in either after the list was read
  refuses the row; a row with a worktree and a branch removes both.
- Vitest at 390px and desktop: confirm lines by kind, progress bar, the "Removed N items" notice
  and "Not removed: <reason>".
- Vitest: Escape closes the confirm and sends no write; after "Clean up" focus is on the progress
  text, then on the result line.

Agent and advice (stories 16 to 18)

- New scenario to write, `cleanup-list`: in `demo`, `dirty-wt` and a local-only unmerged branch;
  in `second`, a finished unmerged epic with no code-review ticket; the fake agent records one
  advice through the verb and then holds.
- Flow 198 (Cleanup), rewritten: "Ask an agent about demo" starts one agent; the button becomes
  "Agent running on demo" with "Open its chat"; the advised row shows "Safe to remove" or "Keep"
  with its reason and stays unticked; "Add code review" on the epic removes the epic's row and adds
  one open code-review ticket.
- Vitest: "Open its chat" links to the chat page of the running one-off's session; with no live
  session the running label shows with no link.
- Vitest: an epic row with a code-review ticket has no "Add code review" button.
- CLI: `gx server cleanup-advise --project demo --item <id> --state <token> --verdict keep
  --reason "x"` exits 0 with an id and token from `gx server cleanup --project demo --json`, and
  exits non-zero with an old token after the worktree changes.
- CLI: a second `gx server cleanup-agent --project demo` while one is live exits non-zero.
- Skill-text test: `gx-cleanup` names the advice verb and no delete, archive or merge command.

Count and scan states (stories 19 to 20)

- New scenario to write, `cleanup-list`: projects `demo` and `second` (repos) and `notes` (no
  repo), a broken worktree record in `demo`, a way to hold one project's scan, and a way to make
  the scan of `second` fail.
- Flow 198 (Cleanup), rewritten: the ⋮ menu shows "N safe" beside "Cleanup", N equal to the page's
  "Safe to remove" count; at 390px "Clean up N items" is visible at the bottom without scrolling.
- Server test: the count starts no scan for a result younger than 1 hour; a failed project is
  reported with its reason and adds nothing.
- Vitest: full-page spinner, "Still scanning …", the failed-project notice, the empty text with no
  filter under "All projects" and with the filter when one project is chosen.
- CLI: `gx cleanup scan --json` in the repo with the broken record exits 0.

Reading a deleted branch (story 21)

- Skill-text test: each of the design spec, design ticket, research and wayfinder skill texts keeps
  `git show <branch>:<path> > <scratchpad file>` and names the `origin/<branch>` fallback.

**Mock states** (scenario `cleanup-list`, a new scenario to write; it also seeds `demo:ready-epic`
for the sidebar row. Names, numbers and sizes in the mock are not expected.)

- `$(gx tickets root)/cleanup-ui/mocks/14-cleanup-mock-font-sizes.html`, `loading-phone`, 390, `cleanup-list`,
  parts: none (the app's full-page spinner). Reach: open `#/cleanup`; the fixture holds every
  project's first scan.
- `$(gx tickets root)/cleanup-ui/mocks/14-cleanup-mock-font-sizes.html`, `normal-desktop`, 1280, `cleanup-list`,
  parts: `sidebar`, `nav-buttons`, `row-demo-ready-epic`, `tray`, `project-filter`,
  `section-safe`, `group-safe-epics`, `group-safe-chats`, `group-safe-branches`,
  `group-safe-worktrees`, `section-agent`, `agent-actions`, `group-agent-epics`,
  `group-agent-branches`, `group-agent-worktrees`, `section-yours`, `group-yours-chats`,
  `group-yours-branches`, `clean-bar`. Reach: open `#/cleanup`; the fixture has stored advice on
  one unclear branch and one unclear worktree.
- `$(gx tickets root)/cleanup-ui/mocks/14-cleanup-mock-font-sizes.html`, `normal-phone`, 390, `cleanup-list`,
  parts: `project-filter`, `section-safe`, `group-safe-epics`, `group-safe-chats`,
  `group-safe-branches`, `group-safe-worktrees`, `section-agent`, `agent-actions`,
  `group-agent-epics`, `group-agent-branches`, `group-agent-worktrees`, `section-yours`,
  `group-yours-chats`, `group-yours-branches`, `clean-bar`. Reach: open `#/cleanup`.
- `$(gx tickets root)/cleanup-ui/mocks/14-cleanup-mock-font-sizes.html`, `opened-long-list`, 1280,
  `cleanup-list`, parts: `sidebar`, `nav-buttons`, `row-demo-ready-epic`, `tray`,
  `project-filter`, `section-safe`, `group-safe-epics`, `group-safe-chats`,
  `group-safe-branches`, `group-safe-worktrees`, `section-agent`, `agent-actions`,
  `group-agent-epics`, `group-agent-branches`, `group-agent-worktrees`, `section-yours`,
  `group-yours-chats`, `group-yours-branches`, `clean-bar`. Reach: open `#/cleanup`, open the Safe
  Epics and Branches groups and the Your call Branches group, then open one epic row; the fixture
  needs more than 8 rows in each.
- `$(gx tickets root)/cleanup-ui/mocks/14-cleanup-mock-font-sizes.html`, `one-project`, 1280, `cleanup-list`,
  parts: `sidebar`, `nav-buttons`, `row-demo-ready-epic`, `tray`, `project-filter`,
  `section-safe`, `group-safe-epics`, `group-safe-chats`, `group-safe-branches`,
  `group-safe-worktrees`, `section-agent`, `agent-actions`, `group-agent-branches`,
  `group-agent-worktrees`, `section-yours`, `group-yours-chats`, `group-yours-branches`,
  `clean-bar`. Reach: open `#/cleanup?project=demo`.
- `$(gx tickets root)/cleanup-ui/mocks/14-cleanup-mock-font-sizes.html`, `confirm-phone`, 390, `cleanup-list`,
  parts: `project-filter`, `section-safe`, `group-safe-epics`, `group-safe-chats`,
  `group-safe-branches`, `group-safe-worktrees`, `section-agent`, `agent-actions`,
  `group-agent-epics`, `group-agent-branches`, `group-agent-worktrees`, `section-yours`,
  `group-yours-chats`, `group-yours-branches`, `clean-bar`, `lost-work`, `confirm-actions`. Reach:
  open `#/cleanup`, tick one dirty worktree, press "Clean up N items".
- `$(gx tickets root)/cleanup-ui/mocks/14-cleanup-mock-font-sizes.html`, `cleaning-phone`, 390, `cleanup-list`,
  parts: `project-filter`, `section-safe`, `group-safe-epics`, `group-safe-chats`,
  `group-safe-branches`, `group-safe-worktrees`, `section-agent`, `agent-actions`,
  `group-agent-epics`, `group-agent-branches`, `group-agent-worktrees`, `section-yours`,
  `group-yours-chats`, `group-yours-branches`, `clean-bar`. Reach: confirm a clean; the fixture
  holds the job after some rows.
- `$(gx tickets root)/cleanup-ui/mocks/14-cleanup-mock-font-sizes.html`, `some-refused-phone`, 390,
  `cleanup-list`, parts: `project-filter`, `notice`, `section-safe`, `group-safe-epics`,
  `group-safe-branches`, `group-safe-worktrees`, `section-agent`, `agent-actions`,
  `group-agent-epics`, `group-agent-branches`, `group-agent-worktrees`, `section-yours`,
  `group-yours-chats`, `group-yours-branches`, `clean-bar`. Reach: confirm a clean; before release
  the fixture starts a chat in an epic's worktree, makes origin unreachable and dirties a safe
  worktree.
- `$(gx tickets root)/cleanup-ui/mocks/14-cleanup-mock-font-sizes.html`, `project-failed`, 1280, `cleanup-list`,
  parts: `sidebar`, `nav-buttons`, `row-demo-ready-epic`, `tray`, `project-filter`, `notice`,
  `section-safe`, `group-safe-epics`, `group-safe-chats`, `group-safe-branches`,
  `group-safe-worktrees`, `section-agent`, `agent-actions`, `group-agent-branches`,
  `group-agent-worktrees`, `section-yours`, `group-yours-chats`, `group-yours-branches`,
  `clean-bar`. Reach: open `#/cleanup`; the fixture makes the scan of `second` fail.
- `$(gx tickets root)/cleanup-ui/mocks/14-cleanup-mock-font-sizes.html`, `still-scanning-phone`, 390,
  `cleanup-list`, parts: `project-filter`, `notice`, `section-safe`, `group-safe-epics`,
  `group-safe-chats`, `group-safe-branches`, `section-agent`, `agent-actions`,
  `group-agent-worktrees`, `section-yours`, `group-yours-chats`, `clean-bar`. Reach: open
  `#/cleanup`; the fixture holds the first scan of one project.
- `$(gx tickets root)/cleanup-ui/mocks/14-cleanup-mock-font-sizes.html`, `agent-running`, 1280, `cleanup-list`,
  parts: `sidebar`, `nav-buttons`, `row-demo-ready-epic`, `tray`, `project-filter`,
  `section-safe`, `group-safe-epics`, `group-safe-chats`, `group-safe-branches`,
  `group-safe-worktrees`, `section-agent`, `agent-actions`, `group-agent-epics`,
  `group-agent-branches`, `group-agent-worktrees`, `section-yours`, `group-yours-chats`,
  `group-yours-branches`, `clean-bar`. Reach: press "Ask an agent about demo"; the fake agent holds
  with no advice.
- `$(gx tickets root)/cleanup-ui/mocks/14-cleanup-mock-font-sizes.html`, `nothing-to-clean-phone`, 390,
  `cleanup-list`, parts: `empty-note`. Reach: open `#/cleanup`; the fixture has no quiet work in
  any project.
- `$(gx tickets root)/cleanup-ui/mocks/14-cleanup-mock-font-sizes.html`, `nothing-to-clean-project-desktop`,
  1280, `cleanup-list`, parts: `sidebar`, `nav-buttons`, `row-demo-ready-epic`, `tray`,
  `project-filter`, `empty-note`. Reach: open `#/cleanup?project=<a project with no quiet work>`;
  the fixture adds that project.
- `$(gx tickets root)/cleanup-ui/mocks/14-cleanup-mock-font-sizes.html`, `nothing-to-clean-project-phone`, 390,
  `cleanup-list`, parts: `project-filter`, `empty-note`. Reach: as
  `nothing-to-clean-project-desktop`.
- `$(gx tickets root)/cleanup-ui/mocks/14-cleanup-mock-font-sizes.html`, `menu-count-desktop`, 1280,
  `cleanup-list`, parts: `menu`, `cleanup-entry`, `version-item`, over the `normal-desktop` page.
  Reach: open `#/cleanup`, then click the Menu button.
- `$(gx tickets root)/cleanup-ui/mocks/14-cleanup-mock-font-sizes.html`, `menu-count-phone`, 390,
  `cleanup-list`, parts: `menu`, `cleanup-entry`, `version-item`, over the Cleanup page. Reach:
  open `#/cleanup`, open the sidebar, then click the Menu button.
- `$(gx tickets root)/cleanup-ui/mocks/14-cleanup-mock-font-sizes.html`, `kept-part-desktop`, 1280,
  `cleanup-list`, parts: `sidebar`, `nav-buttons`, `row-demo-ready-epic`, `tray`, `project-filter`,
  `section-safe`, `group-safe-epics`, `kept-part`, `stays-line`, `clean-bar`. Reach: open
  `#/cleanup?project=<a project whose only rows are merged epics>`, open the Epics group, then open
  one epic row; the fixture adds that project, with two finished merged epics that each have a dirty
  iteration worktree.
- `$(gx tickets root)/cleanup-ui/mocks/14-cleanup-mock-font-sizes.html`, `kept-part-phone`, 390, `cleanup-list`,
  parts: `project-filter`, `section-safe`, `group-safe-epics`, `kept-part`, `stays-line`,
  `clean-bar`. Reach: as `kept-part-desktop`.
- `$(gx tickets root)/cleanup-ui/mocks/14-cleanup-mock-font-sizes.html`, `retro-blocked-desktop`, 1280,
  `cleanup-list`, parts: `sidebar`, `nav-buttons`, `row-demo-ready-epic`, `tray`, `project-filter`,
  `section-yours`, `group-yours-epics`, `retro-reason`, `retro-link`, `group-yours-chats`,
  `clean-bar`. Reach: open `#/cleanup?project=<a project with one Retro-blocked epic and one starred
  chat>`, then open the Your call Epics group; the fixture adds that project.
- `$(gx tickets root)/cleanup-ui/mocks/14-cleanup-mock-font-sizes.html`, `retro-blocked-phone`, 390,
  `cleanup-list`, parts: `project-filter`, `section-yours`, `group-yours-epics`, `retro-reason`,
  `retro-link`, `group-yours-chats`, `clean-bar`. Reach: as `retro-blocked-desktop`.

## Out of Scope

- Automatic or scheduled cleanup: the count is the reminder, and every removal needs a press.
- Merging finished epics from the Cleanup page: `/gx-merge` does it.
- Deleting a branch on origin.

### Left out

- New chat and New Design drafts (extra).
- Stashes, `refs/gx/*`, one-off tickets, temp folders and other gx data that the request did not
  name (extra).
- Change events or file watches that mark a scan old (extra).
- Scan results kept over a server restart (extra).
- Diff comments of a removed chat stay behind (rare case).
- A branch whose only commit ahead is empty stays listed as unmerged (rare case).
- If `spend.db` is lost and rebuilt, a removed chat's spend can move to another project or group,
  and the Stats totals come back only while the harness transcripts are still on disk (rare case).
- A rebase, merge or bisect that starts or moves on after the page was shown, with no file or commit
  change, does not change the state token (rare case).
- A worktree with submodules that git refuses to remove stays, with git's message (rare case).
- A reason line beside the disabled "Clean up 0 items" button (extra).
- An archived epic that is brought back no longer has its removed Design sessions (rare case).

## Slices

For reading only. gx's `slices:` list on the Design is the source.

- `cleanup-ui-impl-1`, "Cleanup server, rows and batch clean": story 21. The scan is fixed and
  faster, and the server lists, cleans and records advice. Today's page stays.
- `cleanup-ui-impl-2`, "Cleanup page, menu count and agent advice": stories 1 to 20. The new page,
  the menu count and the agent that only advises.

## Self-decided design questions

- **Do the old CLI verbs and routes stay?** All stay; the 7-day rule covers only the list and the
  batch clean. So `gx-small-task` can still remove a worktree right after a merge.
- **A finished epic that a Retro blocks?** "Your call", cannot be ticked, with the reason and "Open
  the Retro". It keeps today's behaviour.
- **What does a hand-ticked unclear row remove?** What it holds: an unmerged epic is archived with
  its worktrees and branches deleted, and a dirty worktree is force-removed. The confirm names the
  loss.
- **Where does the clean job run?** On the server, one at a time; a restart drops it and claims
  nothing.
- **How long do refused reasons stay?** Until the next scan result after a new page open or a new
  clean job.
- **What do "N safe" and "Clean up N items" count?** Rows, not parts.
- **How does the agent answer?** Through a new `gx` verb, on the harness today's button uses.
- **When does "Open its chat" show?** Only while the agent has a live session, as the ticket page's
  "Goto agent" button does, because no page shows the chat before the start or after the end.
- **How is a branch deleted?** `update-ref -d` with the tip, after gx's own check of every worktree
  record, rebase and bisect state included, because git gives no guard there.
- **Project filter link?** `?project=` stays; the default is "All projects".
- **Which part of the page does a mixed row sit in?** The main thing decides. Only Safe rows start
  with ticks, so the section count, the button and the menu agree.
- **How is an unsafe part of a Safe row ticked?** In the opened row; safe parts stay plain lines.
- **What is one epic row?** The unit Archive acts on, checked by Archive's own code.
- **Branch with a worktree?** One Worktree row holding both.
- **Which live sessions hide a row?** All but a quiet Idle session that is a ticked part of it, so
  an archive never stops a session the Person cares about.
- **A refused part?** It stops the later parts of its row, so an epic that was not archived keeps
  its branch.
- **A worktree mid rebase, merge or bisect?** Unclear: removing it loses that state.
- **The repo's main checkout?** Never listed: git cannot remove it.
- **Quiet since with no reflog?** The loose ref file's age, else the commit date.
- **Does the filter limit the button?** Yes, it cleans what the filter shows.
- **Words for reasons the mock does not show?** The lists under "Page" and "Batch clean", in the
  mock's style.
- **New routes without CLI verbs?** Only the two writes, "start a scan" and "start a clean", as
  ADR 0028 allows for browser-only writes. The list and count reads are on the existing cleanup
  verb. Only the advice verb is a new command.
- **How does advice know it is stale?** A state token over commit ids and uncommitted files.
- **Where is the merge cache?** In memory only; a restart drops it, as it drops scan results.
- **A merge commit git cannot show?** An octopus merge, a missing record or a custom merge driver
  keeps the branch, because a wrong "merged" deletes work. The merge-commit fact is not cached: it
  depends on merge settings, and a cache saves about 15 ms.
- **A detached commit held only by origin?** Checked against origin at press, like a branch.
- **New e2e flows?** None: flow 198 is rewritten on a new scenario.

## Further Notes

- The earlier spec `ui-features` built today's page. This spec replaces its Cleanup parts that
  differ.
- The research behind the rules is on the branches `research/cleanup-ui-01-scan-cost`,
  `research/cleanup-ui-02-origin-proof`, `research/cleanup-ui-03-leftover-kinds`,
  `research/cleanup-ui-07-faster-merge-check`,
  `research/cleanup-ui-11-merge-commit-rule-time`,
  `research/cleanup-ui-12-removed-chat-spend` and
  `research/cleanup-ui-13-agent-chat-link`.
- Removing a chat drops no Claude or Codex spend from Stats.
- The mock's rows are typed in by the prototype on branch `prototype/cleanup-ui-05`; its data file
  is the guide for the `cleanup-list` scenario. The first ticket that serves the all-projects list
  writes that scenario.
