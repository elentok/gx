# Small tasks

## Problem Statement

For a mid-size or large change the Person runs a Design and then an implementation epic. For a small
change that is too much. Today the Person has to do the steps by hand: ask questions, make a worktree,
start a subagent, run the checks, merge or open a PR, and remove the worktree and branch. There is no
standard way to do this from one chat. A running chat cannot move to a worktree, gx has no verb that
makes a worktree from the CLI, no gx verb opens a PR for a branch that is not an epic, and removing a
merged chat worktree does not check for a live chat.

## Solution

A **Small task** (see the glossary) is run by one manual skill, `gx-small-task`, typed in any chat:
`/gx-small-task <idea>` (`$gx-small-task <idea>` in Codex). The Agent grills the Person briefly, writes
a short plan only for a multi-step task, builds in subagents in a task worktree, runs the project's
checks, then merges to trunk or opens a PR (following the project's Delivery setting), and removes the
worktree and branch after a merge.

Four small pieces of product code support the skill: a new `gx worktrees add` command that makes a
worktree, a new `gx agents link-worktree` command that writes a general chat-to-worktree link (shown
in the chat's Worktree diff and in the session list), the chat draft start marking its chat as made in
a new worktree, and a live-chat check on removing a merged worktree. Version 1 adds no task record, task page, PR poll, task menu or
web entry.

## User Stories

1. As a Person, I want to type `/gx-small-task <idea>` in any web chat, so that I start the small-task flow without a Design.
2. As a Person using Codex, I want to type `$gx-small-task <idea>`, so that the same flow runs in a Codex chat.
3. As a Person, I want the skill to run only when I type it, so that the model never starts a small task by itself.
4. As a Person, I want the skill to use my chat's own worktree when gx started my plain chat in a new worktree (from the chat draft's "+ Create worktree" or `gx agents create --worktree`) and that worktree is clean and has no commit ahead of trunk, and to clear my chat's earlier link when it has one, so that I do not get a second worktree for the same work and the Worktree diff shows the folder the task builds in.
5. As a Person, I want the skill to make a new task worktree and link my chat to it when my chat is in trunk, a Design worktree, a Queue agent's folder or another chat's worktree, or when my chat's own worktree is dirty or has commits ahead of trunk, so that the task never edits a folder that belongs to something else and never mixes in earlier work.
6. As a Person, I want the skill to make that worktree without asking me, after the grilling and before the plan, so that the flow stays short and a stop after the grilling makes nothing.
7. As a Person, I want a new `gx worktrees add <name> --project <p>` command that only makes the worktree and a branch with the same name from trunk and prints the path as JSON, so that the skill (and I) can make a worktree from the CLI.
8. As a Person, I want the worktree and branch named by a short kebab-case slug of the task, with `-2`, then `-3` and so on added on a clash (the skill retries only when the refusal reason is `worktree-exists`, and stops and reports on any other refusal), so that names are readable and never collide.
9. As a Person, I want `gx worktrees add` and the chat draft start to refuse with the public reason `worktree-exists` when the folder or the local branch already exists, so that it never overwrites existing work and callers can tell a clash from another failure.
10. As a Person, I want the chat draft's "+ Create worktree" and `gx worktrees add` to share one code path and the same folder rule, so that the rule lives only in gx.
11. As an Agent, I want a new `gx agents link-worktree <path>` command that records the task worktree on my chat as a general chat-to-worktree link, so that the chat's Worktree diff shows the task's changes.
12. As a Person, I want the Worktree diff of a linked chat to show the linked worktree and keep the diff target `chat:<id>`, so that the Comments I saved per target keep working.
13. As a Person, I want a chat with no link to show its start folder in the Worktree diff as before, so that nothing changes for other chats.
14. As an Agent, I want `gx agents list --json` to give each chat row an optional `own_worktree` field, set only for a plain chat that gx started in a new worktree (a chat started from a draft with "+ Create worktree" included), so that I can tell whether to reuse it.
15. As an Agent, I want `own_worktree` to be set only for a chat gx marked as made in a new worktree that is also a plain chat (no Design, Triage, Fix agent or Queue agent), so that I never reuse a folder that belongs to another kind of session, even though gx marks a Design run's folder too.
16. As an Agent, I want each chat row to give an optional `linked_worktree` field, set after the skill links the chat, so that I and the web client can read the link.
17. As an Agent, I want to find my own row through the `GX_AGENT_SESSION` variable, never by guessing from a branch name, so that I read the right chat. Before the first grilling card I read that row; with no row (the variable unset, or an id the server does not list) or a row that is not a plain chat (a Design, Triage or Fix session), I stop with one line ("run it in a plain gx chat") and make nothing.
18. As a developer, I want the server wire type and the generated web client types to carry both fields, so that the web UI and the CLI read the same shape.
19. As a Person, I want one round of at most 3 grilling cards, each with a recommended answer, so that the task is clear without a long interview.
20. As a Person, I want low-risk questions listed under "Decided unless you object", so that I only answer what matters.
21. As a Person, I want a second grilling round only when an answer raises a new question, so that the grilling stays short.
22. As a Person, I want a 3-line summary of what will be built when nothing is open, so that I see the scope before the build starts.
23. As a Person, I want a plan only when the task has more than one step, so that a one-step task has no plan and no approval card.
24. As a Person, I want the plan written to `docs/plans/<task-slug>.md` in the task worktree as one-line steps with checkboxes, so that it follows the repo's plan convention.
25. As a Person, I want a "Start the build with this plan?" yes/no card and no subagent before I answer, so that I approve the plan first.
26. As a Person, I want the Agent to stop after grilling or planning and offer a Design with the same idea when the work is too big for one reviewable PR, so that big work gets a Design. A stop after the grilling makes no worktree, branch or link. A stop after the plan deletes the uncommitted plan file and removes the worktree, branch and link the Agent made in this run, and removes nothing of a reused own worktree.
27. As a Person, I want the Agent never to stop for size once the build has started, so that a started build is not abandoned half way.
28. As a Person, I want the build to reuse the `gx-implement-subagent` steps (shared in `gx-subagent-build.md`), one subagent for a one-step task and one per plan step in order for a plan, so that the Person can still run that skill alone.
29. As a Person, I want each subagent to start only after the Agent reviewed and committed the previous step, so that a later step sees the real code of earlier steps.
30. As a Person, I want subagents never to commit and the Agent to review the diff and commit once per step (a review fix goes into the same commit, and the plan checkbox is ticked in that commit), so that history has one commit per step.
31. As a Person, I want each subagent to run only the smallest checks for its step, so that the build stays fast.
32. As a Person, I want the Agent to run `gx check --since <trunk>` in the task worktree after the last step, never `--full`, so that only the task's files are checked.
33. As a Person, I want exit code 3 (no applicable checks) reported to me with the run going on, and exit code 2 (gx could not run) to stop the run with a report with nothing merged or pushed, so that I know when nothing was checked.
34. As a Person, I want a failed check sent to a build subagent through `gx-subagent-build.md` step 3 for at most 2 fix rounds, then the Agent asks me, so that fixes do not loop.
35. As a Person, I want a failing test sorted with the failing-tests guide first, so that a flaky test is not treated as a branch fault.
36. As a Person, I want the Agent never to weaken, skip or delete an assertion to get green, and to ask me when a fix needs a design choice, a raised limit or a guard exemption, so that checks stay honest.
37. As a Person, I want the plan file deleted in a last commit before the merge or PR, so that trunk gets no plan file.
38. As a Person, I want the skill to read the project's Delivery setting through the project settings command, with the project taken from its own session-list row (an unset value means merge), so that it follows the project's rule.
39. As a Person, I want `--pr` or `--merge` on the call to override Delivery for one task, so that I can choose per task, and I want the skill never to ask which one.
40. As a Person, I want the merge path to follow the `gx-merge` skill in manual mode on the task branch (rebase, `gx check --since <trunk>` and a second merge when needed), so that no new merge code exists.
41. As a Person, I want a stop in `gx-merge` (a conflict it cannot resolve, a design choice) reported to me with the branch untouched, so that nothing is merged by guess.
42. As a Person, I want the PR path to push the branch, run `gh pr create` with a title and body the Agent writes from the task summary and the diff, report the PR link and end the run, so that I get a PR without waiting for CI.
43. As a Person, I want to start review and CI fixes for a task PR by hand in a normal chat, so that version 1 needs no PR watcher.
44. As a Person, I want the Agent to remove the task worktree and branch right after a successful merge, using the project from its own session-list row, so that no merged worktree is left behind.
45. As a Person, I want that removal to refuse a dirty worktree with no force and the Agent to report why and leave it, so that no work is lost.
46. As a Person, I want the Agent never to remove a worktree that is its own chat's worktree, and to tell me to remove it from the Cleanup page after the chat ends, so that a live chat never loses its folder.
47. As a Person, I want removal of a task worktree the skill made to be allowed while the chat runs in its start folder, with the chat's Worktree diff then showing "No worktree", so that the link does not block cleanup.
48. As a Person, I want the last message of a PR run to say that the Cleanup page removes the worktree and branch after the merge (once local trunk contains the merge), so that I know the next step without a command.
49. As a Person, I want a task that was built but not merged (a PR run, a stopped merge) to be left alone by the skill, so that unmerged work is never removed by guess.
50. As a Person, I want gx never to delete a remote branch, so that the remote stays under my control.
51. As a Person, I want a merged worktree row on the Cleanup page with a chat running in that folder to have no Remove button, as an unmerged row has today, so that I cannot remove a live chat's folder.
52. As a Person, I want the server to refuse the merged remove request with the existing `cleanup-live-session` reason when a chat runs in that folder, so that scripts and the CLI are protected too.
53. As a Person, I want a chat that is only linked to the worktree (not running in it) not to block removal, so that a task chat in its start folder does not block cleanup.
54. As a Person, I want no web "New small task" entry, task page, task menu or PR poll in version 1, so that version 1 stays the skill plus the chat-to-worktree link.
55. As a Person using Codex, I want the existing hint "Codex skills start with $" to show for a draft that starts with `/gx-`, so that I find the Codex form.
56. As a Person, I want the glossary to define **Small task**, so that the docs use one word.
57. As a Person, I want the skill to ship to both Claude and Codex with the bundle and its tests listing it, so that both harnesses find it.
58. As a developer, I want the skill text to use neutral tool phrases and pass the bundle's text tests, so that it works on both harnesses.
59. As a developer, I want the chat draft start to mark its chat as made in a new worktree, as `gx agents create --worktree` does, so that `own_worktree` is set for a chat started from a draft with "+ Create worktree". The mark also makes the chat start with the folder trusted, so a chat started from a draft in a new worktree does not show the harness's folder-trust dialog, as a `gx agents create --worktree` chat does not.
60. As an Agent, I want `gx agents link-worktree <path>` to find my chat from `GX_AGENT_SESSION` and refuse with a named reason when no chat is found, so that a command run outside a gx chat links nothing.
61. As an Agent, I want a chat to have one link and a new link to replace the old one, so that a second small task in the same chat shows the new worktree in the Worktree diff.
62. As an Agent, I want `gx agents link-worktree --clear` to remove my chat's link, so that I can undo the link I made when a task stops after the plan.
63. As an Agent, I want the link command to refuse a path that is not a worktree of the chat's project, so that the Worktree diff never points at a folder of another repo.
64. As a Person, I want `gx worktrees add` to go through the server and take `--project <p>`, so that it uses the same project registry, folder rule and refusal results as the chat draft start, and never guesses the project from the folder it runs in.

## Implementation Decisions

### Skill

A new manual-only skill `gx-small-task`. It links to `gx-subagent-build.md` (the steps it shares with
the manual-only `gx-implement-subagent`), `gx-merge`, `gx-grilling` and the failing-tests guide, and never calls the Skill tool. It
holds no copy of those skills' steps. It uses neutral tool phrases, and does not copy the bundle's one
allowed subagent-wait sentence.

### Flow order

Start (the skill reads its own session row; with no row or a row that is not a plain chat it stops
with one line and makes nothing), then grilling, then choose or make the worktree, then plan (multi-step only), then the build
(one subagent per step, in order), then one `gx check --since <trunk>` run with at most 2 fix rounds,
then delete the plan file in a last commit, then merge or PR, then removal (merge path only). The "too
big" stop is allowed only after grilling or planning and offers a Design; once the build starts the
Agent never stops for size. A stop after the grilling makes no worktree, branch or link. A stop after
the plan deletes the uncommitted plan file and removes the worktree and branch the Agent made in this
run (a branch with no commit is proven merged, so the merged-remove command takes it) and clears the
link it wrote with `gx agents link-worktree --clear`. A worktree the Agent reused (`own_worktree`) is
never removed.

### Worktree choice

At Start, before the first grilling card, the skill reads its own row in the session list (`gx agents
list --json`) through `GX_AGENT_SESSION`. With no row, or a row that is not a plain chat, it stops
with one line ("run it in a plain gx chat") and makes nothing. The skill takes the `project` it passes
to `gx worktrees add`, `gx server settings` and `gx server cleanup-remove` from that row. When the row
has `own_worktree`, and that folder is clean and has no commit ahead of trunk, the skill uses it as the
task worktree; when the row also has `linked_worktree`, it runs `gx agents link-worktree --clear`, so
the Worktree diff shows the own folder. Otherwise (no `own_worktree`, or a dirty folder, or commits
ahead of trunk) it makes a new worktree with `gx worktrees add <name> --project <p> --json` and links
its own chat to it with `gx agents link-worktree <path>`. On a refusal with the reason
`worktree-exists` it retries with `-2`, then `-3` and so on; on any other refusal it stops and reports. This happens after the grilling and
before the plan, so the plan file is written inside the task worktree. The chat stays in its start
folder, because gx cannot move a running chat.

### Session list fields

`own_worktree` and `linked_worktree` are optional fields on each chat row of the session list output.
`own_worktree` is the chat's own worktree folder, set only for a plain chat gx started in a new
worktree (the chat draft's "+ Create worktree" or `gx agents create --worktree`; the draft start marks
its chat as made in a new worktree, like the CLI create does). `own_worktree` is set when the chat is
marked as made in a new worktree and is a plain chat (no flow, ticket or fix-of); a Design run's folder
is marked too, but a Design run is not a plain chat, and a Queue agent is never marked. `linked_worktree` is the worktree the chat was linked to after it started. The
server wire type grows both fields, and the generated web client types follow. gx sets
`GX_AGENT_SESSION` for chat and Design sessions, not for Queue agents. A plain chat always has the
variable.

### gx worktrees add

A new subcommand of `gx worktrees`. It only makes the worktree: the folder (next to `.bare` in a bare
repo, `.worktrees/` in a regular one) on a new branch of the same name from trunk, and prints the path
in JSON. It writes no link. It refuses when the folder or the local branch exists, the same checks the
chat draft runs. It runs through the server, as a thin client of a new route (ADR 0028: one route per
verb, refusals are results, the parity test lists the pair). Reason: the chat draft's code path
(project registry, folder rule, the unused-name check) lives in the server, so one code path serves
both, and a local git call would copy the folder rule into the CLI. The cost is that the command needs
a running server; every gx chat already has one. It takes `--project <p>`, like the other server
verbs; the skill passes the `project` of its own session row. A taken folder or branch is refused with
the public reason `worktree-exists`, and the chat draft start returns the same reason for a taken name.
The exact flags, the route name and the JSON fields are the implementer's choice.

### Chat-to-worktree link

A general link from a chat to a worktree, not a small-task-only field; the `human-review` Initiative's
`chat-diffs` Milestone reuses it for its worktree picker. A chat has at most one link, and a new link
replaces the old one. The link is written by a new verb, `gx agents link-worktree <path>`, the thin
client of a new session route (the verb follows the existing session verbs, such as `gx agents
rename`; ADR 0028 requires the route-and-verb pair, which the parity test checks). The verb finds the
chat through the `GX_AGENT_SESSION` variable (an explicit `--session <id>` may override it). With
neither, the verb fails before any request and writes nothing. The server refuses with these reasons,
which are public contract, following the rename verb's rules: `unknown-session` (no such chat; the
existing reason), `queue-session` (a Queue agent; the existing reason), `not-plain-session` (any other
session that is not a plain chat; the existing reason) and `not-a-worktree` (the path is not a worktree
of the chat's project; new). `gx agents link-worktree --clear` removes the link. `gx worktrees add`
writes no link. The Worktree diff of a chat shows the linked worktree when one is set, else the start folder. The diff
target stays `chat:<id>`. The Worktree picker stays in `chat-diffs`. This Design is not part of that
Initiative, so the Person may want to note on the `chat-diffs` Milestone that this link ships with
small-tasks.

### Delivery and overrides

The skill reads Delivery through the project settings command (`gx server settings --project <p>
--json`); an unset value means merge. `--pr` or `--merge` on the call overrides it for one task. The
skill never asks which one.

### Merge path

`gx-merge` manual mode on the task branch: `gx merge <branch> --json`, and on `needs_rebase` the
rebase, `gx check --since <trunk>` and a second merge. `gx merge` fast-forwards a chat branch with no
squash while the step commits carry no ticket trailer (the Agent adds none), so the step commits land on trunk as made. A stop in `gx-merge` is reported and the branch stays
untouched.

### PR path

`git push origin <branch>` and `gh pr create`. The Agent writes the title and body from the task
summary and the diff, not with the PR-text skill (which only serves epic tickets). It reports the PR
link and ends the run. Nothing watches the PR in version 1.

### Removal

After a successful merge the Agent removes the worktree and branch with the server's merged-remove
command. That command proves the merge, uses no `--force`, and picks the branch delete flag from the
merge proof. A dirty worktree is refused. The Agent skips the removal when the worktree is its chat's
own, and tells the Person to use the Cleanup page after the chat ends. After a PR, the Person removes
the worktree and branch from the Cleanup page; the page proves "merged" against the local trunk branch,
and the server updates local trunk after a merge only for epics, so local trunk must contain the merge
before the row reads "merged". The last message says this and points to the Cleanup page, not to a
command. gx never deletes a remote branch.

### Cleanup live-chat check

The merged remove route refuses with the existing `cleanup-live-session` reason when a chat runs in the
worktree, as the unmerged route does. The check looks at where the session runs, not at the link. The
Cleanup report gives a merged worktree row with a running chat no Remove action, as the unmerged row
has today. The page draws its button from the row's action, so the page code itself does not change.

### Skill shipping

`SKILL.md` with `disable-model-invocation: true`, the Codex policy file with implicit invocation off,
the embed line in the skills bundle, and the bundle test's required-files list and invocation-policy
map. Names derive from the directory, so there is no installer or manifest list. Documentation in the
skills overview is optional. Server code that launches the skill builds the call with the harness
skill-command function, because a test rejects hard-coded `/gx-` or `$gx-` strings in non-test Go code.

### Glossary

The glossary already defines **Small task** after **Chat session**. This spec adds no other term.

## Testing Decisions

A good test checks external behavior: what a command prints, what a route answers, what the session
list holds, what a page shows. It does not check how the code is built inside.

Seams:

- **Server route tests (the existing cleanup write and report tests).** They cover the live-chat
  refusal on the merged route, the missing Remove action for a merged row with a running chat, and
  that a linked-only chat does not block. Reason: the route and the report are the public contract
  (ADR 0028), and the prior art is the unmerged live-session test.
- **Server diff route test (the existing Worktree diff tests).** It covers the linked worktree, the
  start-folder fallback, the `chat:<id>` target and the "No worktree" answer after removal.
- **Session list through the CLI (the existing `gx agents list` and chat draft start tests).** They
  cover `own_worktree` for a plain chat in a new worktree (made by `gx agents create --worktree` or by
  a draft start with a worktree) and its absence for a Design run and a Queue agent, plus
  `linked_worktree` after the link write, a replacing second link, `--clear`, and the link verb's
  refusal reasons.
- **`gx worktrees add` through the CLI against a temporary repo.** It covers the path output, the
  refusals and the shared code path with the chat draft start.
- **The skills bundle tests.** They cover the shipping edits and the text rules. The skill's
  step-by-step behavior is a real agent run and gets no unit test; no phrase-pin test is added.

No new Playwright flow. The existing Worktree diff and Cleanup flows keep covering the web side.

## New e2e flows

New e2e flows: 0

No web page, button or flow is added. The Cleanup page draws its button from the server's action, which
the server tests cover, and the existing Cleanup flow (catalog 198) and Worktree diff flow keep running
unchanged. A Playwright flow adds nothing a Go server test cannot cover.

## Verification

Run on a temporary gx server. A story that needs the skill itself to run uses a real chat on a scratch
project (the skill has no fake agent).

Skill start, manual-only and shipping (stories 1 to 3, 57, 58)
- Flows: none.
- Checks: run the skills package tests (`go test ./skills/...`) and expect pass. In the bundled skill text expect `disable-model-invocation: true` in the frontmatter, and in the Codex policy file `allow_implicit_invocation: false`. `gx skills install` into a temporary home puts `gx-small-task/SKILL.md` and its policy file in both the Claude and the agents skills folders. In a real Claude chat typing `/gx-small-task` starts the flow, in a real Codex chat `$gx-small-task` does.
- New flows or scenarios: none.

Worktree choice (stories 4 to 6, 14 to 17, 59 to 61)
- Flows: none.
- Checks: against a gxfixture server in scenario `worktree-diff`, `gx agents create --project <p> --worktree task-a --json` then `gx agents list --json`: the new chat's row has `own_worktree` set to the new folder. A chat started from a chat draft with the "+ Create worktree" option (started from the web chat draft page, since no CLI verb starts a draft) also has `own_worktree` set to the folder the start made. A plain chat started in the project folder has no `own_worktree`. A Design run session row and a Triage or Fix session row have no `own_worktree` although gx marks a Design run's folder, and a Queue agent row has none. A chat started from a draft with "+ Create worktree" starts with the folder trusted: `gx agents screen <id>` shows no folder-trust dialog, as for a chat made with `gx agents create --worktree`; a chat started from a draft in the project folder still shows the dialog (when the harness shows it for that folder). A real chat in the trunk folder that runs the skill makes a new worktree after the grilling and before the plan; a real chat created with `--worktree`, with a clean folder and no commit ahead of trunk, reuses its own and makes no new worktree. The same chat with an uncommitted file or a commit ahead of trunk makes a new worktree and links it, and a second small task in the same chat replaces the first link: `gx agents list --json` shows only the newest `linked_worktree`. A chat that has an earlier `linked_worktree` and reuses its clean own worktree has the skill run `gx agents link-worktree --clear`: `gx agents list --json` then shows no `linked_worktree` and `gx server diff-worktree chat:<id> --project <p> --json` lists the own folder's files. With `GX_AGENT_SESSION` unset in the shell, or set in a Design session, `/gx-small-task` stops before the first grilling card with one line ("run it in a plain gx chat") and `git worktree list`, `git branch --list` and `gx agents list --json` show nothing new. The skill passes the row's `project` to `gx worktrees add --project <p>`; with a worktree name already taken it retries `-2`, then `-3`, and with any other refusal it stops and reports.
- New flows or scenarios to write: a gxfixture Go test in the web flows package (scenario `worktree-diff`) that asserts the rows above, including the chat draft start with a worktree and a second link replacing the first.

Making the worktree (stories 7 to 10, 64)
- Flows: none.
- Checks: with a gx server running for a temporary repo (the command goes through the server), `gx worktrees add fix-sidebar-badge --project <p> --json` exits 0 and prints the path; the folder exists and `git branch --list fix-sidebar-badge` shows the branch from trunk. The same call again exits non-zero with the reason `worktree-exists` and changes nothing; a taken branch with no folder, and a taken folder with no branch, give the same reason. Without `--project` the command fails and makes nothing. In a bare repo the folder is next to `.bare`, in a regular repo it is under `.worktrees/`. A chat draft started with the "+ Create worktree" option on a name that exists is refused with the same reason `worktree-exists` (not `bad-request`). The command writes no link: `gx agents list --json` shows no `linked_worktree` after it. With the server stopped, `gx worktrees add` fails with the server-not-running refusal and makes no folder.
- New flows or scenarios to write: none.

Chat-to-worktree link and Worktree diff (stories 11 to 13, 16, 18, 60 to 63)
- Flows: catalog flow "Worktree diff targets" (scenario `worktree-diff`) still passes.
- Checks: on a gxfixture server in scenario `worktree-diff`, `gx agents link-worktree <second worktree path>` run with `GX_AGENT_SESSION` set to a chat's id links that chat; `gx agents list --json` shows `linked_worktree` on that row; with the variable unset and no `--session` the verb fails before any request and nothing changes; with an unknown session id it is refused with reason `unknown-session`; for a Queue agent id it is refused with `queue-session`, and for a Design run, Triage or Fix session with `not-plain-session`; for a path that is not a worktree of the project it is refused with `not-a-worktree`; a second link replaces the first; `gx agents link-worktree --clear` removes the link and the row has no `linked_worktree`; `gx server diff-worktree chat:<id> --project <p> --json` lists the linked worktree's files; a chat with no link lists its start folder's files; the target key printed by `gx server diff-comments --json` for a Comment saved before and after the link is `chat:<id>`. After `git worktree remove` of the linked folder the same diff call answers with reason `no_worktree`. After the repo's web types generation step the generated session type holds `own_worktree` and `linked_worktree`, and the web types diff check passes.
- New flows or scenarios to write: a gxfixture Go test (scenario `worktree-diff`) for the link write and read.

Grilling and plan (stories 19 to 27)
- Flows: none.
- Checks: in a real chat run `/gx-small-task <one-step idea>`: expect at most 3 grilling cards, a 3-line summary, no plan file and no approval card. Run it with a multi-step idea: expect a plan file under the task worktree's `docs/plans/`, a "Start the build with this plan?" card, and no subagent before the answer. Run it with a Design-sized idea: expect a stop after grilling that offers a Design, and `git worktree list`, `git branch --list` and `gx agents list --json` (no `linked_worktree`) show nothing new. Run it with an idea that is Design-sized only once planned: expect a stop after the plan that offers a Design, with the plan file gone, and the worktree, branch and link the run made gone too (`git worktree list`, `git branch --list`, `gx agents list --json`). Run it in a chat that reused its own worktree with an idea that is Design-sized only once planned: expect the plan file gone, and the own worktree, its branch and the chat's folder still there. Read the bundled skill text and expect it to state each of these rules.
- New flows or scenarios to write: none.

Build and commits (stories 28 to 31, 37)
- Flows: none.
- Checks: after a real run with a 2-step plan, `git log` in the task worktree shows one commit per step and a last commit that deletes the plan file; no commit is authored by a subagent step before the Agent's review; the plan's checkboxes are ticked in the matching step commits. The bundled text of both `gx-small-task` and `gx-implement-subagent` links `gx-subagent-build.md`.
- New flows or scenarios to write: none.

Checks and fixes (stories 32 to 36)
- Flows: none.
- Checks: in the task worktree after the last step, the run used `gx check --since <trunk>` (exit 0 expected on a passing task) and never `--full`. In a scratch project with no checks the exit is 3 and the Agent tells the Person and goes on. When gx cannot run the check (exit 2, for example a project config that does not load) the run stops with a report, and `git log` on trunk and `git ls-remote origin <branch>` show nothing merged or pushed. With a deliberately failing check the Agent sends the output to a subagent, reruns, and after the second failed round asks the Person. Read the bundled text and expect the never-weaken rule and the ask rule.
- New flows or scenarios to write: none.

Delivery and merge path (stories 38 to 41)
- Flows: none.
- Checks: the skill takes `<p>` from the `project` field of its own `gx agents list --json` row. `gx server settings --project <p> --json` for a project with Delivery unset lists the `delivery` key with `set: false`, and a skill run merges. With Delivery `pr` the run opens a PR; `--merge` on the call forces the merge path and `--pr` forces the PR path. `gx config get delivery` is not used. For the merge path: `gx merge <branch> --json` ends with the commits on trunk as made (`git log` on trunk), and on a branch behind trunk the run rebases, runs `gx check --since <trunk>` and merges. A forced conflict stops with a report and the branch unchanged.
- New flows or scenarios to write: none.

PR path (stories 42, 43)
- Flows: none.
- Checks: on a scratch project with a GitHub remote, a `--pr` run ends with `git ls-remote origin <branch>` showing the branch, `gh pr view <branch>` showing a PR with a title and body, and the final message holding the link. After the run no gx PR poll or task record exists (`gx tickets` shows no new ticket).
- New flows or scenarios to write: none.

Removal after a merge (stories 44 to 50)
- Flows: none.
- Checks: after a merge-path run on a task worktree the skill made, `git worktree list` and `git branch --list` do not list them, and `git branch -r` is unchanged. With uncommitted changes in the worktree the removal is refused, the folder stays, and the Agent reports why. When the worktree is the chat's own the folder stays and the message points to the Cleanup page. After the removal the chat's Worktree diff (`gx server diff-worktree chat:<id> --project <p> --json`) answers `no_worktree`. After a PR run the last message names the Cleanup page and says local trunk must contain the merge; the unmerged case leaves everything in place.
- New flows or scenarios to write: none.

Cleanup live-chat check (stories 51 to 53)
- Flows: catalog 198 `cleanup.e2e.ts` Cleanup (scenario `cleanup`) still passes.
- Checks: on a gxfixture server in scenario `cleanup`, the scenario seeds the merged worktree `merged-wt`; the scenario seeds no chat; start a chat in it with `gx agents create --project <p> --dir <that folder>` (a fake harness that stays live, see below); `gx server cleanup --project <p> --json` gives that row an empty action; `gx server cleanup-remove --project <p> --branch <b> --json` is refused with reason `cleanup-live-session` and the folder stays. After `gx agents stop` ends the chat the same row gets the remove action and the command removes the worktree and branch. A chat only linked to the worktree (not running in it) does not change the action or the refusal.
- New flows or scenarios to write: a fixture change to scenario `cleanup`: a fake agent for plain chats that stays live (not exited) until it is stopped (the scenario's fake harness is set up only for the cleanup-agent one-off); the scenario seeds no chat, so the `merged-wt` row that flow 198 shows is unchanged; and server cleanup tests for the merged-with-live-chat row and refusal (prior art: the unmerged live-session test).

No web entry and glossary (stories 54 to 56)
- Flows: none.
- Checks: the sidebar "+ New" menu lists only "New design", "New chat", "New chat draft" and "New workspace…", and the command palette only "New design" and "New chat", with no small-task item. A Codex chat draft that starts with `/gx-` shows "Codex skills start with $. Type $gx-... instead." Searching the glossary for **Small task** finds the term right after **Chat session**.
- New flows or scenarios to write: none.

## Out of Scope

- A small-task record in the tracker, a task page, a PR poll that marks a task merged, task menu actions ("Fix review comments", "Fix CI", "Remove worktree and branch") and a chat overlay. They are deferred to follow-ups (ticket 08).
- A web "New small task" entry in the "+ New" menu or the command palette (ticket 09).
- The worktree picker for a chat, which stays in the `chat-diffs` Milestone.
- Moving a running chat to another folder.
- Side-by-side subagents, `gx check --full`, deleting a remote branch, and watching a PR after it opens.

## Further Notes

- Glossary terms used: Small task, Chat session, Design, Slice, Delivery, Trunk, Agent, Person.
- ADR 0028 applies to every new server route: each needs a matching CLI verb, refusals are results, and the refusal `reason` strings are public contract. The new routes are the worktree make route (verb `gx worktrees add`) and the session link route (verb `gx agents link-worktree`). `cleanup-live-session`, `unknown-session`, `queue-session` and `not-plain-session` are reused; `not-a-worktree` and `worktree-exists` are new (the draft start returns `worktree-exists` for a taken name).
- The chat draft start marks its chat as made in a new worktree, as `gx agents create --worktree` does. That mark also feeds the session's trust flag: a chat started from a draft with "+ Create worktree" starts with the folder trusted and shows no folder-trust dialog (story 59).
- What a running agent does when its folder is deleted was not tested. The design avoids it: the skill never removes its own chat's worktree, and the server refuses it.
- The Cleanup row logic and the session list type are the only product code with shared test seams; the rest is skill text.
