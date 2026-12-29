# Rebase on main

## Problem Statement

A fix lands on main (for example the disk-leak fix) while implementation epics are running. Each epic's feature branch and its ticket branches keep the old code, so their agents keep hitting the bug until the epic merges. Today the Person cannot move a running epic onto the new main. Nothing rebases a feature branch after the epic's first launch, and nothing rebases ticket branches at all. The Person's only options are to wait, or to stop the epic and start over by hand.

## Solution

One web action on implementation epics: "Rebase on main". When the Person confirms, the epic is paused with the new reason "Rebasing on main". gx stops the epic's running agents at once and saves their uncommitted edits as a work-in-progress commit. It waits for any ticket merge or conflict agent that holds the feature branch. It rebases the feature branch onto trunk, then rebases each running or paused ticket branch onto the new feature branch. Then gx ends the pause by itself, and the epic runs again. The stopped agents continue in their old sessions, and are told the branch moved. If the epic's branch exists on origin, gx force-pushes it with a lease. When someone else pushed to it, gx does not overwrite their work, and the Person can choose "Push again" after seeing their commits.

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
9. As a Person, I want the confirm to warn me about the force-push when the epic's branch exists on origin (with or without a PR), so that I am not surprised by a rewritten remote branch.
10. As a Person, I want the epic paused as "Rebasing on main" the moment I confirm, so that no new agent starts on code that is about to move.
11. As a Person, I want running agents stopped at once, so that the bug stops doing harm quickly.
12. As a Person, I want a stopped agent's uncommitted edits saved as one work-in-progress commit on its ticket branch (gx always makes that commit, empty if there are no edits), so that the rebase carries them along and gx always knows whether a work-in-progress commit exists.
13. As a Person, I want merge-type and ci-fix agents (which work in the feature worktree) stopped with the others, with their edits saved as a work-in-progress commit on the feature branch (made once gx holds the merge lock, undone by gx right after the feature branch is rebased), so that nothing edits the feature worktree during the rebase and nothing is lost.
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
25. As a Person, I want a running ticket cut from a finished, cancelled or failed base kept on the old base too, so that gx never rebases a branch whose base did not move. A "failed base" is a base whose own branch rebase failed and was restored. It is not a paused ticket (story 31).
26. As a Person, I want the "Rebasing on main" pause to end by itself on success, so that I do not have to remember to resume.
27. As a Person, I want stopped agents to continue in their old session, so that they keep their context.
28. As a Person, I want a fresh agent started when no session id was saved or the resume fails, so that a ticket never sticks.
29. As a Person, I want a resumed agent told that its branch was rebased, that the work-in-progress commit was undone, and which files the rebase changed on the base, so that it re-reads any file it relied on before it edits.
30. As a Person, I want a fresh agent told the same facts plus that its earlier uncommitted edits are in the worktree to continue (the work-in-progress commit is undone before every launch, resumed or fresh), so that it finishes the work and no work-in-progress commit ever reaches a merge.
31. As a Person, I want a paused ticket with a branch rebased like a running one (its unsaved edits saved as a work-in-progress commit first, and a note left for its next launch), so that it relaunches on the new code and knows the branch moved.
32. As a Person, I want an epic whose branch exists on origin (open PR or not) force-pushed after a successful rebase with a lease on the remote tip that gx read live (`git push --force-with-lease=<epic>:<tip> origin <epic>`), so that the remote branch shows the rebased branch without overwriting other people's work.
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
47. As a Person, I want the run log to record the start, each step, a conflict agent, a ticket left on the old base, a refused force-push, the finish, the failure and the abandon, so that I can investigate a rebase later.
48. As a Person, I want a notification only when a rebase fails or its force-push is refused, so that I am not pinged for a rebase that works.
49. As a maintainer, I want the glossary and ADR 0042 to describe this pause, so that the docs match the product.
50. As a Person, I want a "Push again" button on the "Not pushed" step after a refused force-push, behind a confirm that lists the remote commits that are not on the local branch, so that I can decide to overwrite them, and I want the PR flow not to push the epic's branch until I do.

## Implementation Decisions

### Action and eligibility

- "Rebase on main" is an impl-epic action in the web actions registry, in the lifecycle group under Hold. It shows in every epic context menu. There is no "Rebase all" button on the Queue page, and no CLI twin is required (ADR 0042: the web serves every pause).
- It is offered only when the feature branch exists. It is greyed, with a reason, when the epic merges into trunk (the check reads trunk live, ADR 0036, and takes the trunk guard once, without holding it), when the epic's base epic is not merged, and while `rebase_state` is `rebasing`.
- The base epic comes from an explicit `base:` or from a commitful blocker epic under the on-done release policy. An epic whose base is merged or is trunk is eligible.
- When `rebase_state` is `failed`, the only exits are the two buttons below. The menu action is not offered then. The server also refuses the action itself, with the reason, while `rebase_state` is `rebasing` or `failed`, so a second request (a double click, a stale page) never starts a second rebase.

### Pause model

- The epic's file gets three gx-written fields, `rebase_state` (`rebasing` or `failed`), `rebase_reason` (the reason text) and `rebase_push` (`pending` or `refused`, see "After the rebase"), stored like the merge block's `land_block_kind` and `land_block_reason`. All three are listed in `EpicServerStamped`. A migration step in the `tickets/ticketmigrate` pattern covers them: a version bump that changes nothing, because an absent field means no rebase. gx writes `rebasing` at the Person's confirm, clears `rebase_state` and `rebase_reason` on success, and sets `failed` on failure. `rebase_push` is not a pause: the epic runs while it is set. The Person never edits these fields.
- The epic state function returns Paused first when `rebase_state` is set, with the reason "Rebasing on main" or "Rebase on main failed", even when runnable work is left. That function also reads the delivery state and the server's claim times, not only the epic file. Four other paths set or overlay Paused. Each one must show the rebase pause (or "Rebase on main failed") and never overwrite it with another Paused reason or with a non-paused state:
  - `server/epics/epiclist.go` (the epic list): reads `rebase_state` and keeps the rebase pause and its reason.
  - `server/epics/epicpr.go` (the PR overlay): leaves a rebase pause as it is and does not replace its reason.
  - `server/prflow/tryagain.go` (the PR flow's try-again path): does nothing to the epic's state while `rebase_state` is set, and its Paused result never replaces the rebase reason.
  - `server/merge/epicmerge.go` (the epic merge): starts no merge while `rebase_state` is set, and a merge block never replaces the rebase pause.
- The schedule frontier returns nothing for an epic with `rebase_state` set. Every claim pick starts from the frontier, so no new per-epic "do not claim" flag is added. The existing per-epic limit on running tickets and the per-ticket claim hold stay as they are.
- The frontier covers claims only. One launch guard sits at the single point where gx launches any agent for the epic, and it refuses to start while `rebase_state` is set. It covers every start path that skips the frontier: the relaunch of a dead holder or hung pane (`server/sched/run.go`), the start-up `ReclaimRuns`, the resume after an answered question, and a ci-fix run started by the PR flow. A ticket that was running and that gx stopped for the rebase goes back to open (its claim is released). When the pause ends, the frontier claims it again and it resumes its old session (see "After the rebase"). A ticket that is paused with a question the Person answered during the rebase stays paused with its answer. It resumes through the existing answered-question path when `rebase_state` clears, and reads the rebase note then (see "Stopping agents and the session"). The guard never drops the answer.
- A paused epic starts no epic merge into trunk, and the squash paths skip while the rebase marker exists, so nothing moves the feature ref during a rebase.
- Race at confirm: gx writes `rebase_state: rebasing` first, then runs the trunk-merge check (it takes the trunk guard once, without holding it). If an epic merge had already started, the action fails cleanly: it clears `rebase_state` and tells the Person that the epic is merging.
- Glossary edit: the Paused entry says an epic is Paused when it has no runnable work left but a Paused ticket, and also names the merge-blocked epic as Paused with no Paused ticket. The edit adds a third case: an epic is also Paused while `rebase_state` is set, even with runnable work left. The line "no manual epic pause" stays. The glossary also gains an entry for the new action and its two states.
- ADR 0042 amendment: a pause that gx starts and ends itself needs no web button, if it always ends in success or turns into the failed pause. This includes after a server restart. The failed pause has two web buttons. The spec's reason that gx cannot recover on its own from the failed pause: a conflict the conflict agent cannot fix needs the Person to choose between a retry and the old code.

### Locking and the marker

- gx takes the epic's merge lock (`land.lock`) for the whole rebase. A ticket merge, or a conflict agent inside a merge, holds that lock for up to 30 minutes. gx stops running ticket agents first, then waits for the lock, and never stops a merge or a conflict agent. The first step of the panel shows the wait as "Waiting for a ticket merge to finish".
- The wait for `land.lock` is capped at 70 minutes (the same as `mergeDeferCap`). When the cap passes, the rebase ends as `failed`: gx restores the branches it touched (none yet, if it never got the lock), sets `rebase_state: failed` and writes `rebase-failed` with the reason "Timed out waiting for a ticket merge". This keeps the pause from lasting forever, because it has no Resume button. A lock whose owner is dead (the `OrphanMergeLock` check) is cleared at once instead of waited on.
- Merge-type and ci-fix agents run in the feature worktree and take no `land.lock`. They hold only the short worktree lock while the feature worktree is prepared. They are stopped like every other running agent, at the first step. Their edits are committed only once gx holds `land.lock` and no cherry-pick is in progress in the feature worktree, because a ticket merge or a conflict agent works in that worktree under the lock and a commit there could capture half-merged files. The commit is a work-in-progress commit on the feature branch, made before the feature branch is rebased and undone by gx right after it (see "Stopping agents and the session"). Work-in-progress commits on ticket branches are made before the lock wait, because those worktrees are not shared with a merge.
- There is no special wait for a graceful server stop. A server that stops during a rebase is handled like a crash: on the next start gx finds the marker, restores every branch from the old tips and sets `rebase_state` to `failed` (see start-up recovery below).
- An on-disk marker next to the merge lock keeps the old tips of every ticket branch (taken after their work-in-progress commits) and two tips of the feature branch: the tip before the feature work-in-progress commit (the old base of every ticket branch) and the tip after it (the point a restore returns to, followed by the undo of that commit). It also keeps the remote tip of `origin/<epic>` that gx read live (see "After the rebase"). The marker cannot carry the pause, because the pause starts at the confirm and the marker exists only once gx holds the lock.
- Start-up recovery: a server that starts with `rebase_state: rebasing` restores the old tips from the marker when there is one, changes nothing when there is none, and sets `rebase_state: failed` either way. It also writes `rebase-failed`. It aborts any rebase left half done in a worktree the marker names.

### Stopping agents and the session

- Before gx stops a running agent, it records the live session id into the ticket's saved session ids (today they are written only on finish and pause). gx stops each agent with a new stop kind, so the finishing and pausing paths do not run for it, and the ticket is not paused.
- gx always makes the work-in-progress commit on the ticket branch before the rebase: `git commit --allow-empty` with the trailer `Ralph-Loop-Wip: 1`, after `git add -A`. It is empty when the agent had no uncommitted edits. The message text is the implementer's choice. The commit is part of the old tip. Because it always exists, gx knows what the undo may remove: the undo (`git reset --soft HEAD~1`, see "After the rebase") runs only when the tip commit carries the `Ralph-Loop-Wip` trailer, so it never removes an agent's real commit. A second run ("Try again") whose tip already carries the trailer, in a clean worktree, reuses that commit instead of stacking another.
- Merge-type and ci-fix agents work in the feature worktree. gx makes the same work-in-progress commit on the feature branch (after it holds `land.lock`, see "Locking and the marker"), rebases the feature branch, and undoes the commit in the feature worktree right after that rebase, by the same trailer rule. The undo runs before any ticket branch is rebased and before any launch, so no ticket branch ever contains the feature work-in-progress commit, and both kinds of agent find their edits uncommitted again. When a merge-type and a ci-fix agent share the feature worktree, one commit holds both agents' edits and the undo hands both back as uncommitted changes. A merge-type agent resumes its old session, like a ticket agent. A ci-fix agent is started by the PR flow, not by a ticket claim. gx stops it, and the PR flow starts it again cold (no session resume) after the pause ends, with a prompt note that the uncommitted edits in the worktree are its own earlier work. The launch guard in "Pause model" keeps the PR flow from starting it during the pause.
- A paused ticket with a branch has no live agent to stop, but its worktree can hold unsaved edits, and `git rebase` refuses a dirty worktree. gx saves those edits as the same work-in-progress commit (always made, trailer `Ralph-Loop-Wip: 1`) before the rebase, and undoes it at the ticket's next launch, with the same trailer rule. The ticket stays paused and its branch is rebased.
- Rebase note: after it rebases a ticket branch, gx writes a note for that ticket holding the new base and the files the rebase changed (`git diff --name-only <old feature tip before the work-in-progress commit> <new feature tip>`, both without any work-in-progress commit). The ticket's next launch or resume (an agent restart, or a resume after an answered question) reads the note, adds it to the resume prompt or the launch note, and then deletes it. This is how a paused ticket that resumes its session later learns that its branch moved. A new "Rebase on main" before the next launch replaces the note.

### Rebase order and method

- Order: the feature branch is rebased onto trunk first. Then each running or paused ticket branch is rebased after its base: branches cut from the feature tip first, then branches cut from those, in chain order.
- Each ticket branch moves with a rebase that names the new base tip and the old base tip (`--onto <new base tip> <old base tip>`). The old base tip comes from the marker (for the feature branch, the tip before the feature work-in-progress commit), because the merge base is wrong once the base branch was rewritten. The new base tip is the rebased feature tip after the feature work-in-progress commit was undone.
- A ticket branch whose base did not move is not rebased: it is a straggler. A finished ticket A waiting to merge is not rebased, so a running ticket B cut from A stays on the old base. A cancelled ticket's branch is left alone in the same way: no work-in-progress commit, rebase, conflict agent or rebase note, and a ticket cut from it is a straggler. When a ticket branch cannot be rebased and is restored (a "failed base"), every ticket branch cut from it is a straggler too.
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

- Every ticket whose agent was running continues in its old agent session. The frontier claims a stopped ticket again after the pause ends (it was released, see "Pause model"). gx falls back to a fresh start when no session id was saved or the resume fails (the existing cold-start fallback). Claude resumes on the headless and pty runners. Codex resumes on the pty runner only. The worktree path does not change in a rebase, so the session's working directory still matches. A ci-fix agent is the exception: the PR flow starts it cold.
- Before every launch of a ticket after a rebase, resumed or fresh, gx runs `git reset --soft HEAD~1` in the ticket worktree, so the work-in-progress commit becomes staged, uncommitted edits again, as a resumed conversation remembers them. gx runs it only when the tip commit (the last commit, not the first) carries the `Ralph-Loop-Wip` trailer, and does nothing otherwise. This applies to a straggler's old tip, to "Try again" and to "Resume without rebasing" too. Because the undo runs on every launch, no work-in-progress commit, empty or not, reaches the ticket merge (a plain `git cherry-pick base..branch` stops on an empty commit and would start a conflict agent for nothing) or trunk. The feature worktree's commit is undone earlier, right after the feature rebase (see "Stopping agents and the session").
- gx tells a resumed agent through a resume prompt (a user turn, because a resumed Claude does not read a new system-prompt note and gx drops the launch note on a Codex resume). Ticket 11 showed that a bare "your branch was rebased" does not work: the agent did not notice the moved base by itself. So the prompt must say: the branch was rebased onto the new feature branch, the work-in-progress commit was undone, and the list of files the rebase changed (the output of `git diff --name-only <old feature tip> <new feature tip>`), with the instruction to re-read any file the agent relied on before it edits. gx adds the rebase note (see "Stopping agents and the session") to it, then deletes the note. The rest of the wording is the implementer's choice.
- gx tells a fresh agent through a launch note with the same facts and the same file list, plus that its earlier uncommitted edits are in the worktree, to continue.
- After the undo, the agent's commit step stages with `git add -A`. A soft reset leaves files both staged and modified (`MM`), so a plain `git commit` would miss edits. The resume prompt and the launch note both say so.
- The session id chosen for the resume is the one recorded at the stop. The existing selection by "answered question" is not reused as is. It keeps its checks for a changed harness and for a runner that cannot resume.
- A relaunch counts `base..branch` from the new feature tip with no extra code, because the existing worktree is reused and the tip is read again.
- Remote tip: the confirm's force-push warning and the rebase both read the remote live (`git ls-remote origin refs/heads/<epic>`, ADR 0036 style), never the local `origin/<epic>` tracking ref, because `git fetch origin` moves that ref (`git/remote.go:62`) and a branch deleted on the remote still looks present locally. When gx takes `land.lock` it reads the remote tip again and stores it in the marker. With no remote branch, gx does not push and shows no warning. When the remote tip is not the feature branch's old tip or one of its ancestors (someone pushed commits gx does not have), gx skips the push and treats it as refused.
- When the rebase ends in success, gx first sets `rebase_push: pending` (when the remote branch exists), then ends the pause and writes `rebase-finished`. Then it pushes with `git push --force-with-lease=<epic>:<stored remote tip> origin <epic>`, with or without a PR (so a closed PR does not leave the remote branch diverged). On success it clears `rebase_push`. While `rebase_push` is set, the PR flow does not push `<epic>` (the same guard point as the launch guard, covering `server/prflow/open.go` and every other push of the epic branch).
- If the push is refused (someone pushed to the branch), the epic keeps running, because the local rebase succeeded. gx sets `rebase_push: refused` and writes the run-log event `rebase-push-refused` (after `rebase-finished`). It sends the "Epic paused" notification row with the label "Rebase on main: push refused". The epic is not paused, so the message text does not say it is. The panel's last step says "Not pushed: someone pushed to the branch" and shows a "Push again" button.
- "Push again" (a web button in the panel, behind a standard confirm): gx fetches the branch, and the confirm lists the remote commits that are not on the local branch and says that they will be overwritten. On confirm, gx reads the remote tip live and pushes with `--force-with-lease=<epic>:<that tip>`. On success it clears `rebase_push`, writes a `rebase-step` event with the Reason "pushed again", and the last step reads "Pushed". A refusal writes `rebase-push-refused` again and leaves `rebase_push: refused`. Bringing the other person's commits into the branch is manual and out of scope. The button needs no CLI twin.

### Stacked epics

- An epic whose base epic is unmerged is refused (see "Action and eligibility"), because a rebase onto trunk would replay the base epic's commits.
- Rebasing epic A leaves a dependent epic B alone: B keeps its branch, its agents and its old copy of A. B gets trunk's fix when A merges. The squash merge finds A's old commits in B by their `Ralph-Loop-Ticket` lines, which a rebase keeps.

### Web UI

The Person approved variant B, the steps panel (stored mock, see Mock states).

- Confirm: the standard confirm dialog (title, body lines, rows, warnings, Cancel `n`, confirm `y`). It lists the tickets whose branches are rebased and names the running ones. When the live remote check finds `origin/<epic>` (PR or not) it adds the force-push warning. With nothing running it says no agents are running.
- Status: "Rebasing on main · step N of 4" in the waiting tone, on the epic page, the epic card and the Queue row (they share the epic card). The four steps: stop agents and save their edits; rebase the feature branch (a conflict agent shows as a sub-line); rebase ticket branches (n of m, naming the current ticket); resume agents. A wait for a ticket merge shows as the line "Waiting for a ticket merge to finish" on the first step. The mock never shows that line.
- Ticket rows during the rebase: "stopped", "rebased · resumes after" or "rebasing".
- Failed: status "Rebase on main failed" in the paused tone. The sub-line says every branch was restored and the epic stays paused until the Person acts. It never says the epic runs on the old code. The panel marks the failed step, shows "Not started" for skipped steps, and ends with the step "Restored every branch" and the line "The epic stays paused until you try again or resume without rebasing". Ticket rows show "stopped". The panel and the epic card footer show "Try again" (primary) and "Resume without rebasing" (secondary). The stored mock's failed states (`b-page-failed`, `b-card-failed`) show exactly this, and its `b-page-resumed` and `b-page-push-refused` states show the two finished panels below. The Person's approval covers the layout only.
- Finished: the panel stays as "Last rebase on main". With a straggler it shows the step "Rebased ticket branches · 2 of 3" and the sub-line "06 Add soak run is still on the old base", and the row reads "running · old base". After "Resume without rebasing" it shows the step "Not rebased: the epic kept the old code". When the force-push was refused, the last step says "Not pushed: someone pushed to the branch" and a "Push again" button follows it (see "After the rebase"). The stored mock's `b-page-push-refused` state shows the button, `push-again-confirm` shows its confirm and `b-page-pushed` shows the "Pushed" panel.
- No 390 px state was mocked. The panel and buttons follow the existing epic page rules at narrow widths.

### Sample texts

Wording in the stored mock is sample text, not final, except the texts the map decided: the step titles "Not rebased: the epic kept the old code", "Not pushed: someone pushed to the branch" and "Restored every branch", the buttons "Try again", "Resume without rebasing" and "Push again", the notification labels "Rebase on main failed" and "Rebase on main: push refused", and the failure reason "Timed out waiting for a ticket merge". Those are final spec wording and tests may assert them. For every other sample, the implementer may adjust it, no product code matches or parses it, and a fake or test may print one only as arbitrary text, never asserted as the product's real wording.

- `$(gx tickets root)/rebase-mid-implement/mocks/14-mock-push-again-v2.html`, state `menu-greyed`, part `rebase-item`: "Epic is merging into main". Sample, not final.
- Same mock, states `b-page-rebasing` and `b-card-rebasing`, part `status`: "Rebasing on main · step 3 of 4". Sample, not final.
- Same mock, state `b-page-conflict`, part `status`: "Rebasing on main · step 2 of 4". Sample, not final.
- Same mock, states `b-page-failed` and `b-card-failed`, part `status`: "Rebase on main failed". Sample, not final.
- Same mock, state `b-page-old-base`, part `status`: "Running". Sample, not final.
- Same mock, states `b-page-rebasing`, `b-page-conflict`, `b-page-failed` and `b-page-old-base`, part `panel`: the step titles, sub-lines and ticket row labels ("stopped", "rebased · resumes after", "rebasing", "running", "paused", "blocked", "running · old base"). Sample, not final.
- Same mock, states `b-page-resumed`, `b-page-push-refused` and `b-page-pushed`, part `status`: "Running". Sample, not final. Their last panel steps are the final texts "Not rebased: the epic kept the old code", "Not pushed: someone pushed to the branch" and "Pushed". The "Push again" button label is final.
- Same mock, state `push-again-confirm`, part `dialog`: title "Push slow-tests again?", the two sample commit lines and the overwrite warning. Sample, not final.
- Same mock, states `confirm` and `confirm-idle`, part `dialog`: the dialog title, lines and warning. Sample, not final.

### Run log and notifications

- The server writes eight new run-log events with the existing epic-level event writer, like `dirty-trunk-landed`. Ticket events name the ticket in the Ticket field.
  - `rebase-started`: the Person confirmed and the epic is paused.
  - `rebase-step`: one per finished step (agents stopped, feature branch rebased, each ticket branch rebased). The Reason names the step and the ticket.
  - `rebase-conflict`: the conflict agent took over a branch. A second line is written when it ends, with the outcome.
  - `rebase-ticket-old-base`: a ticket stays on the old base.
  - `rebase-finished`: the pause ended and the epic runs again.
  - `rebase-failed`: every branch was restored. The Reason holds the failing step and the conflicting files. A restart that sets `rebase_state: failed` writes it too.
  - `rebase-push-refused`: the rebase succeeded but the force-push was refused (or skipped because the remote branch holds commits gx does not have). It is written after `rebase-finished`, and again when "Push again" is refused. The Reason holds the push error.
  - `rebase-abandoned`: the Person chose "Resume without rebasing".
- The existing `epic-rebase-skipped` (first-launch rebase) is unchanged. `conflict-hit` and `conflict-resolved` are not reused: they mean a merge cherry-pick conflict, and the investigation skill and the stats read them that way.
- No new failure Kind: the list of events that must carry a Kind holds only the newer failure and recovery events, and the eight new events are not added to it. `rebase-failed` and `rebase-conflict` put the failing step and conflicting files in the Reason, as `epic-rebase-skipped` does.
- Notifications: failure and a refused push only, through the existing "Epic paused" catalog row. On `rebase-failed` gx sends the epic-level pause message with the label "Rebase on main failed" and the reason. On `rebase-push-refused` it sends the same row with the label "Rebase on main: push refused" and the reason (the epic itself resumes, and the message does not call it paused). The row's hint becomes "An epic is blocked from merging, its rebase on main failed, or its push was refused". No message on start, finish, steps, the conflict agent or stragglers. No new catalog row. Chat stays at ticket granularity or coarser (ADR 0022), so the steps panel and the run log hold the detail.

## Testing Decisions

- A good test checks external behaviour: branch contents and tips, the epic's stored state, run-log events, notifications and what the web shows. It does not check internal helper calls.
- Seam 1 (main seam): a Go integration test of the rebase action through the server's action entry point, on real git repositories with the existing fake agents and fake runner. Reason: the whole behaviour (pause, stop, lock wait, order, restore, resume, restart recovery) lives in the server and is only visible through git state, the epic file, the run log and launch records. It covers stories 10 to 37, 43 to 48, 50 and the recovery after a restart (extending the existing merge recovery tests).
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
- New flow: the new "Rebase on main" flow above (menu and confirm part). Fixture scenario `rebase-on-main`, shapes `idle` (no running agent), `running` (two running tickets), `pr` (open PR), `pushed-no-pr` (branch on origin, no PR), `push-refused` (the fake remote refuses the lease), `rebasing` (a rebase held by a test hook), `failed` (a feature-branch conflict the fake conflict agent cannot fix, so the rebase ends as `failed`), `merge-type` (a running merge-type ticket with uncommitted edits), `ci-fix` (a running ci-fix agent), `merging` (epic merging into trunk), `stacked` (base epic unmerged), `no-branch` (feature branch missing).
- Check, per shape: `idle`, `running` and `pr` show the menu item, enabled. `merging` shows it greyed with the merge reason ("Epic is merging into main", sample text). `stacked` shows it greyed with the base-epic reason ("This epic is based on epic A. Merge A first", sample text). `no-branch` does not show it. The confirm lists tickets, names the running ones, shows the force-push warning when `origin/<epic>` exists (shape `pr`, and a shape `pushed-no-pr` with the branch on origin and no PR) and not otherwise, and says no agents are running in `idle`. Mock states: `menu`, `menu-greyed`, `confirm`, `confirm-idle`.

Pause and stop (stories 10 to 15, 44 to 46)
- Flow-catalog flows: the new "Rebase on main" flow.
- CLI and server checks: after confirm, `gx tickets show <project>:<epic>` shows `rebase_state: rebasing` and a `rebase_reason`; `gx server epics` shows the epic Paused with reason "Rebasing on main"; `gx agents list` shows no agent for the epic's tickets (exit 0, none listed); no ticket of the epic starts while the field is set, by any start path (a claim, the relaunch of a dead holder or hung pane, the start-up `ReclaimRuns`, the resume after an answered question, a ci-fix run from the PR flow), and the stopped tickets are open (released) with no claim; the epic page has no Resume button. The epic list, the PR overlay, the try-again path and the epic merge (the four overlay files in "Pause model") each still show the rebase pause with its reason.
- Story 44: while `rebase_state` is `rebasing`, a second "Rebase on main" request is refused with a reason and changes nothing (no second marker, no second `rebase-started`). While it is `failed`, the menu does not offer the action and a direct request is refused the same way. "Try again" is the only way back. Shape: `rebasing` (a rebase held by a test hook) and `failed`.
- Story 13: shape `merge-type` (a running merge-type ticket in the feature worktree with uncommitted edits) and shape `ci-fix` (a running ci-fix agent started by the PR flow). Both agents are stopped. Each leaves a work-in-progress commit with the `Ralph-Loop-Wip` trailer on the feature branch before the feature branch is rebased, and the feature worktree is clean while the rebase runs. The commit is made only after gx holds `land.lock` and no cherry-pick is in progress (with a hook that holds a cherry-pick open, the feature worktree is not committed until it ends). It is undone in the feature worktree right after the feature rebase, before any ticket branch is rebased: no ticket branch contains a `Ralph-Loop-Wip` commit, the changed-file list uses the tips without it, and both agents' edits are uncommitted again (also when both shapes run together). After the rebase the merge-type agent resumes its old session. The ci-fix agent starts again cold from the PR flow after the pause ends, and not before, with the note that uncommitted edits are its own.
- Race at confirm: with a test hook that starts an epic merge between the click and the check, the action fails cleanly, `rebase_state` is cleared, and no agent was stopped.
- New scenario: `rebase-on-main` with a held merge (a test hook that holds `land.lock`) shows the "Waiting for a ticket merge to finish" line, and the merge agent is never stopped. With the hook holding past the 70 minute cap (a test clock) the rebase ends as `failed` with the reason "Timed out waiting for a ticket merge". A `land.lock` with a dead owner is cleared at once and the rebase goes on.

Rebase of the branches (stories 16 to 25, 31, 43)
- Flow-catalog flows: the new "Rebase on main" flow.
- CLI and server checks: after the rebase, `git -C <feature worktree> merge-base --is-ancestor <trunk tip> <feature>` exits 0, and each running or paused ticket branch has the new feature tip as an ancestor. A finished ticket branch is unchanged. A ticket cut from another ticket's branch sits on that branch's new tip. A dependent stacked epic's branch is unchanged. A conflicting ticket branch that the conflict agent cannot fix ends at its old tip, the epic runs, and the epic page names the ticket as on the old base until it finishes. A paused ticket with unsaved edits is rebased too: its edits ride in a work-in-progress commit and come back after the undo.
- Story 21, success case: in shape `conflict-ticket-fixed`, the fake conflict agent fixes the ticket-branch conflict, the ticket branch ends on the new feature tip with the fixed content, the ticket is not named as on the old base, and the run log holds `rebase-conflict` twice (start and outcome "fixed").
- Story 24, second half: after a ticket was left on the old base, run "Rebase on main" again (trunk moved or the conflict is gone). The ticket's branch is rebased, the old-base note disappears from the epic page and the ticket row, and no `rebase-ticket-old-base` is written in the second run. The note also disappears when the ticket finishes.
- New scenarios: `rebase-on-main` shapes `conflict-feature` (conflict the fake conflict agent fixes), `conflict-ticket` (conflict it cannot fix), `conflict-ticket-fixed` (a ticket-branch conflict the fake conflict agent fixes), `leaf-chain` (a ticket cut from another ticket's branch), `finished-base` (a running ticket on a finished base), `old-base-then-fixed` (a ticket on the old base, then a second rebase that works).

Resume and agents (stories 11, 12, 26 to 30, 32, 50)
- Flow-catalog flows: the new "Rebase on main" flow.
- CLI and server checks: after the pause ends, each stopped agent restarts with its recorded session id (the launch record says "resumed"); with no saved id or a failing resume, the launch record says "cold-start". On a resumed ticket the worktree shows the work-in-progress edits as staged changes and the branch has no work-in-progress commit. A ticket stopped with no uncommitted edits has an empty work-in-progress commit, and after the resume its last real commit is still there (the undo removed only the trailer commit). A tip without the `Ralph-Loop-Wip` trailer is left alone by the undo. On a fresh (cold-started) launch the undo runs too: no `Ralph-Loop-Wip` commit is left, and a cold-started ticket that was stopped with no edits merges cleanly through `git cherry-pick base..branch`, with no conflict agent started. The first input to a resumed agent holds the rebase notice, the output of `git diff --name-only <old feature tip> <new feature tip>` as the list of changed files, the re-read instruction and the `git add -A` commit instruction; a fresh agent's launch note holds the same. A paused ticket that resumes later (for example after an answered question) gets the rebase note in its first input, and the note is deleted after that launch. A question answered during the pause is not lost: the ticket stays paused with its answer, and resumes through the answered-question path when `rebase_state` clears (shape `answered-during-pause`). The same checks hold after "Try again" and "Resume without rebasing" (the old tips still carry the work-in-progress commit). With an open PR, the fake `gh`/git remote log shows one push of `<epic>` with `--force-with-lease=<epic>:<tip>`, where `<tip>` is the live remote tip stored in the marker; in shape `pushed-no-pr` it shows the same push. In shape `push-refused` (the fake remote refuses the lease) the epic still resumes, the run log holds `rebase-finished` and then `rebase-push-refused`, one "Epic paused" notification is sent (its text does not say the epic is paused), `rebase_push` is `refused`, and the panel's last step says "Not pushed: someone pushed to the branch".
- Story 32, lease checks: in shape `fetch-moved-ref` a `git fetch origin` moves the local `origin/<epic>` ref to a commit someone else pushed after the live read; the push still carries the stored tip, is refused and overwrites nothing. In shape `remote-branch-deleted` the local `origin/<epic>` exists but the remote branch does not: no push happens, no warning is shown in the confirm, and no `rebase-push-refused` is written. In shape `remote-ahead` (the remote holds commits the feature branch does not have, before the rebase starts) gx skips the push and writes `rebase-push-refused`.
- Story 50: from shape `push-refused`, "Push again" opens a confirm that lists the remote commits not on the local branch. After the confirm, one push with a lease on the live tip is logged, `rebase_push` is gone, a `rebase-step` event with the Reason "pushed again" is written and the last step reads "Pushed". Mock states: `b-page-push-refused` (button), `push-again-confirm` (the confirm) and `b-page-pushed`. A second refusal leaves `rebase_push: refused` and writes `rebase-push-refused` again. While `rebase_push` is `pending` or `refused`, the PR flow makes no push of `<epic>` (the fake remote log shows none).
- New scenarios: `rebase-on-main` shapes `running`, `pr`, `pushed-no-pr`, `push-refused`, `fetch-moved-ref`, `remote-branch-deleted`, `remote-ahead` and `answered-during-pause`, and a fake agent that records its session id and its first prompt.

Failure and exits (stories 33 to 36, 48)
- Story 36: after "Resume without rebasing" in shape `failed`, the panel stays as "Last rebase on main" with the step "Not rebased: the epic kept the old code", `rebase_state` is gone, and the epic runs on the old code.
- Flow-catalog flows: the new "Rebase on main" flow (second pass).
- CLI and server checks: on a feature-branch conflict the conflict agent cannot fix, every branch tip equals its pre-rebase tip, `gx tickets show` shows `rebase_state: failed`, `gx server epics` shows Paused with "Rebase on main failed", and the run log holds `rebase-failed` with the failing step and files. One "Epic paused" notification is sent. "Try again" runs the rebase again. "Resume without rebasing" clears `rebase_state`, writes `rebase-abandoned`, and the agents resume.
- Mock states: `b-page-failed`, `b-card-failed`, `b-page-resumed`.

Restart (story 37)
- Flow-catalog flows: none; the restart recovery is covered by a Go integration test, and the flow `restart-run` shows the restart helpers.
- CLI and server checks: kill the server, or stop it gracefully, during a rebase (fake step that holds; a graceful stop has no special wait), start it again, and `gx tickets show` shows `rebase_state: failed`, branch tips equal the marker's old tips, no `rebase-merge` directory is left in the named worktrees, and the run log holds `rebase-failed`.

Status and panel (stories 38 to 42)
- Flow-catalog flows: the new "Rebase on main" flow (status and panel steps).
- CLI and server checks: `gx server epics` shows the status "Rebasing on main" while it runs and no status of that kind after.
- New scenarios: `rebase-on-main` shapes `running` (status "Rebasing on main · step 3 of 4" and panel, page and card), `conflict-feature` (step 2 of 4 with the conflict agent sub-line), `failed` (failed panel, status "Rebase on main failed", both buttons, page and card), `conflict-ticket` (finished panel with "Last rebase on main" and a ticket "running · old base"), and `push-refused` (last step "Not pushed: someone pushed to the branch" and the "Push again" button, page only), and `pushed` is not a shape: `b-page-pushed` is the same fixture after "Push again" succeeds.
- Mock states: `b-page-rebasing`, `b-page-conflict`, `b-page-failed`, `b-page-old-base`, `b-card-rebasing`, `b-card-failed`, `b-page-resumed`, `b-page-push-refused`, `push-again-confirm`, `b-page-pushed`.

State, events and notifications (stories 45 to 49)
- Flow-catalog flows: none beyond the new flow.
- CLI and server checks: `gx tickets show` of the epic shows `rebase_state` only while a rebase runs or has failed; the run log of one full run holds `rebase-started`, `rebase-step` (one per step), `rebase-conflict` (when a conflict agent ran), `rebase-ticket-old-base` (when a ticket stayed), then `rebase-finished`, then `rebase-push-refused` (when the push was refused); no `rebase-*` notification besides the failure one and the refused-push one. The glossary Paused entry and ADR 0042 hold the amendments above, and the notification catalog row "Epic paused" has the widened hint. `rebase_state`, `rebase_reason` and `rebase_push` are in `EpicServerStamped`, and the migration step exists and treats an absent field as no rebase (an old epic file loads with no rebase).

**Mock states**
- `$(gx tickets root)/rebase-mid-implement/mocks/14-mock-push-again-v2.html`, `menu`, 1000 px, scenario `rebase-on-main`, parts: menu, rebase-item. Shape `running`.
- `$(gx tickets root)/rebase-mid-implement/mocks/14-mock-push-again-v2.html`, `menu-greyed`, 1000 px, scenario `rebase-on-main`, parts: menu, rebase-item. Shape `merging`.
- `$(gx tickets root)/rebase-mid-implement/mocks/14-mock-push-again-v2.html`, `confirm`, 1000 px, scenario `rebase-on-main`, parts: dialog. Shape `running`.
- `$(gx tickets root)/rebase-mid-implement/mocks/14-mock-push-again-v2.html`, `confirm-idle`, 1000 px, scenario `rebase-on-main`, parts: dialog. Shape `idle`.
- `$(gx tickets root)/rebase-mid-implement/mocks/14-mock-push-again-v2.html`, `b-page-rebasing`, 1000 px, scenario `rebase-on-main`, parts: status, actions, panel. Shape `running`.
- `$(gx tickets root)/rebase-mid-implement/mocks/14-mock-push-again-v2.html`, `b-page-conflict`, 1000 px, scenario `rebase-on-main`, parts: status, actions, panel. Shape `conflict-feature`.
- `$(gx tickets root)/rebase-mid-implement/mocks/14-mock-push-again-v2.html`, `b-page-failed`, 1000 px, scenario `rebase-on-main`, parts: status, actions, panel. Shape `failed`.
- `$(gx tickets root)/rebase-mid-implement/mocks/14-mock-push-again-v2.html`, `b-page-old-base`, 1000 px, scenario `rebase-on-main`, parts: status, actions, panel. Shape `conflict-ticket`.
- `$(gx tickets root)/rebase-mid-implement/mocks/14-mock-push-again-v2.html`, `b-card-rebasing`, 1000 px, scenario `rebase-on-main`, parts: card. Shape `running`.
- `$(gx tickets root)/rebase-mid-implement/mocks/14-mock-push-again-v2.html`, `b-card-failed`, 1000 px, scenario `rebase-on-main`, parts: card. Shape `failed`.
- `$(gx tickets root)/rebase-mid-implement/mocks/14-mock-push-again-v2.html`, `b-page-resumed`, 1000 px, scenario `rebase-on-main`, parts: status, actions, panel. Shape `failed` after "Resume without rebasing".
- `$(gx tickets root)/rebase-mid-implement/mocks/14-mock-push-again-v2.html`, `b-page-push-refused`, 1000 px, scenario `rebase-on-main`, parts: status, actions, panel. Shape `push-refused`. The panel holds the "Push again" button after the last step.
- `$(gx tickets root)/rebase-mid-implement/mocks/14-mock-push-again-v2.html`, `push-again-confirm`, 1000 px, scenario `rebase-on-main`, parts: dialog. Shape `push-refused`.
- `$(gx tickets root)/rebase-mid-implement/mocks/14-mock-push-again-v2.html`, `b-page-pushed`, 1000 px, scenario `rebase-on-main`, parts: status, actions, panel. Shape `push-refused` after "Push again".

The shape `failed` is defined in "Eligibility and confirm".

The shapes above name the case each state shows. The stored mock was saved from screen epics named `slow-tests` (one per project, `menu-greyed` from the `merging` epic), written on the prototype branch: see `better-mocks2-old-mocks.md`.

The fixture scenario `rebase-on-main` and its shapes do not exist yet. They are new scenarios to write.

## Slices

For reading only. gx's `slices:` list is the source.

- `rebase-mid-implement-impl-1`: Rebase on main in the server. Stories 10 to 33, 37, 44 to 49. The server rebases a running epic, with pause, restore, resume, push and events, checked through requests and tests.
- `rebase-mid-implement-impl-2`: Rebase on main in the web. Stories 1 to 9, 34 to 36, 38 to 43, 50. Needs `rebase-mid-implement-impl-1`. The menu action, confirm, status line, steps panel and buttons.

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
- Ticket 11 probed a resumed agent continuing mid-turn after its branch was rebased under it (research branch `research/rebase-mid-implement-resume-mid-turn`, file `docs/research/rebase-mid-implement-11-resume-mid-turn.md`). Resume works: the session id and context were kept in every run (Claude control, two variants, Codex), and the agent never redid or reverted work. But the agent does not reliably notice a moved base: in one variant it finished with a stale file value. So the resume prompt carries the changed-file list and the re-read instruction, and the commit step uses `git add -A` (`reset --soft` and `--mixed` behaved the same for the agent). Caveats: one sample per variant, the `haiku` model, a tiny task, non-interactive mode only, and whether Claude Code restores its read-state on resume was not checked. Codex headless resume (`codex exec resume <id>`) has no `-C`, so its working directory must be the worktree. The cold-start fallback stays for a resume that fails.
- The first-launch rebase of the feature branch onto its base (with `epic-rebase-skipped` on conflict) is unchanged.
