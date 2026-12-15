# Rebase on main

## Problem Statement

A fix lands on main (for example the disk-leak fix) while implementation epics are running. Each epic's feature branch and its ticket branches keep the old code, so their agents keep hitting the bug until the epic merges. Today the Person cannot move a running epic onto the new main. Nothing rebases a feature branch after the epic's first launch, and nothing rebases ticket branches at all. The Person's only options are to wait, or to stop the epic and start over by hand.

## Solution

One web action on implementation epics: "Rebase on main". When the Person confirms, the epic is paused with the new reason "Rebasing on main". gx stops the epic's running agents at once and saves their uncommitted edits as a work-in-progress commit. It waits for any ticket merge or conflict agent that holds the feature branch. It rebases the feature branch onto trunk, then rebases each running or paused ticket branch onto the new feature branch. Then gx ends the pause by itself, and the epic runs again. The stopped agents continue in their old sessions, and are told the branch moved.

If the feature branch cannot be rebased, gx restores every branch as it was. The epic stays paused as "Rebase on main failed". The Person chooses "Try again" or "Resume without rebasing". If only one ticket branch cannot be rebased, gx restores that branch alone and the epic goes on. The ticket runs on the old base, and the epic says so.

There is no Resume button for the "Rebasing on main" pause, and no manual epic pause.

## User Stories

1. As a Person, I want a "Rebase on main" action in the ⋯ menu of an implementation epic, under Hold, so that I can move a running epic onto the fix that landed on main.
2. As a Person, I want the action to appear in every epic context menu (the epic card, the Queue row, the epic page's "More actions"), so that I find it wherever I see the epic.
3. As a Person, I want the action to be offered only once the epic's feature branch exists, so that I never rebase something that is not there.
4. As a Person, I want the action greyed with a reason while the epic merges into trunk, so that I do not rebase under a merge.
5. As a Person, I want the action greyed with a reason such as "This epic is based on epic A. Merge A first" when the epic's base epic is not merged, so that gx does not replay another epic's commits onto trunk.
6. As a Person, I want a confirm dialog titled "Rebase <epic> on main?" before anything stops, so that I do not stop agents by accident.
7. As a Person, I want the confirm to list the tickets whose branches will be rebased and to name the running ones, so that I know which agents stop.
8. As a Person, I want the confirm to say that no agents are running when none are, so that I know the action is harmless.
9. As a Person, I want the confirm to warn me about the force-push when the epic has an open PR, so that I am not surprised by a rewritten PR branch.
10. As a Person, I want the epic paused as "Rebasing on main" the moment I confirm, so that no new agent starts on code that is about to move.
11. As a Person, I want running agents stopped at once, so that the bug stops doing harm quickly.
12. As a Person, I want a stopped agent's uncommitted edits saved as one work-in-progress commit on its ticket branch, so that the rebase carries them along.
13. As a Person, I want merge-type and ci-fix agents (which work in the feature worktree) stopped with the others, so that nothing edits the feature worktree during the rebase.
14. As a Person, I want gx to wait for a running ticket merge or merge conflict agent instead of stopping it, so that a half-merged ticket is never cut off.
15. As a Person, I want the panel to say "Waiting for a ticket merge to finish" while gx waits, so that a long wait does not look like a hang.
16. As a Person, I want the feature branch rebased onto trunk as it is now, so that the epic gets the newest fix.
17. As a Person, I want a conflict while rebasing the feature branch to go to the existing conflict agent, so that I am asked only when that agent fails.
18. As a Person, I want each running or paused ticket branch rebased onto its new base, so that every agent sees the fix.
19. As a Person, I want a ticket cut from another ticket's branch rebased after that base, onto the base's new tip, so that stacked iteration branches stay stacked.
20. As a Person, I want ticket branches that are finished and waiting to merge left alone, so that the cherry-pick merge puts them on the new feature tip.
21. As a Person, I want a conflict while rebasing a ticket branch to go to the conflict agent, so that most conflicts fix themselves.
22. As a Person, I want a ticket branch that the conflict agent cannot rebase restored to its old tip, with the epic going on, so that one hard ticket does not block the fix for the rest.
23. As a Person, I want the epic to say which tickets are still on the old base, so that I know where the fix is missing.
24. As a Person, I want that note to clear when the ticket finishes or when a new "Rebase on main" rebases it, so that the note is never stale.
25. As a Person, I want a running ticket cut from a finished or failed base kept on the old base too, so that gx never rebases a branch whose base did not move.
26. As a Person, I want the "Rebasing on main" pause to end by itself on success, so that I do not have to remember to resume.
27. As a Person, I want stopped agents to continue in their old session, so that they keep their context.
28. As a Person, I want a fresh agent started when no session id was saved or the resume fails, so that a ticket never sticks.
29. As a Person, I want a resumed agent told that its branch was rebased, that the work-in-progress commit was undone and that files may have changed, so that it re-reads before it edits.
30. As a Person, I want a fresh agent told the same facts plus that the first commit on the branch is work-in-progress to continue, so that it finishes the work.
31. As a Person, I want a paused ticket with a branch rebased like a running one, so that it relaunches on the new code.
32. As a Person, I want an epic with an open PR force-pushed with `git push --force-with-lease origin <epic>` after a successful rebase, so that the PR shows the rebased branch without overwriting other people's work.
33. As a Person, I want a failed rebase to restore every branch and leave the epic paused as "Rebase on main failed", so that the epic never runs on the old code by itself.
34. As a Person, I want a primary "Try again" button in the steps panel and in the epic card footer, so that I can retry from where I see the failure.
35. As a Person, I want a secondary "Resume without rebasing" button, behind a confirm that says the epic keeps running on the old code, so that I can leave the failed pause on purpose.
36. As a Person, I want the panel to stay as "Last rebase on main" after "Resume without rebasing", with the step "Not rebased: the epic kept the old code", so that I remember what happened.
37. As a Person, I want a server restart during a rebase to restore the old branch tips and mark the rebase failed, so that no branch is left half rebased.
38. As a Person, I want the epic status to read "Rebasing on main · step N of 4" on the epic page, the epic card and the Queue row, so that I see progress anywhere.
39. As a Person, I want a steps panel on the epic page (stop agents, feature branch, ticket branches n of m, resume) with a conflict agent sub-line, so that I see exactly what gx does.
40. As a Person, I want the failed panel to mark the failed step, show "Not started" for skipped steps and end with "Restored every branch", so that I know the state of my branches.
41. As a Person, I want the panel to stay as "Last rebase on main" after a finish and to name any ticket still on the old base, so that I can check the result later.
42. As a Person, I want ticket rows to show "stopped", "rebased · resumes after" or "rebasing" during the rebase, so that I see each ticket's turn.
43. As a Person, I want a stacked dependent epic left alone when its base epic is rebased, so that its branch and agents are not disturbed.
44. As a Person, I want the action refused while a rebase is already running or failed on the epic (Try again is the way back), so that two rebases never overlap.
45. As a Person, I want the paused epic state to show the reason "Rebasing on main" or "Rebase on main failed" even when runnable work is left, so that I see why nothing starts.
46. As a Person, I want no Resume button on the "Rebasing on main" pause and no manual epic pause, so that the only epic pause stays one that gx owns.
47. As a Person, I want the run log to record the start, each step, a conflict agent, a ticket left on the old base, the finish, the failure and the abandon, so that I can investigate a rebase later.
48. As a Person, I want a notification only when a rebase fails, so that I am not pinged for a rebase that works.
49. As a maintainer, I want the glossary and ADR 0042 to describe this pause, so that the docs match the product.

## Implementation Decisions

### Action and eligibility

- "Rebase on main" is an impl-epic action in the web actions registry, in the lifecycle group under Hold. It shows in every epic context menu. There is no "Rebase all" button on the Queue page, and no CLI twin is required (ADR 0042: the web serves every pause).
- It is offered only when the feature branch exists. It is greyed, with a reason, when the epic merges into trunk (the check reads trunk live, ADR 0036, and takes the trunk guard once, without holding it), when the epic's base epic is not merged, and while `rebase_state` is `rebasing`.
- The base epic comes from an explicit `base:` or from a commitful blocker epic under the on-done release policy. An epic whose base is merged or is trunk is eligible.
- When `rebase_state` is `failed`, the only exits are the two buttons below. The menu action is not offered then.

### Pause model

- The epic's file gets a gx-written field `rebase_state` (`rebasing` or `failed`) with a reason text, stored like the merge block's `land_block_kind` and `land_block_reason`. gx writes `rebasing` at the Person's confirm, clears it on success, and sets `failed` on failure. The Person never edits it.
- The epic state function returns Paused first when `rebase_state` is set, with the reason "Rebasing on main" or "Rebase on main failed", even when runnable work is left.
- The schedule frontier returns nothing for an epic with `rebase_state` set. Every claim pick starts from the frontier, so no per-epic claim gate is added.
- A paused epic starts no epic merge into trunk, and the squash paths skip while the rebase marker exists, so nothing moves the feature ref during a rebase.
- Glossary edit: an epic is also Paused while `rebase_state` is set, even with runnable work left. The line "no manual epic pause" stays. The glossary also gains an entry for the new action and its two states.
- ADR 0042 amendment: a pause that gx starts and ends itself needs no web button, if it always ends in success or turns into the failed pause. This includes after a server restart. The failed pause has two web buttons. The spec's reason that gx cannot recover on its own from the failed pause: a conflict the conflict agent cannot fix needs the Person to choose between a retry and the old code.

### Locking and the marker

- gx takes the epic's merge lock (`land.lock`) for the whole rebase. A ticket merge, or a conflict agent inside a merge, holds that lock for up to 30 minutes. gx stops running ticket agents first, then waits for the lock, and never stops a merge or a conflict agent. The first step of the panel shows the wait as "Waiting for a ticket merge to finish".
- Merge-type and ci-fix agents run in the feature worktree with no lock. They are stopped like every other running agent.
- The rebase counts as a merge in flight for a graceful server stop. A graceful stop does not cut it off silently. The stop wait for this action is longer than the default merge wait, or the action ends as `failed` and restores. The implementer picks the mechanism.
- An on-disk marker next to the merge lock keeps only the old tips of the feature branch and of every ticket branch. The old tips are taken after the work-in-progress commits. The marker cannot carry the pause, because the pause starts at the confirm and the marker exists only once gx holds the lock.
- Start-up recovery: a server that starts with `rebase_state: rebasing` restores the old tips from the marker when there is one, changes nothing when there is none, and sets `rebase_state: failed` either way. It also writes `rebase-failed`. It aborts any rebase left half done in a worktree the marker names.

### Stopping agents and the session

- Before gx stops a running agent, it records the live session id into the ticket's saved session ids (today they are written only on finish and pause). gx stops each agent with a new stop kind, so the finishing and pausing paths do not run for it, and the ticket is not paused.
- gx saves the agent's uncommitted edits as one work-in-progress commit on the ticket branch before the rebase. The commit message is the implementer's choice. It is part of the old tip.
- A ticket without a live agent (paused, with a branch) has nothing to stop. Its branch is rebased, and it relaunches normally on its existing worktree.

### Rebase order and method

- Order: the feature branch is rebased onto trunk first. Then each running or paused ticket branch is rebased after its base: branches cut from the feature tip first, then branches cut from those, in chain order.
- Each ticket branch moves with a rebase that names the new base tip and the old base tip (`--onto <new base tip> <old base tip>`). The old base tip comes from the marker, because the merge base is wrong once the base branch was rewritten.
- A ticket branch whose base did not move is not rebased: it is a straggler. A finished ticket A waiting to merge is not rebased, so a running ticket B cut from A stays on the old base. When a ticket branch cannot be rebased and is restored, every ticket branch cut from it is a straggler too.
- A straggler keeps its session. The resume path treats its old tip like any other (see "After the rebase"). The cherry-pick merge puts finished tickets and stragglers on the new feature tip later, and a conflict there goes to the conflict agent as usual.
- A rebase conflict starts the existing conflict agent (`/gx-resolving-merge-conflicts`) in the worktree being rebased: the feature worktree for the feature branch, the ticket worktree for a ticket branch.

### Failure

- Feature branch failure: when the conflict agent cannot fix the feature branch, gx restores every branch from the marker (the feature branch and each ticket branch already rebased). The epic stays paused as "Rebase on main failed". It does not run on the old code by itself. Ticket agents stay stopped.
- Ticket branch failure: gx restores only that branch to its old tip. The feature branch and the other ticket branches keep their rebase. The epic runs again by itself and the rebase counts as done. No new pause reason is used for the ticket. The "Merge conflict" pause reason is a merge-time reason and is not reused.
- Straggler note: the epic names each ticket still on the old base (panel sub-line and the ticket row "running · old base"). The note clears when the ticket finishes or when a new "Rebase on main" rebases its branch. A second run rebases stragglers again and leaves already rebased branches alone.
- Failed exits, both web buttons:
  - "Try again" (primary), in the steps panel and in the epic card footer. It runs the whole rebase again from the start, with no second confirm, because the Person already confirmed and no agent is running.
  - "Resume without rebasing" (secondary), behind a standard confirm saying the epic keeps running on the old code. Its only effect is clearing `rebase_state` (and writing `rebase-abandoned`). gx has already restored every branch. Agents then resume as in "After the rebase".

### After the rebase

- Every ticket whose agent was running continues in its old agent session. gx falls back to a fresh start when no session id was saved or the resume fails (the existing cold-start fallback). Claude resumes on the headless and pty runners. Codex resumes on the pty runner only. The worktree path does not change in a rebase, so the session's working directory still matches.
- On the resume path gx runs `git reset --soft HEAD~1` in the ticket worktree before launch, so the work-in-progress commit becomes staged, uncommitted edits again, as the resumed conversation remembers them. This applies to a straggler's old tip too. A fresh start keeps the work-in-progress commit.
- gx tells a resumed agent through a resume prompt (a user turn, because a resumed Claude does not read a new system-prompt note and gx drops the launch note on a Codex resume). It says: the branch was rebased onto the new feature branch, the work-in-progress commit was undone, and files on disk may have changed, so re-read before editing. The exact wording is the implementer's choice.
- gx tells a fresh agent through a launch note with the same facts, plus that the first commit on the branch is work-in-progress to continue and fold into the real commit.
- The session id chosen for the resume is the one recorded at the stop. The existing selection by "answered question" is not reused as is. It keeps its checks for a changed harness and for a runner that cannot resume.
- A relaunch counts `base..branch` from the new feature tip with no extra code, because the existing worktree is reused and the tip is read again.
- When the rebase ends in success, an epic with an open PR is pushed with `git push --force-with-lease origin <epic>`.

### Stacked epics

- An epic whose base epic is unmerged is refused (see "Action and eligibility"), because a rebase onto trunk would replay the base epic's commits.
- Rebasing epic A leaves a dependent epic B alone: B keeps its branch, its agents and its old copy of A. B gets trunk's fix when A merges. The squash merge finds A's old commits in B by their `Ralph-Loop-Ticket` lines, which a rebase keeps.

### Web UI

The Person approved variant B, the steps panel (stored mock, see Mock states).

- Confirm: the standard confirm dialog (title, body lines, rows, warnings, Cancel `n`, confirm `y`). It lists the tickets whose branches are rebased and names the running ones. With an open PR it adds the force-push warning. With nothing running it says no agents are running.
- Status: "Rebasing on main · step N of 4" in the waiting tone, on the epic page, the epic card and the Queue row (they share the epic card). The four steps: stop agents and save their edits; rebase the feature branch (a conflict agent shows as a sub-line); rebase ticket branches (n of m, naming the current ticket); resume agents. A wait for a ticket merge shows as the line "Waiting for a ticket merge to finish" on the first step. The mock never shows that line.
- Ticket rows during the rebase: "stopped", "rebased · resumes after" or "rebasing".
- Failed: status "Rebase on main failed" in the paused tone. The sub-line says every branch was restored and the epic stays paused until the Person acts. It never says the epic runs on the old code. The panel marks the failed step, shows "Not started" for skipped steps, and ends with the step "Restored every branch" and the line "The epic stays paused until you try again or resume without rebasing". Ticket rows show "stopped". The panel and the epic card footer show "Try again" (primary) and "Resume without rebasing" (secondary). The stored mock's failed states still show "running" and "resumed agents": the implementer follows this text, and the Person's approval covers the layout only.
- Finished: the panel stays as "Last rebase on main". With a straggler it shows the step "Rebased ticket branches · 2 of 3" and the sub-line "06 Add soak run is still on the old base", and the row reads "running · old base". After "Resume without rebasing" it shows the step "Not rebased: the epic kept the old code".
- No 390 px state was mocked. The panel and buttons follow the existing epic page rules at narrow widths.

### Sample texts

All wording in the stored mock is sample text, not final. The implementer may adjust it. No product code matches or parses these samples, and a fake or test may print one only as arbitrary text, never asserted as the product's real wording.

- `$(gx tickets root)/rebase-mid-implement/mocks/04-rebase-status-ui.html`, state `menu-greyed`, part `rebase-item`: "Epic is merging into main". Sample, not final.
- Same mock, states `b-page-rebasing` and `b-card-rebasing`, part `status`: "Rebasing on main · step 3 of 4". Sample, not final.
- Same mock, state `b-page-conflict`, part `status`: "Rebasing on main · step 2 of 4". Sample, not final.
- Same mock, states `b-page-failed` and `b-card-failed`, part `status`: "Rebase on main failed". Sample, not final.
- Same mock, state `b-page-old-base`, part `status`: "Running". Sample, not final.
- Same mock, states `b-page-rebasing`, `b-page-conflict`, `b-page-failed` and `b-page-old-base`, part `panel`: the step titles, sub-lines and ticket row labels ("stopped", "rebased · resumes after", "rebasing", "running", "paused", "blocked", "running · old base"). Sample, not final (the failed state's "running" is out of date, see Failed above).
- Same mock, states `confirm` and `confirm-idle`, part `dialog`: the dialog title, lines and warning. Sample, not final.

### Run log and notifications

- The server writes seven new run-log events with the existing epic-level event writer, like `dirty-trunk-landed`. Ticket events name the ticket in the Ticket field.
  - `rebase-started`: the Person confirmed and the epic is paused.
  - `rebase-step`: one per finished step (agents stopped, feature branch rebased, each ticket branch rebased). The Reason names the step and the ticket.
  - `rebase-conflict`: the conflict agent took over a branch. A second line is written when it ends, with the outcome.
  - `rebase-ticket-old-base`: a ticket stays on the old base.
  - `rebase-finished`: the pause ended and the epic runs again.
  - `rebase-failed`: every branch was restored. The Reason holds the failing step and the conflicting files. A restart that sets `rebase_state: failed` writes it too.
  - `rebase-abandoned`: the Person chose "Resume without rebasing".
- The existing `epic-rebase-skipped` (first-launch rebase) is unchanged. `conflict-hit` and `conflict-resolved` are not reused: they mean a merge cherry-pick conflict, and the investigation skill and the stats read them that way.
- No new failure Kind: `rebase-failed` and `rebase-conflict` put the failing step and conflicting files in the Reason, as `epic-rebase-skipped` does.
- Notifications: failure only, through the existing "Epic paused" catalog row. On `rebase-failed` gx sends the epic-level pause message with the label "Rebase on main failed" and the reason. The row's hint becomes "An epic is blocked from merging, or its rebase on main failed". No message on start, finish, steps, the conflict agent or stragglers. No new catalog row. Chat stays at ticket granularity or coarser (ADR 0022), so the steps panel and the run log hold the detail.

## Testing Decisions

- A good test checks external behaviour: branch contents and tips, the epic's stored state, run-log events, notifications and what the web shows. It does not check internal helper calls.
- Seam 1 (main seam): a Go integration test of the rebase action through the server's action entry point, on real git repositories with the existing fake agents and fake runner. Reason: the whole behaviour (pause, stop, lock wait, order, restore, resume, restart recovery) lives in the server and is only visible through git state, the epic file, the run log and launch records. It covers stories 10 to 37, 43 to 48 and the recovery after a restart (extending the existing merge recovery tests).
- Seam 2: the Playwright flow below, driven against a fixture server. Reason: the real browser path from menu to confirm to the steps panel and the two failed-state buttons cannot be seen in a Go test.
- Seam 3: vitest component tests of the actions registry entry (eligibility and greyed reasons), the confirm dialog contents and the panel states from epic data. Reason: these are pure UI states with many variants, cheaper than flows.
- Prior art: the merge recovery tests, the ticket write verb tests with fake agents, the epic page and actions registry vitest files, and the existing epic menu flows in the e2e catalog.
- Tests follow the repo's test rules: readiness waits, capped processes, and no real sleeps.

## New e2e flows

New e2e flows: 1

- Title: "Rebase on main: confirm, rebase, fail, try again, resume without rebasing".
- Scenario: a fixture epic with a feature branch, one running ticket and one paused ticket, and a trunk that moved. The flow opens the epic ⋯ menu, picks "Rebase on main", reads the confirm, confirms, sees "Rebasing on main" and the steps panel, then sees the finished "Last rebase on main" panel. A second pass forces a feature-branch conflict that the fake conflict agent cannot fix, sees "Rebase on main failed", presses "Try again", fails again, and presses "Resume without rebasing".
- Why vitest or a Go test cannot cover it: it needs the real server, git, the fixture agents and the browser together, to prove that the menu, confirm, status line, panel and both buttons agree with the stored state. The state variants themselves are covered by vitest and Go tests.

## Verification

Eligibility and confirm (stories 1 to 9)
- Flow-catalog flows: the epic ⋯ menu flow (Move to workspace, Hold, Archive, Copy ID), extended to show "Rebase on main" under Hold on an impl epic and not on a ticket card.
- New flow: the new "Rebase on main" flow above (menu and confirm part). Fixture scenario `rebase-on-main`, shapes `idle` (no running agent), `running` (two running tickets), `pr` (open PR), `merging` (epic merging into trunk), `stacked` (base epic unmerged), `no-branch` (feature branch missing).
- Check: in each shape the menu item is shown, greyed with the right reason, or absent as described. The confirm lists tickets, names the running ones, shows the force-push warning only in `pr`, and says no agents are running in `idle`. Mock states: `menu`, `menu-greyed`, `confirm`, `confirm-idle`.

Pause and stop (stories 10 to 15, 44 to 46)
- Flow-catalog flows: the new "Rebase on main" flow.
- CLI and server checks: after confirm, `gx tickets show <project>:<epic>` shows `rebase_state: rebasing`; `gx server epics` shows the epic Paused with reason "Rebasing on main"; `gx agents list` shows no agent for the epic's tickets (exit 0, none listed); no ticket of the epic starts while the field is set; the epic page has no Resume button.
- New scenario: `rebase-on-main` with a held merge (a test hook that holds `land.lock`) shows the "Waiting for a ticket merge to finish" line, and the merge agent is never stopped.

Rebase of the branches (stories 16 to 25, 31, 43)
- Flow-catalog flows: the new "Rebase on main" flow.
- CLI and server checks: after the rebase, `git -C <feature worktree> merge-base --is-ancestor <trunk tip> <feature>` exits 0, and each running or paused ticket branch has the new feature tip as an ancestor. A finished ticket branch is unchanged. A ticket cut from another ticket's branch sits on that branch's new tip. A dependent stacked epic's branch is unchanged. A conflicting ticket branch ends at its old tip, the epic runs, and the epic page names the ticket as on the old base until it finishes.
- New scenarios: `rebase-on-main` shapes `conflict-feature` (conflict the fake conflict agent fixes), `conflict-ticket` (conflict it cannot fix), `leaf-chain` (a ticket cut from another ticket's branch), `finished-base` (a running ticket on a finished base).

Resume and agents (stories 11, 12, 26 to 30, 32)
- Flow-catalog flows: the new "Rebase on main" flow.
- CLI and server checks: after the pause ends, each stopped agent restarts with its recorded session id (the launch record says "resumed"); with no saved id or a failing resume, the launch record says "cold-start". On a resumed ticket the worktree shows the work-in-progress edits as staged changes and the branch has no work-in-progress commit. On a fresh start the commit stays. The first input to a resumed agent holds the rebase notice; a fresh agent's launch note holds it. With an open PR, the fake `gh`/git remote log shows one `--force-with-lease` push of `<epic>`.
- New scenarios: `rebase-on-main` shapes `running` and `pr`, and a fake agent that records its session id and its first prompt.

Failure and exits (stories 33 to 36, 48)
- Flow-catalog flows: the new "Rebase on main" flow (second pass).
- CLI and server checks: on a feature-branch conflict the conflict agent cannot fix, every branch tip equals its pre-rebase tip, `gx tickets show` shows `rebase_state: failed`, `gx server epics` shows Paused with "Rebase on main failed", and the run log holds `rebase-failed` with the failing step and files. One "Epic paused" notification is sent. "Try again" runs the rebase again. "Resume without rebasing" clears `rebase_state`, writes `rebase-abandoned`, and the agents resume.
- Mock states: `b-page-failed`, `b-card-failed`.

Restart (story 37)
- Flow-catalog flows: none; the restart recovery is covered by a Go integration test, and the flow `restart-run` shows the restart helpers.
- CLI and server checks: kill the server during a rebase (fake step that holds), start it again, and `gx tickets show` shows `rebase_state: failed`, branch tips equal the marker's old tips, no `rebase-merge` directory is left in the named worktrees, and the run log holds `rebase-failed`.

Status and panel (stories 38 to 42)
- Flow-catalog flows: the new "Rebase on main" flow (status and panel steps).
- CLI and server checks: `gx server epics` shows the status "Rebasing on main" while it runs and no status of that kind after.
- New scenarios: `rebase-on-main` shapes for each mock state below.
- Mock states: `b-page-rebasing`, `b-page-conflict`, `b-page-failed`, `b-page-old-base`, `b-card-rebasing`, `b-card-failed`.

State, events and notifications (stories 45 to 49)
- Flow-catalog flows: none beyond the new flow.
- CLI and server checks: `gx tickets show` of the epic shows `rebase_state` only while a rebase runs or has failed; the run log of one full run holds `rebase-started`, `rebase-step` (one per step), `rebase-conflict` (when a conflict agent ran), `rebase-ticket-old-base` (when a ticket stayed), then `rebase-finished`; no `rebase-*` notification besides the failure one. The glossary Paused entry and ADR 0042 hold the amendments above, and the notification catalog row "Epic paused" has the widened hint.

Mock states (stored mock `$(gx tickets root)/rebase-mid-implement/mocks/04-rebase-status-ui.html`, all at width 1000, fixture scenario `rebase-on-main`):
- `menu`: width 1000, shape `running`, parts `menu`, `rebase-item`.
- `menu-greyed`: width 1000, shape `merging`, parts `menu`, `rebase-item`.
- `confirm`: width 1000, shape `running`, part `dialog`.
- `confirm-idle`: width 1000, shape `idle`, part `dialog`.
- `b-page-rebasing`: width 1000, shape `running`, parts `status`, `actions`, `panel`.
- `b-page-conflict`: width 1000, shape `conflict-feature`, parts `status`, `actions`, `panel`.
- `b-page-failed`: width 1000, shape `failed`, parts `status`, `actions`, `panel`.
- `b-page-old-base`: width 1000, shape `conflict-ticket`, parts `status`, `actions`, `panel`.
- `b-card-rebasing`: width 1000, shape `running`, part `card`.
- `b-card-failed`: width 1000, shape `failed`, part `card`.

The fixture scenario `rebase-on-main` and its shapes do not exist yet. They are new scenarios to write.

## Out of Scope

- Automatic rebase whenever trunk moves: trunk moves often, and each rebase stops running agents.
- A "Rebase all running epics" button on the Queue page: the Person asked for a per-epic action in the actions registry.
- A manual epic pause with its own Resume: the only epic pause is "Rebasing on main", which gx starts and ends itself.
- Rebasing ticket branches that are finished and waiting to merge: the cherry-pick merge already handles a moved feature branch.
- Rebasing a dependent epic when its base epic is rebased.
- A CLI command for the action.

## Further Notes

- Why: a fix lands on main (for example the disk-leak fix) while epics run. Their branches keep the old code, so their agents keep hitting the bug until the epic merges.
- The archived `gx:queue-and-epics` map planned an at-claim rebase of idle epics and a Soft/Hard epic pause. It was never built, so this design does not depend on it.
- Not covered by a live run: a resumed agent continuing mid-turn after its branch was rebased under it. The resume prompt tells it to re-read files, and the cold-start fallback stays for a resume that fails.
- The first-launch rebase of the feature branch onto its base (with `epic-rebase-skipped` on conflict) is unchanged.
