# Mock flow: problems found in the first epic

## Problem Statement

The first epic built on the new mock flow showed that the flow still costs the Person time and costs
Agents their context.

- An Agent that could not reach a screen asked the Person how to go on. The Person wants no mock
  question while building, except where only the Person can decide, such as removing an approved part.
- Differences the Person answered "Keep the build" came back in the next review round.
- A fix that changed only the words of a step title started a verify round that found nothing.
- A part the stored mock cannot show has one answer only, "Fix the build", and an approved removal
  holds for one ticket. The same part is asked about again.
- Mock work does not fit a ticket's context: the mock check prints the whole web build, the mock
  review reads every ticket's notes, and the verify ticket of a fix reads the spec.
- A split verify ticket runs every mock state of the epic, and a change to a web test file makes
  Mock results stale.

## Solution

gx asks nothing about a chain of follow-on tickets: the unchecked screens wait for the mock review
with a note from the build Agent. One "Keep the build" answer covers the same difference on every
screen, also for a part the mock cannot show. A fix of words only is a look change. Mock work reads
and prints less. A second Slice checks the logs of the next real epic with mock screens before the
other waiting epics run.

## User Stories

### Screens that leave a chain of follow-on tickets

1. As a Person, I want gx to ask me nothing when follow-on tickets check none of their mock screens,
   so that building does not wait for me.
2. As an implement Agent that is the second follow-on in a row with no checked screen, I want to hand
   my unchecked screens to the mock review with one command and a note, so that I can finish.
3. As an implement Agent, I want to hear about the hand-over before I write a child ticket, and in
   every refusal it resolves, so that I do not spend context on a ticket gx refuses.
4. As a Person, I want a screen handed to the mock review to stay out of the next child ticket, so
   that the chain ends.
5. As a Person, I want the mock review to open each handed screen and leave out the ones that match,
   so that I answer only real differences.
6. As a mock review Agent, I want the build Agent's note before I write groups, so that I can correct
   the clicks of a screen that opened wrong.
7. As a Person, I want to see the build Agent's note on a screen that did not open, so that I know
   what blocks it.
8. As an Agent that fixes a screen with a note, I want the fix ticket to hold the note, the error and
   the screen's parts, so that I can reach the screen without reading other tickets.
9. As a Person, I want a handed terminal screen to stay in the review until it has a pass, or a fail
   whose differences are all approved, so that it is not lost without a word.

### A part the mock cannot show

10. As a Person, I want "Keep the build" recommended for a part the mock cannot show, with pictures of
    the mock and the build, and "Fix the build" with a note, so that I can say the build is right or
    what to change.
11. As a Person, I want either answer to cover the part on every screen where the mock cannot show it,
    so that I am asked once.
12. As a Person, I want an approved removal of a part or screen to hold for every ticket of the epic,
    so that nothing asks me about it again.
13. As an implement Agent, I want to finish with a part the mock cannot show and ask nothing, so that
    the mock review settles it.
14. As an Agent, I want every message about such a part to say the same thing, and fix tickets that
    pass validation, so that I do not try to repair the mock by hand.

### Kept differences stay kept

15. As a Person, I want one "Keep the build" answer to cover the same difference on every screen of
    the epic, so that I answer it once.
16. As a Person, I want a changed line to show as one difference, so that the whole part's text does
    not come back as a second one.
17. As a Person, I want an added or missing element to be matched by what it says, so that keeping one
    button does not keep another one.
18. As a Person who answers the same difference "Keep the build" on one screen and "Fix the build" on
    another, I want each answer to hold for its own screen, so that gx does not overrule me.
19. As a Person, I want the stored mock of a screen covered by another screen's answer to show the
    kept build, so that later tickets build against the right picture.

### Wording fixes

20. As a Person, I want a fix after the mock review that changes only words to start no verify ticket,
    so that no verify round runs for a look change.

### Mock work fits in a ticket

21. As a mock review Agent, I want gx to print the open differences per screen with a short id that
    `gx tickets mock groups` accepts, so that I write no script over the review data.
22. As a mock review Agent, I want to read only the spec deviations and the hand-over notes, so that
    other tickets' summaries do not fill my context.
23. As the verify Agent of a fix, I want to judge the fix without reading the spec, so that I spend my
    context on the changed behaviour.
24. As an Agent that builds a hard screen, I want the spec and the tickets to say how to reach it
    before the build starts, so that I do not discover missing fixture work at the check.
25. As an Agent on a web mock ticket, I want the terminal mock steps in their own file, so that I do
    not read steps I never run.
26. As an Agent running a mock check or repair, I want the web build output in a log file and only the
    failing lines on screen, so that a check costs little context.
27. As a verify Agent on one part, I want the mock check to run only the states my part lists, so that
    other parts' states neither stop it nor fill my context.
28. As a verify Agent, I want a listed state that no ticket builds to be named while the others run,
    so that one bad line does not hide every result.
29. As an implement or verify Agent, I want a change to a web test file to leave Mock results fresh,
    so that I do not run the check again for nothing.

### The check on the next real epic

30. As a Person, I want a card that asks me to install gx with the fixes, queue
    `gx:follow-up-priority-impl` and answer when it has completed, so that the check runs on the right
    build.
31. As a Person, I want the check to read that epic's logs against four points, so that I know whether
    the fixes work.
32. As a Person, I want the check to say when it cannot judge yet, so that an early or wrong run is
    not read as a pass or a fail.
33. As a Person, I want `gx:better-prs-impl-2` and `gx:better-prs-impl-3` held until the check passes,
    so that I do not have to remember to keep them out of the queue.
34. As a Person, I want a failed point to make one design draft and ask me whether to release the held
    epics anyway, so that I decide with the facts in front of me.

## Implementation Decisions

### Hand-over to the mock review

- `gx tickets mock hand-over <from> mock-review --note "<text>"` hands every unsettled state of
  `<from>` to the mock review at once. `mock-review` is a fixed word in the place of the target
  ticket. This form takes no `--mock` and no `--state`. The form that names a ticket takes both.
- The note is required and not blank. It says what blocks the screen and how to reach it: the fixture
  scenario, the clicks, and what the fixture or the build lacks.
- gx allows it only when the ticket is the second follow-on in a row that checked none of the states
  it inherited: its `## Fork progress` counts at least one no-progress link and no inherited state is
  settled. Before that, the refusal names the two normal ways: check the state, or fork.
- gx refuses a verify ticket as `<from>`, and a ticket with nothing left to hand over. A refusal
  writes nothing.
- gx writes `- handed to mock-review | <file> | <state>` in `## Mock results`, so the state counts as
  settled, and writes the note under `## Notes for the mock review` of the same ticket. The ticket
  keeps its `## Mock check` lines.
- A terminal screen follows the same path. No sign outside the review page says that a screen waits
  for the review.
- Verify tickets run before the mock review. On a verify ticket, `gx tickets mock check` names each
  state handed to `mock-review`, does not run it and does not count it as an error. The verify skill
  says such a state is no finding and gets no fix ticket.

### Follow-on chain rule

- gx has no chain question. `gx tickets add --parent` refuses a second no-progress link, and the
  refusal names the hand-over command. After the hand-over the same add works, and the child starts
  with no mock states.
- The add refuses a body whose `## Mock check` lists a state that its parent handed to the review.
- The first no-progress link needs a `## Recovery plan` section in the child body.
- `gx tickets ask` refuses a question block with `fork: chain` and names the hand-over. A chain
  question already in a ticket's log stays readable.
- While building, an Agent asks a mock question only in these cases: removing an approved part
  (`unit:`), a mock file that is missing or has no content, a whole screen that is not in the mock, and
  a terminal difference. A finish that rests on a rejected premise also still asks. The skill texts
  that tell an Agent to ask name no other case.
- The hand-over is named before the step that creates a child in the two fork rules of the skills, in
  the implement mock check steps, in the "Mock questions" tracker rule, in the two gx messages that
  tell an Agent to fork (the fork guard prompt and the context note, one short sentence each), and in
  the finish refusal for a ticket that may use it.

### Handed screens in the mock review

- gx opens a handed screen as it opens every other screen.
- The mock review Agent reads the note first. A wrong or empty click list can open a page without the
  panel, which shows as differences. So the Agent compares the note with the result, corrects the
  clicks with `gx tickets mock clicks` and runs the check again before it writes groups.
- A screen that opens and matches never reaches the Person. A screen that differs shows its
  differences like any other.
- A screen that does not open is its own entry with "Fix the build" as the only answer. The entry
  shows "The build Agent's note: <note>" after gx's error. With several notes for one screen, the
  newest shows.
- A handed terminal screen leaves the review list only on a pass, or on a fail whose differences are
  all approved. An unchecked result or an unapproved fail keeps it.

### Fix ticket of a screen with a note

The fix ticket of a screen that did not open and has a note holds the note, the recorded error and the
screen's full part list. Its text says to make the screen reachable first (fixture, then clicks), then
to check it. It is an ordinary implement ticket, so the chain rule holds for it.

### Approved removals

- One shared reader says which listed parts and screens of an epic the Person removed. It reads the
  approved `unit:` answers in every ticket log of the epic (answered in the web UI or the TUI only),
  the "Keep the build" answers of the mock review, and its finished "Fix the build" answers with a
  note on a part the mock cannot show. There is no new store.
- A difference kept as "removed from the build" is also a removal. It removes the part only on
  screens where the build lacks it. A screen where the build still shows the part is checked. The mock
  update can take that part out of a mock while tickets still list it.
- A `unit: "<state> | <part>"` answer removes the part on that state only. Both kinds of removal hold
  for every ticket of the epic.
- The review list, the ticket checks, the finish check, the mock repair and the mock update all use
  this reader. Other tickets' `## Mock check` lines can stay as they are.
- A screen that never opens has no new button: the way out is the removal question `unit: "<state>"`.
  The reader drops that screen from the review and from every ticket's check.
- A screen whose listed parts are all removed is not checked, and the finish check counts it as
  settled.

### Keep the build for a part the mock cannot show

- A part the mock cannot show is one that the stored mock lacks, hides or shows twice.
- The entry shows the mock and build pictures of the screen, also when no listed part of the screen
  can be read from the mock. "Keep the build" works, and its line says "gx stops checking this part".
- "Keep the build" is recommended.
- "Fix the build" on such a part needs a note that says what to change. The note box then reads "Note
  (required): what should the build change?", and the row shows "Not answered" until the box has text.
  With a blank note the answer does not count, and the server refuses to finish the review. The fix ticket holds the note, and its acceptance criterion is that the note is done,
  not that a listed difference is gone. Its text asks for the note to be done, names each screen (mock
  file, state, width) and the part, and does not say that the Mock check proves the note. When no part
  is left to check, the ticket has no `## Mock check` section.
- Either answer is stored as a review answer that the shared reader treats as a removal, so gx does
  not check or list that part again. It covers the part on every screen of the epic where the mock
  cannot show it. A screen where the mock shows the part is still checked.
- With "Keep the build" on one screen and "Fix the build" on another, each answer holds only for its
  own screen.
- One entry per unshowable part holds all its screens and widths, with "Answer each screen" for mixed
  answers.
- "Keep the build" is off only on a screen that did not open, with the line that says why.
- Keyboard, focus and counts follow the review page's existing rules; this adds no view and no count.

### An unshowable part while building

- The Agent asks nothing about it. The result stays recorded, the finish check accepts it, and the
  mock review settles it.
- `gx tickets mock check` exits 0 when the only unchecked parts are ones the mock cannot show. A state
  that does not open exits 1.
- No message or skill text says to save the mock state again: not the review page, the group reason,
  the fix ticket text, nor the mock check skill texts.
- A fix ticket that gx writes does not list such a part in its `## Mock check`; a screen left with no
  part has no line. The ticket text names the part.
- `gx tickets validate` does not refuse a listed part that the stored mock lacks, also before any
  removal is approved, so an Agent can claim a ticket that lists one. It still refuses a missing mock
  file or state. `gx tickets add` and ticket publishing refuse a missing part with no approved removal
  in the body they are given.
- When that validation fails on a missing mock file or a state that is not in the mock, the implement
  skill tells the Agent to ask the Person with `gx tickets ask` and a `unit: "<state>"` key.
- For a part that a terminal mock lacks or shows broken, the Agent also asks nothing. It records the
  part as unchecked with the reason, and marks the result with an explicit flag of
  `gx tickets mock add --terminal` as one the mock cannot show. The finish check accepts a marked
  result. A terminal unchecked result without the mark still blocks the finish. The Agent files one
  follow-up that names the mock file, state and part, and the terminal steps of the mock check skill
  say so. The mock review does not list an unhanded terminal screen for it.
- Projects without
  the gx fixture stay as they are: the Agent reports `skipped: no gx fixture`, asks nothing and
  finishes.

### What a part compares

- A part's `text` holds only the part's own words. Inner words are compared on their own element
  rows.
- `child-count` is not compared or reported, in the screen check and in `gx mock look`. The added and
  missing element rows show the same change.
- The part's `box` is compared.
- The 1px tolerance applies only to the part's own `box-x`, `box-y` and `scroll[n]`.

### Added and missing elements

- The row holds all the words the element shows, sample content words not counted. Two elements are
  the same only when the words are the same.
- An element with no words needs the same size. A sample element with no words compares its height
  only, as matched elements do.
- The review page can name the element by these words.

### How a kept difference is matched

- A "Keep the build" answer covers the same part, element path (the property), mock value and built
  value on every screen, mock file and width of the epic.
- In one review round, identical differences that no written group covers go in one group with all
  their screens, so each is asked once.
- When the same difference has a "Keep the build" answer on one screen and a "Fix the build" answer on
  another, over all review rounds, each answer holds only for its own screen. A screen with no answer
  is asked.
- The rule lives in the one shared reader of the review's approvals, so the review check, the mock
  update and the fork that copies only open differences follow it, also for a screen measured later.
- A ticket's `## Mock approvals` lines match on their own mock state. An approval asked before the
  build matches on state, part and property. The finish check does not read the review's approved
  differences.
- An approval of an added or missing element that stores no words does not match, so that difference
  is asked once more.

### Mock update after the review

The mock update also updates the picture of a screen that another screen's answer covers, when every
difference of that state is kept or proven. The rules that block an update hold.

### Look or behaviour

A fix that changes only the words on a screen is a look change, also when the text follows the state
of a step. A fix that changes what a button does, when something appears or what gx saves is
behaviour. The fix ticket text and the refusal that asks for `--behaviour-changed` both say this.

### Open differences and their ids

- `gx tickets mock review <project:epic>` has an option (the implementer names it) that prints the
  open differences per screen: screen, part, property, mock value, built value and a short id. It
  works before any group is written. Approved differences are not listed.
- The id is derived from the difference's fields, so it is the same after another check run.
- `gx tickets mock groups` takes the id in place of the four fields of a difference. It refuses an id
  that is not open on the named screen, and writes nothing.
- The command help and the mock review skill show the id form.

### What the mock review Agent reads

The Agent reads the epic's `## Spec deviations` with one `gx tickets show <epic> --section` call, and
the hand-over notes the same way. It does not read `## Iteration summaries`, and the skill says not to
open the review data file. The mock review ticket gets no context cap.

### Verify of a fix

The ticket text gx writes says not to read the spec: the expected behaviour is in the fix ticket. When
that is unclear, the Agent reads only the spec lines about the changed behaviour. It judges the fix
only, not the other stories of the Slice. It reviews the fix's commits and runs `gx check --auto`.

### Reaching a hard screen

These are skill rules, with no new gate.

- Each Mock states line of a spec says how to reach the state: the clicks, and what the fixture must
  add, such as holding an action while it runs.
- The ticket creation skill puts that fixture work in a ticket that blocks every ticket checking the
  state, and names the clicks there. That ticket sets the click list with `gx tickets mock clicks`
  before the check.

### Terminal mock steps

The parts of the mock check skill that serve only terminal mocks, or a closer look at a terminal mock,
live in their own file (the implementer names it). A web mock ticket does not read it.

### Web build log

This covers `gx tickets mock check` and `gx tickets mock repair`.

- The whole install and build output goes to a log file of its own for each run, where `gx brief` logs
  live, so the same retention removes it.
- A run that builds prints one line that names the log path, then the verdicts.
- When install or build fails, the command also prints the error lines of the failing step only: type
  errors grouped as `gx brief web-build` prints them, else the output from the first error line, cut
  to a short length. It exits non-zero with the "the check could not start" error and prints the log
  path.
- A run that stops before the build creates no log. When the log file cannot be created, the command
  fails and streams nothing.
- The command help says where the output goes.
- Fixture error output and the server's own mock review check are unchanged.

### Web test files

- A web test file is a file under the web source folder whose name contains `.test.` or `.testutil.`,
  ends with `TestKit` before the extension, or is `test-setup.ts`.
- The web source id that binds a Mock result leaves these files out, including uncommitted and
  untracked ones. The stale web build check ignores the same files. One function holds the rule.
- With no web source folder the web id is empty. A terminal result binds the whole tree.
- An older result can read as stale once. There is no migration.
- The `gx mock save` help, the implement skill and the mock check gate spec say what binds a result.

### Split verify mock check

- On a verify ticket with `## Stories`, `gx tickets mock check` and `gx tickets mock clicks` cover
  only the states its `Mock states:` lines list, in every mock file and width. A collect ticket covers
  every state. Mock review and implement tickets cover their own lists.
- A listed state that the Person removed, as the shared removal reader says, is printed as removed and
  does not cause exit 1, also when every listed state of the part is removed.
- Any other listed state that no implement ticket builds is printed by name, the other states run, and
  the command exits 1.
- A verify ticket with `## Stories` and no `Mock states:` line exits 1 with "lists no Mock states",
  before any build or fixture.
- A state that cannot be recorded stops the run.
- The finish check of a verify ticket covers the states it covers without this rule.
- The command help says which states each ticket type checks.

### Two Slices

The first Slice holds the fixes. The second Slice only checks the next real epic, so it starts after
the fixes are merged. When the tickets are created, `gx:better-prs-impl-2` gets a blocker on the
check Slice, next to its blocker on `gx:better-prs-impl-1`. `gx:better-prs-impl-3` waits for impl-2
already, and `gx:better-prs-impl-1` does not wait: it has no mock screens. The stored mocks and
tickets of the waiting epics stay as they are.

### The check Slice

- Its first ticket asks the Person, with a question card, to install gx with the fixes, queue
  `gx:follow-up-priority-impl` and answer when that epic has completed. The install step is the web
  UI's: "Restart server", then "Build" under "Dev build", then "Restart".
- Its second ticket reads that epic's logs. It first checks that the epic is complete and that every
  server build it ran on holds the first Slice's merged commit: the server logs its build at each
  start, and that build names a commit.
- When the epic is not complete, ran on a build without the fixes, or the build cannot be told, the
  ticket says so, asks the Person again with a card, stays paused and makes no design draft.
- The four points:
  1. The Agent asked no mock question while building, except in the cases that "Follow-on chain
     rule" names, a rejected premise included.
  2. The Person got one grouped mock review. Smaller later reviews after fixes are fine. A difference
     already answered "Keep the build" is not asked again, and neither is a part the mock cannot show
     that has an answer.
  3. Mock work caused no "finished with no commits" pause (`zero-commit`).
  4. A fix that changed only the look, words included, started no new verify round.
- Screens handed to the mock review are not a failure. A point the run never exercised passes, marked
  "not tested". Context overruns in mock work are listed as problems, not as a fifth point.
- All points pass: the ticket finishes; with other problems found, it makes one design draft first.
- A point fails: the ticket makes one design draft and pauses with a card that asks whether to release
  the held epics anyway. While the answer is not "yes", it stays paused and the epics stay held.
- The check files no follow-ups.

## Slices

- `mock-flow-proof-problems-impl-1`: Mock flow fixes. Stories 1 to 29. The fixes to the mock flow.
- `mock-flow-proof-problems-impl-2`: Check the next real epic. Stories 30 to 34. A log check of one real epic.

## Testing Decisions

A good test drives a command, a server save or the review page and asserts what a Person or Agent
sees: output, exit code, what was written, what the page shows. It does not assert internal calls.

Seams, all existing:

- **`gx tickets` commands against a temporary ticket store** (hand-over, add, ask, groups, review,
  validate, set): the refusals, what is written and the exit codes live there. Prior art: the tickets
  flow tests for mock hand-over and mock groups.
- **Server mock review against a fixture epic with a fake screen check**: matching, removals, groups,
  answers, fix tickets, the mock update. Prior art: the mock review groups, keep and finish tests.
- **The screen comparison with real captures of small HTML pages**: part text, element words, child
  count, tolerance. Prior art: the look tests and the ship gate cases of the capture package.
- **The mock run with fake `pnpm`, `go`, `node` and `playwright-cli` on `PATH`**: the build log, the
  failing-step output and the exit codes. The fake `playwright-cli open` prints a line holding
  `### Browser `. Prior art: the mock run tests.
- **The split verify check through the hand-over fixture with a gxfixture tree**: which states run.
  Prior art: the tickets flow hand-over fixture.
- **The result binding and stale build functions against a temporary repository**: the web test file
  rule. Prior art: the status and stale build tests.
- **The skill text tests**: the phrases each skill must and must not hold.
- **Web unit tests of the review page**: the note line, the Keep control and its line, the required
  note on "Fix the build", the element name.

The check Slice is an Agent reading logs. It has no code seam.

## New e2e flows

New e2e flows: 0

The review page changes are text and one enabled control. Web unit tests cover them, and catalog flow
278 gets the extra steps.

## Verification

Hand-over and chain rule (stories 1 to 4)

- Run the tickets command tests and the fork progress tests with `gx brief go-test`.
- Expected: a second no-progress `gx tickets add --parent` exits non-zero, names
  `gx tickets mock hand-over <from> mock-review --note` and writes nothing. The hand-over is refused
  before the second no-progress follow-on, on a verify ticket, with a blank note and with nothing
  unsettled, and writes nothing. An allowed hand-over writes the `## Mock results` lines and
  `## Notes for the mock review`, and the same add then works with no mock states in the child. A child
  body that lists a handed state is refused. `gx tickets ask` with `fork: chain` is refused.
  `gx tickets mock check` on a verify ticket names a handed state that does not open, does not run it
  and exits 0 when nothing else fails. The verify skill says such a state is no finding.
- Run `gx brief go-test` on the skills packages. The fork rules name the hand-over before the step
  that creates the child. The fork guard prompt, the context note and the finish refusal name it.

Handed screens in the review (stories 5 to 9)

- Run the server mock review tests with `gx brief go-test`. Expected: a handed screen is opened; a
  matching one is in no group; a screen that does not open shows gx's error and then the newest note;
  its fix ticket holds the note, the error, the full part list and says to make the screen reachable
  first; a handed terminal screen with an unchecked result or an unapproved fail stays in the review,
  and one with a pass or a fully approved fail leaves it.
- Web: start the `mock-review` fixture scenario, open the review of the epic with a screen that did not
  open. The entry shows the error, then "The build Agent's note: …", at 1280 and 390 px. "Keep the
  build" is off with its reason.
- Scenario work: the `mock-review` scenario gives that entry a build Agent's note.
- Skill: the mock review skill says to read the note first, correct the clicks and check again.

A part the mock cannot show (stories 10 to 11)

- Web: start the `mock-review` fixture scenario and open the epic that has a part the mock cannot
  show. The entry shows mock and build pictures; "Keep the build" is on, is marked recommended and
  its line says "gx stops checking this part". Pick "Fix the build": the note box reads "Note
  (required): what should the build change?", and the row shows "Not answered" until the box has text.
  Pick "Keep the build", finish the review and reload: the answer stands.
- Run catalog flow "278. Mock review: answer and finish" and "279. Mock review: zoom, pan and scroll".
- Run the server mock review tests with `gx brief go-test`. Expected: after Keep, the next check asks
  nothing about the part on any screen where the mock cannot show it, and still compares it where the
  mock shows it. Keep on one screen and Fix on another hold for their own screens. A part unshowable
  on several screens and widths is one group. After "Fix the build" with a note, the fix ticket holds
  the note with "the note is done" as its criterion, and the next round does not list the part.
- Scenario work: the `mock-review` scenario gets an epic with a part the mock cannot show, with both
  pictures. Flow 278 gets a step that keeps it.

Removals and messages (stories 12 to 14)

- Run the server mock review, mock run and tickets command tests with `gx brief go-test`. Expected: a
  `unit:` removal approved on one ticket, for a part and for a whole screen, drops it from the review
  list, from another ticket's `gx tickets mock check`, from its finish check and from the mock update.
  A CLI-origin approval removes nothing. A part kept as removed from the build counts as removed on
  screens where the build lacks it, and a second screen that still shows the part is still checked. A
  `unit: "<state> | <part>"` removal drops the part on that state only. A finished "Fix the build"
  answer with a note on a part the mock cannot show also counts. The fix ticket of that note names each
  screen and the part, does not say the Mock check proves the note, and has no `## Mock check` section
  when no part is left.
- Run `gx brief go-test` on the skills packages: the implement skill says to ask with a
  `unit: "<state>"` key when validation fails on a missing mock file or state.
- A project without the gx fixture: the mock check skill says to report `skipped: no gx fixture` and
  to ask nothing.
- Read the implement mock check steps, the mock check skill and the "Mock questions" tracker rule:
  they tell an Agent to ask only for a removal, a missing or empty mock file, a screen that is not in
  the mock, a rejected premise and a terminal difference.
- `gx tickets mock check` exits 0 when the only unchecked parts are ones the mock cannot show, and 1
  for a state that does not open. `gx tickets set <ticket> --iteration-status finished` accepts the
  first.
- A fix ticket for a screen with such a part does not list the part in `## Mock check`, and
  `gx tickets validate` passes on it.
- `gx tickets validate` also passes on a ticket that lists a part the stored mock lacks, with or
  without an approved removal, and fails on a listed state or mock file that does not exist.
  `gx tickets add` with a body that lists a missing part with no approved removal exits non-zero.
- Run the mock results and tickets command tests with `gx brief go-test`. Expected: a terminal
  `unchecked` result marked as one the mock cannot show lets `--iteration-status finished` pass, and
  an unmarked one is refused. The terminal mock steps name the flag and the follow-up.
- No review page text, group reason, ticket text or skill text says to save the mock state again.

Kept differences (stories 15 to 19)

- Run the capture package and server mock review tests with `gx brief go-test`.
- Expected: a changed line inside a part shows as one difference, and no `child-count` difference
  appears in the check or in `gx mock look`. Two added elements with different words are two
  differences; wordless ones match only at the same size. One "Keep the build" answer covers the same
  part, property, mock value and built value on another state and width, and on a screen measured
  later; another value is asked. Keep on one screen with Fix on another holds screen by screen, also
  across rounds. The mock update updates the picture of a covered screen only when every difference of
  its state is kept or proven. An identical difference on two screens that no written group covers is
  one group.
- Web: in the `mock-review` fixture scenario, an added element's row names it by its words.
- Scenario work: the `mock-review` scenario gets an added element with words.

Wording fixes (story 20)

- Run the server mock review and tickets command tests with `gx brief go-test`. Expected: a fix ticket
  text and the refusal of a finish without `--behaviour-changed` both say that a change of words only
  is look, and that behaviour is what a button does, when something appears or what gx saves. A finish
  with `--behaviour-changed no` adds no verify ticket.

Open differences and reading (stories 21 to 23)

- In the `mock-review` fixture scenario, run `gx tickets mock review <project>:bundle-epic` with the
  open-differences option (its name is in `--help`). Each open difference prints with screen, part,
  property, both values and an id, and no approved one prints. The same difference has the same id on
  a second run.
- Run the tickets flow tests with `gx brief go-test`. Expected: `gx tickets mock groups` accepts the
  ids; an unknown id exits non-zero and writes nothing.
- Scenario work: the `mock-review` scenario lists on its tickets the mock states its review data needs
  for the command to print them.
- Read the mock review skill: it names the two commands, reads `## Spec deviations` and the hand-over
  notes only, and says not to open the review data file.
- Run the server mock review tests: the verify ticket of a fix says not to read the spec, to read only
  the lines about the changed behaviour when unclear, and to judge the fix only, and keeps the commit
  review.

Reaching screens and skill files (stories 24 to 25)

- Run `gx brief go-test` on the skills packages.
- Read the spec writing skill: each Mock states line says how to reach the state. Read the ticket
  creation skill: the fixture work is in a ticket that blocks every checking ticket, which names the
  clicks and sets them with `gx tickets mock clicks`.
- Read the mock check skill: it holds no terminal-only step, links the terminal file, and every skill
  that runs a terminal mock check reaches that file. The bundled skill list holds it.

Web build log (story 26)

- Run the mock run tests with `gx brief go-test`. Expected for both `gx tickets mock check` and
  `gx tickets mock repair`: a passing build prints one line with the log path and then verdicts, and
  none of the build output; a failing install and a failing build print only that step's error lines
  and the log path and exit non-zero; a run that stops before the build creates no log; a log file that
  cannot be created fails the command.
- `gx tickets mock check --help` and `gx tickets mock repair --help` say where the output goes.

Split verify check (stories 27 to 28)

- Run the tickets flow mock tests with `gx brief go-test`. Expected: on a verify ticket with
  `## Stories`, `gx tickets mock check` and `gx tickets mock clicks` cover only the listed states; a
  collect ticket covers all; a listed state no implement ticket builds is named, the others run and the
  exit code is 1; a removed listed state is printed as removed and does not cause exit 1, also when
  every listed state is removed; a verify ticket with `## Stories` and no `Mock states:` line exits 1 with "lists no
  Mock states" and builds nothing. The finish check of that ticket is unchanged.

Web test files (story 29)

- Run the mock results and mock check helper tests with `gx brief go-test`. Expected: adding, editing
  and deleting a `.test.`, `.testutil.`, `TestKit` or `test-setup.ts` file under the web source folder,
  committed or not, leaves a web result fresh and the web build not stale; editing any other web source
  file makes both stale; a terminal result is stale after any of these edits.

The check on the next real epic (stories 30 to 34)

- These run after the first Slice is merged, so a verify ticket of the first Slice checks nothing here.
- The first check ticket's card names the three steps: install from "Restart server" with "Build" and
  "Restart", queue `gx:follow-up-priority-impl`, answer when it has completed.
- The second ticket's result lists each of the four points as pass, fail or "not tested", with the log
  lines behind it, and the build the epic ran on. When it cannot judge, the ticket is paused with a
  card and there is no new design draft.
- `gx tickets show gx:better-prs-impl-2` lists both blockers. While the check ticket is paused the epic
  cannot be claimed.
- With a failed point there is exactly one new design draft and a card asking whether to release the
  held epics.

## Out of Scope

- Problems that are not about mocks, from the first epic's logs: the rebase with no feature worktree
  (planned elsewhere), the flaky tests and the size guards. Tickets that were too big count only where
  mock work was the cause.
- Changes to the stored mocks or tickets of the waiting epics.

### Left out

- Left out (extra): a context cap for the mock review ticket.
- Left out (extra): a button on the review page to remove a screen that never opens.
- Left out (extra): a sign outside the review page that a screen waits for the review.
- Left out (rare case): words inside an inner wrapper that takes no space on screen are not compared.
- Left out (rare case): two different elements with no words and the same size count as the same.
- Left out (rare case): `unit: "<state>"` names no mock file, so a removal also covers a state of the
  same name in another mock file of the epic.
- Left out (rare case): a ticket already paused on a `fork: chain` question during the upgrade gets an
  answer gx does not read. The Agent then meets the hand-over refusal and goes on from there.
- Left out (rare case): the add refuses a handed state only in a direct child's body, so a grandchild
  can list it again.
- Left out (rare case): a hand-over can move a screen that is not in the mock. The review shows it as
  not opened, and the fix Agent meets the validation failure and asks.
- Left out (rare case): after "no" to the removal of a screen that is not in the mock, the same ticket
  cannot ask again, so the Person repairs the mock.
- Left out (rare case): a fix done from a note can change parts the mock shows, and the next review
  asks about those.

## Further Notes

- This spec changes rules in the "better mocks 2" spec ("Follow-on tickets and pauses", the matching
  of kept differences, the 1px tolerance) and in the mock check gate spec ("Fork children",
  "Hand-over", "Binding"). Both also hold rules on which mock questions an Agent asks while building
  and on a part the mock cannot show (its two answers and the required note). The build updates both.
- Measured in the research of 2026-12-25 on the first epic: the web build log in one mock check was
  about 26,000 bytes (about 13K tokens) and the verdicts under 1,200 bytes; the mock review's notes
  were about 30K tokens; the fix verify read about 20K tokens of spec.

## Self-decided design questions

| Question | Choice | Reason |
|---|---|---|
| Do difference ids stay the same between check runs? | Yes, derived from the difference's fields; `mock groups` refuses an unknown id and writes nothing | An id read before a re-check keeps meaning the same difference, and a wrong one cannot group the wrong thing. |
| A part the mock cannot show: Keep on one screen, Fix on another? | Each holds for its own screen | The same rule as for mixed answers on a difference. |
| What if the check cannot judge yet? | Say so, ask again with a card, stay paused, no design draft | A draft is for a failed point, and this is not one. |
| How does the check know which build the epic ran on? | The server's start log names the build; it must hold the first Slice's merged commit, else cannot judge | A build installed from the checkout is named after its commit, so no new record is needed. |
| How does the Person install gx? | From the web UI: "Restart server", "Build", "Restart" | The web UI is primary, and these controls exist. |
| Does a check Slice with no commits release the epic blocker? | Yes, through the existing merge of an epic with no branch | No new release path is needed. |
| Does dropping `child-count` also apply to `gx mock look`? | Yes, the report and its helper drop it | Both use one comparison; two rules would cost more code. |
| Do the part text and element word rules apply to `gx mock look`? | Yes | Same shared comparison. |
| A screen where no listed part can be read from the mock has no pictures to show. | gx takes both pictures anyway | The Person cannot keep a build they cannot see. |
| Where is an answer on an unshowable part recorded? | As a review answer read by the shared removal reader | No new store. |
| One entry per screen for an unshowable part, or one for all? | One entry with all its screens and widths | The Person is asked once, and the page has groups with several screens. |
| A screen whose every listed part is removed? | Not checked and counted as settled | There is nothing left to compare. |
| New Playwright flows? | None; flow 278 gets the steps | Web unit tests cover the new text and control. |