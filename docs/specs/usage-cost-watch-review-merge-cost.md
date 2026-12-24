# Cut code review, merge and Design step cost

Design `usage-cost-watch-review-merge-cost`, Milestone `review-merge-cost` of the Initiative
`usage-cost-watch`.

## Problem Statement

Since late November, a `gx-code-review` run, a `gx-merge` run and the sessions of a Design step cost
more of my weekly usage limit. I did not know why, or if they had the same cause as the `gx-evolve`
jump.

The research found separate causes, and none is the `gx-evolve` one:

- Code review. Epics got bigger. gx starts one Spec reviewer per 12 tickets, and each one reads the
  diff of the whole epic. A skill rule to read each diff chunk in full adds about 20% at equal size.
- Merge. There are more and bigger conflicts. A rebase stops on the same files again and again, and
  a merge session is never compacted, so its context reached 527K.
- Design steps. UI mock tickets and ticket writers got dearer. Each mock session writes its own
  scripts to save and check a mock.
- Interactive sessions did not grow. The figures that said so counted Design steps.

Implement sessions had no jump in their number of reads. At equal ticket size they read a little
more (13.1 to 14.2 reads a ticket, 9.7 to 12.2 distinct files), and most of the extra reads are one
read of a launch note file. Without
that note, a smaller rise stays when tickets of the same epic kind are compared (15.2 to 17.6 reads
in planned epics, 5.6 to 6.7 in follow-ups), and no gx change explains it. Each read also returned
more text for about ten days. The launch note is the one gx waste found there.

## Solution

- Each Spec reviewer gets only the diff of the files that its tickets changed.
- gx squashes an epic branch into one commit before it merges it, so a rebase stops on conflicts at
  most once. `gx-merge` gives the conflict stop and every check fix to a subagent.
- Implement and verify launches stop adding a sentence that their skills already say.
- `gx tickets draft` prints more facts, and a ticket writer hands in only its own text.
- gx commands save a UI mock from the running app and take the render check screenshots.

All quality checks stay.

## User Stories

1. As the person who pays for usage, I want each Spec reviewer to get only the diff of the files its
   ticket range changed, so that reviewing a large epic costs less.
2. As the person, I want every changed file to reach at least one Spec reviewer, including a file
   changed by a commit that names no ticket, so that nothing goes unreviewed.
3. As the person, I want the Quality reviewers to keep getting the whole diff, so that cross-file
   problems are still found.
4. As the person, I want a Spec reviewer to read only its range's spec deviations and the list of
   tickets filed after the code-review ticket, so that it does not read the epic-wide list.
5. As the person, I want reviewers to still read each chunk of their scope in full and report what
   they did not read, so that the cut does not let more failures through.
6. As the person, I want `gx-merge` to give each conflict stop to a new subagent, so that the main
   merge session stays small.
7. As the person, I want subagents to make every fix for a failed check, guard and test failures
   included, so that the main session only runs checks and reads reports.
8. As the person, I want a merge to ask me, as it does today, when a subagent cannot resolve a
   conflict without inventing behaviour.
9. As the person, I want these merge rules to apply to Claude and Codex.
10. As the person, I want every local epic merge to squash the branch into one commit, from the web
    and from `gx merge`, also when no rebase is needed, so that trunk gets one commit per epic.
11. As the person, I want the squash commit to name the epic and list its ticket subjects, so that I
    can read what it holds.
12. As the person, I want gx to keep the old commits and never lose them, also after a second squash,
    so that I can get them back.
13. As the person, I want a branch with no ticket lines, or with one commit, to stay as it is.
14. As the person, I want a pull request epic to keep its commits, `gx merge` to refuse to merge it
    and neither the web nor `gx-cleanup` to offer that merge, because other people may have pushed to
    it and I merge it on GitHub.
15. As the person, I want the branch squashed before a merge agent gets it, so that the agent
    resolves conflicts once.
16. As the person, I want gx to still know that every ticket of a squashed epic is merged.
17. As the person, I want a ticket's "View diff" in a squashed epic to show the whole epic's diff,
    so that the link is never empty.
18. As the person, I want the code review and "View diff" of an epic stacked on a squashed epic to
    show only its own work.
19. As the person, I want an epic stacked on a squashed epic to rebase without replaying the first
    epic's old commits, so that it meets no false conflicts.
20. As a merge agent, I want gx to tell me where a stacked rebase starts, so that I run the right
    command.
21. As the person, I want implement and verify sessions to stop reading a note file that repeats
    their skill, so that every new session has one read less.
22. As a ticket writer, I want `gx tickets draft` to print the test names and test helpers of my
    ticket's test files, so that I search for them less.
23. As a ticket writer, I want to write one file with only my own text and have `submit` merge it
    into the body, so that I do not read and edit the generated body.
24. As the person, I want `submit` to keep all its checks.
25. As an agent that resolves a mock ticket, I want one gx command to save every approved state from
    the running app into one stored mock, so that I write no save script.
26. As the person, I want that command to work for any project whose app is a web page, including an
    app behind a login.
27. As the person, I want each state saved and shown at its own width and height, so that phone and
    desktop states look right in one file.
28. As the person, I want the stored mock to look like the live app, with open menus and dialogs,
    typed values, hover and focus styles, fonts and images.
29. As the person, I want a scrolled state to open at the approved place.
30. As an agent, I want the command to fail with a clear message on a duplicate part name, so that a
    part check is never ambiguous.
31. As an agent, I want the command to fail on a style sheet or asset it cannot read, so that a
    broken mock is never stored without a message.
32. As the person, I want the variant switcher left out of the stored mock.
33. As the person, I want a stored mock that holds sample text to say so on the page.
34. As an agent, I want the command to take the render check screenshots, so that I only look at
    them.
35. As an agent that checks a built page against a mock, I want the same screenshot command, so that
    I write no code to read a state out of a stored mock.
36. As the person, I want hand-written mocks and the mocks already stored to stay valid.
37. As the person, I want the mock lint to accept what the command saves, the app's own colors and
    the one scroll script included, and to refuse every other script.
38. As an agent in a project without the gx fixture, I want the render check to run, so that a mock
    there is checked too.

## Implementation Decisions

### Review bundle: one diff per Spec range

- `gx tickets review-bundle` writes, besides the whole diff, a diff per ticket digest range. It holds
  the files that the range's tickets changed, as they stand at the end of the epic (from the merge
  base to HEAD, not commit by commit). The files of a ticket are the files of its commits, found by
  the ticket line. A line counts when it names the epic by any of its names (see "Epic names" below).
- Every changed file is in at least one range's diff. The implementer picks the range for a file that
  no ticket's commit changed.
- A range diff keeps the area split and the chunk size limits of the whole diff, and the same
  excluded files. The index says which diff files belong to which range.
- Quality reviewers and the consultant get what they get today.
- A Spec reviewer gets its range's diff files and its ticket digest, which already holds the range's
  deviation lines. It also gets the list of tickets filed after the code-review ticket, in a form
  without the epic-wide deviations.
- The skill tells a Spec reviewer that other ranges' files are not in its diff, so it checks the
  worktree before it reports a requirement as missing.
- The "read each chunk of your scope in full" rule, the `Not read:` and `Covered:` lines, ranges of
  up to 12 tickets and the consultant's proof for a bug stay. There is no cap on diff size or epic
  size.

### Merge skill: subagents do the work

- Only the `gx-merge` skill changes. Conflict resolution for a single ticket's commit keeps its path.
- Each time the rebase stops on a conflict, a new subagent resolves that stop's files, however small,
  and reports in a few lines. The main session runs `git rebase --continue` and starts the next one.
- Subagents make every fix for a failed check, guard and test failures included. The main session
  runs the checks and reads the reports. The one-fixer limit, the triage rules, the commit subjects
  and the "When to ask" rules stay.
- Subagents use the `worker` tier from `gx agent model`. The rule applies to Claude and Codex.
- A subagent that cannot resolve a conflict without inventing behaviour reports back. The main
  session aborts the rebase and asks the person.
- There is no compaction of a merge session and no handoff to a fresh one.

### Squash before every local epic merge

- gx does the squash in its own code, not in the skill, as one operation that the server and
  `gx merge` both call. ADR 0055 records the decision. ADR 0015 gets an amendment, because `gx merge`
  now rewrites the epic branch before it merges or reports that it needs a rebase.
- It runs in every project, with no setting, and only for gx's own local merges. An epic with a pull
  request is never squashed, also not by its conflict merge ticket.
- No gx path merges such an epic locally. The server's merge already skips it, with one gap that this
  design closes: "Stash, merge and restore" on a stored `dirty-trunk` block, when the pull request
  was opened or adopted after the pause.
- So a `dirty-trunk` block counts only while the epic has no pull request. With one, the epic is not
  "Merge blocked": it shows the state of its pull request, with "Mark as merged" and "Open on
  GitHub", and no "Stash, merge and restore" or "Merge again". This is one rule where the server
  decides that an epic is merge blocked, so it also covers an epic that already stores both. The
  stored block stays until an existing path clears or replaces it.
- The stash-merge request on a `dirty-trunk` block of an epic with a pull request is refused with the
  `has-pr` reason and a message that names the pull request. It moves nothing and touches no file.
- The `pr-dirty-trunk` block is not affected. It follows a merged pull request, its "Stash, merge and
  restore" moves trunk to origin's trunk, and it keeps its buttons.
- `gx merge` reads no pull request number today, so it now reads it and refuses that epic. It exits
  non-zero with a message that names the pull request, squashes nothing, moves no branch and does not
  stamp `merged_at`. `gx-merge` in manual mode stops on that error, as it does on any command error.
  The pull request's conflict merge ticket never runs `gx merge`, so it still works.
- `gx merge` finds a branch's epic among the loaded epics that hold loop work (not a map, a backlog
  or an Initiative). It takes the epic whose folder name is the branch, because the server builds an
  epic on that branch. With none, it takes the epic whose `SliceBranch()` is the branch, which covers
  a renamed epic and a Design's listed branch. The epic it finds is used for the pull request
  refusal, the squash subject, the saved tips and the `merged_at` stamp.
- `gx cleanup scan` reports an epic's pull request. `gx-cleanup` lists a done, unmerged epic that
  has one as "waiting on its pull request", report only. It is never a merge candidate or a "merge,
  skip review" pick, and gets no other action for that merge.
- The squash is its own step on the epic branch, run before anything moves trunk to that branch, also
  when no rebase is needed. It is not part of the shared fast-forward function, because the server
  also fast-forwards without it: the landing over uncommitted files on trunk and "Stash, merge and
  restore". Both of these get the squashed branch.
- It also runs before gx hands a branch to a local merge agent. That covers the manual merge trigger,
  which forks a merge ticket without a merge attempt, and a merge ticket that a person added.
- An epic that gx leaves unmerged (auto-merge off and no merge ticket) is not squashed.
- A branch is squashed when its own commits carry at least one `Ralph-Loop-Ticket` line and there is
  more than one commit. Other branches keep their commits.
- The files of the branch do not change, so the epic's worktree and its uncommitted files are not
  touched.
- Epic names. An epic's folder name and its branch are usually the same, but not after a rename or
  with a Design's listed branch. Its names are the folder name, `Branch()` and `SliceBranch()`. A
  `Ralph-Loop-Ticket` value names the folder as it was when the commit was made, so every lookup by a
  ticket line accepts any of the epic's names. In this spec `<epic>` is the folder name.
- The commit message is `<epic>: <epic title>`, then the subjects of the ticket commits, then every
  `Ralph-Loop-Ticket` line, with its value unchanged. The ticket lines together are the last paragraph of the message, with no
  other text and no blank line among them. Git reads trailers only from that last block, so a line
  anywhere else is lost to the merged-ticket lookup.
- A second squash keeps the subjects and ticket lines of the first, and puts all ticket lines, old
  and new, into that one last block.
- The other `Ralph-Loop-*` trailers are not copied; no gx code reads them. For a branch with no epic
  in the ticket store, the implementer picks the subject, which starts with the branch name.
- gx saves the old branch tip in `refs/gx/squashed/<name>` for each of the epic's names and for the
  branch it squashed, and never deletes or pushes it. For most epics these are one ref,
  `refs/gx/squashed/<epic>`. For a branch with no epic it is the branch name. A ticket line's epic
  name then finds the saved tip with git alone.
- No saved tip is ever lost: a later squash keeps the earlier tip under another ref name, which the
  implementer picks and which no epic or branch name can equal.

### Stacked epics after a squash

- A commit on a branch that is not on trunk belongs to a squashed epic when it is in a saved tip, or
  when it has a `Ralph-Loop-Ticket` line of another epic that gx has squashed: the line's epic name
  has a saved tip and is not one of this branch's own names. Its own names are the branch and the
  names of its epic, so a renamed epic's older lines are never taken for another epic's.
  The second test is needed because a merge agent can rebase a squashed commit after another branch
  was stacked on it, and then no saved tip holds the old copy.
- A stacked branch is one that holds such commits. Its starting point is the newest of them.
- A ticket line of an epic that gx has not squashed does not count.
- A branch's own work never counts, or its squash would drop it. A stacked branch's saved tip can
  hold the first epic's work, so a saved tip does not count when it is stored under one of the
  branch's own names, or holds above trunk a ticket line of one of them. No commit with an own ticket
  line, or after the oldest such commit, can be the starting point.
- Its squash takes only the commits after that point, and its commit message lists only its own
  tickets.
- Every rebase of it starts from that point (`git rebase --onto <target> <point>`), both the rebase
  gx runs before an epic's first ticket and the rebase of a merge.
- `gx merge` never rebases (ADR 0015). Its `needs_rebase` report and the merge ticket body name the
  starting point, and `gx-merge` uses it.
- Its code review bundle and its "View diff" start from that point. The branch moves onto trunk only
  at its own merge.

### View diff of a squashed epic

- For a squashed epic, a ticket's "View diff" shows the whole epic's diff, with no split by ticket.
- A ticket whose commits are still separate keeps its own narrowed view.

### Launch note

- Remove the sentence about the refused `done` status from the launch note of implement and verify
  launches. `gx-implement` and `gx-verify-epic` already say it. Other notes stay. A new session with
  no other note then gets no note file.

### Ticket drafts

- `gx tickets draft` also prints the test names and the test helpers declared in each ticket's listed
  test files, for every kind of test file it already recognizes. A file that does not exist yet
  prints nothing extra.
- A ticket writer writes one file with only its own parts: what to build, acceptance criteria, the
  two details blocks and the styling facts. `gx tickets draft submit` merges it into the generated
  body and runs all its checks on the result. The implementer picks the file's name and format.
- Draft still keeps the writer's text on a re-run. The writer guide changes to match.
- Draft does not paste spec sections into the body. Writers keep checking each claim against the
  code. Tickets per writer stays as it is.

### Mock save command

- A gx command takes a short list of states (name, width, optional height, URL, optional clicks) and
  an output path, and writes one stored mock. The implementer picks the command name, the list's
  format and the default height.
- It serves any project whose app is a web page. It drives `playwright-cli` in a browser session that
  the agent already opened and, where needed, signed in to. Every `playwright-cli` call runs from the
  same directory, because a session belongs to its directory.
- The state list takes clicks only. A state that needs typed text, a hover or a scroll position is
  rendered by the prototype route from its URL, or is hand-written.
- Parts are marked with `data-mock-part` in the mock's source.
- After the clicks and any resize, the command waits for fonts, finished animations and two animation
  frames.
- Each state is saved as a whole document: the `<html>` and `body` attributes, every `body` child
  including portals, its own CSS with every `url()` inlined as data, images as data, and input,
  select, checkbox and textarea values. No app root element is required.
- `:hover`, `:focus`, `:focus-visible`, `:focus-within` and `:active` are frozen into
  `data-mock-ps-*` attributes, and the selectors are rewritten to match. Adjacent text nodes keep an
  empty comment between them, or glyphs move.
- The marker is removed from a part that is not rendered, such as a closed menu. Two rendered parts
  with one name in a state fail the command.
- A style sheet it cannot read, or an asset fetch that fails, fails the command with its URL.
- The standard variant switcher is left out.
- When a state holds a `data-mock-sample` element, the command writes the visible "Sample text, not
  final" note outside every state section.
- The command reads the result of `run-code` as structured output from stdout only, so that other
  output never mixes into the saved page.
- The gx save script in the prototype skill is replaced by this command.

### Stored mock format

- A section written by the command holds only an `<iframe srcdoc>` with the state's document:

```html
<section data-mock-state="gear-menu" data-mock-width="1280" data-mock-height="800">
  <iframe title="gear-menu" width="1280" height="800" srcdoc='<!doctype html><html ...>'></iframe>
</section>
```

  The shape comes from the state join prototype. The `srcdoc` is single-quoted and escapes only `&`
  and `'`, and the document inside it quotes its attributes with `"`. So every `<` and attribute
  quote stays literal in the file. Part names stay readable to the ticket checks that search the
  file's text, and the mock lint sees the styles and scripts inside the `srcdoc`, which it cannot do
  in entity-encoded text.
- A hand-written section with its parts directly inside stays valid, and one file may hold both
  forms. Stored mocks need no conversion. Only the iframe form needs `data-mock-height`.
- A scrolled state's document holds the line `<script data-mock-scroll>scrollTo(x, y)</script>`, with
  the position the page had at the save. When a box inside the page is scrolled, the box's copy holds
  `data-mock-scroll-left` / `data-mock-scroll-top`, and the line holds the `scrollTo` (`0, 0` for an
  unscrolled window) followed by the fixed restore code `mockcapture.ScrollRestore`, which reads them.
  The mock lint allows exactly these two forms, with any two numbers, and refuses every other script.
- The mock lint skips its color and `system-ui` rules inside the `srcdoc` of an iframe section,
  because a captured page invents no values. Its script and variant switcher rules still apply there.
  Everything outside a `srcdoc`, hand-written sections included, is checked as today.

### Mock screenshot command

- One gx command takes a stored mock and writes screenshots of its states and parts. The save command
  uses it for the render check, and the mock check of a built page uses it too. The implementer picks
  the name and flags.
- For an iframe section it loads the `srcdoc` as the page at the state's width and height. A
  screenshot through the frame would cut tall parts. For a hand-written section it reads the section
  at the state's width.
- It serves the page to the browser on a made-up URL under the hosted file policy, so it needs no
  HTTP server and works in any project.
- A part that is missing, hidden or duplicated fails with a clear message.
- It never fails on pixel differences. The agent looks at the screenshots.

### Skill text for mocks

- The prototype skill uses the two commands to store and render-check a mock. The render check now
  runs in every web project.
- The mock check steps of `gx-ui-check` use the screenshot command for the mock side and describe the
  iframe form, where media queries do fire.

## Testing Decisions

A good test here runs a command or a server verb and checks what a person or an agent can see: the
git history, the written files, the printed output and the page. It does not check which internal
function ran.

- **The `gx merge` command and the server's merge verbs**, over real temporary git repos. Reason:
  they are the two callers of the squash, and the command and merge tests exist. Cover the message,
  the ticket lines as git's trailer lookup reads them, the saved tips, a second squash, a branch left
  alone, an epic with a pull request through both callers, the manual merge trigger, a landing over
  uncommitted files, "Stash, merge and restore", a stacked epic, and a stacked epic whose first epic
  was rebased again after the stacking. Cover also a `dirty-trunk` block on an epic that then gets a
  pull request, and an epic whose branch is not its folder name: with and without a pull request, and
  stacked on after its squash.
- **The `gx cleanup scan` command.** Reason: existing tests read its JSON. Cover an epic with a pull
  request.
- **The `gx tickets review-bundle` command.** Reason: the existing bundle tests read the written
  files. Cover a range's diff, a file with no ticket and an epic with one range.
- **The `gx tickets draft` and `draft submit` commands.** Reason: existing tests cover both.
- **The server's launch note tests.** Reason: they already read the note of a launch.
- **The server's view diff response and the diff page flow.** Reason: the ticket link is
  user-visible. Add steps to the existing flow, with new fixture shapes.
- **The mock commands, with a fake `playwright-cli` runner**, as the fixture's open command is tested
  today. Reason: the Go tests have no browser. Cover the state list, the written format, the failure
  messages and the output decoding.
- **The page capture script in a real Chromium**, as steps in an existing Playwright flow that load
  the script on a fixture page. Reason: portals, form values, frozen styles and part markers only
  exist in a browser. Add no new flow.
- **The mock lint tests**, for the scroll line, the iframe form and a color inside and outside a
  `srcdoc`.
- **The skill text tests**, one shared file per skill area, for the review, merge, writer and mock
  rules. Reason: this is the only check that skill text has.

## Verification

Review bundle (stories 1 to 5)

- Flows: none.
- CLI: in a fixture epic with 13 or more done code-changing tickets and one commit with no ticket
  line, run `gx tickets review-bundle <project:epic> --out <dir>`. Exit code 0. The index lists diff
  files per range. Each range's files hold only the files of that range's tickets. Every changed file
  that is not excluded is in at least one range, the file of the commit with no ticket line
  included. The whole diff files are still there. The list for Spec reviewers names the tickets filed
  after the code-review ticket and no spec deviation.
- CLI: in an epic whose `branch_name` differs from its folder name, with ticket lines that name the
  branch, each ticket's files are in its own range's diff.
- Skill text: the installed `gx-code-review` gives each Spec reviewer its range's diff files, keeps
  "each chunk of its own scope in full" and keeps the `Not read:` line.
- New scenarios: a fixture epic with 13 or more tickets, ticket commits and one commit with no ticket
  line.

Merge skill (stories 6 to 9)

- Flows: none.
- CLI: `gx brief go-test ./skills/...` exits 0.
- Skill text: the installed `gx-merge` starts a new `worker` subagent for each conflict stop and for
  every guard, test, format, lint and typecheck fix, has the main session run
  `git rebase --continue`, and aborts and asks when a subagent cannot resolve. It names no
  harness-only tool without its Codex equivalent.
- New scenarios: none.

Squash on merge (stories 10 to 16)

- Flows: `dirty-trunk.e2e.ts` flows 58 to 60, because the web merge, the landing over uncommitted
  files and "Stash, merge and restore" must still work. In the browser,
  on the new scenario, press Merge on the all-done epic. It shows as merged, and trunk has one new
  commit.
- CLI, in a temporary git repo with a branch that has two commits with `Ralph-Loop-Ticket` lines:
  `gx merge <branch> --json` prints `"status": "merged"`; `git log -1 <trunk>` shows one new commit
  with a subject that starts with `<branch>`, both ticket subjects and both ticket lines;
  `git rev-parse refs/gx/squashed/<branch>` prints the old tip.
- CLI: on that commit, `git log -1 --format='%(trailers:key=Ralph-Loop-Ticket,valueonly)' <trunk>`
  prints both ticket values. After a second squash it prints the values of the first and of the new
  commits.
- CLI: for an epic whose ticket store entry has a pull request number, `gx merge <branch>` exits
  non-zero and names the pull request. Trunk and the branch do not move, no ref appears under
  `refs/gx/squashed/` and the epic gets no `merged_at`.
- CLI: for an epic whose `branch_name` or listed branch is not its folder name and that has a pull
  request number, `gx merge <branch>` refuses it the same way. Without the number it merges: the
  subject starts with `<epic>`, `refs/gx/squashed/<epic>` and `refs/gx/squashed/<branch>` both print
  the old tip, the ticket lines keep their values and that epic gets `merged_at`.
- CLI: for an epic with a listed branch that is not its folder name, `gx merge <folder name>` on a
  branch with the folder's name also finds that epic. With a pull request number it refuses.
- CLI: `gx cleanup scan --json` on a done, unmerged epic with a pull request number reports the pull
  request.
- Skill text: the installed `gx-cleanup` lists such an epic as "waiting on its pull request", report
  only, and keeps it out of the merge candidates and the "merge, skip review" pick.
- Server: on an epic with two ticket commits, put an uncommitted file on trunk that does not
  conflict and press Merge, so that it lands over the dirty trunk. Trunk gets one new commit,
  `refs/gx/squashed/<epic>` holds the old tip and the uncommitted file is still there.
- Server: on an epic paused on uncommitted files on trunk, add a second commit to its branch and run
  "Stash, merge and restore" with a file that conflicts. Trunk gets one new commit.
- CLI: the same with trunk moved ahead prints `"status": "needs_rebase"`, and the branch has one
  commit. Add a commit and run `gx merge` again: the branch has one commit, the first ticket subjects
  are still in its message, and both old tips can still be reached from a ref under
  `refs/gx/squashed/`.
- CLI: a branch with two commits and no ticket line merges with both commits.
- Server: on an epic with a pull request, a merge attempt leaves the branch's commits as they are.
- Server: on an epic paused on uncommitted files on trunk, record a pull request number. The Epics
  page and the Epic page show the pull request's state with "Mark as merged" and "Open on GitHub",
  and neither "Stash, merge and restore" nor "Merge again". A stash-merge request with no state token
  is refused with `has-pr` and names the pull request; trunk, the branch and the uncommitted files do
  not change, and no ref appears under `refs/gx/squashed/`.
- Server: a `pr-dirty-trunk` block still offers "Stash, merge and restore", and it still works.
- Server: the manual merge of an epic that is behind trunk forks a merge ticket, and its branch has
  one commit before the agent starts.
- Server: after the web merge, `gx tickets show` shows each ticket of the epic as done and the epic
  as merged.
- New scenarios: a fixture epic that is all done, has two ticket commits and has auto-merge off.

View diff and stacked epics (stories 17 to 20)

- Flows: the diff page flow of `diff-page.e2e.ts`, with new steps: on a squashed epic, a ticket's
  "View diff" opens the whole epic's diff and the file tree is not empty; on an epic stacked on a
  squashed epic, the epic's "View diff" lists only its own files.
- CLI: `gx tickets review-bundle` on the stacked epic lists only its own commits and files.
- CLI: `gx merge <stacked branch> --json` after the first epic merged prints
  `"status": "needs_rebase"` and names the starting point. `git rebase --onto <trunk> <point>` in the
  branch's worktree replays one commit.
- Server: the merge ticket body of the stacked epic names the starting point.
- CLI, in a temporary git repo: squash a first epic with `gx merge` while trunk is ahead, stack a
  second branch on the squashed commit, rebase the first branch onto trunk with a changed
  resolution and merge it. `gx merge <second branch> --json` names the old squashed commit as the
  starting point, and `git rebase --onto <trunk> <point>` replays only the second epic's commit.
- CLI, in a temporary git repo: do the same with a first epic whose branch is not its folder name, so
  that its ticket lines name the folder. The second branch gets the same starting point result. A
  renamed epic's own older ticket lines do not give its branch a starting point.
- CLI, in a temporary git repo: stack a second branch on a first epic, squash the second one first,
  then run `gx merge <first branch> --json`. It names no starting point, and all the first epic's
  changes reach trunk.
- New scenarios: `epic-diff` shapes for a squashed epic and for an epic stacked on a squashed epic.

Launch note (story 21)

- Flows: none.
- Server: on a fixture server, launch a new implement ticket and a new verify ticket that have no
  other note. The epic's launch folder in the ticket store gets no note file for either. A resumed
  ticket still gets its resume note, without the sentence about `--status done`.
- New scenarios: none.

Ticket drafts (stories 22 to 24)

- Flows: none.
- CLI: run `gx tickets draft <project:epic> --plan <plan>` with a plan that lists a Go test file and
  a web test file that hold tests and a helper. The drafted body holds their test names and helper
  declarations.
- CLI: write a file with only the writer parts and run `gx tickets draft submit <project:epic>
  <slug>`. It prints `written`, and the published body holds both the generated facts and the writer
  parts. A writer file that names a missing file path is refused with that path.
- New scenarios: none.

Mock commands (stories 25 to 38)

- Flows: the Playwright flow steps that run the page capture script on a fixture page.
- CLI, on the `mixed` gxfixture scenario with a signed-in `playwright-cli` session: save a state list
  with a desktop state, a phone state, a state reached by a click that opens a menu, and a state of a
  scrolled page. The command exits 0 and writes one file with one iframe section per state, each with
  `data-mock-width` and `data-mock-height`, plus screenshots of each state and part. View the
  screenshots: the menu is there, the phone state has the phone layout, and nothing is blank.
- CLI: run the screenshot command on that file. The scrolled state opens at its place. A part name
  that does not exist exits non-zero and names the part.
- CLI: `go run ./testutil/mocklint/cmd <file>` exits 0. Add a second `<script>` inside a `srcdoc`
  and it exits non-zero.
- CLI: in the saved file, `rg -F 'data-mock-part="'` and `rg -F '<script data-mock-scroll>'` find
  their text, and `rg -e '&lt;' -e '&quot;'` finds nothing.
- CLI: save a page that has an element with an inline color style. The lint exits 0 on the file. Add
  the same style to an element outside every `srcdoc` and it exits non-zero.
- CLI: a page with two rendered parts of one name, and a page with a style sheet that answers 404,
  each make the save command exit non-zero with a message that names the part or the URL.
- CLI: a saved page with the variant switcher and a `data-mock-sample` element gives a file with no
  switcher and with the "Sample text, not final" note.
- CLI: run the screenshot command on a hand-written mock. It writes one image per part.
- CLI, from a directory outside any gx checkout, on a page of a small web app with no `#root`: the
  save command exits 0.
- Skill text: the installed prototype and `gx-ui-check` skills name the two commands.
- New scenarios: a small test page with duplicate parts, a failing style sheet, a switcher and sample
  text.

## Out of Scope

- The rule that groups a session by its first message. It goes to `usage-by-group`.
- A limit on how much text one tool call returns. It goes to `cost-per-run-warning`.
- A short guide for mock sessions, and changes to the style comparison rules for mocks.
- Changes to the shared files that often conflict, less git and file output in merges, a fresh
  session after a merge question, bringing trunk into an epic branch earlier, and smaller epics.
- Conflict resolution for a single ticket's commit.
- Squashing pull request branches.
- A diff per ticket after a squash.
- The mock check of a built page in projects without the gx fixture. It stays as it is.
- Typed text, hover and scroll steps in the mock state list.
- Mock capture of canvas, shadow roots, native top-layer dialogs, nested iframes, video and scrolled
  inner containers. None was probed.
- A check of mock output in Safari or Firefox.

## Further Notes

- The Initiative's deferred item "Find why `gx-implement` sessions read more files since Nov 26" is
  in. The research answers it, and the launch note change removes the one gx cause it found. The
  limit on tool result text is later, in `cost-per-run-warning`.
- Estimates, not measurements. The range diffs cut about 76% of the changed lines given to Spec
  reviewers on epics of 24 or more tickets. Resolving each conflict once saves about $8.5 of $32.4
  modelled merge cost. The draft changes save up to about 25% of writer cost. The mock command saves
  up to about 15% of mock cost.
- We accept that `git blame` and `git bisect` on trunk point to a whole epic, and that one ticket
  cannot be reverted alone (ADR 0055).

## Slices

- `usage-cost-watch-review-merge-cost-impl-1`, "Cheaper code review, merge sessions and launches",
  stories 1 to 9 and 21. Reviews and merge sessions use less of the usage limit.
- `usage-cost-watch-review-merge-cost-impl-2`, "One commit per epic merge", stories 10 to 20. A local
  epic merge puts one commit on trunk.
- `usage-cost-watch-review-merge-cost-impl-3`, "Cheaper ticket writers and UI mocks", stories 22 to
  38. Drafts hold more facts, and gx commands save and screenshot UI mocks.
