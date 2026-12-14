## Problem Statement

The Playwright suite has 229 flows and a full run took 16 to 19 minutes on 2026-12-13. The 2026-11-03 slim cut it from 301 flows to 111. About 90 commits then raised the flow cap by 1 to 3 each. Every author edits the cap in their own commit, so the guard never blocks anyone, and nothing caps the total run time.

Many flows do not need a real browser plus a real server. They check render logic that a vitest test covers, or a rule that lives in the server that a Go test covers, or they repeat another flow. Each flow starts its own fixture server and Chromium, so every needless flow costs minutes of every full run. Two flows (237 and 238) fail today.

## Solution

Part 1, cleanup: triage all 229 flows and act on each verdict (keep, move to vitest, move to a Go test, merge into another flow, delete as a duplicate). A flow leaves only after its replacement passes. The count is whatever the triage really reaches (the triage keeps 122 and the merges and moves bring it to about 105 to 115). No flow stays only to reach a number. A full run should then take about 10 to 11 minutes, and the flow cap drops to the exact real count.

Part 2, no regrowth: from now on a Design approves its new flows. The spec of every Design carries a `New e2e flows` section with a fixed count line. A guard test fails a branch that raises the flow cap by more than the sum of the approved counts. The skills that write specs and implement tickets explain the rule.

## User Stories

1. As a developer, I want a full Playwright run to finish in about 10 to 11 minutes, so that I get feedback on a change while I still remember it.
2. As a developer, I want checks of render logic to live in vitest tests, so that they run in milliseconds and do not need a fixture server and Chromium.
3. As a developer, I want checks of server rules to live in Go tests, so that the rule is tested where it lives.
4. As a developer, I want duplicate flows deleted, so that one fact is asserted in one place.
5. As a developer, I want flows that tell one scenario merged into one flow, so that the suite starts one server instead of several.
6. As a developer, I want flows that fail today (237 and 238) removed, so that a full run is green again.
7. As a maintainer, I want a flow to leave the suite only after its named replacement test passes, so that the cleanup loses no coverage.
8. As a maintainer, I want an agent to write a missing replacement test before it removes a flow, so that a missing test never hides a lost check.
9. As a maintainer, I want an agent to run only the touched files and the replacement tests while it cleans up, so that no ticket runs the whole suite and loads the machine.
10. As a maintainer, I want each cleanup commit to list kept, moved, merged and deleted per flow, so that a reviewer can check every verdict.
11. As a maintainer, I want flows to keep their numbers, so that the catalog, the triage notes and old logs stay readable.
12. As a maintainer, I want the agents-to-composer group cleaned up in one ticket, so that its 56 flows get one consistent review.
13. As a maintainer, I want the context-to-health, host-files-to-pause, phone-to-spend-history and spend-limit-to-workspaces groups each cleaned up in their own ticket, so that the five tickets run in parallel.
14. As a maintainer, I want flow 57 to stay (its design-stats seeds cannot be shared) and flow 260 to stay as its own flow in `stats.e2e.ts` (the merged run took 55 s against the 45 s limit), so that flow 184 is not slowed past the limit. Flow 260 already existed, so keeping it is not a new flow under story 38.
15. As a maintainer, I want the long flows 75, 158, 209, Bulk actions, 223 and Chords slimmed, so that the biggest run-time costs shrink.
16. As a maintainer, I want a step to leave a long flow only when a named vitest or Go test asserts the same thing, so that slimming loses no coverage.
17. As a maintainer, I want a slimmed flow to keep the steps that need the real server and a real browser, so that its unique value stays.
18. As a maintainer, I want each slimming ticket to list the steps it moves and the test that replaces each, so that a reviewer can check them.
19. As a maintainer, I want both flows numbered 234 left as they are, so that no slimming effort goes to a flow that takes 10 to 15 s in a full run (brief index `test_durations`, 2026-12-13). The 90 s in the triage note came from a single-flow log. Slimming 234 waits for a later Design.
20. As a maintainer, I want flows 121 and 122 merged into 119, and flow 7 into 6, so that each shared scenario starts once. Flows 260 and 57 stay (story 14).
21. As a maintainer, I want flows 249 (three flows), 239, both parts of 126 and 228 moved to vitest or Go tests when a replacement can hold their fact, so that the render and server checks sit at the right level. Flows 81/82 and 231 stay e2e (map ticket 13).
22. As a maintainer, I want a flow to stay when its replacement cannot hold the fact, so that no real coverage is lost.
23. As a maintainer, I want the replacement for flow 239 to emit a server event in vitest and see the follow-ups page refetch (there is no epic-merged event), with a Go case that closes a Waiting follow-up, so that the move keeps the live update check.
24. As a maintainer, I want the existing install-target Go tests plus one assertion on the "cannot find where make install writes" prefix for flow 228, so that this move keeps its server-side rule. Flows 81/82 stay e2e: the fake process table is already tested through the real server and the 5 s update is the browser's `POLL_MS`.
25. As a maintainer, I want the borderline keeps (214, 230, 245, 203, 213, 59, 110, 106, 206, 116, 154 and a trimmed Chords) to stay, each with a one-line comment naming the one fact it alone checks, so that nobody deletes them by mistake later.
26. As a maintainer, I want Chords trimmed to three named steps (the platform chip with a real `userAgentData`, the box position, and `Esc` on a Working chat that opens no Interrupt), under the same replacement-first rule as the other slimmed flows. The clipboard `y` step and the `/rename` step in the fake server leave only after the group one ticket names an existing test or writes one first. If it cannot, that step stays.
27. As a maintainer, I want flow 116 to stay an e2e flow with its comment, so that the verdict is settled and the count is known.
28. As a maintainer, I want the replacement tests listed by the triage (for the composer, context, judge settings, web password, sidebar and design draft cases) settled per item as "exists" or "write" before the cleanup tickets are written, so that each deleted flow has a proven twin.
29. As a Person who approves designs, I want each Design spec to list its new e2e flows in one section with a count, so that I approve the exact number.
30. As a Person who approves designs, I want each listed flow to name its scenario and why vitest or a Go test cannot cover it, so that I can judge whether it needs a browser.
31. As a Person who approves designs, I want to approve the list and the count in the spec rounds and the review round, so that I need no extra step.
32. As a maintainer, I want a guard test that fails when the flow cap rises by more than the approved sum, so that the cap cannot creep up again.
33. As a maintainer, I want the guard to count only the N that the Design approved, so that an agent cannot raise N and the cap in the same commit. "Approved" means the `New e2e flows` line in the commit that first added the owning epic's spec on the branch's history since trunk. Later edits of N count for nothing.
34. As a maintainer, I want the guard to skip when git history is missing (a shallow clone), so that it never fails for a reason unrelated to the change.
35. As an implementation agent, I want a clear rule for what to do when I need a flow that the spec did not approve, so that I stop instead of raising the cap.
36. As an implementation agent, I want to try vitest or a Go test first, so that a flow is the last choice.
37. As an implementation agent, I want to leave the cap unchanged and pause my ticket with a question that names the flow's title, scenario and reason, so that the Person can answer. No flow is added inside a running Design: a needed flow waits for the next Design, which lists it with `New e2e flows: 1` or more.
38. As a maintainer, I want a flow split only for the 45 s limit to count as a new flow, so that splitting cannot hide growth.
39. As a maintainer, I want a fix ticket with no Design to raise the cap by 0, so that fixes cannot grow the suite.
40. As a maintainer, I want the spec-writing, ticket-implementing and e2e-writing skills to explain the limit, so that agents learn it before they hit the guard.
41. As a maintainer, I want the flow catalog updated once, in the last ticket, so that parallel cleanup tickets do not collide on it.
42. As a maintainer, I want the cap lowered to the exact flow count after all cleanup tickets merge, so that no spare room invites growth.
43. As a maintainer, I want two full runs at the end, after a bounded wait for an idle machine, judged on the slower, with the machine load recorded next to each total, so that the run-time goal rests on a measurement whose load is known.
44. As a maintainer, I want every flow to pass in both final runs, so that a failing flow does not give a false time.
45. As a maintainer, I want a miss of the 11 minute goal reported with the slowest flows and a follow-up for runner tuning, so that the epic still closes and the next step is clear.

## Implementation Decisions

### Triage and verdicts

- The 229 flows were triaged in five groups by file name. Triage notes live on the research branches `research/e2e-cleanup-01` to `research/e2e-cleanup-05`, one table per group. Each verdict is a proposal that its cleanup ticket proves.
- Totals: keep 122 (35, 25, 25, 13, 24 per group), move to vitest 26, move to Go 20, merge 26, delete 35. The groups drop by 21, 17, 29, 24 and 16 flows.
- Group agents to composer (56 flows): move 97, 91, 241, 193 and 187 to vitest. Merge 154 (second) and 155 into 154 (first), 156 (second) into 156 (first), 156 (third) into 160, the design round of 189 and 194 into 93. Delete 104, 78, 149, 191, 185, 240, 118, 195, 186 and 192.
- Group context to health (42 flows): 8 to vitest, 3 to Go, 5 merged and 1 deleted, as the group triage names them.
- Group host files to pause (54 flows): 6 to vitest, 12 to Go (including flows 171 and 161, which barely touch the page), 7 merged and 4 deleted, as the group triage names them.
- Group phone to spend history (37 flows): move 247, 248, 237, 129, 134, 137 and 250 to vitest, and 236, 108, 109, 112 and 101 to Go. Merge 130 and 142 into 141, 201 into 200, 107 into 106 and 100 into 99. Delete 238, the reload-allowance flow, 207, 138, 143, 145 and 146. Flows 237 and 238 fail today and leave the suite.
- Group spend limit to workspaces (40 flows): no moves, because each file already has vitest render tests and Go fixture tests. Merge the spend-limit strip flow into the tray flow, 217 into 222 and 127 into 206. Delete 255, 256, 257, 258, 259, 261, 262, 221, 218, 220, 252, 243 and 18.
- The per-flow rows in the triage notes are the source for the exact verdict of every other flow.

### Rules for every cleanup ticket

- A flow leaves the suite only after its named replacement exists and asserts the same thing. Map ticket 13 settled, per replacement, whether it exists or must be written (the lists below). If the replacement must be written, the ticket writes it first. The ticket deletes or moves the flow in the same ticket, only after the replacement passes.
- The Agent runs the replacement alone and the touched flow files alone. It never runs the whole suite in a cleanup ticket.
- Flows keep their numbers.
- Each commit lists kept, moved, merged or deleted per flow.
- Cleanup tickets never edit the flow cap or the flow catalog. They raise the cap by 0.
- If a replacement cannot hold the fact, the flow stays.

### Borderline keeps

- The real triage count replaces the earlier target of about 150.
- Merges: 121 and 122 into 119, and 7 into 6. Flow 57 stays (design-stats seeds) and flow 260 stays as its own flow because the merged run took 55 s against the 45 s limit. A flow stays as it is when its scenario cannot take the extra seeds.
- Moves, each only after its replacement exists or is written: the three 249 flows, 239, both parts of 126 (vitest first) and 228. Flows 81/82 and 231 stay e2e (map ticket 13): no test holds the 390px health popover and real server stop, or the browser image decode, 390px column and CLI edit reaching the open page. The third 126 flow (Tab and Shift-Tab, `vi-editor.e2e.ts:315`) also stays.
  - 249 (exists): `usage/LimitsBlock.test.tsx:329,358,366`, `usage/LimitsTray.test.tsx:115,156`, `limitsflows/spendlimit_test.go:19,85`, `usage/SpendStrips.test.tsx:66-150`, `server/limits/spendlimit/warn_test.go:14`, `webui/src/verdict.test.tsx:84,95`, `limitsflows/spendlimit_refused_test.go:41,85`, `server/limits/spendlimit/override_test.go:195`. Only the 390px strip check is lost.
  - 228 (exists, plus one assertion): `server/devbuild/target_test.go:44,171`, `webui/src/restart/DevBuildOff.test.tsx:57,73`, `cmd/serverapi/devbuild/devbuild_test.go:88`. Add the "cannot find where make install writes" prefix check to `TestTarget_Unknown`.
  - 239 (write): a vitest in `webui/src/followups/FollowUpsPage.test.tsx` that emits a server event and sees the page refetch (`webui/src/refetch.ts:66`; there is no epic-merged event), and a Go case in `server/judges/personclose_test.go` that closes a Waiting follow-up.
  - 126 (write): part (a), Escape over the question sheet, in `design/QuestionSheet.test.tsx` and `design/DesignPage.test.tsx`; part (b), the start-over popover with vi on and the backdrop press, in `shell/ConfirmHost.test.tsx`.
- Stays, each with a one-line comment naming the unique fact it checks: 214, 230, 245, 203, 213, 59, 110, 106, 206, 154 and 116. Flow 116 stays an e2e flow and does not move to Go. Chords stays too, slimmed to three named steps (see the slimming section).
- Write-first replacements named by the triage: for group one, tests for flows 91, 241, 187, 97, the second 156 and 149. For group two, the `waiting` ring tone, the footer button order, and the Retro cancel then Archive case. For group four, a judge-settings case for the `fix-batch` keys, a "new password signs in" check in the web account tests, sidebar vitest cases (Alt numbers send no request, bad-slug Rename refusal, Cancel focus on the Remove confirm) and a "starts no design" check for the design draft page. Map ticket 13 settled each item:
  - Group one. 91 exists (`webui/src/App.test.tsx:33`, `webui/src/drafts.test.ts:67-91`). 149 exists (`commandlist/cache_test.go:51,74`, `commandlist/builtins_test.go:103`, `webui/src/commands/useCommandList.test.tsx:98-184`). Write: 241 in `design/QuestionSheet.test.tsx` (the four claim lines and "Not verified"); 187 in `design/ComposerImages.test.tsx` (removing a ready image calls `deleteSessionImage`; 11 files added to a draft with 1 give 9 ready and 2 failed "Max 10 images" tiles); 97 as model `claude-sonnet-5-5` and effort `medium` assertions at `testutil/gxfixture/designflows/design_test.go:422`; the second 156 as reason `prefix-not-allowed`, the message text and nothing pasted in `server/sessions/webattach/webattach_test.go:329`.
  - Group two, all exist: `waiting` ring tone (`design/DesignPage.test.tsx:133-159`), footer order (`design/Composer.test.tsx:370`, DOM order), Retro cancel then Archive (`server/ticketwrite/retrostamp_cancel_test.go:18`, a paused retro, same cancel path).
  - Group four. Exist: new password signs in on the server (`server/webauth/web_account_test.go:239,263`; the success toast in the UI has no vitest, so the ticket writes one in `settings/AccountPages.test.tsx` if the flow asserts it), bad-slug Rename (`shell/RenameHost.test.tsx:165`, `design/draftSlug.test.ts:11`), Cancel focus on the Remove confirm (`shell/ConfirmHost.test.tsx:100`, `workspaces/itemActions.test.tsx:372`). Write: the `fix-batch` keys in `server/judges/batch_test.go` and a `server/projects` test of `FixBatchConfig`; Alt numbers send no request as a `fetch` count in `shell/useShortcuts.test.tsx:143`; "starts no design" in `design/DraftPage.test.tsx`.
  - Each "write" item is written first by its cleanup ticket.

### Slimming named long flows

- Only flows 75 (Tools in flight and Interrupt), 158, 209 (Chat draft page), Bulk actions, 223 and Chords are slimmed in this Design. Chords keeps three named steps (the platform chip, the box position and `Esc` on a Working chat). Clipboard `y` and `/rename` leave only with a named replacement test, written first if missing, as in story 26. Both flows numbered 234 are untouched. Other kept flows that the triage marks as slimmable wait for a later Design.
- A step leaves a long flow only when a named vitest or Go test asserts the same thing. If no such test exists, the ticket writes it first, and the step leaves only after that test passes.
- The flow keeps the steps that need the real server and a real browser. The flow count does not change.
- The ticket for each flow lists the steps it moves and the test that replaces each.
- Trimming the five long flows of group one is expected to cut about 1900 lines. Flow 234 "Judge journey: ready, Backlog and restart" is not slimmed: the triage note says about 90 s, but the full runs of 2026-12-13 show 10.2 to 14.5 s.

### Ticket split

- One Slice.
- The guard and skill ticket comes first and runs alone.
- Five cleanup tickets follow in parallel, one per triage group. Each owns its files, its replacement tests and the slimming of the named long flows in its files (75, 158, 209, Bulk actions, 223 and Chords, all in group one). Each ticket writes the replacement tests for its own flows.
- Flows 260 and 57 are not merged into flow 184: 57 keeps its design-stats seeds, and 260 stays in `stats.e2e.ts` because the merged run took 55 s against the 45 s limit. Flow 260 already existed, so keeping it adds no flow (story 38).
- The last ticket is blocked by all the others. It updates the flow catalog, lowers the flow cap to the real count, and confirms the run time as described below.
- This spec plans no ticket list with sizes or blockers. The ticket writer step does that.

### Approving new flows (no regrowth)

- Every spec has a `New e2e flows` section. Its first line is the fixed line `New e2e flows: N`, where N is 0 when there are none. Each listed flow holds a title, its scenario, and why vitest or a Go test cannot cover it.
- The Person approves the list and N in the spec rounds and in the review round of the Design. The create-tickets quiz is not used.
- A guard test in the flow budget package counts only the N that the Design approved. It measures the raise as the flow cap on the branch minus the cap at the merge-base with trunk. It reads N from the `New e2e flows` line of the owning epic's spec in the commit that first added that spec on the branch's history since trunk. That commit exists on the first Slice branch (it comes in with the merge of `<epic>-design`, gx-design step 8), on a ticket branch (it forks from the epic branch) and on a later Slice branch. Later edits of N on the branch count for nothing, so an agent cannot raise N and the cap in the same commit. The guard fails when the raise is above that N, and when the cap rose and no spec with a `New e2e flows` line is found. On trunk itself there is no raise to measure, so the guard only compares the count with the cap. It skips when there is no git history, as in a shallow clone. A lowered cap never fails it. How the guard finds the owning epic's spec is the implementer's choice.
- A flow split only for the 45 s limit counts as a new flow and needs an approved entry, because the guard counts flows and cannot tell the reason.
- An agent that needs a flow the spec did not approve first tries vitest or a Go test. If neither can cover the case, it leaves the flow cap unchanged and pauses its ticket with a question that names the flow's title, scenario and reason. gx cannot recover alone, because only the Person can approve a new browser flow (ADR 0042). The Person ends the pause with the existing web buttons: Answer (for example "use a Go test") or Resume. No flow is added inside a running Design. A flow that is truly needed waits for the next Design, whose spec lists it with `New e2e flows: 1` or more. An edit of N on the Agent's own branch counts for nothing.
- A fix ticket with no Design has no owning spec, so its approved N is 0, and it raises the cap by 0. A fix that needs a flow follows the unapproved-flow rule and is blocked until a Person approves it.
- The skills that write specs, implement tickets and write e2e flows each get a short rule that explains the section, the fixed line, the guard and the stop-and-block rule. The skill text is the implementer's wording.
- The spec-writing skill's template gains the `New e2e flows` section, so every later spec carries it.

### Confirming the run time

- The last ticket makes two full runs back to back, each of the whole suite. This is the one place a cleanup ticket may run the whole suite. The goal is judged on the slower total, which Playwright prints on its last line.
- Before the runs the Agent checks for an idle machine by listing processes for `playwright` and `gx brief`. If other work is active, it waits, with a bound of 30 minutes in total. After that it runs anyway. It records the load check next to each total. It does not tune the runner.
- Every flow passes in both runs (no retries). Any failure blocks the ticket.
- If the slower run is above about 11 minutes, the ticket still closes. It writes both totals and the five slowest flows into its commit message and files a follow-up for runner tuning. If the load check showed other work, the follow-up says the miss may be caused by load. It adds no cleanup ticket and does not block. The per-flow times (for the five slowest flows) come from the `test_durations` field of the run's line in the brief index (`~/.local/share/gx/brief/index/<UTC day>.jsonl`), which `gx brief` writes for every Playwright run, in ms. It needs no code or config change (map ticket 12). The log and the progress lines carry no per-flow times. Match a flow by its full title, not its number, because two flows are numbered 234. Times come from 3 parallel workers, so they include load. The index keeps one file per UTC day, so the ticket copies the numbers into its commit message right after the run.
- The flow cap becomes the exact flow count the guard test finds after all cleanup tickets merge, with no spare room, even when the time misses the goal. The run time is only checked, never a cap.

### Sample texts

No stored mock exists, so there are no sample texts.

## New e2e flows

New e2e flows: 0

This Design only removes, merges and slims flows. No new flow is approved. Cleanup tickets and the guard ticket raise the flow cap by 0.

## Testing Decisions

- A good test asserts external behavior: what a user or a caller sees. It does not assert internal structure. A replacement test must assert the same fact as the flow it replaces.
- Seam for the guard: the existing flow budget test package, where the count rule already lives. One new Go test there reads the cap at the trunk merge-base, the cap on the branch, and the approved line of the owning epic's spec in the commit that first added it. Reason: the rule is about the same two numbers the existing test compares, so one package and one seam suffice. The test builds a small temporary git repository to check the cases (raise within N, raise above N, raise with no approved line, N edited on the branch, a first Slice branch that merged the design, a ticket branch forked from the epic branch, a later Slice branch, lowered cap, trunk itself, no history).
- Seams for the cleanup: each flow's replacement sits at the highest existing seam that holds its fact: a vitest test beside the component for render logic, a Go test in the owning server package or the fixture-based Go tests for server rules. No new seam is created.
- Prior art: the 2026-11-03 slim and its triage tables, the existing vitest component tests and the fixture Go tests named in the group triage notes.
- Seam for the run time: a real full run, with per-flow times read from the brief index `test_durations` field (map ticket 12).

## Verification

Cleanup and slimming (stories 1 to 28, 41 to 45, including 15 to 19 and 23 to 28)
- Flow-catalog flows to run: none by catalog id. The touched flow files run alone with the project brief command for one file and its flows. The full run happens once, in the last ticket.
- Checks: the flow budget Go test passes. A search of the flow files shows the count that matches the lowered flow cap. For every deleted or moved flow, its named replacement test passes when run alone, and the commit lists the flow as kept, moved, merged or deleted. Flows 237 and 238 are absent. The flow catalog lists no removed flow. Surviving flows keep their numbers (story 11). Flows 260 and 57 are still present as their own flows (stories 14 and 20). For each slimmed flow (75, 158, 209, Bulk actions, 223 and Chords), each moved step has a named replacement test that passes when run alone, and the commit lists the moved steps with their tests (stories 15 to 18). Both flows numbered 234 are unchanged (story 19). The vitest for flow 239 emits a server event and sees the follow-ups page refetch, and a Go case closes a Waiting follow-up (story 23). `TestTarget_Unknown` checks the "cannot find where make install writes" prefix, and flows 81/82 and 231 are still in the suite (stories 21 and 24). Each borderline keep (214, 230, 245, 203, 213, 59, 110, 106, 206, 116, 154 and Chords) carries a one-line comment naming its unique fact, and Chords still has its platform chip, box position and `Esc` on a Working chat steps. Its clipboard `y` and `/rename` steps are gone only where the commit names the replacement test that passes alone (stories 25 to 27). Each replacement the triage names is listed as "exists" or "write" in this spec (map ticket 13), and each "write" item has its test (story 28). Two full runs pass with every flow green. The slower total is recorded with the load check and the bounded wait, and a miss of about 11 minutes has a commit message with both totals, the five slowest flows and a filed follow-up that says when load may be the cause.
- New flows or scenarios to write: none.

Approval of new flows and the guard (stories 29 to 40)
- Flow-catalog flows to run: none.
- Checks: the flow budget Go test passes on the branch. In a temporary branch whose first spec commit carries `New e2e flows: 0`, a raise of the cap fails the guard. A raise of 1 with N edited to 1 on the branch also fails. In a temporary branch whose first spec commit carries `New e2e flows: 1`, a raise of 1 passes and a raise of 2 fails. A first Slice branch (cut from trunk, then merged with the design branch) and a ticket branch forked from the epic branch both find the spec and its N. A branch that starts from trunk for a later Slice finds it too. On trunk the guard only compares the count with the cap. A lowered cap passes. The guard skips in a shallow clone. The spec-writing skill's template contains the `New e2e flows` section with the fixed line. The three skills (spec writing, ticket implementing, e2e writing) each state the stop-and-block rule, the split-flow rule and the fix-ticket rule.
- New flows or scenarios to write: none.

## Out of Scope

- Making each flow cheaper without removing it: a shared fixture server, more workers, a faster Chromium start. The Person asked to dedupe and convert, not to tune the runner. A miss of the run-time goal files a follow-up for this.
- Slimming the other kept flows that the triage marks as slimmable. They wait for a later Design.
- A ledger of approved flow titles, and a check of the commit-message comments on each raise.

## Further Notes

- History: the 2026-11-03 slim cut 301 flows to 111. About 90 commits then raised the cap to 229 (growth of 118). Comments in the guard name 8 flows split for the slow limit, and about 22 or 23 if partial and parallel-run splits count (the count depends on how the Pause recovery split is read).
- Run time before the cleanup: 16.4 to 19 minutes at 229 flows (2026-12-13), 13.0 to 16.5 minutes at 217 to 218 flows (2026-12-06), and 11.2 minutes at 189 flows (2026-11-29).
- The per-flow durations in the triage notes come from single-flow logs and cover about half the flows, so the exact saving is known only after the final run.
