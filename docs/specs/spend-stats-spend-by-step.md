# Spend by step

## Problem Statement

The Spend section shows where spend goes by Agent group (Queue, Design, Triage, and so on), but not by what the work was. A Design session spends on charting, tickets, the spec, the claim check, the review and ticket writing, and a Slice spends on implementation, code review, fixes, verify, merge and more. The Epic costs page already shows these steps for one Design or Slice. The Person cannot see, across all projects and over time, which step burns the spend, or find the step behind a spike. A Design session also chains several steps in one session, so the group name alone hides which step was running.

## Solution

Every new spend record carries the Design step or Slice step its session was running at the record's own time, with the same names as the Epic costs page (Retro counts as a Slice step). A chained Design session moves its records from step to step as it goes. The Spend section gets a "Step" filter and a "split by" choice (Agent group, the default, or Step), next to the existing Agent group picker. Spend with no step shows under its Agent group name. Queue-family and Design records written before this ships show as "Queue, no step" and "Design, no step". Past records are not given a step.

## User Stories

1. As a Person, I want every new spend record to carry the step its session was running, so that I can see which step the spend went to.
2. As a Person, I want a Design session that chains several steps to move its records from step to step as it goes, so that one session does not show as one step.
3. As a Person, I want a record to get the step that applied at its own time and not the step at the time gx read it, so that a slow poll never puts spend under the wrong step.
4. As a Person, I want Design records to use the eight Epic costs names (Charting, Tickets by type, Spec, Spec grilling, Claim check, Spec review, Findings grilling, Creating tickets), so that Spend and Epic costs talk about the same steps.
5. As a Person, I want Slice records to use the Epic costs names (Implementation, Code review, Code review fixes, Verify, Verify fixes, Merge, Conflict resolution, CI fix) and Retro, so that a Slice reads the same on both pages.
6. As a Person, I want a Slice session's step to come from its ticket the same way Epic costs works it out, so that a fix ticket is not counted as implementation.
7. As a Person, I want Spec grilling and Claim check found from the transcripts the same way Epic costs finds them, so that these two steps show in Spend too.
8. As a Person, I want one shared piece of logic for finding Spec grilling and Claim check, used by both Epic costs and Spend, so that the two never drift apart.
9. As a Person, I want a Design record that was first stored before its Spec grilling window was known to move to Spec grilling once the window is known, so that the answer does not stay wrong.
10. As a Person, I want spend after `branch` or `done` to show as plain "Design", so that it is not hidden or put under a wrong step.
11. As a Person, I want records written before the first step report of a Design session to show as plain "Design", so that early spend is not lost.
12. As a Person, I want a step to last until the next report or the end of the session, even when the session goes idle in between, so that the answers I give during grilling are not "no step".
13. As a Person, I want Progress to keep clearing the shown step on idle, so that the Design page does not change.
14. As a Person, I want a subagent's spend to take its parent session's step at that moment, so that a spec writer or reviewer counts under the step that started it (except Claim check, which is its own step).
15. As a Person, I want Codex sessions to get their step the same way as Claude sessions, so that the split is complete on both harnesses.
16. As a Person, I want a Codex record whose step evidence arrives late to be rewritten to its step, so that a late session link does not leave it without a step.
17. As a Person, I want spend with no step (Chat, One-off other than Retro, Triage, Judge, Evolve, Investigate, Initiative, scheduled skills, PR text, sessions outside gx) to show under its Agent group name, so that it still has a place in the split.
18. As a Person, I want Queue-family records from before this ships to show as "Queue, no step", so that I can tell old Queue spend from new Queue spend that has no step.
19. As a Person, I want Design records from before this ships to show as "Design, no step", so that old Design spend is not mixed with new plain "Design".
20. As a Person, I want old records in any other group (Chat, Triage and so on) to show their group name, so that only the groups that normally carry steps get the "no step" label.
21. As a Person, I want old rows kept apart from new rows with no step, so that "Queue, no step" never grows after this ships.
22. As a Person, I want no backfill of past records, so that the work stays small (new records fill every Spend window within one month).
23. As a Person, I want a "Split by" choice on the Spend section with "Agent group" (default) and "Step", so that I can see the same bars by either.
24. As a Person, I want the bars, legend, tooltip and totals of every Spend card (5-hour, weekly, gateway period and custom range) to follow the split, so that the choice is the same everywhere.
25. As a Person, I want a stable colour for each step name, so that a step looks the same on every card and after a reload.
26. As a Person, I want a "Step" filter picker next to the Agent group picker that lists the names the split shows, so that I can pick any segment I see.
27. As a Person, I want the step filter and the group filter to apply together, so that I can look at one step of one group.
28. As a Person, I want a "Showing <step> only" note when the step filter is on, like the group note, so that I know the bars are filtered.
29. As a Person, I want the gateway head numbers (the `spend.db` total and the share) to keep counting every group and every step, whatever the filters say, so that the share stays honest for A7.
30. As a Person, I want the limit line to keep counting every step, as it does for every group, so that a filter never changes the limit reading.
31. As a Person, I want "No <step> spend in this window" when the filter has no spend, so that an empty chart explains itself.
32. As a Person, I want the split and the step filter in the URL, kept by reload and shareable, replacing history like the other Spend params, so that a view can be shared.
33. As a Person, I want the new URL parameters not to clash with the existing window-step parameter, so that stepping back through windows still works.
34. As a Person, I want `gx server stats spend --json` to take the step filter and return the step split, so that the CLI and the web read the same data (ADR 0028).
35. As a Person, I want the step list in the read to hold every step that spent in a shown window, unfiltered, like the group list, so that the picker is complete.
36. As a Person, I want the Cost and effort cards and every other page to stay as they are, so that nothing outside the Spend section changes.
37. As a Person on a 390 px phone, I want the new split and picker to fit with no sideways scroll, so that I can use them on the phone.
38. As a Person, I want the Epic costs page to show the same numbers as before, so that sharing the step logic changes no result there.
39. As a Person, I want a Design record to keep its step when I remove its exited session before the record is collected, so that cleaning up sessions never loses a step.
40. As a Person, I want `gx agent step` to refuse a value that is not a Design step, so that a typo never reaches the history, and I want any value Spend still cannot map to show as plain "Design".
41. As a Person, I want an idle collector tick to do no Design scan and no rewrite, so that the step work costs nothing while nothing changes.
42. As a Person, I want the filter, the URL and the CLI to use a fixed key for each entry and not its label, so that "Merge" the step and "Merge, no step" are never mixed up.

## Implementation Decisions

### Step on the record

- Each spend record gets a step. The store keeps three states apart: "old" (a row written before this ships, no step), "none" (a row written after this ships whose session has no step) and a step name. Only a stored marker tells old from none; no date guess. An existing spend file is upgraded in place, and an upgraded row is "old".
- The step is stored as a stable key. The label the Person sees is the Epic costs label. The key-to-label table lives in one place that both Epic costs and Spend use, so a label cannot differ between the two pages.
- The step names are the Design steps (Charting, Tickets by type, Spec, Spec grilling, Claim check, Spec review, Findings grilling, Creating tickets), the Slice steps (Implementation, Code review, Code review fixes, Verify, Verify fixes, Merge, Conflict resolution, CI fix) and Retro. "Tickets by type" is one step in Spend; its per-type sub-rows on Epic costs are estimates and are not split in Spend.
- Records get their step at the time the collector first stores them, from the evidence below, except that a Design, Slice or Codex record can be rewritten later (see "Late evidence").
- Root, project and group keep their rule: set at first sight and kept. The step follows its own rule below. Nothing else about a record changes.

### Slice steps

- A Slice session's step comes from its ticket: the ticket's type, plus its fork parents to tell a code-review fix and a verify fix from an implementation ticket. This is the same function Epic costs uses (the implementer reuses it, never copies it). The ticket learns its session id only when the live session is recorded (live start, and the finish and pause paths) and, for a conflict-resolution child, when the child closes, not at the claim. So a record can be stored before the ticket names its session. Such a record has no step at first and gets its step by the rewrite in "Late evidence" once the ticket names the session. The step then holds for the whole session.
- Retro is a one-off ticket found by its dedupe key, as Epic costs finds it. Its records get the Retro step. Other one-offs have no step.
- A subagent of a Slice session takes its parent session's step.
- A ticket type with no Slice step (PR text, Judge, Triage, Evolve, Investigate, and the like) gives no step: the record is "none".

### Design steps

- A Design session reports its step with `gx agent step`. `gx agent step` and the server's step report refuse a value that is not one of the Design step values (the same check the Design step field uses), so the history holds only known values. A value the Spend mapping still cannot map (for example a value added later) gives plain "Design" (state "none").
- gx keeps the step reports in `spend.db`, in a step-report table: one row per report, keyed by gx session and native conversation, with the report time and the reported value. Reports are written by the server when it takes the report. They outlive the session: removing an exited session (or sweeping exited sessions) deletes the session's state folder but not its reports, so a record collected after the removal still finds its step. The session meta keeps only the shown step for Progress. Today a report replaces the shown step and every idle clears it. That stays, because Progress shows it. The reports are separate: an idle does not end a step, and a step lasts until the next report or the end of the session.
- A record gets the step that applies at the record's own time: the last report at or before that time. A record before the first report is plain "Design" (the group name, state "none"). A record in a `branch` or `done` step is plain "Design". The reported values map to the Epic costs steps: `chart` to Charting, `resolve-tickets` to Tickets by type, `spec` to Spec, `review` to Spec review, `grill-findings` to Findings grilling, `create-tickets` to Creating tickets.
- The history entry names the gx session and, when known, the native conversation current at the report. The collector joins a record to its session through the conversation of the record's root, the way group evidence already joins a session to its conversation. A record whose root no session can be found for has no step ("none").
- A subagent record counts for its parent session's root, so it gets the parent's step at its own time.
- Claim check and Spec grilling are not reported. They are found from the transcripts the same way Epic costs finds them: a claim-check agent's records are Claim check, and records inside a spec-grilling window (the Person's answers to the spec writer's questions) are Spec grilling. The code that finds the claim-check agent and the spec-grilling windows moves to one shared place that Epic costs and the collector both call. Epic costs keeps its numbers: the move changes no result there. These two steps win over the reported step at the record's time, as in Epic costs.
- The shared code is used only for what the history cannot say. The implementer decides how it is called and what it returns, but it is not copied.

### Late evidence

- A spec-grilling window is known only once the next spec writer run starts, so a record in it may be stored first under the reported step. A record of a Design session is therefore not frozen at first sight: when the Design's transcripts show a later Claim check or Spec grilling for a record, the record's step is rewritten, in the same way Codex groups are rewritten when evidence arrives late. A rewrite is idempotent: a second run changes nothing.
- A Slice record stored before its ticket names the session (the session id is written to the ticket at live start or later, and for a conflict-resolution child at close) is rewritten to the ticket's step once the ticket names the session. This holds for Claude and Codex records alike.
- A Codex record whose step evidence arrives after it was stored is rewritten to its step the same way, for Design and for Slice steps. A rewrite never changes an "old" row.
- A rewrite never changes the group, project, root, time or dollars of a record.
- Rewrites are driven by events, never by scanning everything on every tick:
  - A Design is rescanned for Claim check and Spec grilling only when one of its transcripts grew since the last pass. The collector's per-path progress is reused to see that. A Design stops being rescanned once its step reports show `branch` or `done` and the last spec writer run has been scanned.
  - Slice records are rewritten only for a ticket whose session ids changed since the last pass, and only for the records of the roots of the new session id. "None" rows are never rescanned as a whole: many of them (Chat, Judge) never get a step.
  - An idle collector tick (no transcript grew, no ticket changed) runs no Design scan and no Slice rewrite.

### Codex

- Codex sessions get their step by the same rules: the ticket for a Slice step, the step reports for a Design step, the shared code for Claim check and Spec grilling. The only special Codex label is "Outside gx" for the "Other" group (see "Spend read and wire").

### Labels for records with no step

- A record with a step shows the step label.
- A "none" record shows its Agent group name, except when that name is the same text as a step label (for example Merge or Code review): then it shows "<group>, no step" ("Merge, no step", "Code review, no step"). Other "none" groups show their plain name.
- An "old" record in a Queue-family group (Queue, Queue implement, Queue verify, Queue CI fix, Queue PR text, Code review, Merge) shows "Queue, no step". An "old" Design record shows "Design, no step". An "old" record in any other group shows its group name.
- Every shown entry has a fixed key, and the key is what the filter, the URL and the CLI carry, never the label. The keys are the step key (for example `merge`), `group:<name>` for a "none" record shown under its group name (a "none" record shown as "<group>, no step" uses the same `group:<name>` key), `old-queue` for old Queue-family records and `old-design` for old Design records. The web and the CLI share the keys, so two entries with similar text never share a filter value. The picker and legend show the labels.

### Spend read and wire

- The Spend read, for the 5-hour, weekly, gateway period and custom range windows, accepts a step filter and a split choice next to the existing group filter, and returns bars split by step. The filter value is the entry's fixed key (see "Labels for records with no step"), not its label. The group filter and the step filter both apply to bars, window totals and legend; they never change the gateway head totals, the share or the limit line.
- The Spend read returns the list of entries (key and label) that spent in a shown window, unfiltered, as it returns the group list.
- The existing `step` query parameter and `--step` flag mean "past window". The new parameters use other names, chosen by the implementer, and the CLI and the web use the same ones.
- The bars keep the group split and gain a step split. The implementer decides whether both ride on one bar or the read picks one by the split choice. The bar sums reuse the existing bar filling and are not copied.
- The Codex row follows the split as well. Only a Codex record in the "Other" group shows "Outside gx", under both splits. Every other Codex record follows "Labels for records with no step" (a stepless Codex Queue record shows its group name or its "no step" label like a Claude one).
- The generated web types change with the wire; names are the implementer's choice.

### Web

- The Spend section gets a "Split by" control (Agent group by default, Step) and a "Step" picker. Both sit next to the existing Agent group picker, on the same row where it fits, and wrap on the phone.
- The step picker looks like the group picker: "All" plus one entry (shown by its label) for each entry in the read's list, plus the current key when it is not in the list. The URL keeps both the split and the picked key, replacing history, like the group.
- The legend, tooltip and stack order follow the split. Each name has one stable colour. The implementer picks the colours and the stack order, and they stay stable between cards and reloads.
- The notes follow the group notes: "Showing <name> only", and "No <name> spend in this window" (or "period" on the gateway card).
- No page other than the Spend section changes.

### Fixtures

- A fixture shape of the Spend page with new records in every step kind, so each check starts it by name (the name is the implementer's choice, the states are not):
  - Design records in each of the eight Design steps, and in a chained session that moves step to step with an idle between two reports;
  - a Design record after `branch` or `done`, and a Design record before the first report;
  - a Design session whose Spec grilling window becomes known after a record in it was first stored;
  - a Claim check agent's records;
  - Slice records in each of the eight Slice steps, including a code-review fix and a verify fix, and a Retro;
  - a subagent record under a parent's step;
  - Codex records with a step, one whose step evidence arrives late, and a stepless Codex Queue record (and a Codex "Other" record);
  - a Slice session whose ticket names its session id only after a record was stored, and a conflict-resolution child that names its session id at close;
  - a Design session removed (exited, then removed) before its records are collected;
  - "none" records (Chat, Judge, a one-off that is not a Retro, a Queue PR text record);
  - "old" records in a Queue-family group, in Design and in Chat;
  - records in several Agent groups, so both splits and both pickers can be checked.
- The existing `spend-page` shapes and the `spend-limit` shapes stay valid.

## Testing Decisions

- A good test drives the product through its real surfaces and asserts what the Person sees: the step on the bars, the labels, the legend, the picker, the URL and the CLI output. It does not assert table layout, query text or wire field names.
- Seam 1, the collector to `spend.db` to the Spend read (`gx server stats spend --json` with the step filter and split), with seeded session metas, step histories, tickets, transcripts and rollouts, and a controlled clock. Reason: it is the highest seam for the step rules (history lookup by time, idle, `branch` and `done`, subagents, Slice steps from tickets, Retro, Codex, labels for old and none rows, late rewrites, the filters combined) and the CLI is required by ADR 0028. Most of the rules live as Go tests over this seam.
- Seam 2, the Spend section in the browser: the split control, the step picker, the legend and colours, the notes, the URL and the phone width, through the fixture shape and a flow. Reason: the wording, the controls and the drawing rules live only in the web code.
- Seam 3, Epic costs (`/epic-costs` read): the existing Epic costs tests must pass unchanged after the shared Claim check and Spec grilling code moves. Reason: story 38 says the move changes no result there, and these tests already cover the numbers.
- Prior art: the Spend read tests for groups, previous windows and the gateway card (`server/stats` spend tests), the collector tests (`migrations` Claude collect tests, `spendcollect` Codex tests), the `designstats` tests, the Epic costs tests, and the Spend flows (`spend.e2e.ts`, `spend-gateway.e2e.ts`, flows 254 to 264).

## New e2e flows

New e2e flows: 1

- **Spend by step: split, filter and URL** (scenario `spend-page`, the by-step shape, 1100 px and 390 px). Steps: switch the split to Step and check the legend and bars; pick a step and check the note and that the URL holds its key; pick a group as well and check both notes; reload and check the URL keeps the split and the pick; check the "no step" labels, including "Merge, no step" apart from the Merge step; at 390 px check the control row wraps with no sideways scroll. The gateway head numbers stay under a pick in a second start of the gateway fixture (scenario `spend-limit`). Why vitest or a Go test cannot cover it: the control row, the legend, colours, URL replacement and the phone layout need a real browser; the step rules themselves are covered by Go tests over the read.

## Verification

Step records and names (stories 1 to 12, 14 to 17, 39, 40)

- Surface: `gx server stats spend --json` (with the new step split) on the by-step fixture shape, and the Spend section in the browser at 1100 px.
- Flows: flow 254 (Spend page desktop) must still pass.
- Checks: split by step on the 5-hour or weekly card. Design records show in the eight Epic costs Design names, and Slice records in the eight Slice names plus Retro, with the Epic costs labels. A chained Design session shows its records in more than one step, by record time. A record after an idle but before the next report keeps the earlier step. A record before the first report, after `branch` and after `done` shows "Design". A code-review fix and a verify fix show as Code review fixes and Verify fixes, not Implementation. A subagent record shows its parent's step at its time. The Claim check agent's records show as Claim check, and a record inside a Spec grilling window shows as Spec grilling, including a record that was stored before the window was known (after the next collection it moves). Codex records show their step, and a Codex record with late evidence moves to its step. A Slice record stored before its ticket lists the session shows no step at first, and after the ticket lists the session it shows the ticket's step. A Chat, Judge, non-Retro one-off and Queue PR text record shows its group name. A Design session that is removed (exited, then removed) before its records are collected still gives its records their steps. `gx agent step` with a value that is not a Design step exits non-zero and writes no report; a value the Spend mapping cannot map (seeded directly into the step-report table) shows plain "Design". The CLI exits 0 and returns the same split.
- New flows or scenarios to write: the by-step fixture shape with the states above, and Go tests over the read for every rule above (history by time, idle, branch and done, subagent, Slice steps, Retro, Codex, late rewrites, session removed before collection, unknown value refused at `gx agent step` and at the server's step report, unknown stored value shown as "Design").

Progress keeps clearing the shown step (story 13)

- Surface: the Design page Progress line (the session's shown step) and `server/sessions` Go tests over the step report, with the by-step fixture shape for the spend side.
- Flows: the existing Design page Progress flows in the catalog must still pass.
- Checks: after `gx agent step spec` the Progress line shows the step. When the session goes idle, Progress shows no step, as before. The spend of a record made after that idle but before the next report still shows under Spec in the Spend section (the reports keep the step).
- New flows or scenarios to write: one Go test over the session manager that reports a step, makes the session idle and checks both that the shown step is empty and that the stored reports still hold the step.

Idle ticks do no step work (story 41)

- Surface: the collector tick (Go test over the collector with a controlled clock).
- Flows: none.
- Checks: after a tick that scanned a Design and rewrote records, a second tick with no grown transcript and no changed ticket runs no Design scan and no Slice rewrite, and changes no record. A Design with `branch` or `done` reported and its last spec writer run scanned is not scanned again. A grown transcript of a Design triggers one scan. A ticket whose session ids changed rewrites only the records of the new session id's roots.
- New flows or scenarios to write: a Go test that counts Design scans over idle ticks, and one for the Slice rewrite scope.

Shared logic and Epic costs (stories 8, 38)

- Surface: the Epic costs page and `designstats` tests.
- Flows: the existing Epic costs flows in the catalog must still pass.
- Checks: the Epic costs page of a Design shows the same step costs, times and tokens as before the change, with Claim check and Spec grilling unchanged. `go test` for the Epic costs and `designstats` packages passes with no edited expectation. One shared place holds the Claim check and Spec grilling logic, called from both Epic costs and the Spend collector (a code review check, no browser step).
- New flows or scenarios to write: none beyond the Go tests of the shared piece.

Labels for records with no step and old rows (stories 18 to 22)

- Surface: `gx server stats spend --json` and the Spend section on the by-step fixture shape.
- Flows: flow 254 must still pass.
- Checks: under the step split, an "old" Queue-family record shows "Queue, no step", an "old" Design record "Design, no step", an "old" Chat record "Chat". A "none" record (a new Queue PR text record, a new Judge record) shows its group name and is not counted under "Queue, no step". A "none" record in the Merge or Code review group shows "Merge, no step" or "Code review, no step", apart from the Merge and Code review steps. A stepless Codex Queue record shows "Queue PR text" (none) or "Queue, no step" (old) and not "Outside gx"; a Codex "Other" record shows "Outside gx" under both splits. After a new collection tick, the "Queue, no step" and "Design, no step" totals do not grow. Records older than the ship date are not given a step by any rewrite. An existing spend file with old rows opens and upgrades with no error and keeps every old row's numbers.
- New flows or scenarios to write: the old and none rows in the by-step fixture shape, a Go test that opens a spend file made before this change, and one Go check for a stepless Codex Queue record.

Split, filter, picker, URL and CLI (stories 23 to 35, 37, 42)

- Surface: the Spend section at 1100 px and 390 px, and `gx server stats spend --json` with the new split and step filter parameters (their names are listed by `gx server stats spend --help`).
- Flows: the new Spend by step flow; flows 254, 262 and 264 (previous windows and gateway) must still pass.
- Checks: "Split by" offers Agent group (default) and Step. Under Step, the bars, legend and tooltip of the 5-hour, weekly, gateway period and custom range cards show step names, each with one stable colour that stays after a reload and on the other cards. The step picker lists "All" and every name that spent in a shown window. Picking a step filters the bars, the legend and the window total, and shows "Showing <step> only". Picking a step and a group together shows only the records that match both, with both notes. A step with no spend in the window shows "No <step> spend in this window". The gateway card head `spend.db` total and share, and the limit line, do not change when a step or group is picked. The filter value in the URL and in the CLI is the entry's fixed key (for example `merge`, `group:Merge`, `old-queue`, `old-design`), never the label, and the web and the CLI accept the same keys. "Merge" (step) and "Merge, no step" are two entries with two keys, and filtering by one never shows the other. The URL holds the split and the pick, a reload shows the same view, history is replaced, and Previous and Next still step windows (the old `step` parameter still works with the new ones). At 390 px the control row wraps and the page has no sideways scroll. The CLI with the step filter and split returns the same names and numbers as the web and exits 0; an unknown key returns an empty result, not an error.
- New flows or scenarios to write: the flow "Spend by step: split, filter and URL" (scenario `spend-page`, the by-step shape, 1100 px and 390 px). Its steps: switch the split to Step and check the legend and bars; pick a step and check the note and that the URL holds its key; pick a group as well and check both notes; reload and check the URL keeps the split and the pick; check the "no step" labels, including "Merge, no step" apart from the Merge step; at 390 px check the control row wraps with no sideways scroll. The gateway head numbers stay under a pick in a second start of the gateway fixture (scenario `spend-limit`). Also Go tests over the read for the filters combined, the unfiltered totals and the keys.

Nothing else changes (story 36)

- Surface: the Cost and effort cards, the tray, the Stats sections and the Epic costs page.
- Flows: flow 250 (Spend history) and the other Stats flows must still pass.
- Checks: these pages show the same numbers as before this change. No page other than the Spend section shows a step control.
- New flows or scenarios to write: none.

## Out of Scope

- Backfill: tagging past spend records with their step. Only new records get a step. Old Queue-family and Design rows show their "no step" labels.
- Splitting "Tickets by type" into its per-type sub-rows in Spend.
- The spike drill-down (Milestone `spike-investigation`) and the project filter (Milestone `project-filter`).
- New step names beyond the Epic costs names and Retro.
- Any change to the Epic costs numbers, to Progress (it keeps clearing the shown step on idle), or to the Cost and effort cards.
- Giving a step to Chat, Triage, Judge, Evolve, Investigate, Initiative, scheduled skills, PR text, other one-offs, or sessions outside gx.

## Further Notes

- The step of a Design record comes from reported times and the transcript marks, and Epic costs works out the Design windows from transcript marks only, so the two pages can differ a little at step boundaries (for example, when a review agent starts a little after `review` was reported). The names are the same, the numbers are not promised to match to the cent.
- A step can last across several conversations of one session (for example after a restart or a clear). Each step report names the session and, when known, the conversation, so the join still finds it when the conversation was recorded at the report or is the session's current one. A conversation the join cannot place has no step.
- Prior specs in this folder: `spend-stats-hourly-spend.md` (windows, Agent group picker), `spend-stats-stats-sections.md` (previous windows, custom range) and `spend-stats-gateway-period.md` (gateway card, share and head numbers).
