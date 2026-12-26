# Mock check gate

> **Note:** [`docs/specs/better-mocks2.md`](better-mocks2.md) replaces these rules below: a fail
> blocks the finish until each difference is approved; hand-written pass and fail results; approval
> questions for one difference; the verify mock gate; results bound to the whole mock file.
> [`mock-flow-proof-problems.md`](mock-flow-proof-problems.md) replaced the fork-chain question and
> the question about a part the mock cannot show. The text below states the new rules.

## Problem Statement

The skills already say that an implement ticket with a `## Mock check` section must not report `finished` while a listed state is unchecked, and that an unrun mock check is not a finishing step. Agents ignored both rules and gx did not stop them. In the unified-composer epic, 2 of 45 mock state rows ended as `pass`. The rest were moved to fork children (20), left `unchecked` (12), kept as `fail` on the Agent's own judgement (8), or fixed and not re-shot by their own ticket (3). Three Slice verifies then merged with `unchecked` and `fail` Mock rows, noted as "accepted". The composer and working card shipped looking very different from the approved mocks.

The person who approves a mock cannot trust that "done" means "looks like the mock".

## Solution

gx enforces the rules in code, so skill text is no longer the only guard.

- An implement ticket records each mock state result with one gx command. gx runs the screenshot and build checks itself and keeps the record.
- `gx tickets set --iteration-status finished` is refused while a listed state has no fresh result, or has a `fail` with an unapproved difference.
- A difference may stay only with an approval that an Agent cannot write: a backed citation added before the build, or the Person's own answer to a question.
- A ticket that runs out of budget with unsettled states forks. gx copies the states to the child. A chain of children is allowed only while each link settles at least one state.
- A state a ticket cannot reach is handed to a named later open ticket, or made reachable. After a chain of forks that checks nothing, it is handed to the mock review. It is never finished as `unchecked`, except for a part the mock cannot show.
- The Slice verify cannot finish a clean round while a Mock row is not `pass` or an approved `fail`.

Unwritten tests and e2e flows are not gated by this work. They keep the `gx check` guard and the skill-text fork rule.

## User Stories

1. As an implement Agent, I want to record the result of one mock state, width and part with one command, so that gx has a result it can read instead of free text in my summary.
2. As an implement Agent, I want the record command to refuse a mock, state, width or part that my ticket's `## Mock check` does not list, so that I cannot record results for the wrong unit.
3. As a Person, I want a `pass` to need two decodable, non-blank PNGs of a mock part that the mock holds for that state, and a web build newer than the web sources, so that a `pass` means a real comparison happened.
4. As an implement Agent, I want a second record for the same unit to replace the first, so that I can re-shoot after a fix.
5. As a Person, I want a result to go stale when the web sources or the mock file change after it, so that a fix that was never re-shot, or a pass against an old mock, cannot count as a result.
6. As an implement Agent, I want a stale result to be treated as not recorded, with a message that names the command to run again, so that I know what to do.
7. As a Person, I want the finish check to read only the gx-written results, so that "Mock check not run" in a summary or a note in `## Spec deviations` never counts as a result.
8. As a Person, I want `finished` refused while any listed state has no `pass` or approved `fail`, so that no ticket ends with an unchecked state.
9. As an implement Agent, I want the refusal to name each unsettled state and the exact next command, so that I do not retry the finish blindly.
10. As a Person, I want a `fail` to block `finished` unless each named difference has an approval, so that an Agent cannot call a difference "cosmetic" and move on.
11. As an implement Agent, I want to write one line per difference (part and property) in a `fail` note, so that gx can match approvals to differences.
12. As a ticket writer, I want to approve a known difference before the build by citing a closed map ticket or a spec heading that gx resolves, so that a decision that already exists does not need a question.
13. As a Person, I want that before-the-build command refused while the target ticket has a live run, so that the Agent building the ticket cannot approve its own differences.
14. As a Person, I want to approve a difference by answering a `gx tickets ask` question that names the difference, so that I decide kept differences myself.
15. As a Person, I want only answers from the web UI or the TUI to count as approvals, so that an Agent cannot answer its own question from the CLI.
16. As a Person, I want a "no" answer to approve nothing and a repeat question for the same difference to be refused, so that the Agent fixes the difference instead of asking again.
17. As a Person, I want each approval backed by a log event as well as a line in the ticket, so that a hand-written line alone does not pass the finish check.
18. As an implement Agent that runs out of budget with unsettled states, I want `gx tickets add --parent` to copy those states, with their fresh part results and approvals, into the child's `## Mock check`, so that the child knows what to check without free text and does not re-shoot or re-ask what is settled.
19. As an implement Agent that forks several children, I want to say which child does not take the states, so that the states go to the child that builds their parts.
20. As an implement Agent, I want the original's finish check to count copied states as handed over, so that the fork is a legal way to finish.
21. As a Person, I want a fork link to count as progress only when it settled at least one inherited state, so that a chain of "moved to the next child" ends.
22. As an implement Agent, I want one no-progress retry when the fork body has a non-empty `## Recovery plan`, so that a first failed link does not stop the ticket.
23. As a Person, I want a second no-progress link in a row refused, with the Agent told to hand the states to the mock review with a note, so that I see the screen there and no chain question stops the build.
24. As an implement Agent, I want to hand an unreachable state to a named later open ticket with one command, so that I do not finish with it `unchecked`.
25. As a Person, I want the hand-over refused unless the target is an open implement ticket, blocked by the original, in the same epic, not over 4 states, and not already listing the state, so that a state cannot be parked on a ticket that will not run it or that the Slice verify cannot see.
26. As an implement Agent, I want a refused hand-over to lead to a fork child and then to the mock review, so that no refusal ends in an unchecked finish.
27. As a ticket planner, I want gx-to-tickets to list a state only in the ticket that makes it reachable, with fixture or seed work in that ticket or one that blocks it, so that unreachable states are rare.
28. As an implement Agent, I want the 90K context note to say how many mock states are unsettled and that they are not finishing steps, so that I fork before I run out.
29. As a Person, I want the Slice verify refused a clean finish while a Mock row is not `pass` or an approved `fail`, so that no Slice merges with an unchecked look.
30. As a verify Agent, I want to record each Mock row part by part with the same command the implement tickets use, so that there is one record kind.
31. As a Person, I want a Mock row to be `pass` only when every allowed mock part is `pass` or an approved `fail`, so that one good part does not hide a bad one.
32. As a verify Agent, I want the record command to write the row's `## Results` line and `## Verified` entry when the row's last part is recorded, and rewrite them on a re-record, so that the collect table and the old unit check keep working without hand edits.
33. As a collect Agent, I want the gate to read the fresh results of my verify part tickets and my own, and to re-shoot only stale or missing rows, so that a clean Slice does not cost a full re-check.
34. As a verify Agent that cannot reach a state, I want to open a fix ticket whose `## Mock check` makes it reachable, so that the round goes on and the row stays unsettled until a ticket passes it.
35. As a Person, I want a round that opened any child ticket to skip the Mock gate for that round, so that the gate runs on the clean round only.
36. As a verify Agent, I want `gx tickets verified add` to refuse a Mock row and say which command to use, so that I cannot record a row the gate ignores.
37. As a Person, I want a project without `testutil/gxfixture` in its repo to be exempt, decided on the project and not on a ticket's working copy, so that the gate does not block work it cannot check and an Agent cannot exempt itself by deleting the directory.
38. As an implement Agent, I want a mock file that is missing or has no content, or a whole screen that is not in the mock, to go to the Person with one question, and a part the mock cannot show to wait for the mock review, so that I do not drop the unit myself.
39. As a Person, I want my answer to such a question or review entry to fix the mock or the build, or remove the unit, so that only I can drop a unit.
40. As a ticket writer, I want a part name checked against the mock file, state and part it is written for, so that a part name that only exists in another state or file is caught when the ticket is written.
41. As an implement Agent, I want the record command to use the same per-state part check, so that tickets written before the change are caught too.
42. As an implement Agent checking a terminal mock, I want a `--terminal` flag that skips the web build check and binds the result to the whole tree, so that a TUI mock can be settled.
43. As a Person, I want a commitless finish gated as well, and a finish that the Agent reports as premise-rejected (an explicit field on the finish report) to send its unsettled states to me in one question that removes the units or names a target ticket, so that a ticket with no commits cannot skip its mock states, a rejected premise does not leave a fork child to check them, and a commitless finish without that field forks like any other ticket.
44. As a Person, I want every ticket and Slice that is not finished gated in full, with no cutoff date, so that old and new work follow one rule.
45. As a Person, I want `done` tickets and merged Slices left alone, so that nothing shipped is reopened.
46. As an Agent, I want the skill text to explain how to settle a state with the new commands instead of ordering me not to finish, so that the text matches what gx enforces.
47. As a maintainer, I want the tests that pin the changed skill wording to change in the same commit, so that the build stays green.
48. As a Person, I want the approvals of a state, with their log events, to move with the state when it is copied to a fork child or handed over, so that the child does not ask me again for a difference I already approved and cannot use the refused before-the-build command.
49. As a Person, I want every pause path of this gate (the mock review, the Slice Mock gate, the missing-mock question and the premise-rejected question) to end on a web control, with my answer deciding what is unlocked, so that no state is stuck and no pause needs the TUI or a CLI command.

## Implementation Decisions

### Result record

- A new verb, `gx tickets mock add <addr> --mock <file> --state <s> --width <w> --part <p> --verdict pass|fail|unchecked`, records one result. A `pass` takes two PNGs (`--png` twice: the mock shot and the built shot). A `fail` takes a note with one line per named difference, each a part and a property (for example `stop-pill height`). An `unchecked` takes a reason.
- The verb runs the checks of the mock check package inside the command: both PNGs decode and are not blank, the part is one the mock's own section holds for that state (see the next block), and the web build is newer than the web sources. The selectors are derived from `--state` and `--part`, so the Agent writes none and both sides name the same part. The look-report form of a `pass` is never accepted.
- The verb refuses a mock, state, width or part that the ticket's `## Mock check` does not list.
- The unit is one mock, state, width and part. A second call for the unit replaces the first.
- Results live in a `## Mock results` section that only gx writes, with lines shaped like the `## Verified` lines. The finish check reads only this section. Free text in a summary or in `## Spec deviations` is never read as a result.
- Binding: a result stores the git tree id of the web source tree, taken from the worktree with uncommitted files counted (the way the tree id for `gx check` is built). It also stores the content hash of the mock file it names. A later change in that tree, or in the mock file, makes the result stale, and the finish check treats it as unrecorded. A change outside the tree does not. A web test file does not bind a result: it is left out of the web source tree id and of the stale web build check. It is a file under the web source folder whose name contains `.test.` or `.testutil.`, ends with `TestKit` before the extension, or is `test-setup.ts`. This is why a Person's fix to a broken mock (below) forces a re-shot.
- `--terminal` marks a terminal mock: no web build check, the result binds to the whole tree, and a `pass` needs the two PNGs of the rendered frame.
- A `fail` note that cites a difference the Agent did not list cannot be seen by gx. The reviewer and the Slice verify still read the screenshots.

### Part names per mock, state and part

- A part is checked against the part names inside the state element (the element that carries the state attribute) of its own mock file and state, not against the union of the files the section names. A part outside every state element belongs to no state and is refused.
- The per-state line, `<mock file>, <state>, <width>, parts: <parts>`, becomes the form that carries parts. The writer skills and the draft form change to it. The old two-line form (`States:` and `Parts this ticket builds:`) stays readable but is tightened: a part must be in the section of at least one listed state.
- The same lookup runs at ticket add, in the plan checks, in project validation (not for done tickets) and inside the record verb. The pinned test that expects the union flips to expect a miss.
- Real defect pair: see Verification, "Defect pair".

### Settled and unsettled

- A state is settled when each of its listed parts has a fresh `pass`, a fresh `fail` whose every named difference has an approval (on a web mock any fresh `fail` counts), or a fresh `unchecked` marked as a part the mock cannot show; or when it is copied to a fork child, or handed to another ticket or to the mock review (below). Everything else is unsettled, every other `unchecked` included.
- The implement finish check runs in the existing finish guard for `gx tickets set --iteration-status finished`. It runs before the guard's early return for a branch with no commits, so a commitless or premise-rejected finish is gated too. The refusal is a plain error that writes nothing, like the other finish guard refusals. It lists each unsettled state with the reason (no result, stale, unapproved difference) and the exact command to run.
- Fix, approve, fork, hand over, or have the Person remove the unit: these are the only exits. There is no "accepted as unchecked".
- A premise-rejected finish built nothing, so a fork child would inherit states for a rejected premise. The Agent reports it with an explicit field on the finish report (for example `--premise-rejected "<reason>"`; the implementer names it). The finish check reads that field and never the summary text. With the field, the refusal for unsettled states tells the Agent to ask the Person in one question (through `gx tickets ask`) that removes the units or names a target ticket. A commitless finish without the field forks like any other ticket. The removal path is the one of the wrong-mock question below, with the same answer rules, and a named target goes through `mock hand-over` (see Hand-over).
- gx cannot recover from the premise-rejected question alone, because only the Person can drop a unit or choose a target. The pause ends on a web control: the answer on the question card.

### Approvals

- A kept difference needs a line in a `## Mock approvals` section that only gx writes, one line per named difference.
- Before the build: a server verb adds the line with a citation. The citation must be a closed map ticket address or a spec file and heading that gx resolves. gx checks that the target exists, not what it says. The verb refuses while the target ticket has a tracked run, and also when the caller's native session id matches a tracked run or a tracked ticket's session ids (this also stops an implement session of ticket A approving for ticket B). When the caller id cannot be read, that is "cannot tell", not "safe". The verb writes a provenance log event.
- During the build: the question block gets an optional key that names one difference, set by a flag on `gx tickets ask`. The ask verb refuses a key that is not a named difference of the ticket's `fail`, and refuses a second ask for a difference already answered "no". An approve verb reads the question by its sequence number and requires an answer that is not "huh", with an approving choice (`yes`, or a fixed approve option id; a note-only answer does not count), from the web UI or the TUI (a CLI answer never counts), not yet used for another line. It writes the line and a provenance log event. Typed refusals: no matching answer, answer is not an approval, question has no difference, already used.
- The finish check requires both the line and its log event. This stops honest mistakes, not an Agent that edits files by hand; the spec says so.
- A Person's "no" writes nothing. The Agent fixes the difference or hands it to a fork child.
- The Agent never approves a difference. "Cosmetic" and "not fixed" are not approvals.

### Fork children

- `gx tickets add --parent <original>` copies every state of the original that is unsettled into the child's `## Mock check`, to the first child added without `--no-mock-check`. A state that is only partly settled (some mock parts `pass`, some not) is copied whole, with its fresh part results: those results stay fresh in the child only while the tree id and the mock file hash still match, and a stale one is re-shot. The state's `## Mock approvals` lines are copied with it, and the copy writes a new kind of log event in the child's log that names the source ticket and the source event. The child's finish check accepts a copied line when the source event exists, so the child does not need the refused before-the-build verb or a second question. A copy line written by hand with no copy event is refused, like any approval line with no event. The "not yet used for another line" rule applies to the source question, so a copied approval cannot be used a second time. The original's finish check counts the copied states as handed over. A fork child therefore always has its states in a form gx reads.
- Progress: a link makes progress when it settled at least one mock state it inherited from its parent (a checked state, or a state handed to a named open ticket). gx checks this at the fork add, the only point where states move to a child. The first link of a chain may always fork.
- The add refuses a body whose `## Mock check` lists a state that its parent handed to the mock review.
- First no-progress link: the add is allowed once when the fork body has a non-empty `## Recovery plan` section (why the parent settled nothing, what the child does first). gx checks presence only. A missing or empty section refuses the add, and a refused add creates nothing.
- Second no-progress link in a row: gx refuses the add, and the refusal names `gx tickets mock hand-over <from> mock-review --note "<text>"` (see Hand-over). After the hand-over the same add works, and the child starts with no mock states. There is no chain question: `gx tickets ask` refuses a question block with `fork: chain`. A chain question already in a ticket's log stays readable.
- Nothing pauses on the way. The Person sees the screen in the mock review when it does not match or does not open.
- There is no cap on chain length: every link that keeps mock states must settle one.

### Hand-over

- `gx tickets mock hand-over <from> <to> --mock <file> --state <s>` moves a whole state, with all its widths and parts, into the `## Mock check` of `<to>`, with the state's fresh part results and its `## Mock approvals` lines, each with a copy log event that names the source ticket and event (as in a fork copy). gx writes a `handed to <to>` line into the original's `## Mock results`, and the original counts the state as settled.
- It accepts only a target that is an `implement` ticket (a verify ticket is refused, because its states are read by the Slice gate and not by an implement finish check), `open`, blocked by the original (directly or through other tickets) and in the same epic as the original (a Slice is an epic). A target in another epic is refused, because the Slice verify takes its allowed mock parts from the Slice's own implement tickets and could not see the state. When the edge is missing, the refusal names it. It refuses when the target would list more than 4 states, when the state is already settled in the original or already listed in the target, and when `<from>` is a verify ticket.
- A refusal leads to a fork child, then to the progress rule. It never ends in an unchecked finish.
- When a Person's answer names a target ticket, the Agent runs `gx tickets mock hand-over` with that target, and every refusal above still applies. The question offers only targets that pass these checks, and a refused target goes back to the Person with the refusal text.
- `gx tickets mock hand-over <from> mock-review --note "<text>"` hands every unsettled state of `<from>` to the mock review at once. It takes no `--mock` and no `--state`. The note is required and not blank, and no line of it may start with `## `. It says what blocks the screen and how to reach it: the fixture scenario, the clicks, and what the fixture or the build lacks.
- gx allows this form only for the second follow-on in a row that checked none of the states it inherited: `## Fork progress` counts at least one no-progress link and no inherited state is settled. Before that, the refusal names the two normal ways: check the state, or fork. gx also refuses a verify ticket as `<from>` and a ticket with nothing left to hand over. A refusal writes nothing.
- gx writes a `handed to mock-review` line per state in `## Mock results`, so the state counts as settled, and writes the note under `## Notes for the mock review`. The ticket keeps its `## Mock check` lines. Terminal screens follow the same path.
- Verify tickets run before the mock review. On a verify ticket, `gx tickets mock check` names each handed state, does not run it and does not count it as an error.

### Unreachable states and planning

- gx-to-tickets lists a state only in the ticket that builds what makes it visible. Fixture scenario, seed data and wiring go in that ticket or a ticket that blocks it. The cap of 4 states per implement ticket and 14000 tokens per state stay, and the cap also bounds a ticket that receives a hand-over.
- A ticket that finds a state unreachable makes it reachable (forking when the budget runs out) or hands it over. A state on the fixture-unrenderable list is never in `## Mock check`.
- A state with no open ticket to take it keeps the original unfinished. There is no direct-render harness.

### Mock that is wrong or missing, and projects without a fixture

- A project whose repo directory (the trunk checkout the project file names) has no `testutil/gxfixture` is exempt: the record verb refuses with "no gx fixture", and the finish check and the Slice gate skip the mock states of that ticket. The test reads the project's trunk tree and never the ticket's working copy, so an uncommitted delete in a worktree does not exempt a ticket. The Agent still follows the existing no-fixture text and reports each state as skipped. Mock check support for projects without the fixture is a separate Design (`mock-check-non-gx`) and not part of this spec.
- While building, an Agent asks a mock question only about: removing an approved part (`unit:` key), a mock file that is missing or has no content, a whole screen that is not in the mock, and a terminal difference. A finish that rests on a rejected premise also still asks.
- A part the mock cannot show (the stored mock lacks it, hides it or shows it twice) is not one of these. The Agent asks nothing and does not edit the stored mock. The result stays recorded, the finish check accepts it, and the mock review settles it with two answers: "Keep the build" (gx stops checking the part) and "Fix the build", which needs a note that says what to change. For a terminal mock the Agent records it with `gx tickets mock add --terminal --unshowable` and files one follow-up that names the mock file, state and part.
- A missing mock file, a mock file with no content, or a state that is not in the mock settles nothing and a fork child cannot fix it. The Agent asks the Person with `gx tickets ask`, naming the file or state. The Person fixes the mock (the Agent re-runs the check, and the old results are stale because the mock file changed) or the Person's answer removes the unit from `## Mock check`. The removal uses the same Person-only answer path as the approval: a question key that names the unit (the implementer picks its name), and a verb that applies an approving answer from the web UI or the TUI. The ticket stays unfinished until the Person answers. gx cannot recover alone, because only the Person can fix a mock or remove a unit. The pause ends on a web control: the Person's answer on the question card.

### Slice verify gate

- Where: the server's finish check of a collect or lone verify ticket, next to the existing check of unchecked stories units. It reads `## Mock results`.
- A clean round is one where no non-cancelled ticket has the finishing ticket as its parent. The Mock gate runs only on a clean round. gx refuses the finish if any Mock row is neither `pass` nor a `fail` whose every difference has an approval. It resends the ticket back to settle the row, with the same block cap as the stories check, and an iteration-error pause after the cap. The block message tells the Agent to run `gx tickets ask` for each unapproved `fail` in any round (not only at the round cap), so the Person decides on a question card. gx cannot recover alone: a row stays unsettled until a fix ticket passes it or the Person approves a difference or removes a unit. The Person approves or removes on that question card, a web control, and Retry and Start over stay as the plain ways out of an iteration-error pause.
- Where an approval for a verify row lives: in `## Mock approvals` of the ticket that recorded the `fail` row. Each verify ticket records its own rows, so for a row of the collect ticket it is the collect ticket. The gate reads approvals from the same tickets it reads results from (the collect ticket and its verify part tickets).
- Removal on a verify ticket: the Person's answer removes the unit from the `## Mock check` of the implement ticket that lists it. When that removes the last listed mock part of a row, the row has no allowed mock parts and gx drops it from the gate, with a line that names the removal. Nothing else is dropped, and a row is never `pass` with nothing recorded.
- Records: verify tickets record Mock rows with `gx tickets mock add`, never with the old verified verb. The allowed mock parts of a row are the mock parts that the Slice's own implement tickets list in their `## Mock check` for that mock and state. A row is `pass` only when every allowed mock part is `pass` or an approved `fail`. The command writes the row's `## Results` line (`- Mock <mock path> <state> <width>: <verdict>, <note>`) and its `## Verified` entry at HEAD when the row's last part is recorded, and rewrites both on a re-record. The Agent never writes those lines by hand.
- The gate reads the fresh results of the collect ticket and of its verify part tickets, fresh meaning the current tree id and the current mock file hash. The collect ticket re-shoots only stale or missing rows. An implement ticket's result never settles a verify row.
- A state a verify ticket cannot reach gets a fix ticket whose `## Mock check` makes it reachable, never an accepted `unchecked`. At the round cap the existing "ask the Person" step applies.
- `gx tickets verified add` refuses a `Mock states:` unit and `--mock-label`, with a message that names `mock add`. See "Readers of the old name" in the code areas.

### 90K note

- The 90K context note keeps its threshold. When the ticket has unsettled mock states, gx adds one line with how many remain and that they are not finishing steps. The count is the listed states minus the fresh results. It is text only. The hook finds the ticket from the working folder of the tool call: its current branch is an iteration branch whose name gives the epic and the ticket id, and the project comes from the folder. Loop agents have no session variable, so this is the only lookup. When the hook cannot find or read the ticket (a detached head, a folder outside the worktree), the note stays as it is today. The smart-zone interrupt is unchanged. No budget is reserved up front: one unsettled state is about 14K, so the existing 10K allowance already forces the fork.

### In-flight work

- No grandfathering, no cutoff date, no marker in tickets. Every ticket that is not `done` and has a `## Mock check` is gated at `finished`, and every Slice in verify is gated in full. A claimed ticket with old skill text is refused at finish, and the refusal names the command to run. `done` tickets and merged Slices are never reopened.

### Compatibility and migration

No migration step is needed, because each change is additive and an absent value means empty:

- `## Mock results`, `## Mock approvals` and `## Recovery plan` are new sections. A ticket without one reads as no results, no approvals and no plan, which is the truth for every existing ticket. Older gx readers skip an unknown section.
- The new log event kind for a copied approval is additive: a log with none has no copied approvals, and an old gx never reads it.
- The `--premise-rejected` field (or the name the implementer picks) is a new optional flag of the finish report: absent means not rejected, which is the behaviour of every existing report.
- The optional question keys (difference, unit to remove) are absent on every existing question. The question block is read strictly, so a gx version that does not know the key would refuse such a question: the server and the CLI ship together, so no mixed version runs.
- The child marker that records a fork child's inherited states is absent on existing tickets, so an old child is treated as the first link of a chain, which may always fork.
- The per-state `parts:` line is a new form next to the old two-line form, which stays readable. `validate` (not run on `done` tickets) applies the tightened rule to the old form: a part named in no listed state's section is reported as a miss, and every other old-form ticket passes unchanged. The 8 open tickets with a `## Mock check` are in this case. A ticket with a miss is repaired by editing its body, and no automatic rewrite is done. This is correct, because such a part name could not be checked before.
- `gx tickets verified add` refuses Mock rows from now on. Mock rows recorded earlier by the old verb stay in `## Results` and `## Verified`, unchanged and never read by the gate. A Slice in verify records its rows again with `mock add`, as the in-flight rule says.

### Skill text

- The skill text is rewritten to match: most lines change from "you must not report finished" to "gx refuses finished; this is how you settle a state". The guidance for the new commands stays: flags, a PNG pair for a `pass`, a note line per difference for a `fail`, one call per mock, state, width and part, record again after a web edit. The fork rule gains the copied states, `--no-mock-check`, the progress rule, the `## Recovery plan` and the hand-over to the mock review before a second no-progress link. The "Premise rejected" steps tell the Agent to report the finish with the explicit premise-rejected field, and the gate block message tells it to run `gx tickets ask` for each unapproved `fail`. The old `unchecked` exits and "a kept difference goes under `## Spec deviations`" are removed for mock states. Rules gx cannot enforce stay: unwritten tests and e2e flows, reading the mock styling, having read the PNGs, never asking whether you may skip the check, and the 10K allowance.
- The skill-text tests that pin the changed wording change in the same commit.

## Testing Decisions

- A good test checks external behaviour: what a command prints or refuses, what a ticket file holds after it, and whether the finish is accepted. It does not check helper functions or internal markers.
- Seams, highest first:
  1. The finish refusal and acceptance of `gx tickets set --iteration-status finished` on a ticket file with a real worktree: this one seam covers stories 6 to 10, 18 to 20, 37, 43 to 45 and 48. It is the existing seam of the finish guard tests.
  2. The `gx tickets mock` verbs (add, hand-over, approve) and `gx tickets add --parent` against a temporary ticket store: covers the record, the checks, the refusals and the fork copy and progress rules.
  3. The server finish of a collect or lone verify ticket (the settle step of the iteration loop) with the existing fake runner and agent: covers the Slice gate, the block cap and the pause.
  4. The ticket body checks (add, plan check, validate) over stored mock HTML: covers the per-state part lookup.
  5. The skill text tests: they pin the new wording.
  The hook note is tested through its existing payload-in, text-out seam.
- Prior art: the finish guard tests, the finish block tests of the iteration loop, the verified add tests, the mock miss name tests, the mock check package tests, the question and answer tests of the ticket operations, and the skill text rule tests.
- Each new test runs under the process cap script, and Go tests follow the repo's Go test rules (readiness waits, no real sleeps).
- The tests use real mock HTML files from a temporary directory, never a saved snapshot of a ticket.

## New e2e flows

New e2e flows: 0

The change adds no web page or flow. The CLI, the server finish check and the skill text are covered by Go tests, which are faster and cover the refusal text exactly.

## Verification

Defect pairs for the gates and the part-name check (real past defects). Each artifact is a Go test fixture: ticket bodies as markdown plus real mock HTML files in a temporary directory, loaded in the same Go process.

- Part-name defect (`unified-composer-impl-4/37d`). Defective body, `## Mock check`: `- Mock file: <dir>/03-image-review.html`, `- States: queued-read-only at 370px; also <dir>/07-state-changes.html held-queue-not-ready at 370px`, `- Parts this ticket builds: queued-strip, image-badge`, `- Fixture scenario: composer-states`. The file `03-image-review.html` has no `queued-strip` (it calls the part `queued-message`), and `07-state-changes.html` has `queued-strip`. Fixed body: the same lines with `queued-message` in place of `queued-strip`, and, in the per-state form, `<dir>/03-image-review.html, queued-read-only, 370px, parts: queued-message, image-badge`. Expected: the defective body reports a miss that names `queued-strip`, the state `queued-read-only` and the file `03-image-review.html`; the fixed body is clean.
- Slice verify defect (impl-3 last collect, `unified-composer-impl-3/24m26`, which merged): a collect ticket whose 12 Mock rows are 2 `pass`, 9 `fail` with no approvals and 1 `unchecked`, no child ticket, reporting `finished`. Fixed side: the same ticket with all 12 rows `pass` (fresh, from the Slice's allowed mock parts). Expected: the defective ticket is refused with a message that names the 10 unsettled rows and `mock add`; the fixed ticket is accepted.
- Fork progress defect (`unified-composer-impl-4/02`, `02a`, `02a1`): `02` forks `02a`, which recorded no mock result (flows only) and forks `02a1` with a body that has no `## Recovery plan`. Fixed side: the same chain where `02a` first records a `pass` for the inherited state `card-failed`. Expected: the add of `02a1` from the defective `02a` is refused, creates nothing, and names `## Recovery plan`; with a non-empty plan it is accepted once; the add from the fixed `02a` is accepted with no plan. A second no-progress link after the retry is refused with the hand-over command.
- Kept-difference defect: `unified-composer-impl-4/02a1` listed `Stop pill fill` and three other differences as "Not fixed (cosmetic)" and finished. Runnable artifact: a ticket body with a `fail` result of 5 named differences and a `## Mock approvals` section, in a temporary ticket store. Expected: with one approval (the 36 px Stop pill, backed by ticket 02's decision) and four without, the finish is refused and lists the four; with all five approved (each with its log event), the finish is accepted.

The checks below run against a temporary gx server or a temporary ticket store. Where a story needs the Slice verify, the check uses a fake agent that reports `finished` and a verify ticket with Mock states lines.

Record and checks (stories 1 to 7, 42)
- Flows: none (no UI).
- CLI: `gx tickets mock add <addr> --mock <file> --state <s> --width <w> --part <p> --verdict pass --png <a> --png <b>` with real PNGs and a fresh build exits 0 and writes one `## Mock results` line. Repeating it replaces the line. A part, state, width or mock the ticket does not list exits 1 and names the list. A blank, missing or undecodable PNG exits 1. A `--part` that the mock's section for `--state` does not hold exits 1 and names the parts it holds, so a `pass` cannot rest on a part the mock lacks. A stale web build exits 1 and names the rebuild command. After a web source edit, or after the mock file is edited, the result is stale and `finished` is refused with the command to run. With `--terminal`, a stale web build does not refuse and the result is stale after any tree change.
- Free text: a ticket whose newest iteration summary says "Mock check not run" and whose `## Spec deviations` says "<state>: pass" has no `## Mock results` line, and `gx tickets set <addr> --iteration-status finished` exits 1 and lists the state.
- New scenarios: Go tests for each refusal.

Finish refusal (stories 8, 9, 10, 11, 43, 44, 45)
- Flows: none.
- CLI: `gx tickets set <addr> --iteration-status finished` on a ticket with a `## Mock check` and no result exits 1, lists each unsettled state and the command, and writes nothing. The same with only an `unchecked`, a stale `pass`, or a `fail` with an unapproved difference exits 1. The same on a commitless finish exits 1. With every state `pass` it exits 0. A finish with the premise-rejected field and unsettled states exits 1 and tells the Agent to ask the Person in one question that removes the units or names a target; the same commitless finish without the field exits 1 and gives the fork advice, and a "Premise rejected" Red-first reason in the summary does not change that. A claimed ticket that has no results is refused with the exact command.
- Fail note: `mock add --verdict fail` with an empty note, or a note line that names no part and property, exits 1. A note of two lines (`stop-pill height: ...`, `chevron icon: ...`) records two named differences, and `gx tickets ask --difference 'stop-pill height'` is accepted for it while `--difference 'card radius'` exits 1.
- Done tickets: `gx tickets validate` and the finish guard skip a `done` ticket that has a `## Mock check` and no `## Mock results`: no error, no output about it.
- New scenarios: finish guard tests with and without commits, and a validate test over a done ticket.

Approvals (stories 12 to 17, 48)
- Flows: none.
- CLI and server: the before-the-build approve verb with a citation to an existing closed map ticket exits 0 while the target has no tracked run, and exits 1 while it has one. A citation that does not resolve exits 1. The caller's native session id equal to the id of a tracked run of another ticket exits 1 for the approve verb on this ticket. A caller whose session id cannot be read, on a target with no tracked run, is not refused by that check alone, and the refusal text of the other cases says that an unreadable id means "cannot tell". `gx tickets ask` with a difference key that is not in the `fail` exits 1. A question answered "yes" from the web origin lets the approve verb write a line and a log event. The same answer from the CLI origin exits 1. A "no" answer writes nothing and a second ask for the same difference exits 1. Using one answer twice exits 1. A hand-written line with no log event does not pass the finish check.
- Approvals that move: after `gx tickets add --parent` or `mock hand-over` of a state with an approved difference, the child's (or target's) `## Mock approvals` holds the line and a copy log event that names the source ticket and event, the child's finish is accepted with no new question, and the before-the-build verb is not needed. A copy line written by hand with no copy event is refused at the child's finish, and so is a copy event whose source event does not exist. The source answer cannot back a second line.
- New scenarios: server tests for the tracked-run, caller-id and origin refusals.

Fork copy and progress (stories 18 to 23, 49)
- Flows: none.
- CLI: `gx tickets add <epic> --parent <original> ...` copies the original's unsettled states into the child's `## Mock check`, and the original's finish passes. A state with 2 of 3 mock parts `pass` is copied whole, with the 2 fresh part results; after a web source edit those 2 results are stale in the child. With `--no-mock-check`, the first child does not take them and the next child does. A child whose parent settled nothing and a body with no `## Recovery plan` is refused and nothing is created. With a non-empty plan the add is allowed once. A second no-progress link in a row is refused with an error that names the hand-over to the mock review, and no question or pause is written by the add itself.
- Hand-over to the review: after `gx tickets mock hand-over <from> mock-review --note "<text>"` the same add is accepted, and the child has no mock states. A blank note, a first link and a verify ticket are refused.
- Web exit: each of the three question pause paths (the Slice Mock gate question, the missing-mock question, the premise-rejected question) is listed in the web UI as a question card whose answer ends it. For the Slice gate the block message tells the Agent to run `gx tickets ask` for an unapproved `fail` in round 1, and the Person's approval on that card is stored in `## Mock approvals` of the ticket that recorded the `fail` row (the collect ticket for its own row); the check does not use Retry. The check is a server test of the card state for each path, and no step needs a CLI command from the Person.
- New scenarios: chain tests of three links, a chain test of the hand-over to the review.

Hand-over and planning (stories 24 to 27)
- Flows: none.
- CLI: `gx tickets mock hand-over <from> <to> --mock <file> --state <s>` on an open implement ticket in the same epic, blocked by the original, exits 0, adds the state to the target and writes a `handed to` line in the original. When the Person's answer names that ticket, the same command with it exits 0; when the answer names a ticket in another epic, a ticket not blocked by the original or a full ticket, the command exits 1 with the refusal and the question goes back to the Person. A target that is a verify ticket, claimed, paused, done, not blocked by the original, in another epic, already listing the state, or that would hold 5 states exits 1. A verify ticket as `<from>` exits 1. A state already settled exits 1. After a refused hand-over the original's finish is still refused and lists the state; after `gx tickets add --parent` copies the state to a child the original's finish is accepted, and after two no-progress links the add is refused with the instruction to ask. The "list a state only in the ticket that makes it reachable" rule is skill text for the planner, with no code check.
- New scenarios: hand-over refusal tests and a refusal-to-fork test.

90K note (story 28)
- Flows: none.
- CLI: the context note hook with a payload above 90K for a ticket with 2 unsettled states prints the usual note plus one line with `2`; with none unsettled it prints the usual note; with an unreadable ticket it prints the usual note.
- New scenarios: hook tests.

Slice verify (stories 29 to 36)
- Flows: none.
- CLI and server: a collect ticket that reports `finished` with a Mock row `unchecked`, stale, or `fail` without approvals, and no child tickets, is sent back with a message that names `mock add`. After the block cap it errors into an iteration-error pause. With a child ticket whose parent is the collect ticket, the gate does not run. With every mock part of a row `pass` the row's `## Results` line and `## Verified` entry exist after the last part is recorded, and are rewritten on a re-record. With one of 3 mock parts `fail` and unapproved, the row is not `pass` and the finish is refused. On a verify ticket `mock add` refuses a part that no implement ticket of the Slice lists for that mock and state. `gx tickets verified add --unit 'Mock states: <name>'` and `--mock-label` exit 1 and name `mock add`. An implement ticket's result does not settle a verify row.
- Part results: a collect ticket whose verify part ticket holds a fresh `pass` for a row (same tree id and mock file hash) is accepted with no re-shot of that row. After a web source edit that result is stale, the finish is refused for that row only, and the collect ticket's own `mock add` for that row settles it.
- Removed unit: after the Person removes the last unit that lists a mock part of a row, the row is dropped from the gate, the finish is accepted for that row, and the collect ticket holds a line that names the removal; a row with other listed mock parts is not dropped. A row is never `pass` with nothing recorded.
- Approval of a verify row: an approved difference on the collect ticket's own `fail` row, in the collect ticket's `## Mock approvals`, settles it; an approval stored in the implement ticket does not.
- Unreachable row: while a row is unsettled and no child ticket exists, the gate keeps refusing the clean round, so the round cannot end on that row. The instruction to open a fix ticket whose `## Mock check` makes the state reachable is skill text, pinned by a skill text test.
- New scenarios: verify settle tests with Mock rows.

Exemption and wrong mocks (stories 37 to 39)
- Flows: none.
- CLI: in a project whose trunk tree has no `testutil/gxfixture`, `mock add` exits 1 with "no gx fixture" and `finished` is accepted for the mock states. In a project whose trunk tree has it, deleting the directory in the ticket's worktree (uncommitted) does not exempt the ticket. A state missing from the mock file leaves the ticket unfinished until the Person's web answer removes the unit; the same answer from the CLI origin does not. After the Person fixes the mock file, an earlier `pass` for that mock is stale.
- New scenarios: tests for the unit removal path and for the trunk-tree exemption.

Part names (stories 40, 41)
- Flows: none.
- CLI: `gx tickets add` with the defective 37d body (see Defect pairs: parts `queued-strip, image-badge` for `queued-read-only` of `03-image-review.html`) is refused, and the miss names `queued-strip`, `queued-read-only` and `03-image-review.html`. With the part `queued-message` it is accepted. A part that exists only in a state the ticket does not list is refused. For an old-form ticket, `gx tickets validate` reports a miss only for a part named in no listed state's section. The record verb refuses a `--part` that the mock's section for `--state` does not hold, also for a ticket written before the change.
- New scenarios: parser tests over every stored mock, run on a temporary copy of the mock files.

Skill text (stories 46, 47)
- Flows: none.
- CLI: the skill text tests pass with the new wording, and no skill text still says that an `unchecked` mock state is accepted or that a kept mock difference goes under `## Spec deviations`.
- New scenarios: updated pinned phrases in the rule tests.

## Out of Scope

- Fixing the composer and working card to match the mocks, and the full mock-vs-app audit (handled by the source chat).
- A code gate for unwritten tests and e2e flows: gx cannot count them reliably. They keep the `gx check` guard and the skill text.
- Mock check support for projects without `testutil/gxfixture` (its own Design, `mock-check-non-gx`). This spec only exempts them.
- A reserve of context budget for the mock check in the fork trigger, and a change to the smart-zone interrupt.
- Reopening `done` tickets or merged Slices, a cutoff date, or a migration of existing tickets (none is needed, see "Compatibility and migration").
- A direct-render harness that shows a state without the fixture.
- Stopping an Agent that edits ticket files by hand. The log event raises the cost; it does not close the hole.

## Further Notes

- The survey counts come from the unified-composer research, rechecked against the ticket files: the 45 rows add up, but the labels rest on the agents' own text in some rows (for example, 4 rows of 3/24m18 are "split by decision" without a stated reason, and 4/15 is "moved" only by its fork child's `parent`).
- The survey behind this spec: 45 mock state rows, 2 passed; budget explains the 20 forks but not the 8 kept `fail` rows; 6 states were unreachable; 3 fixes were not re-shot by their own ticket (a later verify re-shot two of them); 4 fork children had no `## Mock check`.
- Implementer's choices: the names of the approve and unit-removal verbs, the question key names, the line grammar of a `fail` note and of a `## Mock results` line, and the form of the marker that records that a ticket is a mock-check child. They are internal names and forms, and the compatibility rules above hold for any form.
- The 4-state cap, 14000 tokens per state and the 10K allowance are unchanged.
