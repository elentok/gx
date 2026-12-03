## Problem Statement

A Design writes its tickets in three steps: the spec, the design review and create-tickets. Today this pipeline is slow and expensive, and the person cannot see it work.

- Writers are the biggest block. In 39 real runs, writers were 48% of the cost of the three steps (current prices). 68% of a writer's cost sits in calls above 150K context. 32% of writer reads are repeats, and the writers of one run read the same setup files again and again.
- A writer's context starts at 34K and ends at a median of 215K. Every later call re-reads all of it.
- `gx-to-tickets/SKILL.md` is 37 KB (about 9K tokens). Every writer and the main session read it.
- The median Design costs $12.09 across these steps, about $0.67 per published ticket. Ticket writing alone takes about 13 minutes of a median 29 minutes.
- Writers hand in nothing while they work. The person cannot tell which ticket is done, which writer is stuck, or whether a writer failed.
- Nothing says what happens when a writer fails, or when the Design's agent ends in the middle of ticket writing.
- gx saves no per-step, per-writer or per-ticket speed and cost for a Design. Nobody can tell whether a change to the pipeline helped.

## Solution

One redesign of the three steps, the same on Claude and Codex.

- **Small writers.** A writer gets at most 3 tickets. It reads one short `writer.md`. It hands in each finished body with `gx tickets draft submit`, which checks the body at once. Claude uses a lean writer agent type. Codex uses its normal subagent.
- **Area map.** The spec writer also saves the code areas it found: for each area its user stories, key files and entry points, and test helpers. Create-tickets slices the tickets inside those areas. Each writer gets its area's pointers and checks them itself. The spec step plans no tickets.
- **Smaller skill files.** `gx-to-tickets` is split, so the main session and each writer read only the part they need.
- **Claim rules.** Every map ticket Resolution ends with a claim list. The spec writer saves all claims with proof. A separate cheaper-model checker verifies them before the design review. Wrong claims reach the person as question cards. The review does not recheck verified claims.
- **Writer progress view.** While the step is Create tickets, the Design page shows one card per writer with a ticket table, ticket by ticket.
- **Failure and resume rules.** A writer that ends with a ticket not handed in has failed. It gets one retry, then the main agent writes the rest. When the Design's agent ends during Create tickets, a new session resumes from the files in `<map>/drafts/`.
- **Design pipeline stats.** The Stats page gets a Design section with speed, cost, process faults and build quality. Each Design saves its gx version. Past Designs are filled once and shown as "before the change".

The goal is 30% cheaper and 30% faster per published ticket, from the start of the spec step to the opened `-impl` epic, without the person's waiting time, with tickets no worse than today. No benchmarked pipeline reached both targets, and the area map was never run. The new Stats numbers are its first test. The targets guide the work and are not a build gate.

## User Stories

Small writers and hand-in

1. As the person, I want each ticket writer to get at most 3 tickets, so that its context stays small and its late calls stop costing most of the run.
2. As the design agent, I want `gx tickets draft` to refuse a plan that gives one writer more than 3 tickets, so that a grouping mistake stops before any writer starts.
3. As the design agent, I want to write the bodies myself when fewer than 4 tickets need an agent, so that a small Design does not pay for a writer's startup.
4. As a ticket writer, I want to read one short `writer.md` instead of the whole `gx-to-tickets` skill, so that I start with less context.
5. As a ticket writer, I want `gx tickets draft submit` to check my finished body and list every problem in one reply, so that I fix them in one pass.
6. As the design agent, I want a refused body to count as not written and to stay out of publishing, so that a bad body never reaches the epic.
7. As the person, I want a hand-in to count while the gx server is down, so that a server restart never loses a finished ticket.
8. As a ticket writer, I want two writers to hand in at the same time without damaging the progress file, so that parallel writers stay safe.
9. As the design agent, I want the manifest, body files and progress file of a Design in `<map>/drafts/` in the ticket store, kept after publishing, so that a resume reads them and I can inspect a finished run.
10. As a Triage user, I want runs with no Design to keep the `--manifest` option, so that the follow-up path does not change.

Writer rules

11. As a ticket writer, I want `writer.md` to list the exact commands to run and the repo rules (`pnpm exec`, `rg`, `fd`, no `cd` before a runner, `proc-cap` for `go test`), so that I do not guess at commands.
12. As a ticket writer, I want `gx tickets draft` to put each ticket's run lines and flow ids in its facts, so that I have no reason to explore for them.
13. As the design agent, I want a rule break inside a ticket body refused at hand-in, as today, and no block on a writer's own shell calls, so that the fix is the cause (text and facts) and not a patch on one command.
14. As the person, I want Claude and Codex writers to follow the same rules through the same text and facts, so that a harness with no tool allowlist is not worse off.

Writer types and launch

15. As the person, I want Claude writers to use a lean agent type with four tools (run commands, read, edit, write) and `gx-unslop` preloaded, so that a writer starts at about 8K to 10K instead of 21.6K.
16. As the person, I want Codex writers to be normal subagents named `writer_N`, so that Codex needs no custom role.
17. As the person, I want `gx skills install` to install the lean agent file under `~/.claude/agents/`, so that the pipeline works on a fresh machine.
18. As the design agent, I want all writers to start together, in waves where the harness limits parallel subagents (Codex runs at most 3), so that wall-clock time stays short.
19. As the person, I want gx to refuse a Codex v1 multi-agent model for a Design session, with a message that names the model, so that writer state is never silently wrong. For the Design model the message lets me pick another. For the writer model it sends me to the Settings page.

Area map

20. As the person, I want the spec writer to save the code areas it found (each area's user stories, key files and entry points, test helpers) in a map section, so that create-tickets and the writers do not explore the same code again.
21. As the person, I want the spec file to stay free of file paths, so that it does not go stale.
22. As the design agent, I want create-tickets to slice tickets inside the saved areas, group them by area and name the writer of each ticket, so that each writer works in one part of the code.
23. As a ticket writer, I want my area's pointers in my facts, and to check them myself, so that I read only what I need.
24. As the person, I want the spec step to plan no ticket list, blockers or sizes, and to write no plan file, so that the spec step stays cheap.
25. As the person, I want a Design that has no code-areas section (reviewed before this change) to still reach published tickets, so that a Design in flight is not stranded.
26. As the design agent, I want `gx-to-tickets` split into smaller files by who reads them, so that the main session and each writer load only their part.
27. As the person, I want the same approvals as today (the spec, the review findings, the ticket quiz), so that no artifact I rely on is removed.

Claim rules

28. As the person, I want every map ticket Resolution to end with a claim list (claim, proof as file, command or probe, and commit), so that each decision shows what it rests on.
29. As the spec writer, I want to save every claim about current code or behaviour, from the map tickets and from my own reading, in one claim list on the map with its proof and a verified or not verified status, so that the checker and the review work from one list.
30. As the person, I want a separate cheaper-model checker (the worker tier, on Claude and Codex) to open each source and mark each claim verified, wrong or not verified before the design review, so that the review does not spend the strongest model on fact checks.
31. As the spec writer, I want to fix wrong claims in the spec before the review, so that the reviewer sees a corrected spec.
32. As the person, I want a fix that changes a design decision asked before the review, so that no design change slips in as a fact fix.
33. As the person, I want each wrong claim to get its own question card in the review round (the claim, the proof, the applied fix and a request to accept it), so that I see every correction.
34. As the person, I want claims marked not verified listed in that round, so that I know what the design still rests on.
35. As the person, I want a claim that needs a real run to become a probe map ticket before the review, so that the impl epic starts with no open question.
36. As the design reviewer, I want to read the claim list, flag a design that rests on a missing or weak claim, and skip rechecking verified claims, so that the review stays on the design.
37. As the person, I want only new or changed claims checked again after review fixes, and wrong ones asked in the next round before create-tickets, so that a fix cannot add a wrong claim unseen.
38. As the person, I want the claim list saved on the map next to the review findings, so that it stays with the Design.

Writer progress view

39. As the person, I want the Design page main area to show one card per writer with a ticket table while the step is Create tickets, and a switch to the chat, so that I see progress ticket by ticket.
40. As the person, I want the status to say "Planning tickets" from the moment planning starts until the first ticket table exists, so that the page is never blank.
41. As the person, I want each writer card to show running (current tool call, elapsed time), finished, failed or waiting, with a link to its subagent transcript page, so that I can see and open what a writer does.
42. As the person, I want each ticket to show waiting, written, refused (with the number of problems), not written or published, so that I know where each ticket stands.
43. As the person, I want a count line ("5 of 14 written") in the Progress sidebar under the step and a totals line above the cards, so that I see the total at a glance.
44. As the person, I want an agent question during ticket writing to add a Questions tab and open it, with the count line above, so that a question never hides behind the status.
45. As the person, I want a "Main agent" card when the main session writes tickets (fewer than 4, or after a failed retry), with no transcript link, so that nothing looks like a missing writer.
46. As the person on a phone, I want the same states in one column at 390px, and the steps sheet to show the count line, so that I can follow ticket writing on the phone.
47. As the person, I want the Design list card to say "Planning tickets", then "Creating tickets (5 of 14 written)", so that the list shows progress too.
48. As the person, I want a writer that has not started to show as a "Waiting" card with its tickets, and the newest spawn of a repeated writer number to be the only card shown, so that waves and retries read clearly.
49. As the person, I want the page to match Claude writers to their subagents by name ("writer 1") and Codex writers by `writer_N`, so that the cards are right on both harnesses.
50. As the person, I want a Codex writer's state read from its child rollout (running, finished, stopped, a follow-up task reopening it) and a failed spawn call shown as failed, so that Codex cards are right without a failed-turn shape.
51. As the person, I want a Claude writer that ends with no outcome and unwritten tickets shown as failed, so that a lost writer does not look finished.

Failures and resume

52. As the person, I want a writer to count as failed when it ends with one of its tickets not handed in through `draft submit`, so that the rule is the same on Claude and Codex.
53. As the design agent, I want one retry by a fresh writer that takes only the unsubmitted tickets and reuses their body files, so that finished work is not redone.
54. As the design agent, I want the main agent to write the remaining tickets itself, as "Main agent", when the retry also fails, so that a Design always reaches publishing.
55. As the person, I want no pause and no new pause kind for a failed writer, so that ticket writing does not stop waiting for me.
56. As the person, I want each running writer card to show "Last activity N min ago" (time since the writer's last tool call), and to stop a writer by asking the Design agent in the Chat switch (it then shows as failed and the retry rule applies), with no automatic stall limit, so that I decide when a writer is stuck without leaving the web.
57. As the person, I want a Design whose agent ends during Create tickets (crash, reboot, closed session) to resume at Create tickets from the files in `<map>/drafts/`, starting writers only for tickets not yet handed in and never redrafting a handed-in ticket, so that the loss costs only the unfinished work.

Design pipeline stats

58. As the person, I want the Stats page to show time and cost per published ticket for a Design, from the start of the spec step to the `-impl` epic and without my waiting time, so that I can tell if the pipeline got faster and cheaper.
59. As the person, I want time, cost and tokens per step (spec, claim check, review, ticket writing) and per writer (tickets, time, cost, peak context, tool calls), so that I see where the cost sits.
60. As the person, I want process faults shown (failed or restarted writers, refused hand-ins, spec redrafts, review findings, findings that changed scope, wrong claims caught), so that I see how often the pipeline stumbles.
61. As the person, I want build quality shown (share of tickets that paused with a question, share with spec deviations, tickets above 2x their estimated context, code-review fix tickets per implementation ticket, build cost per implementation ticket), so that ticket quality is judged from real builds.
62. As the person, I want these stats per Design and as medians, so that I can read one run and the trend.
63. As the person, I want each Design to save its gx version, so that I can compare Designs before and after the change.
64. As the person, I want gx to fill the new stats for past Designs during the automatic migration, from the transcripts still on this machine, and show them as "before the change", so that every machine has its own baseline with no manual step.
65. As the person, I want past and new Designs priced with one price table, with usage counted once per message id and Codex subagent usage added to its parent, so that "before" and "after" are comparable.
66. As the person, I want the Stats page to read saved fields and never transcripts at request time, so that the page stays fast and keeps working after Claude drops old transcripts.

Migration

67. As a gx maintainer, I want no migration step for the new map sections (code areas, claim list) or for the `drafts/` files, and one automatic `ticketmigrate` backfill step for the new stamped stats fields, so that existing maps keep working and past Designs get their numbers.
68. As the design agent, I want the skills to launch writers and the claim checker with the exact output of `gx agent model worker`, so that every launch runs the worker tier.
70. As the person, I want the "Migrating tickets" banner to name the project being migrated, its place among the projects and the step count, so that I can see that a long upgrade is moving.
69. As the design agent, I want a gx command that reads the progress file and prints the resume plan (which tickets go to a writer, which go to the Main agent), so that a resume rule lives in code and a crash never repeats a spent retry.

## Implementation Decisions

Small writers

- The main session groups tickets by code area and names the writer of each ticket in the draft plan. No subagent picks the groups.
- `gx tickets draft` refuses a plan that gives a writer more than 3 tickets. With fewer than 4 agent-written tickets, the main session writes the bodies using `writer.md` and hands them in the same way. They show as "Main agent".
- Writers read only `writer.md`: the ticket template, the rules for test seams and "Where to look", and the claim checks that need judgment. They do not read `gx-to-tickets/SKILL.md`.
- The writer model stays the worker tier. Writers stay subagents of the main session. No gx-launched writers are built.
- `gx tickets draft submit <project:epic> <ticket>` checks one body (unfilled parts, wrong commands and flags, paths, tests, flow ids, banned commands) and refuses with every problem in one reply, or counts the ticket as written. The checks are the ones `publish` runs on that body plus empty parts. Writers stop running these by hand. `publish` still checks every body.
- For a Design, the manifest, body files and progress file live in `<map>/drafts/` in the ticket store, and `gx tickets draft` picks the folder itself. The files stay after publishing. Runs with no Design keep the `--manifest` path option.
- A hand-in writes the progress file, then asks the server to rescan and publish the change. With the server down, the hand-in still counts. A file lock covers parallel hand-ins. The store watcher ignores a new non-`.md` progress file and the server ping can fail silently, so the rescan step is part of the hand-in and not left to the watcher.
- The implementer picks the progress file's name and fields, and the state a name that only an unwritten blocker creates gets.

Writer rules

- The fix for rule-breaking commands is text and facts, not a block. `writer.md` lists the exact run commands and the rules. `gx tickets draft` puts each ticket's run lines and flow ids in its facts. Neither Claude nor Codex writers get a hook or a block on their own shell calls.
- A rule break inside a ticket body is refused on `draft submit`.
- There is no extra re-read rule. The area map gives each writer its area's pointers and checks.

Writer launch

- Claude: a lean agent definition with the tools Bash, Read, Edit and Write and `gx-unslop` preloaded through `skills:`. Skills that start Claude writers name it. Its context starts at about 8K, against about 15K for the general subagent (measured in a headless test run, not yet in a gx session).
- `gx skills install` also installs this agent file under `~/.claude/agents/`.
- Model value. The skills launch writers and the claim checker with the output of `gx agent model worker`. For a full Claude ID it already prints the family alias (`sonnet`) that the Agent tool accepts (commit `1550edb4f`, `follow-ups-2026-11-30/48`), so this epic changes skill text only.
- Codex: a normal subagent with `task_name: writer_N`. A retry may use `writer_N_2`, which counts as writer N. Codex has no tool allowlist and a custom role did not change `model_provider` in one run, so no Codex lean role is built.
- gx refuses Codex v1 multi-agent models for Design sessions. It checks the Design session's model and the writer (worker tier) model against Codex's local model list. The check runs on start or resume of a Codex Design session and on a model switch in gx. The web shows the message, names the model and lets the person pick another Design model. For the writer (worker tier) model the dialog only names it and links to the Settings page, where the person changes it. A model missing from the list is allowed. A `/model` switch typed inside Codex and a hand-started Codex session are not blocked. There the writer card may show less, and ticket states still work. gx reads no such list today, so this is new code.

Area map

- The spec writer saves the code areas in a new map section. Per area it holds the area's user stories, key files and entry points, and test helpers. The spec file keeps no file paths. The map section's exact heading is the implementer's choice, used the same way in every skill that reads it.
- Create-tickets reads the areas, slices tickets inside them, groups them by area and writes the plan. It does not explore the whole code again. Each writer's facts hold its area's pointers, and the writer checks them against the code.
- The spec step plans no ticket list, blockers or sizes. There is no plan file, no plan check and no `gx` report on the ticket list. The design review checks the design and the claim list, as today plus the claim rules below.
- A Design with no code-areas section on its map (written before this change) follows today's rule: create-tickets explores the code itself. Nothing is migrated.
- Approvals are unchanged: the spec, the review findings and the ticket quiz. The ticket quiz stays in create-tickets. No artifact is removed or merged. The two new map sections are added.

Skill split

- `gx-to-tickets` is split into smaller files by reader. `writer.md` is for writers. The files the main session reads (slicing and sizing, writer groups, test seams, publishing, the quiz) are separate, and the main session loads only what the current step needs. The other existing files (`prefactor-tickets.md`, `wide-refactors.md`, `quiz-format.md`, `verify-planning.md`, `premises.md`) are kept or merged where a reader needs them together. The implementer picks the file boundaries. The goal is that no writer reads the planning text and that the main session no longer reads 37 KB at the start of create-tickets.
- The "No spec mode" text of `gx-to-tickets` stays. optimize-triage owns it and it is removed only after optimize-triage stops using it.

Claim rules

- Each map ticket Resolution ends with a claim list: claim, proof (file, command or probe) and commit. This is skill text for gx-design's map-ticket step. No gx command enforces it.
- The spec writer collects the claim lists of the closed map tickets and its own claims about current code or behaviour, and saves them in a claim-list section on the map next to the review findings. Each claim has its proof and a verified or not verified status. A claim that needs a real run is not sent to the checker. It becomes a probe map ticket before the review.
- The checker is a separate subagent on the worker tier (Claude and Codex). It sees each claim and its proof and opens each source itself. It marks the claim verified, wrong or not verified, with proof.
- The spec writer fixes wrong claims in the spec before the review. A fix that changes a design decision is asked of the person before the review.
- Each wrong claim gets its own question card in the design review round with the claim, the proof, the applied fix and a request to accept it. Not verified claims are listed in the round's first question card. With no review findings, the round holds only the claim cards.
- After review fixes, the checker's second pass looks only at new or changed claims. Wrong claims found then go in the next round, before create-tickets.
- The design reviewer reads the claim list and flags a design that rests on a missing or weak claim. It does not recheck verified claims. The second review and the re-review stay on the strongest model.
- The review rubric in `gx-design` gains the claim-list checks. The claim check runs inside the spec step of `gx-design`, before the review. It adds no `design_step` value, no Progress sidebar row and no migration. Stats find its cost through the checker subagent's name, so the checker's name is fixed in the skill text.
- The checker runs at most two passes per Design: one before the review and one on the claims that review fixes added or changed. With no such claim, no second pass starts. Each pass writes its result to `<map>/claim-check/pass-1.md` or `pass-2.md` in the ticket store, and the checks read those files. The implementer picks the rest of the format. Checker cost is reported apart from the other steps so Stats can show it.

Writer progress view

- Design page. While the step is Create tickets, the main area shows the ticket creation status (approved layout A, the Status and Chat switch). One card per writer shows a ticket table (number, title, state). The switch shows the chat. An agent question adds a Questions tab and opens it, with the count line above. Other steps keep today's page.
- The Progress sidebar shows one count line under the step. The Design list card says "Planning tickets", then "Creating tickets (5 of 14 written)".
- The step moves to Create tickets when planning starts. The status says "Planning tickets" until the plan exists.
- Ticket states are waiting, written, refused (with the number of problems), not written and published. Writer card states are waiting (not started), running (current tool call and elapsed time), finished and failed. A writer card links to its subagent transcript page and has no terminal link. The Main agent card has no transcript link.
- gx matches each writer to its subagent by name (`writer N` on Claude, `writer_N` on Codex, both by number). When a number repeats, the newest spawn wins and the page shows only that card. Codex runs at most 3 subagents at once, so later writers show as Waiting until a slot frees.
- Writer state. Claude: read from the task record. A writer that ends with no outcome and has unwritten tickets is failed. Codex: read from the child rollout's last turn event (a later start reopens a finished writer, an interrupted turn is stopped and shows as failed), and a failed spawn call is failed. The design uses no shape of a failed Codex turn, which no real run has produced.
- A stopped writer shows as failed, and its unwritten tickets show "not written".
- The page shows failures only. Retries follow "Failures and resume".
- Accepted weakness: the page scrolls for 14 tickets. Rejected: ticket rows in the Progress sidebar, a status panel above the chat, writer columns with a chat drawer.

Failures and resume

- A writer is failed when it ends with one of its tickets not handed in through `draft submit`. The rule is a condition, not a shape, so it holds on both harnesses.
- One retry. A fresh writer takes only the unsubmitted tickets and reuses their body files. It may reuse the writer number. If the retry also fails, the main agent writes the remaining tickets and hands them in as "Main agent". There is no pause and no new pause kind.
- There is no automatic stall limit. Each running writer card shows "Last activity N min ago", the time since the writer's last tool call. It adds no state and no threshold. The person stops a writer by sending a message to the Design agent through the Chat switch. Stop method: Claude writers run in the background, so the Design agent can read the message, and it stops one writer with the task stop tool. On Codex the Design agent interrupts the writer. The card then ends failed and the retry rule applies. If the real-session check shows that a harness cannot stop one writer, story 56 records that harness. There is no Stop button, since no web control stops one subagent. A limit can come later from the Design pipeline stats.
- Publishing stays with the main session. `publish` still checks every body.
- When the Design's agent ends during Create tickets (crash, reboot, closed session), the Design resumes at Create tickets in a new session. With auto-advance on, this starts without a click. With it off, the Design waits with Continue raised, and Continue does the same. A new gx command reads the progress file and prints the resume plan: which tickets go to a writer and which go to the Main agent. The skill follows that plan, then publishes. The implementer picks the command's name. If `drafts/` holds no manifest (the agent ended during planning), the resume plans from the start. If it holds one, the resume never runs `draft` again and never redrafts a handed-in ticket. An ended Design agent is not a writer failure: a resumed writer counts as a first try unless the progress file already records a retry. The progress file records the tries for each ticket, and a ticket whose retry was used goes to the Main agent. All resume state is in `<map>/drafts/`, with no file outside it.
- A gx server restart does not end the Design's agent or its writer subagents, so it needs no resume. The Restart server dialog does not change.
- With `agents.restore-sessions-on-start` on, a reboot reopens the same conversation, as today, and not a new session.

Design pipeline stats

- The Stats page gets a Design section, shown per Design and as medians, following the layout rules of the existing Stats sections. Wherever the other sections appear (page, `gx server stats`, its JSON), the Design section appears too.
- Speed and cost: time and cost per published ticket from the start of the spec step to the `-impl` epic, without the person's waiting time. Time, cost and tokens per step (spec, claim check, review, ticket writing). Per writer: tickets, time, cost, peak context, tool calls.
- Process faults: failed or restarted writers, refused hand-ins, spec redrafts, review findings, findings that changed scope, wrong claims caught.
- Ticket quality, from the build: share of tickets that paused with a question, share with spec deviations, tickets above 2x their estimated context (the existing overrun rule, work above 2x, with its 48K fallback prefix), code-review fix tickets per implementation ticket, build cost per implementation ticket.
- Each Design saves its gx version in `design_gx_version`.
- gx saves the new fields in the frontmatter of the map epic at the time of each step: `design_gx_version`, `design_step_stats` (per step: seconds, cost, tokens), `design_writer_stats` (per writer: tickets, seconds, cost, peak context, tool calls) and `design_faults` (the fault counts). The implementer may adjust the sub-field names, and the skills and the schema use the same ones. Stats read these saved fields, not transcripts, at request time (ADR 0041).
- Counting: usage is counted once per message id and priced with one current price table for old and new Designs. gx's stamped cost before commit `9bbeaab42` is not used. A Codex parent's total must include its Codex subagents, which gx totals leave out today (it reads only the session's own rollout and skips `.zst` files). This holds in the Design stats only. gx's general session totals (ticket cost stamps, budget) stay as they are, and a general fix is a follow-up.
- Price table. The Claude part is already built by `gx:follow-ups-2026-12-01/44` (price by model version and cache write lifetime). This epic adds only Codex prices to that table. The Design stats tickets are blocked until the Claude table is on `main`. The new table prices all new gx costs, including ticket cost stamps and the budget. Rewriting already saved costs belongs to `gx:follow-ups-2026-12-01/45`, not to this epic.
- Codex prices, USD per million tokens, standard tier, from https://developers.openai.com/api/docs/pricing, read 2026-12-02. "Long" applies to a request with more than 272K input tokens. Cells are input / cached input / output.

  | Model | Normal | Long |
  | --- | --- | --- |
  | gpt-6.2-astra | 8 / 0.40 / 40 | 16 / 0.80 / 60 |
  | gpt-6.2-sol, gpt-6.1-sol | 2 / 0.10 / 10 | 4 / 0.20 / 15 |
  | gpt-6.1-terra | 1 / 0.05 / 5 | 2 / 0.10 / 7.50 |
  | gpt-6-astra | 10 / 1 / 50 | 20 / 2 / 75 |
  | gpt-6-sol | 2 / 0.20 / 10 | 4 / 0.40 / 15 |
  | gpt-6-luna | 0.10 / 0.01 / 0.50 | 0.20 / 0.02 / 0.75 |
  | gpt-5.6-sol | 5 / 0.50 / 30 | 10 / 1 / 45 |
  | gpt-5.6-terra | 2 / 0.20 / 12 | 4 / 0.40 / 18 |
  | gpt-5.6-luna | 0.20 / 0.02 / 1.20 | 0.40 / 0.04 / 1.80 |
  | gpt-5.5 | 5 / 0.50 / 30 | 10 / 1 / 45 |
  | gpt-5.4 | 2.50 / 0.25 / 15 | 5 / 0.50 / 22.50 |
  | gpt-5.4-mini | 0.75 / 0.075 / 4.50 | same |
  | gpt-5.3-codex | 1.75 / 0.175 / 14 | same |

  A cache write count, when a usage record has one, is priced at 1.25 times the input price of the same column. A version not in the table takes the newest known price of its family (astra, sol, terra, luna), and an unknown family takes the newest sol price. The page says its promotional prices hold at least through 2026-12-31, and regional endpoints, which cost 10% more, are not priced apart.
- Fill for past Designs. The automatic migration step computes the numbers on each machine from the Claude transcripts still there, with the same code that measures new Designs. There is no data file and no new command. It covers time and cost for Designs whose transcripts still exist, and review findings and build quality from 2026-10-07 from the tracker. Claude drops transcripts after 30 days, so older time and cost show as not available. On the machine of the past-numbers findings the writer-subagent baseline starts on 2026-11-13, so an upgrade by about 2026-12-13 catches all of it. Past Designs show as "before the change". Stats that cannot be filled show as not available: claim check, rejected hand-ins, failed writers, restarted writers and gx version (the release tag at the end date is only an estimate). Failed writers have nothing to count from, because a writer counts as failed when it ends with one of its tickets not handed in through `draft submit`, and past Designs never used it. No past Codex Design exists. The scripts on branch `research/optimize-ticket-writing-past-numbers` are prior art for the computation.
- The "before the change" median uses only the 42 Designs that ran writer subagents (from 2026-11-13). The 37 earlier Designs without writer subagents cost $0.33 per ticket against $0.69 with them and are not mixed in. Baseline medians for these 42: $0.69 per ticket (p10 to p90 0.51 to 0.94), 107 s active per ticket, 17 tickets, $12.58 and 1,753 s per Design; per writer 6 tickets, $1.75, 432 s, 220K peak context, 72 tool calls.
- Active time counts every gap except one ending in a new message or an `AskUserQuestion` answer, as in the past-numbers findings, so a permission prompt counts as work.

Migration

- The new map sections (code areas, claim list) are body text read by heading, and the `drafts/` files are not frontmatter. They need no migration step.
- The new stamped stats fields are frontmatter, so an automatic `ticketmigrate` step backfills them, as ADR 0041 says. It is the fill for past Designs above. A run by hand (`gx tickets migrate` reruns every step) fills only missing values and never replaces a filled value, so a deleted transcript cannot erase a number.
- The "Migrating tickets" banner shows the project name, its place among the projects and the step count, for example "Migrating tickets: gx (2 of 5 projects), step 3 of 12". Only the text of the existing banner changes, so it needs no mock.

Prior art on branches (throwaway, not for merge)

- `research/optimize-ticket-writing-small-writers`: `writer.md`, the writer number and the 3-ticket cap in `draft`, `draft submit` with its checks and lock, `<map>/drafts/`. Its findings say how to build and use it.
- `research/optimize-ticket-writing-spec-slicing`: the claim checker, its report and the claim-card text in gx-design. Its plan file, plan check and `gx` ticket-list report are not part of this design.
- `research/optimize-ticket-writing-run-script`: the lean writer agent file and the run script.
- `research/optimize-ticket-writing-past-numbers`: the fill scripts and aggregates.
- `research/optimize-ticket-writing-codex-writer-state` and `research/optimize-ticket-writing-writer-hand-in`: what holds on Codex and Claude for writer state.

## Testing Decisions

What makes a good test here: it checks what a person, an agent or a command sees (a card, a count line, a refusal list, a file in `<map>/drafts/`, a stats value), never how the code gets there.

Seams, each with its reason.

1. **The gx fixture server with a fake agent, driven through the web UI and the `gx` CLI.** It is the highest seam and it already exists (`testutil/gxfixture`, the Playwright flows). It covers the progress view, the Questions tab, the list card, the resume, the writer states and the Stats Design section in one place. The new fixture scenarios seed a Design at each state of the mock and a fake writer that hands in through the real `draft submit`.
2. **The `gx tickets draft`, `draft submit` and `publish` commands against a temporary ticket store.** A real command seam: plan in, refusals and files out, no agent needed. It covers the 3-ticket cap, the checks, the lock, the `drafts/` folder, the retry rule's file effects and the resume after the agent ends. Prior art: the tests of the existing draft and publish commands.
3. **Skill text guards.** The skill tests that already check skill text (rules and links) cover `writer.md` rules, the claim-list rule in gx-design and the size and reader split of `gx-to-tickets`. Prior art: `skills/...` tests and the skilltext rule checks.
4. **Stats unit seam.** The stats builder tested with seeded saved fields, and the backfill step with seeded transcripts. Prior art: `server/stats` tests. It is a second seam because the backfill and the counting rules (once per message id, one price table, Codex children added) are logic that is too fine for a browser flow.

Modules to test: the draft and submit commands, the progress file reader, the writer state readers for Claude task records and Codex rollouts, the model-list refusal, the stats builder and the fill, and the skill text.

Prior art for UI tests: the `subagents` and `bg-progress` scenarios (Design session with subagents), the `design` and `design-page` flows, the `restart` flows and the Stats flows.

Model behaviour (area saved, grouping, claim checks, the lean writer, the Codex checker) is tested twice. Skill text guards and fake-agent command checks cover the rules and the commands. A fake agent only shows what the fake writes, so they do not cover model behaviour. One real small Design per harness (Claude and Codex), with a stated cost cap and the person's approval before it runs, covers that. Not tested by a model run: the pipeline's cost and speed. Stats measure those on real Designs.

## Verification

A verify ticket runs these against a temporary gx server after the epic is built. In every entry, "fixture" is a gx fixture server started with `testutil/gxfixture`. Every check listed under a story is run on its own, so none of them runs under load.

Two kinds of check. A check marked [real] depends on what a real model does. With a fake agent it only tests the command or the page, so it counts as passed only in "Real-session checks" at the end of this section. All other checks run on the fixture and the commands, with no model.

New fixture scenarios used below, named by the implementer's choice but kept the same everywhere:

- `ticket-writers`, a Design of project `demo` at Create tickets, with a fake agent and shapes `planning`, `writing`, `question`, `failed`, `published`, `main`, `waiting` and `codex`.
- `ticket-writers-resume`, a Design at Create tickets holding written and unwritten tickets, whose agent can be killed.
- `design-stats`, a store with finished Designs (new, and past ones filled from seeded transcripts).

### Small writers, hand-in and drafts (stories 1 to 10)

- Flow-catalog flows: none cover these.
- CLI and server checks, each in a temporary ticket store with a Design map:
  - `gx tickets draft <project:epic> --plan <plan>` with a plan that gives writer 1 four tickets exits non-zero and names writer 1 and the limit. With 3 tickets per writer it exits 0 and writes `manifest` and body files under `$(gx tickets root)/<map>/drafts/` (check with `ls`).
  - A plan with 3 agent-written tickets in total exits 0 and marks them as written by the main session.
  - `gx tickets draft submit <project:epic> <ticket>` on a body with an empty section and a bad path exits non-zero and prints both problems in one reply. After the writer fixes both, it exits 0, and the progress file in `drafts/` shows the ticket written.
  - After a refusal, `gx tickets publish <project:epic> --dry-run` does not list the refused ticket as ready.
  - `rg -n 'writer.md' $HOME/.claude/skills/gx-to-tickets/SKILL.md` finds the writer hand-off, and `writer.md` holds the whole ticket template, so a writer needs no `SKILL.md` (story 4). The [real] check "no read of `SKILL.md`" is in the real-session part.
  - Stop the fixture server, run `draft submit` on a good body, and check it exits 0 and the progress file counts it. Start the server and check the Design page shows it.
  - Run two `draft submit` commands at once on two bodies; both exit 0 and the progress file counts both tickets.
  - After `gx tickets publish` succeeds, `ls` of `drafts/` still lists the files.
  - With no Design (a follow-up epic), `gx tickets draft <project:epic> --plan <plan> --manifest <path>` still writes to `<path>`.
- New flows or scenarios to write: command-level Go tests for the cap, the refusal list, the lock and the folder; no browser flow.

### Writer rules and writer types (stories 11 to 19, 68 to 68)

- Flow-catalog flows: none.
- CLI and server checks:
  - `gx tickets draft` on a plan with a Go test seam writes a body whose facts hold the exact run line (the `proc-cap` wrapper for `go test`) and the flow ids. `rg -n 'npx|grep ' <body>` prints nothing.
  - `gx tickets draft submit` on a body with a bare `pnpm exec <x>` outside a fenced block, and on a body with `cd webui && pnpm exec playwright test`, exits non-zero and names the rule for each.
  - `rg -n 'pnpm exec|rg |fd |proc-cap' $HOME/.claude/skills/gx-to-tickets/writer.md` finds each rule after `gx skills install`.
  - After `gx skills install` into a temporary `HOME`, the lean agent file exists under `$HOME/.claude/agents/`, lists the tools Bash, Read, Edit and Write and preloads `gx-unslop`.
  - Add a Codex model marked v1 in `models_cache.json` as the Design model, then start the Design: gx refuses and the message names the model. Remove the mark and it starts. A model absent from the list starts.
  - Do the same with the v1 model as the worker-tier model (`gx agent model worker`) and the Design model not v1: gx refuses, and the message names the worker model.
  - Mark the model v1 after a Codex Design exists and resume that Design: gx refuses the resume with the same message. Switch the model to a v1 model in the web model picker: gx refuses the switch and keeps the old model.
  - [real] Claude Design with four or more agent-written tickets in a normal gx session: the writers' transcripts show the lean agent type, first context at or below 12K, no read of `gx-to-tickets/SKILL.md` and a read of `writer.md` (stories 4 and 15). The Claude writer spawns start within one wave, with start times within 60 seconds of each other (story 18).
  - [real] Codex Design the same way: the writer subagents are named `writer_1`, `writer_2`, no more than 3 run at once, and each transcript shows the same `writer.md` read and no `SKILL.md` read (stories 14 and 18).
  - `gx agent model worker` prints `sonnet` when the configured worker model is a full Claude ID. `rg -n 'agent model worker' skills/gx-design/SKILL.md skills/gx-to-tickets` finds each writer and checker launch rule (story 68). [real] The first writer spawn and the claim checker spawn succeed with no retry on another model value.
- New flows or scenarios to write: a `ticket-writers` shape `codex` (3 running, a fourth waiting) and a web flow for the v1 refusal message with its model picker, for a start, a resume and a model switch.

### Area map (stories 20 to 27)

- Flow-catalog flows: the Design flows in `design.e2e.ts` (the first design step, an answered round and Continue) must stay green.
- CLI and server checks:
  - [real] After the spec step in a Design, `gx tickets section <project:epic> "<code-areas heading>"` prints at least one area with its user stories, key files and entry points, and test helpers (story 20). `rg -n '\.go|\.tsx?' docs/specs/<epic>.md` prints no file path (story 21).
  - After the spec step, no `<epic>.tickets.yaml` exists and `rg -n 'blocked_by' docs/specs/<epic>.md` prints nothing (story 24). A spec may mention writers.
  - [real] After create-tickets, the plan written by the main session gives every ticket a writer, and tickets of one area share a writer where the cap allows. Each body's facts hold its area's pointers (stories 22 and 23).
  - A Design whose map has no code-areas section reaches published `-impl` tickets (story 25).
  - `wc -c skills/gx-to-tickets/*.md` after the split (story 26). Expected, from the small-writers and spec-slicing prototypes: `SKILL.md` at most 17 KB (16,071 bytes in the prototype, against about 37 KB today), `publishing.md` at most 12 KB (10,760 bytes), `writer.md` at most 14 KB (12,636 bytes). No file the main session reads at the start of create-tickets holds writer-only text, and `writer.md` holds no planning text. `rg -n 'writer.md' skills/gx-to-tickets/SKILL.md` finds the writer hand-off.
  - The ticket quiz still appears when a trigger fires, and the spec and the review findings are still written.
- New flows or scenarios to write: a skill text guard for the reader split; a fixture Design scenario with and without a code-areas section.

### Claim rules (stories 28 to 38)

- Flow-catalog flows: the Design flows that answer a grilling round (`design.e2e.ts`, "An all-defaulted round") must stay green.
- CLI and server checks:
  - `rg -n 'claim list' skills/gx-design/SKILL.md` finds the rule that each map ticket Resolution ends with a claim list of claim, proof and commit.
  - After the spec step, `gx tickets section <project:epic> "<claim-list heading>"` prints each claim with its proof and a status, and the claims of the closed map tickets are in it.
  - [real] Seed one claim whose source is wrong. After the checker runs, the list marks it wrong with proof, and the spec holds the fixed text. `git -C <worktree> diff` shows the fix.
  - [real] Seed a claim whose fix changes a design decision. A question card is asked before the review, and no review subagent has started.
  - In the review round, each wrong claim has one card with the claim, the proof, the fix and an accept choice. A not verified claim appears in the list in the round's first question card. With no review findings, the round has only claim cards.
  - [real] Seed a claim that needs a real run. A probe map ticket exists before the review and the claim is not sent to the checker (`gx tickets show <project:epic>`).
  - [real] After a review fix adds one claim and changes one, the second pass's output file (`<map>/claim-check/pass-2.md` in the ticket store) lists only those two. A wrong one shows in the next round, before create-tickets starts.
  - `gx tickets section <project:epic> "Review findings"` and the claim-list section both exist on the map.
  - [real] The review subagent's output flags a design that rests on a claim left out of the list, and shows no recheck of a verified claim.
  - [real] The checker subagent runs on the worker tier on Claude and on Codex (`gx agent model worker`).
- New flows or scenarios to write: a web flow for the claim cards in the review round (a card per wrong claim, accept, not verified listed); a fixture Design with seeded claims, one wrong and one needing a run; a Codex variant.

### Writer progress view (stories 39 to 51)

- Flow-catalog flows: `design.e2e.ts` (Progress region and ring, auto-advance, stopped session card) and `design-page.e2e.ts` (two live sessions) must stay green. The `subagents` scenario's flow covers the subagent transcript page that the card links to.
- CLI and server checks:
  - `gx server epics` lists the Design with its step Create tickets.
  - In the fixture with shape `writing`, the Design page at 1440px shows one card per writer, each ticket row with number, title and state, a "5 of 14 written" count in the Progress sidebar and a totals line. Stories 39, 41, 42 and 43 look as the Mock states lines `writing-desktop` and `writing-phone` say.
  - Shape `planning` shows "Planning tickets" until the plan exists. See the Mock states lines `planning-desktop` and `planning-phone`.
  - Shape `question` adds the Questions tab, opens it and shows the count line. See `question-desktop` and `question-phone`.
  - Shape `failed` shows the failed writer, "not written" tickets and the Waiting writers. See `failed-desktop` and `failed-phone`.
  - Shape `published` shows "14 of 14 published". See `published-desktop` and `published-phone`.
  - Shape `main` shows the Main agent card with no transcript link. See `main-desktop` and `main-phone`.
  - Open the steps sheet at 390px. See `steps-sheet-phone`.
  - The list card reads "Planning tickets", then "Creating tickets (5 of 14 written)". See `list-card-desktop` and `list-card-phone`.
  - Shape `waiting` shows a "Waiting" card with its tickets. Add a second spawn with the same writer number and only the newest card shows.
  - Shape `codex` shows cards named by `writer_N`, state from the child rollout (running, finished, stopped as failed, a follow-up task reopening a finished writer) and a failed spawn call as failed.
  - A Claude writer that ends with no outcome and unwritten tickets shows failed.
  - A running writer card shows "Last activity N min ago". The number grows while the fixture agent makes no tool call and resets after the next one (story 56).
  - Click the transcript link on a writer card: it opens that writer's subagent transcript page, and the Main agent card has no link (stories 41 and 45).
- New flows or scenarios to write: the `ticket-writers` scenario and its shapes, and one web flow per bullet above (the existing catalog has none).

### Failures and resume (stories 52 to 57, 69 to 69)

- Flow-catalog flows: none cover these. The restart flows in `restart.e2e.ts` must stay green, since the Restart server dialog does not change.
- CLI and server checks:
  - In fixture shape `failed`, writer 1 ends with 3 tickets not handed in. The progress file marks writer 1 failed. A second writer starts with the same number and takes only those 3 tickets, and their body files are the ones from `drafts/`.
  - When the second writer also fails, the main agent hands in the 3 tickets, the page shows "Main agent", and `gx tickets paused` shows no paused ticket and no new pause kind.
  - A running writer with no tool call for 10 minutes of fixture time shows "Last activity 10 min ago". No stall limit stops it (the writer stays running for 30 minutes of fixture time). The page has no Stop button.
  - [real] On Claude and on Codex, send the Design agent a message in the Chat switch to stop one running writer: it reads the message while writers run, only that writer stops, its card shows failed and the retry starts (story 56).
  - The resume plan command, in a temporary store (a Go test): handed-in tickets are in no list, a ticket with no recorded retry goes to a writer, and a ticket whose retry is recorded goes to the Main agent.
  - With no manifest in `drafts/`, a resume plans from the start. With a manifest, it does not run `draft` again (checksum of manifest and bodies unchanged).
  - [real] Claude only: kill the Design agent during ticket writing and resume: the session follows the printed resume plan.
  - Kill the Design's agent during ticket writing with 5 of 14 tickets handed in. With auto-advance on, a new session starts at Create tickets and writes only the 9 other tickets, and `gx tickets show <project:epic>-impl` shows 14 published tickets with the 5 bodies unchanged (checksum of the body files before and after). With auto-advance off, Continue is raised, nothing starts, and Continue starts the same resume.
  - Resume after a spent retry: kill the Design's agent after writer 1's retry has failed. The resumed session does not run `draft` again (the manifest and body files are unchanged by checksum), starts no second retry for those tickets and hands them to the Main agent (story 69).
  - Restart the fixture server while writers run: the writers keep running, and the Restart server dialog is unchanged (its agents line still says agents keep running).
- New flows or scenarios to write: the `ticket-writers-resume` scenario and a flow for the resume with both auto-advance settings.

### Design pipeline stats (stories 58 to 66)

- Flow-catalog flows: `stats.e2e.ts` (the live token ledger, Stats limit burn at 390px, and the Stats Grilling section at 390px) must stay green.
- CLI and server checks:
  - `gx server stats --json` on the `design-stats` fixture holds a Design section with time and cost per published ticket, per step (spec, claim check, review, ticket writing), per writer, the fault counts and the build-quality shares, per Design and as medians.
  - A new Design in the fixture holds its gx version (`gx server stats --json`); the filled past Designs show "before the change" and no gx version.
  - The medians of "before the change" use only the Designs that ran writer subagents. A seeded earlier Design without writer subagents does not change them.
  - A seeded Codex Design with two subagent rollouts has a Design-stats total equal to its own plus both children. gx's general session total for the same session is unchanged.
  - Run the migration step twice: the second run changes nothing.
  - With the transcripts of a past Design deleted, the Stats page still shows its filled values.
  - The same message id in two transcript lines is counted once. A stamped cost of the old table is not shown.
  - A seeded Opus 5.5 session and a seeded `gpt-6.1-sol` Codex session each show the cost worked out by hand from the tables (Claude: follow-up 44's table; Codex: the table in this spec). Example: 1,000,000 Codex input tokens in requests under 272K, none cached, and 100,000 output tokens on `gpt-6.1-sol` cost $3.00. A request over 272K uses the long column.
  - On the Stats page at 1440px and 390px, the Design section shows its sub-sections, and a stat that cannot be filled shows "not available".
- New flows or scenarios to write: the `design-stats` scenario, a web flow for the Design section at 1440px and 390px, and Go tests for the builder and the fill.

### Migration (stories 67 to 67, 70 to 70)

- Flow-catalog flows: none.
- CLI and server checks:
  - `gx tickets validate --all` exits 0 on a store with maps that have a code-areas section and a claim-list section, and on a store with older maps that have neither.
  - `rg -n 'code areas|claim list' cmd/evolve tickets/ticketmigrate` prints nothing, so no migration step was added for them.
  - On a store with a past Design that lacks the stamped stats fields and has seeded transcripts, the automatic migration at server start fills them. A past Design with no transcript shows "not available". A run of `gx tickets migrate` by hand after the transcripts are deleted keeps the filled values.
  - Start the server on a store with two projects and pending steps: the web banner names each project, its place ("1 of 2 projects") and a step count that grows (story 70).
- New flows or scenarios to write: a Go test of the backfill step with and without transcripts; a flow for the banner progress.

**Mock states**

Mock: `$(gx tickets root)/optimize-ticket-writing/mocks/05-writer-progress-view.html`. Each state is checked against the fixture at the same width, with the parts named. The mock's list-card ring and "47w" age come from fixture data, not from this design.

- `$(gx tickets root)/optimize-ticket-writing/mocks/05-writer-progress-view.html`, `planning-desktop`, 1440px, scenario `ticket-writers` shape `planning`, parts `page`, `nav-buttons`, `view-switch`, `status`, `progress-count`.
- `$(gx tickets root)/optimize-ticket-writing/mocks/05-writer-progress-view.html`, `planning-phone`, 390px, scenario `ticket-writers` shape `planning`, parts `page`, `view-switch`, `status`.
- `$(gx tickets root)/optimize-ticket-writing/mocks/05-writer-progress-view.html`, `writing-desktop`, 1440px, scenario `ticket-writers` shape `writing`, parts `page`, `nav-buttons`, `view-switch`, `status`, `totals`, `writer-1`, `writer-2`, `writer-3`, `progress-count`.
- `$(gx tickets root)/optimize-ticket-writing/mocks/05-writer-progress-view.html`, `writing-phone`, 390px, scenario `ticket-writers` shape `writing`, parts `page`, `view-switch`, `status`, `totals`, `writer-1`, `writer-2`, `writer-3`.
- `$(gx tickets root)/optimize-ticket-writing/mocks/05-writer-progress-view.html`, `question-desktop`, 1440px, scenario `ticket-writers` shape `question`, parts `page`, `nav-buttons`, `view-switch`, `chat`, `sheet`, `title`, `note`, `progress-count`.
- `$(gx tickets root)/optimize-ticket-writing/mocks/05-writer-progress-view.html`, `question-phone`, 390px, scenario `ticket-writers` shape `question`, parts `page`, `view-switch`, `chat`, `sheet`, `title`, `note`.
- `$(gx tickets root)/optimize-ticket-writing/mocks/05-writer-progress-view.html`, `failed-desktop`, 1440px, scenario `ticket-writers` shape `failed`, parts `page`, `nav-buttons`, `view-switch`, `status`, `totals`, `writer-1`, `writer-2`, `writer-3`, `progress-count`.
- `$(gx tickets root)/optimize-ticket-writing/mocks/05-writer-progress-view.html`, `failed-phone`, 390px, scenario `ticket-writers` shape `failed`, parts `page`, `view-switch`, `status`, `totals`, `writer-1`, `writer-2`, `writer-3`.
- `$(gx tickets root)/optimize-ticket-writing/mocks/05-writer-progress-view.html`, `published-desktop`, 1440px, scenario `ticket-writers` shape `published`, parts `page`, `nav-buttons`, `view-switch`, `status`, `totals`, `writer-1`, `writer-2`, `writer-3`, `progress-count`.
- `$(gx tickets root)/optimize-ticket-writing/mocks/05-writer-progress-view.html`, `published-phone`, 390px, scenario `ticket-writers` shape `published`, parts `page`, `view-switch`, `status`, `totals`, `writer-1`, `writer-2`, `writer-3`.
- `$(gx tickets root)/optimize-ticket-writing/mocks/05-writer-progress-view.html`, `main-desktop`, 1440px, scenario `ticket-writers` shape `main`, parts `page`, `nav-buttons`, `view-switch`, `status`, `totals`, `writer-1`, `progress-count`.
- `$(gx tickets root)/optimize-ticket-writing/mocks/05-writer-progress-view.html`, `main-phone`, 390px, scenario `ticket-writers` shape `main`, parts `page`, `view-switch`, `status`, `totals`, `writer-1`.
- `$(gx tickets root)/optimize-ticket-writing/mocks/05-writer-progress-view.html`, `steps-sheet-phone`, 390px, scenario `ticket-writers` shape `writing`, parts `page`, `steps-sheet`, `progress-count`.
- `$(gx tickets root)/optimize-ticket-writing/mocks/05-writer-progress-view.html`, `list-card-desktop`, 1440px, scenario `ticket-writers` shape `writing` (the Epics list), part `list-card`.
- `$(gx tickets root)/optimize-ticket-writing/mocks/05-writer-progress-view.html`, `list-card-phone`, 390px, scenario `ticket-writers` shape `writing` (the Epics list), part `list-card`.

The `ticket-writers` scenario and its shapes do not exist yet. They are listed above under new flows or scenarios to write.

### Real-session checks

These are the [real] checks above. No ticket runs them. After the epic is built they are listed under the epic's Person-only checks, and the person runs them or asks an agent to, once per harness, on one small Design (the frozen spec `better-code-review` or a spec of similar size). A verify ticket spends no Claude or Codex allowance on them and marks them unchecked. The run uses the run script and the frozen spec from `research/optimize-ticket-writing-run-script` and `research/optimize-ticket-writing-frozen-specs` as tools and does not merge them.

- Cost cap: $15 per harness (ticket 13 puts a median run at $12.09). Whoever runs them reads the session cost from gx after each step and stops the Design at $15. Every [real] check the run did not reach is reported as not run.
- Seed plan: before the run, three claims are written into the frozen map ticket Resolutions (a wrong one, one whose fix changes a design decision, one that needs a real run). It answers the review round with one written fix that adds one claim and changes one.
- Approval: the person approves the plan (harness, spec, cap, the checks it covers) before any Claude or Codex allowance is spent.
- It runs in a disposable epic and store, never the live tracker.
- Claude run covers every [real] check above and the lean writer session check. The Codex run covers the Codex [real] checks and the Codex checker.

## Out of Scope

- Charting and map-ticket grilling (gx-design steps 1 to 3), except the claim list that each map ticket Resolution records.
- The follow-up path: Triage's Write step and the "No spec mode" of `gx-to-tickets`. optimize-triage owns it. The "No spec mode" text is removed only after optimize-triage stops using it.
- A ticket list, blockers, sizes, a plan file, a plan check or a `gx` ticket-list report in the spec step (the full spec-slicing pipeline).
- Running the second design review on the worker model. It stays on the strongest model, on Claude and Codex.
- Writers launched by gx (PTY workers). Writers stay subagents of the main session.
- A Codex lean writer role or tool allowlist, and a fix for a custom role's `model_provider`.
- A block or hook on a writer's own shell calls.
- A change to the Restart server dialog, an automatic stall limit, more than one writer retry, a new pause kind, and a Design page that shows retries.
- A final ralph-loop build comparison of pipelines. Quality is judged from real builds with the Design pipeline stats.
- Merging the benchmark run script and its frozen specs. They stay on the research branches.
- Rewriting already saved costs (`gx:follow-ups-2026-12-01/45`), and Codex subagent usage in gx's general session totals (ticket cost stamps, budget) outside the Design stats. The new prices do apply to all new gx costs.

## Further Notes

- Measured numbers behind the design (Claude only): writers 48% of the cost, both reviews 17%, first review about $1.19 per run. Small writers alone is capped near 10 to 13% of the pipeline. On the small frozen spec, small writers cost $0.44 per published ticket against $0.74 today (one run each). The area map was never run.
- The lean Claude writer saves about 3% of the pipeline (estimate). It started at 8,260 tokens against 15,256 for the general subagent in a headless test run. A check in a normal gx session is part of the verify ticket of the build epic.
- Codex facts that hold in a real run: writes into the map folder and `drafts/`, running and finished, a follow-up reopening a writer, stopped (`interrupted`), a failed spawn over the cap. A failed Codex turn was never produced, which is why failure is a condition.
- The 30-day limit: Claude drops transcripts after 30 days, so the backfill fills only what is still there, saves it in frontmatter and never reads transcripts at request time.
- Mock: the stored mock is `05-writer-progress-view.html`, approved layout A. Its mocklint is clean and the comparison pairs showed no differences, except that the header and sidebar frame were not compared.
- Cost of the design work: about $27.85 of benchmark runs on the small spec plus $5.47 of grading. The map's token profile, reprice and past-numbers findings are on the `research/optimize-ticket-writing-*` branches.
